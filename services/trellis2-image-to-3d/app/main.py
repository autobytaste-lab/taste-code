from __future__ import annotations

import asyncio
import logging
import math
import os
import re
import time
import uuid
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Literal, Optional

from fastapi import FastAPI, File, Form, HTTPException, UploadFile
from fastapi.middleware.cors import CORSMiddleware
from fastapi.responses import FileResponse, HTMLResponse
from pydantic import BaseModel, Field
from PIL import Image

logger = logging.getLogger("trellis2_image_to_3d")


def _load_local_env() -> None:
    env_path = Path(__file__).resolve().parents[1] / ".env"
    if not env_path.exists():
        return
    for raw_line in env_path.read_text().splitlines():
        line = raw_line.strip()
        if not line or line.startswith("#") or "=" not in line:
            continue
        key, value = line.split("=", 1)
        key = key.strip()
        if key and key not in os.environ:
            os.environ[key] = value.strip().strip('"').strip("'")


def _bool_env(name: str, default: bool) -> bool:
    raw = os.getenv(name)
    if raw is None:
        return default
    return raw.strip().lower() not in {"0", "false", "no", "off", ""}


_load_local_env()
os.environ.setdefault("OPENCV_IO_ENABLE_OPENEXR", "1")
os.environ.setdefault("PYTORCH_CUDA_ALLOC_CONF", "expandable_segments:True")
logging.basicConfig(level=os.getenv("LOG_LEVEL", "INFO"))


def _service_root() -> Path:
    here = Path(__file__).resolve()
    # Repo layout: services/trellis2-image-to-3d/app/main.py.
    # Remote flat layout: /home/dev/trellis2-setup/trellis2_api.py.
    if here.parent.name == "app":
        return here.parents[1]
    return here.parent


_SERVICE_ROOT = _service_root()


@dataclass(frozen=True)
class Settings:
    model: str = os.getenv("TRELLIS_MODEL", "/home/dev/models/TRELLIS.2-4B-dinov2-fallback")
    device: str = os.getenv("TRELLIS_DEVICE", "cuda")
    output_dir: Path = Path(os.getenv("TRELLIS_OUTPUT_DIR", str(_SERVICE_ROOT / "outputs"))).resolve()
    max_upload_mb: int = int(os.getenv("TRELLIS_MAX_UPLOAD_MB", "64"))
    autoload: bool = _bool_env("TRELLIS_AUTOLOAD", False)
    ocr_model: str = os.getenv("UNLIMITED_OCR_MODEL", "baidu/Unlimited-OCR")
    ocr_device: str = os.getenv("UNLIMITED_OCR_DEVICE", os.getenv("TRELLIS_DEVICE", "cuda"))
    ocr_output_dir: Path = Path(os.getenv("UNLIMITED_OCR_OUTPUT_DIR", str(output_dir / "ocr"))).resolve()
    ocr_autoload: bool = _bool_env("UNLIMITED_OCR_AUTOLOAD", False)


settings = Settings()
settings.output_dir.mkdir(parents=True, exist_ok=True)
settings.ocr_output_dir.mkdir(parents=True, exist_ok=True)

app = FastAPI(
    title="TRELLIS.2 Image-to-3D Service",
    version="1.0.0",
    description="TasteCode FastAPI wrapper for microsoft/TRELLIS.2-4B image-to-3D GLB generation.",
)

_cors_origins = [
    origin.strip()
    for origin in os.getenv(
        "CORS_ALLOW_ORIGINS",
        "https://codes.autobytaste.uk,http://127.0.0.1:8765,http://localhost:8765,http://127.0.0.1:7861,http://localhost:7861",
    ).split(",")
    if origin.strip()
]
app.add_middleware(
    CORSMiddleware,
    allow_origins=_cors_origins,
    allow_credentials=False,
    allow_methods=["GET", "POST", "OPTIONS"],
    allow_headers=["Authorization", "Content-Type"],
)


class HealthResponse(BaseModel):
    ok: bool
    loaded: bool
    model: str
    cuda: bool
    device: str
    output_dir: str
    load_error: str = ""
    ocr_loaded: bool = False
    ocr_model: str = ""
    ocr_load_error: str = ""
    note: str = "Model loads lazily on /generate."


class OCRResponse(BaseModel):
    ok: bool
    text: str
    files: list[str] = Field(default_factory=list)
    elapsed_seconds: float = Field(..., ge=0)
    model: str
    prompt: str
    mode: str


class ParsedDrawingDimension(BaseModel):
    raw: str
    value: float
    unit: str
    kind: str = "unspecified"
    confidence: float = Field(default=0.55, ge=0, le=1)


class CADFeature(BaseModel):
    type: str
    raw: str
    unit: str
    count: int = Field(default=1, ge=1)
    diameter: Optional[float] = None
    width: Optional[float] = None
    height: Optional[float] = None
    x: Optional[float] = None
    y: Optional[float] = None
    confidence: float = Field(default=0.65, ge=0, le=1)


class CADPlanResponse(BaseModel):
    units: str
    width: float
    height: float
    depth: float
    primitive: str
    scale_to_meters: float
    dimensions: list[ParsedDrawingDimension] = Field(default_factory=list)
    features: list[CADFeature] = Field(default_factory=list)
    assumptions: list[str] = Field(default_factory=list)
    ocr_text: str = ""


class CADGenerateResponse(BaseModel):
    ok: bool
    filename: str
    glb_url: str
    elapsed_seconds: float = Field(..., ge=0)
    plan: CADPlanResponse
    ocr: OCRResponse
    pipeline_type: str = "cad_dimension_preserving"


class GenerateResponse(BaseModel):
    ok: bool
    seed: int
    filename: str
    glb_url: str
    elapsed_seconds: float = Field(..., ge=0)
    model: str
    resolution: int
    pipeline_type: str
    decimation_target: int
    texture_size: int
    preset: Optional[str] = None


class TrellisEngine:
    def __init__(self, cfg: Settings):
        self.cfg = cfg
        self._pipeline: Optional[Any] = None
        self._load_error = ""
        self._lock = asyncio.Lock()

    @property
    def loaded(self) -> bool:
        return self._pipeline is not None

    @property
    def load_error(self) -> str:
        return self._load_error

    def cuda_available(self) -> bool:
        try:
            import torch

            return bool(torch.cuda.is_available())
        except Exception:
            return False

    async def load(self) -> None:
        async with self._lock:
            if self._pipeline is not None:
                return
            await asyncio.to_thread(self._load_sync)

    def _load_sync(self) -> None:
        try:
            from trellis2.pipelines import Trellis2ImageTo3DPipeline

            pipeline = Trellis2ImageTo3DPipeline.from_pretrained(self.cfg.model)
            if self.cfg.device == "cuda":
                pipeline.cuda()
            elif self.cfg.device not in {"auto", ""} and hasattr(pipeline, "to"):
                pipeline.to(self.cfg.device)
            elif self.cfg.device == "auto" and self.cuda_available():
                pipeline.cuda()
            self._pipeline = pipeline
            self._load_error = ""
            logger.info("Loaded TRELLIS.2 pipeline model=%s device=%s", self.cfg.model, self.cfg.device)
        except Exception as exc:  # pragma: no cover - depends on GPU/model runtime
            self._load_error = str(exc)
            logger.exception("Failed to load TRELLIS.2 pipeline")
            raise

    async def generate(
        self,
        image_path: Path,
        *,
        resolution: int,
        seed: int,
        randomize_seed: bool,
        decimation_target: int,
        texture_size: int,
        preset: Optional[str],
        sparse_structure_sampler_params: Optional[dict[str, Any]] = None,
        shape_slat_sampler_params: Optional[dict[str, Any]] = None,
        tex_slat_sampler_params: Optional[dict[str, Any]] = None,
    ) -> GenerateResponse:
        await self.load()
        assert self._pipeline is not None
        return await asyncio.to_thread(
            self._generate_sync,
            image_path,
            resolution=resolution,
            seed=seed,
            randomize_seed=randomize_seed,
            decimation_target=decimation_target,
            texture_size=texture_size,
            preset=preset,
            sparse_structure_sampler_params=sparse_structure_sampler_params or {},
            shape_slat_sampler_params=shape_slat_sampler_params or {},
            tex_slat_sampler_params=tex_slat_sampler_params or {},
        )

    def _generate_sync(
        self,
        image_path: Path,
        *,
        resolution: int,
        seed: int,
        randomize_seed: bool,
        decimation_target: int,
        texture_size: int,
        preset: Optional[str],
        sparse_structure_sampler_params: dict[str, Any],
        shape_slat_sampler_params: dict[str, Any],
        tex_slat_sampler_params: dict[str, Any],
    ) -> GenerateResponse:
        import torch
        import o_voxel

        pipeline_type = _pipeline_type_for_resolution(resolution)
        if randomize_seed:
            seed = int(torch.randint(0, 2**31 - 1, (1,)).item())
        image = Image.open(image_path).convert("RGBA")
        started = time.monotonic()
        mesh = self._run_pipeline(
            image,
            seed=seed,
            pipeline_type=pipeline_type,
            sparse_structure_sampler_params=sparse_structure_sampler_params,
            shape_slat_sampler_params=shape_slat_sampler_params,
            tex_slat_sampler_params=tex_slat_sampler_params,
        )
        if hasattr(mesh, "simplify"):
            mesh.simplify(16777216)  # nvdiffrast limit from upstream app.py/example.py

        glb = self._mesh_to_glb(
            o_voxel,
            mesh,
            decimation_target=decimation_target,
            texture_size=texture_size,
            resolution=resolution,
        )
        filename = f"trellis_{uuid.uuid4().hex}.glb"
        output_path = self.cfg.output_dir / filename
        glb.export(str(output_path), extension_webp=True)
        try:
            torch.cuda.empty_cache()
        except Exception:
            pass
        elapsed = round(time.monotonic() - started, 3)
        return GenerateResponse(
            ok=True,
            seed=seed,
            filename=filename,
            glb_url=f"/files/{filename}",
            elapsed_seconds=elapsed,
            model=self.cfg.model,
            resolution=resolution,
            pipeline_type=pipeline_type,
            decimation_target=decimation_target,
            texture_size=texture_size,
            preset=preset,
        )

    def _run_pipeline(self, image: Image.Image, **kwargs: Any) -> Any:
        assert self._pipeline is not None
        try:
            outputs = self._pipeline.run(image, preprocess_image=True, **kwargs)
        except TypeError:
            # Some early/local TRELLIS.2 wrappers omit preprocess_image.
            outputs = self._pipeline.run(image, **kwargs)
        if isinstance(outputs, tuple):
            outputs = outputs[0]
        if not outputs:
            raise RuntimeError("TRELLIS.2 returned no mesh outputs")
        return outputs[0]

    def _mesh_to_glb(self, o_voxel: Any, mesh: Any, *, decimation_target: int, texture_size: int, resolution: int) -> Any:
        common = dict(
            vertices=mesh.vertices,
            faces=mesh.faces,
            attr_volume=mesh.attrs,
            coords=mesh.coords,
            attr_layout=getattr(mesh, "layout", getattr(self._pipeline, "pbr_attr_layout", None)),
            aabb=[[-0.5, -0.5, -0.5], [0.5, 0.5, 0.5]],
            decimation_target=decimation_target,
            texture_size=texture_size,
            remesh=True,
            remesh_band=1,
            remesh_project=0,
        )
        try:
            return o_voxel.postprocess.to_glb(
                **common,
                grid_size=resolution,
                use_tqdm=True,
            )
        except TypeError:
            # README example uses voxel_size while app.py uses grid_size.
            return o_voxel.postprocess.to_glb(
                **common,
                voxel_size=getattr(mesh, "voxel_size", None),
                verbose=True,
            )



class UnlimitedOCREngine:
    def __init__(self, cfg: Settings):
        self.cfg = cfg
        self._model: Optional[Any] = None
        self._tokenizer: Optional[Any] = None
        self._load_error = ""
        self._lock = asyncio.Lock()

    @property
    def loaded(self) -> bool:
        return self._model is not None and self._tokenizer is not None

    @property
    def load_error(self) -> str:
        return self._load_error

    async def load(self) -> None:
        async with self._lock:
            if self.loaded:
                return
            await asyncio.to_thread(self._load_sync)

    def _load_sync(self) -> None:
        try:
            import torch
            from transformers import AutoModel, AutoTokenizer

            tokenizer = AutoTokenizer.from_pretrained(self.cfg.ocr_model, trust_remote_code=True)
            model = AutoModel.from_pretrained(
                self.cfg.ocr_model,
                trust_remote_code=True,
                use_safetensors=True,
                torch_dtype=torch.bfloat16 if self.cfg.ocr_device == "cuda" else torch.float32,
            )
            model = model.eval()
            if self.cfg.ocr_device == "cuda" and torch.cuda.is_available():
                model = model.cuda()
            elif self.cfg.ocr_device not in {"auto", "", "cuda"} and hasattr(model, "to"):
                model = model.to(self.cfg.ocr_device)
            self._tokenizer = tokenizer
            self._model = model
            self._load_error = ""
            logger.info("Loaded Unlimited-OCR model=%s device=%s", self.cfg.ocr_model, self.cfg.ocr_device)
        except Exception as exc:  # pragma: no cover - depends on GPU/model runtime
            self._load_error = str(exc)
            logger.exception("Failed to load Unlimited-OCR")
            raise

    async def extract(
        self,
        image_path: Path,
        *,
        prompt: str,
        mode: str,
        max_length: int,
        save_results: bool,
    ) -> OCRResponse:
        await self.load()
        assert self._model is not None
        assert self._tokenizer is not None
        return await asyncio.to_thread(
            self._extract_sync,
            image_path,
            prompt=prompt,
            mode=mode,
            max_length=max_length,
            save_results=save_results,
        )

    def _extract_sync(
        self,
        image_path: Path,
        *,
        prompt: str,
        mode: str,
        max_length: int,
        save_results: bool,
    ) -> OCRResponse:
        started = time.monotonic()
        run_dir = self.cfg.ocr_output_dir / f"ocr_{uuid.uuid4().hex}"
        run_dir.mkdir(parents=True, exist_ok=True)
        effective_prompt = prompt if "<image>" in prompt else f"<image>{prompt}"
        kwargs: dict[str, Any] = dict(
            prompt=effective_prompt,
            image_file=str(image_path),
            output_path=str(run_dir),
            max_length=max_length,
            no_repeat_ngram_size=35,
            ngram_window=128,
            save_results=save_results,
        )
        if mode == "base":
            kwargs.update(base_size=1024, image_size=1024, crop_mode=False)
        else:
            kwargs.update(base_size=1024, image_size=640, crop_mode=True)
        result = self._model.infer(self._tokenizer, **kwargs)
        text = _stringify_ocr_result(result)
        files = _collect_ocr_files(run_dir)
        if not text and files:
            text = _read_best_ocr_text(run_dir)
        elapsed = round(time.monotonic() - started, 3)
        return OCRResponse(
            ok=True,
            text=text.strip(),
            files=files,
            elapsed_seconds=elapsed,
            model=self.cfg.ocr_model,
            prompt=effective_prompt,
            mode=mode,
        )


engine = TrellisEngine(settings)
ocr_engine = UnlimitedOCREngine(settings)


def _pipeline_type_for_resolution(resolution: int) -> Literal["512", "1024_cascade", "1536_cascade"]:
    if resolution == 512:
        return "512"
    if resolution == 1024:
        return "1024_cascade"
    if resolution == 1536:
        return "1536_cascade"
    raise HTTPException(status_code=400, detail="resolution must be one of 512, 1024, or 1536")


def _parse_bool(value: str | bool) -> bool:
    if isinstance(value, bool):
        return value
    return value.strip().lower() not in {"0", "false", "no", "off", ""}


def _positive_int(value: int, name: str, *, maximum: Optional[int] = None) -> int:
    if value <= 0:
        raise HTTPException(status_code=400, detail=f"{name} must be positive")
    if maximum is not None and value > maximum:
        raise HTTPException(status_code=400, detail=f"{name} must be <= {maximum}")
    return value


_UNIT_TO_METERS = {
    "mm": 0.001,
    "millimeter": 0.001,
    "millimeters": 0.001,
    "cm": 0.01,
    "centimeter": 0.01,
    "centimeters": 0.01,
    "m": 1.0,
    "meter": 1.0,
    "meters": 1.0,
    "in": 0.0254,
    "inch": 0.0254,
    "inches": 0.0254,
    '"': 0.0254,
}

_DIMENSION_RE = re.compile(
    r"(?P<prefix>\b(?:width|height|depth|length|diameter|dia|radius|r|thickness|thk|extrude|overall|od|id|w|h|d|l)\b\s*[:=]?)?\s*"
    r"(?P<diameter>[Ø⌀])?\s*"
    r"(?P<value>\d+(?:\.\d+)?)\s*"
    r"(?P<unit>mm|millimeters?|cm|centimeters?|meters?|m|inches|inch|in|\")?",
    re.IGNORECASE,
)


_HOLE_RE = re.compile(
    r"(?P<count>\b\d+\s*[x×]\s*)?"
    r"(?:(?:through|thru|clearance|mounting|bolt|screw)\s*)?"
    r"(?P<diameter>[Ø⌀]\s*\d+(?:\.\d+)?|(?:diameter|dia)\s*[:=]?\s*\d+(?:\.\d+)?)\s*"
    r"(?P<unit>mm|millimeters?|cm|centimeters?|meters?|m|inches|inch|in|\")?"
    r"[^\n.;,]{0,40}?\b(?P<kind>holes?|bores?|cutouts?)\b",
    re.IGNORECASE,
)

_SLOT_RE = re.compile(
    r"(?P<count>\b\d+\s*[x×]\s*)?"
    r"(?:(?:rounded|obround|elongated)\s*)?\b(?P<kind>slots?)\b[^\n.;,]{0,40}?"
    r"(?P<width>\d+(?:\.\d+)?)\s*[x×]\s*(?P<height>\d+(?:\.\d+)?)\s*"
    r"(?P<unit>mm|millimeters?|cm|centimeters?|meters?|m|inches|inch|in|\")?",
    re.IGNORECASE,
)


def _feature_count(raw: str | None) -> int:
    if not raw:
        return 1
    match = re.search(r"\d+", raw)
    if not match:
        return 1
    return max(1, min(int(match.group(0)), 64))


def _parse_feature_value(raw: str) -> float:
    match = re.search(r"\d+(?:\.\d+)?", raw or "")
    return float(match.group(0)) if match else 0.0


def _parse_cad_features(text: str, *, default_unit: str) -> list[CADFeature]:
    features: list[CADFeature] = []
    for match in _HOLE_RE.finditer(text or ""):
        diameter = _parse_feature_value(match.group("diameter"))
        if diameter <= 0:
            continue
        unit = _canonical_unit(match.group("unit") or default_unit)
        features.append(CADFeature(
            type="through_hole",
            raw=match.group(0).strip(),
            unit=unit,
            count=_feature_count(match.group("count")),
            diameter=diameter,
            confidence=0.82,
        ))
    for match in _SLOT_RE.finditer(text or ""):
        width = float(match.group("width"))
        height = float(match.group("height"))
        if width <= 0 or height <= 0:
            continue
        unit = _canonical_unit(match.group("unit") or default_unit)
        features.append(CADFeature(
            type="slot",
            raw=match.group(0).strip(),
            unit=unit,
            count=_feature_count(match.group("count")),
            width=max(width, height),
            height=min(width, height),
            confidence=0.72,
        ))
    return features[:40]

def _canonical_unit(unit: str) -> str:
    unit = (unit or "").strip().lower()
    if unit in {"millimeter", "millimeters"}:
        return "mm"
    if unit in {"centimeter", "centimeters"}:
        return "cm"
    if unit in {"meter", "meters"}:
        return "m"
    if unit in {"inch", "inches", '"'}:
        return "in"
    return unit or "mm"


def _dimension_kind(raw_prefix: str, has_diameter: bool) -> str:
    prefix = (raw_prefix or "").lower()
    tokens = set(re.findall(r"[a-z]+", prefix))
    if has_diameter or "diameter" in tokens or "dia" in tokens or "od" in tokens or "id" in tokens:
        return "diameter"
    if "radius" in tokens or "r" in tokens:
        return "radius"
    if "width" in tokens or "w" in tokens:
        return "width"
    if "height" in tokens or "h" in tokens:
        return "height"
    if "depth" in tokens or "d" in tokens or "thickness" in tokens or "thick" in tokens or "thk" in tokens or "extrude" in tokens:
        return "depth"
    if "length" in tokens or "l" in tokens:
        return "length"
    return "unspecified"


def _parse_drawing_dimensions(text: str, *, default_depth: float, default_unit: str) -> CADPlanResponse:
    dimensions: list[ParsedDrawingDimension] = []
    unit_votes: dict[str, int] = {}
    for match in _DIMENSION_RE.finditer(text or ""):
        value = float(match.group("value"))
        if value <= 0:
            continue
        unit = _canonical_unit(match.group("unit") or default_unit)
        raw = match.group(0).strip()
        if not raw or len(raw) > 80:
            continue
        kind = _dimension_kind(match.group("prefix") or "", bool(match.group("diameter")))
        if kind == "unspecified":
            kind_context = text[max(0, match.start() - 24):match.start()]
            kind = _dimension_kind(kind_context, False)
        confidence = 0.8 if kind != "unspecified" or match.group("unit") else 0.45
        dimensions.append(ParsedDrawingDimension(raw=raw, value=value, unit=unit, kind=kind, confidence=confidence))
        unit_votes[unit] = unit_votes.get(unit, 0) + 1
    if not dimensions:
        dimensions.append(ParsedDrawingDimension(raw=f"assumed width {100:g} {default_unit}", value=100, unit=default_unit, kind="width", confidence=0.1))
        dimensions.append(ParsedDrawingDimension(raw=f"assumed height {60:g} {default_unit}", value=60, unit=default_unit, kind="height", confidence=0.1))
    units = max(unit_votes, key=unit_votes.get) if unit_votes else _canonical_unit(default_unit)
    assumptions: list[str] = []
    same_unit_values = [d.value for d in dimensions if d.unit == units and d.kind not in {"radius"}]
    width_candidates = [d.value for d in dimensions if d.unit == units and d.kind in {"width", "length"}]
    height_candidates = [d.value for d in dimensions if d.unit == units and d.kind == "height"]
    depth_candidates = [d.value for d in dimensions if d.unit == units and d.kind == "depth"]
    diameter_candidates = [d.value for d in dimensions if d.unit == units and d.kind == "diameter"]
    primitive = "box"
    if diameter_candidates and not width_candidates:
        primitive = "cylinder"
        diameter = max(diameter_candidates)
        width = diameter
        height = diameter
    else:
        sorted_values = sorted(same_unit_values, reverse=True)
        width = max(width_candidates) if width_candidates else (sorted_values[0] if sorted_values else 100.0)
        height = max(height_candidates) if height_candidates else (sorted_values[1] if len(sorted_values) > 1 else width * 0.6)
    depth = max(depth_candidates) if depth_candidates else default_depth
    if not width_candidates:
        assumptions.append("Width inferred from the largest parsed drawing dimension.")
    if not height_candidates:
        assumptions.append("Height inferred from the second-largest parsed dimension or width ratio.")
    if not depth_candidates:
        assumptions.append(f"Depth/extrusion was not explicit; used requested default depth {default_depth:g} {units}.")
    if any(d.unit != units for d in dimensions):
        assumptions.append(f"Mixed units were detected; mesh dimensions use dominant unit {units}.")
    features = _parse_cad_features(text, default_unit=units)
    if features:
        usable = [f for f in features if f.unit == units]
        if len(usable) != len(features):
            assumptions.append(f"Mixed-unit features were detected; only {units} features are eligible for mesh cutouts.")
    scale = _UNIT_TO_METERS.get(units, 0.001)
    return CADPlanResponse(
        units=units,
        width=round(width, 6),
        height=round(height, 6),
        depth=round(depth, 6),
        primitive=primitive,
        scale_to_meters=scale,
        dimensions=dimensions[:80],
        features=features,
        assumptions=assumptions,
        ocr_text=(text or "").strip(),
    )


def _centered_rect_with_circular_hole_mesh(width: float, height: float, depth: float, radius: float, *, sections: int = 96):
    import trimesh

    radius = min(radius, width * 0.45, height * 0.45)
    vertices: list[list[float]] = []
    for y in (0.0, depth):
        for i in range(sections):
            angle = 2.0 * math.pi * i / sections
            dx = math.cos(angle)
            dz = math.sin(angle)
            tx = (width / 2.0) / abs(dx) if abs(dx) > 1e-9 else float("inf")
            tz = (height / 2.0) / abs(dz) if abs(dz) > 1e-9 else float("inf")
            t = min(tx, tz)
            vertices.append([dx * radius, y, dz * radius])
            vertices.append([dx * t, y, dz * t])
    faces: list[list[int]] = []
    front = 0
    back = sections * 2
    for i in range(sections):
        j = (i + 1) % sections
        fi_inner, fi_outer = front + i * 2, front + i * 2 + 1
        fj_inner, fj_outer = front + j * 2, front + j * 2 + 1
        bi_inner, bi_outer = back + i * 2, back + i * 2 + 1
        bj_inner, bj_outer = back + j * 2, back + j * 2 + 1
        faces.extend([[fi_inner, fj_outer, fj_inner], [fi_inner, fi_outer, fj_outer]])
        faces.extend([[bi_inner, bj_inner, bj_outer], [bi_inner, bj_outer, bi_outer]])
        faces.extend([[fi_inner, fj_inner, bj_inner], [fi_inner, bj_inner, bi_inner]])
        faces.extend([[fi_outer, bi_outer, bj_outer], [fi_outer, bj_outer, fj_outer]])
    mesh = trimesh.Trimesh(vertices=vertices, faces=faces, process=False)
    return mesh


def _primary_through_hole(plan: CADPlanResponse) -> Optional[CADFeature]:
    for feature in plan.features:
        if feature.type == "through_hole" and feature.unit == plan.units and feature.diameter and feature.diameter > 0:
            if feature.diameter < min(plan.width, plan.height) * 0.9:
                return feature
    return None


def _write_dimensioned_cad_glb(plan: CADPlanResponse, output_path: Path) -> None:
    try:
        import trimesh
    except Exception as exc:  # pragma: no cover - optional CAD export dependency
        raise HTTPException(status_code=500, detail=f"CAD GLB export requires trimesh: {exc}") from exc
    width = max(plan.width * plan.scale_to_meters, 1e-6)
    height = max(plan.height * plan.scale_to_meters, 1e-6)
    depth = max(plan.depth * plan.scale_to_meters, 1e-6)
    cut_feature = _primary_through_hole(plan)
    if plan.primitive == "cylinder":
        mesh = trimesh.creation.cylinder(radius=width / 2.0, height=depth, sections=96)
        # Cylinder axis is z; place as front-view extrusion.
        mesh.apply_translation([0, 0, depth / 2.0])
    elif cut_feature is not None:
        radius = max((cut_feature.diameter or 0) * plan.scale_to_meters / 2.0, 1e-6)
        mesh = _centered_rect_with_circular_hole_mesh(width, height, depth, radius)
    else:
        mesh = trimesh.creation.box(extents=[width, depth, height])
        mesh.apply_translation([0, depth / 2.0, 0])
    mesh.metadata.update({
        "generator": "TasteCode CAD technical drawing parser",
        "units": plan.units,
        "width": plan.width,
        "height": plan.height,
        "depth": plan.depth,
        "dimension_scale_to_meters": plan.scale_to_meters,
        "features": [feature.model_dump() for feature in plan.features],
        "assumptions": plan.assumptions,
    })
    scene = trimesh.Scene()
    scene.add_geometry(mesh, node_name="dimension_preserved_mesh")
    scene.export(str(output_path), file_type="glb")


@app.on_event("startup")
async def startup() -> None:  # pragma: no cover - integration behavior
    if settings.autoload:
        await engine.load()
    if settings.ocr_autoload:
        await ocr_engine.load()


@app.get("/", response_class=HTMLResponse)
def root() -> str:
    return """
    <html><body>
      <h1>TRELLIS.2 Image-to-3D Service</h1>
      <p>POST <code>/generate</code> with multipart field <code>image</code>.</p>
      <p>POST <code>/ocr</code> with multipart field <code>image</code> to extract drawing text/dimensions using baidu/Unlimited-OCR.</p>
      <p>POST <code>/cad-generate</code> to OCR, parse dimensions, and generate a dimension-preserving CAD-style GLB.</p>
      <p>Use <code>/health</code> for readiness and <code>/files/{filename}</code> for generated GLB downloads.</p>
    </body></html>
    """


@app.get("/health", response_model=HealthResponse)
def health() -> HealthResponse:
    return HealthResponse(
        ok=True,
        loaded=engine.loaded,
        model=settings.model,
        cuda=engine.cuda_available(),
        device=settings.device,
        output_dir=str(settings.output_dir),
        load_error=engine.load_error,
        ocr_loaded=ocr_engine.loaded,
        ocr_model=settings.ocr_model,
        ocr_load_error=ocr_engine.load_error,
        note="Models load lazily on /generate and /ocr. TRELLIS.2 and Unlimited-OCR require Linux, CUDA, and their Hugging Face dependencies.",
    )


@app.post("/generate", response_model=GenerateResponse)
async def generate(
    image: UploadFile = File(...),
    resolution: int = Form(512),
    randomize_seed: str = Form("false"),
    seed: int = Form(0),
    decimation_target: int = Form(500000),
    texture_size: int = Form(2048),
    preset: Optional[str] = Form(None),
    ss_guidance_strength: Optional[float] = Form(None),
    ss_guidance_rescale: Optional[float] = Form(None),
    ss_sampling_steps: Optional[int] = Form(None),
    ss_rescale_t: Optional[float] = Form(None),
    shape_slat_guidance_strength: Optional[float] = Form(None),
    shape_slat_guidance_rescale: Optional[float] = Form(None),
    shape_slat_sampling_steps: Optional[int] = Form(None),
    shape_slat_rescale_t: Optional[float] = Form(None),
    tex_slat_guidance_strength: Optional[float] = Form(None),
    tex_slat_guidance_rescale: Optional[float] = Form(None),
    tex_slat_sampling_steps: Optional[int] = Form(None),
    tex_slat_rescale_t: Optional[float] = Form(None),
) -> GenerateResponse:
    _pipeline_type_for_resolution(resolution)
    decimation_target = _positive_int(decimation_target, "decimation_target", maximum=16777216)
    texture_size = _positive_int(texture_size, "texture_size", maximum=8192)
    upload = await image.read()
    if not upload:
        raise HTTPException(status_code=400, detail="image is required")
    if len(upload) > settings.max_upload_mb * 1024 * 1024:
        raise HTTPException(status_code=413, detail=f"image exceeds {settings.max_upload_mb} MB")

    suffix = Path(image.filename or "image.png").suffix or ".png"
    input_path = settings.output_dir / f"input_{uuid.uuid4().hex}{suffix}"
    input_path.write_bytes(upload)
    try:
        sampler_kwargs = _sampler_params(
            ss_guidance_strength=ss_guidance_strength,
            ss_guidance_rescale=ss_guidance_rescale,
            ss_sampling_steps=ss_sampling_steps,
            ss_rescale_t=ss_rescale_t,
            shape_slat_guidance_strength=shape_slat_guidance_strength,
            shape_slat_guidance_rescale=shape_slat_guidance_rescale,
            shape_slat_sampling_steps=shape_slat_sampling_steps,
            shape_slat_rescale_t=shape_slat_rescale_t,
            tex_slat_guidance_strength=tex_slat_guidance_strength,
            tex_slat_guidance_rescale=tex_slat_guidance_rescale,
            tex_slat_sampling_steps=tex_slat_sampling_steps,
            tex_slat_rescale_t=tex_slat_rescale_t,
        )
        return await engine.generate(
            input_path,
            resolution=resolution,
            seed=seed,
            randomize_seed=_parse_bool(randomize_seed),
            decimation_target=decimation_target,
            texture_size=texture_size,
            preset=preset,
            **sampler_kwargs,
        )
    finally:
        try:
            input_path.unlink()
        except FileNotFoundError:
            pass


def _stringify_ocr_result(result: Any) -> str:
    if result is None:
        return ""
    if isinstance(result, str):
        return result
    if isinstance(result, dict):
        for key in ("text", "result", "content", "response", "answer"):
            value = result.get(key)
            if isinstance(value, str):
                return value
        return str(result)
    if isinstance(result, (list, tuple)):
        return "\n".join(_stringify_ocr_result(item) for item in result if item is not None)
    return str(result)


def _collect_ocr_files(run_dir: Path) -> list[str]:
    if not run_dir.exists():
        return []
    return [str(path.relative_to(settings.ocr_output_dir)) for path in sorted(run_dir.rglob("*")) if path.is_file()]


def _read_best_ocr_text(run_dir: Path) -> str:
    candidates = sorted(
        [path for path in run_dir.rglob("*") if path.is_file() and path.suffix.lower() in {".md", ".txt", ".json"}],
        key=lambda path: path.stat().st_size,
        reverse=True,
    )
    for path in candidates:
        try:
            return path.read_text(encoding="utf-8", errors="replace")
        except Exception:
            continue
    return ""


@app.post("/ocr", response_model=OCRResponse)
async def ocr(
    image: UploadFile = File(...),
    prompt: str = Form("document parsing. Extract all visible text, dimensions, units, arrows, labels, title blocks, and geometric notes from this technical drawing. Return structured markdown."),
    mode: str = Form("gundam"),
    max_length: int = Form(32768),
    save_results: str = Form("true"),
) -> OCRResponse:
    if mode not in {"gundam", "base"}:
        raise HTTPException(status_code=400, detail="mode must be gundam or base")
    max_length = _positive_int(max_length, "max_length", maximum=65536)
    upload = await image.read()
    if not upload:
        raise HTTPException(status_code=400, detail="image is required")
    if len(upload) > settings.max_upload_mb * 1024 * 1024:
        raise HTTPException(status_code=413, detail=f"image exceeds {settings.max_upload_mb} MB")
    suffix = Path(image.filename or "image.png").suffix or ".png"
    input_path = settings.output_dir / f"ocr_input_{uuid.uuid4().hex}{suffix}"
    input_path.write_bytes(upload)
    try:
        return await ocr_engine.extract(
            input_path,
            prompt=prompt,
            mode=mode,
            max_length=max_length,
            save_results=_parse_bool(save_results),
        )
    finally:
        try:
            input_path.unlink()
        except FileNotFoundError:
            pass



@app.post("/cad-generate", response_model=CADGenerateResponse)
async def cad_generate(
    image: UploadFile = File(...),
    prompt: str = Form("document parsing. Extract all visible text, dimensions, units, arrows, labels, title blocks, tolerances, geometric notes, and view names from this technical drawing. Return structured markdown with a Dimensions table and unresolved ambiguities."),
    mode: str = Form("base"),
    max_length: int = Form(32768),
    default_depth: float = Form(10.0),
    default_unit: str = Form("mm"),
) -> CADGenerateResponse:
    started = time.monotonic()
    if mode not in {"gundam", "base"}:
        raise HTTPException(status_code=400, detail="mode must be gundam or base")
    if default_depth <= 0:
        raise HTTPException(status_code=400, detail="default_depth must be positive")
    default_unit = _canonical_unit(default_unit)
    if default_unit not in _UNIT_TO_METERS:
        raise HTTPException(status_code=400, detail="default_unit must be mm, cm, m, or in")
    max_length = _positive_int(max_length, "max_length", maximum=65536)
    upload = await image.read()
    if not upload:
        raise HTTPException(status_code=400, detail="image is required")
    if len(upload) > settings.max_upload_mb * 1024 * 1024:
        raise HTTPException(status_code=413, detail=f"image exceeds {settings.max_upload_mb} MB")
    suffix = Path(image.filename or "image.png").suffix or ".png"
    input_path = settings.output_dir / f"cad_input_{uuid.uuid4().hex}{suffix}"
    input_path.write_bytes(upload)
    try:
        ocr_result = await ocr_engine.extract(
            input_path,
            prompt=prompt,
            mode=mode,
            max_length=max_length,
            save_results=True,
        )
        plan = _parse_drawing_dimensions(ocr_result.text, default_depth=default_depth, default_unit=default_unit)
        filename = f"cad_dimensioned_{uuid.uuid4().hex}.glb"
        output_path = settings.output_dir / filename
        await asyncio.to_thread(_write_dimensioned_cad_glb, plan, output_path)
        elapsed = round(time.monotonic() - started, 3)
        return CADGenerateResponse(
            ok=True,
            filename=filename,
            glb_url=f"/files/{filename}",
            elapsed_seconds=elapsed,
            plan=plan,
            ocr=ocr_result,
        )
    finally:
        try:
            input_path.unlink()
        except FileNotFoundError:
            pass


def _sampler_params(**values: Any) -> dict[str, dict[str, Any]]:
    def pick(prefix: str) -> dict[str, Any]:
        out: dict[str, Any] = {}
        for suffix, upstream_key in {
            "guidance_strength": "guidance_strength",
            "guidance_rescale": "guidance_rescale",
            "sampling_steps": "steps",
            "rescale_t": "rescale_t",
        }.items():
            value = values.get(f"{prefix}_{suffix}")
            if value is not None:
                out[upstream_key] = value
        return out

    return {
        "sparse_structure_sampler_params": pick("ss"),
        "shape_slat_sampler_params": pick("shape_slat"),
        "tex_slat_sampler_params": pick("tex_slat"),
    }


@app.get("/files/{filename}")
def files(filename: str) -> FileResponse:
    if "/" in filename or ".." in filename:
        raise HTTPException(status_code=400, detail="invalid filename")
    path = settings.output_dir / filename
    if not path.exists() or path.suffix.lower() != ".glb":
        raise HTTPException(status_code=404, detail="file not found")
    return FileResponse(path, media_type="model/gltf-binary", filename=filename)

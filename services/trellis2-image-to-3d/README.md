# TRELLIS.2 Image-to-3D Service

FastAPI wrapper for Microsoft's upstream [`microsoft/TRELLIS.2`](https://github.com/microsoft/TRELLIS.2) image-to-3D pipeline.

The TasteCode web UI talks to this service through the Go reverse proxy at `/api/trellis/*`.

## Upstream alignment

This service follows the current TRELLIS.2 repo examples:

- model: `microsoft/TRELLIS.2-4B`
- pipeline: `trellis2.pipelines.Trellis2ImageTo3DPipeline`
- resolutions:
  - `512` -> upstream pipeline type `512`
  - `1024` -> upstream pipeline type `1024_cascade`
  - `1536` -> upstream pipeline type `1536_cascade`
- GLB export: `o_voxel.postprocess.to_glb(...)`
- export defaults compatible with upstream demo:
  - `decimation_target=500000`
  - `texture_size=2048`
- high-quality export used by the upstream README and TasteCode technical drawing preset:
  - `decimation_target=1000000+`
  - `texture_size=4096`
  - `resolution=1536`

TRELLIS.2 requires Linux, CUDA, a large NVIDIA GPU, and the upstream repository dependencies. The service intentionally imports TRELLIS.2 lazily so `/health` works before the 4B model is loaded.

## Install on the GPU host

```bash
git clone -b main https://github.com/microsoft/TRELLIS.2.git --recursive
cd TRELLIS.2
. ./setup.sh --new-env --basic --flash-attn --nvdiffrast --nvdiffrec --cumesh --o-voxel --flexgemm
```

Then install this service's lightweight API dependencies into the same environment:

```bash
cd /path/to/taste-code/services/trellis2-image-to-3d
pip install -r requirements.txt
cp .env.example .env
```

Make sure the upstream `TRELLIS.2` repo is importable, for example:

```bash
export PYTHONPATH=/path/to/TRELLIS.2:/path/to/TRELLIS.2/o-voxel:$PYTHONPATH
```

## Run

```bash
cd services/trellis2-image-to-3d
uvicorn app.main:app --host 0.0.0.0 --port 7861 --timeout-keep-alive 300
```

Health:

```bash
curl http://192.168.100.103:7861/health
```

Generate a GLB:

```bash
curl -X POST http://192.168.100.103:7861/generate \
  -F image=@drawing.png \
  -F resolution=1536 \
  -F randomize_seed=false \
  -F seed=0 \
  -F decimation_target=1500000 \
  -F texture_size=4096 \
  -F preset=technicalDrawingHighAccuracy
```

Response:

```json
{
  "ok": true,
  "seed": 0,
  "filename": "trellis_....glb",
  "glb_url": "/files/trellis_....glb",
  "elapsed_seconds": 60.0,
  "model": "microsoft/TRELLIS.2-4B",
  "resolution": 1536,
  "pipeline_type": "1536_cascade",
  "decimation_target": 1500000,
  "texture_size": 4096,
  "preset": "technicalDrawingHighAccuracy"
}
```

Download:

```bash
curl -o output.glb http://192.168.100.103:7861/files/trellis_....glb
```

## TasteCode proxy

The Go web UI proxy defaults to:

```text
TASTECODE_TRELLIS_API_BASE=http://192.168.100.103:7861
```

Override if needed:

```bash
export TASTECODE_TRELLIS_API_BASE=http://gpu-host:7861
```

Then the Flutter UI can use:

```text
/api/trellis
```

## Technical design drawing settings

For design drawings like orthographic sketches/blueprints, use the TasteCode UI preset **Technical drawing · high accuracy** or send:

```text
resolution=1536
randomize_seed=false
seed=0
decimation_target=1500000
texture_size=4096
preset=technicalDrawingHighAccuracy
```

For best results: crop noisy title blocks/backgrounds, use a single object, use high contrast line art, and prefer orthographic front/side/top views. The output is AI-estimated geometry, not dimension-certified CAD.

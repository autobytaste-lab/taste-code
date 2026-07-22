from __future__ import annotations

import struct
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from fastapi.testclient import TestClient

from app import main


_MINIMAL_PNG = (
    b"\x89PNG\r\n\x1a\n"
    b"\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89"
    b"\x00\x00\x00\rIDATx\x9cc\xf8\xff\xff?\x00\x05\xfe\x02\xfeA\xd1\xe2\x1d"
    b"\x00\x00\x00\x00IEND\xaeB`\x82"
)


def _write_test_png(path: Path) -> None:
    path.write_bytes(_MINIMAL_PNG)


def _minimal_glb() -> bytes:
    json_chunk = b'{"asset":{"version":"2.0"}}   '
    length = 12 + 8 + len(json_chunk)
    return (
        b"glTF"
        + struct.pack("<II", 2, length)
        + struct.pack("<I4s", len(json_chunk), b"JSON")
        + json_chunk
    )


class FakeEngine:
    loaded = True
    load_error = ""

    def cuda_available(self) -> bool:
        return False

    async def generate(self, image_path, **kwargs):
        filename = "trellis_test.glb"
        (main.settings.output_dir / filename).write_bytes(_minimal_glb())
        return main.GenerateResponse(
            ok=True,
            seed=kwargs["seed"],
            filename=filename,
            glb_url=f"/files/{filename}",
            elapsed_seconds=0.01,
            model=main.settings.model,
            resolution=kwargs["resolution"],
            pipeline_type=main._pipeline_type_for_resolution(kwargs["resolution"]),
            decimation_target=kwargs["decimation_target"],
            texture_size=kwargs["texture_size"],
            preset=kwargs.get("preset"),
        )


class Trellis2ApiContractTest(unittest.TestCase):
    def test_health_contract(self) -> None:
        client = TestClient(main.app)
        response = client.get("/health")
        self.assertEqual(response.status_code, 200)
        data = response.json()
        self.assertIs(data["ok"], True)
        self.assertEqual(data["model"], "microsoft/TRELLIS.2-4B")
        self.assertIn("loaded", data)

    def test_generate_contract_without_loading_model(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            tmp_path = Path(tmp)
            image_path = tmp_path / "input.png"
            _write_test_png(image_path)

            patched_settings = main.Settings(
                model=main.settings.model,
                device=main.settings.device,
                output_dir=tmp_path,
                max_upload_mb=main.settings.max_upload_mb,
                autoload=main.settings.autoload,
            )
            with patch.object(main, "settings", patched_settings), patch.object(
                main, "engine", FakeEngine()
            ):
                client = TestClient(main.app)
                with image_path.open("rb") as handle:
                    response = client.post(
                        "/generate",
                        files={"image": ("input.png", handle, "image/png")},
                        data={
                            "resolution": "1536",
                            "randomize_seed": "false",
                            "seed": "0",
                            "decimation_target": "1500000",
                            "texture_size": "4096",
                            "preset": "technicalDrawingHighAccuracy",
                        },
                    )
                self.assertEqual(response.status_code, 200, response.text)
                data = response.json()
                self.assertIs(data["ok"], True)
                self.assertEqual(data["pipeline_type"], "1536_cascade")
                self.assertEqual(data["glb_url"], "/files/trellis_test.glb")

                glb = client.get(data["glb_url"])
                self.assertEqual(glb.status_code, 200)
                self.assertEqual(glb.content[:4], b"glTF")

    def test_rejects_invalid_resolution(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            image_path = Path(tmp) / "input.png"
            _write_test_png(image_path)
            client = TestClient(main.app)
            with image_path.open("rb") as handle:
                response = client.post(
                    "/generate",
                    files={"image": ("input.png", handle, "image/png")},
                    data={"resolution": "2048"},
                )
            self.assertEqual(response.status_code, 400)


if __name__ == "__main__":
    unittest.main()

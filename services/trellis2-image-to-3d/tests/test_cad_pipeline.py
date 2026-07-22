from pathlib import Path
import importlib.util
import sys
from pathlib import Path


def load_app_module():
    path = Path(__file__).resolve().parents[1] / "app" / "main.py"
    spec = importlib.util.spec_from_file_location("trellis_app_main", path)
    module = importlib.util.module_from_spec(spec)
    sys.modules["trellis_app_main"] = module
    assert spec.loader is not None
    spec.loader.exec_module(module)
    return module


def test_parse_drawing_dimensions_preserves_explicit_width_height_depth():
    app = load_app_module()
    plan = app._parse_drawing_dimensions(
        "Dimensions table: width 120 mm, height 80 mm, thickness 12 mm, Ø 30 mm hole",
        default_depth=10,
        default_unit="mm",
    )

    assert plan.units == "mm"
    assert plan.width == 120
    assert plan.height == 80
    assert plan.depth == 12
    assert plan.primitive == "box"
    assert plan.scale_to_meters == 0.001
    assert any(d.kind == "diameter" and d.value == 30 for d in plan.dimensions)


def test_parse_drawing_dimensions_uses_diameter_for_cylinder():
    app = load_app_module()
    plan = app._parse_drawing_dimensions(
        "Ø50 mm circular spacer, depth 8 mm",
        default_depth=10,
        default_unit="mm",
    )

    assert plan.primitive == "cylinder"
    assert plan.width == 50
    assert plan.height == 50
    assert plan.depth == 8


def test_write_dimensioned_cad_glb(tmp_path):
    app = load_app_module()
    plan = app._parse_drawing_dimensions(
        "width 100 mm height 40 mm depth 20 mm",
        default_depth=10,
        default_unit="mm",
    )
    output = tmp_path / "part.glb"

    app._write_dimensioned_cad_glb(plan, output)

    assert output.exists()
    assert output.stat().st_size > 100
    assert output.read_bytes()[:4] == b"glTF"


def test_parse_drawing_features_detects_through_hole_and_slot():
    app = load_app_module()
    plan = app._parse_drawing_dimensions(
        "plate width 120 mm height 80 mm thickness 10 mm with 4x Ø6 mm holes and slot 30 x 8 mm",
        default_depth=10,
        default_unit="mm",
    )

    assert any(f.type == "through_hole" and f.count == 4 and f.diameter == 6 for f in plan.features)
    assert any(f.type == "slot" and f.width == 30 and f.height == 8 for f in plan.features)


def test_write_dimensioned_cad_glb_with_center_hole(tmp_path):
    app = load_app_module()
    plan = app._parse_drawing_dimensions(
        "plate width 100 mm height 60 mm depth 8 mm with Ø20 mm hole",
        default_depth=10,
        default_unit="mm",
    )
    output = tmp_path / "plate_with_hole.glb"

    app._write_dimensioned_cad_glb(plan, output)

    assert output.exists()
    assert output.stat().st_size > 100
    assert output.read_bytes()[:4] == b"glTF"

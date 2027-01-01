"""Render one source at build time. Never load an address from the document."""
from pathlib import Path
from urllib.request import Request, urlopen

def on_post_build(config, **kwargs):
    scene = Path(__file__).with_name("office.yaml").read_bytes()
    site = Path(config["site_dir"])
    (site / "office.yaml").write_bytes(scene)
    for view, name in (("top", "plan"), ("iso", "equipment")):
        request = Request("http://127.0.0.1:8000/isotopo/svg?projection=" + view,
                          data=scene, headers={"Content-Type": "text/plain"})
        with urlopen(request, timeout=20) as response:
            if response.headers.get_content_type() != "image/svg+xml":
                raise ValueError("Expected an SVG from Kroki")
            (site / (name + ".svg")).write_bytes(response.read())

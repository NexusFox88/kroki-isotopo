"""Render one source at build time. Never load an address from the document."""
from pathlib import Path
from urllib.request import Request, urlopen

import yaml
from mkdocs.structure.files import File


def on_files(files, config, **kwargs):
    scene = Path(__file__).with_name("office.yaml").read_bytes()
    files.append(File.generated(config, "office.yaml", content=scene))
    for view, name in (("top", "plan"), ("iso", "equipment")):
        request = Request("http://127.0.0.1:8000/isotopo/svg?projection=" + view,
                          data=scene, headers={"Content-Type": "text/plain"})
        with urlopen(request, timeout=20) as response:
            if response.headers.get_content_type() != "image/svg+xml":
                raise ValueError("Expected an SVG from Kroki")
            files.append(File.generated(config, name + ".svg", content=response.read()))
    # Build the handoff text from the exact bytes submitted for both drawings.
    model = yaml.safe_load(scene)["nodes"]["scene"]
    names = {p["id"]: p.get("label") or p["id"] for p in model["parts"]}
    config.extra["routes"] = [
        (c["label"], names[c["from"].split(".")[0]], names[c["to"].split(".")[0]])
        for c in model["connectors"] if c.get("label")
    ]
    # The handoff depends on the YAML as well as the Markdown. MkDocs skips
    # disk-backed pages by mtime in dirty builds, so make this page in-memory.
    index = files.get_file_from_path("index.md")
    index.content_bytes = Path(index.abs_src_path).read_bytes()
    return files

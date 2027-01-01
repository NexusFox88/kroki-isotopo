"""Exercise a private, disposable Compose project, including gateway restart."""
from argparse import ArgumentParser
from collections import Counter
from zipfile import ZIP_DEFLATED, ZipFile, ZipInfo
import yaml
from pathlib import Path
from hashlib import sha256
import socket
import subprocess
from shutil import copytree, ignore_patterns
from tempfile import TemporaryDirectory
from time import monotonic, sleep
from urllib.request import Request, urlopen
from urllib.error import HTTPError
from xml.etree import ElementTree as ET

def post(route, data, projection=None):
    url = "http://127.0.0.1:8000/" + route + "/svg"
    if projection:
        url += "?projection=" + projection
    with urlopen(Request(url, data=data, headers={"Content-Type":"text/plain"}), timeout=20) as r:
        assert r.headers.get_content_type() == "image/svg+xml"
        return r.read()

def wait(route, data):
    until = monotonic() + 120
    while True:
        try:
            return post(route, data)
        except (OSError, HTTPError):
            if monotonic() >= until:
                raise
            sleep(2)

def check_view(source, svg, port):
    scene = yaml.safe_load(source)["nodes"]["scene"]
    root = ET.fromstring(svg)
    devices = Counter(e.get("data-part-id") for e in root.iter() if "data-part-id" in e.attrib)
    cables = Counter((e.get("data-from"), e.get("data-to"))
                     for e in root.iter() if "data-connector" in e.attrib)
    expected = Counter((c["from"].split(".")[0], c["to"].split(".")[0])
                       for c in scene["connectors"])
    assert devices == Counter(part["id"] for part in scene["parts"])
    assert cables == expected
    labels = [e.text for e in root.findall(".//{*}text") if (e.text or "").startswith("C17")]
    assert labels == ["C17 · " + port], labels
    return devices, cables

def check_sheet(read, source, equipment, port, previous):
    assert read("office.yaml") == source
    assert read("equipment.svg") == equipment
    assert read("sheet.css")
    html = read("index.html").decode("utf-8")
    assert f"C17 · {port}" in html and f"C17 · {previous}" not in html
    assert f"Access {port[0]} → Build 02" in html and f"Access {previous[0]} →" not in html
    for name in ("office.yaml", "plan.svg", "equipment.svg"):
        assert f'href="{name}"' in html
    plan = read("plan.svg")
    assert b'data-projection="top"' in plan
    assert check_view(source, plan, port) == check_view(source, equipment, port)


def build_sheet(folder, source, equipment, port, previous, *, dirty=False):
    mode = "--dirty" if dirty else "--strict"
    subprocess.run(["mkdocs", "build", mode, "-f", folder/"mkdocs.yml"], check=True)
    check_sheet(lambda name: (folder/"site"/name).read_bytes(), source, equipment, port, previous)


def check_preview(folder, before, old, after, new):
    # Exercise a save with no changes to the Markdown, as an editor would.
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        addr = f"127.0.0.1:{sock.getsockname()[1]}"

    def read(name):
        with urlopen(f"http://{addr}/{name}", timeout=5) as response:
            return response.read()

    def expect(source, equipment, port, previous):
        until = monotonic() + 45
        while True:
            if server.poll() is not None:
                raise RuntimeError("MkDocs preview stopped")
            try:
                if read("office.yaml") == source:
                    break
            except OSError:
                pass  # Server may still be starting.
            if monotonic() >= until:
                raise TimeoutError(f"Preview did not pick up {port}")
            sleep(0.25)
        check_sheet(read, source, equipment, port, previous)

    with subprocess.Popen(["mkdocs", "serve", "--dirty", "--dev-addr", addr,
                           "-f", folder/"mkdocs.yml"]) as server:
        try:
            expect(before, old, "A08", "B08")
            (folder/"office.yaml").write_bytes(after)
            expect(after, new, "B08", "A08")
        finally:
            server.terminate()
    print("Live preview refreshed the caption, both diagrams and YAML after a cable move.")


def handoff(before, after):
    # Copy only reviewed files. Never include local build output, env files,
    # absolute paths or timestamps in the public package.
    names = ("index.html", "sheet.css", "office.yaml", "plan.svg", "equipment.svg")
    files = {name: Path(name) for name in ("LICENSE", "FONT-LICENSE.txt")}
    for name, site in (("before", before), ("after", after)):
        files.update({f"{name}/{item}": site/item for item in names})
    with ZipFile("wiring-handoff.zip", "w") as bundle:
        for name, path in sorted(files.items()):
            info = ZipInfo(name)
            info.external_attr = 0o100644 << 16
            bundle.writestr(info, path.read_bytes(), compress_type=ZIP_DEFLATED)


parser = ArgumentParser(description=__doc__)
parser.add_argument("--handoff", action="store_true",
                    help="Write both verified sites to wiring-handoff.zip")
args = parser.parse_args()
before = Path("examples/before.yaml").read_bytes()
scene = Path("examples/office.yaml").read_bytes()
d2 = b"client -> api"
wait("d2", d2)
started = monotonic()
first = wait("isotopo", scene)
print(f"Gateway D2 ready to first isotopo response: {monotonic()-started:.2f}s")
old = post("isotopo", before)
devices, cables = check_view(scene, first, "B08")
old_devices, old_cables = check_view(before, old, "A08")
assert devices == old_devices and sum(devices.values()) == 9
assert cables - old_cables == Counter({("sw_b", "build"): 1})
assert old_cables - cables == Counter({("sw_a", "build"): 1})
assert sum(cables.values()) == 9
old_plan = post("isotopo", before, "top")
assert b'data-projection="top"' in old_plan
assert check_view(before, old_plan, "A08") == (devices, old_cables)
for port, source, equipment in (("A08", before, old), ("B08", scene, first)):
    for projection in ("iso", "top"):
        started = monotonic()
        views = [post("isotopo", source, projection) for _ in range(3)]
        assert views[0] == views[1] == views[2]
        if projection == "iso":
            assert views[0] == equipment
        else:
            assert b'data-projection="top"' in views[0]
        check_view(source, views[0], port)
        print(f"{port} {projection} 3 identical renders, {(monotonic()-started)/3:.3f}s mean, "
              f"{len(views[0])} bytes, SHA256 {sha256(views[0]).hexdigest()}")
for source in (b"nodes: [", b"image: file:///etc/passwd", b"label: https://example.org", b"a" * 270000):
    try:
        post("isotopo", source)
    except HTTPError as e:
        assert 400 <= e.code < 500, e.code
    else:
        raise AssertionError("unsafe or malformed input accepted")
subprocess.run(["docker","compose","restart","kroki"],check=True)
assert wait("isotopo", scene) == first
# Rebuild both versions without editing the checkout.
with TemporaryDirectory() as tmp:
    folder = copytree("examples", Path(tmp)/"examples", ignore=ignore_patterns("site", "__pycache__"))
    (folder/"office.yaml").write_bytes(before)
    build_sheet(folder, before, old, "A08", "B08")
    (folder/"office.yaml").write_bytes(scene)
    build_sheet(folder, scene, first, "B08", "A08", dirty=True)
    (folder/"office.yaml").write_bytes(before)
    build_sheet(folder, before, old, "A08", "B08", dirty=True)
    build_sheet(Path("examples"), scene, first, "B08", "A08")
    if args.handoff:
        handoff(folder/"site", Path("examples/site"))
    check_preview(folder, before, old, scene, first)
subprocess.run(["docker","compose","stop","isotopo"],check=True)
assert ET.fromstring(post("d2", d2)).tag.endswith("svg")
print("Verified C17 A08 → B08, 9 devices and 9 edges per view, bad inputs, recovery, MkDocs views and D2 after removal.")

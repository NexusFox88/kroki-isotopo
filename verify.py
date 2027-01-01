"""Exercise a private, disposable Compose project, including gateway restart."""
from collections import Counter
import json
from pathlib import Path
import subprocess
from time import monotonic, sleep
from urllib.request import Request, urlopen
from urllib.error import HTTPError
from xml.etree import ElementTree as ET

def post(route, data):
    url = "http://127.0.0.1:8000/" + route + "/svg"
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

def facts(svg):
    root = ET.fromstring(svg)
    return Counter((e.get("data-from"), e.get("data-to")) for e in root.iter() if "data-connector" in e.attrib)

before = Path("examples/before.yaml").read_bytes()
scene = Path("examples/office.yaml").read_bytes()
d2 = b"client -> api"
wait("d2", d2)
first = wait("isotopo", scene)
old = post("isotopo", before)
assert b"C17" in first and "C17 · B08".encode() in first and "C17 · A08".encode() in old
assert facts(first) - facts(old) == Counter({("sw_b","build"):1})
assert facts(old) - facts(first) == Counter({("sw_a","build"):1})
assert sum(facts(first).values()) == 9
for source in (b"nodes: [", b"image: file:///etc/passwd", b"label: https://example.org", b"a" * 270000):
    try:
        post("isotopo", source)
    except HTTPError as e:
        assert 400 <= e.code < 500, e.code
    else:
        raise AssertionError("unsafe or malformed input accepted")
subprocess.run(["docker","compose","restart","kroki"],check=True)
assert wait("isotopo", scene) == first
subprocess.run(["mkdocs","build","-s","-f","examples/mkdocs.yml"],check=True)
site = Path("examples/site")
plan = (site/"plan.svg").read_bytes()
assert (site/"equipment.svg").read_bytes() == first
assert b'data-projection="top"' in plan and facts(plan) == facts(first)
assert "plan.svg" in (site/"index.html").read_text()
assert (site/"office.yaml").read_bytes() == scene
subprocess.run(["docker","compose","stop","isotopo"],check=True)
assert ET.fromstring(post("d2", d2)).tag.endswith("svg")
print("Verified C17 A08 → B08, 9 edges, bad inputs, recovery, MkDocs views and D2 after removal.")

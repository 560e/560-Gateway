"""Offline mirror regression with untrusted artifact responses."""
import hashlib
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile

os.environ["GW560_FETCH_PREFIXES"] = "https://bad.example.org/ https://good.example.org/"
sync = runpy.run_path("packaging/mirror.py")["sync"]


def simulate(tag, broken=False):
    items = {"install.sh": b"script", "560-install.run": b"binary"}
    for edition in ("armbian", "x86-64"):
        items[f"560-gateway-{tag[1:]}-{edition}.tar.gz"] = edition.encode()
    items["SHA256SUMS"] = "".join(
        f"{hashlib.sha256(b).hexdigest()}  {n}\n" for n, b in items.items()).encode()
    assets = [{"name": n, "size": len(b), "state": "uploaded",
               "digest": "sha256:" + hashlib.sha256(b).hexdigest()} for n, b in items.items()]

    def fetch(url, path, limit):
        if path.name == "api":
            path.write_text(json.dumps([dict(tag_name=tag, prerelease="-alpha." in tag,
                                              draft=False, assets=assets)]))
        elif url.startswith("https://github.com/"):
            raise subprocess.CalledProcessError(28, "curl")
        elif broken or url.startswith("https://bad.example.org/"):
            path.write_bytes(b"untrusted")
        else:
            path.write_bytes(items[path.name])

    sync.__globals__["fetch"] = fetch
    with tempfile.TemporaryDirectory(dir=".") as tmp:
        sync(Path(tmp))


with tempfile.TemporaryDirectory() as base:
    os.chdir(base)
    simulate("v1.0.0-alpha.9")
    simulate("v1.0.0-alpha.10")
    simulate("v1.0.0-alpha.10")
    for tag in ["v1.0.0-alpha.9", "v1.0.0-alpha.11"]:
        try:
            simulate(tag, broken=True)
        except ValueError:
            pass
        else:
            raise AssertionError(tag)
    assert os.readlink("latest") == "v1.0.0-alpha.10"
    assert not Path("v1.0.0-alpha.11").exists()
    simulate("v1.0.0")
    assert os.readlink("latest") == "v1.0.0"

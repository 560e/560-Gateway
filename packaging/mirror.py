"""Run as the mirror user from the download root. Never executes artifacts."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

API = "https://api.github.com/repos/560e/560-Gateway/releases"


def fetch(url, dest, limit):
    subprocess.run(["curl", "-fsSL", "--proto", "=https", "--speed-time", "20", "--speed-limit", "4096",
                    "--connect-timeout", "6", "--max-time", "900",
                    "--max-filesize", str(limit), "-o", str(dest), url], check=True)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def version(tag):
    m = re.fullmatch(r"v(\d+)\.(\d+)\.(\d+)(?:-alpha\.(\d+))?", tag)
    if m:
        a, b, c, alpha = m.groups()
        return (alpha is None, int(a), int(b), int(c), int(alpha or 0))


def sync(tmp):
    fetch(API + "?per_page=100", tmp / "api", 8000000)
    releases = {r["tag_name"]: r for r in json.loads((tmp / "api").read_bytes())
                if not r["draft"] and version(r["tag_name"])
                and r["prerelease"] == ("-alpha." in r["tag_name"])}
    tag = max(releases, key=version)
    link = Path("latest")
    if link.is_symlink() and version(os.readlink(link)) > version(tag):
        raise ValueError("Refusing rollback")
    assets = {a["name"]: a for a in releases[tag]["assets"]}
    names = ["install.sh", "560-install.run", "SHA256SUMS"] + [
        f"560-gateway-{tag[1:]}-{edition}.tar.gz" for edition in ("armbian", "x86-64")]
    target = Path(tag)
    stage = tmp / tag
    stage.mkdir(mode=0o755)
    def verify_asset(name):
        asset = assets[name]
        if asset["state"] != "uploaded" or not re.fullmatch("sha256:[0-9a-f]{64}", asset["digest"]):
            raise ValueError(name)
        path = (target if target.exists() else stage) / name
        seed = Path(".incoming") / tag / name
        if not target.exists() and seed.is_file() and "sha256:" + digest(seed) == asset["digest"]:
            shutil.copyfile(seed, path)
            path.chmod(0o644)
        elif not target.exists():
            url = f"https://github.com/560e/560-Gateway/releases/download/{tag}/{name}"
            for prefix in [""] + [p.rstrip("/") + "/" for p in
                                 os.getenv("GW560_FETCH_PREFIXES", "").split() if p.startswith("https://")]:
                try:
                    fetch(prefix + url, path, min(asset["size"], 128 * 1024 * 1024))
                except subprocess.CalledProcessError:
                    continue
                if "sha256:" + digest(path) == asset["digest"]:
                    break
            else:
                raise ValueError("No verified download for " + name)
            path.chmod(0o644)
        if path.stat().st_size != asset["size"] or "sha256:" + digest(path) != asset["digest"]:
            raise ValueError("Invalid asset " + name)
    with ThreadPoolExecutor(max_workers=3) as pool:
        list(pool.map(verify_asset, names))
    if not target.exists():
        manifest = (stage / "SHA256SUMS").read_text().splitlines()
        if sorted(manifest) != sorted(f"{digest(stage / n)}  {n}" for n in names if n != "SHA256SUMS"):
            raise ValueError("Manifest mismatch")
        stage.rename(target)
    (tmp / "link").symlink_to(tag)
    (tmp / "link").replace(link)
    print(tag, "verified")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory(dir=".") as directory:
        sync(Path(directory))

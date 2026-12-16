#!/usr/bin/env bash
# Resolve official release metadata before downloading from an optional mirror.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
repo=560e/560-Gateway
curl -qfsSL --proto '=https' --max-time 60 --retry 2 \
  "https://api.github.com/repos/$repo/releases?per_page=100" -o releases.json
python3 - <<'PY' >selected
import json, re
versions = {}
for release in json.load(open("releases.json")):
    tag = release["tag_name"]
    match = re.fullmatch(r"v(\d+)\.(\d+)\.(\d+)(?:-alpha\.(\d+))?", tag)
    if not match or release["draft"] or release["prerelease"] != ("-alpha." in tag):
        continue
    a, b, c, alpha = match.groups()
    versions[alpha is None, int(a), int(b), int(c), int(alpha or 0)] = release
if not versions:
    raise SystemExit("未找到可用的发行版")
release = versions[max(versions)]
for asset in release["assets"]:
    if asset["name"] == "560-install.run" and asset["state"] == "uploaded":
        digest = asset.get("digest") or ""
        if re.fullmatch("sha256:[0-9a-f]{64}", digest):
            print(release["tag_name"], digest[7:])
            break
else:
    raise SystemExit("未找到带 SHA-256 摘要的安装包")
PY
read -r tag sum < selected
echo "560 Gateway $tag"
fetch() {
  curl -qfSL --proto '=https' --connect-timeout 10 --max-time 1200 \
    "$1/$tag/560-install.run" -o 560-install.run &&
    echo "$sum  560-install.run" | sha256sum -c -
}
if [[ -z "${GW560_MIRROR:-}" ]] || ! fetch "${GW560_MIRROR%/}"; then
  fetch "https://github.com/$repo/releases/download" || exit 1
fi
bash 560-install.run --upgrade "$@"

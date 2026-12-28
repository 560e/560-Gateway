#!/usr/bin/env bash
# Resolve official release metadata before downloading from an optional mirror.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
online=0
if [[ ${1:-} == --installed-only ]]; then
  [[ $EUID == 0 && $# == 1 ]] || exit 1
  online=1
  unset GW560_MIRROR
  set -- --skip-components
  [[ $(dpkg-query -W -f='${Status}' 560-gateway) == 'install ok installed' ]] ||
    { echo '网关安装状态异常，请先检查 dpkg --audit'; exit 1; }
  current=$(dpkg-query -W -f='${Version}' 560-gateway)
  echo "已安装 $current"
fi
work=$(mktemp -d /var/tmp/gw560-release.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
repo=560e/560-Gateway
curl -qfsSL --proto '=https' --proto-redir '=https' --connect-timeout 10 --max-filesize 8388608 --max-time 60 --retry 2 \
  "https://api.github.com/repos/$repo/releases?per_page=100" -o releases.json
python3 -I - <<'PY' >selected
import json, re
versions = {}
for release in json.load(open("releases.json")):
    tag = release["tag_name"]
    match = re.fullmatch(r"v([0-9]+)\.([0-9]+)\.([0-9]+)(?:-alpha\.([0-9]+))?", tag)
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
if (( online ));then
  target=$(echo "$tag" | sed 's/^v//;s/-alpha\./~alpha/')
  if ! dpkg --compare-versions "$current" lt "$target";then
    echo '没有可用的更高版本，保留现有版本和配置。'
    exit 0
  fi
  echo "下载并校验 $tag"
fi
fetch() {
  curl -qfsSL --proto '=https' --proto-redir '=https' --retry 2 --max-filesize 268435456 --connect-timeout 10 --max-time 1200 \
    "$1/$tag/560-install.run" -o 560-install.run &&
    echo "$sum  560-install.run" | sha256sum -c -
}
if [[ -z "${GW560_MIRROR:-}" ]] || ! fetch "${GW560_MIRROR%/}"; then
  fetch "https://github.com/$repo/releases/download" || exit 1
fi
if (( online ));then
  export GW560_TARGET_VERSION="$target"
fi
bash 560-install.run --upgrade "$@"
if (( online ));then
  echo "网关已升级至 $tag，原有配置已保留。"
fi

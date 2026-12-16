#!/bin/bash
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
umask 077
tmp=$(mktemp -d /var/tmp/gw560-online.XXXXXXXX)
trap 'rm -rf -- "$tmp"' EXIT
cd "$tmp"
file=560-install.run
fetch() {
  local url=$1
  shift
  curl -qfSL --proto '=https' --connect-timeout 8 --max-time 1200 --speed-limit 1024 --speed-time 20 "$@" "$url/$file" -o "$file" &&
    echo "@HASH@  $file" | sha256sum -c -
}
echo '五六零网关 @VERSION@'
if [[ -z "${GW560_MIRROR:-}" ]] || ! fetch "${GW560_MIRROR%/}/v@VERSION@"; then
  fetch 'https://github.com/560e/560-Gateway/releases/download/v@VERSION@' ||
    { echo '下载或校验失败，未执行安装' >&2; exit 1; }
fi
bash "$file" --upgrade "$@"

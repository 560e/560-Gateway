#!/usr/bin/env bash
# Called after a successful install, upgrade, or same-version repair.
set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
cd "$(dirname "$0")"
[[ $EUID == 0 ]]
# Run both installers independently, including on upgrades from single-component builds.
case ${1:-both} in
  both)
    result=0
    bash ./components.sh proxy-only || { echo '代理组件未就绪，可用 560 7 重试' >&2; result=1; }
    bash ./components.sh tailscale-only || { echo '组网组件未就绪，可用 560 8 重试' >&2; result=1; }
    exit "$result" ;;
  proxy-only|tailscale-only) ;;
  *) exit 1 ;;
esac
arch=$(dpkg --print-architecture)
case "$arch" in amd64|arm64|armhf) ;; *) exit 1;; esac
work=$(mktemp -d /var/tmp/gw560-components.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
fetch() {
  local url sha file
  read -r url sha < <(python3 - "$1" "$arch" <<'PY'
import json,sys
item=json.load(open("components.lock.json"))[sys.argv[1]]["linux"][sys.argv[2]]
print(item["url"],item["sha256"])
PY
  )
  [[ $sha =~ ^[a-f0-9]{64}$ && $url == https://* ]]
  file="${GW560_COMPONENT_DIR:-/var/cache/560-gateway}/${url##*/}"
  if [[ -f "$file" ]]; then
    cp -- "$file" "$work/$1"
  else
    curl -qfsSL --proto '=https' --proto-redir '=https' --connect-timeout 12 --retry 2 --max-time 600 "$url" -o "$work/$1"
  fi
  echo "$sha  $work/$1" | sha256sum -c -
}

if [[ $1 == proxy-only ]]; then
  bin=/usr/lib/560-gateway/mihomo
  if [[ ! -x "$bin" ]]; then
    fetch mihomo
    bash mihomo.sh "$work/mihomo"
  fi
  "$bin" -v
  exit 0
fi

cli=/usr/local/bin/tailscale
daemon=/usr/local/sbin/tailscaled
unit=/etc/systemd/system/tailscaled.service
defaults=/etc/default/tailscaled
if command -v tailscale >/dev/null && command -v tailscaled >/dev/null; then
  echo '保留已有 Tailscale 和管理权限'
  tailscale version
  exit 0
fi
if command -v tailscale >/dev/null || command -v tailscaled >/dev/null ||
   [[ -e "$unit" || -e "$defaults" || -e /var/lib/tailscale/tailscaled.state ]] ||
   systemctl cat tailscaled.service >/dev/null 2>&1; then
  echo '检测到已有 Tailscale 安装或身份，未覆盖，请检查客户端和服务文件。' >&2
  exit 1
fi
fetch tailscale
mv "$work/tailscale" "$work/ts.tgz"
tar -xzf "$work/ts.tgz" -C "$work" --strip-components=1 --no-same-owner
"$work/tailscaled" --version
sed "s|/usr/sbin/tailscaled|$daemon|g" "$work/systemd/tailscaled.service" >"$work/daemon.service"
rollback() {
  trap - ERR
  systemctl disable --now tailscaled.service || true
  rm -f -- "$unit" "$defaults" "$cli" "$daemon"
  systemctl daemon-reload
  exit 1
}
for path in "$unit" "$defaults" "$cli" "$daemon"; do [[ ! -e "$path" && ! -L "$path" ]]; done
trap rollback ERR
install -D -m755 "$work/tailscale" "$cli"
install -D -m755 "$work/tailscaled" "$daemon"
install -D -m644 "$work/systemd/tailscaled.defaults" "$defaults"
install -D -m644 "$work/daemon.service" "$unit"
systemctl daemon-reload
systemctl enable --now tailscaled.service
systemctl is-active --quiet tailscaled.service
touch /etc/560-gateway/manage-mesh
trap - ERR
echo 'Tailscale 已启动，尚未加入组网'

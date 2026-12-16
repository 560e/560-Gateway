#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ]
arch=$(dpkg --print-architecture)
read -r url sha < <(awk -v a="$arch" '$1==a {print $2,$3}' mihomo.lock)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
if [ -n "${1:-}" ]; then cp "$1" "$work/component.gz";else curl --proto '=https' --proto-redir '=https' -fsSL --max-time 600 "$url" -o "$work/component.gz";fi
echo "$sha  $work/component.gz" | sha256sum -c -
gzip -dc "$work/component.gz" > "$work/mihomo"
dst=/usr/lib/560-gateway/mihomo
[ ! -e "$dst" ] || { echo "已有专用内核，请在维护窗口复核"; exit 1; }
chmod 0755 "$work/mihomo"
"$work/mihomo" -v
install -m 0755 "$work/mihomo" "$dst.new"
mv -T "$dst.new" "$dst"
echo "已校验并安装专用 Mihomo，未启动代理。"

#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
arch=$(dpkg --print-architecture)
case "$arch" in amd64|arm64|armhf) ;; *) echo "架构不支持"; exit 1;; esac
test -r "560-gateway_1.0.0~alpha27_$arch.deb" || { echo "请下载与 $arch 对应的 x86-64 或 Armbian 版";exit 1; }
if [[ ${1:-} == --package-version ]];then
  dpkg-deb -f "560-gateway_1.0.0~alpha27_$arch.deb" Version
  exit 0
fi
. /etc/os-release
echo "$PRETTY_NAME $arch $(uname -r)"
if [ "$arch" = armhf ];then
 case "$(uname -m)" in armv7*|armv8*|aarch64) ;; *) echo "需要 ARMv7 或更高版本";exit 1;; esac
fi
if [ -r /etc/armbian-release ];then grep -E '^(BOARD|VERSION)=' /etc/armbian-release || true;fi
grep -E '^(MemTotal|MemAvailable):' /proc/meminfo
df -h /var
for name in tailscale mihomo ip nft ss; do command -v "$name" || echo "$name 未找到"; done
[ -c /dev/net/tun ] || echo "未找到 TUN，组网能力受限"
if command -v ip >/dev/null; then ip -4 route show; ip rule list; fi
if command -v ss >/dev/null; then ss -lntup | grep -E ':(56080|7890|9090|7893|53)\b' || true; fi
if [ "$(id -u)" = 0 ] && command -v nft >/dev/null; then nft list tables || true; fi
echo "安装网关并补齐 Mihomo 和 Tailscale，创建 gw560、gw560-proxy、gw560-dns，本机管理地址 127.0.0.1:56080。"
[ "${1:-}" != --preflight ] || exit 0
[ -d /run/systemd/system ] && [ "$(id -u)" = 0 ] || { echo "需 systemd 和 root";exit 1; }
deb=560-gateway_1.0.0~alpha27_$arch.deb
key=/etc/560-gateway/release.pub
if [ -e "$key" ] || [ -e "$deb.sig" ]; then
  test -s "$key" && test -s "$deb.sig" || { echo '缺少独立配置的公钥或安装包签名';exit 1; }
  openssl dgst -sha256 -verify "$key" -signature "$deb.sig" "$deb"
else
  echo '当前为未签名的本地 Alpha 包，需独立核对来源与摘要'
fi
sha=$(awk -v name="$deb" '$2==name {print $1}' SHA256SUMS)
[[ "$sha" =~ ^[0-9a-f]{64}$ ]]
echo "$sha  $deb" | sha256sum --check -
[ "$(dpkg-deb -f "$deb" Package)" = 560-gateway ]
[ "$(dpkg-deb -f "$deb" Version)" = 1.0.0~alpha27 ]
[ "$(dpkg-deb -f "$deb" Architecture)" = "$arch" ]
[ "$(df -Pk /var | awk 'END{print $4}')" -gt 153600 ]
[ "${1:-}" != --verify ] || exit 0
if ! dpkg-query -W -f='${Status}' 560-gateway 2>/dev/null | grep -q 'ok installed'; then
 if command -v ss >/dev/null && ss -lntH 'sport = :56080' | grep -q .; then echo '56080 端口已占用'; exit 1; fi
else
 current=$(dpkg-query -W -f='${Version}' 560-gateway)
 if [ "$current" != 1.0.0~alpha27 ] && [ "${GW560_UPGRADE:-}" != active ]; then echo "升级请使用 upgrade.sh 并提供旧版包";exit 1;fi
fi
if [ "${1:-}" != --yes ]; then read -rp '确认安装？[y/N] ' yn; [[ "$yn" = y ]] || exit 1;fi
if [ "${1:-}" = --yes ];then apt-get --no-remove -y install "./$deb";else apt-get install "./$deb";fi
systemctl is-active --quiet 560-gateway
if [[ ${GW560_UPGRADE:-} != active ]];then bash components.sh;fi
echo '读取初始化令牌请执行 sudo cat /var/lib/560-gateway/web/setup.token'

#!/usr/bin/env bash
# Build with packaging/oneclick-build.sh. The two verified archives follow the last line.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
fail() { echo "安装停止：$*" >&2; exit 1; }
install_deps() {
  # Only retry acquisition. Never replay a failed dpkg configuration step.
  if ! apt-get --download-only --no-remove -y install "$@"; then
    echo '依赖下载失败，正在刷新 APT 索引并重试一次…' >&2
    apt-get update || { echo '软件源更新失败，请检查网络、系统时间和 APT 源。' >&2; return 1; }
  fi
  apt-get --no-remove -y install "$@"
}
cache_package() {
  local cache
  cache=/var/cache/560-gateway
  install -d -m 0755 "$cache"
  install -m 0600 "$deb" "$cache/$deb"
  if [[ -f "$deb.sig" ]];then install -m 0600 "$deb.sig" "$cache/$deb.sig";fi
  sha256sum "$deb" > "$cache/$deb.sha256"
}
upgrade=0
check=0
components=1
lan_name=
for arg in "$@";do
  case "$arg" in
    --upgrade) upgrade=1 ;;
    --check) check=1 ;;
    --skip-components) components=0 ;;
    --with-mihomo|--both) : ;;
    --lan-name=*)
      lan_name=${arg#*=}
      [[ $lan_name =~ ^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$ ]] || fail "主机名格式无效" ;;
    --help|-h) echo 'sudo bash 560-install.run [--upgrade] [--check] [--skip-components] [--lan-name=560getway]';exit 0 ;;
    *) fail "未知选项 $arg" ;;
  esac
done
[[ -f "$0" && -r "$0" ]] || fail "请先将完整安装器保存到本机"
[[ "$EUID" == 0 ]] || fail "请使用 sudo bash 560-install.run"
[[ "$(uname -s)" == Linux && -d /run/systemd/system ]] || fail "需要运行 systemd 的 Linux 系统"
for cmd in dpkg dpkg-deb dpkg-query apt-get systemctl sha256sum tar gzip dd awk flock;do
  command -v "$cmd" >/dev/null || fail "缺少 $cmd"
done
. /etc/os-release
[[ "$ID" == debian && ( "$VERSION_ID" == 12 || "$VERSION_ID" == 13 ) ]] || fail "当前支持 Debian 12/13 和对应 Debian 系 Armbian"
arch=$(dpkg --print-architecture)
case "$arch" in
  amd64) edition=x86-64; offset=0; size=@X_SIZE@; sum=@X_HASH@ ;;
  arm64|armhf) edition=Armbian; offset=@X_SIZE@; size=@A_SIZE@; sum=@A_HASH@ ;;
  *) fail "不支持的架构 $arch" ;;
esac
echo "五六零网关 @VERSION@ · $edition · $arch · 安装器修订 1"
exec 9>/run/560-gateway-install.lock
flock -n 9 || fail "其他安装任务正在运行"
[[ $(df -Pk /var/tmp | awk 'END{print $4}') -gt 245760 ]] || fail "/var/tmp 可用空间需超过 240 MiB"
work=$(mktemp -d /var/tmp/560-install.XXXXXXXX)
trap 'rm -rf -- "$work"' EXIT
start=$(awk '{bytes+=length($0)+1} $0=="# __560_ARCHIVES__"{print bytes;exit}' "$0")
[[ "$start" =~ ^[0-9]+$ ]] || fail "安装器不完整"
dd if="$0" of="$work/bundle.tar.gz" iflag=skip_bytes,count_bytes bs=1M skip="$((start+offset))" count="$size" status=none
cd "$work"
echo "$sum  bundle.tar.gz" | sha256sum --check --quiet - || fail "安装包损坏，请重新下载"
tar -xzf bundle.tar.gz --strip-components=1 --no-same-owner
sha256sum -c --quiet SHA256SUMS || fail "文件校验失败"
deb="560-gateway_@DEB_VERSION@_$arch.deb"
bash install.sh --verify >/dev/null || fail "软件包、架构、签名或剩余空间检查失败"
if [[ -n ${GW560_TARGET_VERSION:-} ]];then
  [[ "$GW560_TARGET_VERSION" == '@DEB_VERSION@' ]] || fail "发行标签与安装包版本不符"
fi
state=$(dpkg-query -W -f='${Status}' 560-gateway 2>/dev/null || true)
if [[ "$state" == 'install ok installed' ]];then
  current=$(dpkg-query -W -f='${Version}' 560-gateway)
  if [[ "$current" == '@DEB_VERSION@' ]];then
    echo "同版本已安装，保留配置并跳过重装"
  else
    (( upgrade )) || fail "已安装 $current，请加 --upgrade 备份升级"
    dpkg --compare-versions "$current" lt '@DEB_VERSION@' || fail "禁止降级"
    echo "升级 $current → @DEB_VERSION@"
    if (( !check ));then
      old="560-gateway_${current}_$arch.deb"
      cache=/var/cache/560-gateway
      if [[ -f "$cache/$old" && -f "$cache/$old.sha256" ]] && (cd "$cache" && sha256sum -c --quiet "$old.sha256");then
        cp "$cache/$old" .
        if [[ -f "$cache/$old.sig" ]];then cp "$cache/$old.sig" .;fi
      else
        [[ ! -e /etc/560-gateway/release.pub ]] || fail "需提供原签名包，使用 upgrade.sh"
        command -v dpkg-repack >/dev/null || install_deps dpkg-repack
        dpkg-repack 560-gateway
      fi
      test -s "$old" || fail "旧版本备份失败"
      # Complete cache writes before stopping any service.
      cache_package
      GW560_DEFER_COMPONENTS=1 bash upgrade.sh "$old" "$(sha256sum "$old" | cut -d' ' -f1)"
      # upgrade.sh verifies the installed version and management endpoint inside the rollback boundary.
      if (( !components ));then exit 0;fi
    fi
  fi
elif [[ -n "$state" && "$state" != 'deinstall ok config-files' ]];then
  fail "发现未完成的软件包操作，请先检查 dpkg --audit"
else
  [[ -z ${GW560_TARGET_VERSION:-} ]] || fail "已安装的网关状态发生变化"
  if awk '$2 ~ /:DB10$/ && $4=="0A"{found=1} END{exit !found}' /proc/net/tcp /proc/net/tcp6 2>/dev/null;then
    fail "管理端口 56080 已被占用"
  fi
  if (( !check ));then
    export DEBIAN_FRONTEND=noninteractive
    deps=(iproute2 nftables dnsmasq-base curl ca-certificates openssl python3)
    # Let _apt traverse the staging directory and read only the public package.
    chmod 0711 "$work"
    chmod 0644 "$deb"
    install_deps "./$deb" "${deps[@]}" || fail "安装失败，请检查上方 APT 报错"
  fi
fi
if (( check ));then echo "系统与安装包校验通过，未执行安装";exit 0;fi
for unit in 560-gateway-recovery 560-gateway-agent 560-gateway;do
  systemctl is-active --quiet "$unit" || fail "$unit 未运行，请检查 systemctl status $unit"
done
healthy=0
for attempt in {1..12};do
  if curl --noproxy '*' -fsS --max-time 3 http://127.0.0.1:56080/api/v1/setup/status 2>/dev/null | grep -q '"ok":true';then
    healthy=1;break
  fi
  sleep 1
done
(( healthy )) || fail "管理入口未就绪，请检查 journalctl -u 560-gateway"
if [[ "$state" != 'install ok installed' ]];then
  cache_package
fi
if [[ -z "$state" && -s /var/lib/560-gateway/web/setup.token && ! -e /var/lib/560-gateway/web/access.json ]]; then
  if [[ -z "$lan_name" && "$arch" == armhf ]] && grep -iq onecloud /proc/device-tree/model /etc/armbian-release 2>/dev/null; then
    lan_name=560getway
  fi
  if [[ -n "$lan_name" ]]; then
    echo "$lan_name" >/etc/560-gateway/lan-name
    systemctl restart 560-gateway
    if install_deps avahi-daemon && hostnamectl set-hostname "$lan_name" && systemctl enable --now avahi-daemon && systemctl restart avahi-daemon; then
      echo "同一局域网：https://$lan_name.local:56080 （支持 mDNS 的终端）"
    else
      echo '本地域名设置失败，请使用 IP 或 SSH 隧道。' >&2
    fi
  fi
fi
echo '本机管理入口（SSH 隧道） http://127.0.0.1:56080'
echo 'ssh -N -L 56080:127.0.0.1:56080 用户名@网关IP'
if [[ -s /var/lib/560-gateway/web/setup.token ]];then
  echo '首次初始化令牌请在网关执行 sudo cat /var/lib/560-gateway/web/setup.token'
fi
if (( components ));then
  bash components.sh || fail "网关已安装，部分组件未就绪。执行 560 14 查看入口，560 9 重试补装"
  echo '组网和代理可分别配置。新设备未配置时沿用本机网络。'
fi
echo '执行 sudo 560 打开终端菜单，sudo 560 14 查看管理地址和登录信息。'
if [[ -t 1 && -s /var/lib/560-gateway/web/setup.token && -x /usr/bin/560 ]];then 560 14;fi
exit 0
# __560_ARCHIVES__

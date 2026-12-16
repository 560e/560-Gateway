#!/usr/bin/env bash
# Build with packaging/oneclick-build.sh. The two verified archives follow the last line.
set -euo pipefail
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
fail() { echo "安装停止：$*" >&2; exit 1; }
upgrade=0
check=0
components=1
for arg in "$@";do
  case "$arg" in
    --upgrade) upgrade=1 ;;
    --check) check=1 ;;
    --with-mihomo) components=1 ;;
    --skip-components) components=0 ;;
    --help|-h) echo 'sudo bash 560-install.run [--upgrade] [--check] [--skip-components]';exit 0 ;;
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
echo "五六零网关 @VERSION@ · $edition · $arch"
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
        command -v dpkg-repack >/dev/null || apt-get --no-remove -y install dpkg-repack
        dpkg-repack 560-gateway
      fi
      test -s "$old" || fail "旧版本备份失败"
      GW560_DEFER_COMPONENTS=1 bash upgrade.sh "$old" "$(sha256sum "$old" | cut -d' ' -f1)"
    fi
  fi
elif [[ -n "$state" && "$state" != 'deinstall ok config-files' ]];then
  fail "发现未完成的软件包操作，请先检查 dpkg --audit"
else
  if awk '$2 ~ /:DB10$/ && $4=="0A"{found=1} END{exit !found}' /proc/net/tcp /proc/net/tcp6 2>/dev/null;then
    fail "管理端口 56080 已被占用"
  fi
  if (( !check ));then
    export DEBIAN_FRONTEND=noninteractive
    deps=(iproute2 nftables dnsmasq-base curl ca-certificates openssl python3)
    if ! apt-get -s --no-remove install "./$deb" "${deps[@]}" >/dev/null 2>&1;then
      apt-get update || fail "软件源更新失败，请检查 DNS 和网络"
    fi
    apt-get --no-remove -y install "./$deb" "${deps[@]}" || fail "安装失败，请检查 apt 输出"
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
if [[ "$state" != 'install ok installed' || "$current" != '@DEB_VERSION@' ]];then
  cache=/var/cache/560-gateway
  install -d -m 0755 "$cache"
  install -m 0600 "$deb" "$cache/$deb"
  if [[ -f "$deb.sig" ]];then install -m 0600 "$deb.sig" "$cache/$deb.sig";fi
  sha256sum "$deb" > "$cache/$deb.sha256"
fi
echo '管理服务正常。请在管理电脑上建立 SSH 隧道，然后访问 http://127.0.0.1:56080'
echo 'ssh -N -L 56080:127.0.0.1:56080 用户名@网关IP'
if [[ -s /var/lib/560-gateway/web/setup.token ]];then
  echo '首次初始化令牌请在网关执行 sudo cat /var/lib/560-gateway/web/setup.token'
fi
if (( components ));then
  bash components.sh || fail "网关已安装，组件安装未完成。解决下载或服务问题后重新执行即可补装"
fi
exit 0
# __560_ARCHIVES__

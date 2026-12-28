#!/bin/bash
set -euo pipefail
old=$(realpath "${1:-.}")
cd "$(dirname "$0")"
[ "$#" = 2 ] || { echo "传入旧版 deb 与独立核对的 SHA256"; exit 1; }
[[ "$2" =~ ^[0-9a-fA-F]{64}$ ]]
if [ -e /etc/560-gateway/release.pub ];then
 openssl dgst -sha256 -verify /etc/560-gateway/release.pub -signature "$old.sig" "$old"
fi
echo "$2  $old" | sha256sum -c -
[ "$(dpkg-deb -f "$old" Package)" = 560-gateway ]
[ "$(dpkg-query -W -f='${Version}' 560-gateway)" = "$(dpkg-deb -f "$old" Version)" ]
[ "$(id -u)" = 0 ]
previous=$(dpkg-deb -f "$old" Version)
# Same configuration schema. Revisit this guard before changing the schema.
[[ $previous =~ ^1\.0\.0(~alpha[1-9][0-9]*(~test[1-9][0-9]*)?)?$ ]] ||
  { echo '不支持此数据版本回退'; exit 1; }
target=$(bash install.sh --package-version)
dpkg --compare-versions "$previous" le "$target" || { echo '禁止降级';exit 1; }
[ "$(dpkg-deb -f "$old" Architecture)" = "$(dpkg --print-architecture)" ]
command -v curl >/dev/null || { echo '需 curl 检查本机管理入口';exit 1; }
bash install.sh --verify
status=$(/usr/bin/560-gateway status)
if grep -Eq '"status": "(validated|applying|awaiting_confirm|rolling_back|rollback_failed)"' <<< "$status"; then
 echo '请先完成或撤销当前事务';exit 1
fi
umask 077
mkdir -p /var/backups
where=$(mktemp -d /var/backups/gw560.XXXXXXXX)
echo "本机敏感恢复副本 $where"
cp -- "$old" "$where/previous.deb"
if [[ -f "$old.sig" ]];then cp -- "$old.sig" "$where/previous.deb.sig";fi
echo "$2  $where/previous.deb" | sha256sum -c -
base=/var/lib/560-gateway
dirs=(web agent)
for item in profile dns;do if [ -d "$base/$item" ];then dirs+=("$item");fi;done
for item in "${dirs[@]}"; do [ ! -L "$base/$item" ] || exit 1;done
units=(560-gateway 560-gateway-agent 560-gateway-recovery)
restart_previous() {
 systemctl start 560-gateway-recovery 560-gateway-agent 560-gateway
}
check_services() {
 local name
 for name in "${units[@]}";do systemctl is-active --quiet "$name" || return 1;done
 /usr/bin/560-gateway status >/dev/null || return 1
 [ -s /run/560-gateway/recovery ] || return 1
 curl --retry 3 --retry-connrefused --noproxy '*' --max-time 4 -fsS http://127.0.0.1:56080/api/v1/setup/status | grep -q '"ok":true'
}
check_services || { echo '升级前本机健康检查未通过';exit 1; }
trap restart_previous EXIT
systemctl stop 560-gateway
status=$(/usr/bin/560-gateway status)
if grep -Eq '"status": "(validated|applying|awaiting_confirm|rolling_back|rollback_failed)"' <<< "$status";then exit 1;fi
for component in mihomo tailscale;do
 state=$(systemctl is-active "560-gateway-update@$component.service" || true)
 case "$state" in active|activating) exit 1;; esac
done
systemctl stop 560-gateway-agent 560-gateway-recovery
tar -C "$base" -czf "$where/state.tgz" "${dirs[@]}"
tar -C / -czf "$where/settings.tgz" etc/560-gateway
tar -tzf "$where/state.tgz" >/dev/null
tar -tzf "$where/settings.tgz" >/dev/null
installed_version() {
 [[ $(dpkg-query -W -f='${Status}' 560-gateway) == 'install ok installed' &&
    $(dpkg-query -W -f='${Version}' 560-gateway) == "$1" ]]
}
if GW560_UPGRADE=active bash install.sh --yes && installed_version "$target" && check_services; then
 trap - EXIT
 if [[ ${GW560_DEFER_COMPONENTS:-0} != 1 ]];then bash components.sh;fi
 echo '服务与本机管理入口已验证'
 exit 0
fi
echo '升级检查失败，恢复快照及旧版软件包'
trap - EXIT
systemctl stop "${units[@]}" || { echo '未完全停止服务，已保留快照';exit 1; }
failed=$(mktemp -d "$base/.failed.XXXXXXXX")
echo "失败现场保存在 $failed"
for item in "${dirs[@]}";do
 if [ -d "$base/$item" ];then mv -T "$base/$item" "$failed/$item";fi
done
tar -C "$base" -xzf "$where/state.tgz"
if [[ -e /etc/560-gateway ]];then mv -T /etc/560-gateway "$failed/settings";fi
tar -C / -xzf "$where/settings.tgz"
dpkg -i "$where/previous.deb"
installed_version "$previous" || { echo "回退版本核验失败，请检查 $where";exit 1; }
restart_previous
check_services || { echo "回退自检失败，需检查 $where";exit 1; }
echo '已恢复旧版本及升级前数据'
exit 1

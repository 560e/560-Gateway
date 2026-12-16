#!/bin/bash
# Root-only updater. Resolve the official stable release again, independently
# of the web cache. Never accept a download URL or checksum from a client.
set -euo pipefail
export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID == 0 ]]
component=${1:-}
case "$component" in
  mihomo) repo=MetaCubeX/mihomo ;;
  tailscale) repo=tailscale/tailscale; test -f /etc/560-gateway/manage-mesh ;;
  *) exit 1 ;;
esac
check=false
case "${2:-}" in
  --check-only) check=true; tag=${3:?} ;;
  "") tag=$(cat "/run/560-gateway/update-$component") ;;
  *) exit 1 ;;
esac
[[ $tag =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
new=${tag#v}
arch=$(dpkg --print-architecture)
case "$arch" in
  amd64) cpu=amd64-v1; ts=amd64 ;;
  armhf) cpu=armv7; ts=arm ;;
  arm64) cpu=arm64; ts=arm64 ;;
  *) exit 1 ;;
esac
for d in /usr /tmp;do test "$(df -Pk "$d" | awk 'END{print $4}')" -gt 260000;done
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
cd "$work"
fetch() {
  curl --proto '=https' --proto-redir '=https' --max-redirs 5 -fsSL --connect-timeout 8 --max-time "$1" --max-filesize "$2" -o "$3" "${@:4}"
}
verify() {
  [[ $1 =~ ^[a-f0-9]{64}$ ]]
  echo "$1  $2" | sha256sum -c -
}
# Keep only one verified archive per component. The release and its digest
# are always queried again, even for a cache hit.
cache=/var/cache/560-gateway
install -d -m700 "$cache"
cached() {
  test -f "$cache/$component" && verify "$1" "$cache/$component" && cp "$cache/$component" "$2"
}
store_archive() {
  verify "$1" "$2"
  install -m600 "$2" "$cache/$component.new"
  mv -fT "$cache/$component.new" "$cache/$component"
}
fetch 12 1048576 release.json "https://api.github.com/repos/$repo/releases/latest"
asset="mihomo-linux-$cpu-$tag.gz"
python3 -I - "$component" "$tag" "$asset" > meta <<'PY'
import json,sys
r=json.load(open("release.json"))
if r.get("tag_name")!=sys.argv[2] or r.get("draft") is not False or r.get("prerelease") is not False:
    sys.exit("Stable release changed, refresh first")
if sys.argv[1]=="mihomo":
    a,=[a for a in r["assets"] if a["name"]==sys.argv[3]]
    if not a["digest"].startswith("sha256:"): sys.exit(1)
    print(int(a["id"]), a["digest"][7:])
PY
if [[ $component == mihomo ]];then
  dst=/usr/lib/560-gateway/mihomo
  unit=560-gateway-mihomo.service
  old=$(runuser -u gw560-proxy -- "$dst" -v | awk 'NR==1 {sub(/^v/,"",$3);print $3}')
  dpkg --compare-versions "$old" lt "$new"
  read -r id sha < meta
  if ! cached "$sha" core.gz;then
  fetch 50 67108864 core.gz --speed-time 12 --speed-limit 100000 -H 'Accept: application/octet-stream' "https://api.github.com/repos/$repo/releases/assets/$id" ||
    fetch 60 67108864 core.gz --retry 2 --retry-max-time 65 --speed-time 15 --speed-limit 110000 -x http://127.0.0.1:7890 -H 'Accept: application/octet-stream' "https://api.github.com/repos/$repo/releases/assets/$id" ||
    fetch 100 67108864 core.gz "https://github.com/$repo/releases/download/$tag/$asset"
  store_archive "$sha" core.gz
  fi
  gzip -dc core.gz > core
  chmod 755 "$work" core
  runuser -u gw560-proxy -- ./core -v | awk -v tag="$tag" 'NR==1 {ok=$3==tag} END {exit !ok}'
  config=/var/lib/560-gateway/profile/config.yaml
  if test -f "$config";then
    timeout 12 runuser -u gw560-proxy -- ./core -t -d /var/lib/560-gateway/mihomo -f "$config" >/dev/null 2>&1 || { echo '配置兼容性检查失败';exit 1; }
  fi
  echo "Mihomo $tag verified"
  "$check" && exit 0
  running=false
  systemctl is-active --quiet "$unit" && running=true
  install -m755 core "$dst.new"
  cp -p --remove-destination "$dst" "$dst.previous"
  rollback(){ trap - ERR TERM INT; mv -fT "$dst.previous" "$dst"; if "$running";then systemctl reset-failed "$unit" || :;systemctl restart "$unit";fi;exit 1; }
  trap rollback ERR TERM INT
  mv -fT "$dst.new" "$dst"
  if "$running";then
    systemctl restart "$unit"
    sleep 3
    systemctl is-active --quiet "$unit"
    cmp "/proc/$(systemctl show -p MainPID --value "$unit")/exe" "$dst"
  fi
  trap - ERR TERM INT
  exit 0
fi

systemctl is-active --quiet tailscaled.service
cli=$(command -v tailscale)
old=$("$cli" version | sed -n '1p')
[[ $old =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
dpkg --compare-versions "$old" lt "$new"
mesh_state(){ "$cli" status --json 2>/dev/null | awk -F'"' '/"BackendState"/{print $4}' || true; }
healthy(){
  for n in {1..15};do
    state=$(mesh_state)
    if [[ -n $state && ( $prev_state != Running || $state == Running ) ]];then return 0;fi
    sleep 1
  done
  return 1
}
if [[ $cli == /usr/local/bin/tailscale ]];then
  daemon=/usr/local/sbin/tailscaled
  [[ -f $daemon && ! -L $daemon && ! -L $cli ]]
  [[ $(readlink /proc/$(systemctl show -p MainPID --value tailscaled)/exe) == "$daemon" ]]
  base="tailscale_${new}_$ts"
  url="https://pkgs.tailscale.com/stable/$base.tgz"
  fetch 12 1024 sum "$url.sha256"
  sha=$(awk 'NR==1{print $1}' sum)
  if ! cached "$sha" archive;then
    fetch 125 100663296 archive "$url"
    store_archive "$sha" archive
  fi
  for bin in tailscale tailscaled;do
    tar -xOzf archive "$base/$bin" > "$bin"
    chmod 755 "$bin"
  done
  chmod 755 "$work"
  runuser -u gw560-proxy -- ./tailscale version |grep -Fx "$new"
  runuser -u gw560-proxy -- ./tailscaled --version |grep -Fx "$new"
  echo "Tailscale $tag verified"
  "$check" && exit 0
  prev_state=$(mesh_state)
  test -n "$prev_state"
  for bin in "$cli" "$daemon";do
    cp -p --remove-destination "$bin" "$bin.previous"
    install -m755 "${bin##*/}" "$bin.new"
  done
  rollback(){ trap - ERR TERM INT; for bin in "$cli" "$daemon";do mv -fT "$bin.previous" "$bin";done;systemctl reset-failed tailscaled || :;systemctl restart tailscaled;exit 1; }
  trap rollback ERR TERM INT
  mv -fT "$cli.new" "$cli"
  mv -fT "$daemon.new" "$daemon"
  systemctl restart tailscaled
  healthy
  trap - ERR TERM INT
else
  test -f /etc/560-gateway/allow-apt-update
  [[ $cli == /usr/bin/tailscale && $(dpkg-query -W -f='${Version}' tailscale) == "$old" ]]
  chmod 755 "$work"
  for ver in "$old" "$new";do
    file="tailscale_${ver}_$arch.deb"
    url="https://pkgs.tailscale.com/stable/$file"
    fetch 10 1024 sum "$url.sha256"
    fetch 85 100663296 "$file" "$url"
    verify "$(awk 'NR==1{print $1}' sum)" "$file"
    test "$(dpkg-deb -f "$file" Package)" = tailscale
    test "$(dpkg-deb -f "$file" Architecture)" = "$arch"
    test "$(dpkg-deb -f "$file" Version)" = "$ver"
  done
  "$check" && exit 0
  prev_state=$(mesh_state)
  test -n "$prev_state"
  export DEBIAN_FRONTEND=noninteractive
  if ! dpkg --force-confold -i "tailscale_${new}_$arch.deb" || ! systemctl restart tailscaled || ! tailscale version |grep -Fx "$new" || ! healthy;then
    dpkg --force-confold -i "tailscale_${old}_$arch.deb"
    systemctl restart tailscaled
    exit 1
  fi
fi

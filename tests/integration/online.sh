#!/bin/bash
# Real release resolver, packaged menu and installer in a private mount/network lab.
set -euo pipefail
if [[ ${1:-} != namespace ]];then exec unshare -mn --propagation private bash "$0" namespace;fi
for x in net mnt;do [[ "$(readlink /proc/self/ns/$x)" != "$(readlink /proc/1/ns/$x)" ]];done
version=$(sed -n 's/^version=//p' packaging/oneclick-build.sh)
target=$(sed -n 's/^deb_version=//p' packaging/oneclick-build.sh)
old=1.0.0~alpha26
dpkg --compare-versions "$old" lt "$target"
python_bin=$(readlink -f "$(command -v python3)")
awk_bin=$(readlink -f /usr/bin/awk)
for d in /run /var /etc /usr/local;do mount -t tmpfs tmpfs "$d";done
for d in bin lib;do
 mkdir -p "/run/$d" "/run/work-$d"
 mount -t overlay overlay -o "lowerdir=/usr/$d,upperdir=/run/$d,workdir=/run/work-$d" "/usr/$d"
done
mkdir -p /etc/{alternatives,560-gateway} /var/tmp /run/{systemd/system,560-gateway} /var/lib/560-gateway/{web,agent,dns,profile} /var/cache/560-gateway
if [[ ! -x /usr/bin/python3 ]];then ln -s "$python_bin" /usr/bin/python3;fi
ln -s "$awk_bin" /etc/alternatives/awk
printf 'PRETTY_NAME=Debian\nID=debian\nVERSION_ID=12\n' >/etc/os-release
echo ready >/run/560-gateway/recovery
echo original >/etc/560-gateway/lan-name
echo admin-data >/var/lib/560-gateway/web/config
echo "$old" >/run/version
for a in amd64 armhf arm64;do
 dpkg-deb -x "dist/560-gateway_${target}_$a.deb" "/run/pkg-$a"
 test -x "/run/pkg-$a/usr/bin/560"
 cmp install.sh "/run/pkg-$a/usr/lib/560-gateway/gateway-online.sh"
done
install /run/pkg-amd64/usr/bin/560 /usr/bin/560
install -D /run/pkg-amd64/usr/lib/560-gateway/gateway-online.sh /usr/lib/560-gateway/gateway-online.sh
mkdir -p /run/old/DEBIAN
dpkg-deb -f "dist/560-gateway_${target}_amd64.deb" | sed "s/^Version:.*/Version: $old/" >/run/old/DEBIAN/control
cache=/var/cache/560-gateway
deb="560-gateway_${old}_amd64.deb"
dpkg-deb -b /run/old "$cache/$deb"
(cd "$cache"; sha256sum "$deb" >"$deb.sha256")
cp dist/releases/560-install.run /run/release
digest=$(sha256sum /run/release | cut -d' ' -f1)
echo '[{"tag_name":"v9.0.0","draft":true},{"tag_name":"v1.0.0-alpha.9","draft":false,"prerelease":true,"assets":[]},
{"tag_name":"v'$version'","draft":false,"prerelease":'$([[ $version == *-alpha.* ]] && echo true || echo false)',"assets":[{"name":"560-install.run","state":"uploaded","digest":"sha256:'$digest'"}]}]' >/run/api
stub(){
 printf '#!/bin/bash\nset -eu\n%s\n' "$2" >"/usr/bin/$1"
 chmod 755 "/usr/bin/$1"
}
cp /usr/bin/dpkg /run/dpkg
stub dpkg 'if [[ $1 == -i ]];then dpkg-deb -f "$2" Version >/run/version;touch /run/reverted;else exec /run/dpkg "$@";fi'
stub dpkg-query 'if [[ "$*" == *Status* ]];then echo "install ok installed";else cat /run/version;fi'
stub systemctl 'if [[ "$*" == *update@* ]];then echo inactive;exit 3;fi'
stub systemd-run 'while [[ "$1" != /bin/bash ]];do shift;done;exec "$@"'
stub 560-gateway 'echo "{\"status\":\"committed\"}"'
stub apt-get 'dpkg-deb -f "${!#}" Version >/run/version
if [[ -e /run/break ]];then
 echo changed >/etc/560-gateway/lan-name
 echo changed >/var/lib/560-gateway/web/config
fi'
stub curl 'case "$*" in
 *api.github.com*) cp /run/api releases.json;;
 *github.com/560e/560-Gateway/releases/download/*) cp /run/release 560-install.run;touch /run/download;;
 *127.0.0.1*) if [[ -f /run/break && $(cat /run/version) != "1.0.0~alpha26" ]];then exit 1;fi;echo "{\"ok\":true}";;
 *) exit 2;;
esac'
export PATH=/usr/bin:/bin
for v in "$target" 9.0.0;do echo "$v" >/run/version;560 update;test ! -e /run/download;done
echo "$old" >/run/version
echo broken >>/run/release
if 560 update;then exit 1;fi
test -f /run/download
test ! -e /run/reverted
test ! -d /var/backups
cp dist/releases/560-install.run /run/release
sed -i "s/v$version/v9.1.0-alpha.12/" /run/api
if 560 update;then exit 1;fi
test ! -d /var/backups
sed -i "s/v9.1.0-alpha.12/v$version/" /run/api
touch /run/break
if 560 update;then exit 1;fi
test -e /run/reverted
test "$(cat /run/version)" = "$old"
grep -qx original /etc/560-gateway/lan-name
grep -qx admin-data /var/lib/560-gateway/web/config
rm /run/break
echo 10 | 560
test "$(cat /run/version)" = "$target"
grep -qx original /etc/560-gateway/lan-name
grep -qx admin-data /var/lib/560-gateway/web/config
560 update
echo 'Online upgrade, checksum rejection, no downgrade, rollback and menu passed.'

#!/bin/bash
# Exercise the rollback branch with disposable files, fake services and no host packages.
set -euo pipefail
if [ "${1:-}" != namespace ];then
  exec unshare --mount --net --propagation private bash "$0" namespace
fi
for x in net mnt; do [ "$(readlink /proc/self/ns/$x)" != "$(readlink /proc/1/ns/$x)" ] || exit 1; done
mount -t tmpfs tmpfs /var
mount -t tmpfs tmpfs /run
mkdir -p /var/lib/560-gateway/{web,agent,profile,dns} /run/560-gateway /run/systemd/system /var/lab
cp dist/560-gateway_1.0.0~alpha28_amd64.deb dist/{SHA256SUMS,install.sh,upgrade.sh} /var/lab/
cd /var/lab
mkdir bin
echo ready >/run/560-gateway/recovery
echo original >/var/lib/560-gateway/web/gateway.db
echo prior >/var/lib/560-gateway/agent/journal.json
cat >bin/systemctl <<'EOF'
#!/bin/bash
if [[ "$*" == *update@* ]];then echo inactive;exit 3;fi
exit 0
EOF
cat >bin/apt-get <<'EOF'
#!/bin/sh
echo broken >/var/lib/560-gateway/web/gateway.db
echo modified >/etc/560-gateway/lan-name
touch /etc/560-gateway/unexpected
echo incompatible >/var/lib/560-gateway/agent/journal.json
exit 1
EOF
cat >bin/dpkg <<'EOF'
#!/bin/sh
case "$1" in
 --print-architecture) echo amd64;;
 --compare-versions) exec /usr/bin/dpkg "$@";;
 -i) test -s "$2" && touch /run/reverted;;
 *) exit 1;;
esac
EOF
cat >bin/dpkg-query <<'EOF'
#!/bin/bash
if [[ "$*" == *Status* ]];then echo 'install ok installed';else echo '1.0.0~alpha28';fi
EOF
printf '%s\n' '#!/bin/sh' 'echo "{\"ok\":true}"' > bin/curl
printf '%s\n' '#!/bin/sh' 'echo "{\"status\":\"committed\"}"' > bin/560-gateway
chmod +x bin/*
export PATH=/var/lab/bin:$PATH
for cmd in systemctl dpkg apt-get dpkg-query curl;do [ "$(command -v "$cmd")" = "/var/lab/bin/$cmd" ];done
sed -i 's|/usr/bin/560-gateway|/var/lab/bin/560-gateway|g' upgrade.sh
ln -s "$(readlink -f "$(command -v awk)")" bin/awk
mount -t tmpfs tmpfs /etc
mkdir /etc/560-gateway
echo original >/etc/560-gateway/lan-name
echo 'PRETTY_NAME=LAB' >/etc/os-release
deb=560-gateway_1.0.0~alpha28_amd64.deb
sha=$(sha256sum "$deb" | cut -d' ' -f1)
openssl genrsa -out /run/key 2048 2>/dev/null
openssl rsa -in /run/key -pubout -out /etc/560-gateway/release.pub 2>/dev/null
if bash install.sh --verify > /run/log 2>&1;then exit 1;fi
openssl dgst -sha256 -sign /run/key -out "$deb.sig" "$deb"
bash install.sh --verify > /run/log 2>&1 || { tail /run/log;exit 1; }
if bash upgrade.sh "$deb" "$sha" > /run/log 2>&1;then exit 1;fi
grep -q '已恢复旧版本及升级前数据' /run/log || { tail /run/log;exit 1; }
test -f /run/reverted
grep -qx original /etc/560-gateway/lan-name
test ! -e /etc/560-gateway/unexpected
grep -qx original /var/lib/560-gateway/web/gateway.db
grep -qx prior /var/lib/560-gateway/agent/journal.json
echo 'Isolated fixture: missing signature refused, test signature verified, failed upgrade restored database and agent state, old package requested.'

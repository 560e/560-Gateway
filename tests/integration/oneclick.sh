#!/bin/bash
# Only package selection and validation are real. No host apt, systemd or network.
set -euo pipefail
if [[ "${1:-}" != namespace ]];then exec unshare -mn --propagation private bash "$0" namespace;fi
for x in net mnt;do [[ "$(readlink /proc/self/ns/$x)" != "$(readlink /proc/1/ns/$x)" ]];done
run="$PWD/dist/releases/560-install.run"
awk_bin=$(readlink -f /usr/bin/awk)
mount -t tmpfs tmpfs /run
mount -t tmpfs tmpfs /etc
mount -t tmpfs tmpfs /var
mkdir -p /run/systemd/system /var/tmp /run/{bin,work}
mount -t overlay overlay -o lowerdir=/usr/bin,upperdir=/run/bin,workdir=/run/work /usr/bin
mkdir -p /etc/alternatives
ln -s "$awk_bin" /etc/alternatives/awk
printf 'PRETTY_NAME="Armbian bookworm"\nID=debian\nVERSION_ID=12\n' >/etc/os-release
stub(){
 local path="/usr/bin/$1"
 printf '#!/bin/bash\n%s\n' "$2" >"$path"
 chmod 755 "$path"
}
stub dpkg 'echo "$TEST_ARCH"'
stub uname 'if [[ "$1" = -m ]];then echo armv7l;else echo Linux;fi'
stub dpkg-query 'if [[ -z "$TEST_VERSION" ]];then exit 1;elif [[ "$*" == *Status* ]];then echo "install ok installed";else echo "$TEST_VERSION";fi'
stub apt-get 'echo "$*" >>/run/apt.log'
stub systemctl 'exit 0'
stub curl 'echo "{\"ok\":true}"'
for a in amd64 arm64 armhf;do
 export TEST_ARCH=$a
 : >/run/apt.log
 bash "$run" --check
 test ! -s /run/apt.log
 bash "$run"
 grep -Fq -- "-y install ./560-gateway_1.0.0~alpha19_$a.deb " /run/apt.log
done
: >/run/apt.log
TEST_VERSION=1.0.0~alpha19 bash "$run"
if TEST_VERSION=1.0.0~alpha15 bash "$run";then exit 1;fi
TEST_VERSION=1.0.0~alpha15 bash "$run" --upgrade --check
test ! -s /run/apt.log
if TEST_ARCH=i386 bash "$run";then exit 1;fi
head -c -512 "$run" >/var/broken.run
if bash /var/broken.run;then exit 1;fi
test ! -s /run/apt.log
echo 'One-click installer tests passed'

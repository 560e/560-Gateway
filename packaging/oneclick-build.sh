#!/bin/bash
set -euo pipefail
version=1.0.0-alpha.21
deb_version=1.0.0~alpha21
dir=dist/releases
x="560-gateway-$version-x86-64.tar.gz"
a="560-gateway-$version-armbian.tar.gz"
out=560-install.run
bash -n packaging/oneclick.sh
tmp=$(mktemp "$dir/.installer.XXXXXXXX")
trap 'rm -f -- "$tmp"' EXIT
digest(){ sha256sum "$dir/$1" | cut -d' ' -f1; }
sed -e "s/@VERSION@/$version/g;s/@DEB_VERSION@/$deb_version/g" \
    -e "s/@X_SIZE@/$(stat -c%s "$dir/$x")/g;s/@A_SIZE@/$(stat -c%s "$dir/$a")/g" \
    -e "s/@X_HASH@/$(digest "$x")/g;s/@A_HASH@/$(digest "$a")/g" packaging/oneclick.sh > "$tmp"
cat "$dir/$x" "$dir/$a" >> "$tmp"
chmod 755 "$tmp"
mv -f "$tmp" "$dir/$out"
bash -n packaging/online.sh
sed "s/@VERSION@/$version/g;s/@HASH@/$(digest "$out")/g" packaging/online.sh > "$dir/install.sh"
(cd "$dir";sha256sum "$x" "$a" "$out" install.sh >SHA256SUMS;sha256sum -c SHA256SUMS)

#!/bin/bash
set -euo pipefail
export CGO_ENABLED=0 GOOS=linux GOARM=7 GOAMD64=v1 SOURCE_DATE_EPOCH=1797033600
export GOMAXPROCS=${GOMAXPROCS:-4}
[ -e cmd/gateway/ui/index.html ] && grep -q '/assets/' cmd/gateway/ui/index.html
[ -e dist/sbom.cdx.json ]
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
cp packaging/scripts/*.sh components.lock.json dist/
for file in packaging/scripts/*.sh packaging/update.sh packaging/deb/*; do bash -n "$file";done
for a in amd64 arm64 armhf;do
 export GOARCH=$a
 if [ "$a" = armhf ];then export GOARCH=arm;fi
 d="$tmp/$a"
 lib="$d/usr/lib/560-gateway"
 doc="$d/usr/share/doc/560-gateway"
 install -d "$lib" "$doc" "$d/usr/bin" "$d/DEBIAN" "$d/usr/lib/systemd/system" "$d/usr/lib/tmpfiles.d"
 echo "d /run/560-gateway 0755 root root -" > "$d/usr/lib/tmpfiles.d/560-gateway.conf"
 for name in gateway gateway-agent gateway-recovery gateway-dial;do
  target=$lib/$name
  if [ "$name" = gateway ]; then target=$d/usr/bin/560-gateway;fi
  go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o "$target" "./cmd/$name"
  go version -m "$target" | grep -E 'GOARCH|GOARM|CGO_ENABLED'
 done
 # Check the files embedded in each executable, including the console artwork.
 python3 -I - "$d/usr/bin/560-gateway" <<'PY'
from pathlib import Path
import sys
ui = Path("cmd/gateway/ui")
binary = Path(sys.argv[1]).read_bytes()
for scene in ("coast", "shores", "surf"):
    image = Path("web/src/scenes", scene + ".webp").read_bytes()
    if image not in binary:
        sys.exit("Missing or stale console image: " + scene)
for asset in ui.rglob("*"):
    if asset.is_file() and asset.read_bytes() not in binary:
        sys.exit("Console asset not embedded: " + str(asset))
PY
 install -m 644 packaging/systemd/*.service "$d/usr/lib/systemd/system/"
 install -m 755 packaging/deb/* "$d/DEBIAN/"
 install -m 755 packaging/scripts/uninstall.sh packaging/update.sh "$lib/"
 bash -n install.sh
 bash -n packaging/menu.sh
 install -m 755 install.sh "$lib/gateway-online.sh"
 install -m 755 packaging/menu.sh "$d/usr/bin/560"
 install -m 755 packaging/scripts/{components,mihomo}.sh "$lib/"
 install -m 644 components.lock.json dist/mihomo.lock "$lib/"
 install -m 644 components.lock.json dist/mihomo.lock LICENSE README.md docs/*.md dist/sbom.cdx.json "$doc/"
 cp dist/notices.txt "$doc/copyright"
 while read -r mod ver;do
  dir=$(go list -m -f '{{.Dir}}' "$mod")
  [ -d "$dir" ] || continue
  for f in "$dir"/LICENSE* "$dir"/COPYING*;do
    if [ -f "$f" ];then printf '\n%s %s\n' "$mod" "$ver" >> "$doc/copyright";cat "$f" >> "$doc/copyright";fi
  done
 done < <(awk '$2 ~ /^v[0-9]/ {print $1,$2}' go.mod)
 cat > "$d/DEBIAN/control" <<EOF
Package: 560-gateway
Version: 1.0.0~alpha28
Architecture: $a
Section: net
Priority: optional
Maintainer: Gateway developers <maintainer@localhost>
Depends: systemd, adduser, iproute2, ca-certificates, curl, openssl, python3
Recommends: nftables, dnsmasq-base
Description: 五六零人工智能网络平台 management console (alpha)
 Local administration for optional Tailscale and Mihomo services.
EOF
 base=560-gateway_1.0.0~alpha28_$a
 dpkg-deb --root-owner-group -Zgzip -z5 --build "$d" "dist/$base.deb"
 dpkg-deb -f "dist/$base.deb" Architecture
 if [ -n "${GW560_SIGNING_KEY:-}" ]; then
  openssl dgst -sha256 -sign "$GW560_SIGNING_KEY" -out "dist/$base.deb.sig" "dist/$base.deb"
 elif [ -e "dist/$base.deb.sig" ]; then
  echo "请先归档旧签名";exit 1
 fi
done
(cd dist;sha256sum *_1.0.0~alpha28_*.deb *.sh components.lock.json mihomo.lock sbom.cdx.json >SHA256SUMS)
mkdir -p dist/releases
for edition in x86-64 armbian; do
 folder="560-gateway-1.0.0-alpha.28-$edition"
 dir="$tmp/$folder"
 mkdir "$dir"
 archs=(amd64)
 if [ "$edition" = armbian ];then archs=(armhf arm64);fi
 for arch in "${archs[@]}";do
   base="560-gateway_1.0.0~alpha28_$arch.deb"
   cp "dist/$base" "$dir/"
   if [ -f "dist/$base.sig" ];then cp "dist/$base.sig" "$dir/";fi
 done
 cp packaging/scripts/*.sh components.lock.json dist/{mihomo.lock,sbom.cdx.json} docs/INSTALL.md "$dir/"
 if [ "$edition" = armbian ];then cp docs/ONECLOUD.md "$dir/";fi
 (cd "$dir";sha256sum *.deb* *.sh *.md *.json mihomo.lock >SHA256SUMS;sha256sum -c SHA256SUMS)
 tar --mode=go-w --sort=name --mtime="@$SOURCE_DATE_EPOCH" --owner=0 --group=0 -czf "dist/releases/$folder.tar.gz" -C "$tmp" "$folder"
done
bash packaging/oneclick-build.sh

"""Regenerate CN allocation snapshots from a reviewed APNIC delegated report."""
import hashlib
import ipaddress
import pathlib
import sys

# https://ftp.apnic.net/stats/apnic/delegated-apnic-latest
raw = pathlib.Path(sys.argv[1]).read_bytes()
if hashlib.sha256(raw).hexdigest() != "77effcf9363eecf23ac207842cfaa695e157056ed52113092f1d5d518b2ffbf9":
    raise SystemExit("Unexpected APNIC report. Review before updating the pinned hash.")
prefixes = {4: [], 6: []}
for row in raw.decode().splitlines():
    fields = row.split("|")
    if fields[:2] != ["apnic","CN"] or fields[6] not in ("allocated","assigned"):
        continue
    start, size = fields[3], int(fields[4])
    if fields[2] == "ipv4":
        ip = ipaddress.IPv4Address(start)
        prefixes[4].extend(ipaddress.summarize_address_range(ip, ip + size - 1))
    if fields[2] == "ipv6":
        prefixes[6].append(ipaddress.IPv6Network((start, size)))
for family, items in prefixes.items():
    nets = list(ipaddress.collapse_addresses(items))
    if len(nets) < 500 or any(not n.is_global for n in nets):
        raise SystemExit("Invalid CIDR snapshot")
    path = pathlib.Path(f"internal/core/cn{family}.txt")
    path.write_text("".join(f"{n}\n" for n in nets), encoding="ascii", newline="\n")
    print(path, len(nets))

#!/bin/bash
# Read-only sampling. Run on the test device and redirect stdout to a private CSV file.
set -eu
samples=${1:-4321}
interval=${2:-60}
[[ "$samples" =~ ^[1-9][0-9]*$ && "$interval" =~ ^[1-9][0-9]*$ ]] || exit 2
echo 'utc,uptime_s,available_kib,temperature_mC,rx_errors,tx_errors,disk_avail_kib,oom_kills,service,active,pid,rss_kib,pss_kib,peak_rss_kib,restarts'
for ((i=1;i<=samples;i++)); do
 stamp=$(date -u +%FT%TZ)
 up=$(cut -d. -f1 /proc/uptime)
 mem=$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)
 temp=$(cat /sys/class/thermal/thermal_zone0/temp 2>/dev/null || echo NA)
 rx=$(awk '{n+=$1}END{print n+0}' /sys/class/net/*/statistics/rx_errors)
 tx=$(awk '{n+=$1}END{print n+0}' /sys/class/net/*/statistics/tx_errors)
 free=$(df -Pk /var | awk 'END{print $4}')
 oom=$(awk '$1=="oom_kill"{print $2}' /proc/vmstat)
 for unit in 560-gateway 560-gateway-agent 560-gateway-recovery 560-gateway-mihomo 560-gateway-dns tailscaled;do
  props=$(systemctl show "$unit.service" -p ActiveState -p MainPID -p NRestarts 2>/dev/null || true)
  state=$(sed -n 's/^ActiveState=//p' <<< "$props")
  pid=$(sed -n 's/^MainPID=//p' <<< "$props")
  restarts=$(sed -n 's/^NRestarts=//p' <<< "$props")
  rss=NA;pss=NA;peak=NA
  if [[ "$pid" =~ ^[1-9][0-9]*$ ]];then
   rss=$(awk '/^VmRSS:/ {print $2}' "/proc/$pid/status" 2>/dev/null || echo NA)
   peak=$(awk '/^VmHWM:/ {print $2}' "/proc/$pid/status" 2>/dev/null || echo NA)
   pss=$(awk '/^Pss:/ {print $2}' "/proc/$pid/smaps_rollup" 2>/dev/null || echo NA)
  fi
  echo "$stamp,$up,$mem,$temp,$rx,$tx,$free,${oom:-NA},$unit,${state:-unknown},${pid:-NA},$rss,$pss,$peak,${restarts:-NA}"
 done
 if ((i<samples));then sleep "$interval";fi
done

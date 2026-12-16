#!/bin/sh
set -eu
/usr/lib/560-gateway/gateway-recovery safe-mode
systemctl restart 560-gateway-recovery 560-gateway-agent 560-gateway
/usr/bin/560-gateway status

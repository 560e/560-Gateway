#!/bin/sh
set -eu
case "${1:-}" in
 --keep) exec dpkg --remove 560-gateway;;
 --purge) exec dpkg --purge 560-gateway;;
 *) echo "使用 --keep 保留配置，--purge 清除本项目配置。请先恢复客户端网关。"; exit 2;;
esac

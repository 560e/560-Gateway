#!/bin/bash
set -euo pipefail
set +x
export PATH=/usr/sbin:/usr/bin:/sbin:/bin
[[ $EUID == 0 ]] || { echo '请使用 sudo 560'; exit 1; }
web=/var/lib/560-gateway/web
admin() { runuser -u gw560 -- /usr/bin/560-gateway terminal-admin "$1"; }
info() {
  560-gateway version
  python3 - <<'PY'
import json, pathlib, ssl, hashlib
p = pathlib.Path('/var/lib/560-gateway/web/access.json')
if p.is_file():
    a = json.loads(p.read_text())
    print('管理地址 https://' + a['Address'])
    print('可信来源', a['CIDR'])
    print('证书 SHA-256', hashlib.sha256(ssl.PEM_cert_to_DER_cert(a['Cert'])).hexdigest())
    name = pathlib.Path('/etc/560-gateway/lan-name')
    if name.is_file() and name.read_text().strip()==pathlib.Path('/proc/sys/kernel/hostname').read_text().strip():
        print('本地域名 https://' + name.read_text().strip() + '.local:' + a['Address'].rsplit(':',1)[1])
PY
  echo 'SSH 隧道入口 http://127.0.0.1:56080'
  if [[ -s $web/setup.token ]];then
    echo '首次登录 admin / admin，必须验证令牌并修改密码。'
    if (( $(date +%s) - $(stat -c %Y "$web/setup.token") > 900 ));then
      echo '令牌已过期，执行 560 1 重启管理服务后再执行 560 14'
    else
      printf '初始化令牌（请勿分享） '
      cat "$web/setup.token"
    fi
  else
    printf '管理员 '
    admin show
  fi
}
change_admin() {
  local value again
  admin show >/dev/null
  if [[ $1 == password ]]; then
    IFS= read -rs -p '新密码（至少 8 个字符） ' value
    echo
    IFS= read -rs -p '再次输入新密码 ' again
    echo
    [[ $value == "$again" ]] || { echo '两次密码不一致'; return 1; }
  else
    IFS= read -r -p '新用户名 ' value
  fi
  trap 'systemctl start 560-gateway' EXIT
  systemctl stop 560-gateway
  printf '%s\n' "$value" | admin "$1"
  systemctl start 560-gateway
  trap - EXIT
}
choice=${1:-}
if [[ -z $choice ]];then
  echo '━━━━━━━━ 五六零网关 · 终端管理 ━━━━━━━━'
  echo ' 1  重启管理服务         2  服务状态'
  echo ' 5  修改管理员密码       6  修改管理员用户名'
  echo ' 7  补装代理组件         8  补装 Tailscale'
  echo ' 9  补装两个组件        14  查看地址与登录信息'
  echo '10  在线升级网关（560 update）'
  echo ' 0  退出'
  echo '补装保留已有配置。组网与代理可独立使用。'
  read -rp '请输入编号 ' choice
fi
case $choice in
  0) exit 0 ;;
  1) systemctl restart 560-gateway ;;
  2) for unit in 560-gateway 560-gateway-agent 560-gateway-mihomo tailscaled;do
       printf '%-24s ' "$unit"; systemctl is-active "$unit" || true
     done ;;
  5) change_admin password ;;
  6) change_admin rename ;;
  7|8|9)
    case $choice in 7) mode=proxy-only;; 8) mode=tailscale-only;; 9) mode=both;; esac
    bash /usr/lib/560-gateway/components.sh "$mode" ;;
  10|update)
    # A system service keeps the transaction alive if restarting the network drops SSH.
    echo '检查 GitHub 最新版本，升级过程会短暂重启服务…'
    log=$(mktemp /run/560-upgrade.XXXXXXXX)
    echo "本次日志（仅 root 可读） $log"
    systemd-run --quiet --wait --collect --unit=560-gateway-online \
      -p "StandardOutput=append:$log" -p StandardError=inherit \
      /bin/bash /usr/lib/560-gateway/gateway-online.sh --installed-only &
    job=$!
    tail --pid="$job" -n +1 -f "$log" &
    viewer=$!
    result=0
    wait "$job" || result=$?
    wait "$viewer" || true
    exit "$result" ;;
  14) info ;;
  *) echo '无效选项，请执行 560 查看菜单';exit 1 ;;
esac

# 玩客云安装与验收

适配目标为 [hzyitc/armbian-onecloud](https://github.com/hzyitc/armbian-onecloud/releases/tag/ci-20250823-102917-UTC) 的 Onecloud Bookworm Minimal 6.12.43，使用 armhf。系统正常启动后解压 Armbian 版，按 INSTALL.md 核验并安装。安装不会刷写固件或自动接管局域网。

系统设置 → 运行环境可查看设备、系统、架构、内存和内核能力。自动模式根据设备树、Armbian 板名或内存容量选择。玩客云和不超过 1024 MiB 的设备默认轻量，其他设备默认标准。修改性能模式需确认，超时恢复。轻量模式将 Mihomo 的 Go 软内存目标设为 80 MiB、并行度设为 2、文件描述符上限设为 2048，关闭并发拨号。LAN DNS 最多缓存 128 条，并发转发上限 32。自动测速每 10 秒最多 4 个节点，成功的周期测速不写审计，失败仍记录。保留安全检查频率。内存目标不等于进程硬上限。

新配置优先选择 TProxy，缺少支持时整段接管可选 TUN，无法透明转发则使用普通代理。已有策略保持原样。IPv6 透明接管仍依赖 TProxy。单文件 Netplan + networkd 支持默认通配 DHCP 配置。新固定 IP 仅绑定当前网卡，保留其他网卡默认匹配和 IPv6。先保留路由器地址，再使用本地网络中的设置固定 IP 功能。

## 已验证的范围

在一台运行 Armbian Bookworm 的 ARMv7 玩客云上，已用 Windows 终端验证 IPv4、IPv6 分流、重启恢复和 IPv6 通告失效后的回退。此次没有更改主路由。终端仍可能直接查询上游 DNS，需同时查看网关连接记录和浏览器资源加载情况。详见[测试报告](TEST_REPORT.md)。

## 实机验收

仅限有备份、串口或独立恢复手段的专用 S805 设备。本文不提供固件。先按社区固件说明验证 Armbian Debian 12 Minimal 的网卡、eMMC、时钟、重启。记录板号、固件来源、内核及校验值。

1. 在上级路由为网关分配保留地址，默认网关仍指主路由。核对 uname -a、dpkg --print-architecture、free -m、df -h、ip -j addr、ip -j route、/dev/net/tun 和 nft list tables。armhf 只在 ARMv7 兼容系统上测试。
2. 按安装手册装 armhf 预览包，先只开网页，再依次测试官方组网、测试 Headscale、显式代理、两者并行。每步保留可用 SSH 控制台和主路由原配置。
3. 按 tests/integration 的隔离步骤在内核上验证 TPROXY、策略路由和 NAT。缺少模块时保持降级，不更换内核。先验证单台终端，再决定是否开启整段接管。IPv6 自动接管会向整个局域网通告网关与 DNS，启用前请确认上游和其他网关没有冲突。
4. 可在独立终端运行 sudo bash tests/integration/soak.sh > soak.csv，默认每分钟记录一次，共 4321 次。保留原始文件，重启后另起文件并说明时间缺口。每分钟采集 MemAvailable、进程 smaps_rollup、thermal_zone、网卡计数器、磁盘与内核错误。各模式测 5 分钟 CPU、API P95、吞吐与功耗。连续 72 小时检查 OOM、掉线和配置漂移，目标空闲可用内存至少 250 MiB，常用接口 P95 不超过 500 ms。
5. 专用可恢复测试卡执行 10 次重启、故障注入、确认超时、无效订阅与受控断电验收。每次核查其他防火墙、默认网关、DNS、尾网访问及恢复日志。实测前均为 BLOCKED。

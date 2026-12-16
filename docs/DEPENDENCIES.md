# 组件核查 · 2026-12-12

四个仓库在 reference/ 下浅克隆，git describe 校验 tag，完整 commit 见 [锁文件](../components.lock.json)。重建参考树用 git clone --depth 1 --branch TAG URL reference/NAME。只参考接口，不运行参考项目的安装程序。

- [Tailscale CLI](https://tailscale.com/docs/reference/tailscale-cli) 的 cmd/tailscale/cli/up.go 接受 file: 密钥，交互 JSON 分两段。set.go 用单项偏好，ipn/ipnstate/ipnstate.go 中 CurAddr 为空不能证明不可达。[Headscale](https://headscale.net/stable/ref/routes/) 要分开看发布、审批和 ACL。保留 wgengine/router/router_linux.go 管理的路由和防火墙。
- [Mihomo](https://github.com/MetaCubeX/mihomo/releases/tag/v1.19.34) main.go 提供 -t -d -f。hub/route/proxies.go 的选择走 PUT、延迟走 GET，地址段应编码。[mixed 与 tproxy](https://wiki.metacubex.one/en/config/inbound/port/) 是不同入口。
- ShellCrash scripts/starts/fw_nftables.sh 的 mark、分流与 fw_stop.sh 清理配套。这里不复用其脚本，按 [Linux 内核说明](https://www.kernel.org/doc/html/latest/networking/tproxy.html) 分开处理透明 socket 与策略路由。
- metacubexd packages/ui/composables/useApi.ts、useBatchLatencyTest.ts 对代理名编码，区分 delay 与通用请求。本项目仅返回分组、延迟和聚合计数。
- [Tailscale stable](https://pkgs.tailscale.com/stable/) tarball 的 .sha256 和 Mihomo GitHub Releases API asset.digest 独立于本地文件核对，仍依赖上游账号与 HTTPS，未作独立签名背书。生产优先使用官方签名 apt 源指定版本。arm 与 armv7 是不同上游命名，不能据此推断硬件通过。

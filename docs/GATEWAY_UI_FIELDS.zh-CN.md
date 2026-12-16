# 五六零网关管理台 · UI 字段对照

适用于 Figma 中以「560 ·」开头的 26 张画板。每个页面都有浅色与深色两版。示例值只用于排版，不代表部署环境。原型中的「查看只读状态」是评审入口，实际产品按账户权限和连接状态自动展示。

以 1.0.0-alpha.12 的独立 Web 进程和工作区源码为依据。接口路径省略 /api/v1/ 前缀，响应字段从 data 开始。下表区分实测返回的键、源码定义的键和 UI 计算值。只核对了读取结果和临时实例初始化，没有执行网络变更。

## 01 运行概览

| 界面 | 接口字段 | 展示规则 |
|---|---|---|
| 顶栏及运行时间 | system/status → host, arch, kernel, version, uptime | 实测。时长由秒转换为天、小时、分 |
| CPU 使用率 | ticks, idle | 相邻采样计算 100 × (1 − Δidle / Δticks)，初次采样等待下一帧 |
| 内存、磁盘使用率 | total, avail, disk, free | 分别计算 1 − avail/total、1 − free/disk，分母无效展示 —。alpha.13 新增 blockSize，磁盘块数乘以它得到字节数 |
| 接口流量 | interfaces[].name, rx, tx, time | 非回环接口计数差除以采样间隔。接收蓝色，发送青色。计数器重置时重新采样 |
| 网络接口 | system/interfaces → interfaces[].name, up, ips, mac, rx, tx | 实测。地址保留前缀长度，表格展示累计量 |
| 服务状态 | load, temperature, tun, forward | 实测。温度不可读不填 0。组网及代理状态见下文 |

## 02 异地组网

| 区域 | 字段或来源 | 交互 |
|---|---|---|
| 状态 | mesh/status → BackendState, TailscaleIPs, Approval | 运行状态和路由审批分别显示，提交不表示审批通过 |
| 连接 | Server, Hostname, Tags, Key, Force, Reuse | 控制面、主机名、标签、预授权密钥、强制认证、复用配置。密钥仅输入 |
| 子网与出口 | Routes[], Exit, AcceptRoutes, AcceptDNS | 通告网段、出口、接收路由、尾网 DNS 分别预览 |
| Mesh 出口 | Kind=meshproxy, Enabled, Mode, ViaNode, Devices[], DNS, Failure | smart 智能分流、global 全局代理。选择支持 UDP 的 VLESS 节点和 1 至 64 台已知设备 |
| 联动流量 | changes/current → link.direct, link.proxy, link.dns, link.classify | 按字节格式化。classify 决定显示「送入分流」或「VLESS 代理」 |

## 03 代理总览

| 区域 | 字段 | 规则 |
|---|---|---|
| 运行摘要 | proxy/status → Version，proxy/traffic → count, down, up，changes/current → proxy.nodes | 未连接与未启用分别显示。累计量不加 /s |
| 显式代理 | Enabled, Mode, LAN, Port | rule 按规则、direct 直连、global 全局。HTTP / SOCKS 默认 7890 |
| 高级配置 | ControllerPort, TProxyPort, DNSPort, ProxyDNS | 端口默认 9090、7893、1053。上游留空关闭内核 DNS |
| 导入及来源 | YAML, Devices, Password | 文件不超过 1 MiB。留空沿用原配置，凭据不回显 |
| 分流 | Routing.DirectSites, ProxySites, Strategy, Primary | 直连优先。fixed 固定、fallback 故障转移、url-test 延迟优选 |
| 设备覆盖 | Routing.Assignments[].IP, Mode, Node | smart、global、direct。节点可跟随默认 |
| 设备排行 | changes/current → meters[].IP, Upload, Download | 合计为上传加下载，速率用两次合计差计算。切换记录取 switches |

## 04 订阅管理

| 区域 | 字段 | 规则 |
|---|---|---|
| 来源 | Name, URL, Scope, PlainHTTP, Confirm | HTTPS 地址或多行 VLESS，粘贴后隐藏原文。特殊来源单独确认 |
| 计划 | Daily, Interval, Disabled | 拉取间隔按小时，暂停和手动拉取区分。本地链接不显示远端计划 |
| 列表 | subscriptions → id, name, links, disabled, hours, updated, due, failures, attempted, result, scope, plain | 分开显示上次成功和最近尝试。当前缓存与上一版本均需预览后应用 |

## 05 节点规则

| 区域 | 字段 | 规则 |
|---|---|---|
| 节点 | Item.Name, Type, Server, Port, Username, Password, UUID, Cipher, TLS, UDP, SNI | 按协议展开，凭据不进入列表 |
| 传输 | Network, Servername, AlterID，表单 Path, Host, Service | 按 TCP、WebSocket、gRPC 显示对应输入 |
| 测速与分组 | proxy/batch → Settings.Devices，proxy/groups | 一次最多 20 个节点。至少两个节点才可生成自动优选组 |
| 分流规则 | Rules[]，表单 type, value, action | 从上到下匹配，MATCH 放在末尾。移动或删除后检查并预览 |

## 06 设备管理

| 区域 | 字段 | 规则 |
|---|---|---|
| MAC 变更提醒 | neighbors[].dst, lladdr | 合并同接口、同网段的邻居与已登记设备，MAC 不符时提醒复核 |
| 设备例外 | Clients[].IP, Name, MAC, Policy, Failure, DNS | IPv4、备注、MAC 提示、策略、故障行为、允许 LAN DNS |
| 策略 | proxy、direct、mesh、deny、off | 规则代理、直连、仅组网、禁止转发、旧版不接管。整段接管时 off 拒绝经本机转发 |

## 07 网络设置

| 区域 | 字段 | 规则 |
|---|---|---|
| 旁路 | Gateway, Enabled, Interface, LAN, CIDR, Router | 区分接管范围与启用状态。整段接管时显示上级路由和默认策略 |
| 恢复 | NAT, Failure, IPv4 | 整段接管自动启用回程 NAT。direct 允许直连，block 阻断。预览前确认管理范围和本机恢复通道 |
| DNS | DNS, ViaProxy, Upstream, DNSFallback, Cache, TestDomain | 受限 DNS、内核解析、公网主备上游、缓存条数、探测域名 |
| 内部解析 | Domain, Resolver, ReverseCIDR, TailDomain, TailResolver, InternalTest | 分开显示内部与尾网域名、解析器、反向网段及内部探测域名 |

## 08 服务组件

components 返回 architecture、states、targets 及组件版本。依次展示 web、tailscale、mihomo、dns、agent、recovery 六项状态，平台版本键为 gateway。只有 Tailscale、Mihomo、DNS 显示重启。存在锁定版本时才显示安装入口。system/preflight 用 name、ok、required、note 区分必要条件和可选能力。

## 09 日志诊断

操作审计 logs 实测字段为 time、user、action、result。按 action 筛选，offset 每次移动 50 条。返回码 403、409、429 分别提示权限受限、配置冲突、请求频繁。服务事件 logs/services 使用 timestamp、unit、event、priority，时间戳按微秒处理，支持全部、警告及以上、错误及以上。诊断导出对应 diagnostics/export。

## 10 系统设置

| 区域 | 字段 | 规则 |
|---|---|---|
| 账户 | users → name, role, disabled | 实测。区分管理员和只读。改密表单 Current、Password，新密码至少 12 个字符 |
| 会话 | auth/sessions → id, user, source, until, current | 实测。当前会话不显示撤销按钮 |
| 入口 | system/access → active, configured, Address, CIDR | 实测。区分未配置、监听失败和已开启。Cert、PrivateKey 只输入 |
| 外观 | setup/status → site / defaults → name, headline, description, loginHint, copyright, filing, color, revision | 实测。alpha.13 默认色 #6D50F5。编辑使用 system/site |
| 备份与恢复 | Passphrase, Section | 默认脱敏。代理、设备与 DNS、组网偏好和订阅按类型处理。安全模式独立确认 |

## 跨页状态与原型验收

1. 从网络设置点击「检查冲突并预览」，对照 before、after、rules、resources。提交包含 expected_revision、Timeout、RequireSSH。超时选项为 60、120、180、300、600 秒。
2. validated 状态允许应用并进行健康检查。awaiting_confirm 状态提示验证客户端连接。requireSSH 为真时还需新建并保持 SSH 会话。确认或撤销后返回网络设置。原型仅演示跳转，不调用变更接口，也不模拟真实倒计时。
3. 读取 changes/current、mesh/status、proxy/status、proxy/groups、proxy/traffic、components、logs/services、system/preflight 时，独立实例返回 503。相关字段依据源码，订阅记录也未取得有效样本。不可用时保留可读资源，禁止网络操作，不将缺失值当成零。
4. 只读权限和 Agent 不可用是两个独立条件。原型合并演示两者同时出现。权限按 auth/me 的 Role 判定。主题切换保持当前页面。

核对依据为 web/src/main.tsx、controls.tsx、mesh-exit.tsx、routing.tsx、site.tsx，internal/core 下的 common.go、routing.go、link.go、proxy.go 及 api/openapi.yaml。部分高级字段在此列出供展开表单使用，未逐一制作弹窗。

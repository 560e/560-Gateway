<div align="center">
  <img src="web/public/gateway.svg" alt="" width="76" height="76">
  <h1>560 Gateway · 五六零网关</h1>
  <p><strong>在一台 Linux 设备上管理异地组网、局域网分流与 DNS。</strong></p>
  <p>
    <a href="https://github.com/560e/560-Gateway/actions/workflows/check.yml"><img alt="构建与测试" src="https://github.com/560e/560-Gateway/actions/workflows/check.yml/badge.svg?branch=main"></a>
    <a href="https://github.com/560e/560-Gateway/releases"><img alt="最新发布版本，含预发布" src="https://img.shields.io/github/v/release/560e/560-Gateway?include_prereleases&amp;label=release&amp;color=215FE5"></a>
    <a href="docs/INSTALL.md"><img alt="Debian 12 和 13" src="https://img.shields.io/badge/Debian-12%20%7C%2013-A81D33"></a>
    <a href="LICENSE"><img alt="MIT License" src="https://img.shields.io/badge/license-MIT-087F6A"></a>
  </p>
  <p>
    <a href="#快速开始">快速开始</a> ·
    <a href="#控制台截图">控制台截图</a> ·
    <a href="#使用场景">使用场景</a> ·
    <a href="#硬件与系统">硬件与系统</a> ·
    <a href="https://github.com/560e/560-Gateway/releases">下载发行包</a> ·
    <a href="#文档导航">文档导航</a>
  </p>
</div>

**[v1.0.0-alpha.28 已发布](https://github.com/560e/560-Gateway/releases/tag/v1.0.0-alpha.28)** · 海岸主题控制台现已包含在玩客云、ARM64 和 x86-64 安装包中。已安装 Alpha.27 的设备执行 `sudo 560 update`，服务恢复后刷新控制台即可看到新界面。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/overview-dark.png">
  <img src="docs/overview.png" alt="五六零网关运行概览，展示资源占用、接口流量、服务状态与网络接口。截图使用演示数据。" width="100%">
</picture>

五六零网关适合单网口小主机和 ARM 开发板。只需异地访问时，配置 Tailscale 即可。只需上网分流时，导入代理节点并选择要接管的设备。两项功能也可以同时使用。

> [!IMPORTANT]
> 当前为 **Alpha 测试版**。请在能通过本地控制台恢复的专用设备上试用。安装完成后，网关不会自动接管流量、更改 DNS 或加入 Mesh。

## 快速开始

### 1. 安装或升级

**已安装 Alpha.27 或更新版本**，执行 `sudo 560 update`，也可以在 `sudo 560` 菜单选择 **10 · 在线升级网关**。命令从 GitHub 检查版本，校验下载，备份旧包和配置，再升级并检查管理入口。失败时自动尝试回滚。不会补装或更新代理和组网组件。[升级与恢复](docs/ONLINE.md#升级与恢复)

**首次安装或从 Alpha.26 及更早版本升级**，使用下面的安装脚本。仅升级网关时在命令末尾加 `--skip-components`。

适用于运行 systemd 的 Debian 12/13 和对应的 Debian 系 Armbian。请先准备 Bash、curl、Python 3 和可用的 APT 软件源。使用 root 时可去掉 `sudo`。

```bash
curl -fsSL https://raw.githubusercontent.com/560e/560-Gateway/main/install.sh -o 560-install.sh &&
sudo bash 560-install.sh
```

安装器从 GitHub Releases 选择最新正式版，暂无正式版时选最新 Alpha。安装包通过 SHA-256 校验后才会执行。**再次执行即可升级**，同版本跳过主程序重装。默认按架构从官方源下载缺少的 Mihomo 和 Tailscale，校验 SHA-256 后安装。新装的 Tailscale 会启动并等待授权，Mihomo 需配置后启用。升级会备份配置并短暂重启服务，健康检查失败时尝试回滚。

如需使用自建下载源，请参阅[可选镜像配置](docs/ONLINE.md#可选镜像)。

<details>
<summary><strong>指定版本、仅检查环境或离线安装</strong></summary>

从 [GitHub Releases](https://github.com/560e/560-Gateway/releases) 选择版本，下载所需文件并对照该版本的 `SHA256SUMS` 校验。

| 文件 | 用途 |
| --- | --- |
| `install.sh` | 在线安装或升级，执行 `sudo bash install.sh` |
| `560-install.run` | 包含全部架构，复制到目标机后执行 `sudo bash 560-install.run` |
| `*-x86-64.tar.gz` | 仅含 amd64 软件包及维护脚本 |
| `*-armbian.tar.gz` | 含 armhf、arm64 软件包及维护脚本 |

仅检查时执行 `sudo bash install.sh --check`，仍会下载并校验安装包。完全离线时需预装依赖或准备本地软件源。当前发行包没有独立签名，详见[发布与校验](docs/ONLINE.md)。

</details>

### 2. 打开控制台

**玩客云首次安装**　使用上面的在线安装命令或单文件安装器后，在设备 SSH 终端执行以下命令，查看管理地址、证书指纹和有效期为 15 分钟的一次性令牌。

```bash
sudo 560 14
```

识别到 ARMv7 玩客云时，新装默认设置系统主机名 `560getway`，并通过 Avahi 提供 [局域网入口](https://560getway.local:56080)。不支持 mDNS 时使用终端显示的 IP 地址。首次访问先通过可信 SSH 核对自签名证书指纹并建立信任，也可以使用下面的 SSH 隧道。多台设备请为每台指定不同的 `--lan-name`，详见[玩客云指南](docs/ONECLOUD.md)。

**其他设备或需要备用入口时**，在管理电脑上建立 SSH 隧道。将 `user@GATEWAY_IP` 替换为网关的 SSH 用户名和地址，保持终端打开。

```bash
ssh -N -L 56080:127.0.0.1:56080 user@GATEWAY_IP
```

通过隧道访问 [http://127.0.0.1:56080](http://127.0.0.1:56080)。两种入口的首次登录都使用 `admin / admin` 打开设置向导，验证令牌并设置新密码后才能管理设备。已初始化的设备沿用原账号。

### 3. 验证第一台设备

1. 在 **节点管理** 导入订阅或 `vless://` 链接，测试节点连通性。
2. 启用规则模式和支持 UDP 的 VLESS 节点。在 **代理总览** 查看内置 AI 分流，按需补充自定义代理和直连站点。
3. 在 **本地网络** 选择「指定设备」，先用一台终端验证访问结果，再决定是否启用「整段接管」。

### 4. 按需启用智能 DNS 和 IPv6

在 **本地网络 → DNS** 打开「受限 DNS」和「智能分流」。代理名单使用节点加密解析，直连名单使用本地上游。其他域名先查本地，再根据返回地址决定是否用加密 DNS 复查。查看「加密 DNS 探测」可以确认最近一次探测结果。

要让局域网终端自动发现 IPv6 网关，在「整段接管」下开启网关和「IPv6 接管」，再开启「IPv6 自动接管」并保存。**此选项默认关闭，启用后影响整个局域网。** 网关通告自己的下一跳和 DNS，地址前缀仍由上游分配。故障时撤回通告，突然断电后最后一条通告的有效期为 36 秒。

接管能力取决于网络路径和终端。IPv4 流量仍需经过本机。终端可能继续使用主路由的 DNS，也可能使用独立加密 DNS。请对照[智能 DNS 与异常处理](docs/OPERATIONS.md#智能-dns-与异常处理)验证实际分流。

使用单网口旁路时，请保留主路由的 WAN 默认路由，避免形成转发环路。详见[旁路网关配置](docs/OPERATIONS.md#单网口旁路网关与站点分流)。

## 控制台截图

以下截图和页首运行概览均来自 Alpha.28 发布构建，使用演示数据。图片跟随系统外观显示，也可点击链接对比两种主题。

<details>
<summary>登录控制台</summary>

使用网关本地账号登录，首次使用时按向导完成初始化。 [浅色](docs/login.png) · [深色](docs/login-dark.png)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/login-dark.png">
  <img src="docs/login.png" alt="五六零网关 Alpha.28 · 登录控制台" width="100%">
</picture>

</details>

<details>
<summary>异地组网</summary>

查看组网连接、已通告的子网和远端路由，按需启用出口联动。 [浅色](docs/mesh.png) · [深色](docs/mesh-dark.png)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/mesh-dark.png">
  <img src="docs/mesh.png" alt="五六零网关 Alpha.28 · 异地组网" width="100%">
</picture>

</details>

<details>
<summary>代理总览</summary>

查看代理运行状态、站点分流规则和各设备的流量。 [浅色](docs/proxy.png) · [深色](docs/proxy-dark.png)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/proxy-dark.png">
  <img src="docs/proxy.png" alt="五六零网关 Alpha.28 · 代理总览" width="100%">
</picture>

</details>

## 1.0.0-alpha.28 更新

- 登录页和控制台采用海岸主题，更新了运行指标卡片、页面背景和深浅色外观。
- 手机端重新排列设备表格、卡片和操作区，便于查看和编辑。
- 每次打包都检查三个架构的网关程序是否包含当前构建的脚本、样式和图片。

## 1.0.0-alpha.27 更新

- 新增 `560 update` 和菜单选项 10。已是最新版本时不下载安装包，也不重启服务。
- 独立的 systemd 服务执行升级，SSH 断开后仍可继续。回滚现在同时恢复网关系统设置、管理数据、代理与 DNS 配置以及旧版程序。

## 1.0.0-alpha.26 更新

- **玩客云安装**　依赖下载失败时自动刷新 APT 索引并重试一次。新装时根据实际私网 IPv4 和掩码开放管理入口，升级保留原有设置。
- **终端管理**　SSH 登录后运行 `sudo 560`。用 `560 2` 查看服务状态，`560 5` 重置管理员密码，`560 6` 修改用户名，`560 14` 查看管理信息。
- **独立使用**　安装器默认补齐 Tailscale 和 Mihomo。只需组网时直接登录 Tailscale，只需代理时导入节点并启用代理。两者都不配置时保留原网络。
- **组网导入**　在「异地组网 → 一键导入」粘贴命令，核对地址并点击「授权并连接」。网页记住授权，管理员已有的系统锁定仍然有效。子网和出口另行保存。[查看操作步骤](docs/OPERATIONS.md#从-560-mesh-一键导入)

## AI 分流与连接诊断

**AI 平台分流**　打开「代理站点」或「直连站点」，展开「内置 AI」按公司查看。默认收录 193 条去重域名规则，包含子域名，不占自定义额度。升级保留已有列表；自定义直连优先，其次是自定义代理，再匹配内置规则。

| 智能分流默认走向 | 平台 | 域名规则 |
|---|---|---:|
| 代理 | ChatGPT、Gemini、Claude、Grok、Copilot、Meta AI、Perplexity、Le Chat | 122 |
| 直连 | DeepSeek、豆包、千问、Kimi、腾讯元宝、文心一言、智谱清言 | 71 |

**QUIC 兼容模式**　在「站点与设备分流」默认开启。IPv4 和 IPv6 透明代理以及组网出口联动中，需要代理的 UDP 443 流量会被拒绝，支持回退的浏览器可以改走 TCP。直连流量保持原策略。仅支持 UDP 443 的应用可关闭此项。

**节点诊断**　在「节点管理」手动测速，查看 Google 静态资源的 QUIC 握手、证书链、有效期、SHA-256 指纹和内嵌 SCT 数量。网关验证通过并不保证浏览器接受证书。遇到证书透明度报错，请先检查浏览器更新，保持证书验证开启。

详见[分流与故障排查](docs/OPERATIONS.md#quic-兼容模式)及[本版测试范围](docs/TEST_REPORT.md)。

## 使用场景

| 你想做什么 | 控制台入口 | 可配置内容 |
| --- | --- | --- |
| 从外地访问家中设备 | **异地组网** | 导入 560-Mesh 接入命令，通告子网或出口节点，查看审批状态 |
| 让不同终端使用不同线路 | **本地网络** | 固定本机 IPv4、指定设备策略、设置代理故障时的处理方式 |
| 为特定网站选择出口 | **代理总览** | 管理代理与直连列表，用 `#标题` 分类，配置 DNS 分流 |
| 比较节点与维护订阅 | **节点管理** | 导入链接、测试延迟、维护分组与匹配规则 |
| 定位网络故障 | **运行概览 · 日志诊断** | 对照接口流量、服务事件与操作记录 |
| 维护网关 | **服务组件 · 系统设置** | 检查组件更新、管理账号、备份和恢复配置 |

## 硬件与系统

在目标机运行 `dpkg --print-architecture` 查看系统架构。在线安装器会自动选包。

| 系统架构 | 常见设备 | 发行包 |
| --- | --- | --- |
| `amd64` | x86-64 小主机、软路由、虚拟机 | x86-64 |
| `arm64` | 运行 64 位 Armbian 的 ARM 设备 | Armbian |
| `armhf` | 玩客云等 ARMv7 设备 | Armbian |

玩客云可参考 [Armbian 与轻量模式指南](docs/ONECLOUD.md)。已用玩客云和 Windows 终端验证双栈分流及 IPv6 路由回退。其他设备的表现取决于内核和终端路由策略。更多信息见[测试报告](docs/TEST_REPORT.md)。

## 文档导航

| 主题 | 资料 |
| --- | --- |
| 安装维护 | [安装与卸载](docs/INSTALL.md) · [在线升级与镜像](docs/ONLINE.md) · [备份与恢复](docs/OPERATIONS.md#备份与恢复) |
| 网络配置 | [Mesh 导入](docs/OPERATIONS.md#从-560-mesh-一键导入) · [网络配置](docs/NETWORKING.md) · [站点分流示例](docs/ai-proxy-sites.txt) |
| 开发参考 | [系统架构](docs/ARCHITECTURE.md) · [OpenAPI](api/openapi.yaml) · [安全设计](docs/SECURITY.md) · [开发进度](docs/PROGRESS.md) |

<details>
<summary><strong>从源码构建与本地开发</strong></summary>

项目使用 Go、SQLite 和 React，生产服务由 systemd 管理。构建环境需要 Linux、Go 1.26.12、Node.js 24、npm、Bash、Make 和 dpkg-deb。

```bash
git clone https://github.com/560e/560-Gateway.git
cd 560-Gateway
make build
```

发行文件位于 `dist/releases/`。只需运行本地控制台时，在项目根目录执行以下命令。

```bash
npm --prefix web ci
npm --prefix web run build
mkdir -p -m 700 .local-dev
CGO_ENABLED=0 go run ./cmd/gateway serve -data .local-dev
```

打开 [本地控制台](http://127.0.0.1:56080)，从 `.local-dev/setup.token` 读取初始化令牌。未连接 Agent 时，修改网络的操作不可用。

</details>

## 反馈与许可

提交 [Issue](https://github.com/560e/560-Gateway/issues) 时，请附上网关版本、系统架构、复现步骤和脱敏日志。请勿上传初始化令牌、订阅链接、密钥或完整备份。

[MIT License](LICENSE) · [第三方软件声明](THIRD_PARTY_NOTICES.md) · © 2026 五六零人工智能

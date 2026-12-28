# 安装与卸载 · Alpha

仅在可独立恢复的专用 Debian 12/13 或 Debian 系 Armbian 测试机使用。核对 dpkg --print-architecture 和 uname -m。amd64 用 x86-64 v1，armhf 用 ARMv7 GOARM=7。需要 systemd、adduser、iproute2、ca-certificates，网络功能需 nftables，独立 DNS 需 dnsmasq-base，下载内核需 curl。未验证 Ubuntu 安装。

## 已安装设备在线升级

Alpha.27 起，在 SSH 执行 `sudo 560 update` 或选择终端菜单 **10**。自动校验、备份和升级，保留已有账号、规则与组网设置，失败时尝试回滚。旧测试版先按[升级与恢复](ONLINE.md#升级与恢复)执行一次引导升级。

## 单文件一键安装

从可信渠道获取 dist/releases/560-install.run，独立核对 SHA-256。它包含两套发行包，可直接复制到目标机，无需预装下载工具。网络依赖由 apt 获取，离线环境需准备本地软件源或预装依赖。同版本跳过主程序重装。升级旧版请运行 `sudo bash 560-install.run --upgrade`，安装器会优先使用已校验的缓存旧包，缺少旧包时可能需要联网安装 dpkg-repack。已启用签名校验且缺少原签名包时，请按下文使用 upgrade.sh。升级前请独立备份，保留本地恢复入口。

~~~bash
sudo bash 560-install.run
~~~

附加 --check 可仅检查架构、包和系统，默认从官方源下载并校验缺少的 Mihomo 和 Tailscale，同版本重跑可补装。可通过 --skip-components 跳过。离线时将 components.lock.json 对应架构的原始文件按原名放入 /var/cache/560-gateway/。需要 systemd 和至少 240 MiB 临时空间。不会自动接管网卡、切换 DNS、加入 Mesh 或启动透明代理。安装成功后按下文第 3 步连接。

## 分架构安装

发布目录为 dist/releases。x86-64 版包含 amd64 包，Armbian 版包含 armhf 和 arm64 两个包。解压后进入对应目录，安装程序通过 dpkg 自动选择。玩客云 S805 请使用 Armbian 版。两者均为应用安装包，不能用作刷机镜像。

1. 在构建机核对 dist/releases/SHA256SUMS，从可信途径把对应架构的 tar.gz 和已核对摘要复制到测试机。在空目录解压。压缩包内含 deb、脚本及组件清单。离线需预装依赖并准备官方组件。SHA256SUMS 未签名，同目录文件不能证明来源。
如有独立的发布签名密钥，可在构建环境通过 GW560_SIGNING_KEY 指定外部 RSA 私钥文件。安装机通过独立可信通道部署对应公钥到 /etc/560-gateway/release.pub。脚本发现公钥或 deb.sig 任意一个时要求两个都存在且 OpenSSL SHA256 验签通过。本次本地 Alpha 包没有发布签名。脚本本身和外部压缩包的可信来源需独立核对。

2. 运行以下命令，检查已有服务、端口、接口与磁盘。已有 56080 监听需先分析归属。默认启动恢复守护、Agent、管理界面和新装的 Tailscale。

```bash
sha256sum -c SHA256SUMS
sudo bash install.sh --preflight
sudo bash install.sh
sudo cat /var/lib/560-gateway/web/setup.token
```

3. 管理电脑执行 ssh -N -L 56080:127.0.0.1:56080 user@GATEWAY_IP，访问 http://127.0.0.1:56080 。令牌 15 分钟内一次有效。未初始化且令牌过期时在本机 sudo systemctl restart 560-gateway 后重新读取。首次使用 admin / admin 打开向导，输入令牌并设置 2–32 位用户名和至少 8 字符的唯一密码。已初始化设备请使用原账号。
4. 代理内核默认安装，手动补装可执行 sudo bash mihomo.sh 或 sudo bash mihomo.sh /绝对路径/已下载的.gz。脚本按 mihomo.lock 校验官方压缩包，安装到项目专属路径，不覆盖 PATH 里的旧内核。联网获取需要 curl。控制器 127.0.0.1:9090 和代理端口须空闲。
5. 新装的 Tailscale 默认启动并允许平台管理，加入组网仍需授权。已有服务默认只读。专机同意接管时用 sudo touch /etc/560-gateway/manage-mesh。首次使用自建控制面，在网页核对 HTTPS 根地址并点击「授权并连接」。如系统管理员已设置 /etc/560-gateway/control-url，该地址仍优先锁定。切换前需准备本地控制台并单独注销旧身份。

初始化后，从回环管理页的系统设置中配置附加 HTTPS 入口。指定本机私网或组网 IP、1024 以上端口、可信来源 CIDR（最多 16 个，以英文逗号分隔）、含对应 IP SAN 的证书链及私钥。新入口独立运行，若地址或证书失效仍可从回环入口关闭并重新配置。请在主机防火墙限制可信来源，禁止公网映射。

设备通过局域网和组网访问同一入口时，来源 IP 可能不同。管理员可以在已获准的 HTTPS 会话中打开「系统设置 → 管理入口与 HTTPS → 编辑」，每次添加一个可信设备地址。保存后立即生效，已有来源保留。移除来源或修改证书仍需从回环入口操作。

组件维护只接受安装包清单中的版本。Mihomo 在停止设备策略和代理后可通过组件页安装，校验压缩包摘要并以低权限验证版本。更新现有 Tailscale 需撤回路由与出口、在本机授权 manage-mesh 和 allow-apt-update 两个文件，APT 签名源应同时提供新旧版本。维护时保持独立登录通道。

升级工具仅用于同数据结构的测试。先核对目标包源、摘要、旧包和本机空闲空间，确认没有待确认变更。sudo bash upgrade.sh /绝对路径/旧版.deb 旧版SHA256。检查签名、安装包版本、旧包摘要、磁盘、事务和管理入口。失败时保留失败现场并尝试恢复原数据库、代理和 DNS 配置、事务记录及旧包，再检查各服务。要求默认回环管理入口可用。/var/backups 下的敏感副本由 root 单独管理。未验证跨版本迁移，不自动更新 tailscaled 或 Mihomo。

卸载前恢复客户端网络参数。在专机执行 sudo 560-gateway uninstall --keep 保留状态，或 --purge 清除本产品配置。仅删除项目专属内核及软件文件，第三方系统服务与账号保留。清除前单独核对 /etc/560-gateway 和 /var/lib/560-gateway 中是否有要保留的资料。

# 在线安装与升级

默认从 [GitHub Releases](https://github.com/560e/560-Gateway/releases) 下载，无需注册云服务或配置镜像。仓库根目录的 `install.sh` 从 GitHub API 获取发行信息，优先选择正式版，尚无正式版时使用最新 Alpha。发行附件中的 `install.sh` 只安装对应版本，可用于固定版本部署。

## 可选镜像

若已有可信的 HTTPS 文件服务器，按版本标签存放发行文件，例如 `https://downloads.example.org/gateway/v1.0.0/560-install.run`。完成 README 中的脚本下载后，按需指定根地址。

```bash
sudo env GW560_MIRROR=https://downloads.example.org/gateway bash 560-install.sh
```

镜像只提供安装包。仓库脚本仍需访问 GitHub API 获取 SHA-256 摘要。镜像不可用或摘要不符时，安装器尝试同版本 GitHub 附件，校验失败立即停止。无法访问 API 时可使用从可信渠道取得的发行版脚本。摘要校验依赖发布来源的可信性，当前无独立发布签名。系统依赖由 APT 提供。默认从官方源补装缺少的 Mihomo 和 Tailscale，可用 `--skip-components` 跳过。

## 升级与恢复

从 Alpha.27 开始，SSH 登录后执行 `sudo 560 update`，或执行 `sudo 560` 后选择 **10**。命令会查询 GitHub 最近 100 条公开发行记录，优先选择最高正式版，尚无正式版时选择最高 Alpha。只升级网关，不改变组件选择，也不使用自定义镜像。无需配置 GitHub 令牌。网络不可达、API 限流、版本不符或 SHA-256 校验失败时停止。摘要来自 GitHub，不能代替独立签名。

旧版本尚未安装这个命令，先执行一次以下命令。root 可去掉 sudo。

```bash
curl -fSL --proto '=https' --proto-redir '=https' https://raw.githubusercontent.com/560e/560-Gateway/main/install.sh -o 560-install.sh &&
sudo bash 560-install.sh --skip-components
```

升级期间管理服务会短暂中断。菜单使用独立的 `560-gateway-online.service` 执行任务，SSH 断开后可重新登录，执行 `systemctl is-active 560-gateway-online.service` 检查任务是否还在运行，查看命令打印的 `/run/560-upgrade.*` 日志，再用 `dpkg-query -W 560-gateway` 和 `sudo 560 2` 核对版本与服务。日志和备份可能包含私有信息，请勿公开。断电、磁盘故障或旧包恢复失败时需使用本地备份人工恢复，升级前仍建议另存一份独立备份。

也可重复执行安装命令升级。同版本跳过安装，禁止降级。升级前检查待确认的网络变更及服务状态，优先使用缓存的旧包，缺少时通过 dpkg-repack 重建。恢复文件保存在网关的 `/var/backups/gw560.*` 目录。升级或健康检查失败时尝试回滚。使用 release.pub 的设备需另备签名包。详见[安装说明](INSTALL.md)。

## 发布与同步

维护者同步更新项目版本、Debian 包版本和兼容的数据版本范围，通过测试后推送对应的 v 版本标签。Actions 构建并发布安装脚本、单文件安装器、两套架构包和 SHA256SUMS。也可以在 Release 工作流中指定已有标签手动触发。请勿覆盖同名发行版。后续版本须保留 `560-install.run`、GitHub 附件 SHA-256、`--upgrade --skip-components` 和 `560 update` 入口。发版前运行 `sudo bash tests/integration/online.sh`，验证旧版本升级、重复执行和回滚。若变更数据结构，需先提供向前迁移和向后恢复测试，再调整版本范围。

自建镜像可用 Python 3.11 以上版本和 curl，定期以低权限用户在独立目录运行 `packaging/mirror.py`。程序对照 GitHub 官方摘要验证全部文件后切换 latest 链接，失败保留上一版。仅公开版本目录和 latest 下的发行文件，禁止列目录。可通过本地环境变量 `GW560_FETCH_PREFIXES` 设置以空格分隔的 HTTPS 转发前缀，默认只使用 GitHub。同步文件不会自动升级网关。

请将部署地址、证书、访问凭据和现场测试记录保留在仓库外。

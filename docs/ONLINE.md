# 在线安装与升级

默认从 [GitHub Releases](https://github.com/560e/560-Gateway/releases) 下载，无需注册云服务或配置镜像。仓库根目录的 `install.sh` 从 GitHub API 获取发行信息，优先选择正式版，尚无正式版时使用最新 Alpha。发行附件中的 `install.sh` 只安装对应版本，可用于固定版本部署。

## 可选镜像

若已有可信的 HTTPS 文件服务器，按版本标签存放发行文件，例如 `https://downloads.example.org/gateway/v1.0.0/560-install.run`。完成 README 中的脚本下载后，按需指定根地址。

```bash
sudo env GW560_MIRROR=https://downloads.example.org/gateway bash 560-install.sh
```

镜像只提供安装包。仓库脚本仍需访问 GitHub API 获取 SHA-256 摘要。镜像不可用或摘要不符时，安装器尝试同版本 GitHub 附件，校验失败立即停止。无法访问 API 时可使用从可信渠道取得的发行版脚本。摘要校验依赖发布来源的可信性，当前无独立发布签名。系统依赖由 APT 提供。默认从官方源补装缺少的 Mihomo 和 Tailscale，可用 `--skip-components` 跳过。

## 升级与恢复

重复执行安装命令即可升级。同版本跳过安装，禁止降级。升级前检查待确认的网络变更及服务状态，优先使用缓存的旧包，缺少时通过 dpkg-repack 重建。恢复文件保存在网关的 `/var/backups/gw560.*` 目录。升级或健康检查失败时尝试回滚。使用 release.pub 的设备需另备签名包。详见[安装说明](INSTALL.md)。

## 发布与同步

维护者同步更新项目版本、Debian 包版本和升级兼容列表，通过测试后推送对应的 v 版本标签。Actions 构建并发布安装脚本、单文件安装器、两套架构包和 SHA256SUMS。也可以在 Release 工作流中指定已有标签手动触发。请勿覆盖同名发行版。

自建镜像可用 Python 3.11 以上版本和 curl，定期以低权限用户在独立目录运行 `packaging/mirror.py`。程序对照 GitHub 官方摘要验证全部文件后切换 latest 链接，失败保留上一版。仅公开版本目录和 latest 下的发行文件，禁止列目录。可通过本地环境变量 `GW560_FETCH_PREFIXES` 设置以空格分隔的 HTTPS 转发前缀，默认只使用 GitHub。同步文件不会自动升级网关。

请将部署地址、证书、访问凭据和现场测试记录保留在仓库外。

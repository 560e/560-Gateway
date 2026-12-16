# 架构与接口

浏览器 → 非特权 Go HTTP 服务 → 受组权限与 SO_PEERCRED 约束的 Unix Socket → Agent → 官方 CLI / systemd。Web 程序通过 embed 提供静态资源，Linux 设备不用 Node。SQLite 存储用户、订阅索引、定时计划和最近 1000 条操作记录。会话存内存，进程重启失效。高频指标从 procfs 和 sysfs 采集，浏览器只保留 61 个采样点。

- cmd/gateway、internal/api 负责 HTTP、鉴权、CLI 和自动任务。内部协议由 internal/core/common.go 描述。Agent 只处理允许的操作，单次请求 4 MiB 上限，最多八个连接。独占 flock 串行协调，状态查询也可能等待网络操作。
- internal/core/agent.go 和 gateway-recovery 共用 root 专属事务文件。通过同目录临时文件、fsync、rename 和目录同步持久化。只保存当前及前一份配置。预览 10 分钟后失效，应用前检查摘要、revision 和守护心跳。应用成功后默认 120 秒内需从新建立的管理连接发送已认证的确认请求，允许 60 至 600 秒。超时或守护重启补偿。外部并发修改组网偏好时拒绝覆盖。
- [OpenAPI](../api/openapi.yaml) 采用 JSON 格式的 YAML 1.2。配置结构见 [Schema](../schemas/settings.json)。请求以 /api/v1 开头。POST/PUT/DELETE 必须含 JSON 对象和匹配服务器的 Origin。登录返回 data.CSRF，写入随 X-CSRF-Token 发送。修改以管理员会话授权。
- GET /changes/current 取 revision。POST /changes/plan 示例见运维手册。使用 data.id、data.digest 分别传入路径和请求体 Digest，expected_revision 不变。网络预览会返回分配的 mark、表、优先级和规则。应用时重新检查资源与预览是否一致。CLI 使用相同结构。
- 直接登录、断开、注销在 UI 和 API 中另行确认，无法恢复旧身份。代理选择调用本地控制器，连接统计不含网站详情。实时指标使用 GET /events，断开后浏览器自动重连并回退轮询。组件操作、批量测速和异步诊断返回 job，GET /jobs/{id} 读取结果。最多三个任务并行，服务重启时将未完成任务标记为失败。

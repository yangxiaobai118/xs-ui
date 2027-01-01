# Changelog

Notable changes by release. Older releases are on the [GitHub Releases](https://github.com/yangxiaobai118/xs-ui/releases) page.

## v1.1.56

### 发布自动化
- tag 发布流程：新建 release 时用 git log 自动生成 release notes；所有上传任务完成后自动校验资产数量（36）与 SHA-256 checksum
- 新增 Release notify 工作流：Docker 镜像构建完成后汇总 Release / Docker 状态，并可通过 `RELEASE_NOTIFY_WEBHOOK` 发送通知
- 新增 `make release-notes`、`make release-verify`、`make release-watch` 目标

### 修复与清理
- `restartXrayOnClientDepleted` 默认值契约对齐：`GetFactoryDefaults` 继承 `restartXrayOnClientDisable` 的默认值，修复前端默认值契约测试
- 保留期清理（每 6 小时）现在会删除过期的已吊销会话记录
- 移除不再被调用的远端备注修复函数 `reconcilePendingInboundRemarks`
- `node-restart` 测试 mock 同步 `useNodeOverviewQuery` / `summarizeNodes`
- 新增 `NodeHistoryModal` 网速单位（B/s / bit/s）回归测试
- 新增 `CHANGELOG.md`，移除遗留的空 snapshot 目录

**Full Changelog**: https://github.com/yangxiaobai118/xs-ui/compare/v1.1.55...v1.1.56

## v1.1.55

### 安全
- **登出即吊销会话**：新增 `revoked_sessions` 记录，登出时服务端结束该登录，已签发的旧 cookie 立即失效
- 不存在的用户名登录也执行一次 bcrypt 校验，消除用户名枚举的耗时差异
- 登出接口与前端 `signOut()` 在服务端确认成功后才跳转登录页；安全页修改凭据同样走后端吊销
- 旧备份迁移遇到不存在的表会跳过，不再因此失败

### 订阅与面板
- JSON 订阅的外部链接把描述写入 `meta.serverDescription`（Happ 副标题）
- 关联已有客户端时同时搜索备注（comment）；分页选择保留客户端 ID，回传的数字 `id` 不会覆盖客户端 UUID
- VMess 分享链接容忍非字符串标签；geodata 匹配器保留大小写
- zh-CN / zh-TW 统一「双因素认证」等术语，修正流量通知文案

### 节点与 Xray
- Xray 无运行核心时返回磁盘上已安装的版本，概览页版本按钮在未知版本时也可打开切换
- 启动管理核心前清理被终止面板遗留的旧核心进程（POSIX）
- Happ 新增代理 Ping 模式设置（`Proxy-Ping-Mode` 响应头、设置页下拉、14 种语言）
- 节点历史图表的坐标轴与提示框遵循 B/s 与 bit/s 单位选择
- Telegram 广播草稿状态清理移入锁内，避免并发读到中间状态
- 浅色主题下状态标签颜色对比度修正

### 界面
- 路由表单在没有属性时不再留空白行；各弹窗统一紧凑表单间距
- 弹窗可先利用上方空间再滚动；API 文档暗色图标可见
- 节点表头在窄屏换行、数据行不换行

### 发布工具与测试
- 新增 `scripts/release-notes.mjs`、`verify-release.mjs`、`release-watch.mjs` 及说明
- 服务层测试的配置快照写入临时 DB 目录，并移除仓库里遗留的快照文件
- 补齐登出/会话、待删队列、订阅下载鉴权等测试；`golangci-lint-action` 升至 v10

**Full Changelog**: https://github.com/yangxiaobai118/xs-ui/compare/v1.1.54...v1.1.55

## v1.1.54

### 面板与订阅
- 订阅下载改由面板源渲染（`/panel/api/clients/subscription/download/:subId`），避免跨域与混合内容拦截
- 客户端表格列宽重构：拖动只改 `<col>` 宽度、不再逐帧触发 React 状态更新；Client/Group 列随容器自适应，拖动列时表格随之加宽
- 订阅只下发客户端需要的字段并补全缺失项：
  - 只保留当前生效的 transport / security 块，避免服务端密钥外泄
  - 旧 `quicParams.udpHop` 迁移为 `udp` finalmask，证书 pin 统一输出 hex
  - mux 同步写入 `settings.multiplex`（XDRIVE 去掉 QUIC bypass）
  - Clash/Mihomo 不再列出无法连接的节点（Shadowsocks 走 TLS/gRPC/XHTTP、需要客户端还原 finalmask 等）
  - Hysteria2 按 endpoint 套用证书与 finalmask，WireGuard 链接 `dns` 转为 `remoteDNS`
- 节点 Pending Deletes 诊断页面：只读、分页查看待处理/隔离的客户端删除队列与原因统计

### 节点与 Xray
- Xray 预检失败按类型分类返回，不再把核心输出带进状态与通知
- 停止/重启 Xray 前采集最后一份流量并落库，面板关闭时也会 flush
- 内置 Xray 日志接入面板日志，10 分钟窗口合并重复告警
- 节点 fallback 逐条拒绝：节点返回被拒 dest 列表，主节点只删除被拒规则后重推，保留其他规则
- 分享链接与导入兼容性修复：TUIC `zero_rtt`、WireGuard 未转义 key 与 `remoteDNS`、Clash 外部 WG `reserved/mtu/keepalive/dns`、Hysteria2 多端口 authority、raw/splithttp 传输别名

### 界面与国际化
- VLESS Encryption 0/1-RTT 选择器
- 入站编辑器保留自定义 tag，tag 推导纳入 TLS ALPN
- 侧栏切换页面时重置子菜单展开
- 路由正则匹配器逗号处理修复
- Pending Deletes 弹窗及 14 种语言文案

**Full Changelog**: https://github.com/yangxiaobai118/xs-ui/compare/v1.1.53...v1.1.54

## v1.1.53

### IPv6 安全加固
- 地址归一化拒绝带 zone 的 IPv6 地址（如 `fe80::1%eth0`），返回明确错误
- 新增可选变量 `XSUI_IPLIMIT_IPV6_PREFIX`（1–128，默认 `128`）：
  - `128` 保持按单个地址封禁
  - 例如 `64` 会把超限客户端的 IPv6 地址聚合为 `…/64` 后交给 fail2ban，地址轮换也会被封
  - IPv4 与 IPv4-mapped IPv6 不受影响；非法值回退 128 并警告一次；同批重复目标去重
- fail2ban 过滤器的 `Disconnecting OLD IP` 字段从 `<ADDR>` 改为 `<SUBNET>`，同时匹配单 IP 与 CIDR（fail2ban 0.10+）
- 已安装的旧过滤器在更新时自动迁移为 `<SUBNET>`（保留封禁时长），并 reload jail
- `.env.example`、docker-compose 示例与 4 种语言的环境变量 / 安全文档已更新

**Full Changelog**: https://github.com/yangxiaobai118/xs-ui/compare/v1.1.52...v1.1.53

## v1.1.52

### 面板更新检查
- 打开“更新面板”弹窗时重新检查更新，不再沿用页面加载时的旧结果
- 检查失败时显示错误提示和“重试”按钮，不再误显示“面板已是最新”
- 检查中或检查失败时禁用“更新面板”按钮

### 安全修复（同步 3x-ui v3.13.5 第一批）
- JSON / Clash 订阅只下发当前生效的 transport 与 security 配置块，不再带出残留的 REALITY privateKey、TLS 证书、Xdrive secrets 等服务器专属信息；Hysteria 的 masquerade / udpIdleTimeout 不再下发
- 节点 API Token 只发给保存它的服务器：修改地址、端口或证书校验方式后需要重新输入 Token；同一证书保持 pin（hex / base64 任一写法）时继续保留；mTLS 节点可不带 Token
- 节点推送的 fallback 目标按节点上实际运行的监听地址、端口、unix socket 精确匹配，未监听端口和已禁用入站会被拒绝，并自动去掉指向停用入站的 fallback 后重试
- 迁移入站与推送入站走同样的协议白名单、`env:` 引用和 host-reach 校验
- 单个客户端删除失败不再阻塞整个节点同步；无法结算的删除会被隔离记录，客户端重新出现时自动清理
- 告警邮件的标题和字段值做 HTML 转义

### 其它
- 补全 14 种语言的节点 Token 提示文案
- 刷新 API 文档与 OpenAPI

**Full Changelog**: https://github.com/yangxiaobai118/xs-ui/compare/v1.1.51...v1.1.52

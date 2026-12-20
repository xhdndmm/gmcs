# 安全策略

我们非常重视项目的安全性。我们鼓励所有用户向我们报告他们发现的任何漏洞。如果您在 gmcs 项目中发现安全漏洞，请负责任的在[这里](https://github.com/xhdndmm/gmcs/security)进行报告。

## 安全加固记录

本文记录针对安全审计发现的服务端修复、可验证边界与仍存在的风险。
它不是“安全认证”声明，也不代表 gmcs 已经通过第三方渗透测试。

## 已修复问题

### 1. 慢客户端阻塞全局 Tick

- Play 阶段每个会话有独立的有界出站队列（`internal/server/session_output.go`）。
- Tick、广播、实体同步只入队，不再在 Tick 线程执行 `Write`/`Flush`。
- 队列满或写超时（5 秒）立即关闭该连接，慢客户端不能长期占住写锁。
- 底层 `Write` 与 `Flush` 前设置 `SetWriteDeadline`，避免大帧在
  `bufio.Writer` 内部提前写网络时无限阻塞。
- 主动断连使用队列末尾的 close 标记，由 writer 写完断连包后关闭；
  队列满时直接关闭，不等待慢客户端。

限制：登录/配置阶段仍是同步写，但有 5 秒写截止时间；该阶段不在 Tick 线程。

### 2. NaN/Inf 朝向污染玩家存档

- `ParsePlayerRotation`、`ParsePlayerPositionRotation` 同时校验 yaw、pitch
  的有限性。
- `setPlayerPosition` / `setPlayerRotation` 在会话层拒绝非有限姿态。
- `players.json` 序列化前执行 `sanitizePlayerRecord`：位置、朝向、生命、
  饱和度、疲劳度、吸收值中的 NaN/Inf 会被重置并记录警告，单条坏记录不会
  阻止整个存档文件保存。

### 3. 压缩缓冲池提前归还

- `CompressPacketFrame` 先把压缩数据复制到最终帧，再把 `bytes.Buffer`
  放回池中，避免其他 goroutine 复位并覆盖仍在读取的底层数组。
- 新增 `TestCompressPacketFrameConcurrentIntegrity` 并发校验帧内容。

### 4. Configuration 阶段无限占用连接槽

- 配置阶段有不可续期的绝对截止时间（60 秒），每次读超时取“空闲超时”和
  “阶段剩余时间”的较小值。
- 配置阶段最多接受 4096 个数据包。
- 每个 IP 同时处于握手/登录/配置阶段的连接最多 16 个；配置完成后释放该
  配额，正常游戏会话仍受 `max_connections` 限制。

### 5. 同 UUID 重连产生双会话

- `registerPlayer` 检测同 UUID 旧会话后，先把旧玩家实体从观察者处移除，
  发送 `multiplayer.disconnect.duplicate_login`，等待旧会话完成保存/清理，
  再让新会话恢复存档。
- 旧会话退出时如果在线表已指向新会话，不再广播 Player Info Remove 或
  “left the game”，避免把仍在线的新会话从其他客户端玩家列表移除。
- `savePlayerData` 在在线表已指向新会话时拒绝旧会话写入，避免延迟保存
  覆盖新会话进度。
- `TestDuplicateLoginReplacesOldSession` 覆盖旧连接关闭、新会话保留与命令
  仍可处理的流程。

### 6. SwingArm 广播放大

- SwingArm 使用独立令牌桶（20/s，突发 40），并拒绝死亡状态的挥臂。
- 限流后不会再把每个挥臂包一比一放大给 64 格内的所有玩家。
- 注意：Animate 广播仍按包发送，没有按 Tick 合并同一玩家的重复动画；
  限流是当前的主要防护。

### 7. NBT 深层嵌套导致栈溢出

- 客户端可控的网络 NBT（物品组件/文本组件）由 `protocol.SkipNBT` 递归跳过。
  恶意数据包可以构造数千层 Compound/List 嵌套，递归深度随包长增长，
  足以触发 goroutine 栈上限的不可恢复崩溃。
- 现在 `SkipNBT`/`skipNBTValue` 与原版 `NbtAccounter` 一致限制 512 层，
  超过即返回错误并由调用方按非法数据包处理。
- `TestSkipNBTDepthLimit` 与 `TestSkipNBTDeepList` 覆盖 512/513 层与
  10 万层输入。

## 仍存在的风险

- 默认 `online_mode=false` 的离线模式仍按用户名派生 UUID；启动时若离线
  模式配置了 `ops`/`permissions` 会输出显著警告。公网使用时应启用正版验证
  或置于可信代理之后，并限制 `ops`/`permissions`。
- 连接/预认证限制是进程内计数，多实例部署或经过代理时需要在入口层补充
  每 IP/每用户限流。
- `pprof` 默认关闭；开启后没有认证。`cmd/gmcs` 启动时直接拒绝非回环
  `pprof_address`（错误退出），即使绑定回环也只能本地访问，不能作为受认证
  的公网调试接口暴露。
- 没有对真实公网实例做渗透测试；本文件只记录代码层修复与测试结果。

## 验证

```bash
gofmt -l .
go vet ./...
go test ./... -count=1
go test -race ./... -count=1 -timeout=20m
```

最近一次全量验证（2026-12-20，Linux amd64 / Go 1.27.5）：上述单测与 `-race`
均通过（`internal/server` race 993.7s、`internal/world/vanilla` race 311.2s，
0 data race）；真实公网渗透、客户端联机与 2 小时 soak 仍未验证。

安全相关测试位于：

- `internal/protocol/entity_test.go`（非有限朝向）
- `internal/protocol/frame_test.go`（压缩帧并发完整性）
- `internal/server/security_test.go`（配置绝对超时、记录清理、慢客户端入队、
  挥臂额度、同 UUID 重连）

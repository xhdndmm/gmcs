# Minecraft 版本升级清单

gmcs 当前目标版本见 `docs/README.md`（1.21.11，协议 774）。升级到新的
Java Edition 版本时按以下顺序执行；任何一步失败都应停止，不要只改协议号。

## 1. 版本与协议常量

- [ ] 更新 `internal/protocol` 的协议版本常量与 `README`/`TODO` 顶部版本。
- [ ] 检查 Login/Configuration/Play 的 packet ID 表（`internal/protocol/*.go`、
      `internal/server/session_play.go` 的分派）。
- [ ] 跑 `scripts/oracle-check.sh`，用新版官方服务端重新生成/对比包布局。
- [ ] 更新 `docs/PACKET_ORACLE.md` 的覆盖清单与版本说明。

## 2. 数据生成（必须重新生成，不能只改协议号）

```bash
# 官方服务端 data generator（版本对应）
java -DbundlerMainClass=net.minecraft.data.Main -jar server.jar --reports
```

然后按 [CONFIG_AND_TOOLS.md](CONFIG_AND_TOOLS.md) §4 的参数运行
`tools/genregistries`（注册表/方块状态/物品组件/配方）、
`tools/genworldgen`（噪声设置/密度函数/群系/地物/战利品）与
`tools/genstructures`（结构模板与结构数据）。

- [ ] 检查生成器是否有未知节点/缺失引用并 fail-fast，不能静默跳过。
- [ ] 更新 `registry` 的计数器测试（方块/状态/实体/维度/配方数量）。
- [ ] 重新生成 `internal/registry/light_generated.go`、`block_motion_generated.go`
      与方块碰撞/硬度表；`BlockMotion` 快照同时提供 `blocksMotion` 与
      `solidRender`（OCEAN_FLOOR/place_on_ground），不能用碰撞形状代替。
- [ ] 运行 `tools/vgoracle/BlockLight.java` 与 `tools/vgoracle/BlockMotion.java`
      导出新版本快照，再以 `-light`/`-motion` 传给 `tools/genregistries`。
- [ ] 检查数据包与资源包格式版本（1.21.11 `version.json` 为 Data Pack **94.1** / 兼容 **94.0–94.1**、Resource Pack **75.0**；自 1.21.9 起必须用 `min_format`/`max_format` 声明，仅写旧字段 `pack_format` 最高仅允许 **81**，裸写 `pack_format: 94` 会被原版拒绝）。

## 3. 协议与客户端兼容

- [ ] 用 `tools/vandump` 对官方服务端抓包，核对新增/变更包。
- [ ] 检查 NBT/Slot/Entity Metadata/Chunk Paletted Container 的格式变化。
- [ ] 更新 `internal/protocol/oracle` 的期望负载测试。
- [ ] 资源包/注册表包（Configuration 阶段）大小与顺序在新版客户端可用。

## 4. 世界生成与存档

- [ ] 用官方服务端生成参考世界，按 [TODO.md](TODO.md) §2.0 与 §2.4 记录的
      参考世界与对拍方法复跑
      纯地形、cave、地物、结构；记录残差与命令。
- [ ] 检查区块负载版本（`internal/world/storage.go` 的 `chunkVersion`，当前 v21）是否能读取旧档；
      需要时增加迁移版本并更新 `tools/mapconvert`。
- [ ] 检查 `level.dat`/玩家数据/结构起点/实体存档字段变化。
- [ ] 检查结构默认开启（`structuresEnabled`）与 `<WorldDir>/structure_starts`
      的迁移：旧区块不会回溯生成结构；升级后确认结构数据/模板池引用仍完整。
- [ ] 升级后旧世界边界、生物群系、光照与方块状态 ID 不得静默错位。

## 5. 测试与文档

```bash
scripts/test.sh              # gofmt/build/vet/unit/docs links
go test -race ./...          # Linux CI
scripts/bench-baseline.sh    # 需要时更新性能基线
```

- [ ] 更新 README 功能表、TODO 版本/快照、PERFORMANCE 基准环境与数字。
- [ ] 更新 `docs/DOCS_CHECKLIST.md` 中引用的参考世界/协议版本。
- [ ] 在 REVIEW/提交说明中记录未验证项（客户端视觉效果、长时 soak）。

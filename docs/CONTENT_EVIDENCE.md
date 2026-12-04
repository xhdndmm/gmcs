# 1.21.11 内容实现位置索引

> 目的：避免把“注册表有条目”误当成“玩法已完成”。
> 本表只记录代码位置，不把位置存在本身当成完成；只有带参考/回归测试的项
> 才允许在 `UNFINISHED.md` 中标记 `[x]`。

| 内容域 | 实现位置 | 验证/测试 | 当前口径 |
| --- | --- | --- | --- |
| 协议与包 | `internal/protocol/` | `internal/protocol/*_test.go` | 部分包有 oracle；非全部 |
| 方块注册/状态/碰撞 | `internal/registry/blocks_generated.go`、`block_shapes_generated.go` | 注册表测试 | 注册/基础路径，不代表特殊方块行为 |
| 物品注册/组件 | `internal/registry/items_generated.go`、`item_components_generated.go` | `internal/item/*_test.go` | 注册/基础组件，完整组件未完成 |
| 群系与参数 | `internal/world/vanilla/biome.go`、`data/biome_parameters*` | `TestBiome*`、`FEATURE_AUDIT.md` | 运行时覆盖，逐方块未完成 |
| placed/configured feature | `internal/world/vanilla/features*.go` | `TestAllBiomeFeaturesHaveRuntime`、`FEATURE_AUDIT.md` | 204/204 有运行时；0 完整逐方块 |
| 结构 | `internal/world/vanilla/structures*.go` | `TestAllOfficialStructuresBuild`、`STRUCTURE_AUDIT.md` | 34/34 有路径；0 完整逐方块 |
| 生物/特殊实体 | `internal/server/entity*.go`、`arrows.go`、`vehicles.go`、`dragon.go` | `internal/server/*_test.go` | 基础路径，特殊 AI 未完成 |
| 方块交互/容器 | `internal/server/blocks.go`、`containers*.go`、`hopper*.go` | 对应 `*_test.go` | 常见路径，边界未完成 |
| 红石 | `internal/server/redstone*.go`、`piston.go` | `redstone*_test.go` | 计划刻顺序已有测试；绊线/移动活塞未完成 |
| 配方/烹饪 | `internal/server/crafting.go`、`furnace.go`、`brewing.go` | `recipes*`、`furnace_test.go` | 基础配方可运行，特殊配方/解锁规则未完成 |
| 命令/选择器 | `internal/server/commands*.go` | `commands*_test.go` | Brigadier 子集；部分命令未实现 |
| 世界存储/实体持久化 | `internal/world/storage*.go`、`internal/server/*file.go` | 持久化测试 | 基础往返；故障注入未完成 |
| 性能缓存 | `internal/world/vanilla/base_chunk_cache.go`、`feature_region.go` | `BenchmarkWorldPrefetch49` | 有性能测试；长时稳定性未完成 |
| 玩家通关链路 | `portals.go`、`dragon.go`、`ender_eye.go`、`commands_locate.go` | `TestDragon*`、`TestEnderEye*` | 定向通过；真实客户端未验证 |

## 结论

`CONTENT_1.21.11_FULL.md` 中所有逐项条目只标记 `[~]` 或 `[ ]`：

- `[~]`：能找到实现位置，但尚未达到完整原版或逐项验证
- `[ ]`：找不到生成/行为路径

只有 `UNFINISHED.md` 中带明确代码位置和测试的运维/文档项保留 `[x]`。

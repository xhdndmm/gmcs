# Go 文件完成性检查

> 基线：`6b023f2`。只列出仍含 TODO/未实现/暂不支持标记的 Go 文件；无标记文件不在此表。

- Go 文件总数：502
- 仍含标记的文件：42
- 游戏内容未完成清单：见 `UNFINISHED.md`

| 文件 | 标记行 | 当前判断 |
| --- | ---: | --- |
| `internal/protocol/container.go` | 1 | 待逐项检查 |
| `internal/registry/block_shapes_generated.go` | 1 | 少数装饰方块碰撞盒近似 |
| `internal/registry/recipes_generated.go` | 1 | 待逐项检查 |
| `internal/server/brewing.go` | 2 | 待逐项检查 |
| `internal/server/chat_validation.go` | 1 | 聊天签名/校验仍有差异 |
| `internal/server/combat_items.go` | 3 | 三叉戟/横扫等未实现 |
| `internal/server/commands.go` | 2 | 部分命令/药水字段未覆盖 |
| `internal/server/commands_data.go` | 1 | `/data merge/modify/remove` 未实现 |
| `internal/server/commands_data_test.go` | 1 | `/data merge/modify/remove` 未实现 |
| `internal/server/commands_entities.go` | 2 | 待逐项检查 |
| `internal/server/commands_scoreboard.go` | 1 | 待逐项检查 |
| `internal/server/commands_targets.go` | 1 | 待逐项检查 |
| `internal/server/containers_part2.go` | 3 | 待逐项检查 |
| `internal/server/dispenser.go` | 2 | 待逐项检查 |
| `internal/server/enchanting.go` | 2 | 附魔统计/部分附魔未实现 |
| `internal/server/enchants.go` | 1 | 附魔统计/部分附魔未实现 |
| `internal/server/farming.go` | 2 | 农业边角行为近似 |
| `internal/server/fluids.go` | 1 | 流体等级/联动未完全对齐 |
| `internal/server/hopper.go` | 2 | 漏斗实体容器未实现 |
| `internal/server/item_entities.go` | 1 | 待逐项检查 |
| `internal/server/mining.go` | 2 | 挖掘/导管之力等未实现 |
| `internal/server/openables.go` | 1 | 待逐项检查 |
| `internal/server/piston.go` | 1 | 活塞动画/实体推动未实现 |
| `internal/server/placement.go` | 1 | 待逐项检查 |
| `internal/server/portals.go` | 1 | 传送门搜索/框架细节近似 |
| `internal/server/redstone.go` | 1 | 红石计划刻/比较器仍有近似 |
| `internal/server/redstone_extra.go` | 1 | 红石计划刻/比较器仍有近似 |
| `internal/server/session.go` | 1 | 仍有未处理数据包或节流说明 |
| `internal/server/session_part3.go` | 1 | 仍有未处理数据包或节流说明 |
| `internal/server/special_containers.go` | 1 | 特殊容器边界未完全对齐 |
| `internal/server/weather.go` | 1 | 天气/积雪/炼药锅仍有缺口 |
| `internal/world/vanilla/chunkgen_test.go` | 1 | 待逐项检查 |
| `internal/world/vanilla/data.go` | 1 | 地物/结构仍有近似或占位 |
| `internal/world/vanilla/density.go` | 3 | 待逐项检查 |
| `internal/world/vanilla/density_test.go` | 2 | 待逐项检查 |
| `internal/world/vanilla/features.go` | 2 | 地物/结构仍有近似或占位 |
| `internal/world/vanilla/features_part2.go` | 1 | 地物/结构仍有近似或占位 |
| `internal/world/vanilla/features_part3.go` | 1 | 地物/结构仍有近似或占位 |
| `internal/world/vanilla/node.go` | 1 | 待逐项检查 |
| `internal/world/vanilla/noise.go` | 1 | 待逐项检查 |
| `tools/genregistries/recipes.go` | 2 | 待逐项检查 |
| `tools/genregistries/shapes.go` | 3 | 少数装饰方块碰撞盒近似 |

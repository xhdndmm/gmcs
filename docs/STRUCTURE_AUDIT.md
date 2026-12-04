# 结构完成性审计

> 基线：`dbeb278`。覆盖 34 个 1.21.11 官方结构。

状态：`[x]` 完整；`[~]` 已接入但未逐结构/逐方块对拍；`[ ]` 无生成路径。

| 结构 | 类型 | 状态 | 说明 |
| --- | --- | --- | --- |
| `minecraft:ancient_city` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:bastion_remnant` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:buried_treasure` | `minecraft:buried_treasure` | [~] | 单箱与官方战利品已接入；精确埋藏高度/沙层未对拍 |
| `minecraft:desert_pyramid` | `minecraft:desert_pyramid` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:end_city` | `minecraft:end_city` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:fortress` | `minecraft:fortress` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:igloo` | `minecraft:igloo` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:jungle_pyramid` | `minecraft:jungle_temple` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:mansion` | `minecraft:woodland_mansion` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:mineshaft` | `minecraft:mineshaft` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:mineshaft_mesa` | `minecraft:mineshaft` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:monument` | `minecraft:ocean_monument` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:nether_fossil` | `minecraft:nether_fossil` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ocean_ruin_cold` | `minecraft:ocean_ruin` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:ocean_ruin_warm` | `minecraft:ocean_ruin` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:pillager_outpost` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:ruined_portal` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_desert` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_jungle` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_mountain` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_nether` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_ocean` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ruined_portal_swamp` | `minecraft:ruined_portal` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:shipwreck` | `minecraft:shipwreck` | [~] | 官方模板/多调色板已接入；群系/搁浅变体未对拍 |
| `minecraft:shipwreck_beached` | `minecraft:shipwreck` | [~] | 官方模板/多调色板已接入；群系/搁浅变体未对拍 |
| `minecraft:stronghold` | `minecraft:stronghold` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:swamp_hut` | `minecraft:swamp_hut` | [ ] | 无专用生成器/模板拼装 |
| `minecraft:trail_ruins` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:trial_chambers` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:village_desert` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:village_plains` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:village_savanna` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:village_snowy` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:village_taiga` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |

## 统计

- 总数：34
- `[x]` 完整：0
- `[~]` 已接入但有近似：26
- `[ ]` 无生成路径：8

> 结构“已接入”不等于逐方块完成；需要官方结构参考世界逐项对拍。

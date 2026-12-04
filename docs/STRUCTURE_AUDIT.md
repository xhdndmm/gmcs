# 结构完成性审计

> 基线：`81d4ef6`。覆盖 34 个 1.21.11 官方结构。

状态：`[x]` 完整；`[~]` 已接入但未逐结构/逐方块对拍；`[ ]` 无生成路径。

| 结构 | 类型 | 状态 | 说明 |
| --- | --- | --- | --- |
| `minecraft:ancient_city` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:bastion_remnant` | `minecraft:jigsaw` | [~] | 通用 jigsaw 路径；模板/processor/连接顺序未完全对拍 |
| `minecraft:buried_treasure` | `minecraft:buried_treasure` | [~] | 单箱与官方战利品已接入；精确埋藏高度/沙层未对拍 |
| `minecraft:desert_pyramid` | `minecraft:desert_pyramid` | [~] | 程序化沙岩金字塔/房间/箱子已接入；逐方块未对拍 |
| `minecraft:end_city` | `minecraft:end_city` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:fortress` | `minecraft:fortress` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:igloo` | `minecraft:igloo` | [~] | 官方 igloo/top 模板已接入；地下层未对拍 |
| `minecraft:jungle_pyramid` | `minecraft:jungle_temple` | [~] | 程序化苔石神庙/箱子已接入；逐方块未对拍 |
| `minecraft:mansion` | `minecraft:woodland_mansion` | [~] | 官方 woodland_mansion 模板已接入；完整房间递归未对拍 |
| `minecraft:mineshaft` | `minecraft:mineshaft` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:mineshaft_mesa` | `minecraft:mineshaft` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:monument` | `minecraft:ocean_monument` | [~] | 程序化海底神殿/海晶灯/箱子已接入；逐方块未对拍 |
| `minecraft:nether_fossil` | `minecraft:nether_fossil` | [~] | 专用生成路径已接入；精确度/参考残差未完成 |
| `minecraft:ocean_ruin_cold` | `minecraft:ocean_ruin` | [~] | 程序化海底废墟/箱子已接入；冷暖变体未对拍 |
| `minecraft:ocean_ruin_warm` | `minecraft:ocean_ruin` | [~] | 程序化海底废墟/箱子已接入；冷暖变体未对拍 |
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
| `minecraft:swamp_hut` | `minecraft:swamp_hut` | [~] | 程序化沼泽小屋/箱子已接入；内部细节未对拍 |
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
- `[~]` 已接入但有近似：34
- `[ ]` 无生成路径：0

> 结构“已接入”不等于逐方块完成；需要官方结构参考世界逐项对拍。

## 验证

- `TestAllOfficialStructuresBuild`：34 个结构定义均有生成路径；自定义结构直接构建非空。
- `TestRemainingCustomStructureBuilders`：雪屋、林地府邸、沙漠神殿、丛林神庙、海底神殿、海底废墟、沼泽小屋。
- `TestBuriedTreasureAndShipwreckBuild`：埋藏宝藏、沉船。
- `TestBastionRemnantUsesJigsawRuntime`：堡垒遗迹实际选中 jigsaw 模板。
- 当前没有任何结构通过完整逐方块参考验收。

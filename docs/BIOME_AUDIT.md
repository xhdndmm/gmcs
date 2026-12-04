# 群系完成性审计

> 基线：`bc8ba38`。65 个 1.21.11 群系逐项检查。

状态：`[~]` 地物/结构路径存在，但逐方块/逐群系验证未完成。

## 总览

| 区域 | 群系数 | 状态 |
| --- | ---: | --- |
| 主世界 | 55 | `[~]` |
| 下界 | 5 | `[~]` |
| 末地 | 5 | `[~]` |

## 主世界群系

| 群系 | placed_feature 引用数 | 状态 |
| --- | ---: | --- |
| `minecraft:badlands` | 48 | [~] |
| `minecraft:bamboo_jungle` | 49 | [~] |
| `minecraft:beach` | 45 | [~] |
| `minecraft:birch_forest` | 49 | [~] |
| `minecraft:cherry_grove` | 44 | [~] |
| `minecraft:cold_ocean` | 48 | [~] |
| `minecraft:dark_forest` | 48 | [~] |
| `minecraft:deep_cold_ocean` | 48 | [~] |
| `minecraft:deep_dark` | 43 | [~] |
| `minecraft:deep_frozen_ocean` | 49 | [~] |
| `minecraft:deep_lukewarm_ocean` | 48 | [~] |
| `minecraft:deep_ocean` | 48 | [~] |
| `minecraft:desert` | 50 | [~] |
| `minecraft:dripstone_caves` | 48 | [~] |
| `minecraft:eroded_badlands` | 48 | [~] |
| `minecraft:flower_forest` | 47 | [~] |
| `minecraft:forest` | 48 | [~] |
| `minecraft:frozen_ocean` | 49 | [~] |
| `minecraft:frozen_peaks` | 41 | [~] |
| `minecraft:frozen_river` | 47 | [~] |
| `minecraft:grove` | 43 | [~] |
| `minecraft:ice_spikes` | 48 | [~] |
| `minecraft:jagged_peaks` | 41 | [~] |
| `minecraft:jungle` | 49 | [~] |
| `minecraft:lukewarm_ocean` | 48 | [~] |
| `minecraft:lush_caves` | 47 | [~] |
| `minecraft:mangrove_swamp` | 45 | [~] |
| `minecraft:meadow` | 45 | [~] |
| `minecraft:mushroom_fields` | 43 | [~] |
| `minecraft:ocean` | 48 | [~] |
| `minecraft:old_growth_birch_forest` | 49 | [~] |
| `minecraft:old_growth_pine_taiga` | 52 | [~] |
| `minecraft:old_growth_spruce_taiga` | 52 | [~] |
| `minecraft:pale_garden` | 46 | [~] |
| `minecraft:plains` | 48 | [~] |
| `minecraft:river` | 48 | [~] |
| `minecraft:savanna` | 47 | [~] |
| `minecraft:savanna_plateau` | 47 | [~] |
| `minecraft:snowy_beach` | 45 | [~] |
| `minecraft:snowy_plains` | 46 | [~] |
| `minecraft:snowy_slopes` | 42 | [~] |
| `minecraft:snowy_taiga` | 48 | [~] |
| `minecraft:sparse_jungle` | 48 | [~] |
| `minecraft:stony_peaks` | 40 | [~] |
| `minecraft:stony_shore` | 45 | [~] |
| `minecraft:sunflower_plains` | 48 | [~] |
| `minecraft:swamp` | 52 | [~] |
| `minecraft:taiga` | 48 | [~] |
| `minecraft:the_void` | 1 | [~] |
| `minecraft:warm_ocean` | 49 | [~] |
| `minecraft:windswept_forest` | 49 | [~] |
| `minecraft:windswept_gravelly_hills` | 49 | [~] |
| `minecraft:windswept_hills` | 49 | [~] |
| `minecraft:windswept_savanna` | 46 | [~] |
| `minecraft:wooded_badlands` | 49 | [~] |

## 下界群系

| 群系 | placed_feature 引用数 | 状态 |
| --- | ---: | --- |
| `minecraft:nether_wastes` | 18 | [~] |
| `minecraft:crimson_forest` | 18 | [~] |
| `minecraft:warped_forest` | 20 | [~] |
| `minecraft:soul_sand_valley` | 17 | [~] |
| `minecraft:basalt_deltas` | 18 | [~] |

## 末地群系

| 群系 | placed_feature 引用数 | 状态 |
| --- | ---: | --- |
| `minecraft:the_end` | 2 | [~] |
| `minecraft:end_barrens` | 0 | [~] |
| `minecraft:end_highlands` | 2 | [~] |
| `minecraft:end_midlands` | 0 | [~] |
| `minecraft:small_end_islands` | 1 | [~] |

## 已确认的群系覆盖

- 所有群系有官方参数、气候和表面规则引用。
- 204 个被群系引用的 placed_feature 均有运行时，详见 `FEATURE_AUDIT.md`。
- 34 个结构均有生成路径，详见 `STRUCTURE_AUDIT.md`。
- 蘑菇岛巨型蘑菇、暖水海洋珊瑚、花森林 no_bonemeal_flower 已补齐。
- 蘑菇岛、竹林、雪原、恶地、丛林、针叶林、草原、沼泽等已有被动生物候选表。

## 仍未完成

- 森林/村庄逐方块残差
- 树木冠层和跨区块合并顺序
- 各群系专属结构的逐方块参考
- 群系专属被动生成表已接入；完整权重、类别上限和模拟距离仍未完成
- 群系地表方块、温度/降水边界逐项对拍
- geode/iceberg/dripstone/sculk/root system/monster room/end spike 参考
- 真实客户端群系边界、颜色、雾和天气验证

## 结论

```text
群系参数/地物运行时：已覆盖
群系逐方块与原版一致：未完成
```

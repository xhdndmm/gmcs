# Minecraft Java Edition 1.21.11 内容清单与完成状态

> 基线：当前 HEAD `e2a9fd9`。本文件按 **1.21.11 官方注册表/内置数据** 枚举内容。
> 这是完成度审计文件，不是“全部完成”声明。

## 状态标记

- `[x]` 已完成，并有代码/测试或明确运行路径
- `[~]` 已有基础实现或运行时，但仍存在原版差异、近似或未逐项验证
- `[ ]` 未实现或只存在于注册表

## 总览

| 内容 | 官方数量 | 当前状态 |
| --- | ---: | --- |
| 维度 | 3 | `[x]` 主世界/下界/末地地形与世界容器 |
| 群系 | 65 | `[~]` 地物引用全部有运行时；结构/几何未全部对拍 |
| 结构 | 34 | `[~]` 部分结构类型无生成器 |
| 被群系引用的 placed_feature | 204 | `[x]` 均已有运行时；几何精度另计 |
| configured_feature | 224 | `[~]` 部分仅内嵌引用使用 |
| 实体类型 | 158 | `[~]` 基础实体/生物覆盖，特殊实体和 1.21.11 新生物有缺口 |
| 方块 | 1166 | `[~]` 注册/状态/碰撞/基础掉落，特殊行为未全量审计 |
| 物品 | 1505 | `[~]` 注册/堆叠/基础组件，完整组件与交互未全量审计 |
| 附魔 | 43 | `[~]` 注册与主要附魔逻辑 |
| 状态效果 | 40 | `[~]` 注册与主要效果 |
| 配方 | 1470 条配方书 | `[~]` 合成/烧炼/切石/锻造/纹饰，特殊配方仍有缺口 |
| 实体类型注册表 | 158 | 见下方逐项实体清单 |

## 1. 维度与世界

- [x] **主世界**：噪声/密度/表面/雕刻器/群系/结构运行时；树木与结构残差未清零
- [~] **下界**：地形/群系/地物/传送门/下界要塞/下界化石/废弃传送门；堡垒遗迹仍依赖通用 jigsaw
- [~] **末地**：地形/末地城/末影龙/折跃门；龙 AI、外岛与逐方块未对齐

## 2. 群系（65）

全部群系均已有官方群系参数、表面规则引用和地物列表；以下标记表示“群系内容仍在精确对齐阶段”。

- [~] `minecraft:badlands`
- [~] `minecraft:bamboo_jungle`
- [~] `minecraft:basalt_deltas`
- [~] `minecraft:beach`
- [~] `minecraft:birch_forest`
- [~] `minecraft:cherry_grove`
- [~] `minecraft:cold_ocean`
- [~] `minecraft:crimson_forest`
- [~] `minecraft:dark_forest`
- [~] `minecraft:deep_cold_ocean`
- [~] `minecraft:deep_dark`
- [~] `minecraft:deep_frozen_ocean`
- [~] `minecraft:deep_lukewarm_ocean`
- [~] `minecraft:deep_ocean`
- [~] `minecraft:desert`
- [~] `minecraft:dripstone_caves`
- [~] `minecraft:end_barrens`
- [~] `minecraft:end_highlands`
- [~] `minecraft:end_midlands`
- [~] `minecraft:eroded_badlands`
- [~] `minecraft:flower_forest`
- [~] `minecraft:forest`
- [~] `minecraft:frozen_ocean`
- [~] `minecraft:frozen_peaks`
- [~] `minecraft:frozen_river`
- [~] `minecraft:grove`
- [~] `minecraft:ice_spikes`
- [~] `minecraft:jagged_peaks`
- [~] `minecraft:jungle`
- [~] `minecraft:lukewarm_ocean`
- [~] `minecraft:lush_caves`
- [~] `minecraft:mangrove_swamp`
- [~] `minecraft:meadow`
- [~] `minecraft:mushroom_fields`
- [~] `minecraft:nether_wastes`
- [~] `minecraft:ocean`
- [~] `minecraft:old_growth_birch_forest`
- [~] `minecraft:old_growth_pine_taiga`
- [~] `minecraft:old_growth_spruce_taiga`
- [~] `minecraft:pale_garden`
- [~] `minecraft:plains`
- [~] `minecraft:river`
- [~] `minecraft:savanna`
- [~] `minecraft:savanna_plateau`
- [~] `minecraft:small_end_islands`
- [~] `minecraft:snowy_beach`
- [~] `minecraft:snowy_plains`
- [~] `minecraft:snowy_slopes`
- [~] `minecraft:snowy_taiga`
- [~] `minecraft:soul_sand_valley`
- [~] `minecraft:sparse_jungle`
- [~] `minecraft:stony_peaks`
- [~] `minecraft:stony_shore`
- [~] `minecraft:sunflower_plains`
- [~] `minecraft:swamp`
- [~] `minecraft:taiga`
- [~] `minecraft:the_end`
- [~] `minecraft:the_void`
- [~] `minecraft:warm_ocean`
- [~] `minecraft:warped_forest`
- [~] `minecraft:windswept_forest`
- [~] `minecraft:windswept_gravelly_hills`
- [~] `minecraft:windswept_hills`
- [~] `minecraft:windswept_savanna`
- [~] `minecraft:wooded_badlands`

## 3. 结构（34）

结构状态按生成器能力标记，不代表已经逐方块对拍。

- [~] `minecraft:ancient_city`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:bastion_remnant`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [ ] `minecraft:buried_treasure`（`minecraft:buried_treasure`，无专用生成器/模板拼装）
- [ ] `minecraft:desert_pyramid`（`minecraft:desert_pyramid`，无专用生成器/模板拼装）
- [~] `minecraft:end_city`（`minecraft:end_city`，已接入生成路径，精确度未验证）
- [~] `minecraft:fortress`（`minecraft:fortress`，程序化主桥/房间/刷怪笼已接入，未逐方块对拍）
- [ ] `minecraft:igloo`（`minecraft:igloo`，无专用生成器/模板拼装）
- [ ] `minecraft:jungle_pyramid`（`minecraft:jungle_temple`，无专用生成器/模板拼装）
- [ ] `minecraft:mansion`（`minecraft:woodland_mansion`，无专用生成器/模板拼装）
- [~] `minecraft:mineshaft`（`minecraft:mineshaft`，已接入生成路径，精确度未验证）
- [~] `minecraft:mineshaft_mesa`（`minecraft:mineshaft`，已接入生成路径，精确度未验证）
- [ ] `minecraft:monument`（`minecraft:ocean_monument`，无专用生成器/模板拼装）
- [~] `minecraft:nether_fossil`（`minecraft:nether_fossil`，官方化石模板已接入，高度/群系未逐项对拍）
- [ ] `minecraft:ocean_ruin_cold`（`minecraft:ocean_ruin`，无专用生成器/模板拼装）
- [ ] `minecraft:ocean_ruin_warm`（`minecraft:ocean_ruin`，无专用生成器/模板拼装）
- [~] `minecraft:pillager_outpost`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:ruined_portal`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_desert`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_jungle`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_mountain`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_nether`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_ocean`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_swamp`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [ ] `minecraft:shipwreck`（`minecraft:shipwreck`，无专用生成器/模板拼装）
- [ ] `minecraft:shipwreck_beached`（`minecraft:shipwreck`，无专用生成器/模板拼装）
- [~] `minecraft:stronghold`（`minecraft:stronghold`，已接入生成路径，精确度未验证）
- [ ] `minecraft:swamp_hut`（`minecraft:swamp_hut`，无专用生成器/模板拼装）
- [~] `minecraft:trail_ruins`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:trial_chambers`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:village_desert`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:village_plains`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:village_savanna`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:village_snowy`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:village_taiga`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）

## 4. 群系引用的地物（204）

以下 placed_feature 均已有解析与运行时；`[~]` 表示已知仍非逐方块精确。

- [~] `minecraft:amethyst_geode`
- [x] `minecraft:bamboo`
- [x] `minecraft:bamboo_light`
- [x] `minecraft:bamboo_vegetation`
- [x] `minecraft:basalt_blobs`
- [x] `minecraft:basalt_pillar`
- [x] `minecraft:birch_tall`
- [x] `minecraft:blackstone_blobs`
- [x] `minecraft:blue_ice`
- [x] `minecraft:brown_mushroom_nether`
- [x] `minecraft:brown_mushroom_normal`
- [x] `minecraft:brown_mushroom_old_growth`
- [x] `minecraft:brown_mushroom_swamp`
- [x] `minecraft:brown_mushroom_taiga`
- [x] `minecraft:cave_vines`
- [x] `minecraft:chorus_plant`
- [x] `minecraft:classic_vines_cave_feature`
- [x] `minecraft:crimson_forest_vegetation`
- [x] `minecraft:crimson_fungi`
- [x] `minecraft:dark_forest_vegetation`
- [x] `minecraft:delta`
- [x] `minecraft:desert_well`
- [x] `minecraft:disk_clay`
- [x] `minecraft:disk_grass`
- [x] `minecraft:disk_gravel`
- [x] `minecraft:disk_sand`
- [~] `minecraft:dripstone_cluster`
- [x] `minecraft:end_gateway_return`
- [x] `minecraft:end_island_decorated`
- [x] `minecraft:end_platform`
- [~] `minecraft:end_spike`
- [x] `minecraft:flower_cherry`
- [x] `minecraft:flower_default`
- [x] `minecraft:flower_flower_forest`
- [x] `minecraft:flower_forest_flowers`
- [x] `minecraft:flower_meadow`
- [x] `minecraft:flower_pale_garden`
- [x] `minecraft:flower_plains`
- [x] `minecraft:flower_swamp`
- [x] `minecraft:flower_warm`
- [x] `minecraft:forest_flowers`
- [x] `minecraft:forest_rock`
- [x] `minecraft:fossil_lower`
- [x] `minecraft:fossil_upper`
- [x] `minecraft:freeze_top_layer`
- [x] `minecraft:glow_lichen`
- [x] `minecraft:glowstone`
- [x] `minecraft:glowstone_extra`
- [x] `minecraft:ice_patch`
- [x] `minecraft:ice_spike`
- [~] `minecraft:iceberg_blue`
- [~] `minecraft:iceberg_packed`
- [x] `minecraft:kelp_cold`
- [x] `minecraft:kelp_warm`
- [x] `minecraft:lake_lava_surface`
- [x] `minecraft:lake_lava_underground`
- [x] `minecraft:large_basalt_columns`
- [~] `minecraft:large_dripstone`
- [x] `minecraft:lush_caves_ceiling_vegetation`
- [x] `minecraft:lush_caves_clay`
- [x] `minecraft:lush_caves_vegetation`
- [~] `minecraft:monster_room`
- [~] `minecraft:monster_room_deep`
- [x] `minecraft:mushroom_island_vegetation`
- [x] `minecraft:nether_sprouts`
- [x] `minecraft:ore_ancient_debris_large`
- [x] `minecraft:ore_andesite_lower`
- [x] `minecraft:ore_andesite_upper`
- [x] `minecraft:ore_blackstone`
- [x] `minecraft:ore_clay`
- [x] `minecraft:ore_coal_lower`
- [x] `minecraft:ore_coal_upper`
- [x] `minecraft:ore_copper`
- [x] `minecraft:ore_copper_large`
- [x] `minecraft:ore_debris_small`
- [x] `minecraft:ore_diamond`
- [x] `minecraft:ore_diamond_buried`
- [x] `minecraft:ore_diamond_large`
- [x] `minecraft:ore_diamond_medium`
- [x] `minecraft:ore_diorite_lower`
- [x] `minecraft:ore_diorite_upper`
- [x] `minecraft:ore_dirt`
- [x] `minecraft:ore_emerald`
- [x] `minecraft:ore_gold`
- [x] `minecraft:ore_gold_deltas`
- [x] `minecraft:ore_gold_extra`
- [x] `minecraft:ore_gold_lower`
- [x] `minecraft:ore_gold_nether`
- [x] `minecraft:ore_granite_lower`
- [x] `minecraft:ore_granite_upper`
- [x] `minecraft:ore_gravel`
- [x] `minecraft:ore_gravel_nether`
- [x] `minecraft:ore_infested`
- [x] `minecraft:ore_iron_middle`
- [x] `minecraft:ore_iron_small`
- [x] `minecraft:ore_iron_upper`
- [x] `minecraft:ore_lapis`
- [x] `minecraft:ore_lapis_buried`
- [x] `minecraft:ore_magma`
- [x] `minecraft:ore_quartz_deltas`
- [x] `minecraft:ore_quartz_nether`
- [x] `minecraft:ore_redstone`
- [x] `minecraft:ore_redstone_lower`
- [x] `minecraft:ore_soul_sand`
- [x] `minecraft:ore_tuff`
- [x] `minecraft:pale_garden_flowers`
- [x] `minecraft:pale_garden_vegetation`
- [x] `minecraft:pale_moss_patch`
- [x] `minecraft:patch_berry_common`
- [x] `minecraft:patch_berry_rare`
- [x] `minecraft:patch_bush`
- [x] `minecraft:patch_cactus_decorated`
- [x] `minecraft:patch_cactus_desert`
- [x] `minecraft:patch_crimson_roots`
- [x] `minecraft:patch_dead_bush`
- [x] `minecraft:patch_dead_bush_2`
- [x] `minecraft:patch_dead_bush_badlands`
- [x] `minecraft:patch_dry_grass_badlands`
- [x] `minecraft:patch_dry_grass_desert`
- [x] `minecraft:patch_fire`
- [x] `minecraft:patch_firefly_bush_near_water`
- [x] `minecraft:patch_firefly_bush_near_water_swamp`
- [x] `minecraft:patch_firefly_bush_swamp`
- [x] `minecraft:patch_grass_badlands`
- [x] `minecraft:patch_grass_forest`
- [x] `minecraft:patch_grass_jungle`
- [x] `minecraft:patch_grass_meadow`
- [x] `minecraft:patch_grass_normal`
- [x] `minecraft:patch_grass_plain`
- [x] `minecraft:patch_grass_savanna`
- [x] `minecraft:patch_grass_taiga`
- [x] `minecraft:patch_grass_taiga_2`
- [x] `minecraft:patch_large_fern`
- [x] `minecraft:patch_leaf_litter`
- [x] `minecraft:patch_melon`
- [x] `minecraft:patch_melon_sparse`
- [x] `minecraft:patch_pumpkin`
- [x] `minecraft:patch_soul_fire`
- [x] `minecraft:patch_sugar_cane`
- [x] `minecraft:patch_sugar_cane_badlands`
- [x] `minecraft:patch_sugar_cane_desert`
- [x] `minecraft:patch_sugar_cane_swamp`
- [x] `minecraft:patch_sunflower`
- [x] `minecraft:patch_tall_grass`
- [x] `minecraft:patch_tall_grass_2`
- [x] `minecraft:patch_waterlily`
- [~] `minecraft:pointed_dripstone`
- [x] `minecraft:red_mushroom_nether`
- [x] `minecraft:red_mushroom_normal`
- [x] `minecraft:red_mushroom_old_growth`
- [x] `minecraft:red_mushroom_swamp`
- [x] `minecraft:red_mushroom_taiga`
- [~] `minecraft:rooted_azalea_tree`
- [~] `minecraft:sculk_patch_deep_dark`
- [x] `minecraft:sculk_vein`
- [x] `minecraft:sea_pickle`
- [x] `minecraft:seagrass_cold`
- [x] `minecraft:seagrass_deep`
- [x] `minecraft:seagrass_deep_cold`
- [x] `minecraft:seagrass_deep_warm`
- [x] `minecraft:seagrass_normal`
- [x] `minecraft:seagrass_river`
- [x] `minecraft:seagrass_swamp`
- [x] `minecraft:seagrass_warm`
- [x] `minecraft:small_basalt_columns`
- [x] `minecraft:spore_blossom`
- [x] `minecraft:spring_closed`
- [x] `minecraft:spring_closed_double`
- [x] `minecraft:spring_delta`
- [x] `minecraft:spring_lava`
- [x] `minecraft:spring_lava_frozen`
- [x] `minecraft:spring_open`
- [x] `minecraft:spring_water`
- [~] `minecraft:trees_badlands`
- [~] `minecraft:trees_birch`
- [~] `minecraft:trees_birch_and_oak_leaf_litter`
- [~] `minecraft:trees_cherry`
- [~] `minecraft:trees_flower_forest`
- [~] `minecraft:trees_grove`
- [~] `minecraft:trees_jungle`
- [~] `minecraft:trees_mangrove`
- [~] `minecraft:trees_meadow`
- [~] `minecraft:trees_old_growth_pine_taiga`
- [~] `minecraft:trees_old_growth_spruce_taiga`
- [~] `minecraft:trees_plains`
- [~] `minecraft:trees_savanna`
- [~] `minecraft:trees_snowy`
- [~] `minecraft:trees_sparse_jungle`
- [~] `minecraft:trees_swamp`
- [~] `minecraft:trees_taiga`
- [~] `minecraft:trees_water`
- [~] `minecraft:trees_windswept_forest`
- [~] `minecraft:trees_windswept_hills`
- [~] `minecraft:trees_windswept_savanna`
- [x] `minecraft:twisting_vines`
- [x] `minecraft:underwater_magma`
- [x] `minecraft:vines`
- [x] `minecraft:void_start_platform`
- [x] `minecraft:warm_ocean_vegetation`
- [x] `minecraft:warped_forest_vegetation`
- [x] `minecraft:warped_fungi`
- [x] `minecraft:weeping_vines`
- [x] `minecraft:wildflowers_birch_forest`
- [x] `minecraft:wildflowers_meadow`

## 5. 实体类型（158）

生物类型只标记“基础实体已接入”，不表示完整原版 AI。特殊实体按当前代码路径标记。

- [x] `minecraft:acacia_boat`（船基础路径）
- [x] `minecraft:acacia_chest_boat`（箱子船基础路径）
- [~] `minecraft:allay`（基础生物实体/AI 为简化版）
- [ ] `minecraft:area_effect_cloud`（仅在注册表中，未实现实体路径）
- [~] `minecraft:armadillo`（基础生物实体/AI 为简化版）
- [~] `minecraft:armor_stand`（基础生物实体/AI 为简化版）
- [x] `minecraft:arrow`（箭矢基础路径）
- [~] `minecraft:axolotl`（基础生物实体/AI 为简化版）
- [x] `minecraft:bamboo_chest_raft`（箱子竹筏基础路径）
- [x] `minecraft:bamboo_raft`（竹筏基础路径）
- [~] `minecraft:bat`（基础生物实体/AI 为简化版）
- [~] `minecraft:bee`（基础生物实体/AI 为简化版）
- [x] `minecraft:birch_boat`（船基础路径）
- [x] `minecraft:birch_chest_boat`（箱子船基础路径）
- [~] `minecraft:blaze`（基础生物实体/AI 为简化版）
- [ ] `minecraft:block_display`（仅在注册表中，未实现实体路径）
- [~] `minecraft:bogged`（基础生物实体/AI 为简化版）
- [~] `minecraft:breeze`（基础生物实体/AI 为简化版）
- [x] `minecraft:breeze_wind_charge`（风弹基础路径）
- [~] `minecraft:camel`（基础生物实体/AI 为简化版）
- [ ] `minecraft:camel_husk`（仅在注册表中，未实现实体路径）
- [~] `minecraft:cat`（基础生物实体/AI 为简化版）
- [~] `minecraft:cave_spider`（基础生物实体/AI 为简化版）
- [x] `minecraft:cherry_boat`（船基础路径）
- [x] `minecraft:cherry_chest_boat`（箱子船基础路径）
- [x] `minecraft:chest_minecart`（箱子矿车基础路径）
- [~] `minecraft:chicken`（基础生物实体/AI 为简化版）
- [~] `minecraft:cod`（基础生物实体/AI 为简化版）
- [x] `minecraft:command_block_minecart`（命令方块矿车基础路径）
- [ ] `minecraft:copper_golem`（仅在注册表中，未实现实体路径）
- [~] `minecraft:cow`（基础生物实体/AI 为简化版）
- [ ] `minecraft:creaking`（仅在注册表中，未实现实体路径）
- [~] `minecraft:creeper`（基础生物实体/AI 为简化版）
- [x] `minecraft:dark_oak_boat`（船基础路径）
- [x] `minecraft:dark_oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:dolphin`（基础生物实体/AI 为简化版）
- [~] `minecraft:donkey`（基础生物实体/AI 为简化版）
- [ ] `minecraft:dragon_fireball`（仅在注册表中，未实现实体路径）
- [~] `minecraft:drowned`（基础生物实体/AI 为简化版）
- [ ] `minecraft:egg`（仅在注册表中，未实现实体路径）
- [~] `minecraft:elder_guardian`（基础生物实体/AI 为简化版）
- [x] `minecraft:end_crystal`（末地水晶基础路径）
- [x] `minecraft:ender_dragon`（末影龙基础路径）
- [x] `minecraft:ender_pearl`（末影珍珠基础路径）
- [~] `minecraft:enderman`（基础生物实体/AI 为简化版）
- [~] `minecraft:endermite`（基础生物实体/AI 为简化版）
- [ ] `minecraft:entity_type`（仅在注册表中，未实现实体路径）
- [~] `minecraft:evoker`（基础生物实体/AI 为简化版）
- [ ] `minecraft:evoker_fangs`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:experience_bottle`（仅在注册表中，未实现实体路径）
- [x] `minecraft:experience_orb`（经验球基础路径）
- [ ] `minecraft:eye_of_ender`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:falling_block`（仅在注册表中，未实现实体路径）
- [x] `minecraft:fireball`（大火球基础路径）
- [ ] `minecraft:firework_rocket`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:fishing_bobber`（仅在注册表中，未实现实体路径）
- [~] `minecraft:fox`（基础生物实体/AI 为简化版）
- [~] `minecraft:frog`（基础生物实体/AI 为简化版）
- [x] `minecraft:furnace_minecart`（熔炉矿车基础路径）
- [~] `minecraft:ghast`（基础生物实体/AI 为简化版）
- [ ] `minecraft:giant`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:glow_item_frame`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:glow_squid`（仅在注册表中，未实现实体路径）
- [~] `minecraft:goat`（基础生物实体/AI 为简化版）
- [~] `minecraft:guardian`（基础生物实体/AI 为简化版）
- [ ] `minecraft:happy_ghast`（仅在注册表中，未实现实体路径）
- [~] `minecraft:hoglin`（基础生物实体/AI 为简化版）
- [x] `minecraft:hopper_minecart`（漏斗矿车基础路径）
- [~] `minecraft:horse`（基础生物实体/AI 为简化版）
- [~] `minecraft:husk`（基础生物实体/AI 为简化版）
- [ ] `minecraft:illusioner`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:interaction`（仅在注册表中，未实现实体路径）
- [~] `minecraft:iron_golem`（基础生物实体/AI 为简化版）
- [x] `minecraft:item`（掉落物实体基础路径）
- [ ] `minecraft:item_display`（仅在注册表中，未实现实体路径）
- [x] `minecraft:item_frame`（物品展示框基础路径）
- [x] `minecraft:jungle_boat`（船基础路径）
- [x] `minecraft:jungle_chest_boat`（箱子船基础路径）
- [ ] `minecraft:leash_knot`（仅在注册表中，未实现实体路径）
- [x] `minecraft:lightning_bolt`（闪电基础路径）
- [x] `minecraft:lingering_potion`（滞留药水基础路径）
- [~] `minecraft:llama`（基础生物实体/AI 为简化版）
- [x] `minecraft:llama_spit`（羊驼唾液基础路径）
- [~] `minecraft:magma_cube`（基础生物实体/AI 为简化版）
- [x] `minecraft:mangrove_boat`（船基础路径）
- [x] `minecraft:mangrove_chest_boat`（箱子船基础路径）
- [ ] `minecraft:mannequin`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:marker`（仅在注册表中，未实现实体路径）
- [x] `minecraft:minecart`（矿车基础路径）
- [~] `minecraft:mooshroom`（基础生物实体/AI 为简化版）
- [~] `minecraft:mule`（基础生物实体/AI 为简化版）
- [ ] `minecraft:nautilus`（仅在注册表中，未实现实体路径）
- [x] `minecraft:oak_boat`（船基础路径）
- [x] `minecraft:oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:ocelot`（基础生物实体/AI 为简化版）
- [ ] `minecraft:ominous_item_spawner`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:painting`（仅在注册表中，未实现实体路径）
- [x] `minecraft:pale_oak_boat`（船基础路径）
- [x] `minecraft:pale_oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:panda`（基础生物实体/AI 为简化版）
- [ ] `minecraft:parched`（仅在注册表中，未实现实体路径）
- [~] `minecraft:parrot`（基础生物实体/AI 为简化版）
- [~] `minecraft:phantom`（基础生物实体/AI 为简化版）
- [~] `minecraft:pig`（基础生物实体/AI 为简化版）
- [~] `minecraft:piglin`（基础生物实体/AI 为简化版）
- [~] `minecraft:piglin_brute`（基础生物实体/AI 为简化版）
- [~] `minecraft:pillager`（基础生物实体/AI 为简化版）
- [x] `minecraft:player`（基础玩家实体基础路径）
- [~] `minecraft:polar_bear`（基础生物实体/AI 为简化版）
- [~] `minecraft:pufferfish`（基础生物实体/AI 为简化版）
- [~] `minecraft:rabbit`（基础生物实体/AI 为简化版）
- [~] `minecraft:ravager`（基础生物实体/AI 为简化版）
- [~] `minecraft:salmon`（基础生物实体/AI 为简化版）
- [~] `minecraft:sheep`（基础生物实体/AI 为简化版）
- [~] `minecraft:shulker`（基础生物实体/AI 为简化版）
- [ ] `minecraft:shulker_bullet`（仅在注册表中，未实现实体路径）
- [~] `minecraft:silverfish`（基础生物实体/AI 为简化版）
- [~] `minecraft:skeleton`（基础生物实体/AI 为简化版）
- [~] `minecraft:skeleton_horse`（基础生物实体/AI 为简化版）
- [~] `minecraft:slime`（基础生物实体/AI 为简化版）
- [x] `minecraft:small_fireball`（小火球基础路径）
- [~] `minecraft:sniffer`（基础生物实体/AI 为简化版）
- [~] `minecraft:snow_golem`（基础生物实体/AI 为简化版）
- [x] `minecraft:snowball`（雪球基础路径）
- [x] `minecraft:spawner_minecart`（刷怪笼矿车基础路径）
- [ ] `minecraft:spectral_arrow`（仅在注册表中，未实现实体路径）
- [~] `minecraft:spider`（基础生物实体/AI 为简化版）
- [x] `minecraft:splash_potion`（喷溅药水基础路径）
- [x] `minecraft:spruce_boat`（船基础路径）
- [x] `minecraft:spruce_chest_boat`（箱子船基础路径）
- [~] `minecraft:squid`（基础生物实体/AI 为简化版）
- [~] `minecraft:stray`（基础生物实体/AI 为简化版）
- [~] `minecraft:strider`（基础生物实体/AI 为简化版）
- [~] `minecraft:tadpole`（基础生物实体/AI 为简化版）
- [ ] `minecraft:text_display`（仅在注册表中，未实现实体路径）
- [x] `minecraft:tnt`（点燃的 TNT基础路径）
- [x] `minecraft:tnt_minecart`（TNT 矿车基础路径）
- [~] `minecraft:trader_llama`（基础生物实体/AI 为简化版）
- [x] `minecraft:trident`（三叉戟基础路径）
- [~] `minecraft:tropical_fish`（基础生物实体/AI 为简化版）
- [~] `minecraft:turtle`（基础生物实体/AI 为简化版）
- [~] `minecraft:vex`（基础生物实体/AI 为简化版）
- [~] `minecraft:villager`（基础生物实体/AI 为简化版）
- [~] `minecraft:vindicator`（基础生物实体/AI 为简化版）
- [~] `minecraft:wandering_trader`（基础生物实体/AI 为简化版）
- [~] `minecraft:warden`（基础生物实体/AI 为简化版）
- [ ] `minecraft:wind_charge`（仅在注册表中，未实现实体路径）
- [~] `minecraft:witch`（基础生物实体/AI 为简化版）
- [~] `minecraft:wither`（基础生物实体/AI 为简化版）
- [~] `minecraft:wither_skeleton`（基础生物实体/AI 为简化版）
- [x] `minecraft:wither_skull`（凋灵头颅基础路径）
- [~] `minecraft:wolf`（基础生物实体/AI 为简化版）
- [~] `minecraft:zoglin`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombie`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombie_horse`（基础生物实体/AI 为简化版）
- [ ] `minecraft:zombie_nautilus`（仅在注册表中，未实现实体路径）
- [~] `minecraft:zombie_villager`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombified_piglin`（基础生物实体/AI 为简化版）

## 6. 方块、物品、配方与组件

- [x] 方块注册表：1166 个方块、全部方块状态 ID、碰撞形状、硬度/爆炸抗性/光照基础表
- [x] 物品注册表：1505 个物品、堆叠上限、食物、工具、护甲、附魔能力、修复材料
- [~] 方块特殊行为：容器、红石、流体、作物、门/床/活塞/侦测器等已有大量实现；未逐方块验收
- [~] 物品组件：自定义名、耐久、附魔、药水、容器内容、纹饰等尚未完整持久化/转移
- [x] 合成/烧炼/切石/锻造配方：基础配方书 1470 条
- [~] 特殊配方：修复、药箭、transmute、烟花、装饰罐 pattern 等仍有缺口
- [x] 酿造、附魔、铁砧、砂轮、切石机、锻造台基础路径
- [~] 漏斗矿车/箱子矿车/箱子船与实体容器联动

## 7. 游戏系统

- [x] **协议与注册表同步**：23 个同步注册表、标签、Known Packs
- [~] **区块格式与持久化**：region/sidecar、实体、玩家、结构持久化；强杀一致性待验证
- [~] **光照与天空**：方块光/天空光基础；客户端边界与跳变待验证
- [~] **实体追踪**：范围同步、生成/移除；特殊实体覆盖不完整
- [~] **移动/物理/载具**：玩家/生物/船/矿车基础；完整原版碰撞和乘客待验证
- [~] **战斗与伤害**：近战/箭/爆炸/药水/附魔基础；三叉戟、部分特殊伤害未完成
- [~] **生物 AI**：基础追击/近战/繁殖/驯服；特殊 AI 仍为简化版
- [~] **生成循环**：按列/洞穴近似；类别上限、模拟距离、群系专属生成表未完成
- [~] **作物/农业/繁殖**：主要作物、骨粉、繁殖；边角行为未全量
- [~] **天气/温度/降水**：雨雪、雷暴、细雪；高度温度与边界未全量
- [~] **红石**：主要电源/中继/比较器/活塞/漏斗；绊线、优先级、移动活塞未完成
- [~] **容器与 GUI**：箱子/熔炉/酿造/附魔/铁砧/切石/锻造；部分容器边界未完成
- [~] **配方书**：基础显示与放置；解锁规则仍为全部解锁
- [~] **命令**：Brigadier 子集、execute、data、tag、scoreboard；非完整原版
- [~] **聊天/登录/会话**：基础聊天、重连、配置阶段；完整客户端矩阵未验证
- [~] **世界生成结构**：jigsaw/矿洞/要塞/末地城；多种自定义结构缺失
- [~] **性能与资源回收**：LRU 地形缓存/预取/空闲释放；2h soak 与真实客户端未验证
- [ ] **客户端验证**：真实 1.21.11 客户端区块流送与长时稳定性未完成

## 8. 明确的未完成项

- [ ] 堡垒遗迹、海底神殿、林地府邸、沙漠神殿、丛林神庙、雪屋、沼泽小屋、沉船、海底废墟、废弃传送门的专用/模板生成
- [ ] 森林树木残差 4399/1572864、村庄残差 12671/1572864
- [ ] geode/iceberg/dripstone/sculk/root system/monster room/end spike 逐方块参考
- [ ] 1.21.11 新实体：camel_husk、copper_golem、creaking、happy_ghast、mannequin、parched、zombie_nautilus 等
- [ ] 特殊实体：画、发光物品展示框、区域效果云、唤魔者尖牙、龙息弹、末影之眼、经验瓶、拴绳结、显示实体等
- [x] 末地补充：龙蛋受击瞬移、末地水晶物品放置、潜影贝开壳射击与漂浮、
      末地水晶 BeamTarget 同步、末影龙简化俯冲、折跃门外岛落点
- [ ] 方块特殊行为/物品组件/配方书解锁/绊线/移动活塞/流体等级
- [ ] 真实客户端、Linux race、2 小时稳定性、100 次重连、磁盘故障注入

## 9. 注册表索引

完整注册表条目保存在 `internal/registry/*_generated.go`，由官方 1.21.11 数据生成。
本文件只对可玩的命名内容逐项标记；注册表中的每个方块/物品变体不在这里重复
罗列，因为它们的完成度取决于交互行为而不是注册表存在性。

| 注册表 | 条目数 | 状态 |
| --- | ---: | --- |
| `minecraft:block` | 1166 | `[~]` 状态/碰撞/基础行为；特殊方块未逐项验收 |
| `minecraft:item` | 1505 | `[~]` 堆叠/基础组件；完整物品交互未逐项验收 |
| `minecraft:entity_type` | 158 | 见第 5 节逐项 |
| `minecraft:block_entity_type` | 49 | `[~]` 方块实体类型已映射 |
| `minecraft:menu` | 25 | `[~]` GUI 菜单基础路径 |
| `minecraft:mob_effect` | 40 | `[~]` 效果注册与主要逻辑 |
| `minecraft:sound_event` | 1838 | `[x]` 注册/同步与常用音效 |
| `minecraft:enchantment` | 43 | `[~]` 注册与主要附魔 |
| 同步注册表 | 23 个 | `[x]` Registry Data 与 Update Tags |

## 10. 统计口径

- 群系、结构、placed_feature、实体名称来自 `internal/world/vanilla/data` 与官方注册表生成文件。
- “官方数量”是 1.21.11 注册表/内置数据条目数；不等于全部都已有完整原版行为。
- 只有 `[x]` 且经过测试的内容才可在发布说明中称为完成。

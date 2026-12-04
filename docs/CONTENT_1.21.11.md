# Minecraft Java Edition 1.21.11 内容清单与完成状态

> 基线：当前 HEAD `04b36d1`。本文件按 **1.21.11 官方注册表/内置数据** 枚举内容。
> 这是完成度审计文件，不是“全部完成”声明。

## 状态标记

- `[~]` 已找到代码实现位置/部分实现，但未达到完整原版或未逐项验证
- `[ ]` 未实现或只存在于注册表
- 本文件不使用 `[x]` 声称完整完成；完整完成需单独代码位置与测试证据

## 总览

| 内容 | 官方数量 | 当前状态 |
| --- | ---: | --- |
| 维度 | 3 | `[~]` 主世界/下界/末地地形与世界容器 |
| 群系 | 65 | `[~]` 地物引用全部有运行时；结构/几何未全部对拍 |
| 结构 | 34 | `[~]` 部分结构类型无生成器 |
| 被群系引用的 placed_feature | 204 | `[~]` 均已有运行时；几何精度另计 |
| configured_feature | 224 | `[~]` 部分仅内嵌引用使用 |
| 实体类型 | 158 | `[~]` 基础实体/生物覆盖，特殊实体和 1.21.11 新生物有缺口 |
| 方块 | 1166 | `[~]` 注册/状态/碰撞/基础掉落，特殊行为未全量审计 |
| 物品 | 1505 | `[~]` 注册/堆叠/基础组件，完整组件与交互未全量审计 |
| 附魔 | 43 | `[~]` 注册与主要附魔逻辑 |
| 状态效果 | 40 | `[~]` 注册与主要效果 |
| 配方 | 1470 条配方书 | `[~]` 合成/烧炼/切石/锻造/纹饰，特殊配方仍有缺口 |
| 实体类型注册表 | 158 | 见下方逐项实体清单 |

## 1. 维度与世界

- [~] **主世界**：噪声/密度/表面/雕刻器/群系/结构运行时；树木与结构残差未清零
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
- [~] `minecraft:buried_treasure`（`minecraft:buried_treasure`，单箱/战利品已接入）
- [~] `minecraft:desert_pyramid`（`minecraft:desert_pyramid`，程序化生成已接入）
- [~] `minecraft:end_city`（`minecraft:end_city`，已接入生成路径，精确度未验证）
- [~] `minecraft:fortress`（`minecraft:fortress`，程序化主桥/房间/刷怪笼已接入，未逐方块对拍）
- [~] `minecraft:igloo`（`minecraft:igloo`，官方模板已接入）
- [~] `minecraft:jungle_pyramid`（`minecraft:jungle_temple`，程序化生成已接入）
- [~] `minecraft:mansion`（`minecraft:woodland_mansion`，官方模板已接入）
- [~] `minecraft:mineshaft`（`minecraft:mineshaft`，已接入生成路径，精确度未验证）
- [~] `minecraft:mineshaft_mesa`（`minecraft:mineshaft`，已接入生成路径，精确度未验证）
- [~] `minecraft:monument`（`minecraft:ocean_monument`，程序化生成已接入）
- [~] `minecraft:nether_fossil`（`minecraft:nether_fossil`，官方化石模板已接入，高度/群系未逐项对拍）
- [~] `minecraft:ocean_ruin_cold`（`minecraft:ocean_ruin`，程序化生成已接入）
- [~] `minecraft:ocean_ruin_warm`（`minecraft:ocean_ruin`，程序化生成已接入）
- [~] `minecraft:pillager_outpost`（`minecraft:jigsaw`，已接入生成路径，精确度未验证）
- [~] `minecraft:ruined_portal`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_desert`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_jungle`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_mountain`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_nether`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_ocean`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:ruined_portal_swamp`（`minecraft:ruined_portal`，官方模板已接入，setup 变体未逐项对拍）
- [~] `minecraft:shipwreck`（`minecraft:shipwreck`，官方模板已接入）
- [~] `minecraft:shipwreck_beached`（`minecraft:shipwreck`，官方模板已接入）
- [~] `minecraft:stronghold`（`minecraft:stronghold`，已接入生成路径，精确度未验证）
- [~] `minecraft:swamp_hut`（`minecraft:swamp_hut`，程序化生成已接入）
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
- [~] `minecraft:bamboo`
- [~] `minecraft:bamboo_light`
- [~] `minecraft:bamboo_vegetation`
- [~] `minecraft:basalt_blobs`
- [~] `minecraft:basalt_pillar`
- [~] `minecraft:birch_tall`
- [~] `minecraft:blackstone_blobs`
- [~] `minecraft:blue_ice`
- [~] `minecraft:brown_mushroom_nether`
- [~] `minecraft:brown_mushroom_normal`
- [~] `minecraft:brown_mushroom_old_growth`
- [~] `minecraft:brown_mushroom_swamp`
- [~] `minecraft:brown_mushroom_taiga`
- [~] `minecraft:cave_vines`
- [~] `minecraft:chorus_plant`
- [~] `minecraft:classic_vines_cave_feature`
- [~] `minecraft:crimson_forest_vegetation`
- [~] `minecraft:crimson_fungi`
- [~] `minecraft:dark_forest_vegetation`
- [~] `minecraft:delta`
- [~] `minecraft:desert_well`
- [~] `minecraft:disk_clay`
- [~] `minecraft:disk_grass`
- [~] `minecraft:disk_gravel`
- [~] `minecraft:disk_sand`
- [~] `minecraft:dripstone_cluster`
- [~] `minecraft:end_gateway_return`
- [~] `minecraft:end_island_decorated`
- [~] `minecraft:end_platform`
- [~] `minecraft:end_spike`
- [~] `minecraft:flower_cherry`
- [~] `minecraft:flower_default`
- [~] `minecraft:flower_flower_forest`
- [~] `minecraft:flower_forest_flowers`
- [~] `minecraft:flower_meadow`
- [~] `minecraft:flower_pale_garden`
- [~] `minecraft:flower_plains`
- [~] `minecraft:flower_swamp`
- [~] `minecraft:flower_warm`
- [~] `minecraft:forest_flowers`
- [~] `minecraft:forest_rock`
- [~] `minecraft:fossil_lower`
- [~] `minecraft:fossil_upper`
- [~] `minecraft:freeze_top_layer`
- [~] `minecraft:glow_lichen`
- [~] `minecraft:glowstone`
- [~] `minecraft:glowstone_extra`
- [~] `minecraft:ice_patch`
- [~] `minecraft:ice_spike`
- [~] `minecraft:iceberg_blue`
- [~] `minecraft:iceberg_packed`
- [~] `minecraft:kelp_cold`
- [~] `minecraft:kelp_warm`
- [~] `minecraft:lake_lava_surface`
- [~] `minecraft:lake_lava_underground`
- [~] `minecraft:large_basalt_columns`
- [~] `minecraft:large_dripstone`
- [~] `minecraft:lush_caves_ceiling_vegetation`
- [~] `minecraft:lush_caves_clay`
- [~] `minecraft:lush_caves_vegetation`
- [~] `minecraft:monster_room`
- [~] `minecraft:monster_room_deep`
- [~] `minecraft:mushroom_island_vegetation`
- [~] `minecraft:nether_sprouts`
- [~] `minecraft:ore_ancient_debris_large`
- [~] `minecraft:ore_andesite_lower`
- [~] `minecraft:ore_andesite_upper`
- [~] `minecraft:ore_blackstone`
- [~] `minecraft:ore_clay`
- [~] `minecraft:ore_coal_lower`
- [~] `minecraft:ore_coal_upper`
- [~] `minecraft:ore_copper`
- [~] `minecraft:ore_copper_large`
- [~] `minecraft:ore_debris_small`
- [~] `minecraft:ore_diamond`
- [~] `minecraft:ore_diamond_buried`
- [~] `minecraft:ore_diamond_large`
- [~] `minecraft:ore_diamond_medium`
- [~] `minecraft:ore_diorite_lower`
- [~] `minecraft:ore_diorite_upper`
- [~] `minecraft:ore_dirt`
- [~] `minecraft:ore_emerald`
- [~] `minecraft:ore_gold`
- [~] `minecraft:ore_gold_deltas`
- [~] `minecraft:ore_gold_extra`
- [~] `minecraft:ore_gold_lower`
- [~] `minecraft:ore_gold_nether`
- [~] `minecraft:ore_granite_lower`
- [~] `minecraft:ore_granite_upper`
- [~] `minecraft:ore_gravel`
- [~] `minecraft:ore_gravel_nether`
- [~] `minecraft:ore_infested`
- [~] `minecraft:ore_iron_middle`
- [~] `minecraft:ore_iron_small`
- [~] `minecraft:ore_iron_upper`
- [~] `minecraft:ore_lapis`
- [~] `minecraft:ore_lapis_buried`
- [~] `minecraft:ore_magma`
- [~] `minecraft:ore_quartz_deltas`
- [~] `minecraft:ore_quartz_nether`
- [~] `minecraft:ore_redstone`
- [~] `minecraft:ore_redstone_lower`
- [~] `minecraft:ore_soul_sand`
- [~] `minecraft:ore_tuff`
- [~] `minecraft:pale_garden_flowers`
- [~] `minecraft:pale_garden_vegetation`
- [~] `minecraft:pale_moss_patch`
- [~] `minecraft:patch_berry_common`
- [~] `minecraft:patch_berry_rare`
- [~] `minecraft:patch_bush`
- [~] `minecraft:patch_cactus_decorated`
- [~] `minecraft:patch_cactus_desert`
- [~] `minecraft:patch_crimson_roots`
- [~] `minecraft:patch_dead_bush`
- [~] `minecraft:patch_dead_bush_2`
- [~] `minecraft:patch_dead_bush_badlands`
- [~] `minecraft:patch_dry_grass_badlands`
- [~] `minecraft:patch_dry_grass_desert`
- [~] `minecraft:patch_fire`
- [~] `minecraft:patch_firefly_bush_near_water`
- [~] `minecraft:patch_firefly_bush_near_water_swamp`
- [~] `minecraft:patch_firefly_bush_swamp`
- [~] `minecraft:patch_grass_badlands`
- [~] `minecraft:patch_grass_forest`
- [~] `minecraft:patch_grass_jungle`
- [~] `minecraft:patch_grass_meadow`
- [~] `minecraft:patch_grass_normal`
- [~] `minecraft:patch_grass_plain`
- [~] `minecraft:patch_grass_savanna`
- [~] `minecraft:patch_grass_taiga`
- [~] `minecraft:patch_grass_taiga_2`
- [~] `minecraft:patch_large_fern`
- [~] `minecraft:patch_leaf_litter`
- [~] `minecraft:patch_melon`
- [~] `minecraft:patch_melon_sparse`
- [~] `minecraft:patch_pumpkin`
- [~] `minecraft:patch_soul_fire`
- [~] `minecraft:patch_sugar_cane`
- [~] `minecraft:patch_sugar_cane_badlands`
- [~] `minecraft:patch_sugar_cane_desert`
- [~] `minecraft:patch_sugar_cane_swamp`
- [~] `minecraft:patch_sunflower`
- [~] `minecraft:patch_tall_grass`
- [~] `minecraft:patch_tall_grass_2`
- [~] `minecraft:patch_waterlily`
- [~] `minecraft:pointed_dripstone`
- [~] `minecraft:red_mushroom_nether`
- [~] `minecraft:red_mushroom_normal`
- [~] `minecraft:red_mushroom_old_growth`
- [~] `minecraft:red_mushroom_swamp`
- [~] `minecraft:red_mushroom_taiga`
- [~] `minecraft:rooted_azalea_tree`
- [~] `minecraft:sculk_patch_deep_dark`
- [~] `minecraft:sculk_vein`
- [~] `minecraft:sea_pickle`
- [~] `minecraft:seagrass_cold`
- [~] `minecraft:seagrass_deep`
- [~] `minecraft:seagrass_deep_cold`
- [~] `minecraft:seagrass_deep_warm`
- [~] `minecraft:seagrass_normal`
- [~] `minecraft:seagrass_river`
- [~] `minecraft:seagrass_swamp`
- [~] `minecraft:seagrass_warm`
- [~] `minecraft:small_basalt_columns`
- [~] `minecraft:spore_blossom`
- [~] `minecraft:spring_closed`
- [~] `minecraft:spring_closed_double`
- [~] `minecraft:spring_delta`
- [~] `minecraft:spring_lava`
- [~] `minecraft:spring_lava_frozen`
- [~] `minecraft:spring_open`
- [~] `minecraft:spring_water`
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
- [~] `minecraft:twisting_vines`
- [~] `minecraft:underwater_magma`
- [~] `minecraft:vines`
- [~] `minecraft:void_start_platform`
- [~] `minecraft:warm_ocean_vegetation`
- [~] `minecraft:warped_forest_vegetation`
- [~] `minecraft:warped_fungi`
- [~] `minecraft:weeping_vines`
- [~] `minecraft:wildflowers_birch_forest`
- [~] `minecraft:wildflowers_meadow`

## 5. 实体类型（158）

生物类型只标记“基础实体已接入”，不表示完整原版 AI。特殊实体按当前代码路径标记。

- [~] `minecraft:acacia_boat`（船基础路径）
- [~] `minecraft:acacia_chest_boat`（箱子船基础路径）
- [~] `minecraft:allay`（基础生物实体/AI 为简化版）
- [ ] `minecraft:area_effect_cloud`（仅在注册表中，未实现实体路径）
- [~] `minecraft:armadillo`（基础生物实体/AI 为简化版）
- [~] `minecraft:armor_stand`（基础生物实体/AI 为简化版）
- [~] `minecraft:arrow`（箭矢基础路径）
- [~] `minecraft:axolotl`（基础生物实体/AI 为简化版）
- [~] `minecraft:bamboo_chest_raft`（箱子竹筏基础路径）
- [~] `minecraft:bamboo_raft`（竹筏基础路径）
- [~] `minecraft:bat`（基础生物实体/AI 为简化版）
- [~] `minecraft:bee`（基础生物实体/AI 为简化版）
- [~] `minecraft:birch_boat`（船基础路径）
- [~] `minecraft:birch_chest_boat`（箱子船基础路径）
- [~] `minecraft:blaze`（基础生物实体/AI 为简化版）
- [ ] `minecraft:block_display`（仅在注册表中，未实现实体路径）
- [~] `minecraft:bogged`（基础生物实体/AI 为简化版）
- [~] `minecraft:breeze`（基础生物实体/AI 为简化版）
- [~] `minecraft:breeze_wind_charge`（风弹基础路径）
- [~] `minecraft:camel`（基础生物实体/AI 为简化版）
- [ ] `minecraft:camel_husk`（仅在注册表中，未实现实体路径）
- [~] `minecraft:cat`（基础生物实体/AI 为简化版）
- [~] `minecraft:cave_spider`（基础生物实体/AI 为简化版）
- [~] `minecraft:cherry_boat`（船基础路径）
- [~] `minecraft:cherry_chest_boat`（箱子船基础路径）
- [~] `minecraft:chest_minecart`（箱子矿车基础路径）
- [~] `minecraft:chicken`（基础生物实体/AI 为简化版）
- [~] `minecraft:cod`（基础生物实体/AI 为简化版）
- [~] `minecraft:command_block_minecart`（命令方块矿车基础路径）
- [ ] `minecraft:copper_golem`（仅在注册表中，未实现实体路径）
- [~] `minecraft:cow`（基础生物实体/AI 为简化版）
- [ ] `minecraft:creaking`（仅在注册表中，未实现实体路径）
- [~] `minecraft:creeper`（基础生物实体/AI 为简化版）
- [~] `minecraft:dark_oak_boat`（船基础路径）
- [~] `minecraft:dark_oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:dolphin`（基础生物实体/AI 为简化版）
- [~] `minecraft:donkey`（基础生物实体/AI 为简化版）
- [ ] `minecraft:dragon_fireball`（仅在注册表中，未实现实体路径）
- [~] `minecraft:drowned`（基础生物实体/AI 为简化版）
- [ ] `minecraft:egg`（仅在注册表中，未实现实体路径）
- [~] `minecraft:elder_guardian`（基础生物实体/AI 为简化版）
- [~] `minecraft:end_crystal`（末地水晶基础路径）
- [~] `minecraft:ender_dragon`（末影龙基础路径）
- [~] `minecraft:ender_pearl`（末影珍珠基础路径）
- [~] `minecraft:enderman`（基础生物实体/AI 为简化版）
- [~] `minecraft:endermite`（基础生物实体/AI 为简化版）
- [ ] `minecraft:entity_type`（仅在注册表中，未实现实体路径）
- [~] `minecraft:evoker`（基础生物实体/AI 为简化版）
- [ ] `minecraft:evoker_fangs`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:experience_bottle`（仅在注册表中，未实现实体路径）
- [~] `minecraft:experience_orb`（经验球基础路径）
- [ ] `minecraft:eye_of_ender`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:falling_block`（仅在注册表中，未实现实体路径）
- [~] `minecraft:fireball`（大火球基础路径）
- [ ] `minecraft:firework_rocket`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:fishing_bobber`（仅在注册表中，未实现实体路径）
- [~] `minecraft:fox`（基础生物实体/AI 为简化版）
- [~] `minecraft:frog`（基础生物实体/AI 为简化版）
- [~] `minecraft:furnace_minecart`（熔炉矿车基础路径）
- [~] `minecraft:ghast`（基础生物实体/AI 为简化版）
- [ ] `minecraft:giant`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:glow_item_frame`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:glow_squid`（仅在注册表中，未实现实体路径）
- [~] `minecraft:goat`（基础生物实体/AI 为简化版）
- [~] `minecraft:guardian`（基础生物实体/AI 为简化版）
- [ ] `minecraft:happy_ghast`（仅在注册表中，未实现实体路径）
- [~] `minecraft:hoglin`（基础生物实体/AI 为简化版）
- [~] `minecraft:hopper_minecart`（漏斗矿车基础路径）
- [~] `minecraft:horse`（基础生物实体/AI 为简化版）
- [~] `minecraft:husk`（基础生物实体/AI 为简化版）
- [ ] `minecraft:illusioner`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:interaction`（仅在注册表中，未实现实体路径）
- [~] `minecraft:iron_golem`（基础生物实体/AI 为简化版）
- [~] `minecraft:item`（掉落物实体基础路径）
- [ ] `minecraft:item_display`（仅在注册表中，未实现实体路径）
- [~] `minecraft:item_frame`（物品展示框基础路径）
- [~] `minecraft:jungle_boat`（船基础路径）
- [~] `minecraft:jungle_chest_boat`（箱子船基础路径）
- [ ] `minecraft:leash_knot`（仅在注册表中，未实现实体路径）
- [~] `minecraft:lightning_bolt`（闪电基础路径）
- [~] `minecraft:lingering_potion`（滞留药水基础路径）
- [~] `minecraft:llama`（基础生物实体/AI 为简化版）
- [~] `minecraft:llama_spit`（羊驼唾液基础路径）
- [~] `minecraft:magma_cube`（基础生物实体/AI 为简化版）
- [~] `minecraft:mangrove_boat`（船基础路径）
- [~] `minecraft:mangrove_chest_boat`（箱子船基础路径）
- [ ] `minecraft:mannequin`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:marker`（仅在注册表中，未实现实体路径）
- [~] `minecraft:minecart`（矿车基础路径）
- [~] `minecraft:mooshroom`（基础生物实体/AI 为简化版）
- [~] `minecraft:mule`（基础生物实体/AI 为简化版）
- [ ] `minecraft:nautilus`（仅在注册表中，未实现实体路径）
- [~] `minecraft:oak_boat`（船基础路径）
- [~] `minecraft:oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:ocelot`（基础生物实体/AI 为简化版）
- [ ] `minecraft:ominous_item_spawner`（仅在注册表中，未实现实体路径）
- [ ] `minecraft:painting`（仅在注册表中，未实现实体路径）
- [~] `minecraft:pale_oak_boat`（船基础路径）
- [~] `minecraft:pale_oak_chest_boat`（箱子船基础路径）
- [~] `minecraft:panda`（基础生物实体/AI 为简化版）
- [ ] `minecraft:parched`（仅在注册表中，未实现实体路径）
- [~] `minecraft:parrot`（基础生物实体/AI 为简化版）
- [~] `minecraft:phantom`（基础生物实体/AI 为简化版）
- [~] `minecraft:pig`（基础生物实体/AI 为简化版）
- [~] `minecraft:piglin`（基础生物实体/AI 为简化版）
- [~] `minecraft:piglin_brute`（基础生物实体/AI 为简化版）
- [~] `minecraft:pillager`（基础生物实体/AI 为简化版）
- [~] `minecraft:player`（基础玩家实体基础路径）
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
- [~] `minecraft:small_fireball`（小火球基础路径）
- [~] `minecraft:sniffer`（基础生物实体/AI 为简化版）
- [~] `minecraft:snow_golem`（基础生物实体/AI 为简化版）
- [~] `minecraft:snowball`（雪球基础路径）
- [~] `minecraft:spawner_minecart`（刷怪笼矿车基础路径）
- [ ] `minecraft:spectral_arrow`（仅在注册表中，未实现实体路径）
- [~] `minecraft:spider`（基础生物实体/AI 为简化版）
- [~] `minecraft:splash_potion`（喷溅药水基础路径）
- [~] `minecraft:spruce_boat`（船基础路径）
- [~] `minecraft:spruce_chest_boat`（箱子船基础路径）
- [~] `minecraft:squid`（基础生物实体/AI 为简化版）
- [~] `minecraft:stray`（基础生物实体/AI 为简化版）
- [~] `minecraft:strider`（基础生物实体/AI 为简化版）
- [~] `minecraft:tadpole`（基础生物实体/AI 为简化版）
- [ ] `minecraft:text_display`（仅在注册表中，未实现实体路径）
- [~] `minecraft:tnt`（点燃的 TNT基础路径）
- [~] `minecraft:tnt_minecart`（TNT 矿车基础路径）
- [~] `minecraft:trader_llama`（基础生物实体/AI 为简化版）
- [~] `minecraft:trident`（三叉戟基础路径）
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
- [~] `minecraft:wither_skull`（凋灵头颅基础路径）
- [~] `minecraft:wolf`（基础生物实体/AI 为简化版）
- [~] `minecraft:zoglin`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombie`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombie_horse`（基础生物实体/AI 为简化版）
- [ ] `minecraft:zombie_nautilus`（仅在注册表中，未实现实体路径）
- [~] `minecraft:zombie_villager`（基础生物实体/AI 为简化版）
- [~] `minecraft:zombified_piglin`（基础生物实体/AI 为简化版）

## 6. 方块、物品、配方与组件

- [~] 方块注册表：1166 个方块、全部方块状态 ID、碰撞形状、硬度/爆炸抗性/光照基础表
- [~] 物品注册表：1505 个物品、堆叠上限、食物、工具、护甲、附魔能力、修复材料
- [~] 方块特殊行为：容器、红石、流体、作物、门/床/活塞/侦测器等已有大量实现；未逐方块验收
- [~] 物品组件：自定义名、耐久、附魔、药水、容器内容、纹饰等尚未完整持久化/转移
- [~] 合成/烧炼/切石/锻造配方：基础配方书 1470 条
- [~] 特殊配方：修复、药箭、transmute、烟花、装饰罐 pattern 等仍有缺口
- [~] 酿造、附魔、铁砧、砂轮、切石机、锻造台基础路径
- [~] 漏斗矿车/箱子矿车/箱子船与实体容器联动

## 7. 游戏系统

- [~] **协议与注册表同步**：23 个同步注册表、标签、Known Packs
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
- [~] 末地补充：龙蛋受击瞬移、末地水晶物品放置、潜影贝开壳射击与漂浮、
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
| `minecraft:sound_event` | 1838 | `[~]` 注册/同步与常用音效 |
| `minecraft:enchantment` | 43 | `[~]` 注册与主要附魔 |
| 同步注册表 | 23 个 | `[~]` Registry Data 与 Update Tags |

## 10. 统计口径

- 群系、结构、placed_feature、实体名称来自 `internal/world/vanilla/data` 与官方注册表生成文件。
- “官方数量”是 1.21.11 注册表/内置数据条目数；不等于全部都已有完整原版行为。
- 只有 `[~]` 且经过测试的内容才可在发布说明中称为完成。

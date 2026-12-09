# 世界生成审计（当前代码复跑）

本文件记录 2026-12-06 起使用 `tools/vancmp` 的复跑结果；最后更新
2026-12-10（结构默认启用、区块流送修复与第二批提交；残差数字仍来自
2026-12-09 及更早的 vancmp 复跑）。命令统一使用 seed `4321`，
参考世界位于 `C:\Users\ziyua\tmp-mcref\server`。旧数字只作为历史对照。

> 2026-12-10 起生产默认放置结构（此前 `structuresEnabled` 默认 false，
> 服务器实际不放置结构）；本文件的 `-structures=true` 参考仍按 vancmp
> 显式开启结构，启用不会让已有区块回溯生成。

> **当前值（canonical，数字来自 2026-12-09 复跑；2026-12-10 未复跑）**：
> 主世界 8×8 完整 **26,369**；下界 8×8
> 完整 **399,359**；森林 4×4 **7,686**；村庄 16 区块 **1,735**；
> 远区边界 **1,239**；末地 8×8 完整 **0**。除森林和村庄外
> 语义修正外，其余为 12-07 记录，未在 12-08 复跑。下文 §1–§15 是历史
> 记录；§10–§13 曾出现重复编号，已把后一组改为 §16–§21，引用时以标题为准。

## 1. 纯地形

```bash
vancmp -mca refbase/region/r.-1.-1.mca -seed 4321 -limit 100 \
  -cx-min -4 -cx-max 3 -cz-min -4 -cz-max 3 \
  -features=false -carvers=false -structures=false
```

结果：

```text
0 / 1,572,864
```

纯地形、含水层与表面规则在 8×8 区块窗口内逐方块一致。

## 2. 雕刻器

参考世界 `refcave` 只启用 `minecraft:cave`，`refcaveextra` 启用
`minecraft:cave` 与 `minecraft:cave_extra_underground`。

```bash
vancmp -mca refcave/region/r.-1.-1.mca ... \
  -features=false -structures=false -carvers=true \
  -only-carver minecraft:cave

vancmp -mca refcaveextra/region/r.-1.-1.mca ... \
  -features=false -structures=false -carvers=true
```

结果：

| 参考 | 过滤 | 残差 |
| --- | --- | ---: |
| `refcave` | 仅 `minecraft:cave` | 0 / 1,572,864 |
| `refcaveextra` | cave + cave_extra | 0 / 1,572,864 |

单独只跑 `cave_extra` 与只含 cave 的参考比较会得到 3,348，这是参考
本身没有 cave 导致的预期差异，不计入缺陷。

## 3. 远区 forceload 边界

参考：`refbasefar2`，forceload `[100,100]..[103,103]`。

```bash
vancmp -mca refbasefar2/region/r.3.3.mca -seed 4321 -limit 100 \
  -cx-min 100 -cx-max 103 -cz-min 100 -cz-max 103 \
  -features=false -carvers=false -structures=false
```

结果：

```text
1,239 / 1,572,864
```

逐区块：

| 区块 | 残差 |
| --- | ---: |
| (100,100) | 34 |
| (101,100) | 61 |
| (102,100) | 2 |
| (103,100) | 301 |
| (100,101) | 105 |
| (101,101) | 0 |
| (102,101) | 0 |
| (103,101) | 0 |
| (100,102) | 0 |
| (101,102) | 0 |
| (102,102) | 0 |
| (103,102) | 0 |
| (100,103) | 736 |
| (101,103) | 0 |
| (102,103) | 0 |
| (103,103) | 0 |

所有残差都落在 4×4 窗口的最外圈区块，内部 4 个区块为 0。差异集中在
最外圈的地下水/深板岩/空气边界。最初怀疑是 vancmp 缺少邻区块 halo，
因此新增 `-halo N` 诊断：先预生成目标区块周围 N 圈邻区块再比较。

实测：

```text
-halo 0: 1,239 / 1,572,864
-halo 1: 1,239 / 1,572,864
-halo 3: 1,239 / 1,572,864
```

预生成 halo 完全不改变残差，因此“缺少 halo”不是原因，不能据此把边界
残差归因于比较器。2026-12-09 又用全新的官方参考世界把 forceload 扩大到
`96..107 × 96..107`，并在 `forceload` 前执行 `/tick freeze`；对同一
`100..103 × 100..103` 窗口复跑仍为 **1,239 / 1,572,864**。因此参考窗口
边界缺失、扩圈后的邻区块和短时间流体 tick 都不是恢复残差的主因。差异仍
集中在少数区块角落地下的 water/stone/air 分布，下一步应拆分
`preliminary_surface_level`、aquifer cell 和 surface rule 的边界输入。

## 4. 森林 4×4 树残差

2026-12-06 重新生成了无结构地物参考：官方服务器
`generate-structures=true`（保证 `generate_features=true`），在
`world/datapacks` 中把 20 个 `worldgen/structure_set/*.json` 的
`structures` 全部清空。这样保留完整地物与雕刻器，但不生成任何结构。

参考：`forestclean3`（forceload `5..10 × 35..39`），比较窗口
`5..8 × 35..38`：

```bash
vancmp -mca forestclean3/world/region/r.0.1.mca -seed 4321 \
  -limit 16 -cx-min 5 -cx-max 8 -cz-min 35 -cz-max 38 \
  -structures=false \
  -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'
```

当前结果：

```text
7,686 / 1,572,864
```

只隔离 `trees_birch_and_oak_leaf_litter`（区块 7,36）：

```text
355 / 98,304
```

旧 `reftreefull` 的 5,894 虽更低，但该世界 `level.dat` 的
`generate_features=0`，区块地物来源不可复现；`reftreeforest` 又含矿井。
两者都不能再作为森林树基准。当前正式数字采用上述 datapack 参考。

树干坐标显示官方与 gmcs 的树原点/树型仍有差异；该特征包含
`random_selector`（默认橡木，另有倒木、桦木、fancy oak），当前差异主要
集中在树木成功位置与 selector 分支，而不是单纯树冠方块属性。

selector 诊断：

```text
正常随机 selector： 8,349
强制默认橡木：      7,736
```

强制默认橡木虽然暂时降低残差，但不符合原版 selector 分支，不能采用；
说明剩余残差同时包含位置和树型/分支差异。

## 4.1 地物过滤修复

修复了 `Router.NewSession` 未复制 `featureAllow` /
`featureIndexOffset` 的问题：区域地物由邻域会话执行，此前
`-feature-filter` 只过滤中心会话，邻域仍会把未过滤地物写回中心。修复后
单地物参考可以真正只执行一个 placed_feature。

## 4.1 地物过滤修复

2026-12-06 修复了 `Router.NewSession` 未复制 `featureAllow` /
`featureIndexOffset` 的问题：区域地物由邻域会话执行，此前 `-feature-filter`
只过滤中心会话，邻域仍会把未过滤地物写回中心。修复后
`-feature-filter 'minecraft:trees_birch_and_oak_leaf_litter' -feature-exact=true`
可以真正只执行单个 placed_feature，为后续单地物参考提供了可靠入口。

## 5. 村庄 16 区块

重新生成了只含结构、没有地物/雕刻器的参考 `villageclean2`：datapack 把
所有群系的 `features` 清空、`carvers` 清空，保留 structure_set。

完整比较：

```text
10,150 / 1,572,864
```

只比较村庄结构方块（18 种材料）：

```text
1,490 / 1,572,864
```

根因已定位：官方区块 (-136,73) 的 `village_plains` start 有 **174** 个
piece，gmcs 只有 **20** 个，而且 20 个全部是街道。官方包含住宅、路灯、
村民/动物、feature_pool_element 等大量子块；gmcs 的
`overlapsAny` 把住宅与街道/中心的包围盒重叠全部拒绝。

实验记录：

| 规则 | piece 数 | 结构方块残差 |
| --- | ---: | ---: |
| 严格 AABB（当前） | 20 | 1,490 |
| 允许 rigid 与 terrain_matching 重叠 | 37 | 1,511 |
| 只检查直接父 piece | 512 | 2,044 |
| 完全包含于单个已有包围盒 | 42 | 1,622 |
| 完全包含于已有包围盒并集 | 34 | 1,621 |
| 完全不做重叠检查 | 1,913 | 6,155 |
| 不做重叠检查 + 174 上限 | 174 | 2,939 |

因此简单放宽/收紧 `overlapsAny` 都不是正解；需要按原版
`JigsawPlacement` 的包围盒/形状碰撞语义复刻，不能只做全局开关。
bell 仍精确位于官方 `(-2172,73,1170)`。

## 6. 结论（2026-12-07 历史快照，当前值见顶部）

| 项目 | 状态 |
| --- | --- |
| 纯地形 8×8 | 0 |
| cave | 0 |
| cave + cave_extra | 0 |
| 远区内部区块 | 0 |
| 远区最外圈 | 1,239，需 halo 比较器 |
| 森林树 4×4（forestclean3） | 7,686（当前 fancy 官方树形；历史 7,677/8,067/7,315/8,216/8,349） |
| trees_birch_and_oak_leaf_litter 目标区块 | 完整 selector 309；强制 fancy 0 / 98,304 |
| 村庄完整（villageclean2） | 10,150 |
| 村庄结构材料 | 1,490 |
| 村庄 16 区块 | 10,466 |

本轮只确认了纯地形/雕刻器与远区内部；森林、村庄和边界比较器仍未完成。

## 7. 128×128 完整主世界残差（2026-12-07）

参考：`ref128/world128`，种子 4321，`generate_features=1`。窗口取
区块 `0..7 × 0..7`，即 128×128 方块：

```bash
vancmp -mca ref128/world128/region/r.0.0.mca -seed 4321 -limit 64 \
  -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=true -structures=true
```

当前结果：

```text
45,274 / 6,291,456
```

目标：

```text
≤ 500 / 6,291,456
```

纯地形（`features=false -carvers=false -structures=false`）不是该参考的
有效比较方式，因为参考包含完整地物；它得到 351,674，不代表 gmcs 基础
地形错误。

主要差异来源：

```text
海洋 seagrass/kelp/tall_seagrass/bubble_column 位置与数量
amethyst_geode 位置/随机流（单区块即可差 3,000+ 方块）
ore vein 旋转与矿石边缘
feature 执行顺序/跨区块写入合并
```

当前不能声称 128×128 完整主世界已达到 500 方块以内；以上数字是当前
可复现的失败基线，后续应按差异类别拆分修复。

### 128×128 全高度与表层统计

同一 `ref128` 8×8 区块窗口：

```text
全高度方块差异：45,274 / 6,291,456
y ≥ 60 差异：       498 / ~2,000,000
```

`y ≥ 60` 统计包含海平面附近与地表，但**不是完整的 128×128×384 验收**；
剩余全高度差异主要来自深层紫水晶洞、矿脉与海洋地物，不能把表层 498
误写成完整主世界已达标。

## 8. 128×128 下界残差（2026-12-07）

官方参考由 1.21.11 服务端现场生成：

```text
netherfresh/world/DIM-1
seed 4321
forceload [0,0]..[7,7]
```

命令：

```bash
vancmp -mca netherfresh/world/DIM-1/region/r.0.0.mca \
  -dimension nether -seed 4321 -limit 64 \
  -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=true -carvers=true -structures=true
```

当前残差：

```text
1,213,725 / 2,097,152
```

本轮定位并修复：

```text
下界 climate 必须使用 NormalNoise.createLegacyNetherBiome
（顺序 LegacyRandomSource，而不是按 octave 名称派生）

下界 old_blended_noise 使用顺序 legacy 随机流
末地仍保留 positional legacy 随机流
```

修复后 `(8,64,0)` 群系已从错误的 `crimson_forest` 变为官方
`basalt_deltas`，但下界全高度地形/表面仍有大量差异，距离
`≤500 / 128×128` 很远，不能标记完成。

## 9. 128×128 末地残差（2026-12-07）

官方参考由 1.21.11 服务端现场生成：

```text
endfresh/world/DIM1
seed 4321
forceload [0,0]..[7,7]
```

命令：

```bash
vancmp -mca endfresh/world/DIM1/region/r.0.0.mca \
  -dimension end -seed 4321 -limit 64 \
  -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=true -structures=true
```

当前残差：

```text
183,050 / 2,097,152
```

目标：

```text
≤ 500 / 2,097,152
```

差异集中在中心岛 end_stone 形状、黑曜石柱/平台和传送门平台；当前不能
标记完整末地生成完成。

## 10. 2048×2048 三维差异分类（2026-12-07）

官方参考使用 1.21.11 服务端分段 forceload 生成（整块 2048×2048 全量
forceload 在 6 GiB 堆下 OOM）：

```text
bigseg/world
seed 4321
3 维度
每维度 23,716 个已保存区块
```

由于 gmcs 全量逐区块生成 49,152 个区块成本过高，本次按四个象限各取
8×8 区块（每维度 256 区块）做差异分类；以下不是全量 2048×2048 总和。

采样窗口：

```text
区块 (0..7,0..7)
区块 (32..39,32..39)
区块 (64..71,64..71)
区块 (96..103,96..103)
```

采样残差：

| 维度 | 0 | 32 | 64 | 96 |
| --- | ---: | ---: | ---: | ---: |
| 主世界 | 42,661 | 76,125 | 40,627 | 153,392 |
| 下界 | 1,402,673 | 888,504 | 873,397 | 525,820 |
| 末地 | 183,050 | 640 | 74,340 | 472,721 |

主世界主要类别：

```text
air -> oak_leaves              23,580
deepslate -> moss_block        17,730
oak_leaves -> air              10,547
tall_seagrass -> water          9,240
stone -> moss_block             8,368
jungle_leaves -> air            7,231
deepslate -> clay               7,099
water -> air                    6,987
cave_air -> deepslate           6,658
clay -> deepslate               6,302
vine -> air                     6,232
```

下界主要类别：

```text
air -> netherrack             968,945
netherrack -> air             761,308
basalt -> netherrack          428,773
basalt -> air                 236,528
netherrack -> lava            159,603
bedrock -> netherrack         130,464
cave_air -> netherrack        118,747
lava -> netherrack            112,955
netherrack -> bedrock          62,542
```

末地主要类别：

```text
end_stone -> air              634,135
air -> end_stone               84,808
obsidian -> air                 4,595
obsidian -> end_stone           3,668
chorus_plant -> air             1,864
air -> obsidian                 1,280
```

方向：

```text
主世界：树木/树叶跨区块合并、藤蔓/地表植被、海洋 seagrass/kelp、
        深层 moss/clay 地物
下界：密度/洞穴与表面规则整体不一致，次之为 basalt/blackstone 表面、
        基岩层与熔岩
末地：中心/外岛 end_stone 密度形状，其次是黑曜石柱/平台与紫颂植物
```

结论：三维差异不是单一结构问题，主世界主要是地物顺序/跨区块写入；
下界是地形密度和表面系统；末地是 island density 与平台结构。

## 11. 2026-12-07 legacy 随机流与下界/末地基础地形复跑

本轮使用官方 1.21.11 服务端现场生成参考世界，种子 `4321`，窗口
`0..7 × 0..7`（8×8 区块）。参考世界使用 datapack 清空全部群系的
`features` / `carvers` 与全部 structure_set 的 structures；下界、末地
分别用 `/execute in <dimension> run forceload add 0 0 127 127` 生成。

命令：

```bash
# 下界基础地形（无地物/雕刻器/结构）
go run ./tools/vancmp \
  -mca /tmp/ref/clean/DIM-1/region/r.0.0.mca -dimension nether \
  -seed 4321 -limit 64 -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=false -carvers=false -structures=false

# 末地基础地形（无地物/结构）
go run ./tools/vancmp \
  -mca /tmp/ref/clean/DIM1/region/r.0.0.mca -dimension end \
  -seed 4321 -limit 64 -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=false -structures=false

# 主世界密度探针（关闭含水层/表面规则/矿脉，默认方块石头、流体空气）
go run ./tools/vancmp \
  -mca /tmp/ref/probew/region/r.0.0.mca -dimension overworld \
  -seed 4321 -limit 64 -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -density -features=false -carvers=false -structures=false -ore-veins=false
```

结果：

| 项目 | 残差 |
| --- | ---: |
| 主世界密度符号（8×8，探针） | 0 / 6,291,456 |
| 下界基础地形（8×8，含水层/表面规则） | 0 / 2,097,152 |
| 末地基础地形（8×8） | 0 / 2,097,152 |
| 主世界基础地形（8×8，含含水层与矿脉） | 5,195 / 6,291,456（旧记录，见 §16） |
| 末地完整地物+结构（8×8，官方参考） | 0 / 2,097,152 |
| 下界完整地物+结构（8×8，官方参考） | 399,359 / 2,097,152 |
| 主世界完整地物+结构（8×8，官方参考） | 26,369 / 6,291,456 |

主世界基础地形 5,195 是含 `-ore-veins=true` 的旧记录，差异来自矿脉而不是
含水层；按 `-ore-veins=false` 复跑为 0（见 §16）。下界完整残差拆分为：

```text
仅结构（清空地物/雕刻器）: 69,188 / 2,097,152
仅地物（雕刻器为空）:      342,311 / 2,097,152
仅雕刻器（地物为空）:      44,393 / 2,097,152
地物+雕刻器（结构为空）:   377,031 / 2,097,152
```

## 12. 本轮修正

- **legacy 维度 old_blended_noise**：`RandomState$NoiseWiringHelper` 对
  `legacy_random_source=true` 使用 `new LegacyRandomSource(seed)`（不是
  `fromHashOf("terrain")`），三棵 PerlinNoise 顺序消费随机源。末地此前
  错误使用 positional 流，是 128×128 末地残差的主要来源之一。
- **ImprovedNoise.noiseWithYScale**：插值系数使用**未抹平**的本地 y，
  只有梯度偏移使用 `y - smear`；此前误改为 `fade(y-smear)`。
- **下界 temperature/vegetation**：使用硬编码 `firstOctave=-7`、
  `amplitudes=[1,1]` 与 `LegacyRandomSource(seed+0/1)`，不再使用
  `minecraft:temperature` / `minecraft:vegetation` 注册参数。
- **legacy SHIFT 噪声**：`minecraft:offset` 在 legacy 维度被替换为零噪声；
  此前使用真实 offset 噪声，导致下界 climate 目标偏移，群系边界错误。
- **EndIslandDensityFunction**：按世界种子构造
  `LegacyRandomSource(seed) + consumeCount(17292)`，并修正
  `abs(nx)*3439 + abs(nz)*147` 的取模与 float 精度。
- **MultiNoise fitness**：原版是各维距离的平方和再加 offset 平方，
  不是线性距离和；同时修正 k-d 树下界与 `section` 中心群系采样。
- **SurfaceSystem 模糊群系**：地表规则使用 `BiomeManager.getBiome`
  （SHA-256 fuzzy offset + 8 角点抖动），而不是直接使用 quart 网格。
- **below_top 锚点**：解析为 `minY + height - 1 - belowTop`；此前少减 1，
  导致下界基岩顶随机层整体缺失。
- **OreVeinifier 随机工厂**：使用
  `fromHashOf("minecraft:ore").forkPositional()`，不是主位置工厂。
- **末地黑曜石柱**：`end_spike` 的空 `spikes` 配置回退到
  `SpikeFeature.getSpikesForLevel`（LegacyRandomSource 洗牌 0..9），
  不再在每个区块原点造 10 格柱子；补齐柱顶基岩/火与铁栏笼。
- **海草/海带**：`SeagrassFeature` 先消费四次 `nextInt(8)`，在偏移列
  重新取 OCEAN_FLOOR，再用 `nextDouble` 判定高海草；`KelpFeature` 从
  海平面第一格水开始按 `offset <= height` 生成，顶部 age 为 20..23。
  同时修正 `noise_based_count` 使用 `Biome.BIOME_INFO_NOISE` 的二维
  x/z 取值和 `ceil`，海草/海带位置与数量明显收敛。
- **紫水晶晶洞**：`GeodeFeature` 的 `size` 来自 `distribution_points`
  （3..4），点偏移才使用 `outer_wall_distance`（4..6）；crack 概率使用
  `nextFloat`。此前的字段交换会生成过大的晶洞，修正后 8×8 完整残差
  从 37,332 降到 29,998；后续海草/海带修正降到 25,935。
- **下界雕刻器**：`genworldgen` 现在保留单字符串形式的群系 carvers，
  并提取 `nether_carver_replaceables`；新增 `NetherWorldCarver`
  （caveBound=10、thickness×2、yScale=5、y≤31 放岩浆否则空气）。
- **下界 DeltaFeature**：rim 90% 概率、两个 rim/size 独立采样、表面
  四邻接实心/上方非实心判定；不再向下扫描生成整根假熔岩柱。
- **下界 ReplaceBlobsFeature**：先向下找目标方块，再替换
  `withinManhattan` 体积；不再用球体/1/3 随机跳过。

验证测试：

```text
TestBlendedNoiseLegacyOfficialValues
TestNormalNoiseLegacyNetherOfficialValues
TestLegacyShiftNoiseIsZero
TestNetherBiomeOfficialRawAndFuzzy
TestEndIslandsOfficialSeedValues
TestEndSpikesOfficialSeedLayout
TestEndSpikePlacementWritesPillarTop
TestGeneratedRegistryCountsMatchOfficialReports
```

注意：下界完整地物/结构与主世界完整地物/结构仍未对齐；以上“0”只指
对应命令与清空条件，不代表所有群系、结构、客户端视觉已经完成。

## 13. 2026-12-07 下界地物形状与随机流修正

本轮针对 8×8 下界完整残差做逐特征反编译校正，参考为官方 1.21.11
`netherfresh`（seed 4321，窗口 `0..7 × 0..7`，启用地物/雕刻器/结构）：

```text
修正前：426,635 / 2,097,152
修正后：399,359 / 2,097,152
```

逐项修正：

- **ReplaceBlobsFeature（basalt_blobs）**：目标搜索从特征原点**下方一格**
  开始；替换形状是 `BlockPos.betweenClosed(center, rx, ry, rz)` 的
  曼哈顿八面体（循环在距离 > max(rx,ry,rz) 时终止），不是旧实现的立方体。
  单次写入量降到约 44%。新增
  `TestNetherrackReplaceBlobsUsesManhattanSphere`。
- **DeltaFeature**：只有 `nextDouble() < 0.9` 才采样 rim；rim 两个半径有
  一个为 0 时整次不写；rim 偏移是水平 `(rimX,0,rimZ)`，不是旧实现的
  向下 y 偏移；size/rim 的位置集合按曼哈顿距离限制；`canPlace` 按原版
  要求上方空气、下方与四邻接非空气（水/岩浆也算非空气），并补齐
  `CANNOT_PLACE_ON` 的 lava/magma/soul_sand 等集合。新增
  `TestDeltaFeatureUsesHorizontalRimOffset`。
- **BasaltColumnsFeature**：改为原版随机列采样（`nextFloat() < 0.9`
  决定 clustered，reach/height 采样、`nextInt` 三元组随机位置、按曼哈顿
  距离衰减的列簇），不再是固定半径圆柱。
- **BasaltPillarFeature**：补齐原点空气/下方非空气门槛、四方向每层
  `nextInt(10)` 侧枝、顶部 `nextBoolean` 侧枝和 7×7 底部散点；
  修正随机数消费顺序。
- **含水层 preliminary 范围**：构造函数的范围终点使用网格**最后一个
  cell**（`origin + size - 1`，再取格内偏移 9），此前多算了一整个格，
  可能改变 `maxGridY`。该修正在当前 8×8 参考上未改变主世界完整残差，
  但属于反编译语义修正。

当前仍存在的下界大类差异（修正后）：

```text
basalt -> netherrack          83,319
blackstone -> basalt          38,019
nether_bricks -> air          35,133   # 下界要塞/堡垒结构
basalt -> blackstone          34,975
netherrack -> basalt          31,941
basalt -> air                 30,515
blackstone -> netherrack      25,327
air -> basalt                 16,615
cave_air -> netherrack        13,520
basalt -> lava                12,232
```

说明：形状/随机流修正只覆盖了一部分；剩余以 basalt 表面和结构模板
为主，仍需按结构家族和群系 surface/feature 顺序继续拆分。以上“399,359”
只代表该参考文件、该窗口和该命令，不代表下界已逐方块对齐。

## 16. 2026-12-07 参考世界复核（当前代码）

使用 `tmp-mcref/server/refbase`（seed 4321，区块 `-4..3 × -4..3`，64 区块）
复核纯地形。关键前提：该参考世界生成时关闭了 ore veins，比较命令必须带
`-ore-veins=false`；否则会把矿脉差异误计为地形差异。

```bash
for region in r.-1.-1 r.-1.0 r.0.-1 r.0.0; do
  vancmp -mca tmp-mcref/server/refbase/region/$region.mca \
    -seed 4321 -limit 100 \
    -cx-min -4 -cx-max 3 -cz-min -4 -cz-max 3 \
    -features=false -carvers=false -structures=false -ore-veins=false
done
```

结果（当前代码、aquifers 默认开启）：

```text
r.-1.-1  0 / 1,572,864
r.-1.0   0 / 1,572,864
r.0.-1   0 / 1,572,864
r.0.0    0 / 1,572,864
合计     0 / 6,291,456
```

因此 TODO 中“主世界基础地形（含水层开启）8×8：5,195”的旧记录不适用于
这组参考；按上述 flag 复跑为 **0**。若错误地保留 `-ore-veins=true`，同一
参考会出现 4,483 个差异（stone/deepslate/granite/diorite 等），这是矿脉
而不是地形/含水层残差。

森林参考复跑（`forestclean3`，区块 `5..8 × 35..38`）：

```text
完整地物：7,686 / 1,572,864（fancy oak 树形/树冠修正后；历史 7,677/8,067/7,315/8,349）
目标树 (7,36)：完整 selector 309 / 98,304；强制 fancy oak 0 / 98,304
```

远区边界参考复跑（`refbasefar2`，区块 `100..103 × 100..103`）：

```text
1,239 / 1,572,864（-ore-veins=false 不变）
```

逐项差异全部是 `official water -> gmcs stone/air`，且集中在 4×4 窗口最外圈；
内部区块为 0。该现象仍更像官方生成后流体 tick/边界后处理，而不是密度或
含水层分歧；本轮没有新的参考生成方法可以排除它，因此继续保留为未解决项。

森林残差本轮未改动生成算法；尝试收紧 `place_on_ground` 的目标谓词后
单地物残差从 355 升到 494，已回退。剩余差异仍集中在树木成功位置、selector
分支与装饰器随机消费顺序，不能仅凭单点修改收敛。

### 10.1 单地物过滤的注意事项

`vancmp -feature-filter` 只执行匹配的 placed feature，**不会执行同一群系中
在它之前的地物**（例如 `lake_lava_*`、`forest_flowers`）。对树这类依赖
世界块状态的 feature，这会让过滤后的地形与官方参考不同：例如森林参考
区块 (7,36) 的 (127,581) 列在官方世界里是湖水的含水层/湖泊结果，而
过滤执行时 gmcs 看不到这些水，`surface_water_depth_filter` 的判定随之
不同。因此：

- 比较树/花草等“依赖前置地物状态”的地物时，应执行完整群系地物，只用
  `-only-block` 过滤统计方块，而不是 `-feature-filter`；
- 完整森林 4×4 的 7,315 与 (7,36) 的原木残差 32 是当前有效数字；
- 单地物 355 仍可作为“只执行该地物”的诊断值，但不能单独归因于树算法。

本轮还验证了另一种隔离方法：用官方服务端 + 清空 structure_set 的 datapack
生成参考世界，并覆盖目标 configured feature 的 `decorators=[]`。结果表明
即使移除全部树装饰器，(7,36) 的原木仍有 32 个差异（官方 7 棵、gmcs 9 棵，
其中 5 棵位置/高度一致），因此剩余差异至少包含树干高度/空间校验或 selector
分支，而不是仅由 place_on_ground/beehive 装饰器造成。该实验没有产生足以
安全修改生产算法的结论，代码已回退，仅保留本记录。

### 10.2 树随机流顺序审计（2026-12-07）

用 CFR 反编译 1.21.11 `TreeFeature.place` 确认顺序：

```text
trunkPlacer.getTreeHeight(random)
foliagePlacer.foliageHeight(random, height, config)
foliagePlacer.foliageRadius(random, height - foliageHeight)
getMaxFreeTreeHeight(...)
trunkPlacer.placeTrunk(...)      // 可能继续消费 random
for each attachment:
    foliagePlacer.createFoliage(...)  // 每个 attachment 单独采样 offset
```

据此修正：

- 直树干（straight_trunk_placer + blob/spruce/pine）的
  foliageHeight/foliageRadius 改到 placeTrunk 之前；offset 仍在树干后。
- fancy 树的 offset 改为每个 attachment 单独采样；此前多个挂点共用一次。

森林参考残差未变化（`8,349 / 1,572,864`，区块 (7,36) 原木
`32 / 98,304`）：橡木/白桦的 radius/height/offset provider 都是常量，
移动顺序不改变随机流。剩余差异仍指向树木空间校验（`TrunkPlacer.isFree`
= REPLACEABLE_BY_TREES 或 DIRT 标签，且默认拒绝 vines）、复杂树
（暗橡/巨树/巨型丛林/弯曲/樱花/金合欢）仍在 placeTrunk 前采样 offset，
以及候选位置/selector 分支。

下一步应按 placer 逐个把 offset 采样移到 `createFoliage` 的每个挂点，
并把 `treeFits` 替换为 `getMaxFreeTreeHeight` 的精确 `isFree + vine`
语义；每改一类树必须用完整群系地物（不要用 feature-filter）复跑残差。

### 10.3 `treeFits` / `isFree` 实验（已回退）

按原版 `TreeFeature.getMaxFreeTreeHeight` 的 `TrunkPlacer.isFree`
（REPLACEABLE_BY_TREES 或 DIRT 标签，默认 vines 阻挡）替换 gmcs 的
air/leaves 近似后，完整森林 4×4 残差从 `8,349` 升到 `8,363`，
区块 (7,36) 原木从 `32` 升到 `36`。该结果说明“更宽松的 isFree”在当前
实现中会放大其它差异（候选位置/selector/树干几何），不能单独采用；
实验已完整回退，代码回到 `de8c487` 的 foliage 顺序修正。

后续若要重做，必须同时修正：
- `TreeFeature.validTreePos/REPLACEABLE_BY_TREES` 的完整标签（含全部
  小花/1.21.11 新方块）；
- 复杂树干 placer 的 offset/per-attachment 顺序；
- `TreeFeature.place` 的 `min_clipped_height` 与高度裁剪；
- 并逐类树使用完整群系地物复跑，而不是只改 `treeFits`。

### 5.1 村庄复跑（2026-12-07）

参考 `villageclean2`，只启用结构：

```bash
vancmp -mca villageclean2/world/region/r.-5.2.mca -seed 4321 -limit 64 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -structures=true
```

当前完整方块残差：

```text
9,854 / 1,572,864
```

较审计记录 10,150 略低，但仍远未收敛；结构材料子集（历史 1,490）本轮
未单独复跑。bell 仍为官方 `(-2172,73,1170)`；jigsaw 包围盒/形状碰撞语义
仍是主因。

**2026-12-09 被丢弃的实验**：在隔离 worktree 中把连接器从“只抽一个目标池
元素”改为权重展开、洗牌并遍历目标/fallback 池全部元素。piece 数从 20 增到
48，但同命令残差变为 **18,720 / 1,572,864**，明显变差；随机流、non-rigid
Y 投影、`use_expansion_hack`、local free-space 等尚未对齐。该实验未合并，
不能把“遍历更多元素”单独当作村庄修复。

### 10.4 树木邻域读取修正（2026-12-07）

原版树木/装饰器在 `WorldGenRegion` 的 3×3 区块内读写；gmcs 的树函数
此前只接收中心 `GeneratedChunk`，越界一律当空气。区块边缘的树因此会在
邻区块已有实心方块时错误通过空间校验。典型例：森林候选 (127,66,581)
的 (128,580,67) 是高一格 grass，官方 straight oak 因 `FeatureSize`
半径 1 检测失败，gmcs 看不到而放置。

修正：`placeTree`/各 placer/`treeFits`/树干/树叶/树装饰器的读取都优先走
`featureWorld.BlockAt`（3×3 邻域、overlay 可见）；写入仍由
`source.SetBlock` 的 capture 记录，跨区块结果按原有 region 合并逻辑处理。
`place_on_ground` 的 `MOTION_BLOCKING_NO_LEAVES` 也改用邻域感知扫描。

复跑 `forestclean3` 4×4（区块 5..8 × 35..38）：

```text
修正前：8,349 / 1,572,864
修正后：8,216 / 1,572,864（-133）
```

区块 (7,36) 原木仍为 32，说明剩余差异还包含 selector 分支/树型/树冠
几何；邻域读取修正至少消除了跨区块空间校验这一类假阳性。vanilla 全包
测试通过。

### 10.5 BlobFoliage 角点随机数实验（已回退）

CFR 反编译 1.21.11 `FoliagePlacer.placeLeavesRow` 显示：非 doubleTrunk 时先取
`abs(dx)/abs(dz)`，`BlobFoliagePlacer.shouldSkipLocation` 对
`abs(x)==range && abs(z)==range` 的四个角都可能消耗 `nextInt(2)`。当前 gmcs
只在正方向角点消耗一次（历史注释如此记录）。

把实现改为四个角都消耗后，森林 4×4 残差从 `8,216` 升到 `8,314`，因此已
回退。第一棵树的上层树冠会变化，但区块 (7,36) 周围有邻区块树冠交叉，
无法用该窗口单独判断；需要“count=1、默认 oak、无装饰器、孤立树木”的
参考世界做单树逐方块对拍后再决定。当前保留能降低官方参考残差的实现，
不把“反编译看起来正确”当作已验证结论。

### 10.6 孤立单树参考（count=1、无装饰器）

用官方服务端生成 `count=1`、仅保留 `trees_birch_and_oak_leaf_litter`、
树配置去掉装饰器的参考世界；gmcs 侧用临时 `-feature-count 1` + 跳过装饰器，
比较区块 (6,37)/(6,38) 的孤立 oak（(105,599)、(106,612)）：

```text
树位置/高度：完全一致
原木+树叶：positive-only 角点 → 17 个差异
         四角 abs(dx)/abs(dz) → 0 个差异
```

因此 `BlobFoliagePlacer` 的四个角确实都应参与 `nextInt(2)`，当前保留的
positive-only 是**已知偏差**。但把四角实现放回完整森林参考后，残差从
`8,216` 升到 `8,314`，说明装饰器/后续候选的随机流仍有别的差异，不能只
改这一处。完整参考仍以 8,216 为准，四角实现待装饰器对齐后重新启用。

进一步用带装饰器的 count=1 参考（区块 6,37/6,38）：

```text
原木+树叶：0 差异（树本身一致）
leaf_litter：54-55 差异（位置不同，数量接近）
bee_nest：0 差异
```

官方 1.21.11 的 oak/birch 配置各有**两个** `place_on_ground` 装饰器
（tries=96 radius=4 height=2；tries=150 radius=2 height=2），gmcs 解析
数量和参数正确，但 leaf_litter 位置仍不一致，下一步应单独对拍
`PlaceOnGroundDecorator` 的 ground/target/heightmap 三条件与随机流。

## 17. PlaceOnGround 随机流实验（2026-12-08）

反编译 `fcx`（1.21.11 `PlaceOnGroundDecorator`）确认：

```text
target = pos.above()
target 必须 isAir() || is(Blocks.VINE)
ground 必须 isSolidRender()
heightmap MOTION_BLOCKING_NO_LEAVES <= target.y
```

当前实现曾用 `treeReplaceableByTrees`（草/花/树叶等都可替换）作为 target
条件，比原版宽。按反编译改为 air/vine 后，森林 4×4 窗口：

| 指标 | 改前 | 改后 |
| --- | ---: | ---: |
| leaf_litter | 1,529 | 1,463 |
| oak/birch log+leaves | 8,216 | 8,304 |
| 全部方块 | 13,935 | 13,993 |

叶落本身改善，但后置树木的随机流被改变，树干/树叶总残差反而增加，因此本次
**没有落地生产代码**，保留基线 8,216。下一步必须先对齐第一棵树的随机消费
（fancy 树干/树冠、beehive、两段 place_on_ground 的 provider 采样），再启用
正确的 air/vine target；单独改 target 会以错误随机流换取局部改善。

控制变量：forestclean3 的同一区块中，官方与 gmcs 第一棵 fancy oak 的树基
一致；从第二棵候选树开始位置分叉，说明分歧发生在第一棵树的随机消费，而不是
feature 起点或 biome。`tmp-treefix` 的 count=1 参考移除了 beehive decorator，
不能直接与当前 vanilla 配置对比，只能用于树冠几何/随机调用的辅助实验。

## 18. count=1 控制参考（2026-12-08）

用只覆盖 `placed_feature/trees_birch_and_oak_leaf_litter`（count=1）的数据包
生成官方参考，并在 vancmp 中临时把同一特征 count 强制为 1，可隔离单棵树。

关键诊断：覆盖 count 时**不能先采样原版权重 count**。原版 count=1 是常量，
不消耗随机；若先执行 `modifier.count.sample(random)` 再覆盖，会让后续
`in_square` 的随机流整体偏移，导致树原点看似随机不一致。修正诊断后，
大部分区块的原点/树干与官方一致，16 区块仅剩 50 个原木方块差异。

剩余差异集中在：

- 8,35：官方候选位置 (138,66,571) 上方是 `short_grass`，官方树因
  `getFreeHeight` 失败；只执行树特征时 gmcs 视野中没有草，会误放树。
- 8,36：官方同区块有两棵树，gmcs 少一棵。
- 9,36/9,37：森林/丛林边界，群系仍有差异，不能用于森林树基准。

这指向**完整地物执行顺序/环境**：树放置必须看到此前地物写下的草花。
后续应先用完整群系地物运行 count=1 参考，比较官方/`gmcs` 的
`FeatureSorter` 顺序与 3×3 写入可见性，再决定 `treeFits` 或
PlaceOnGround target 的修改。不要再用 `-feature-filter` 单独树特征
直接给树定位下结论。

## 19. 单棵树冠差异（2026-12-08）

在 count=1、只执行树特征的隔离环境中，区块 (6,36) 官方与 gmcs 的原木
完全一致（基地 106,66,583，6 格高），但树冠仍有差异：

- 原木：6 / 6，0 差异；
- 树叶：官方 56、gmcs 62，多出 17；
- 叶落：缺少 22、多出 10。

按层看（相对基地）：

```text
官方 y72: 5 格十字   y71: 7   y70: 22   y69: 22
gmcs y72: 8 格       y71: 8   y70: 23   y69: 23
```

官方顶层只留下十字、四个角全部缺失，提示 `BlobFoliagePlacer`
的角点规则更接近“四个角分别消费随机数”，而不是当前 positive-only
（反编译 `fbj` 的 `dx == range && dz == range` 可能受 `fbo.b` 的
doubleTrunk/坐标变换影响，不能只看一行条件）。

但直接把当前实现改成 `abs(dx)==radius && abs(dz)==radius` 后，隔离树的
树叶数量大幅偏离、且随机流改变，不能直接采用。下一步需要：

1. 按完整 `fbo.a` / `fbo.b` / `fbj.a` 调用链核对 doubleTrunk 与角点参数；
2. 用单棵树固定随机种子逐层比较 shouldSkip 调用次数；
3. 再决定是四角、positive-only，还是只在顶层使用四角。

## 20. 单树/计数级隔离（2026-12-08）

为避免完整森林中其它地物与群系边界干扰，制作了两个官方控制世界：

- `worldiso`：森林群系除目标树外其它 47 个 placed_feature 全部替换为
  `minecraft:no_op`，目标树 count=1；只 force-load 目标 16 区块。
- `worldone`：同样配置，但只 force-load 区块 (6,36)，用于单棵树几何对拍。
- `worldiso10`：与 `worldiso` 相同，但目标树 count=10。

结果：

```text
count=1，16 区块，原木不一致      8 / 1,572,864
count=2..10，原木不一致           61, 163, 267, 333, 367, 480, 553, 617, 664
count=1，区块 (6,36) 单树总不一致  15 / 98,304
```

说明前几棵树放置位置基本正确，但每多一棵树残差近似累加；首棵树本身仍有
树冠差异。单树树冠逐层对比显示官方在半径 1 顶层留下十字（四角均缺失），
当前 positive-only 实现会保留负方向角点，因此曾试验：

```text
positive-only           单树 16；count=10 原木 ~783
四角 abs                单树 7； count=10 原木 ~803
每层一次随机四角         单树 -；count=10 原木 ~801
每层一次随机（含 dy=0）   单树 -；count=10 原木 ~783（与 positive 相同）
```

四角形状更接近官方单树，但全层四角随机消费使后续树位置变差；改为只在
radius=1 层启用四角规则后，生产代码的森林残差从 8,216 降到 7,315，
leaf_litter 从 1,529 降到 1,494，单树 (6,36) 从 15 降到 12。该规则是
基于单树/计数级对拍的兼容性近似，仍需继续核对 radius=2 与装饰器随机流。

## 21. radius=2 与装饰器随机流补充（2026-12-08）

在 `worldtype_oak2_nodec`（强制 oak、count=2、移除装饰器）上逐次追加
`consumeCount(N)` 诊断：

```text
N=0：区块 (6,36) 第二棵树位置不一致
N=6：第二棵树原木位置完全一致；16 区块原木残差 21（边界树）
```

这与“radius=1 四角 + radius=2 正方向角点”相比，正好少 6 次随机数：
radius=2 的两层各差 3 次角点随机。进一步把 radius=2 也改为四角后，
`worldtype_oak2_nodec` 的 16 区块原木残差同样为 21，说明树本身随机流
可以用“所有层四角”对齐。

但完整森林参考并不能直接采用：

```text
生产 r1（radius=1 四角，radius=2 正方向）       7,315
所有层四角，PlaceOnGround 原谓词                8,314
所有层四角 + air/vine + PlaceOnGround world 写入 8,733
```

`worldtype_oak2`（带两个 PlaceOnGround 装饰器）中，air/vine + world 写入
后区块 (6,36) 原木已完全一致，但完整森林的 fancy oak、birch、selector
和装饰器组合仍会被波及；因此没有把实验实现合入生产代码。当前生产仍保留
`radius=1` 四角、`radius=2` 正方向角点的净收益版本。

下一步应把“所有层四角”与 selector/装饰器随机流一起对齐，再整体切换；
不能只按单树结果修改全局树冠规则。


## 22. 2026-12-08 review：回退递归实验、并发生成修复与语义核对

### 22.1 回退 depth-12 前序邻居递归

`featurePriorDepth = 12` 的 4 邻居递归闭包是 247 个不同区块；按
4 个前序 + 中心 + 8 邻域的实际调用路径，每个中心区块会触发数百次地物
计算，而 feature 缓存上限 32/96、基础地形缓存 160 都小于工作集，导致
反复淘汰与重算。`TestRegionFeatureCacheDeterministic` 在默认 10 分钟
超时内无法完成，`go vet` 还报 `feature_region.go` 的 unreachable code。
已回退 `feature_region.go` 到 `sync.Once`，移除 depth 升级、缓存 overlay
和 `GMCS_DEBUG_TREE_TRACE` 热路径打印。

### 22.2 并发生成同一区块时中心地物丢失

`applyRegionFeatures` 在 `centerResult == nil` 时调用
`ensureFeatureResult(center, chunk)`，但另一个 goroutine 可能先赢得
`sync.Once`，本次调用只返回缓存结果、不会把中心地物写入自己的 base
chunk，随后只合并 8 邻域结果，造成 tuff/泥土/矿石等中心地物成片缺失。
修复：调用后无条件 `apply(result)`（对已写方块幂等）。回归测试
`TestRegionFeatureCacheConcurrentDeterministic` 用 4 个会话并发生成
(12,-3) 并与串行结果逐方块比较。

### 22.3 官方 1.21.11 语义核对（保留）

- `Heightmap.Types`（官方 `euq$a`）：`OCEAN_FLOOR`/`OCEAN_FLOOR_WG` 使用
  `euq.c`，而 `euq.c` 的 bootstrap 目标是 `eog$a::d`
  （`BlockStateBase.blocksMotion`）。因此树叶计入 OCEAN_FLOOR，花草/流体
  不计入；`MOTION_BLOCKING` 为 blocksMotion 或含流体，
  `MOTION_BLOCKING_NO_LEAVES` 再排除树叶。已用
  `tools/vgoracle/BlockMotion.java` 导出 29,671 个状态的位集
  （`block_motion_generated.go` + 快照测试）；雪层/地毯/蜘蛛网证明它
  不能由碰撞形状代替。
- `SurfaceWaterDepthFilter`（官方 `ffb`）确实比较
  `WORLD_SURFACE - OCEAN_FLOOR <= max_water_depth`。
- `PlaceOnGroundDecorator`（官方 `fcx`）目标谓词为
  `state.isAir() || state.is(VINE)`，地面要求
  `BlockStateBase.isSolidRender()`（`block_motion_generated.go` 的
  `BlockStateSolidRender`），并用 `MOTION_BLOCKING_NO_LEAVES` 的
  “最高位置 +1”与目标 y 比较。
- `treeLogs` 不应包含 `setTreeDirt` 写入的泥土；泥土只改地表，不是
  trunk placer 的 logs 列表。

### 22.4 森林复跑

```bash
tools/vancmp -mca forestclean3/world/region/r.0.1.mca -seed 4321 \
  -limit 16 -cx-min 5 -cx-max 8 -cz-min 35 -cz-max 38 \
  -structures=false \
  -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'
```

```text
当前（fancy oak 官方树形/树冠）：  7,686 / 1,572,864
12-08 官方语义快照：              8,067 / 1,572,864
HEAD^（旧语义）：                 7,315 / 1,572,864
仅回退 OCEAN_FLOOR 树叶：         8,510 / 1,572,864
仅回退 place_on_ground 目标：     7,806 / 1,572,864
仅回退 solidRender 地面：         7,526 / 1,572,864
```

官方谓词与剩余 fancy oak/selector/region 合并近似存在耦合：单独回退
某项可能让总残差暂时变小，但会重新引入已证伪的谓词。当前保留官方
`OCEAN_FLOOR`、place_on_ground air/vine 与 solidRender，不声称降低
森林总残差。完整 selector/region 的 `trees_birch_and_oak_leaf_litter`
目标区块 (7,36) 当前为 309 / 98,304；单棵强制 fancy oak 已为 0。

2026-12-09 fancy oaks now use the official trunk branch generation and the
absolute half-cell foliage-square test. The forced fancy-oak count=1 reference
at (7,36) is `0 / 98,304` (the old approximation was 96). The complete
selector/region target chunk remains `309 / 98,304`, so the remaining forest
residual is still a selector/region-order problem rather than fancy tree
geometry.

### 22.5 性能 A/B

Windows 同机、`go test ./internal/world/vanilla -run '^$'
-bench 'BenchmarkGenerateChunkSequential$' -benchtime=2x -count=1`：

```text
HEAD^：  526.7 ms/op  90.4 MB/op  381,975 allocs/op
修复后： 506.5 ms/op  90.4 MB/op  381,986 allocs/op
```

差异在噪声内；修复解除了单区块 >10 分钟的病态路径，没有引入分配回退。

### 22.6 2026-12-09 Village Jigsaw, Beardifier, and FeaturePool

The 16-chunk village comparison is now 1,735 / 1,572,864, down from the
previous 3,536 baseline.

Confirmed in this pass:

- the plains village at chunk (-136,73), seed 4321, matches the official 174
  pieces for type, position, rotation, size, and ground_level_delta;
- WORLD_SURFACE_WG uses the NOISE density surface;
- Beardifier rigid/junction boxes, strict 12-block bounds, and squared-distance
  kernels match the official implementation;
- feature_pool_element uses the structure generation-step index and official
  random stream, including with -features=false;
- RandomPatch, SimpleStateProvider, RotatedBlockProvider, and BlockPile random
  consumption now follow 1.21.11 behavior.

The remaining village mismatch is concentrated in adjusted template material
and cross-chunk FeaturePool writes. The village is therefore not complete.

Regression tests:

- TestVillageJigsawMatchesVanilla
- TestVillageFeaturePoolExecutesVanillaFeatures
- TestFeatureFamilyGolden

Run:

    vancmp -mca villageclean2/world/region/r.-5.2.mca -seed 4321 -limit 100 \
      -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
      -features=false -carvers=false -ore-veins=false -structures=true

### 22.7 2026-12-09 Deferred Rule Processors

Village 16-chunk residual is now 1,735 / 1,572,864.

The previous rule processor implementation applied input predicates only
and ignored location_predicate. This unconditionally converted street
dirt_path blocks to planks/water. Rule processors are now deferred until
template placement, use Mth.getSeed(worldPos) per block, and inspect the
world before replacement.

Regression: TestStreetProcessorUsesLocationPredicate.

Remaining non-zero material is still being investigated, especially buried
street layers and terrain-adjusted dirt/grass distribution.

### 22.8 Template Air Preservation

The village street templates contain explicit air cells. Applying those cells
over existing terrain removed large runs of stone and dirt. Template placement
now leaves a non-air terrain block intact when the template cell is air;
`structure_void` still skips unconditionally.

The 16-chunk village reference improved from `3,221` to
`1,735 / 1,572,864`. The remaining dominant mismatches are dirt/dirt_path
material transitions, buried street layers, and cross-chunk feature writes.

Regression: `TestTemplateAirDoesNotReplaceExistingTerrain`.

### 22.9 2026-12-09 Beardifier Bounds and Placement Probe

The official structure-start NBT for the seed 4321 plains village confirms
that the 174 expanded pieces match gmcs by template, position, rotation, size,
and `ground_level_delta`. The Beardifier bounds are the union of all rigid and
junction boxes followed by a 24-block expansion; expanding each box separately
is not equivalent for separated pieces. The kernel table is also stored as
`float[]` in 1.21.11, so the Go implementation now rounds the exponential
factor to `float32` before applying the inverse-square-root factor.

An experimental one-block placement offset was rejected:

- global `originY + groundLevelDelta`: `2,098 / 1,572,864`;
- only `terrain_matching` pieces: `1,772 / 1,572,864`;
- retained baseline: `1,735 / 1,572,864`.

The canonical village command remains:

```text
vancmp -mca villageclean2/world/region/r.-5.2.mca -seed 4321 -limit 100 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -ore-veins=false -structures=true
```

The remaining mismatch is still material/placement order rather than an
incorrect expanded jigsaw layout. Do not claim the village is complete.

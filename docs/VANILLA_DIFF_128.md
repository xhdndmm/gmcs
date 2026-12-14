# 128×128 区块参考对比（2026-12-13）

本报告记录 **128×128 区块**（16,384 个区块、2,048×2,048 方块）的官方 1.21.11 参考世界生成与 gmcs 逐方块比较。

这不是抽样，也不是 8×8 或 128×128 方块窗口：

```text
区块范围：x=0..127, z=0..127
区块数：16,384
比较方块：1,610,612,736
缺失区块：0
```

## 1. 环境与复现

```text
Minecraft：1.21.11
官方 server.jar SHA1：
  64bb6d763bed0a9f1d632ec347938594144943ed
Java：21.0.12.1
seed：4321
世界：minecraft:normal
生成区块：0..127 × 0..127
```

参考世界通过 64 个 16×16 区块 tile 的 `/forceload add` 生成，每个 tile：

```text
forceload add <x1> <z1> <x2> <z2>   # 256 chunks
等待生成
save-all flush
forceload remove all
```

两次参考世界：

| 参考 | 结构 | 用途 |
| --- | --- | --- |
| `reference-full` | `generate-structures=true` | 与 gmcs 默认完整世界比较 |
| `reference-no-structures` | `generate-structures=false` | 隔离结构差异，观察地形/地物 |

两次均保留原版地物、雕刻器、矿脉与含水层。

## 2. 比较方法

`tools/vancmp` 增加窗口过滤：读取 32×32 区域文件时只解析请求窗口内的区块，避免一次性展开 1,610,612,736 个方块名。

比较按 8×8 区块窗口执行，共 256 个窗口；每个窗口独立生成 gmcs 区块并逐方块比较。窗口由 `scripts/compare-reference-128.py` 并发调度。

产物：

```text
dist/vancmp-128x128/full-structures/
  report.json
  chunks.csv
  diff-map.png
  summary.txt
  reference-region-sha256.txt
  reference-server.properties
  reference-full/region/*.mca

dist/vancmp-128x128/no-structures/
  同上格式
```

## 3. 完整世界结果（structures=true）

```text
不匹配方块：19,712,962 / 1,610,612,736
比例：1.2239418%
中位区块比例：0.7787%
最大区块比例：12.496%
区块比例 >5%：447
区块比例 >2%：2,647
区块比例 =0：0
```

#### 按区域

| 区域 | 区块 | 不匹配 | 比例 |
| --- | ---: | ---: | ---: |
| r.0.0 | 1,024 | 1,094,367 | 1.0872% |
| r.0.1 | 1,024 | 1,164,594 | 1.1569% |
| r.0.2 | 1,024 | 967,152 | 0.9608% |
| r.0.3 | 1,024 | 1,392,063 | 1.3829% |
| r.1.0 | 1,024 | 774,055 | 0.7690% |
| r.1.1 | 1,024 | 971,041 | 0.9646% |
| r.1.2 | 1,024 | 1,083,827 | 1.0767% |
| r.1.3 | 1,024 | 1,586,340 | 1.5759% |
| r.2.0 | 1,024 | 705,007 | 0.7004% |
| r.2.1 | 1,024 | 882,285 | 0.8765% |
| r.2.2 | 1,024 | 1,294,275 | 1.2857% |
| r.2.3 | 1,024 | 1,571,641 | 1.5613% |
| r.3.0 | 1,024 | 628,114 | 0.6240% |
| r.3.1 | 1,024 | 797,727 | 0.7925% |
| r.3.2 | 1,024 | 2,933,146 | 2.9138% |
| r.3.3 | 1,024 | 1,867,328 | 1.8550% |

`r.3.2` 明显高于其他区域，包含大量结构/地物差异。

#### 最严重区块

| 区块 | 不匹配 | 比例 |
| --- | ---: | ---: |
| 112,88 | 12,284 | 12.496% |
| 51,86 | 12,022 | 12.229% |
| 114,49 | 11,928 | 12.134% |
| 113,49 | 11,757 | 11.960% |
| 35,15 | 11,501 | 11.699% |
| 108,87 | 11,355 | 11.551% |
| 36,15 | 11,316 | 11.511% |
| 38,106 | 11,234 | 11.428% |
| 17,103 | 11,030 | 11.220% |
| 107,105 | 11,024 | 11.214% |

#### 差异分类

| 类别 | 不匹配方块 |
| --- | ---: |
| 空气 → 固体 | 3,533,115 |
| 矿石互换/增减 | 2,138,279 |
| 结构方块 | 1,910,791 |
| 岩石互换 | 1,647,483 |
| 固体 → 空气 | 1,497,658 |
| 晶洞/滴水石 | 1,285,500 |
| 植被 | 321,158 |
| 流体 | 300,632 |
| 其他 | 59,880 |

主要单方块转移：

```text
1,093,883  air -> deepslate
  781,703  stone -> coal_ore
  772,744  coal_ore -> stone
  626,021  air -> dripstone_block
  469,495  air -> oak_leaves
  445,225  deepslate -> moss_block
  419,799  deepslate -> tuff_bricks
  409,974  tuff_bricks -> deepslate
  405,115  dripstone_block -> stone
  375,771  dripstone_block -> deepslate
```

## 4. 无结构结果（structures=false）

用于隔离结构差异：

```text
不匹配方块：15,336,072 / 1,610,612,736
比例：0.9521887%
中位区块比例：0.6617%
最大区块比例：10.949%
区块比例 >5%：35
区块比例 >2%：1,742
区块比例 =0：0
```

结构相关增量：

```text
19,712,962 - 15,336,072 = 4,376,890
绝对比例：0.2717531%
```

#### 按区域

| 区域 | 不匹配 | 比例 |
| --- | ---: | ---: |
| r.0.0 | 808,188 | 0.8029% |
| r.0.1 | 925,838 | 0.9197% |
| r.0.2 | 845,912 | 0.8403% |
| r.0.3 | 1,202,122 | 1.1942% |
| r.1.0 | 505,391 | 0.5021% |
| r.1.1 | 713,853 | 0.7091% |
| r.1.2 | 866,098 | 0.8604% |
| r.1.3 | 1,296,374 | 1.2878% |
| r.2.0 | 460,513 | 0.4575% |
| r.2.1 | 692,369 | 0.6878% |
| r.2.2 | 1,066,856 | 1.0598% |
| r.2.3 | 1,343,335 | 1.3345% |
| r.3.0 | 413,870 | 0.4111% |
| r.3.1 | 604,626 | 0.6006% |
| r.3.2 | 2,009,805 | 1.9966% |
| r.3.3 | 1,580,922 | 1.5705% |

#### 差异分类

| 类别 | 不匹配方块 |
| --- | ---: |
| 矿石互换/增减 | 2,288,365 |
| 空气 → 固体 | 1,896,411 |
| 岩石互换 | 1,807,850 |
| 晶洞/滴水石 | 1,395,518 |
| 固体 → 空气 | 1,344,348 |
| 植被 | 1,049,833 |
| 流体 | 87,937 |
| 其他 | 12,734 |

主要单方块转移：

```text
817,511  stone -> coal_ore
812,145  coal_ore -> stone
641,891  air -> dripstone_block
480,325  air -> oak_leaves
460,516  deepslate -> moss_block
413,509  dripstone_block -> stone
384,189  oak_leaves -> air
383,220  dripstone_block -> deepslate
275,591  air -> short_grass
270,783  stone -> copper_ore
```

结构之外的主要残差仍是：

- 矿脉分布/随机流；
- 滴水石与溶洞地物；
- 树木与跨区块地物写入顺序；
- 苔藓/植被；
- 水体与含水层；
- 深板岩/岩石带互换。

## 5. 差异地图

`diff-map.png` 是 128×128 区块热力图：

- 每个区块 8×8 像素；
- 绿色：0%；
- 浅绿：<0.1%；
- 黄色：0.1%–0.5%；
- 橙色：0.5%–1%；
- 红色：1%–5%；
- 紫色：≥5%；
- 灰色：缺失区块。

完整世界：

```text
dist/vancmp-128x128/full-structures/diff-map.png
```

无结构：

```text
dist/vancmp-128x128/no-structures/diff-map.png
```

## 6. 逐方块明细

完整默认世界的 19,712,962 条不一致方块已导出为 TSV：

```text
gmcs-vanilla-diff-128x128.tsv
```

格式：

```text
x	y	z	official_block	gmcs_block
```

- 19,712,962 条记录（不含表头）；
- 951 MiB；
- 坐标范围 x=0..2047、z=0..2047、y=-63..179；
- 只记录不一致方块，不记录方块状态属性；
- SHA256：

```text
1e1732c6189b4b2a362c57f30722311b14372bf3b4248642ccb7ef09a111b796
```

逐窗口生成方式：

```bash
/tmp/vancmp -mca <region>.mca -seed 4321 \
  -cx-min <x1> -cx-max <x2> -cz-min <z1> -cz-max <z2> \
  -structures=true -features=true -carvers=true -ore-veins=true \
  -diff-out <window>.diff
```

## 7. 结论

- 本次真正完成了 **16,384 个区块**的全量逐方块比较，缺失区块为 0。
- 完整默认世界差异 **1.2239%**，其中结构相关约 **0.2718%**。
- 无结构差异 **0.9522%**，基础地形/地物仍有明显残差，不能宣称与原版对齐。
- 最大残差集中在少数结构/地物密集区块；中位区块约 **0.66%–0.78%**。
- 主要可行动方向：
  1. 矿脉随机流与 deepslate/stone/ore 边界；
  2. 滴水石/晶洞/苔藓地物；
  3. 树木跨区块写入顺序；
  4. 结构起点、模板与 jigsaw 展开；
  5. 含水层/水体与流体状态。

## 8. 2026-12-14 残差收敛（本批修复）

本批只依据反编译源码（`/tmp-decomp`，1.21.11 CFR 输出）逐条对齐，没有重跑
128×128 全量对比（全量窗口耗时过长）。下面两组数字都是**局部窗口**的
`tools/vancmp` 重跑结果，修改前后使用同一参考区域、同一种子：

### 8.1 `OreFeature` 的 `discard_chance_on_air_exposure`（反编译 `eys`）

官方 `OreFeature.canPlaceOre`：

```java
if (!target.test(state)) return false;
if (discard <= 0)         return true;              // 不消耗随机数
if (discard >= 1)         return !state.isAir();    // 不消耗随机数
if (random.nextFloat() >= discard) return true;     // 无条件先抽一次
return !state.isAir();
```

即：`0 < discard < 1` 时**每个命中目标谓词的方块都会消耗一次 `nextFloat`**，
与“六邻域是否有空气”无关；空气判定看的是该方块自身（air / cave_air /
void_air）。旧实现按 `HasAirExposure(x,y,z)` 决定是否抽随机数，导致
`ore_coal_buried`（0.5）、`ore_gold_buried`（0.5）、`ore_diamond_small/
medium/large/buried`（0.5/0.5/0.7/1.0）、`ore_lapis_buried`（1.0）的随机流
从矿脉中间开始错位。

窗口 A：区块 `0..7 × 0..7`（64 区块，6,291,456 方块），`r.0.0.mca`：

| 方块 | 修复前 | 修复后 |
| --- | ---: | ---: |
| `coal_ore` + `deepslate_coal_ore` | 2,368 | **606** |
| `gold_ore` + `deepslate_gold_ore` | 1,921 | **148** |
| `diamond_ore` + `deepslate_diamond_ore` | 911 | **75** |
| `lapis_ore` + `deepslate_lapis_ore` | 182 | **106** |
| `iron_ore` + `deepslate_iron_ore` | 374 | 373 |
| `copper_ore` + `deepslate_copper_ore` | 559 | 547 |
| `redstone_ore` + `deepslate_redstone_ore` | 62 | 62 |

`discard=0` 的铁/铜/红石不受影响，残差仍在，说明它们还有独立原因（后续再查）。

回归测试：`TestF35FeatOreTargetPlaceAllowed`（逐条对照上表语义与随机消耗）、
`TestF35FeatOreDiscardKeepsSolidVein`、`TestF35FeatOreDiscardOnAirExposure`。

### 8.2 `VegetationPatchFeature` 的列扫描与随机消耗（反编译 `ezm`）

官方 `placeGroundPatch` 的顺序是

```text
四角直接跳过（不抽随机数）
边但不是角：只有 extra_edge_column_chance != 0 才抽一次 nextFloat
垂直扫描 → isEmptyBlock(cursor) 且支撑面 isFaceSturdy
→ depth.sample → extra_bottom_block_chance 的 nextFloat
→ placeGround（先 ground_state.sample 再判定 replaceable，逐层）
```

旧实现把 `replaceable` 判定提到了 `depth.sample` 之前，并把
`extra_edge_column_chance == 0` 也当成需要抽随机数，导致苔藓/植被 patch
在整片洞穴内错位（表现为 `deepslate -> moss_block` 大量“多出”）。

窗口 B：区块 `24..27 × 24..27`（16 区块，1,572,864 方块），`r.0.0.mca`：

| 方块 | 修复前 | 修复后 |
| --- | ---: | ---: |
| `moss_block` + `moss_carpet` | 1,148 | **596** |
| `short_grass`（含 patch/植被） | 252 | 308 |
| 杜鹃/洞穴藤蔓/孢子花 | 169 | 161 |

`short_grass` 略升是因为苔藓地面本身变了（植被跟随地面），不是新增回归。

### 8.3 `SeagrassFeature` 的 `nextDouble` 顺序（反编译 `ezd`）

官方在“该列是水”之后**先**抽 `nextDouble` 判高海草，再做
`canSurvive`/支撑面判定；旧实现把支撑面判定放在概率抽样之前。已按官方顺序
改写，并用 `getFluidState().is(WaterFluidTags)`（含 waterlogged、气泡柱）
代替 `Name == "water"`。窗口 A 的海草/海带残差没有可测变化
（1,797 / 799 未变），说明海草残差的主因在别处（跨区块群系/区域合并），
本项只是语义对齐。

### 8.4 仍未解决（按窗口 A/B 观测）

- `discard=0` 的矿石（铁 373、铜 547、红石 62）仍有定位误差；
- 海草/海带（1,797 / 799）位置偏差；
- 苔藓 patch 仍有约一半残差（596）；
- 滴水石簇、树木、试炼密室（`tuff_bricks`）本批未动。

> 注意：128×128 全量对比基线仍是第 3、4 节的数字（commit `fbd0f31`）。
> 本批改动尚未在全量窗口复测，因此**不能**据此宣称全量比例已经下降；
> 只能引用上面两个局部窗口的前后对比。

### 8.5 结构群系判定的采样高度（2026-12-14）

原版 `Structure.isValidBiome` 在**生成点**（`GenerationStub.position`）上调用
`getNoiseBiome`，因此带绝对 `start_height` 的地下结构，群系采样 y 就是
`start_height` 本身。gmcs 的 `biomeAllowed` 之前在固定 `y=64` 采群系，导致
只存在于深暗之域（`deep_dark`）的 `ancient_city`
（`#has_structure/ancient_city = {deep_dark}`）**永远被判定为群系不允许**，
整座远古城市缺失。

已改为按 `start_height` 采样（`biomeSampleY`）；地表投影结构（村庄/前哨站）
仍用 y=64，避免为每个候选多生成一次地形高度图。回归测试
`TestStructureBiomeSampleUsesStartHeight`。

实测（r.3.2，区块 96..127 × 64..95，1,024 区块）：

| 指标 | 修复前 | 修复后 |
| --- | ---: | ---: |
| 区域总不匹配 | 2,312,425（2.297%） | 2,261,935（2.247%） |
| `air -> deepslate` | 616,247 | 606,221 |
| 远古城市方块（256 区块窗口内 `deepslate_bricks/tiles`+`reinforced_deepslate`） | 0 | 11,884（官方 12,099） |

结论：远古城市现在**会生成**了，数量接近官方，但**逐方块仍未对齐**——整座
城市比官方整体高 1 格（官方 y -51..-22，gmcs -50..-21），且 jigsaw 片段
布局（模板选择/旋转/`ancient_city_*_degradation` 处理器）不同，城市方块只有
约 32% 重合。要真正消掉这块残差（本区域约占 27% 的 `air -> deepslate` +
`sculk` 互换）必须逐片段对齐 jigsaw 展开顺序与处理器，属于独立任务。

### 8.6 本批残差定位结论（2026-12-14，未修复项的成因）

用 4 个 8×8 区块窗口（r.0.0/r.1.1/r.2.2/r.3.2 各一）采样当前残差结构，得到
下一步的因果链，记录以免重复排查：

1. **`X -> tuff` / `X -> andesite|granite|diorite` 是下游现象，不是 tuff/安山岩
   本身错**。窗口 r.1.1 里 `clay -> tuff` 975、`gravel -> tuff` 281、
   `deepslate_iron_ore -> tuff`、`smooth_basalt -> tuff` 等，全部是“官方后放的
   clay/铁/平滑玄武岩盖掉了 tuff，而 gmcs 没盖”。tuff/安山岩/花岗岩/闪长岩
   总量与官方只差 1%~3%（窗口 r.1.1：tuff 68,346 vs 70,332、clay 42,757 vs
   44,948），所以它们是**位置相位差**，不是数量或目标标签错。
   已验证目标标签本身正确：`base_stone_overworld` 含 tuff/deepslate、不含
   gravel/clay/dirt；`stone_ore_replaceables`/`deepslate_ore_replaceables`
   都对（见 `internal/registry` 的 tag 单测口径）。
2. **`count` 为常量的矿石没有可变随机消耗**，因此同一区块内矿脉序列只可能被
   `discard` 分支的可变 `nextFloat` 次数打乱——而它的次数取决于矿脉经过的
   方块是否命中目标谓词，即取决于**前面 8 个团块（dirt/gravel/granite/diorite/
   andesite/tuff）的形状**。本批修复后 coal/gold/diamond 残差已降到原来的
   1/4~1/12，剩余部分与这些大团块（size 64）的相位差耦合。
3. **`-region-features=false` 会让矿石残差放大 7 倍**（窗口 r.1.1：11,337 →
   81,016），说明 3×3 跨区块地物合并整体方向正确；剩余差异不是“漏写邻区块”。
   跨区块写入的**先后顺序**（官方按区块生成顺序、gmcs 按区域重放）仍是
   未对齐项，对大团块（半径 13 格，频繁跨区块）影响最大。
4. 远古城市：整体比官方高 1 格（官方 y −51..−22，gmcs −50..−21），且
   jigsaw 片段布局只有约 32% 重合。怀疑 `start_jigsaw_name` 锚定的 ground
   level 少 1，但缺少 `JigsawPlacement` 反编译对照，本轮未改。

> 结论：矿石/团块这一大类的下一步不是继续改 `OreFeature`，而是对齐
> 跨区块地物写入顺序（区域合并）与大团块的生成顺序语义。

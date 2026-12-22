# 与原版 1.21.11 的差异复核（2026-12-11）

> 阶段 B 的新基线、边界对拍和树叶状态结果见 [阶段 B 复跑](#阶段-b-复跑)。

> 2026-12-13 已完成 128×128 区块全量参考对比，详见
> [`VANILLA_DIFF_128.md`](VANILLA_DIFF_128.md)。完整默认世界差异
> 19,712,962 / 1,610,612,736（1.2239%）；无结构参考差异
> 15,336,072 / 1,610,612,736（0.9522%）。


本文记录本轮实际执行的原版对拍、发现的差异、修正与仍未收敛的项目。
所有“通过/残差”均注明参考世界、种子与命令；没有运行的项目明确标为未验证。

## 阶段 B 复跑

### 主世界 2048×2048 基线

使用 `543be63d` 和 [128×128 区块报告](VANILLA_DIFF_128.md) 的两份无数据包官方
1.21.11 参考。种子为 4321，区块范围为 `0..127 × 0..127`。两个窗口均比较了
16,384 个区块，缺失数为零。地物、雕刻器、矿脉和含水层均启用。

| 参考 | 2026-12-13 残差 | `543be63d` 残差 |
| --- | ---: | ---: |
| 有结构 | 19,712,962 | 8,185,635 / 1,610,612,736（0.5082%） |
| 无结构 | 15,336,072 | 4,516,549 / 1,610,612,736（0.2804%） |

```bash
go build -o /tmp/vancmp ./tools/vancmp
python scripts/compare-reference-128.py --vancmp /tmp/vancmp \
  --ref <full> --out <report-full> --seed 4321 --start 0 --end 128 \
  --structures=true --window 8 --jobs 2
python scripts/compare-reference-128.py --vancmp /tmp/vancmp \
  --ref <no-structures> --out <report-ns> --seed 4321 --start 0 --end 128 \
  --structures=false --window 8 --jobs 2
```

4096×4096 主世界及下界完整报告待复跑。下界 `genref-dims-smoke` 在 `0..7 × 0..7`
中只有 3 个 `full` 区块可比较，结果是 2,359 / 196,608。

### 纯地形和远区边界

重新生成官方 1.21.11 参考。数据包从同版服务端资源复制各群系 JSON，清空
`features` 和 `carvers`，并将主世界噪声设置的 `ore_veins_enabled` 置为 `false`。
种子为 4321，关闭结构，在 `forceload` 前执行 `tick freeze`，再执行 `save-all flush`
和 `stop`。扩圈参考 `r.3.3.mca` 的 SHA-256 为
`51300d84df5fcc6d6d459c997f113ce9115520399fd56e7421de8befa8c05641`。

```text
forceload add 1536 1536 1727 1727
forceload add -64 -64 63 63
```

```bash
vancmp -mca <reference>/world/region/r.3.3.mca -seed 4321 -limit 100 \
  -cx-min 100 -cx-max 103 -cz-min 100 -cz-max 103 \
  -features=false -carvers=false -ore-veins=false -structures=false -halo 0
```

扩圈参考和独立生成的窄窗口参考均使用 `-halo 0/1/3`，六次结果都是
**0 / 1,572,864**。窄窗口执行 `forceload add 1600 1600 1663 1663`，区域文件
SHA-256 为 `20eb5c0adba6994500c809ef23a5eef04b053a1521a344f801312c02df1d5b32`。
近区在同样开关下按 `-4..3 × -4..3` 扫描四个区域文件，合计 **0 / 6,291,456**。
历史 1,239 个差异在两份新参考上均未复现，旧快照中的具体成因仍未确认。

### 雕刻器组合

种子 4321，官方 1.21.11，区块 `0..7 × 0..7`，关闭结构、地物和矿脉。
每份参考的数据包保留所选雕刻器原有的群系配置与顺序。服务器冻结游戏刻后执行
`forceload add 0 0 127 127`，再保存并退出。

| `-only-carver` | 方块名残差（每组 6,291,456 个位置） | 官方水方块状态 |
| --- | ---: | --- |
| `cave` | 16 | 14 个 `level=1`，2 个 `level=0` |
| `cave,cave_extra_underground` | 20 | 16 个 `level=1`，4 个 `level=0` |
| `cave,cave_extra_underground,canyon` | 20 | 16 个 `level=1`，4 个 `level=0` |

上表为修复前数字。差异坐标在 gmcs 中均为空气，原版 `full` 存档中均有对应的待执行流体刻。

### 地形液体后处理

2026-12-22 用官方 1.21.11、seed 4321 新建隔离世界。清空群系的地物与雕刻器列表，
关闭矿脉和结构，再执行 `tick freeze`、`forceload add 0 0 127 127`、`save-all flush`。
对同一 `r.0.0.mca` 复跑，方块名残差从 **16 降到 0 / 6,291,456**。
同一区块范围的三份雕刻器参考分别从 **16、20、20 降到 0**。远区
`100..103 × 100..103` 的独立冻结参考为 **0 / 1,572,864**。

原版 `LevelChunk.postProcessGeneration` 会让含水层标记的液体进行一次即时扩散，
冻结游戏刻仍会执行这一步。纯地形快照的 16 处差异有 2 个源水和 14 个流动水。
例如 `(126,-21,48)` 在官方 `carvers` 区块中为空气，转为 `full` 后收到
来自 `(126,-21,47)` 的流动水。gmcs 保留噪声及雕刻阶段的标记，并在装饰后重放本区块
及相邻区块边缘的液体扩散。回归比较全部 16 个坐标的水位，并覆盖基础地形缓存复用。

```bash
go run ./tools/vancmp -mca "$REF/world/region/r.0.0.mca" -seed 4321 -limit 64 \
  -cx-min 0 -cx-max 7 -cz-min 0 -cz-max 7 \
  -features=false -carvers=false -ore-veins=false -structures=false -diff-out terrain.tsv
```

雕刻器参考使用同一命令，移除 `-carvers=false` 并加上对应的 `-only-carver` 参数。
上述统计比较方块名。完整范围的方块状态、运行时流体计划刻和其他种子尚未对拍。
另用启用地物的无结构森林参考（`r.0.1.mca`、`7..10 × 36..39`，仅传 `-structures=false`）
复跑，修复前后均为 **14,863 / 1,572,864**，主要差异是树叶、藤蔓和原木。
后续地物修复见 [森林藤蔓与树冠边缘](#森林藤蔓与树冠边缘)。

### 森林树叶状态

修复树叶 `distance` 传播，使它读写树冠的邻域视图，并以跨区块原木、树叶和捕获写入回归覆盖。
复用 §2 的官方快照与命令，加入 `-leaf-distance` 可额外比较同坐标、同名树叶的状态。
`-leaf-distance-out` 可输出 `x y z 官方距离 gmcs距离`。

| 森林 4×4 主窗口 | `543be63d` | 2026-12-19 B3 对齐后 |
| --- | ---: | ---: |
| 橡木和白桦原木及树叶 | 7,672 | 7,165 / 1,572,864 |
| 其中橡木/白桦原木 | — | 537 / 1,572,864 |
| 其中橡木/白桦树叶 | — | 6,762 / 1,572,864 |
| 全树种原木及树叶（`*_log`、`*_leaves`） | 12,299 | 10,378 / 1,572,864 |
| 同名树叶的 `distance` | 919 / 1,550 | 1,718 / 3,470 |

分母表示各自运行中同坐标、同名的树叶数量；树叶几何对齐后同名树叶分母由
1,567 增至 3,470，distance 不一致比例由 54.3% 降至 49.5%。本轮同一
`mcref128ns`（seed 4321，区块 7..10×36..39，无结构）基线为
橡木/白桦原木+树叶 7,521、全树种原木+树叶 11,709 / 1,572,864。

### 森林藤蔓与树冠边缘

官方 1.21.11 的 `VinesFeature` 跳过下方，按上、北、南、西、东检查
支撑面，且不消耗随机数。旧代码洗牌后接受几乎任意相邻方块，随后同一地物
的候选坐标也因此错位。树干、树叶和倒木装饰器的藤蔓属性现在指向支撑方块。
树木放置结束时，树叶距离传播限制在本次放置的包围盒内，跳过装饰器已写
位置。再按原版树形的边界面顺序检查藤蔓的连接和悬挂支撑。

| 官方参考，种子 4321 | 修复前 | 修复后 |
| --- | ---: | ---: |
| `mcref128ns`，全部方块名 | 14,863 / 1,572,864 | **14,293 / 1,572,864** |
| 同窗口，橡木和白桦原木及树叶 | 7,313 / 1,572,864 | **6,638 / 1,572,864** |
| 同窗口，全树种原木及树叶 | 10,825 / 1,572,864 | **10,238 / 1,572,864** |
| 同窗口，同坐标同名树叶的 `distance` | 1,718 / 3,470 | 1,740 / 3,446 |
| 新建单 worker 参考，全部方块名 | 15,796 / 1,572,864 | **15,363 / 1,572,864** |
| 新建单 worker 参考，同坐标同名树叶的 `distance` | 1,549 / 3,113 | 1,555 / 3,054 |
| 单独启用 `minecraft:vines`，藤蔓坐标集合 | 38 / 1,572,864 | **0 / 1,572,864** |

原快照沿用 §2.2 的 SHA-256。表中的修复前数字在同一工作树上重测，
包括 B5 的流体修复。原木和树叶统计以任一侧命中为准。藤蔓隔离参考
中官方和 gmcs 各有 17 个藤蔓坐标，坐标逐项一致。两份完整参考的
树叶 `distance` 不一致比例均上升，仍需单独收敛。

新参考均用官方 `java -Xmx2G -Dmax.bg.threads=1 -jar server.jar nogui`，
`level-seed=4321`、`generate-structures=false`，保留原版雕刻器和矿脉。
启动完成后执行 `tick freeze`、`forceload add 112 576 175 639`，确认
16 个区块均已加载，再执行 `save-all flush` 和 `stop`。完整参考仅启用
`vanilla`。隔离参考额外启用 `file/vines-only`（数据包格式 94.1），把
官方 jar 中除 `vines.json` 外的 `configured_feature` JSON 覆盖成
`{"type":"minecraft:no_op","config":{}}`，保留原版 `placed_feature` 和群系列表。

| 新参考 `world/region/r.0.1.mca` | SHA-256 |
| --- | --- |
| `gmcs-forest-singleworker-4321` | `76858f07c14cc934f421eb49bb6cd3d1fe0d2da33cc9bf39d74fab05d77462f7` |
| `gmcs-forest-vines-isolated-4321` | `1a1821f9d23c5816411628d6371567369090bc5a478c3172f6ee2852bb40eb0e` |

```bash
go run ./tools/vancmp -mca "$REF/world/region/r.0.1.mca" -seed 4321 -limit 100 \
  -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 -structures=false \
  -leaf-distance -diff-out forest.tsv

go run ./tools/vancmp -mca "$VINES_REF/world/region/r.0.1.mca" -seed 4321 -limit 100 \
  -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 -structures=false \
  -feature-filter minecraft:vines -feature-exact -only-block minecraft:vine \
  -diff-out vines.tsv -block-out vine-positions.tsv
```

中心区块统一读取邻区先写状态的试验在旧快照上使全窗残差从 14,863 增至
15,915，未并入。完整参考仍有树冠、原木和跨区块放置差异。单 worker
限制并行度，仍由官方的区块任务调度决定地物执行顺序。

### 森林选择器内的倒木

森林树木的 `random_selector` 会选到已注册的 `fallen_oak_tree`、
`fallen_birch_tree` 或 `fallen_jungle_tree`。旧的子地物分派在 placement
过滤通过后漏掉倒木，既漏写树桩和横木，也跳过共享随机流中的消耗。
子地物现在复用主分派，`attached_to_logs` 同时读取原版的 `block_provider`，
使蘑菇装饰及其采样进入同一随机流。

| 官方参考，种子 4321 | 本轮修复前 | 本轮修复后 |
| --- | ---: | ---: |
| `mcref128ns`，全部方块名 | 14,293 | **13,782** |
| 同窗口，橡木和白桦原木及树叶 | 6,638 | **6,179** |
| 同窗口，全树种原木及树叶 | 10,238 | **9,765** |
| 第二份单 worker 参考，全部方块名 | 15,363 | **14,429** |
| 倒木隔离参考，全部方块名 | 434 | **63** |
| 倒木隔离参考，原木、藤蔓及红棕蘑菇坐标 | 371 | **0** |

每项覆盖 1,572,864 个位置。隔离参考两侧各有 196 个橡木原木、163 个藤蔓、
8 个红蘑菇及 4 个棕蘑菇，方块名和坐标逐项一致。剩余 63 处均为官方草方块、
gmcs 泥土，坐标与关闭地物后仍存在的同类差异完全相同。完整参考同坐标
同名树叶的 `distance` 分别从 1,740 / 3,446 变为 1,783 / 3,451，
从 1,555 / 3,054 变为 1,628 / 3,216。

完整参考沿用上一节的存档和命令。倒木隔离参考按照上一节生成并冻结，
数据包改为 `file/fallen-only`。保留官方 `fallen_oak_tree` 配置，将
`trees_birch_and_oak_leaf_litter` 配置覆盖为以下 `selector.json`，
其余 configured feature 覆盖为 `no_op`，保留原版 placed feature 和群系列表。

```json
{"type":"minecraft:random_selector","config":{"default":"minecraft:fallen_oak_tree","features":[]}}
```

`gmcs-forest-fallen-isolated-4321/world/region/r.0.1.mca` 的 SHA-256
为 `4dd059e7b09a55f6128df147f4be77983633bd0bf9bbdfb5c44531f576479842`。

```bash
go run ./tools/vancmp -mca "$FALLEN_REF/world/region/r.0.1.mca" -seed 4321 -limit 16 \
  -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 -structures=false \
  -override-feature minecraft:trees_birch_and_oak_leaf_litter \
  -override-configured "$FALLEN_REF/selector.json" \
  -feature-filter minecraft:trees_birch_and_oak_leaf_litter -feature-exact -diff-out fallen.tsv
```

追加 `-only-block minecraft:oak_log,minecraft:vine,minecraft:red_mushroom,minecraft:brown_mushroom`
和 `-block-out fallen-positions.tsv` 可复查倒木方块坐标集合。

### 2.3 B3 树木实现对齐与单树对拍

**实现对齐（2026-12-19）**：

- TreeFeature 严格按反编译顺序：`height → foliageHeight → foliageRadius →
  getFreeHeight → placeTrunk → createFoliage`；`treeFits` 使用
  `isFree = air || #minecraft:replaceable_by_trees || #minecraft:logs`，
  并正确应用 `ignore_vines` 与 `min_clipped_height`。`treeReplaceableByTrees`
  与 `#minecraft:replaceable_by_trees`/小花的实际标签同步。
- trunk/foliage/dirt provider 改为按每次写入采样（支持 weighted_state_provider，
  例如 azalea 的 azalea_leaves / flowering_azalea_leaves），并引入
  Java `HashSet<BlockPos>` 迭代顺序模拟，使装饰器上下文按原版顺序消费随机数。
- 逐类重写/对齐：straight + blob（含顶层/角点 skip 随机消费）、bush、
  forking/acacia、fancy（float32 形状、轴线属性、per-attachment offset）、
  dark oak、giant/mega pine、mega jungle、upwards branching、bending、
  cherry（含分支水平和垂直轴属性和 hanging leaves）、spruce/pine/random spread。
- 装饰器按反编译对齐：`place_on_ground`、`alter_ground`、
  `attached_to_leaves`、`beehive`、`pale_moss`、`creaking_heart`、
  `trunk_vine`、`leave_vine`、`cocoa`；fallen tree 改为使用
  `featureWorld` 跨区块读写、官方方向/长度/支撑/装饰顺序。

**官方隔离单树参考**（官方 1.21.11 server jar，seed 4321，区块
7..10×36..39，数据包把非目标 configured_feature 覆盖为
`minecraft:no_op`，并把 `trees_birch_and_oak_leaf_litter` 覆盖为目标树
配置、placed_feature count=1；gmcs 使用
`-override-feature minecraft:trees_birch_and_oak_leaf_litter
-override-configured <目标树 JSON> -override-count 1
-feature-filter minecraft:trees_birch_and_oak_leaf_litter -feature-exact`）：

| 单树类型 | 4 区块（8..9×37..38）残差 | 无邻树干扰 `(9,38)` |
| --- | ---: | ---: |
| dark oak | 0 / 393,216 | 0 / 98,304 |
| giant（mega pine） | 0 / 393,216 | 0 / 98,304 |
| acacia | 0 / 393,216 | 0 / 98,304 |
| mega jungle | 77（相邻树冠/藤蔓冲突） | 0 / 98,304 |
| cherry | 63（相邻树冠冲突） | 0 / 98,304 |
| bending（azalea） | 100（相邻树冠冲突） | 0 / 98,304 |

**残留结论**：树形、单树随机流和装饰器实现已与反编译一致；完整 4×4
参考剩余差异主要来自官方并行 worldgen worker 的跨区块 feature 执行顺序
（树冠/藤蔓/叶落覆盖冲突），同一官方快照下固定 raster R0/R1/R2 或 8 种
邻区升降顺序均无法复现该并行顺序；因此不声称森林残差已归零。

## 1. 协议：官方客户端 oracle

**环境**：官方 Mojang 1.21.11 client jar + 官方依赖 jar，`GMCS_ORACLE=1`。

```bash
GMCS_ORACLE=1 \
GMCS_CLIENT_JAR=<client.jar> \
GMCS_MINECRAFT_LIBS=<官方 libraries 目录> \
go test ./internal/protocol -run 'TestClientboundOracle' -count=1
```

结果：**通过**，24 个用例（Add Entity、Explode、Level Particles、Boss Bar、
Map Patch、Configuration 等）由客户端真实 `StreamCodec` 解码且无剩余字节。

### 1.1 已修正：Level Particles 的 count 宽度

`ClientboundLevelParticlesPacket` 的 `count` 是 **定长 int32**，不是 VarInt：

```text
count: int (4 bytes)
```

旧实现写 VarInt，数值为 3 时少写 3 字节，客户端解析后续粒子 ID 错位。
已改为 `AppendInt32`，`TestEncodeLevelParticles` 与
`TestParticleCommandPacket` 同步改为按 int32 解码。

## 2. 世界生成：森林/丛林 4×4 参考

**参考世界**：官方 1.21.11 server jar，seed 4321，区块
`(7..10, 36..39)`，`generate-structures=false`，官方默认 features/carvers/
ore veins；gmcs 使用 `tools/vancmp -structures=false`。

```bash
go run ./tools/vancmp \
  -mca <reference>/world/region/r.0.1.mca \
  -seed 4321 -limit 100 \
  -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 \
  -structures=false -diff-out /tmp/full.diff
```

### 2.1 当前总残差

| 范围 | 差异 |
| --- | ---: |
| 全部方块 | **21,505 / 1,572,864**（约 1.37%） |
| 仅橡木/白桦原木与树叶 | **8,921 / 1,572,864** |

按方块类型的前几项（官方 → gmcs / 反向）：

| 差异类别 | 数量 |
| --- | ---: |
| oak_leaves ↔ air | 6,830 |
| jungle_leaves ↔ air | 3,264 |
| vine ↔ air | 2,651 |
| water → air | 701 |
| leaf_litter ↔ air | 761 |
| jungle_log ↔ air | 414 |
| diorite/granite/andesite 互换 | 约 1,200 |
| ore/stone 互换（coal 等） | 约 500 |

**未达到 ≤500 / 全量的目标。** 这些数字是当前参考世界的一次实测，不是
稳定 SLO；更换种子、区域或数据包后不能直接比较。

2026-12-12 修复了 POG 的 `roots` 包围盒来源：官方
`TreeDecorator.Context.getLowestTrunkOrRootOfTree` 优先使用树干下方的
dirt/根位置，POG 的纵向范围比最低原木再低一层。gmcs 现在记录 `treeRoots`，
POG 使用这份集合。原参考窗口残差从 **21,505** 降到 **21,401**；同日另一份
独立生成的官方参考从 **22,467** 降到 **21,663**。这不是收敛到 ≤500 的
声明，但确认了一个真实的原版坐标/随机流差异。

补充实验（未采用）：给直树干也补 roots/dirt，并让 BlobFoliage 角点按
官方 `abs` 语义消费随机数后，第一棵树的 POG 目标坐标可以与官方逐项对齐，
但两份参考的总残差反而变为约 **22,021** 和 **22,114**（原为 21,401 /
21,663）。说明局部随机流对齐后，仍会被后续 feature/placement 顺序和树形
差异放大；不能仅凭“首树对齐”就替换现有实现。

补充可复现性观察（2026-12-12）：用同一官方 1.21.11 jar、同一 seed 4321、
同一 forceload 范围（区块 7..10 × 36..39）重新生成一份官方参考世界，
gmcs 对同一窗口的残差为 **22,467 / 1,572,864**，原参考为 **21,505**。
两份官方世界并非逐方块相同，因为地物任务在 8 个 worldgen worker 上交错
执行，跨区块树冠/方块的覆盖顺序会随加载与任务完成顺序变化。`WorldGenRegion`
只把邻区块保证到 CARVERS，FEATURES 的跨区块写入依赖实际执行先后，因此
“固定 seed + 固定窗口”本身不足以定义唯一官方输出。

这不改变“尚未达到 ≤500”的结论，但意味着后续收敛必须同时固定参考世界的
生成/加载顺序，或实现与原版任务调度相同的区域执行顺序；单独调整树形或
合并表无法保证对另一份官方参考也收敛。

2026-12-12 的进一步诊断：在官方 `TreeFeature.place` 入口打印
`WorldgenRandom` 背后的 Xoroshiro 状态，gmcs 在森林窗口第一棵树
`(117,67,578)` 的入口状态与官方**逐位相同**
（`5f0e67df699c70a3,daabb699e7cdeb62`），说明第一棵树的 feature seed 和
入口随机流已对齐；同一区块第二棵树官方原点是 `(120,64,583)`，gmcs 为
`(123,64,582)`。因此当前主要偏差发生在第一棵树之后的**地物 placement/
随机数消费顺序**，而不是第一棵树的初始 seed 或树干位置。下一步应逐次记录
第一棵树结束后到第二棵树开始前的 `next(bits)` 调用序列，定位多/少消费的
随机数，再实现区域级顺序执行。

2026-12-12 已完成这一步的初步记录：在第一棵树
`(117,67,578)` 到下一棵树之间，官方与 gmcs 的 `next(bits)` 序列前 **787
次完全一致**；之后 gmcs 先多出 3 次 31 位调用（`in_square` 的 x/z 以及
一个额外的装饰器采样），再接 4 次 24 位 selector 随机数。说明第一棵树的
seed、树干/树冠和大部分装饰器随机流已经对齐，剩余偏差集中在**下一次
placement/feature 调度的 3 次随机数消费**。最终修复仍需要与官方
`applyBiomeDecoration` 的 feature index/placement 顺序一致，不能只改树叶
角点随机数。

2026-12-12 继续对 `PlaceOnGroundDecorator` 做入口/出口对拍：第一棵树的
两个装饰器在官方与 gmcs 中都是 `tries=96` 和 `tries=150`，配置和循环次数
一致；gmcs 第二段 `tries=150` 的 POG 比官方多消耗 **5 次**随机数，随后
才进入下一棵树的 placement。多出的调用来自装饰器成功放置时的 provider
采样，而不是循环次数差异。下一步应逐坐标比较 POG 的
`below/above`、`solidRender`、`MOTION_BLOCKING_NO_LEAVES` 高度和 provider
采样条件，确认是哪一个成功分支多触发。

### 2.2 跨区块树冠和装饰器写入

原版 1.21.11 的 `TreeFeature` 和 `PlaceOnGroundDecorator` 在同一个
`WorldGenRegion` 中读写。gmcs 的树干、树叶此前直接写入源区块，越界写入虽然
会在区块合并时重放，同一次地物执行中的后续读取却看不到它们。树下装饰和藤蔓
还会丢弃越界位置。现在这些写入经过 `featureWorld`，后续放置立即可见，邻区块
地形快照继续共享，最终由区块合并重放。

用 §2 的命令和同一份无数据包的 `r.0.1.mca` 对比修改前的 `136a942d`。
该参考文件 SHA-256 为 `c093d62ff23ce91ecbad8332bf3716fbb6f2871ecc6682754fe761e4a1dc6dbc`。
每个窗口比较 1,572,864 个位置，统计按方块名，差异任一侧命中即计入相应行。

| 窗口和统计范围 | 修改前 | 修改后 |
| --- | ---: | ---: |
| 主窗口 `(7..10, 36..39)` 橡木和白桦原木及树叶 | 9,623 | 7,672 |
| 主窗口 橡木和白桦原木 | 671 | 505 |
| 主窗口 橡木和白桦树叶 | 9,082 | 7,235 |
| 主窗口 全树种原木及树叶（`*_log`、`*_leaves`） | 13,706 | 12,299 |
| 主窗口 全部方块 | 17,765 | 17,017 |
| 东侧窗口 `(11..14, 36..39)` 橡木和白桦原木及树叶 | 10,210 | 10,047 |
| 东侧窗口 全树种原木及树叶 | 17,709 | 17,525 |
| 东侧窗口 全部方块 | 23,907 | 24,017 |

原木与树叶互换的位置在各自的明细行中均出现一次。`vancmp` 的方块名比较不含
`distance` 等状态属性。树叶距离、单树参考矩阵和区域执行顺序仍待对拍。

### 2.3 已修正：FallenTreeFeature 语义

用官方客户端 jar 的 ProGuard mappings 定位 `FallenTreeFeature`（`exw`）并用
Vineflower 反编译后，发现旧实现有三处差异：

1. 官方先采样 **direction（HORIZONTAL 的 4 个方向）**，再采样
   `log_length - 2`，最后采样 `2 + nextInt(2)` 的起点偏移；旧实现先采样
   长度、只取 2 个轴方向。
2. 官方把树桩放在原始位置，再把倒木起点沿方向移动 `2 + nextInt(2)` 并做
   “上移 1、向下最多 6 格”的贴地调整；旧实现没有贴地调整。
3. 官方倒木原木数量是 `1(stump) + (log_length - 2)`，并执行
   `stump_decorators` / `log_decorators`（`trunk_vine`、
   `attached_to_logs`）；旧实现原木数量多 2 根且完全跳过装饰器随机流。

已按反编译实现 `placeFallenTree`，并同步更新
`internal/world/vanilla/testdata/feature_family_golden.txt` 的 fallen_tree
基准（4 个方块）。该修正没有使本森林窗口总残差下降；它修正的是倒木
本身的可观察形状与后续随机流，不能据此宣称森林残差已收敛。

### 2.4 仍未收敛的主因

残差主体是树木/藤蔓的**位置与覆盖顺序**，而不是单棵树几何：
同一区块内第一棵树可以匹配，但多棵树/跨区块树冠合并后位置出现偏移。
现有生成器对 3×3 邻域分别执行地物再合并写入；官方在同一个
`WorldGenRegion` 上按 generation step + feature index 实时执行，邻区已完成
的地物会影响中心区块的 `heightmap`/空间检查。

下一步应实现区域级（同一 3×3/5×5 WorldGenRegion）按官方顺序执行与写入，
再用同一参考复跑；这不是调整单个树冠参数能解决的问题。单棵树 `count=1`
的树冠 golden 目前接近匹配，但仍不能替代整片森林验收。

## 3. 资源完整性

用官方 1.21.11 server jar 重新生成：

```bash
go run ./tools/genworldgen -jar <server-1.21.11.jar> -out /tmp/worldgen_new.json.gz
go run ./tools/genstructures -jar <server-1.21.11.jar> -out /tmp/structures_new.tar.gz
```

- `structures.tar.gz` 与仓库内文件 **SHA-256 完全一致**（2808 个文件）。
- `worldgen.json.gz` 的条目数量与仓库一致：
  3 noise settings、35 density functions、60 noises、2 biome parameter lists、
  4 configured carvers、65 biome carvers、224 configured features、
  258 placed features、65 biome features、65 biome climates；逐 map key
  无缺失/多余。差异仅为生成器的 `version` 元数据字段（旧文件为
  `1.21.11`，新生成器留空）。
- 未发现需要补录的重要世界生成资源；本轮未新增方块/物品/群系数据。

## 4. 验证

- `go test -count=1 ./...`：通过。
- 官方客户端 oracle：通过（见 §1）。
- `go vet ./...`、`gofmt`、文档链接检查：通过。

未验证：真实客户端视觉/网络、真实长时间 soak、完整 128×128 世界参考；
世界生成残差仍未达到 ≤500 / 全量目标。

## 5. 2026-12-13 16×16 区块窗口复核（新增）

本节记录用官方 1.21.11 服务端（`scripts/gen-reference-world.sh`，种子 4321，
forceload 方块 0..255，即区块 0..15 × 0..15）重新生成参考世界后的一次
`tools/vancmp` 复核。**这与 §2 的 4×4 窗口不是同一份参考世界，不能直接
相减。**

```text
窗口：区块 0..15 × 0..15（256 区块，25,165,824 方块）
structures=true：178,070 / 25,165,824（约 0.71%）
```

按 8×8 子窗口（64 区块）统计的互转前 10 项：

```text
3,953  water -> air
2,245  water -> tall_seagrass
1,372  deepslate -> air
  868  stone -> coal_ore
  785  kelp_plant -> water
  781  water -> seagrass
  770  coal_ore -> stone
  743  tall_seagrass -> water
  739  andesite -> granite
  733  deepslate -> deepslate_gold_ore
```

本次复核得到两条对“残差为何难以收敛”的新证据：

1. **官方参考世界包含生成后的模拟结果。** 参考窗口里出现的地下
   `bubble_column`（y≈12）在官方数据包里没有任何 feature 会放置
   `minecraft:bubble_column`（`data/minecraft/worldgen` 里零命中）；
   官方服务端在 forceload 后继续 tick 区块，岩浆块上的水会生成气泡柱、
   流体也会继续流动。gmcs 只对比“生成结果”，不模拟这些 tick，因此
   `bubble_column` 类差异不是世界生成算法差异。
2. **地物位置差异是双向且数量接近的。** 例如 `stone -> coal_ore` 868 与
   `coal_ore -> stone` 770、`andesite -> granite` 739 与 `granite ->
   andesite` 630：同一区块的矿石总数接近，只是位置不同。逐区块统计
   钻石/金/煤矿石数量也与官方同量级（如区块 (1,0) 深板岩钻石矿
   25 vs 27），说明不是“某种矿石缺失/翻倍”，而是区域地物调度顺序造成的
   位置漂移。这与 §2.3 的结论一致。

本次**没有**修改任何地物顺序/随机流实现，也没有声称残差下降。

## 6. 2026-12-13 要塞 concentric_rings 修正（已修复）

用官方 1.21.11 服务端（脚本 + forceload）生成的参考世界做定点复核时发现
gmcs 在 16×16 区块窗口内多出 **2069 块 `stone_bricks`**（一处完整要塞），
而官方该窗口内 `stone_bricks` 为 0。

根因（用 Vineflower 反编译官方 `ChunkGeneratorStructureState` 后确认）：

```java
double d = 4 * distance + distance * ring * 6 + (random.nextDouble() - 0.5) * (distance * 2.5);
int x = (int) Math.round(Math.cos(angle) * d);
int z = (int) Math.round(Math.sin(angle) * d);
...
this.biomeSource.findBiomeHorizontal(x * 16 + 8, 0, z * 16 + 8, 112, predicate, random.fork(), sampler);
...
return new ChunkPos(chunkX_of(result), chunkZ_of(result));   // 未命中时就是 (x, z)
```

即 `x/z` 已经是**区块坐标**：`distance=32` 时第一环半径约 128 区块
（≈2048 方块）。gmcs `structures_special.go` 之前把它当作方块坐标再 `/16`，
要塞被放大 16 倍地拉近，落到出生点附近的区块 (2,12)。

同时修正两处随机流/搜索语义：

1. 原版对**每个环原点**都执行一次 `random.fork()`（消费一个 `nextLong`）。
   gmcs 之前不消费，导致后续环原点的角度/抖动整体错位。
2. `nearPreferredBiome` 改为原版 `BiomeSource.findBiomeHorizontal` 语义：
   ±112 方块的方形区域、quart 分辨率（每 4 方块）逐行扫描、`nextInt(matches+1)
   == 0` 蓄水池抽样；替换原来的“±8 区块取最近匹配”近似。

复核结果（同一参考世界、种子 4321、区块 0..15 × 0..15）：

```text
修正前：178,070 / 25,165,824（0.707%），stone_bricks 差异 2,069
修正后：175,963 / 25,165,824（0.699%），stone_bricks 差异 0
```

### 6.1 独立窗口的已知残差（未解释）

另取一块远离出生点的参考世界（区块 99..108 × 78..87，官方 forceload
1584/1248–1743/1407，seed 4321，完整地物/结构），gmcs 残差为
**531,998 / 9,830,400（5.41%）**，显著高于出生点附近。主要转移：

```text
213,242  air -> deepslate        （反向 2,605）
 11,513  cave_air -> deepslate   （反向 0）
 22,493  air -> tuff
  8,384  sculk -> deepslate
```

即该窗口的深暗之域（deep_dark，y≈-51..-15）gmcs 的洞穴空间比官方小：
区块 (107,87) 官方 air 58,792 / deepslate 6,867 / sculk 479，gmcs
air 52,079 / deepslate 14,544 / sculk 0。相邻区块 (99,78) 的方块统计几乎
一致（air 51,852 vs 51,884，deepslate 13,808 vs 13,803）。**尚未定位原因**，
已知/可疑方向（均未验证）：深暗之域的密度或雕刻差异、`sculk_patch` 地物
覆盖范围、以及官方参考世界在同一 forceload 批量生成时的区块完成度。本批
没有针对这一点做代码修改。

### 6.2 参考世界生成的注意点

`scripts/gen-reference-world.sh` 的 forceload 到 `save-all flush` 之间要留足
时间；另外 1.21.2+ 的 `pause-when-empty-seconds`（默认 60）会让空服务器
暂停。本批对比时分别用 45 s / 90 s / 240 s settle 各生成过一份参考世界，
三份的残差量级一致（529k–532k），因此 §6.1 的差异不是“保存时区块没生成完”
造成的；但后续对比仍建议显式设置 `pause-when-empty-seconds=0` 并保留
`save-all flush` 日志。

## 7. 2026-12-13 群系过滤器与含水层 bestSurface 修正（已修复）

两项由“只读残差审计 + 反编译对照”定位的确定性缺陷，修复后 16×16 窗口
（区块 0..15 × 0..15，官方 1.21.11 参考世界，种子 4321，结构开启）残差
**175,963 → 113,967**（0.699% → 0.453%）。

### 7.1 BiomeFilter 实际未生效（已修复）

`parseFeatureRegistry` 把 `placed_feature.feature`（**configured_feature 名**，
如 `minecraft:moss_patch`）存进 `placedFeature.feature`，而
`featureBiomes` 是以 **placed_feature 名**（如 `minecraft:lush_caves_vegetation`）
为键构建的；`applyFeatures` 的 `minecraft:biome` 修饰器用 `placed.feature`
查表 → 258 个 placed 中有 112 个名字不同 → 查不到群系集合 → 旧代码
`len(allowed)==0 → 放行`，过滤器被静默跳过。

后果：`lush_caves_vegetation`（苔藓/矮草 patch）等群系专属地物泄漏到
海洋/平原。证据：坐标 `(226,-41,87)` 官方 `deepslate`、gmcs `moss_block`，
该处群系为 `deep_lukewarm_ocean`；只跑 `lush_caves_vegetation` 时仍生成
moss。窗口内 `deepslate → moss_block` 15,020、`air → short_grass` 2,779
（修复后分别降到 0 与 0，见 §7.3 统计）。

修复：

- `placedFeature` 新增 `name`（placed 注册名），`minecraft:biome` 修饰器按它
  查 `featureBiomes`；
- 判定改用 `BiomeSource.FuzzyBiomeAt`（原版 `BiomeFilter` 走
  `BiomeManager.getBiome` 的模糊群系），不再用原始 quart 网格群系。

### 7.2 含水层 bestSurface 最小值条件（已修复）

反编译 `NoiseBasedAquifer`（`euc$c.b(int,int,int)`）确认：
`i = Math.min(i, n)` 位于 `if (aboveTop || center)` **之外**，13 个采样点
无条件参与 `bestSurface` 最小值。gmcs `aquifer.go` 把它写在 if 内，只统计
“高于液面或中心点”的采样 → `bestSurface` 偏大 → `depth = bestSurface+8-y`
偏大 → 液面/洪水噪声整体偏移，表现为地下含水层的水缺失或被压实为固体。

证据：列 `(116,215)` 官方 y=20..23 全为 water，gmcs y=20..22 为 air、
y=23 为 stone（密度 -0.00127 被压力判成固体）；`-features=false
-carvers=false -structures=false` 复测差异原样存在，说明与地物/雕刻无关。
窗口内 `water → air` 17,051、`water → stone` 2,483（修复后 `water → air`
4,195，`water → stone` 已不在 top 列表）。

### 7.3 修复后残差构成（16×16 窗口，113,967）

```text
5,582  stone -> coal_ore            （反向 5,343）
4,195  water -> air                 （反向 32）
4,091  cave_air -> deepslate        （反向 0）
2,970  deepslate -> deepslate_gold_ore（反向 2,966）
2,750  smooth_basalt -> deepslate   （反向 0，晶洞）
2,677  deepslate -> tuff_bricks     （试炼密室结构缺失）
2,321  water -> kelp_plant          （反向 1,797）
2,096  calcite -> deepslate         （晶洞）
2,080  diorite -> granite           （反向 1,110，岩石团随机流）
1,980  water -> tall_seagrass       （反向 1,815）
```

分类：

- **矿石/岩石团双向漂移**（coal/gold/diorite/granite 等合计约 25k）：位置
  漂移而非数量差异，与区域地物调度顺序相关（见 §2.3、§5）；
- **晶洞**：gmcs 在 16×16 窗口生成 6 座晶洞（amethyst 1,390），官方约 14 座
  （`smooth_basalt` 差 2,750、`calcite` 差 2,096，反向均为 0）→ 位置与数量
  都有偏差，尚未定位；
- **`cave_air -> deepslate` 4,091**：gmcs 雕刻出的洞穴体积偏小（反向 0）；
- **试炼密室（trial chambers）**：本节数字来自旧快照；当时 gmcs 尚未实现
  该结构。2026-12-14 后已接入 trial_chambers jigsaw、模板池别名、
  `tuff_bricks`/战利品/方块实体路径，旧“未实现”结论已过期；最新隔离残差
  见 `docs/TODO.md` §P1-2 与 `docs/STRUCTURE_MATRIX.md`。
- **海草/海带**：双向约 2k，仍是位置漂移。

本批未修改地物顺序与晶洞；试炼密室已在后续批次接入，但本节仍是历史 128×128 快照数字。

## 9. 2026-12-14 晶洞与滴水石地物精确对齐

两处均按反编译源码重写并改为通过 3×3 `featureWorld`（WorldGenRegion）
读写邻区地形与记录越界写入；原先的实现在中心区块外返回空气，会误判
采样点并丢弃整座晶洞，越界部分也不会合并到邻区块。

### 9.1 晶洞（GeodeFeature `eyd`）

- `internal/world/vanilla/geode.go` 的晶洞主体算法、随机流和层阈值保持
  不变，新增 `placeGeodeExactInWorld`，地物执行路径传入 `featureWorld`；
  去掉对越界坐标提前 `continue`（否则跳过随机数消费并丢弃跨区块部分）。
- 回归测试：`TestF35FeatGeodeUsesRegionWorld`（区块 `(1,0)` 晶洞不再被
  丢弃、`(6,1)` 合并邻区 `(6,0)` 越界写入）；`TestF43FeatGeodeOutOfWorldKeepsRandomStream`
  继续覆盖越界 y 随机流。

同一官方参考（种子 4321，区块 `0..7 × 0..7`，`structures=false`，其余
默认地物）：

| 指标 | 修复前 | 修复后 |
| --- | ---: | ---: |
| 总差异 | 15,758 / 6,291,456 | 14,085 / 6,291,456 |
| 晶洞相关方块差异（smooth_basalt/calcite/amethyst/芽） | 1,625 | 64 |

另用只执行 `amethyst_geode` 的 `-feature-filter ... -feature-exact` 对同一
窗口复测，晶洞相关方块差异从 **1,625 → 0 / 6,291,456**（全量 64 的残差
来自其他地物在晶洞区域的交互差异）。

### 9.2 滴水石（DripstoneClusterFeature `exq` / LargeDripstoneFeature `eyn` / PointedDripstoneFeature `eyt`）

- 新增 `internal/world/vanilla/dripstone_exact.go`，按反编译实现对拍：
  `Column.scan` 上下搜索支撑面、`DripstoneUtils` 的支撑面/圆嵌入判定、
  `getDripstoneHeight`、`buildBaseToTipColumn`/`growPointedDripstone`、
  `replaceBlocksWithDripstoneBlocks`、大滴水石的风偏移 `WindOffsetter`、
  滴水石簇的湿池/高度偏差/尖端合并，以及 pointed_dripstone 的概率扩散；
  配置里的 `FloatProvider` 补充 `clamped_normal` 语义（`nextGaussian` 后
  clamp）。
- 地物入口改用 world-aware 版本；旧的单区块 helper 仅保留测试兼容包装。
- 更新 `testdata/feature_family_golden.txt` 中 `dripstone_cluster/geode/
  large_dripstone` 摘要；更新旧测试中与反编译不符的假设
  （`growPointedDripstone` 对目标格直接写入；`floor_to_ceiling_search_range`
  默认 30，`Column.scan` 循环为 `1..range-1`）。

滴水石洞穴窗口（种子 4321，区块 `204..207 × 0..3`，`structures=false`，
官方参考经 10 s settle）：

```text
dripstone_block + pointed_dripstone 差异：98 / 1,572,864
  chunk (204..206, 0..3)：0
  chunk (207, 0..3)：98（窗口右边界，受邻区/参考调度影响）
全方块差异：8,156 / 1,572,864（0.52%，主要为矿石/岩石团相位差与参考 tick）
```

## 10. 2026-12-14 结构起点随机流与 Jigsaw 高度对齐

按反编译 `fhp`（JigsawStructure）、`fgs`（JigsawPlacement）、`eqg`
（ChunkGenerator.createStructures）与 `ffo$a`（GenerationContext）修正：

1. **结构集选择随机流种子**：原版 `ChunkGenerator.createStructures` 使用
   当前候选结构起点区块坐标 `setLargeFeatureSeed(worldSeed, originChunkX,
   originChunkZ)`，不是结构集网格 cell 坐标；gmcs `selectStartStructure`
   改为使用 `originX/originZ`。
2. **Jigsaw 单一 GenerationContext 随机流**：原版同一个随机流依次消耗
   `start_height`（uniform 时 `nextInt(hi-lo+1)`，absolute/above_bottom
   不消耗）、起点旋转 `nextInt(4)`、起点模板池 `nextInt(totalWeight)`、
   再进入 jigsaw 展开。gmcs 此前用 cell 坐标分叉选模板/旋转、再用
   `consumeCount(2)` 恢复布局流，模板和旋转都可能错位；现改为同一随机流
   按原版顺序消费。
3. **起点高度**：
   - `project_start_to_heightmap` 在起点片段旋转后包围盒中心采样高度图，
     再叠加 `start_height`；
   - JigsawPlacement 会用起点池元素的 `ground_level_delta`（single/legacy/
     list 均为 1）把片段最小角放在 `startPos.y - 1`：修复了
     ancient_city 与 trial_chambers 整体偏高 1 格；trail_ruins 的
     `project_start_to_heightmap + absolute -15` 也按原版公式落在地表下。
4. 更新单测中由旧近似推导出的期望值：
   `TestF30WorldgenAncientCityStartAnchor`（anchor y = startHeight - 1）、
   `TestF30WorldgenJigsawStartHeightProvider`（起点 origin y = 采样值 - 1）、
   `TestF33StructTrailRuinsProjectStartOffset`（heightmapTop + 1 + offset - 1）。

试炼密室 8×8 区块窗口（seed 4321，区块 `14..21 × 2..9`，
`structures=true`，完整地物/雕刻器）：

| 指标 | 修复前 | 修复后 |
| --- | ---: | ---: |
| 试炼密室类方块差异（tuff_bricks/polished_tuff/tuff/chiseled_tuff/trial_spawner/vault） | 42,999 / 6,291,456 | 33,365 / 6,291,456 |
| 全方块差异 | 100,588 / 6,291,456 | 88,566 / 6,291,456 |

试炼密室整体 Y 已从偏高 1 格对齐，但 jigsaw 片段展开顺序、旋转与模板
选择仍有残差（两万级方块），不是“结构已完全对齐”的声明。

## 11. 2026-12-14 跨区块地物顺序、矿石 discard、表面阈值与水下岩浆

本批针对 8×8 区块冻结参考（seed 4321，区块 0..7 × 0..7，唯一/少特征
隔离时同样使用冻结参考）修正：

1. **跨区块地物写回放顺序**：`/forceload add` 按 chunkX 外层、chunkZ 内层
   递增；gmcs 的 3×3 地物结果不再“中心先、邻区后”，改为按来源区块
   `(x,z)` 全局升序重放。冻结参考窗口总差异 **12,439 → 8,608**（−30.8%）；
   矿石/岩石团互换（如 granite↔andesite 962/724）大幅下降。
2. **OreFeature discard 语义**：按反编译 `exx.a(Function,is)` 修正为
   **六邻域空气**判定：`discard<=0` 直接允许；`discard>=1` 仅当六邻域
   都不是空气才允许；`0<discard<1` 仍无条件消耗一次 `nextFloat`，失败
   分支检查 `!isAdjacentToAir`。此前误用“方块自身是否为空气”，导致
   coalesced 矿石边缘永不丢弃。回归 `TestF35FeatOreTargetPlaceAllowed`、
   `TestF35FeatOreDiscardOnAirExposure` 已更新。
3. **SurfaceRelativeThresholdFilter**：使用高度图 first-available（顶端+1）
   与 `height + min/max` 比较；此前少加 1 导致 glow_lichen /
   underwater_magma 等筛选位置偏移。
4. **UnderwaterMagmaFeature**：按反编译 `ezl` 重写为 `Column.scan` 找水柱
   地板、以地板为中心 3D 立方体按 `BlockPos.betweenClosed` 顺序遍历、
   每个位置先消费 `nextFloat < probability`、再检查非空气/水且上方完整面
   与四向完整面，满足才替换为岩浆块；接入 `featureWorld`。冻结参考
   `water -> magma_block` 类差异消除（本窗口总差异 8,901→8,608）。

同一冻结窗口当前 top 残差仍是海草/海带（约 2.4k，涉及跨区块状态传播）、
tree dirt/叶落（sand→dirt 482）、矿石/岩石残余相位、glow_lichen/lake/
structure 等。目标 1500/all 在本批范围内未达到，且全量 256×256 尚未复测。

## 12. 2026-12-15 圆盘、矿石高度门槛、湖泊、多面生长与海带语义对齐

以官方 1.21.11 参考（种子 4321，8×8 区块 `0..7 × 0..7`，`structures=false`，
其余默认地物/雕刻器）对拍，并叠加隔离单地物参考（数据包保留目标 placed
feature，其余覆盖为唯一 `configured_feature` no-op，避免 `PlacedFeature`
值相等导致 `FeatureSorter` 折叠）。总残差 **9,305 → 6,520**。

1. **DiskFeature（`disk_sand/disk_gravel/disk_clay`）**：
   - 改用 3×3 `featureWorld` 读写；旧实现只读写源区块，跨区块圆盘边缘丢失；
   - 移除“命中后遇到非 target 就 break”的错误逻辑；原版 `placeColumn` 只
     重置连续命中标记，下方再次命中 target 仍会替换；
   - 隔离 `disk_sand` 残差 **498 → 0**。
2. **OreFeature 高度门槛 off-by-one**：
   - 原版 `Heightmap.getFirstAvailable` 返回最高方块 `y+1`，`minY > height`
     才跳过，等价于内部 `oceanHeights`（最高方块 y）的 `minY - 1` 门槛；
   - 旧实现用 `minY` 直接比较，多跳过的放置会少消费 `size` 次 `nextDouble`，
     同一区块后续所有矿石 blob 随机流整体错位；
   - 隔离 `ore_gravel` 残差 **779 → 0**；全量窗口矿石/岩石团互换显著下降。
3. **LakeFeature（`lake_lava_surface/underground`）**：
   - 改用 3×3 `featureWorld`，越界外壳也参与液体/实心校验；移除原版没有的
     “逐列最低流体层必须实心支撑”额外整湖拒绝逻辑；shape 全层检查
     `features_cannot_replace`；barrier 采样后跳过空气状态；
   - 隔离湖泊残差 **514 → 280**（剩余主要为跨区块其它地物写入可见性）。
4. **MultifaceGrowthFeature（`glow_lichen` 等）**：
   - 按反编译 `eyp/fah/efa/eey` 重写：允许空气/水方块并写 waterlogged；
     方向列表按 `up/down/north/east/south/west` 配置顺序构造并 Fisher-Yates
     洗牌；修正原版 `MutableBlockPos.a(pos, dir)` 为重置到 `pos+dir`（不是
     累加 20 格搜索）；成功放置后按 `chance_of_spreading` 消耗 `nextFloat`，
     洗牌全部 6 方向并按 3 种几何模式扩散一个相邻面；
   - 隔离 `glow_lichen` 残差 **452 → 0**；全量窗口该地物差异基本消除。
5. **KelpFeature（`kelp_cold/kelp_warm`）**：
   - 改用 `OCEAN_FLOOR` 重算 y、3×3 `featureWorld` 读写、`KELP_PLANT`
     canSurvive（下方非岩浆且为海带/完整支撑面）、高度与 age 随机流对齐；
   - 隔离海带（仅 kelp_cold/warm）残差 **6 → 3**；全量窗口海带仍主要受
     跨区块地物写入顺序影响。
6. **SeagrassFeature**：改为严格 `water` 方块判定（非流体标签/气泡柱），
   海草只检查上方水方块，高海草检查下方完整坚固面且排除岩浆块；测试更新。

测试：`go test ./internal/world/vanilla -count=1` 通过；更新
`feature_family_golden.txt` 中 `lake` 与 `multiface_growth` 摘要（`lake`
金标准地形改为区块内闭合 16×16 石壳，`multiface_growth` 反映新的扩散面）。

当前 8×8 窗口剩余残差主要为跨区块地物写入可见性（seagrass/kelp 双向互换、
矿石/岩石团相位、少量湖泊外壳），以及官方参考世界 tick 产生的
`bubble_column` / 流体差异；本轮未改区域级执行架构，不能宣称全量对齐。

## 13. 2026-12-15 顺序精炼（更早邻区写入可见）、怪物房/泉水世界视图

上一批已把单地物算法基本对齐，但 8×8 窗口剩余差异中约 80% 集中在区块边界
0..3 格：根因是 gmcs 每个区块只基于纯基础地形执行地物，忽略了顺序生成时
更早邻区已经写入本 3×3 的地物结果。海草/海带/矿石等的随机流又会在“当前格
是否为水/目标方块”处提前返回，导致一次判定差异放大为整片后续 placement
随机流错位；岩石/矿石团、湖泊外壳同样受邻区写入影响。

1. **顺序 refined 结果**（`feature_region.go` / `featureWorld.prior`）：
   - 保留每个区块的独立结果 R0；另按 chunkX 外层、chunkZ 内层语义定义
     R1(X)：用基础地形副本 + 更早 4 个邻区（`(-1,-1),(-1,0),(-1,1),(0,-1)`）
     的 R0 写入作为只读 overlay 重跑 X 的地物；R1 只依赖固定更早邻区的 R0，
     与调用顺序/并发无关，按 featureResultEntry 缓存并支持并发 singleflight；
   - 3×3 合并时全部使用 R1 结果，按 (x,z) 升序重放；中心区块先从 plain
     基础快照恢复后再重放，避免 prepared/R0 残留写入；
   - R1 依赖使基础地形预取扩展到中心 7×7，避免地物执行期间按需串行生成；
   - `*_WG` 高度图在官方 `ChunkStatus` 中 surface 后不再更新，`treeViewHeightmap`
     对 `OCEAN_FLOOR_WG` / `WORLD_SURFACE_WG` 改用 featureWorld 冻结高度数组，
     不再逐格扫描 384 层（也避免受地物写入影响）。
2. **MonsterRoomFeature**：改为 3×3 `featureWorld` 读取支撑/开口并写入房间
   方块与 cave_air，修复跨区块房间被裁切（8×8 窗口约 −305）。
3. **SpringFeature**：改为 3×3 `featureWorld` 读取上方/下方/五邻域支撑与空洞
   计数并写入，修复跨区块泉水（8×8 窗口约 −253）。
4. **Ore 标签热路径**：新增 `registry.BlockNameInTag`，矿石目标判定直接按
   注册名查缓存标签集合，避免反复 Name→StateID→Name 转换。

同一 8×8 冻结参考（种子 4321，`0..7 × 0..7`）：

| 参考 | 初始（本任务） | 上一提交 | 本批 |
| --- | ---: | ---: | ---: |
| `structures=false` | 9,210 | 6,520 | **2,205** |
| `structures=true` | 9,305 | 6,981 | **2,466** |

剩余 `structures=false` 差异中约 877 为官方 worldgen 后 tick 产生的
`bubble_column` / 流体流动（非生成算法）；其余主要是需要更深层（>1 层）
邻区传播的海草/海带/矿石与少量湖泊（`r1` 使用更早邻区的 R0 而非 R1），
以及结构差异。

代价说明：R1 需要每个区块运行第二遍地物执行；本机同窗口 8×8 对比实测
约 `16.8s → 26.2s`（约 1.5×，含基础地形预取扩展）。没有改变方块结果
一致性相关的缓存/并发语义；后续若需降低开销，应按地物类别做增量重放或
分析特征执行热点，而不是删掉顺序可见性。

## 14. 2026-12-15 二层顺序精炼（R2）与诊断过滤增强

针对 R1 之后仍集中在区块边界的 seagrass/kelp/lake/monster_room/spring
残差，发现单层“更早邻区 R0”上下文不足以传播连续跨区块写入；新增 R2：

- `featureResultEntry` 缓存 `refined2`，定义 R2(X) 为以更早 4 个邻区的 **R1**
  写入作为 overlay 重跑 X 的地物；R1/R2 均只依赖固定更早邻区的更低层结果，
  与并发/调用顺序无关。
- 3×3 合并改用 R2 结果；并行精炼逻辑对 R1/R2 同样适用。
- `tools/vancmp -feature-filter` 的 `-feature-exact` 现在支持逗号分隔多个
  精确 placed_feature 名，便于隔离多特征交互（如 6 个 granite/diorite/
  andesite 大矿团）。

同一 8×8 冻结参考（种子 4321，`0..7 × 0..7`）：

| 参考 | 初始 | 上一提交（R1） | 本批（R2） |
| --- | ---: | ---: | ---: |
| `structures=false` | 9,210 | 2,205 | **1,575** |
| `structures=true` | 9,305 | 2,466 | **2,231** |

`structures=false` 剩余 1,575 中：
- 877 为官方参考 worldgen 后 tick 产物（`bubble_column` 509、`water→air`
  368 等流体流动），不属于生成算法差异；
- 约 315 为 8×8 窗口内相邻区块异步生成顺序与 gmcs 固定 `(x,z)` 顺序不一致
  导致的 rock-blob 覆盖差异（隔离 6 个 rock ore 特征对拍残差为 0；R2/R3
  不改变该部分，改动全局重放顺序为 z/x 反而使总数升到 2,316）；
- 约 280 集中在参考窗口边界 chunk (0,5) 的湖泊（官方邻区 x=-1 未执行地物，
  gmcs 深层精炼会生成其地物写入），以及少量海草/海带/怪物房残余。

代价说明：R2 使每区块多一遍地物执行；4×4 对比窗口实测约 `4.1s（旧）→
7.5s（R1）→ 9.0s（R2）`，8×8 窗口实测约 `8s → 11s → 19s`（机器负载波动
较大，只作相对参考）。已尝试在 R2 跳过矿石重算并复用 R1 写入，但会因后续
泉水/地物读取矿石方块状态产生 8~170 块新残差，且收益有限，未采用。

## 15. 2026-12-15 怪物房箱子 LootTableSeed 随机流

反编译 1.21.11 `MonsterRoomFeature`（`eyo`）确认：成功放置箱子后调用
`RandomizableContainer.setBlockEntityLootTable(..., random.nextLong())`
生成 `LootTableSeed`，且外层两次 attempt 循环仍继续，因此单个房间最多
两个箱子。旧实现省略该 `nextLong`，并只尝试一次箱位：

- 同一 `monster_room` placed feature 的后续 attempt 随机流错位，导致参考
  窗口中箱子位置偏移，以及邻居区块房间覆盖多出 5 格边界圆石；
- 改为放置箱子后消费 `random.nextLong()`，恢复外层 attempt 循环语义。

同一 8×8 冻结参考（种子 4321，`0..7 × 0..7`，`structures=false`）：
`1,575 → 1,573`（−2 个箱子差异；其余 5 个邻居区块重叠边界圆石仍属于
跨区块写入顺序残差）。新增回归测试固定种子下箱子位置，防止再次漏消费
随机数。

说明：为适配上游 PR #65 的驻留 `uint16` / `compactFeatureWrite` /
`map[biomeKey]uint16` 性能重构，R1/R2 顺序精炼已同步改为紧凑格式；重跑
同一参考残差保持 1,573，未改变方块结果一致性。

## 16. 2026-12-15 EnvironmentScanPlacement 起点检查顺序

反编译 1.21.11 `EnvironmentScanPlacement`（`fel`）确认其搜索循环为：

1. 先对 placement 起点检查 `allowed_search_condition`；
2. 每轮**先检查当前位置**是否满足 `target_condition`，命中即返回当前位置；
3. 未命中才沿 `direction_of_search` 移动一格，移动后只检查世界垂直
   高度范围与 `allowed_search_condition`；
4. 循环结束再检查一次当前位置。

旧实现把“移动”放在检查 target 之前，且循环内未复检 `allowed`，导致
placement 起点本身命中 target 时（典型为 `lake_lava_underground` 的
`height_range` 起点落在实心地下）结果整体下移一格。湖泊外壳校验对偏移
极敏感，因此会在 chunk (0,5) 等位置接受原版拒绝的湖泊候选，生成整片
多余的 cave_air/lava。

修复后：

- 隔离 `lake_lava_surface/lake_lava_underground` 对拍残差 `280 → 0`
  （仅剩 20 个参考世界 tick 产生的 `water→air`）；
- `structures=false` 8×8 冻结参考 `1,573 → 1,281`（−292，无新增差异）；
- `structures=true` 8×8 冻结参考 `2,231 → 1,937`（−294）；
- 额外生成含 1 圈 halo（chunk `-1..8`）的本地参考作诊断，残差
  `459 → 167`，证明 chunk (0,5) 的 276 块差异是真实算法差异而非参考
  窗口边界缺失。

新增 `TestEnvironmentScanChecksInitialPosition` 回归测试，覆盖起点即命中
target 时不得先移动。

## 17. 2026-12-15 4096×4096 大范围残差批量修复（第一阶段）

用户提供的 4096×4096 全量参考差分（`832ebac2` 时 45,016,122 块）暴露了
8×8 海洋窗口无法覆盖的大量内陆/洞穴/森林残差。本阶段按差分占比优先修复：

1. **EnvironmentScanPlacement 起点检查**：见 §16，修复地下湖泊导致的大片
   多余 cave_air/lava。
2. **RandomPatchFeature / FlowerFeature 的 `y_spread` 字段**：1.21.11 JSON
   使用 `y_spread`，旧解析器读取 `yz_spread`，导致所有 patch 的 y 偏移恒为 0；
   修复后隔离 patch_grass 对拍 2,708→0，局部窗口短草/高草/灌木差异基本清零。
3. **NoiseThresholdCountPlacement 噪声因子**：反编译 `fer` 确认固定除以
   `200.0`，旧实现误用 `80.0`。
4. **LargeDripstoneFeature**：
   - 半径上限 clamps 分支写反，高洞穴会产生 30+ 格半径巨柱；改为
     `clamp(interiorHeight*ratio, min, max)` 后单区块差异 12,015→511；
   - `continue block1` 语义修正为跳过当前 dx 的全部 dz 列；
   - 空气/水判定排除岩浆、WORLD_SURFACE 高度 +1、Mth.cos/sin 查表及 int 截断；
   - 隔离 `large_dripstone` 单区块残差归零。
5. **OreVeinifier 铁矿脉方块**：反编译 `eva` 确认铁矿脉固定生成
   `deepslate_iron_ore`（铁脉 y∈[-60,-8] 全在深板岩区），旧实现误写
   `iron_ore`；修复后局部区块差异 32→13。
6. **树木复叶**：
   - `placeTreeLeavesRow` 传入 shouldSkipLocation 的坐标改为绝对值（双格树干
     取距 2×2 最近的 abs/min），修复 BlobFoliage 三角随机跳过错误；
   - 置叶谓词改用 `#minecraft:replaceable_by_trees`，且跳过已有
     `persistent=false` 树叶（对应 `fbo.a`）；
   - CherryTrunkPlacer 的 UniformInt 无 type 解析（`branch_start_offset_from_top`），
     修复第二分支起点恒 0 且少消耗一次随机数；CherryFoliagePlacer 补齐
     y=-1/-2 行与 hanging leaves，修复 skip 的 y==-1 宽底孔洞判断。
   - 隔离 `trees_cherry` 残差 2,549→1,717，仍有部分树冠/树枝差异待查。

验证：`go build ./...`、目标测试（FeatureFamilyGolden 已更新 golden、
EnvironmentScan、MonsterRoom）通过；D 盘 4096 参考在收尾时断开，尚未重跑
完整 4096×4096 统计。已知局部窗口 r.6.0（chunks 200..207,0..7）在本地
生成 full 参考下 20,517→17,095，其中仍含 trial_chambers/sculk/dripstone
cluster/cherry 等大量待处理差异。

说明：本阶段发现的 27/4 区块 `grass_block→dirt` 经对照确认是参考世界生成后
草方块随机 tick 扩散/雕刻器暴露表层造成的 tick 产物，不是地表生成顺序错误
（交换 carve/surface 顺序会引入 461 个反例）。

## 18. 2026-12-16 下界蝙蝠/玄武岩柱/萤石与植被支撑修正

按反编译 1.21.11 源码复核下界地物实现，修正以下明确偏差：

1. **BasaltColumnsFeature（`exa`）配置字段误用**：`ezv` 的 JSON 字段
   `reach`/`height` 与内部 getter 命名相反；此前把 `reach` 当柱高、`height`
   当搜索半径，导致柱高与聚簇半径均错误。改为用 JSON `height` 采样高度与
   半径、用 JSON `reach` 采样每根柱体周围搜索范围。
2. **BasaltPillarFeature（`exb`）支撑方向**：从天花板向下生长，起点上方
   必须非空气；旧实现误判下方支撑。
3. **GlowstoneFeature（`eye`）支撑方向**：起点上方必须是下界岩/玄武岩/
   黑石，萤石团向下生长；旧实现误用下方支撑导致几乎不生成萤石。
4. **CountOnEveryLayerPlacement（`fej`）空层谓词**：官方空层为空气/水/岩浆，
   岩浆块不是空层；旧实现把岩浆块当空层并漏掉水。
5. **SimpleBlock 下界植被支撑**：`crimson_roots`/`warped_roots`/
   `nether_sprouts` 补上 `RootsBlock`/`NetherSproutsBlock` 的菌岩/灵魂土/
   dirt 类支撑判断，修复 `patch_crimson_roots` 悬空/错落。

验证（seed 4321，官方参考世界）：

- `netherfresh` 8×8（结构保留在官方参考，gmcs `structures=false`）：
  `196,745 → 176,754 / 2,097,152`（−10.2%）；
- 新生成的无结构完整特征参考 `ref_fullclean` 8×8：
  `113,958 / 2,097,152`（5.43%），且全部差异位于区块边界 9 格内，
  区块内部 `>9` 格差异为 **0**；残差来自异步区块生成时跨区块地物写入
  可见顺序（与 §14 已知的 rock-blob 边界残差同类），不是单区块地物算法；
- 隔离参考：玄武岩柱 2×2 差异 0（修复前 21,229/131,072）、
  萤石整块对比 0、`crimson_roots` 整块对比 0、绯红/诡异森林 4×4
  仅剩边界顺序残差（内部 0）。

新增回归测试：`TestCountOnEveryLayerTreatsLavaAsEmpty`（岩浆块非空层）、
`TestGlowstoneRequiresCeilingSupport`、`TestSimpleNetherPlantsNeedSupport`；
更新 `feature_family_golden.txt` 中 basalt_columns/basalt_pillar/glowstone_blob。

## 19. 2026-12-16 村庄 FeaturePool 随机流与地形投影修复

CI 暴露的 `TestVillageFeaturePoolExecutesVanillaFeatures` 与
`TestBlobFoliageSkipsOnlyPositiveCorner` 修复：

1. **数据驱动结构注册表顺序**：`structureRegistryOrder` 改为官方数据驱动
   STRUCTURE 注册表的 ResourceLocation 字典序。官方 `applyBiomeDecoration`
   按注册表迭代顺序（字典序）为同一 generation step 内结构分配 feature index；
   旧代码使用代码注册顺序，村庄 `village_plains` 的 feature index 从 14 应为
   22，导致 `structureRandom` 偏移，村庄 FeaturePool 的树/花草/干草随机流
   与官方不一致。
2. **`noise_threshold_provider` 状态提供器**：补齐解析与采样：按 NormalNoise
   值分支，低值/高值状态列表均匀抽取并保持官方随机数消费（高值分支先消费
   `nextFloat`，命中再 `nextInt`），修复 `flower_plain` 等村庄 FeaturePool
   花草不生成及后续随机流错位。
3. **恢复 `terrain_matching` 结构模板地形投影**：恢复 `baseHeights`
   （NOISE 阶段 WORLD_SURFACE_WG 高度快照）与按模板局部 y 的列投影，并恢复
   `BlockIgnoreProcessor(air)` 跳过模板空气方块；村庄道路/房屋重新贴合地形，
   区块 (-136,73) 对照差异 199→约 0（仅剩极少随机/地形交互）。
4. **测试基准修正**：`TestBlobFoliageSkipsOnlyPositiveCorner` 恢复符合官方
   `FoliagePlacer` 先取绝对值的语义（四个角点等价参与随机跳过）。

验证：`go test ./internal/world/vanilla -count=1`、
`go test ./internal/world -count=1`、`go vet ./internal/world/vanilla` 通过。

## 20. 2026-12-16 下界要塞 NetherFortressPieces 精确移植

按 1.21.11 反编译 `NetherFortressPieces`（`fhu`）与
`NetherFortressStructure`（`fhv`）替换原有轻量程序化下界要塞：

- 起点改为 chunk 内 `(minX+2, 64, minZ+2)`，随机流使用
  `setLargeFeatureSeed(seed, originX, originZ)`；全部 14 种 piece
  （BridgeStraight/BridgeCrossing/RoomCrossing/StairsRoom/MonsterThrone/
  CastleEntrance/SmallCorridor/Turn/Crossing/Stairs/TBalcony/StalkRoom/
  BridgeEndFiller/StartPiece）的子节点连接、PieceWeight 选择/计数/行限制/
  碰撞检查/深度上限 30 与 `moveInsideHeights(random, 48, 70)` 均已对齐。
- 每片段 postProcess 按局部坐标与方向映射裁剪到当前区块，实现
  `generateBox`、空气挖空、`fillDown` 地基、箱子/NETHER_BRICK_FENCE/
  NETHER_BRICK_STAIRS/灵魂沙/下界疣/岩浆/刷怪笼等全部方块。
- fortress 专用片段以 `fortressPieceData` 持久化到 `structureStartStore`，
  区块放置时按当前区块执行 postProcess；专用生成器片段不再预展开大数组。

验证（seed 4321，`netherfresh` 8×8 官方参考，features=true）：

- `structures=false`：176,754 / 2,097,152
- 新精确要塞 `structures=true`：**123,839 / 2,097,152**（较旧轻量要塞
  `structures=true` 的 176,909 降低 53,070，约 −30%）
- 无结构完整特征参考 `ref_fullclean` 8×8 仍为 113,958；剩余约 9.9k
  结构相关差异中，相当部分来自下界地物（玄武岩柱等）跨区块边界残差导致
  要塞地基 `fillDown` 提前/延后停止，以及下界化石仍为近似实现。

## 21. 2026-12-16 下界化石起点与 Beardifier 修复

按 1.21.11 反编译 `NetherFossilStructure`（`fhx`）与
`fhw.a` 精确实现下界化石起点：

- 随机流改为 `WorldgenRandom` 的 `setLargeFeatureSeed(seed, chunkX, chunkZ)`，
  先采样 chunk 内随机 `x/z`，再按结构 JSON `height`（uniform
  `absolute 32..below_top 2`）采样高度；补全 `VerticalAnchor.below_top`
  解析。
- 从采样高度向下扫描基础地形，命中第一个“上方为空气且下方为灵魂沙或
  坚固上表面”的列；随后按同一随机流选择 `fossil_1..14` 模板与旋转，
  `mirror` 固定为 `NONE`（不再随机镜像）。
- 化石 piece 的 `groundLevelDelta=0`，并传递 `terrain_adaptation=beard_thin`
  与 `projection=rigid`，使其参与密度阶段 `Beardifier`。
- 修复两个导致 Beardifier 结果丢失的路径：
  1. 邻域地物缓存返回的 prepared 区块会跳过 Beardifier；现在遇到结构
     beard 时退回复用并重新生成带 Beardifier 的基础地形。
  2. `applyRegionFeaturesOrdered` 重放邻域地物前会用 plain 基础快照覆盖
     区块；对带 Beardifier 的区块改为恢复 `beardedBase` 快照，避免把结构
     地形偏移抹掉。

验证（seed 4321，`netherfresh` 8×8 官方参考，features=true）：

- 残差 `123,841 → 123,375 / 4,194,304`（−466）。
- 结构相关灵魂沙/灵魂土差异显著收敛：`soul_soil → netherrack`
  `240 → 19`，`air → soul_sand` `229 → 28`，`air → soul_soil`
  `169 → 25`，`soul_sand → netherrack` `139 → 30`。
- 无结构参考 `ref_fullclean` 8×8 残差仍为 `113,958`。

## 22. 2026-12-16 下界化石随机顺序与模板旋转枢轴修正

进一步对照官方 4096×4096 参考时发现下界化石仍有系统性位置偏差：

1. **模板/旋转随机消费顺序**：官方 `fhw.a` 先执行
   `egm rotation = egm.a(random)`（`nextInt(4)`），再在构造片段时通过
   `bhs.a(FOSSILS, random)`（`nextInt(14)`）选择模板；旧实现顺序相反，
   导致同一化石的模板与旋转同时错位。
2. **模板旋转枢轴/包围盒偏移**：官方 `StructureTemplate.transform`
   绕片段起点 `pos` 枢轴旋转，90/180/270° 会产生负局部坐标；gmcs 的
   `transformTemplatePos` 将旋转后坐标平移到 `[0,size)` 包围盒，因此
   piece.origin 需要反向平移旋转后的包围盒最小值（如 clockwise90 时
   `originX -= sizeZ - 1`）。否则化石模板整体水平偏移 1~3 格，且其
   `beard_thin` 地形调整范围也随之错位，放大为大量灵魂沙/灵魂土/
   下界岩差异。

验证（seed 4321，soul_sand_valley 8×8 局部参考，chunks 88..95 × 0..7，
features=true, structures=true）：

- 该窗口残差 `2,378 → 72 / 4,194,304`；
- 7 个化石的 bone_block 集合已与官方逐块一致。

## 23. 2026-12-16 下界森林植被与垂泪藤修正

1. **NetherForestVegetationFeature（`eyq`）**：
   - 起点下方必须是 `#minecraft:nylium`（crimson/warped nylium），不能是
     灵魂土/dirt；
   - 循环次数为 `spread_width * spread_width`（旧实现误用
     `spread_width * spread_height`）；
   - 每个候选点先采样 state_provider，再要求目标位置为空气且支撑合法；
     旧实现缺少空气检查，会覆盖已有方块。
2. **WeepingVinesFeature（`ezq`）**：
   - 起点附着在天花板下方，支撑方向是**上方**的下界岩/下界疣块；
   - 先把起点替换为 `nether_wart_block`，200 次随机扩散也用
     `nether_wart_block` 填充（旧实现误放 `weeping_vines_plant`）；
   - 100 次下垂藤蔓采样先检查目标为空气，再检查上方支撑，保持随机数
     消费顺序。

验证（seed 4321，crimson 8×8 官方参考，features=true）：

- 该窗口残差 `1,963 → 1,639 / 4,194,304`（−324）；
- 局部 `ref_crimson`/`ref_warped` 对照中绯红根、诡异根、下界苗与垂泪藤
  相关差异同步下降。

## 24. 2026-12-16 下界蘑菇支撑判定修正

`MushroomBlock.canSurvive` 允许下方属于 `#minecraft:mushroom_grow_block`
（含 crimson/warped nylium、mycelium、podzol）或在亮度 <13 时下方
`isSolidRender`。下界无天光，下界岩、灵魂土/沙、玄武岩、黑石等实心方块
均可支撑蘑菇；旧实现只识别主世界泥土类方块，导致下界棕色/红色蘑菇几乎
全部缺失。

修正后 crimson 8×8 官方参考窗口残差由 `1,639 → 1,607 / 4,194,304`；
新增 `TestNetherMushroomsCanSurviveOnNetherSurface` 回归测试。

## 25. 2026-12-16 结构 RuleProcessor position_predicate 修复

数据包中 `minecraft:high_rampart`（下界堡垒遗迹高墙）的规则带有
`position_predicate: axis_aligned_linear_pos`（axis=y, min_dist=0,
max_dist=100, min_chance=0, max_chance=0.05），旧实现未解析该谓词，
把 `always_true -> air` 规则无概率地应用到模板所有方块，导致堡垒遗迹
高墙/顶部大片缺失。

现已实现：

- `encodedRule`/`processorRule` 解析 `position_predicate`，支持
  `always_true`、`axis_aligned_linear_pos`、`linear_pos`；
- 按原版 `RuleProcessor` 将结构首片段包围盒中心 x/z 与首片段 minY 作为
  锚点，在 worldPos 与锚点间计算距离并按 `nextFloat() <= chance` 命中；
- 将锚点从 `placeStructurePieces` 传入模板放置的 `applyTemplateRulesAt`。

验证（seed 4321，下界堡垒附近 8×8 官方参考窗口，features=true,
structures=true）：

- 窗口残差 `48,089 → 46,323 / 4,194,304`；
- 高墙 `polished_blackstone_bricks` 差异（约 1,600 块）基本消除；
- 新增 `TestBastionHighRampartPositionPredicate` 回归测试。

## 26. 2026-12-16 下界化石后处理 dried_ghast

按 `fhw$a` 的 postProcess 补全下界化石的 `dried_ghast` 装饰：

- 使用 `LegacyRandomSource(worldSeed).forkPositional().at(bboxCenter)`
  与 `Mth.getSeed(pos)` 异或派生位置随机源；
- 先消费 `nextFloat()`，`< 0.5` 时在化石包围盒的 x/z 范围内随机选列、
  y 取包围盒 minY，若位置为空气则放置 `dried_ghast`，并按 `nextInt(4)`
  旋转其 facing（默认 north 经 Rotation 旋转）。

验证（seed 4321，下界 8×8 结构-only 参考窗口，features=false,
structures=true）：

- 窗口残差 `29 → 28 / 4,194,304`，唯一剩余差异为 28 块岩浆（官方参考
  世界运行 10 秒后的流体 tick 产物，不是结构生成差异）；
- 下界化石 `dried_ghast` 与官方逐块一致。

## 27. 2026-12-16 现代 Jigsaw 模板 air 方块放置语义修正

原版 `SinglePoolElement` 的放置设置只安装
`BlockIgnoreProcessor(STRUCTURE_BLOCK)`，**不会忽略模板中的 air**：
模板 air 会实际写入世界，用于清空结构内部/周围空间；而
`LegacySinglePoolElement`、下界化石、废弃传送门等使用
`BlockIgnoreProcessor(AIR, STRUCTURE_BLOCK)` 才会忽略 air。旧实现对所有
模板一律跳过 air，导致堡垒遗迹等结构无法清除地形/重叠片段，产生大量
官方 air 对应 gmcs 地形方块的残差。

现已为 `structurePiece` 增加 `placeAir`（持久化到磁盘格式），由
`poolElementPlacesAir` 按池元素类型决定；`placeTemplateWithWorldProjectionAnchor`
只在 `placeAir=true` 时把模板 air 真正写入。

验证（seed 4321，下界堡垒附近 8×8 结构-only 官方参考，features=false,
structures=true）：

- 窗口残差 **`3,413 → 41 / 4,194,304`**；
- 3,097 块 `air -> netherrack` 与 257 块 `air -> crimson_nylium` 基本消除；
- 剩余约 40 块为堡垒片段重叠处 processor 随机差异。
- 新增 `TestSinglePoolElementPlacesTemplateAir` 回归测试。

## 28. 2026-12-16 Jigsaw 标记 final_state 先替换再执行元素处理规则

原版 `SinglePoolElement` 的放置设置顺序为：

1. `BlockIgnoreProcessor(STRUCTURE_BLOCK)`；
2. `JigsawReplacementProcessor`（`fix.b`）：把 jigsaw 方块替换为 NBT
   `final_state`（缺省 air；`structure_void` 则移除）；
3. 元素自身的 processor_list（如堡垒遗迹的 `high_wall` / `bastion_generic_degradation`）。

旧实现在替换 jigsaw 为 `final_state` 后直接跳过 `applyTemplateRulesAt`，
导致 jigsaw 标记处的 `polished_blackstone_bricks` 未经过 `high_wall` 规则，
在堡垒遗迹中留下约 40 块与官方不同的方块。

现已改为 jigsaw 替换后仍执行模板的 rule processor，并新增
`TestBastionJigsawFinalStateRunsProcessor` 回归测试。

验证（seed 4321，下界堡垒附近 8×8 结构-only 官方参考窗口）：

- 窗口残差 **`41 → 1 / 4,194,304`**；
- 唯一的 1 块为旧参考世界生成前地表规则/运行 tick 差异。

# 地物逐方块对拍记录（阶段 4c）

本文记录 `ore_tuff` 及 UNDERGROUND_ORES 单地物对拍使用的方法、命令与当前结果。

## 1. 参考世界数据包

参考世界必须让官方 `FeatureSorter` 看到的群系→地物表与 `tools/vancmp`
在 gmcs 侧过滤后的表完全一致，否则 feature index 不同，feature seed 也会不同。

数据包 `only_<feature>` 的构造规则：

- 覆盖 jar 内全部 `data/minecraft/worldgen/biome/*.json`；
- 每个群系的 11 个 `features` 阶段只保留目标 placed feature，其余阶段为空；
- `carvers` 设为 `[]`；
- 覆盖 `data/minecraft/worldgen/noise_settings/overworld.json`，设置
  `"ore_veins_enabled": false`；
- `pack.mcmeta` 使用 `pack_format: 81`（1.21.11 服务端只接受 81；
  写成 94 会被拒绝，导致所谓“隔离参考世界”实际仍运行原版全部数据）。

服务器启动参数/世界属性：

```properties
level-seed=4321
level-name=world
generate-structures=false
spawn-protection=0
spawn-chunk-radius=0
online-mode=false
sync-chunk-writes=true
max-tick-time=-1
enable-rcon=true
rcon.port=25575
rcon.password=refseed
```

启动后通过 RCON 生成区块并保存：

```text
forceload add -64 -64 63 63
save-all flush
stop
```

这覆盖区块 `(-4..3, -4..3)`。参考世界必须等区块 `Status=full` 后再比较；
`vancmp` 已过滤非 full 区块。

## 2. 对拍命令

`ore_tuff` 单地物（种子 4321，全部 4 个区域文件）：

```bash
go build -o /tmp/vancmp ./tools/vancmp

for region in r.-1.-1 r.-1.0 r.0.-1 r.0.0; do
  /tmp/vancmp \
    -mca /tmp/mcref/world-4321/world/region/$region.mca \
    -seed 4321 -limit 100 \
    -cx-min -4 -cx-max 3 -cz-min -4 -cz-max 3 \
    -carvers=false -ore-veins=false -structures=false \
    -feature-filter minecraft:ore_tuff -feature-exact \
    -only-block tuff
done
```

其他单个矿石把 `-feature-filter` / `-only-block` 换成对应值即可。注意必须使用
`-feature-exact`，否则 `ore_gold` 会同时匹配 `ore_gold_extra` / `ore_gold_lower`。

## 3. 已定位并修复的偏差来源

1. **地物随机源类型**：官方 `applyBiomeDecoration` 使用
   `new WorldgenRandom(new XoroshiroRandomSource(...))`，此前 gmcs 误用
   `LegacyRandomSource`。现在 `newFeatureWorldgenRandom` 使用 Xoroshiro 后端，
   雕刻器仍保留 LegacyRandomSource。
2. **decoration seed 的坐标**：官方传入的是 `SectionPos.origin()` 的方块坐标
   （`chunkX*16, chunkZ*16`），不是区块坐标。区块 `(0,0)` 两者相同，因此此前
   只有非零区块出现系统性偏差。
3. **placement 修饰器惰性顺序**：官方 `Stream.flatMap + forEach` 对每个最终位置
   走完整条修饰器链并立即放置；gmcs 此前先算完所有位置再放置，从第二个位置起
   随机流错位。现已改为逐位置递归执行。
4. **超出建造高度时的随机数消费**：官方即使最终位置 y 在世界外也会调用
   `Feature.place`；矿石会先消费 angle/y 随机数。gmcs 此前直接按 y 跳过，
   导致后续位置随机流错位。矿石现在不做该提前跳过。
5. **跨区块矿石写入**：官方 `OreFeature` 在 3×3 `WorldGenRegion` 内写入，
   中心区块的矿脉可延伸到相邻区块。gmcs 增加了 `featureWorld`，按需读取邻区块
   基础地形，并把越界写入记录到当前区块的地物结果缓存。
6. **`Mth.sin` 查表**：`OreFeature` 计算椭球中心半径使用的是
   `Mth.sin` 的 65536 项 float 查表，不是 `Math.sin`；已按字节码实现。

## 4. 当前结果

单地物、种子 4321、区块 `(-4..3, -4..3)`：

- `ore_tuff`：修复含水层 `bestSurface` 重复 +8 的缺陷后，种子 4321、
  区块 (-4..3, -4..3) 的 4 个区域文件均为 **0 残差**。此前 r.0.0 的
  136 个“官方 tuff / gmcs air”来自基础地形残差；基础地形现在逐方块一致。
  区块 `(0,0)` 的 tuff 快照回归测试仍为 0/997 差异。
- UNDERGROUND_ORES 其他单地物：`ore_coal_upper`、`ore_copper_large`、
  `ore_diamond`、`ore_diamond_buried`、`ore_diamond_medium`、`ore_emerald`、
  `ore_gold_extra`、`ore_gold_lower`、`ore_iron_upper`、`ore_lapis`、
  `ore_redstone`、`ore_redstone_lower`、`ore_andesite_upper`、
  `ore_diorite_upper`、`ore_granite_upper`、`ore_clay` 为 0。
- 修复基础地形后，`ore_iron_middle` 全区域残差从约 94 降到 79（区块
  (-2,2) 缺少 4 个、(-2,3) 多/少 26/23 个，集中在区块边界）。
- 仍有非零残差：`ore_andesite_lower` 27、`ore_coal_lower` 219、
  `ore_copper` 129、`ore_diamond_large` 76、`ore_diorite_lower` 27、
  `ore_dirt` 187、`ore_gold` 19、`ore_granite_lower` 27、`ore_gravel` 88、
  `ore_iron_middle` 94、`ore_iron_small` 97、`ore_lapis_buried` 31。
  这些残差集中在海洋/低地表或基础地形残差附近；`OreFeature.validColumn`
  使用 `OCEAN_FLOOR_WG` 高度，基础地形高度差会把它从 true 翻成 false，使
  该次放置只消费 3 个随机数而不是完整的椭球随机数，从而让同一地物后续位置
  整体错位。已用 `-base-mca` 过滤“该方块位置基础地形一致”后残差仍存在，
  说明它不是单个方块的目标匹配问题，而是 validColumn 高度门槛的放大效应。
  需等阶段 4a 基础地形残差进一步收敛后再判定这些矿石是否完全对齐。

## 5. 回归测试

`internal/world/vanilla/official_ore_test.go` 使用
`testdata/official_ore_tuff_4321_0_0.bin.gz`（官方参考世界区块 `(0,0)` 的
tuff 位图，997 个 tuff）做逐方块回归：

```bash
go test ./internal/world/vanilla -run TestOreTuffMatchesOfficialSnapshot -count=1
```

## 6. 基础地形对拍补充（2026-11-29）

用官方 1.21.11 服务端生成两类参考世界（数据包 `pack.mcmeta` 包含
`pack_format/min_format/max_format=81`）：

- 密度探针：`default_block=stone`、`default_fluid=air`、`sea_level=-65`、
  关闭含水层/矿脉、表面规则恒为石头；
- 空地物世界：群系 `features`/`carvers` 全空，关闭 ore veins。

结果（种子 4321，区块 `-4..3`）：

- `-density` 密度符号：**0 / 1,572,864**，密度函数图在整片区域内与官方一致；
- 空地物基础地形：`r.0.0` 共 3220 个方块差异，几乎全部是
  “官方 water/deepslate → gmcs air”，集中在负密度地下区域；
- 因此残差不在密度，而在含水层/表面系统。对照 `euc$c` 字节码发现
  `preliminarySurfaceLevelRange` 的末端应使用 `(J+M)*16+9`，且
  `maxGridY = floorDiv(preliminary+12,12)+1`；已修正该两处 off-by-one。
  在种子 4321 上该修正没有改变 3220 的计数，说明剩余差异主要来自含水层
  格状态/压力的具体取值，而不是 maxGridY 门槛。
- 下一步需要给官方 `NoiseBasedAquifer.computeSubstance` 做逐坐标 oracle
  （或导出含水层状态快照），再定位格状态或压力差异。


## 7. 阶段 5 验证（2026-12-03）

使用官方 1.21.11 服务端无界面生成参考区块（未启动游戏客户端）：

- 纯地形：数据包清空全部群系 `features`/`carvers`，关闭 ore veins，
  `generate-structures=false`。种子 4321，区块 `(-4..3,-4..3)` 四个区域
  文件逐方块对比 **0 / 6,291,456**，与 `refbase` 一致。
- 仅 cave：同一数据包只保留 `carvers: ["minecraft:cave"]`。区块 (0,0)
  为 0 / 98,304，64 个区块合计 **0 / 6,291,456**。关键修复是
  `CaveWorldCarver.shouldSkip` 的地板方向（官方 `ny <= floorLevel`
  跳过）以及隧道分支按 Java 参数求值顺序先 `nextLong` 再 `nextFloat`、
  分支厚度不乘父厚度。
- cave + cave_extra_underground：对刚生成、未经过服务器 tick 的官方区块，
  区块 (0,0) 为 0 / 98,304，64 个区块合计 **0 / 6,291,456**。
  此前记录的 102 个 water→air 差异来自官方 forceload 后约 45 秒内执行的
  流体 tick，不是生成器差异。`configured_carver /
  minecraft:cave_extra_underground` 的 `type` 实际是 `minecraft:cave`，
  不是独立的 `cave_extra_underground` 类。
结论：基础地形（密度+含水层+表面规则）和 cave-only 在本次 64 区块范围
已逐方块一致；cave+extra 的生成阶段也为 0 差异，ticked 参考中的 102 个
water/air 边界属于服务器流体更新。结构 Beardifier 已接入但尚缺官方结构
参考逐方块验证。

Beardifier 纯计算核心已复刻并通过单元测试；`ChunkSampler` 已可在密度
阶段叠加偏移，结构生成路径也会在结构片段算出后重新生成一次基础地形。
但 `ground_level_delta` 暂按 0、结构片段子盒尚未完整展开，且尚未取得
官方结构参考世界做逐方块验证，因此不能宣称结构与原版完全一致。


## 8. 结构参考验证（2026-12-04，未完成）

使用官方 1.21.11 服务端无界面生成村庄参考：

- 种子 4321；`/locate structure minecraft:village_plains` 得到
  `[-2176, ~, 1168]`；数据包清空 `features`/`carvers`，只保留结构；
- 官方区块 `(-136,73)` 可见 oak_planks、dirt_path、bell、oak_fence 等村庄方块；
- gmcs 同一区块生成 oak_planks 等部分方块，但缺少 bell，整体结构残差
  `12,908 / 1,572,864`（16 区块，基础地形 0 差异）；
- 修正结构 GenerationContext 随机流（`WorldgenRandom.setLargeFeatureSeed(
  worldSeed, chunkX, chunkZ)`，不再把结构集 salt/坐标哈希重复混入），并按
  原版 ChunkGenerator 在群系不匹配时从结构集候选中移除后重试；村庄已能
  生成，bell 仍因起点模板/连接布局未对齐而缺失；当前同一参考残差约
  `12,671 / 1,572,864`（结构地形适配与连接展开仍为近似）；
- 发现 `structurePiece.terrainAdaptation` 来自 JSON 的未限定值
  `"beard_thin"`，而旧比较使用 `"minecraft:beard_thin"`，导致结构地形
  适配实际未启用。尝试统一限定值并接入 Beardifier 后，村庄参考残差反而
  升到 `21,317 / 1,572,864`；说明当前结构片段包围盒、ground_level_delta
  或模板放置仍不完整，因此没有保留这次启用改动。

结论：结构 Beardifier 尚未达到可开关的官方对齐状态；cave-only 与基础地形
仍保持已验证的 0 差异。


## 9. 树木参考验证（2026-12-04，未完成）

早期用“只保留 `*tree*` 群系地物”的数据包做参考，会把其他群系地物从
群系特征数组中删除，从而改变 `FeatureSorter` 的 `sources`/feature index，
使树木位置整体偏移；该结果 `17,674 / 1,572,864` 已作废，不能用于判断
gmcs 的树木随机流。

改用官方**完整地物**的无界面世界（种子 4321，only-block 只统计 log/leaves）：

- 4×4 森林区块树方块残差 **4,399 / 1,572,864**（过滤工具保留完整 feature index，region features=true）；
- 单区块 `(7,36)`：389 个差异；`(7,37)`：697 个差异（region features=true）；
- 当前 4 区块树方块残差已从 **2,327** 降至 **1,673 / 393,216**（Blob 角点
  不再消耗随机数；rarity_filter 改为 nextFloat）；仍未归零。
- 关键修复：
  1. `FeatureSorter.sources` 只使用当前维度 `BiomeSource.possibleBiomes()`，
     不能混入下界/末地群系（`buildFeatureOrderFor`）；
  2. 实现原版 `BiomeFilter` placement modifier，邻区丛林/河流的树木不会被
     错误放到森林中心；
  3. `OCEAN_FLOOR` 高度图使用 `BlockStateBase.blocksMotion()`（官方
     1.21.11 `euq$a`/`euq.c=eog$a::d`）：树叶计入，花草/流体不计入；
  4. `BlobFoliagePlacer` 的树冠半径从顶部向下递增（旧实现方向相反，树冠
     只有一两层）；修正后单区块树叶数量已接近官方；
  5. `PlaceOnGroundDecorator` 按原版最低树干层包围盒/height 采样，并只把
     当前树的 log 作为装饰器上下文；
- 追查 `PlaceOnGroundDecorator` 时发现：旧实现允许落叶/花草作为
  `target.above()` 的承托面，导致 `leaf_litter` 覆盖树叶；按官方
  `BlockStateBase.isSolidRender()` 要求修正后，4 区块树方块残差为
  **2,244 / 393,216**（此前 1,673 是落叶覆盖树叶造成的偶然低值）。
- 仍存在树冠几何/随机流差异，复杂树木仍未完全对齐。

该结果说明复杂树木仍未与官方逐方块对齐；不能把 `trees_*` 标记为完成。


## 10. 远区基础地形验证（2026-12-04）

使用官方 1.21.11 服务端、数据包清空 `features`/`carvers`、关闭
`ore_veins`，种子 4321，在区块 `(100..103,100..103)` 生成参考世界。

`tools/vancmp -features=false -carvers=false -structures=false` 结果：

- 内部区块 `(101..102,101..103)` 等：**0 差异**；
- forceload 边界区块 `(100,100)`、`(100,101)`、`(100,103)` 等：合计
  `1,239 / 1,572,864`，主要表现为 stone/water → air；这些区块位于
  forceload 边缘，暂按“边界未完全生成/参考边界状态”记录，未归因于
  密度函数或含水层。

结论：基础地形不只在区块 (0,0) 附近一致；远区内部已验证为 0，但全图
仍不能宣称 0 残差，需单独处理 forceload 边界。

## FancyFoliagePlacer 角点修正（2026-12-05）

原版 `FancyFoliagePlacer` 的 `shouldSkipLocation` 先对 `dx+0.5` 做
`Mth.floor` 再平方；gmcs 直接使用浮点半格坐标，导致 `radius=2` 时
`(dx,dz)=(1,1)` 被误判为超出半径，fancy oak 树冠少放对角方块。

修复：`internal/world/vanilla/trees_exact.go` 改为 `math.Floor(dx+0.5)`，
新增 `TestFancyFoliageRoundedCorners`。森林参考残差需要重新生成后复跑，
当前不宣称树木已完成。

## Jigsaw mirror 随机数修正（2026-12-05）

原版 `JigsawPlacement` 的片段只有 `Rotation`，没有 mirror；gmcs 在起点的
`makePiece` 与子片段连接处额外调用 `nextBoolean()` 并镜像模板，导致村庄/
要塞的随机流和片段布局偏位。已移除这两处 mirror，并新增
`TestJigsawStartsDoNotMirror`。村庄 bell 偏移与逐方块残差仍需重新参考对拍，
当前不宣称 WG-03/04 完成。

## 11. 2026-12-05 森林参考复跑与 FancyTrunkPlacer 挂点

### 11.1 可复现参考世界

新增 `scripts/gen-reference-world.sh`：从官方 1.21.11 服务端 zip 解压、写入
`server.properties`、通过控制台 FIFO 执行 `forceload add`、`save-all flush`
和 `stop`，生成 Anvil 参考世界。示例（森林窗口，种子 4321，区块 5..10 ×
35..39）：

```bash
scripts/gen-reference-world.sh \
    /path/to/mc-server-mojang-1.21.11.zip /tmp/mcref 4321 80 560 175 639
```

该参考世界保留完整地物/雕刻器，关闭结构（`GENERATE_STRUCTURES=true` 可保留）。

### 11.2 森林窗口残差

对区域文件 `r.0.1.mca` 的 4×4 窗口（区块 7..10 × 36..39）使用：

```bash
go build -o /tmp/vancmp ./tools/vancmp
/tmp/vancmp -mca /tmp/mcref/Mojang-1.21.11/world/region/r.0.1.mca \
  -seed 4321 -limit 100 -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 \
  -structures=false \
  -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'
```

结果：

| 版本 | log/leaves 残差 |
| --- | ---: |
| `FancyTrunkPlacer` 挂点修正前 | 11,927 / 1,572,864 |
| 挂点修正后 | 12,026 / 1,572,864 |

该窗口与历史记录的“森林 4×4 4,399 / 1,572,864”不是同一组数据包/坐标，
两个数字不能混用。逐区块差异显示官方与 gmcs 的树干位置在部分区块相差
1–2 格，且 gmcs 在部分位置少生成 2–3 棵树；这说明剩余差异主要来自
区域级 feature 合并顺序（gmcs 目前先独立执行 3×3 邻域再合并写入，官方在
同一个 WorldGenRegion 上按 step/feature index 顺序实时写入）以及树木成功
位置，而不是单纯树冠几何。

### 11.3 FancyTrunkPlacer 挂点修正（源码依据）

1.21.11 反编译的 `FancyTrunkPlacer` 中：

```java
int trunkHeight = height + 2;
int trunkTop = pos.getY() + Mth.floor((double)trunkHeight * 0.618);
int initialOffset = trunkHeight - 5;
list.add(new FoliageCoords(pos.above(initialOffset), trunkTop));
```

gmcs 此前把首个树冠挂点写成 `pos.above(trunkTop)`，导致 fancy oak 主树冠
整体上移 2–5 格。现已改为 `pos.above(trunkHeight - 5)`，branchBase 仍为
`trunkTop`；分支绘制循环也按原版只跳过 `branchBase == attachment.y` 的坐标。

### 11.4 `randomized_property` 数据竞争

`stateProvider.sample` 的 `randomized_property`（例如 leaf_litter 的
`segment_amount`）此前直接写共享配置 map，多个预生成 worker 会并发写同一
map。现复制 map 后再写，并新增
`TestStateProviderRandomizedPropertyDoesNotMutateSharedState`。该修复不改变
单线程下的随机数消耗顺序，但消除了 `-race` 数据竞争与跨会话属性串值。

### 11.5 结论

- fancy oak 挂点已按 1.21.11 源码修正，但该森林窗口总残差没有下降；
  不能宣称树木/森林已完成。
- 下一步应优先实现区域级 feature 执行（同一 WorldGenRegion 上按 step/index
  实时写入），再复跑本窗口；单棵树的树冠 golden 需要独立的 Java oracle。

## 12. 2026-12-11 差异复核

完整测量、FallenTree 修正与未收敛原因见
[VANILLA_DIFF.md](VANILLA_DIFF.md)。当前森林/丛林 4×4 参考
（seed 4321，区块 7..10 × 36..39，官方默认 features/carvers、
`-structures=false`）总残差 **21,505 / 1,572,864**，其中树木方块
**8,921**；仍未达到 ≤500 / 全量目标。残差主体已定位为区域级 feature
执行/合并顺序，而非单棵树冠几何。

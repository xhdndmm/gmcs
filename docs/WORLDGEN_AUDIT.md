# 世界生成审计（当前代码复跑）

本文件记录 2026-12-06 在当前 HEAD 上使用 `tools/vancmp` 的复跑结果。
命令统一使用 seed `4321`，参考世界位于 `C:\Users\ziyua\tmp-mcref\server`。
旧数字只作为历史对照，不再作为当前结论。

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
残差归因于比较器。当前只能确认残差局限在最外圈且内部为 0；仍需继续
区分官方后处理（流体 tick 等）与 gmcs 边界生成差异。

## 4. 森林 4×4 树残差

使用无结构参考 `reftreefull`（forceload `0..15 × 32..47`），窗口取
区块 `5..8 × 34..37`：

```bash
vancmp -mca reftreefull/region/r.0.1.mca -seed 4321 -limit 16 \
  -cx-min 5 -cx-max 8 -cz-min 34 -cz-max 37 -structures=false \
  -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'
```

当前结果：

```text
5,894 / 1,572,864
```

只隔离 `trees_birch_and_oak_leaf_litter`（区块 7,36）：

```text
355 / 98,304
```

树干坐标显示官方与 gmcs 的树原点/树型仍有差异；该特征包含
`random_selector`（默认橡木，另有倒木、桦木、fancy oak），当前差异主要
集中在树木成功位置与 selector 分支，而不是单纯树冠方块属性。

`reftreeforest` 参考含矿井（chunk 内可见 oak_planks/fence/cobweb），
与 `-structures=false` 的 gmcs 不可直接比较，因此不再作为森林树残差基准。

## 4.1 地物过滤修复

2026-12-06 修复了 `Router.NewSession` 未复制 `featureAllow` /
`featureIndexOffset` 的问题：区域地物由邻域会话执行，此前 `-feature-filter`
只过滤中心会话，邻域仍会把未过滤地物写回中心。修复后
`-feature-filter 'minecraft:trees_birch_and_oak_leaf_litter' -feature-exact=true`
可以真正只执行单个 placed_feature，为后续单地物参考提供了可靠入口。

## 5. 村庄 16 区块

参考：`refstruct` 的 `r.-5.2.mca`，区块 `-136..-133 × 73..76`。

```bash
vancmp -mca refstruct/region/r.-5.2.mca -seed 4321 -limit 100 \
  -cx-min -136 -cx-max -133 -cz-min 73 -cz-max 76 \
  -features=false -carvers=false -structures=true
```

当前结果：

```text
10,466 / 1,572,864
```

bell 已对齐官方坐标 `(-2172,73,1170)`；残差仍包含村庄建筑/道路与参考
世界地表装饰、结构模板细节的混合差异，尚未归零。

## 6. 结论

| 项目 | 状态 |
| --- | --- |
| 纯地形 8×8 | 0 |
| cave | 0 |
| cave + cave_extra | 0 |
| 远区内部区块 | 0 |
| 远区最外圈 | 1,239，需 halo 比较器 |
| 森林树 4×4（reftreefull） | 5,894 |
| 单地物 trees_birch_and_oak_leaf_litter | 355 / 98,304 |
| 村庄 16 区块 | 10,466 |

本轮只确认了纯地形/雕刻器与远区内部；森林、村庄和边界比较器仍未完成。

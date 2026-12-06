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

参考：`reftreeforest` 的 `r.0.1.mca`，区块 `7..10 × 36..39`。

```bash
vancmp -mca reftreeforest/region/r.0.1.mca -seed 4321 -limit 100 \
  -cx-min 7 -cx-max 10 -cz-min 36 -cz-max 39 -structures=false \
  -only-block 'minecraft:oak_log,minecraft:oak_leaves,minecraft:birch_log,minecraft:birch_leaves'
```

当前结果：

```text
13,339 / 1,572,864
```

树干坐标对比显示官方与 gmcs 的树原点整体相差 1–4 格，不是单纯的树冠
形状差异。剩余差异仍集中在树木成功位置与区域级 feature 执行顺序，尚未
收敛到 0。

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
| 森林树 4×4 | 13,339 |
| 村庄 16 区块 | 10,466 |

本轮只确认了纯地形/雕刻器与远区内部；森林、村庄和边界比较器仍未完成。

# 世界生成器完成性审计

> 基线：`3b743d8`。基于现有官方参考世界和 `tools/vancmp`。

## 总览

| 项目 | 当前状态 |
| --- | --- |
| 纯地形 64 区块 | `[~]` 历史记录为 0；需按最新代码复跑 |
| cave / cave_extra | `[~]` 历史记录为 0；按最新代码复跑 |
| 远区内部基础地形 | `[~]` 历史记录为 0 |
| 远区 forceload 边界 | `[~]` 历史残差 1,239 |
| 森林 4×4 树方块 | `[~]` 4,399 / 1,572,864 |
| 村庄 16 区块 | `[~]` 12,671 / 1,572,864 |
| 204 个 placed_feature | `[~]` 全部有运行时；几何未逐项对拍 |
| 34 个结构 | `[~]` 全部有路径；0 完整逐方块 |

实现位置：

```text
internal/world/vanilla/chunkgen.go
internal/world/vanilla/density.go
internal/world/vanilla/surfacesystem.go
internal/world/vanilla/carver.go
internal/world/vanilla/features*.go
internal/world/vanilla/structures*.go
internal/world/vanilla/biome.go
```

## 本轮参考抽查

### 森林参考

```text
参考：reftreefull
种子：4321
区块：(7,36)、(8,36)、(7,37)、(8,37)
残差：5,394 / 393,216
```

主要差异：

- `oak_leaves -> air`
- `air -> oak_leaves`
- `water -> air`
- `diorite -> andesite/granite`
- `deepslate -> lava`
- 矿石位置差异

### 村庄 bell

```text
参考：refstruct
种子：4321
区块：(-136,73)
only-block：minecraft:bell
残差：2 / 98,304
```

具体：

```text
官方 bell：(-2172, 73, 1170)
gmcs bell：(-2161, 74, 1182)
```

结论：bell 不是完全缺失，而是位置偏移；当前仍不能标记 WG-07 完成。

## 结构与地物

- 34/34 结构有生成路径
- 0/34 结构完成逐方块参考
- 204/204 placed_feature 有运行时
- 32 个 placed_feature 已知近似/待参考
- 树冠、跨区块合并顺序、结构 processor/Beardifier 仍未对齐

## 未完成的生成器部分

- fancy oak、树木放置位置、跨区块树冠合并
- 村庄 bell 位置、jigsaw、高度投影
- 森林/村庄/远区边界残差
- geode/iceberg/dripstone/sculk/root system/monster room/end spike
- 结构 Beardifier、processor、起点高度
- 下界/末地完整参考
- 128×128 区块参考：官方服务器 OOM，未完成
- 真实客户端区块边界/光照验证

## 结论

```text
基础地形/群系/地物运行时：已覆盖
森林/村庄/结构逐方块：未完成
世界生成器不能标记为全部完成
```

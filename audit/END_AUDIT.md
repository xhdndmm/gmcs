# 末地维度内容审计（1.21.11）

> 基线：`85debef` + 本批改动。末地已有完整可玩循环，但不把“有生成路径”
> 当成“逐方块/真实客户端完成”。

## 1. 范围

- **5 个末地群系**：`the_end`、`end_highlands`、`end_midlands`、
  `small_end_islands`、`end_barrens`。
- **主岛**：黑曜石柱、末地水晶、末影龙、出口传送门、龙蛋。
- **外岛**：末地噪声/密度地形、末地城（塔/桥/船）、折跃门、潜影贝。
- **内容**：末影人、潜影贝、龙息、紫颂植物/花、末地石、黑曜石、
  末地棒、末影箱、鞘翅、龙首、末地城战利品。
- **机制**：末地传送门、折跃门坐标、BossBar、龙死亡通关事件、重生/返回。

## 2. 状态表

| 类别 | 状态 | 说明 |
| --- | --- | --- |
| 末地地形/五群系 | `[~]` | 噪声/密度/表面/群系已接入；无官方逐方块参考 |
| 末地传送门 | `[x]` | 12 框架 + 末影之眼激活、进入平台、返回主世界 |
| 末地折跃门 | `[x]` 核心 | ExitPortal/exact NBT、目标列地形、虚空保底平台 |
| 末影龙 | `[~]` | 盘旋/俯冲/栖息/龙息/水晶治疗/BossBar；非完整路径点 AI |
| 末地水晶 | `[~]` | 放置/治疗光束目标/攻击爆炸；完整光束客户端表现未验收 |
| 末地城 | `[~]` | 官方模板 tower/bridge/ship 递归；逐方块/processor 未对拍 |
| 潜影贝 | `[~]` | 开壳射击/漂浮/受击传送；已加入 shulker_bullet 实体、追踪/命中/漂浮，完整碰撞视觉未验收 |
| 末影人 | `[~]` | 末地自然生成/传送/注视；完整 AI 仍简化 |
| 鞘翅 | `[~]` | 物品/末地城框架/滑翔基础；完整烟花/碰撞未完成 |
| 龙蛋 | `[x]` | 龙死亡生成、击打随机瞬移 |
| 紫颂植物 | `[~]` | chorus_plant 地物与方块；生长/破坏细节未逐项 |
| 出口平台 | `[~]` | 固定 (100,50,0) 5×5；与原版 feature 细节仍需对拍 |
| 真实客户端 | `[ ]` | 末地天空/雾、龙战、折跃门视觉未验证 |

## 3. 本批补齐

### 3.1 折跃门 ExitPortal/exact

折跃门方块实体持久化 `GatewayExit` 与 `GatewayExact`。传送时：

- `exact=true`：直接使用 ExitPortal 目标；
- `exact=false`：优先使用 ExitPortal X/Z，从目标列地形寻找站立高度；
- 无目标/虚空：构建保底黑曜石平台。

测试：`TestEndGatewayExactExitPortal`。

### 3.2 已有内容复核

- 末地城 `TestEndCityTemplatesExist`、`TestEndCityBaseAssembly`、
  `TestEndCityRecursiveAssembly`；
- 折跃门生成/方块实体 `TestDragonDefeatBuildsExitPortalEggAndGateways`；
- 龙蛋 `TestDragonEggTeleportsWhenHit`；
- 水晶/龙战相关测试在 `dragon_test.go`。

## 4. 仍未完成

1. **末影龙完整路径点 AI**：当前是盘旋/俯冲/栖息近似，不是原版
   `EnderDragon` 的路径点/阶段/碰撞逻辑。
2. **末地城逐方块**：模板递归已接入，但没有官方逐方块参考矩阵；
   processor、模板方块实体与战利品/刷怪笼的完整顺序未验收。
3. **潜影贝真实弹射物**：已加入独立 `shulker_bullet` 追踪/命中/漂浮实体；
   完整碰撞、音效与客户端视觉仍未验收。
4. **末地水晶光束的客户端视觉**：只同步 BeamTarget，完整渲染/音效未测。
5. **出口平台/出生平台**：固定坐标和形状，不是官方 `end_platform` 逐方块。
6. **紫颂植物生长**：方块/地物已有，随机生长与破坏传播未逐项。
7. **真实客户端**：末地天空/雾、龙战、折跃门往返未验证。

## 4.1 最新官方参考复跑（2026-12-05）

`vancmp` 的下界/末地解码已按维度修正为 `min_y=0,height=256`，此前
`207,440 / 524,288` 的末地残差包含 y=-64 映射造成的伪差。

使用官方参考 `refcurrent/world/DIM1`，关闭 features/carvers/structures/
ore-veins 后：

```text
区块 0..1 × 0..1
基础地形：3,006 / 131,072 方块不一致（接入 legacy_random_source 后）
```

主要差异为 `end_stone -> air` 与 `air -> end_stone`，即主岛/外岛形态仍有
偏移；中央岛官方表面约 y=13，当前 gmcs 约 y=10。

已修正 `endIslandHeight` 的初始高度公式：原版是
`100 - sqrt(x²+z²) * 8`，不是二次的 `100 - (x²+z²) * 8`。该修正使
4 区块基础地形残差从 15,429 降到 10,346；中央岛高度差仍存在，说明
`end/sloped_cheese`/密度阶段还有差异，不能做常数偏移冒充完成。

末地基础地形仍不能宣称逐方块对齐；E-01/E-03/E-05 继续保留未完成状态。

## 5. 验收命令

```bash
go test ./internal/server -run 'End|Dragon|Gateway|Shulker|Ender' -count=1
go test ./internal/world/vanilla -run 'EndCity|EndGateway|EndIsland|EndSpike' -count=1
```

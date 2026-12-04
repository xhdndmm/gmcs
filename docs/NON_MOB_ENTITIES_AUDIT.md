# 非生物实体完成性审计

> 基线：`3b743d8`。只检查非生物实体（投射物、载具、显示/装饰实体等）。

## 已实现基础路径

| 实体 | 实现位置 | 状态 |
| --- | --- | --- |
| `minecraft:player` | `player_entities.go`、`session*.go` | `[~]` |
| `minecraft:item` | `item_entities.go` | `[~]` |
| `minecraft:experience_orb` | `xp_orbs.go` | `[~]` |
| `minecraft:arrow` | `arrows.go` | `[~]` |
| `minecraft:trident` | `arrows.go`、`combat_items.go` | `[~]` |
| `minecraft:snowball` | `arrows.go` | `[~]` |
| `minecraft:ender_pearl` | `use_item.go`、`arrows.go` | `[~]` |
| `minecraft:small_fireball` | `arrows.go`、`entity.go` | `[~]` |
| `minecraft:fireball` | `arrows.go` | `[~]` |
| `minecraft:wither_skull` | `arrows.go` | `[~]` |
| `minecraft:breeze_wind_charge` | `arrows.go` | `[~]` |
| `minecraft:llama_spit` | `arrows.go` | `[~]` |
| `minecraft:splash_potion` | `potions.go`、`arrows.go` | `[~]` |
| `minecraft:lingering_potion` | `potions.go` | `[~]` |
| `minecraft:tnt` | `tnt.go` | `[~]` |
| `minecraft:lightning_bolt` | `lightning.go` | `[~]` |
| `minecraft:item_frame` | `generated_entities.go`、`item_entities.go` | `[~]` |
| `minecraft:ender_dragon` | `dragon.go` | `[~]` |
| `minecraft:end_crystal` | `dragon.go`、`end_crystal_place.go` | `[~]` |
| 各类船/箱子船 | `vehicles.go` | `[~]` |
| 各类矿车 | `vehicles.go` | `[~]` |

## 部分实现

- `spectral_arrow`：独立实体类型与弓发射路径已接入；光灵箭发光视觉/拾取仍待验证
- `egg`：鸡下蛋生成物品，但玩家投掷蛋实体未完整实现
- `eye_of_ender`：已有方向提示，未实现真实飞行实体
- `area_effect_cloud`：滞留药水使用自定义 potion cloud，不是独立实体
- `shulker_bullet`：当前为直接伤害/漂浮，不是弹射物实体
- `wind_charge`：旋风人有风弹路径，风弹物品/实体未完整
- `dragon_fireball`：末影龙火球未实现
- `fishing_bobber`：钓鱼浮标实体未实现
- `firework_rocket`：烟花火箭实体/鞘翅推进未实现
- `falling_block`：未实现下落方块实体
- `painting`：画实体未实现
- `glow_item_frame`：发光展示框未实现
- `leash_knot`：拴绳结未实现
- `ominous_item_spawner`：不祥物品生成器未实现
- `evoker_fangs`：当前用即时声波/伤害近似，未生成尖牙实体
- `display` / `text_display` / `item_display` / `block_display` / `marker` / `interaction`：未实现
- `mannequin`：未实现

## 结论

```text
非生物实体基础投射物/载具：已有主要路径
完整原版非生物实体：未完成
```

不能把非生物实体标记为全部完成。下一步优先：

1. 投掷蛋/雪球/光灵箭/末影之眼的实体差异
2. 潜影贝弹射物
3. 下落方块与画/展示框
4. 钓鱼浮标与烟花火箭
5. 显示实体/交互实体

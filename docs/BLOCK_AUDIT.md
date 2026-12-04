# 方块完成性审计

> 基线：`3b743d8`。覆盖 1.21.11 的 1,166 个方块注册项；不是逐方块玩法完成声明。

## 总览

```text
方块注册：1166
方块 state ID：全部来自官方数据
碰撞形状：全部由官方数据生成
光照/硬度/爆炸抗性：注册表基础表
特殊行为：按类别逐步实现，未全量验收
```

实现位置：

```text
internal/registry/blocks_generated.go
internal/registry/block_states_generated.go
internal/registry/block_shapes_generated.go
internal/registry/light_generated.go
internal/server/blocks.go
internal/server/placement.go
```

## 已实现的主要方块类别

| 类别 | 实现位置 | 状态 |
| --- | --- | --- |
| 普通建筑方块 | registry + `blocks.go` 通用放置/破坏 | `[~]` |
| 台阶/楼梯/门/活板门/栅栏门 | `placement*.go`、`openables.go` | `[~]` |
| 床 | `beds.go` | `[~]` |
| 容器：箱子/桶/漏斗/熔炉/酿造台 | `containers*.go`、`hopper*.go`、`furnace.go`、`brewing.go` | `[~]` |
| 红石线/中继器/比较器/火把/按钮/压力板 | `redstone*.go` | `[~]` |
| 活塞/粘性活塞 | `piston.go` | `[~]` |
| 流体 | `fluids.go`、`fluid_flow.go` | `[~]` |
| 农作物/骨粉 | `farming.go` | `[~]` |
| 发射器/投掷器 | `dispenser.go` | `[~]` |
| 铁砧/砂轮/切石机/锻造台/附魔台 | 对应 `*.go` | `[~]` |
| 末地传送门/折跃门 | `portals.go` | `[~]` |
| TNT/火焰/灵魂火 | `tnt.go`、`fire.go` | `[~]` |

## 已知未完成

- 活塞移动动画、`MOVING_PISTON`、实体推动的完整时序
- 绊线/绊线钩电源
- 流体 level 1/9 高度和完整含水方块联动
- 计划刻优先级（已有同 tick 调度顺序）
- 比较器读取展示框 rotation 精确值
- 漏斗矿车/箱子矿车/箱子船
- 世界里失去支撑方块的下落与完整邻居更新
- 花盆、蜡烛、蘑菇、可可豆、甘蔗、竹子、海龟蛋、滴水石锥等碰撞边界
- 脚手架、大滴水叶、洞穴藤蔓等特殊交互
- 装饰罐 `pottery_patterns` 组件
- 方块实体/物品组件完整持久化
- 真实客户端放置、破坏、光照和红石行为验证

## 结论

```text
方块注册/state/碰撞：已覆盖
通用放置/破坏/容器/红石基础：部分覆盖
逐方块完整原版行为：未完成
```

不能将 1,166 个方块统称为“全部完成”；需按类别逐项验收。

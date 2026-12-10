# 生物 AI 现状

本文件记录 gmcs 1.21.11 生物 AI 的目标选择、寻路、特殊行为与验证状态。
`docs/TODO.md` 是总清单；本文件只描述 AI 的实现边界，不把近似实现写成完整对齐。

## 目标选择

每 tick 对已加载生物构建一次玩家快照（位置、维度、可攻击、隐身、金甲懒计算），
优先级从高到低：

1. 驯服狼：主人最近攻击者（玩家或生物）与主人附近 10 格敌对生物。
2. 生物自身的 `HurtByName`（近战/玩家箭矢）在 follow range 内。
3. 生物自身的 `HurtByMobID`（生物近战/雪球/箭矢）在 follow range 内。
4. 最近的同维度可攻击玩家。
5. 特殊种类：铁傀儡/雪傀儡的敌对生物、僵尸家族的村民/傀儡、末影人注视、
   蜘蛛昼夜、猪灵金甲、被动生物游荡等。

`HurtByName/HurtByTicks` 约 10 秒后失效；目标死亡、换维度或超出 follow range
自动回退。当前玩家目标会按 `TargetName` 保留到失效，避免每 tick 在多个玩家
之间抖动。创造/旁观玩家不会被索敌。隐身玩家 2 格内仍可被发现。

## 寻路

- 地表：八邻接 A*（对角、切角阻挡、上跳/下落代价、路径失败回退到直线移动）。
- 水体：`internal/world/pathfind3d.go` 三维 A*，只在脚部/身体均为水时成立；
  路径失效后回退到直接游动。
- 飞行：幻翼/恶魂使用三维空气 A*，相邻节点按生物身体高度/宽度检查
  碰撞盒净空（恶魂 3 格宽）；恼鬼/蜜蜂等保留直线飞行（恼鬼可穿墙）。
  村民可打开木门，已打开的门对所有生物可通行。
- 地表失败回退：目标有明显高度差且地表 A* 无路时，尝试三维洞穴/多层地面
  A*，沿路径逐节点移动；路径与地形不符时清空并回退。
- 失败回退：直线受阻积累 `StuckTicks` 后侧移。

仍缺：地面洞穴三维路径、完整门/活板门交互、飞行生物碰撞盒、路径优先级与
真实客户端验证。

## 特殊 AI 矩阵

| 生物 | 当前实现 | 测试 |
| --- | --- | --- |
| 监守者 | 声波/近战、愤怒累积、黑暗脉冲 | `TestWardenSonicBoom`、`TestWardenDarknessPulse` |
| 旋风人 | 风弹、贴脸跳跃后撤 | `TestBreezeFiresWindCharge`、`TestBreezeLeapsAwayWhenClose` |
| 唤魔者/恼鬼 | 尖牙近似、召唤冷却、恼鬼寿命 | `TestEvokerFangs`、`TestEvokerSummonCooldown`、`TestVexLifetime` |
| 劫掠兽 | 近战击退、近距离咆哮 | `TestRavagerType`、`TestRavagerRoar` |
| 猪灵/疣猪兽 | 金甲中立、群体仇恨、幼年避战 | `TestPiglinGroupAnger`、`TestHoglinType` |
| 凋灵 | 阶段减伤、凋灵头颅、半血召唤、破坏方块 | `TestWitherSkull`、`TestWitherSummonsSkeletonsAtHalfHealth`、`TestWitherBreaksNearbyBlocks` |
| 末影龙 | 环绕/俯冲/栖息、龙息、水晶治疗与光束 | `TestDragonPerchAndBreath`、`TestDragonCrystalsSpawnAndHeal` |
| 远古守卫者 | 光束伤害与挖掘疲劳 | `TestElderGuardianBeam` |
| 幻翼 | 三维飞行接近与攻击 | `TestPhantomFlyingAttack` |
| 铁傀儡/雪傀儡 | 敌对生物索敌、雪球 | `TestIronGolemAttacksHostileMob`、`TestSnowGolemAttacksHostileMob` |
| 山羊 | 3–8 格冲刺冲撞、冲撞伤害/强击退、约 100 tick 冷却、贴身普通近战 | `TestGoatRamHitsHarderAndKnocksBack`、`TestGoatRamCooldownBlocksSecondRam`、`TestGoatMeleeWhenClose`、`TestGoatDoesNotRamInWater`、`TestGoatRamStepConditions` |

## 特殊 AI 摘要

- 监守者：声波/近战、愤怒累积与附近黑暗脉冲。
- 僵尸家族：村民/流浪商人/傀儡目标、16 格群体仇恨（远处 50% 概率）、
  半血凋灵召唤凋灵骷髅。
- 铁傀儡/雪傀儡：敌对生物索敌与生物攻击者优先。
- 驯服狼：主人保护、主人攻击目标、玩家/生物攻击者、跟随/坐下。
- 蜜蜂：花朵扫描、作物授粉、蜂巢归巢与停留、归巢后 honey_level=5。
- 北极熊：幼崽受击时成年个体同步仇恨。
- 山羊：目标在 3–8 格且视线畅通、站在可站立地面且不在水中时低头加速
  冲刺（移动速度 ×1.8）；冲刺命中造成 2 倍近战伤害并施加强击退（水平
  1.2–1.7、垂直 0.4–0.6，约为普通近战击退的两倍），随后进入约 100 tick
  冷却；冷却内或已经贴身时走普通近战。原版 RamAttackGoal 状态机、低头动画
  与冲撞音效未建模，距离/伤害/冷却均为近似值。
- 熊猫：主基因元数据（20）、metadata 22 翻滚标志、lazy/playful 速度、
  weak 伤害、aggressive 主动索敌；隐藏基因/坐下/打喷嚏仍待。
- 旋风人：风弹远程、玩家贴脸时跳跃后撤。
- 唤魔者：尖牙近似 + 10 秒恼鬼召唤冷却；召唤的恼鬼有 60 秒寿命并持久化。
- 劫掠兽：近距离咆哮伤害与击退。
- 凋灵：半血召唤 3 只凋灵骷髅、阶段伤害倍率、每 20 tick 破坏周围
  低抗性方块（保留黑曜石/基岩等）。
- 末影龙：水晶治疗、环绕/俯冲/栖息与火球路径仍为近似。

## 状态效果对 AI

- 速度/缓慢影响移动；跳跃提升放宽台阶；力量/虚弱影响近战伤害；
  中毒/凋零/再生周期结算，中毒不致死；隐身影响索敌；抗性影响受伤；
  抗火免疫火焰/岩浆伤害。
- 生物没有氧气模型，水下呼吸暂无 AI 效果；药水粒子由客户端根据效果状态播放。
- 状态效果仍缺逐效果对寻路/攻击冷却/目标选择的完整原版模拟。

## 生成

- `MaxMobs` 总上限 + 怪物/被动/水生/飞行类别上限（按比例近似）。
- 官方 `MobCategory` 已与 AI 行为字段 `passive` 分离：蜜蜂、山羊、熊猫、
  北极熊、狼、傀儡、村民等不会被当作 MONSTER；和平难度只清理官方 MONSTER。
  `TestVanillaMobCategoriesMatch12111` 与
  `TestPeacefulRemovesOnlyMonsterCategory` 覆盖类别和和平难度行为。
- 模拟距离：视距换算、最低 32 格；超出模拟距离的生物跳过移动 AI，
  仍保留基础效果结算。
- 反弃用：多数类别 128 格、WATER_AMBIENT 64 格；命名、驯服、牵引、载客和
  官方 `removeWhenFarAway=false` 的生物不会被距离清理。远离 32 格超过 600 tick
  后按原版 1/800 概率随机消失。
- 仍缺 per-chunk 密度、类别独立刷怪计时与真实客户端生成配额验证。
- 反弃用细项仍有已知边界：猫/豹猫年龄阈值、巡逻队例外、Piglin/僵尸村民的
  持久化条件尚未逐实体对拍。

## 验证

已覆盖（mi Linux）：

```text
TestZombiePathsAroundWall / TestMobFallsOffLedge
TestFindPath* / TestFindPath3D*
TestZombieGroupRemembersAttacker / TestMobRemembersMeleeAttacker
TestTamedWolfDefendsOwnerFromZombie / TestPolarBearParentsProtectCub
TestBeePollinatesCrop / TestVillagerOpensWoodDoor
TestEvokerSummonCooldown / TestWitherSummonsSkeletonsAtHalfHealth
TestRavagerRoar / TestPandaVariantMetadataAndMovement
TestMobCategoryCaps / TestMobSimulationDistanceMinimum
TestVanillaMobCategoriesMatch12111 / TestPeacefulRemovesOnlyMonsterCategory
TestMobRemoveWhenFarAwayPolicy / TestMobDespawnDistanceAndPersistence
TestMobJumpBoostAllowsHigherStep / TestMobAttackDamageEffects
go test ./...
go test -race ./...（2026-12-06）
```

未完成：真实 Minecraft 客户端视觉/音效验证（当前执行环境禁止启动游戏客户端）、
完整目标选择器优先级矩阵、全特殊生物逐项对拍。

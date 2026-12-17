# 生物 AI 现状

本文件记录 gmcs 1.21.11 生物 AI 的目标选择、寻路、特殊行为与验证状态。
`docs/TODO.md` 是总清单；本文件只描述 AI 的实现边界，不把近似实现写成完整对齐。

## 2026-12-17 AI 残差批次

本批继续补全生物 AI 未完成项，均有定向测试：

- **飞行生物通用碰撞与避障**：蜜蜂追击/采蜜、野生或已抵达主人身边的鹦鹉、
  清醒蝙蝠都接入 `moveFlyingMobTowardWorld` 的三维空气 A*；斜向步进擦到
  门框/墙角时依次退化为水平/单轴/垂直步进，目标改变时丢弃旧路径，找不到
  路径且下一步撞墙时原地等待，不再直线穿墙。蝙蝠与鹦鹉新增三维空中游荡
  （坐下的鹦鹉、倒挂的蝙蝠不移动）；驯服鹦鹉跟随主人改为空中路径。
  对应 `entity_part3.go`、`bee.go`、`entity.go`、`TestF47AIFlying*`。
- **女巫随机数语义**：自饮药水四分支与远程虚弱药水的概率判定改为原版
  `nextFloat()` 的 24-bit `[0,1)` 浮点比较（不再用 `nextInt(100)` 近似），
  只在原版短路进入虚弱分支时消费随机数。对应 `mob_ai.go`、
  `TestF47AIWitch*`、`TestAIWitchAttackPotion*`。
- 同步清理本文件中已经过时的“未完成”描述：女巫 >11 格迅捷自饮、木门/
  栅栏门交互与活板门碰撞、羊驼商队/箱子、熊猫隐藏基因/翻滚、末影人携带
  方块放置均已实现；仍未完成的项在下文对应小节保留。

## 2026-12-12 AI 残差批次

本批补四处可观察残差，均有定向测试：

- **初次索敌视线**：普通生物选择“最近玩家”时要求眼睛到眼睛的方块视线
  （3D DDA + 碰撞形状），被墙挡住的近处玩家不会成为目标；若更远处有可见
  玩家则选更远者。HurtByName、保留目标、主人保护目标仍不要求视线。
  对应 `ai_target_sight.go`、`TestAiTargetSight*`。
- **苦力怕怕猫/豹猫**：未点燃的苦力怕在 6 格内发现猫/豹猫时远离，且本
  tick 不追击玩家；已点燃的苦力怕保持引信。对应 `ai_creeper_avoid.go`、
  `TestAICreeper*`。
- **Allay 飞行碰撞**：朝掉落物飞行改为优先沿 3D 空气 A* 路径，斜向步进
  擦到门框时先沿单轴移动；无路径且下一步不净空时原地等待，不再直线穿墙。
  对应 `allay_delivery.go`、`TestAiAllay*`。
- **女巫远程药水**：按 1.21.11 `Witch.performRangedAttack` 反编译分支选择
  缓慢/中毒/虚弱/伤害药水，饮用自饮药水期间不投掷；目标距离 >11 喝迅捷的
  分支仍未实现。对应 `mob_ai.go`、`TestAIWitch*`。
- **僵尸增援/破门**：困难难度下按 `spawn_reinforcements` 属性概率（生成时
  0–0.1，呼叫后 -0.05）尝试 50 次 7–40 格落点生成增援；普通/和平不生成。
  困难+`mobGriefing` 下累计 240 tick 破坏关闭木门，每 20 tick 敲门事件、
  进度变化发 Block Destruction，铁门不破。箭矢命中暂未接入增援队列。
- **苦力怕**：1.21.11 `Creeper.java` 未发现其它未实现的随机概率行为；
  已实现闪电充能、猫/豹猫躲避与爆炸。


验证：`go build ./...`、`go vet ./internal/server`、定向测试通过；
`go test ./internal/server` 在跳过基线已有的 `TestPlaceStructureCommand`
后通过（该用例在 0d5f534 同样失败，与本批 AI 改动无关）。未运行完整
`-race`（本机 cgo/GCC 不可用）。

## 目标选择

每 tick 对已加载生物构建一次玩家快照（位置、维度、可攻击、隐身、金甲懒计算），
优先级从高到低：

1. 驯服狼：主人最近攻击者（玩家或生物）与主人附近 10 格敌对生物。
2. 生物自身的 `HurtByName`（近战/玩家箭矢）在 follow range 内。
3. 生物自身的 `HurtByMobID`（生物近战/雪球/箭矢）在 follow range 内。
4. 最近的、有方块视线的同维度可攻击玩家（近似原版
   `NearestAttackableTargetGoal` 的 `mustSee`；被墙挡住时继续找更远的可见
   玩家）。
5. 特殊种类：铁傀儡/雪傀儡的敌对生物、僵尸家族的村民/傀儡、末影人注视、
   蜘蛛昼夜、猪灵金甲、被动生物游荡等。

`HurtByName/HurtByTicks` 约 10 秒后失效；目标死亡、换维度或超出 follow range
自动回退。当前玩家目标会按 `TargetName` 保留到失效，避免每 tick 在多个玩家
之间抖动。创造/旁观玩家不会被索敌。隐身玩家 2 格内仍可被发现。

## 寻路

- 地表：八邻接 A*（对角、切角阻挡、上跳/下落代价、路径失败回退到直线移动）。
- 水体：`internal/world/pathfind3d.go` 三维 A*，只在脚部/身体均为水时成立；
  路径失效后回退到直接游动。
- 飞行：幻翼、恶魂、Allay、蜜蜂、鹦鹉、清醒蝙蝠使用三维空气 A*，相邻
  节点按生物身体高度/宽度检查碰撞盒净空（恶魂 3 格宽）；恼鬼按原版保留
  直线穿墙飞行。斜向步进受阻时退化到水平/单轴/垂直步进。蝙蝠/鹦鹉有
  三维空中游荡，驯服鹦鹉跟随主人走空中路径；HappyGhast 仍不主动游荡。
  村民/流浪商人/卫道士/猪灵可打开木门与木栅栏门，僵尸可破木门；活板门
  按原版上下半格碰撞形状参与寻路，其他生物不会主动开活板门。
- 地表失败回退：目标有明显高度差且地表 A* 无路时，尝试三维洞穴/多层地面
  A*，沿路径逐节点移动；路径与地形不符时清空并回退。
- 失败回退：直线受阻积累 `StuckTicks` 后侧移。

仍缺：完整 Goal 优先级/路径优先级、HappyGhast 游荡与真实客户端验证。

## 特殊 AI 矩阵

| 生物 | 当前实现 | 测试 |
| --- | --- | --- |
| 苦力怕 | 6 格内躲猫/豹猫，已点燃时不取消引信 | `TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer`、`TestAICreeperKeepsFuseWithNearbyFeline` |
| 女巫 | 自饮药水（含水肺/抗火/治疗/远距离迅捷）+ 远程缓慢/中毒/虚弱/伤害药水；使用 nextFloat 概率 | `TestWitchThrowsSplashPotion`、`TestAIWitchAttackPotion*`、`TestWitchWaterBreathingDrink`、`TestF21AIWitchDrinksSwiftnessAtDistantTarget`、`TestF47AIWitch*` |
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

- 苦力怕：6 格内猫/豹猫触发远离；已点燃的引信不因猫而取消（速度/音效未逐帧对拍）。
- 女巫：自饮水肺/抗火/治疗/迅捷（目标三维距离平方 >121 且无速度效果）；
  远程按目标生命、已有中毒/缓慢/虚弱和水平距离选药水；自饮与虚弱概率均按
  24-bit `nextFloat()` 语义判定。
- 监守者：声波/近战、愤怒累积与附近黑暗脉冲。
- 僵尸家族：村民/流浪商人/傀儡目标、16 格群体仇恨（远处 50% 概率）、
  半血凋灵召唤凋灵骷髅。
- 铁傀儡/雪傀儡：敌对生物索敌与生物攻击者优先。
- 驯服狼：主人保护、主人攻击目标、玩家/生物攻击者、跟随/坐下。
- 蜜蜂：花朵扫描、作物授粉、蜂巢归巢与停留、归巢后 honey_level=5；
  飞行遵守方块碰撞并通过三维空气路径绕障。
- 蝙蝠/鹦鹉：清醒蝙蝠与野生/非坐下鹦鹉三维空中游荡；坐下的鹦鹉与倒挂
  蝙蝠停留原位；驯服鹦鹉跟随主人使用空中路径。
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
TestAiTargetSightBlocksZombieThroughWall / TestAiTargetSightSkipsWalledNearestPlayer
TestAICreeperFleesNearbyFelineInsteadOfChasingPlayer / TestAICreeperKeepsFuseWithNearbyFeline
TestAiAllayFlightStopsBeforeSolidWall / TestAiAllayFlightRoutesThroughDoorway
TestF47AIFlyingMobFlightAvoidsWall / TestF47AIFlyingPathVerticalStep
TestF47AISittingParrotAndRestingBatStayStill
TestAIWitchAttackPotion* / TestWitchThrowsSplashPotion / TestF47AIWitch*
go test ./...
go test -race ./...（2026-12-06）
```

未完成：真实 Minecraft 客户端视觉/音效验证（当前执行环境禁止启动游戏客户端）、
完整目标选择器优先级矩阵、全特殊生物逐项对拍；Allay 速度/寻路参数、苦力怕
躲避速度与 HappyGhast 游荡 AI 尚未逐项对拍。

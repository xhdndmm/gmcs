//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 生物与战斗参数。数值以“简单、可验证”为先，不追求与原版数值完全一致。
const (
	// zombieTypeName 是僵尸的类型名（兼容旧测试与持久化）。
	zombieTypeName        = "minecraft:zombie"
	mobWanderSpeed        = 0.03
	mobDespawnRange       = 128 // 原版多数 MobCategory 的 removeWhenFarAway 距离
	mobWaterAmbientRange  = 64  // MobCategory.WATER_AMBIENT
	mobNoDespawnRange     = 32  // MobCategory.getNoDespawnDistance
	mobNoActionDespawnAge = 600
	// 未驯服猫/未信任豹猫从出生起累计 2400 tick 后才允许按距离反弃用。
	mobFelineDespawnAge = 2400
	mobAttackRange      = 1.9
	// mobAttackVerticalRange 是攻击允许的高度差（超出则打不到）。
	mobAttackVerticalRange = 2.0
	// mobAttackWindupTicks 是进入攻击距离后的抬手时间（0.5 秒），
	// 避免“贴脸瞬间受伤”。
	mobAttackWindupTicks = 10
	mobAttackCooldown    = 20
	// mobHurtCooldownTicks 是生物受击后的无敌帧（0.5 秒）。
	mobHurtCooldownTicks = 10
	// mobKnockback 是生物被击中时沿攻击者反方向推开的距离（方块）。
	mobKnockback  = 0.4
	mobDeathTicks = 20

	// ZombieNautilusAi（1.21.11 cwr.java）的 ChargeAttack 参数：
	// TIME_BETWEEN_ATTACKS=80、SPEED_WHEN_ATTACKING=0.5、
	// ATTACK_KNOCKBACK_FORCE=2.0、MAX_CHARGE_DISTANCE=12、
	// MAX_TARGET_DETECTION_DISTANCE=11；NautilusAi.ANGER_DURATION=400。
	// AbstractNautilus.createAttributes 的基础攻击伤害为 3.0。
	f23ZNautilusTargetRange    = 11.0
	f23ZNautilusChargeSpeed    = 0.5
	f23ZNautilusAttackCooldown = 80
	f23ZNautilusAngerTicks     = 400
	// 原版 ChargeAttack.dealKnockBack 的强度约为 clamp(0.5*1.1,0.2,2.0)*2.0
	// = 1.1；gmcs 用同样的水平距离与 0.4 垂直速度同步给客户端。
	f23ZNautilusKnockback     = 1.1
	f23ZNautilusKnockbackRise = 0.4
	// mobEyeHeight 是近似眼睛高度（视线检查用）。
	mobEyeHeight = 1.5

	// 骷髅：保持距离射箭。
	skeletonMinRange      = 3.0
	skeletonMaxRange      = 16.0
	skeletonShootCooldown = 40
	skeletonArrowSpeed    = 1.6
	skeletonArrowDamage   = 2

	// Parched（1.21.11 Parched extends AbstractSkeleton）的远程攻击：
	// getAttackInterval() 为 70 tick，getHardAttackInterval() 为 50 tick；
	// getArrow 给普通箭附加 600 tick Weakness I。
	parchedShootCooldownNormal = 70
	parchedShootCooldownHard   = 50
	parchedArrowWeaknessTicks  = 600

	// 旋风人：风弹射程、间隔与初速参考原版 Shoot 行为（1.21.11）。
	// breezeShootRange 对应 ATTACK_RANGE_MAX_SQRT = 256（射程 16 格）。
	breezeShootRange = 16.0
	// breezeShootMinRange 是跳跃规避与风弹射击的分界距离（近似原版贴脸滑行）。
	breezeShootMinRange = 3.0
	// breezeShootCooldown 是两发风弹之间的间隔：原版 Shoot 行为由
	// 15 tick 蓄力（SHOOT_INITIAL_DELAY_TICKS）+ 4 tick 恢复
	// （SHOOT_RECOVER_DELAY_TICKS）+ 10 tick BREEZE_SHOOT_COOLDOWN 组成；
	// gmcs 不建模蓄力动画，只保留约 30 tick 的总间隔。
	breezeShootCooldown = 30
	// breezeWindChargeSpeed 对应原版 Shoot 的 PROJECTILE_MOVEMENT_SCALE（格/tick）。
	breezeWindChargeSpeed = 0.7

	// evokerSummonVexCount 是唤魔者召唤法术生成的恼鬼数量：原版
	// EvokerSummonSpell.castSpell 固定循环 3 次。
	evokerSummonVexCount = 3

	// 苦力怕：引信与爆炸。
	creeperTriggerRange    = 3.0
	creeperResetRange      = 6.0
	creeperFuseTicks       = 30
	creeperExplosionRadius = 3.0
	// creeperExplosionPower 是爆心最大伤害（按距离线性衰减）。
	creeperExplosionPower = 24
	// 闪电充能苦力怕的爆炸范围与伤害（原版 power 6，半径翻倍）。
	chargedCreeperExplosionRadius = 6.0
	chargedCreeperExplosionPower  = 48
	// creeperKnockback 是爆炸对玩家的水平击退速度。
	creeperKnockback = 0.8

	// 山羊冲撞（Ram）。1.21.11 的山羊用 brain 任务 PrepareRamTask /
	// RamImpactTask 驱动：先走向选定的起冲点，到达后播放低头动画（实体事件
	// 58）并蓄力 20 tick，然后以 3.0 倍基础速度沿固定方向冲撞；命中后广播
	// 结束动画（实体事件 59）并进入随机冷却。gmcs 不建模寻路选点，只保留
	// 3–8 格距离条件与可观察的蓄力/冲刺/冷却三个阶段。
	goatRamMinRange = 3.0
	goatRamMaxRange = 8.0
	// goatRamPrepareSpeedMultiplier 是蓄力阶段的移动速度倍率（原版
	// PrepareRamTask 的 1.25f）；goatRamSpeedMultiplier 是冲刺阶段的倍率
	// （原版 RamImpactTask 的 3.0f）。
	goatRamPrepareSpeedMultiplier = 1.25
	goatRamSpeedMultiplier        = 3.0
	goatRamDamageMultiplier       = 2.0
	// goatRamPrepareTicks 是低头蓄力到开始冲刺的 tick 数（原版 PrepareRamTask
	// 的 20 tick）。
	goatRamPrepareTicks = 20
	// goatRamCooldownTicks 是冲撞后的最大冷却（原版 GoatAi 的
	// UniformInt(600, 6000)：10 秒–5 分钟）；goatRamCooldownMinTicks 是最小值。
	goatRamCooldownTicks    = 6000
	goatRamCooldownMinTicks = 600

	// 箭矢物理。
	arrowGravityPerTick = 0.05
	arrowDrag           = 0.99
	arrowLifetimeTicks  = 200
	arrowHitRadius      = 0.5
	// arrowStuckDespawnTicks 是插地箭矢的消失时间（原版 AbstractArrow
	// tickDespawn：life >= 1200 后 discard，不生成掉落物）。
	arrowStuckDespawnTicks = 1200

	// playerAttackDamage 是空手基础攻击伤害（原版 attack_damage 属性基础值 1）；
	// 手持武器时由物品的 attack_damage 修饰符叠加（见 registry.ItemAttackDamage）。
	playerAttackDamage = 1
	// playerAttackRange 对应原版 entity_interaction_range 基础值 3.0。
	playerAttackRange = 3.0
	// creativeEntityRangeBonus 对应原版创造模式实体交互属性修正 +2.0。
	creativeEntityRangeBonus = 2.0
	playerHurtCooldown       = 500 * time.Millisecond
	// playerCritMultiplier 是跳跃暴击的伤害倍率（原版 1.5 倍）。
	playerCritMultiplier = 1.5

	// 玩家状态常量与饥饿系统参数（与原版普通难度一致）。
	maxPlayerHealth  = 20
	maxPlayerFood    = 20
	playerSaturation = 5
	// enderPearlCooldownTicks 是末影珍珠使用后的物品冷却（原版 20 tick）。
	enderPearlCooldownTicks = 20
	// playerFoodTickInterval 是饥饿系统计时器的保存上限（原版
	// FoodData.tickTimer 的最大分支间隔为 80 tick）。
	playerFoodTickInterval = 80
	// playerFastRegenInterval 是饱食度 > 0 且饥饿值满时的快速恢复间隔
	// （原版 FoodData.tick 的 tickTimer >= 10 分支）。
	playerFastRegenInterval = 10
	// playerSlowRegenInterval 是饥饿值 >= 18 时的慢速恢复间隔（原版 80 tick）。
	playerSlowRegenInterval = 80
	// playerStarvationInterval 是饥饿值为 0 时的饥饿伤害间隔（原版 80 tick）。
	playerStarvationInterval = 80
	// playerRegenFoodThreshold 是自然恢复所需的最低饥饿值（原版 18）。
	playerRegenFoodThreshold = 18
	// maxPlayerExhaustion 是疲劳度上限（原版 FoodData.addExhaustion 的 40.0）。
	maxPlayerExhaustion = 40.0
	// playerExhaustionPerFood 是每消耗 1 点饥饿值所需的疲劳度（原版 4.0）。
	playerExhaustionPerFood = 4.0
	// playerExhaustionSprint 是每格疾跑产生的疲劳度（原版 0.1）。
	playerExhaustionSprint = 0.1
	// playerExhaustionJump 是每次跳跃产生的疲劳度（原版 0.05，疾跑跳跃 0.2）。
	playerExhaustionJump = 0.05
	// playerExhaustionAttack 是每次攻击产生的疲劳度（原版 0.1）。
	playerExhaustionAttack = 0.1
	// playerExhaustionDamage 是每次受伤产生的疲劳度（原版 0.1）。
	playerExhaustionDamage = 0.1
	// playerExhaustionRegen 是慢速自然恢复 1 点生命消耗的疲劳度（原版 6.0）。
	playerExhaustionRegen = 6.0
	// playerFastRegenSaturationCap 是快速恢复单次最多消耗的饱食度
	// （原版 Math.min(saturation, 6.0f)）。
	playerFastRegenSaturationCap = 6.0

	// spawnCheckInterval 是生成检查的间隔（tick，20 TPS 下为 5 秒）。
	spawnCheckInterval = 100
	// mobMoveBroadcastRange 是生物移动/头部朝向的广播半径（只发送给范围内的玩家）。
	mobMoveBroadcastRange = 64
	// mobStuckTicks 是追击/游荡被挡住多少次后触发随机侧移（简单避障）。
	mobStuckTicks = 40
	// mobPathRefreshTicks 是 A* 寻路路径的重算间隔（tick）。
	mobPathRefreshTicks = 10
	// mobSideStep 是避障侧移的步长（方块）。
	mobSideStep = 0.4
	// mobHeadYawThreshold 是发送 Rotate Head 的最小转角（度）。
	mobHeadYawThreshold = 20
	// mobMaxFall 是生物单步允许的最大下落格数（与寻路的 MaxFall 一致）。
	mobMaxFall = 3.0

	// 世界时间：24000 tick 为一天（20 分钟）；怪物只在夜间生成。
	// worldNightStart/worldNightEnd 是夜晚的 tick 区间（与原版一致）。
	worldDayLength  = 24000
	worldNightStart = 13000
	worldNightEnd   = 23000
	// worldTimeBroadcastInterval 是时间同步包的发送间隔（tick）。
	worldTimeBroadcastInterval = 20

	// mobDropPickupDelay 是生物掉落物的拾取延迟（与原版挖掘掉落一致）。
	mobDropPickupDelay = 10

	// mobAutosaveInterval 是生物数据的自动保存间隔。
	mobAutosaveInterval = 30 * time.Second

	// mobLoveTicks 是喂食后求偶持续时间（原版 Animal.setInLove(600)）。
	mobLoveTicks = 600
	// mobBreedCooldownTicks 是繁殖后/幼年出生后的成长冷却（原版 6000 tick）。
	mobBreedCooldownTicks = 6000

	// 熊猫基因取值（原版 Panda.Gene）。
	pandaGeneNormal     = 0
	pandaGeneLazy       = 1
	pandaGeneWorried    = 2
	pandaGenePlayful    = 3
	pandaGeneBrown      = 4
	pandaGeneWeak       = 5
	pandaGeneAggressive = 6

	// 熊猫 metadata 22 的标志位（原版 Panda 的 getFlag/setFlag）。
	pandaFlagSneezing = 2
	pandaFlagRolling  = 4
	pandaFlagSitting  = 8
	pandaFlagOnBack   = 16

	// 熊猫喷嚏状态：原版每 tick 递增 sneezeTime，大于 20 时结束并触发
	// 喷嚏效果；喷嚏计时本身同步到 metadata 18 供客户端模型播放动画。
	pandaSneezeTicks = 20
	// 原版 PandaSneezeGoal：幼年熊猫 1/6000，weak 基因 1/500。
	pandaSneezeChance     = 6000
	pandaWeakSneezeChance = 500
	// 原版 PandaLieOnBackGoal：lazy 熊猫每 tick 1/400 开始仰卧，
	// 仰卧中每 tick 1/2000 结束，结束后冷却 200 tick。
	pandaOnBackChance        = 400
	pandaOnBackStopChance    = 2000
	pandaOnBackCooldownTicks = 200
	// 原版打喷嚏惊吓范围（AABB.inflate(10.0)）与熊猫碰撞箱宽度 1.3。
	pandaSneezeReactionRange = 10.0
	pandaWidth               = 1.3
	// 原版 LivingEntity.jumpFromGround / travel 的垂直运动常量（熊猫惊吓
	// 跳跃与兔子跳跃共用，见 mob_ai.go 的 tickMobHop）。
	mobJumpVelocity = 0.42
	mobJumpGravity  = 0.08
	mobJumpDrag     = 0.98
	// 原版 gameplay/panda_sneeze 礼物表：slime_ball(1) 权重 1、
	// empty 权重 699。
	pandaSneezeSlimeRolls = 700
	// 熊猫进食（原版 Panda.aiStep → handleEating）：坐着且主手拿着物品时
	// 每 tick 1/80 开始进食，进食计数每 tick 递增；计数 > 80 后每 tick
	// 1/20 结束，其中 > 100 且主手物品属于 panda_eats_from_ground 标签时
	// 该物品被吃掉（清空主手、站起）。进食期间每 5 tick 播放进食音效。
	pandaEatStartChance  = 80
	pandaEatStopTicks    = 80
	pandaEatStopChance   = 20
	pandaEatConsumeTicks = 100
	pandaEatSoundPeriod  = 5
	// pandaEatsFromGroundTag 是进食消耗判定用的物品标签（原版
	// ItemTags.PANDA_EATS_FROM_GROUND，内容为 bamboo 与 cake）。
	pandaEatsFromGroundTag = "minecraft:panda_eats_from_ground"
	// 鸡下蛋倒计时范围（原版 Chicken：nextInt(6000)+6000）。
	mobChickenEggMinTicks = 6000
	mobChickenEggMaxTicks = 12000
	// 僵尸村民治愈倒计时范围（原版 ZombieVillager.startConverting：
	// nextInt(2400) + 3600 tick，即 180–300 秒）。
	mobZombieVillagerCureMinTicks  = 3600
	mobZombieVillagerCureSpanTicks = 2400
	// mobCatGiftIntervalTicks 是已驯服猫两次礼物之间的累计 tick（一个
	// 游戏日 = 24000 tick）。原版没有固定倒计时：CatRelaxOnOwnerGoal 在
	// 玩家睡醒（早晨）时让猫掉落 gameplay/cat_morning_gift 战利品；这里用
	// 固定间隔近似“每早一次”。
	mobCatGiftIntervalTicks = 24000
	// mobCatGiftOwnerRange 是允许猫送礼的主人最大水平距离（格）。原版
	// CatRelaxOnOwnerGoal 要求猫在睡着的玩家床边（数格内）；这里按宠物
	// 跟随范围放宽到 16 格，属近似值。
	mobCatGiftOwnerRange = 16
)

// parchedShootCooldown 返回 Parched 的射击冷却：困难 50 tick，其余难度
// 70 tick（对应 AbstractSkeleton 的 getHardAttackInterval/getAttackInterval）。
func parchedShootCooldown(difficulty uint8) int {
	if difficulty == uint8(config.DifficultyHard) {
		return parchedShootCooldownHard
	}
	return parchedShootCooldownNormal
}

// playerEntityInteractionRange 返回当前玩家的实体交互距离。原版基础值为
// 3.0，创造模式通过 creative_mode_entity_range 属性修正增加 2.0。
func playerEntityInteractionRange(player *session) float64 {
	if player != nil && player.gameModeID() == uint8(config.GameModeCreative) {
		return playerAttackRange + creativeEntityRangeBonus
	}
	return playerAttackRange
}

// attackInReach 报告攻击目标 (tx, ty, tz)（目标脚部锚点）是否在当前玩家的
// 实体交互距离内。攻击路径在超出距离时直接丢弃，不产生伤害、击退、附魔与
// 耐久损耗。
//
// 原版（ServerGamePacketListenerImpl.handleInteract → Player.
// canInteractWithEntity）用眼睛到目标包围盒的 3D 距离与
// entity_interaction_range 比较；gmcs 没有逐实体包围盒访问器，这里沿用
// 既有口径的近似：目标脚部的水平距离与竖直距离分别不得超过同一上限（目标
// 包围盒的宽度/高度不计入，也不做眼睛到包围盒的吸附）。
func attackInReach(player *session, px, py, pz, tx, ty, tz float64) bool {
	limit := playerEntityInteractionRange(player)
	return math.Hypot(px-tx, pz-tz) <= limit && math.Abs(py-ty) <= limit
}

// mobKind 是服务器支持的生物种类。
type mobKind uint8

// 生物种类常量。
const (
	mobZombie mobKind = iota
	mobSkeleton
	mobCreeper
	mobSpider
	mobEnderman
	mobCow
	mobPig
	mobSheep
	// 水生生物（海洋/河流）：鳕鱼、鲑鱼、热带鱼、鱿鱼。
	// 追加在末尾，entities.json 按名称持久化，旧存档不受影响。
	mobCod
	mobSalmon
	mobTropicalFish
	mobSquid
	// 末地城的哨兵潜影贝；不参与自然生成，由结构标记生成。
	mobShulker
	// 被动家禽/兔；追加在末尾以保持旧存档按名称读取的兼容性。
	mobChicken
	mobRabbit
	// 下界敌对生物（本批加入凋灵骷髅；追加在末尾保持旧存档兼容）。
	mobWitherSkeleton
	// 下界岩浆怪：近战、火焰免疫（不实现分裂/体型变化）。
	mobMagmaCube
	// 僵尸猪灵：闪电把猪转化后的敌对生物（不参与自然生成）。
	mobZombifiedPiglin
	// 更多亡灵变体；追加在末尾保持旧存档兼容。
	mobHusk
	mobStray
	mobCaveSpider
	mobSilverfish
	mobEndermite
	mobDrowned
	mobZombieVillager
	mobPiglin
	mobHoglin
	// 下界扩展生物；追加在末尾保持旧存档兼容。
	mobZoglin
	mobPiglinBrute
	mobBlaze
	mobGhast
	mobBogged
	mobWitch
	mobPillager
	mobVindicator
	mobWarden
	mobBreeze
	mobEvoker
	mobRavager
	mobWither
	mobElderGuardian
	mobPhantom
	mobVex
	mobIronGolem
	mobSnowGolem
	mobBee
	mobFox
	mobGoat
	mobLlama
	mobDolphin
	mobPanda
	mobPolarBear
	mobWolf
	// 村庄/被动/骑乘/海洋扩展实体；追加在末尾，entities.json 按名称持久化。
	mobVillager
	mobWanderingTrader
	mobCat
	mobOcelot
	mobParrot
	mobBat
	mobHorse
	mobDonkey
	mobMule
	mobSkeletonHorse
	mobZombieHorse
	mobCamel
	mobAllay
	mobAxolotl
	mobFrog
	mobTadpole
	mobTurtle
	mobPufferfish
	mobGuardian
	mobSlime
	mobMooshroom
	mobSniffer
	mobArmadillo
	mobTraderLlama
	mobArmorStand
	mobStrider
	// 1.21.11 友好生物补充。
	mobGlowSquid
	mobHappyGhast
	// 1.21.11 新增敌对/危险生物。
	mobCamelHusk
	mobCreaking
	mobParched
	mobZombieNautilus
	mobIllusioner
	mobGiant
	// 1.21.11 实体注册补充；目前只建立基础类型，特殊 AI 待后续。
	mobCopperGolem
	mobNautilus
	mobMannequin
)

// mobStats 描述一种生物的基础数值与音效名。
type mobStats struct {
	// name 是静态注册表 minecraft:entity_type 的条目名。
	name string
	// health 是最大生命（也是生成时的生命值）。
	health float32
	// walkSpeed 是追击速度（方块/tick）。
	walkSpeed float64
	// followRange 是索敌半径（方块）。
	followRange float64
	// damage 是近战伤害（骷髅使用箭矢伤害）。
	damage float32
	// experience 是击杀获得的经验值。
	experience int32
	// hurtSound/deathSound 是受击/死亡音效的注册表条目名。
	hurtSound  string
	deathSound string
	// spawnWeight 是生成权重（0 表示不参与自然生成）。
	spawnWeight int
	// passive 仅表示当前 AI 不主动索敌（例如生物盟友与中立动物可能为
	// false）。官方 MobCategory 由 mobVanillaCategories 单独维护。
	passive bool
	// aquatic 为 true 表示水生生物（只在水中生成、在水里游动、不会走上陆地）。
	aquatic bool
	// stationary 为 true 表示不执行移动 AI（潜影贝/展示框等固定实体）。
	stationary bool
	// ageable 为 true 表示自然生成时有 5% 概率为幼年个体（原版
	// AgeableMob.finalizeSpawn 的 nextFloat() < 0.05 判定）。
	ageable bool
	// fireImmune 为 true 表示不会被火/岩浆点燃（原版 Entity.fireImmune）。
	fireImmune bool
	// flying 为 true 时使用三维飞行移动（幻翼/恼鬼）。
	flying bool
	// knockbackResistance 是原版 minecraft:knockback_resistance 属性
	// （0..1，1.0 表示完全免疫击退）。数值取自 1.21.11 各生物
	// createAttributes 的默认值（铁傀儡/监守者 1.0、劫掠兽 0.75、
	// 疣猪兽/僵尸疣猪兽 0.6），未列出的生物为 0。
	knockbackResistance float64
}

// mobKindCount 是支持的生物种类数量。
const mobKindCount mobKind = mobMannequin + 1

// mobKinds 是全部生物的基础数值（生命 20、伤害 2–3，与原版普通难度接近）。
// 用数组按 mobKind 直接索引：tick 热路径每生物每帧多次访问，避免 map 哈希。
var mobKinds = [mobKindCount]mobStats{
	mobZombie: {
		name: "minecraft:zombie", health: 20, walkSpeed: 0.055, followRange: 32, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.zombie.hurt", deathSound: "minecraft:entity.zombie.death",
		spawnWeight: 40, ageable: true,
	},
	mobSkeleton: {
		name: "minecraft:skeleton", health: 20, walkSpeed: 0.05, followRange: 24, damage: skeletonArrowDamage,
		experience: 5, hurtSound: "minecraft:entity.skeleton.hurt", deathSound: "minecraft:entity.skeleton.death",
		spawnWeight: 25,
	},
	mobCreeper: {
		name: "minecraft:creeper", health: 20, walkSpeed: 0.05, followRange: 24, damage: 0,
		experience: 5, hurtSound: "minecraft:entity.creeper.hurt", deathSound: "minecraft:entity.creeper.death",
		spawnWeight: 25,
	},
	mobSpider: {
		name: "minecraft:spider", health: 16, walkSpeed: 0.08, followRange: 24, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.spider.hurt", deathSound: "minecraft:entity.spider.death",
		spawnWeight: 10,
	},
	mobEnderman: {
		name: "minecraft:enderman", health: 40, walkSpeed: 0.06, followRange: 16, damage: 7,
		experience: 5, hurtSound: "minecraft:entity.enderman.hurt", deathSound: "minecraft:entity.enderman.death",
		spawnWeight: 10,
	},
	mobCow: {
		name: "minecraft:cow", health: 10, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 2, hurtSound: "minecraft:entity.cow.hurt", deathSound: "minecraft:entity.cow.death",
		spawnWeight: 8, passive: true, ageable: true,
	},
	mobPig: {
		name: "minecraft:pig", health: 10, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 2, hurtSound: "minecraft:entity.pig.hurt", deathSound: "minecraft:entity.pig.death",
		spawnWeight: 10, passive: true, ageable: true,
	},
	mobSheep: {
		name: "minecraft:sheep", health: 8, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 2, hurtSound: "minecraft:entity.sheep.hurt", deathSound: "minecraft:entity.sheep.death",
		spawnWeight: 12, passive: true, ageable: true,
	},
	// 水生生物（原版海洋生物群系的水下生成）。鳕鱼/鲑鱼成群出现在海洋与河流，
	// 热带鱼只在温暖海洋（gmcs 用同一套权重近似），鱿鱼在水下缓慢游动。
	mobCod: {
		name: "minecraft:cod", health: 3, walkSpeed: 0.04, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.cod.hurt", deathSound: "minecraft:entity.cod.death",
		spawnWeight: 20, passive: true, aquatic: true,
	},
	mobSalmon: {
		name: "minecraft:salmon", health: 3, walkSpeed: 0.04, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.salmon.hurt", deathSound: "minecraft:entity.salmon.death",
		spawnWeight: 16, passive: true, aquatic: true,
	},
	mobTropicalFish: {
		name: "minecraft:tropical_fish", health: 3, walkSpeed: 0.035, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.tropical_fish.hurt", deathSound: "minecraft:entity.tropical_fish.death",
		spawnWeight: 8, passive: true, aquatic: true,
	},
	mobSquid: {
		name: "minecraft:squid", health: 10, walkSpeed: 0.03, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.squid.hurt", deathSound: "minecraft:entity.squid.death",
		spawnWeight: 10, passive: true, aquatic: true,
	},
	mobShulker: {
		name: "minecraft:shulker", health: 30, walkSpeed: 0, followRange: 0, damage: 4,
		experience: 5, hurtSound: "minecraft:entity.shulker.hurt", deathSound: "minecraft:entity.shulker.death",
		spawnWeight: 0, passive: true, stationary: true,
	},
	mobChicken: {
		name: "minecraft:chicken", health: 4, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.chicken.hurt", deathSound: "minecraft:entity.chicken.death",
		spawnWeight: 10, passive: true, ageable: true,
	},
	mobRabbit: {
		name: "minecraft:rabbit", health: 3, walkSpeed: 0.06, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.rabbit.hurt", deathSound: "minecraft:entity.rabbit.death",
		spawnWeight: 4, passive: true, ageable: true,
	},
	// 凋灵骷髅：下界敌对生物，近战伤害 4（普通难度），免疫火焰。
	mobWitherSkeleton: {
		name: "minecraft:wither_skeleton", health: 20, walkSpeed: 0.055, followRange: 24, damage: 4,
		experience: 5, hurtSound: "minecraft:entity.wither_skeleton.hurt", deathSound: "minecraft:entity.wither_skeleton.death",
		spawnWeight: 8, fireImmune: true,
	},
	mobMagmaCube: {
		name: "minecraft:magma_cube", health: 16, walkSpeed: 0.06, followRange: 24, damage: 4,
		experience: 4, hurtSound: "minecraft:entity.magma_cube.hurt", deathSound: "minecraft:entity.magma_cube.death",
		spawnWeight: 10, fireImmune: true,
	},

	mobZombifiedPiglin: {
		name: "minecraft:zombified_piglin", health: 20, walkSpeed: 0.055, followRange: 24, damage: 3,
		experience: 5, hurtSound: "minecraft:entity.zombified_piglin.hurt", deathSound: "minecraft:entity.zombified_piglin.death",
		spawnWeight: 10, fireImmune: true,
	},
	mobHusk: {
		name: "minecraft:husk", health: 20, walkSpeed: 0.055, followRange: 24, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.husk.hurt", deathSound: "minecraft:entity.husk.death",
		spawnWeight: 5, ageable: true,
	},
	mobStray: {
		name: "minecraft:stray", health: 20, walkSpeed: 0.05, followRange: 24, damage: skeletonArrowDamage,
		experience: 5, hurtSound: "minecraft:entity.stray.hurt", deathSound: "minecraft:entity.stray.death",
		spawnWeight: 5,
	},
	mobCaveSpider: {
		name: "minecraft:cave_spider", health: 12, walkSpeed: 0.08, followRange: 24, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.spider.hurt", deathSound: "minecraft:entity.spider.death",
		spawnWeight: 1,
	},
	mobSilverfish: {
		name: "minecraft:silverfish", health: 8, walkSpeed: 0.1, followRange: 24, damage: 1,
		experience: 5, hurtSound: "minecraft:entity.silverfish.hurt", deathSound: "minecraft:entity.silverfish.death",
		spawnWeight: 1,
	},
	mobEndermite: {
		name: "minecraft:endermite", health: 8, walkSpeed: 0.1, followRange: 16, damage: 2,
		experience: 3, hurtSound: "minecraft:entity.endermite.hurt", deathSound: "minecraft:entity.endermite.death",
		spawnWeight: 1,
	},
	mobDrowned: {
		name: "minecraft:drowned", health: 20, walkSpeed: 0.055, followRange: 24, damage: 3,
		experience: 5, hurtSound: "minecraft:entity.drowned.hurt", deathSound: "minecraft:entity.drowned.death",
		spawnWeight: 5,
	},
	mobZombieVillager: {
		name: "minecraft:zombie_villager", health: 20, walkSpeed: 0.055, followRange: 24, damage: 3,
		experience: 5, hurtSound: "minecraft:entity.zombie_villager.hurt", deathSound: "minecraft:entity.zombie_villager.death",
		spawnWeight: 5, ageable: true,
	},
	mobPiglin: {
		name: "minecraft:piglin", health: 16, walkSpeed: 0.055, followRange: 24, damage: 5,
		experience: 5, hurtSound: "minecraft:entity.piglin.hurt", deathSound: "minecraft:entity.piglin.death",
		spawnWeight: 10, ageable: true,
	},
	mobHoglin: {
		name: "minecraft:hoglin", health: 40, walkSpeed: 0.06, followRange: 24, damage: 6,
		experience: 5, hurtSound: "minecraft:entity.hoglin.hurt", deathSound: "minecraft:entity.hoglin.death",
		spawnWeight: 8, ageable: true, knockbackResistance: 0.6,
	},
	mobZoglin: {
		name: "minecraft:zoglin", health: 40, walkSpeed: 0.06, followRange: 24, damage: 6,
		experience: 5, hurtSound: "minecraft:entity.zoglin.hurt", deathSound: "minecraft:entity.zoglin.death",
		spawnWeight: 8, fireImmune: true, knockbackResistance: 0.6,
	},
	mobPiglinBrute: {
		name: "minecraft:piglin_brute", health: 50, walkSpeed: 0.06, followRange: 24, damage: 7,
		experience: 5, hurtSound: "minecraft:entity.piglin_brute.hurt", deathSound: "minecraft:entity.piglin_brute.death",
		spawnWeight: 0,
	},
	mobBlaze: {
		name: "minecraft:blaze", health: 20, walkSpeed: 0.05, followRange: 24, damage: 6,
		experience: 10, hurtSound: "minecraft:entity.blaze.hurt", deathSound: "minecraft:entity.blaze.death",
		spawnWeight: 10, fireImmune: true,
	},
	mobGhast: {
		name: "minecraft:ghast", health: 10, walkSpeed: 0.02, followRange: 32, damage: 6,
		experience: 5, hurtSound: "minecraft:entity.ghast.hurt", deathSound: "minecraft:entity.ghast.death",
		spawnWeight: 8, fireImmune: true,
	},
	mobBogged: {
		name: "minecraft:bogged", health: 16, walkSpeed: 0.05, followRange: 16, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.bogged.hurt", deathSound: "minecraft:entity.bogged.death",
		spawnWeight: 0,
	},
	mobWitch: {
		name: "minecraft:witch", health: 26, walkSpeed: 0.05, followRange: 16, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.witch.hurt", deathSound: "minecraft:entity.witch.death",
		spawnWeight: 0,
	},
	mobPillager: {
		name: "minecraft:pillager", health: 24, walkSpeed: 0.05, followRange: 24, damage: 3,
		experience: 5, hurtSound: "minecraft:entity.pillager.hurt", deathSound: "minecraft:entity.pillager.death",
		spawnWeight: 0,
	},
	mobVindicator: {
		name: "minecraft:vindicator", health: 24, walkSpeed: 0.06, followRange: 24, damage: 5,
		experience: 5, hurtSound: "minecraft:entity.vindicator.hurt", deathSound: "minecraft:entity.vindicator.death",
		spawnWeight: 0,
	},
	mobWarden: {
		name: "minecraft:warden", health: 500, walkSpeed: 0.05, followRange: 24, damage: 30,
		experience: 5, hurtSound: "minecraft:entity.warden.hurt", deathSound: "minecraft:entity.warden.death",
		spawnWeight: 0, knockbackResistance: 1,
	},
	mobBreeze: {
		name: "minecraft:breeze", health: 30, walkSpeed: 0.055, followRange: 24, damage: 1,
		experience: 5, hurtSound: "minecraft:entity.breeze.hurt", deathSound: "minecraft:entity.breeze.death",
		spawnWeight: 0,
	},
	mobEvoker: {
		name: "minecraft:evoker", health: 24, walkSpeed: 0.05, followRange: 24, damage: 6,
		experience: 10, hurtSound: "minecraft:entity.evoker.hurt", deathSound: "minecraft:entity.evoker.death",
		spawnWeight: 0,
	},
	mobRavager: {
		name: "minecraft:ravager", health: 100, walkSpeed: 0.075, followRange: 24, damage: 12,
		experience: 20, hurtSound: "minecraft:entity.ravager.hurt", deathSound: "minecraft:entity.ravager.death",
		spawnWeight: 0, knockbackResistance: 0.75,
	},
	mobWither: {
		name: "minecraft:wither", health: 300, walkSpeed: 0.05, followRange: 32, damage: 8,
		experience: 50, hurtSound: "minecraft:entity.wither.hurt", deathSound: "minecraft:entity.wither.death",
		spawnWeight: 0, fireImmune: true,
	},
	mobElderGuardian: {
		name: "minecraft:elder_guardian", health: 80, walkSpeed: 0.03, followRange: 24, damage: 8,
		experience: 10, hurtSound: "minecraft:entity.elder_guardian.hurt", deathSound: "minecraft:entity.elder_guardian.death",
		spawnWeight: 0,
	},
	mobPhantom: {
		name: "minecraft:phantom", health: 20, walkSpeed: 0.08, followRange: 32, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.phantom.hurt", deathSound: "minecraft:entity.phantom.death",
		spawnWeight: 0, flying: true,
	},
	mobVex: {
		name: "minecraft:vex", health: 14, walkSpeed: 0.12, followRange: 24, damage: 3,
		experience: 3, hurtSound: "minecraft:entity.vex.hurt", deathSound: "minecraft:entity.vex.death",
		spawnWeight: 0, flying: true,
	},
	mobIronGolem: {
		name: "minecraft:iron_golem", health: 100, walkSpeed: 0.06, followRange: 24, damage: 15,
		experience: 15, hurtSound: "minecraft:entity.iron_golem.hurt", deathSound: "minecraft:entity.iron_golem.death",
		spawnWeight: 0, knockbackResistance: 1,
	},
	mobSnowGolem: {
		name: "minecraft:snow_golem", health: 4, walkSpeed: 0.05, followRange: 16, damage: 1,
		experience: 0, hurtSound: "minecraft:entity.snow_golem.hurt", deathSound: "minecraft:entity.snow_golem.death",
		spawnWeight: 0,
	},
	mobBee: {
		name: "minecraft:bee", health: 10, walkSpeed: 0.09, followRange: 16, damage: 2,
		experience: 1, hurtSound: "minecraft:entity.bee.hurt", deathSound: "minecraft:entity.bee.death",
		spawnWeight: 0, flying: true,
	},
	mobFox: {
		name: "minecraft:fox", health: 10, walkSpeed: 0.09, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.fox.hurt", deathSound: "minecraft:entity.fox.death",
		spawnWeight: 0, passive: true,
	},
	mobGoat: {
		name: "minecraft:goat", health: 10, walkSpeed: 0.07, followRange: 16, damage: 2,
		experience: 1, hurtSound: "minecraft:entity.goat.hurt", deathSound: "minecraft:entity.goat.death",
		spawnWeight: 0,
	},
	mobLlama: {
		name: "minecraft:llama", health: 15, walkSpeed: 0.055, followRange: 16, damage: 1,
		experience: 1, hurtSound: "minecraft:entity.llama.hurt", deathSound: "minecraft:entity.llama.death",
		spawnWeight: 0,
	},
	mobDolphin: {
		name: "minecraft:dolphin", health: 10, walkSpeed: 0.10, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.dolphin.hurt", deathSound: "minecraft:entity.dolphin.death",
		// 原版海豚在海洋群系的权重为 1–5；当前刷怪没有按海洋群系细分，
		// 取较低的 1，避免海豚挤占鱼类配额。
		spawnWeight: 1, passive: true, aquatic: true,
	},
	mobPanda: {
		name: "minecraft:panda", health: 20, walkSpeed: 0.05, followRange: 16, damage: 6,
		experience: 1, hurtSound: "minecraft:entity.panda.hurt", deathSound: "minecraft:entity.panda.death",
		spawnWeight: 0, ageable: true,
	},
	mobPolarBear: {
		name: "minecraft:polar_bear", health: 30, walkSpeed: 0.06, followRange: 16, damage: 6,
		experience: 1, hurtSound: "minecraft:entity.polar_bear.hurt", deathSound: "minecraft:entity.polar_bear.death",
		spawnWeight: 0,
	},
	mobWolf: {
		name: "minecraft:wolf", health: 8, walkSpeed: 0.08, followRange: 24, damage: 3,
		experience: 1, hurtSound: "minecraft:entity.wolf.hurt", deathSound: "minecraft:entity.wolf.death",
		spawnWeight: 0,
	},
	mobVillager: {
		name: "minecraft:villager", health: 20, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.villager.hurt", deathSound: "minecraft:entity.villager.death",
		spawnWeight: 1, passive: true,
	},
	mobWanderingTrader: {
		name: "minecraft:wandering_trader", health: 20, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.wandering_trader.hurt", deathSound: "minecraft:entity.wandering_trader.death",
		spawnWeight: 1, passive: true,
	},
	mobCat: {
		name: "minecraft:cat", health: 10, walkSpeed: 0.06, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.cat.hurt", deathSound: "minecraft:entity.cat.death",
		spawnWeight: 8, passive: true, ageable: true,
	},
	mobOcelot: {
		name: "minecraft:ocelot", health: 10, walkSpeed: 0.07, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.ocelot.hurt", deathSound: "minecraft:entity.ocelot.death",
		spawnWeight: 8, passive: true, ageable: true,
	},
	mobParrot: {
		name: "minecraft:parrot", health: 6, walkSpeed: 0.10, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.parrot.hurt", deathSound: "minecraft:entity.parrot.death",
		spawnWeight: 5, passive: true, flying: true,
	},
	mobBat: {
		name: "minecraft:bat", health: 6, walkSpeed: 0.10, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.bat.hurt", deathSound: "minecraft:entity.bat.death",
		spawnWeight: 10, passive: true, flying: true,
	},
	mobHorse: {
		name: "minecraft:horse", health: 20, walkSpeed: 0.08, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.horse.hurt", deathSound: "minecraft:entity.horse.death",
		spawnWeight: 5, passive: true, ageable: true,
	},
	mobDonkey: {
		name: "minecraft:donkey", health: 20, walkSpeed: 0.07, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.donkey.hurt", deathSound: "minecraft:entity.donkey.death",
		spawnWeight: 2, passive: true, ageable: true,
	},
	mobMule: {
		name: "minecraft:mule", health: 20, walkSpeed: 0.07, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.mule.hurt", deathSound: "minecraft:entity.mule.death",
		spawnWeight: 1, passive: true, ageable: true,
	},
	mobSkeletonHorse: {
		name: "minecraft:skeleton_horse", health: 15, walkSpeed: 0.08, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.skeleton_horse.hurt", deathSound: "minecraft:entity.skeleton_horse.death",
		spawnWeight: 1, passive: true,
	},
	mobZombieHorse: {
		name: "minecraft:zombie_horse", health: 15, walkSpeed: 0.08, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.zombie_horse.hurt", deathSound: "minecraft:entity.zombie_horse.death",
		spawnWeight: 1, passive: true,
	},
	mobCamel: {
		name: "minecraft:camel", health: 32, walkSpeed: 0.06, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.camel.hurt", deathSound: "minecraft:entity.camel.death",
		spawnWeight: 1, passive: true, ageable: true,
	},
	mobAllay: {
		name: "minecraft:allay", health: 20, walkSpeed: 0.10, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.allay.hurt", deathSound: "minecraft:entity.allay.death",
		spawnWeight: 1, passive: true, flying: true,
	},
	mobAxolotl: {
		name: "minecraft:axolotl", health: 14, walkSpeed: 0.08, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.axolotl.hurt", deathSound: "minecraft:entity.axolotl.death",
		spawnWeight: 5, passive: true, aquatic: true, ageable: true,
	},
	mobFrog: {
		name: "minecraft:frog", health: 10, walkSpeed: 0.07, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.frog.hurt", deathSound: "minecraft:entity.frog.death",
		spawnWeight: 5, passive: true, ageable: true,
	},
	mobTadpole: {
		name: "minecraft:tadpole", health: 6, walkSpeed: 0.06, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.tadpole.hurt", deathSound: "minecraft:entity.tadpole.death",
		spawnWeight: 5, passive: true, aquatic: true,
	},
	mobTurtle: {
		name: "minecraft:turtle", health: 30, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.turtle.hurt", deathSound: "minecraft:entity.turtle.death",
		spawnWeight: 5, passive: true, aquatic: true, ageable: true,
	},
	mobPufferfish: {
		name: "minecraft:pufferfish", health: 3, walkSpeed: 0.04, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.puffer_fish.hurt", deathSound: "minecraft:entity.puffer_fish.death",
		spawnWeight: 5, passive: true, aquatic: true,
	},
	mobGuardian: {
		name: "minecraft:guardian", health: 30, walkSpeed: 0.05, followRange: 24, damage: 4,
		experience: 10, hurtSound: "minecraft:entity.guardian.hurt", deathSound: "minecraft:entity.guardian.death",
		spawnWeight: 1, aquatic: true,
	},
	mobSlime: {
		name: "minecraft:slime", health: 16, walkSpeed: 0.05, followRange: 24, damage: 2,
		experience: 4, hurtSound: "minecraft:entity.slime.hurt", deathSound: "minecraft:entity.slime.death",
		spawnWeight: 10,
	},
	mobMooshroom: {
		name: "minecraft:mooshroom", health: 10, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 2, hurtSound: "minecraft:entity.cow.hurt", deathSound: "minecraft:entity.cow.death",
		spawnWeight: 1, passive: true, ageable: true,
	},
	mobSniffer: {
		name: "minecraft:sniffer", health: 14, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.sniffer.hurt", deathSound: "minecraft:entity.sniffer.death",
		spawnWeight: 1, passive: true, ageable: true,
	},
	mobArmadillo: {
		name: "minecraft:armadillo", health: 12, walkSpeed: 0.06, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.armadillo.hurt", deathSound: "minecraft:entity.armadillo.death",
		spawnWeight: 1, passive: true, ageable: true,
	},
	mobTraderLlama: {
		name: "minecraft:trader_llama", health: 30, walkSpeed: 0.055, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.llama.hurt", deathSound: "minecraft:entity.llama.death",
		spawnWeight: 1, passive: true,
	},
	mobArmorStand: {
		name: "minecraft:armor_stand", health: 20, walkSpeed: 0, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.armor_stand.hit", deathSound: "minecraft:entity.armor_stand.hit",
		spawnWeight: 1, passive: true, stationary: true,
	},
	mobStrider: {
		name: "minecraft:strider", health: 20, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.strider.hurt", deathSound: "minecraft:entity.strider.death",
		spawnWeight: 5, passive: true, fireImmune: true,
	},
	mobGlowSquid: {
		name: "minecraft:glow_squid", health: 10, walkSpeed: 0.03, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.glow_squid.hurt", deathSound: "minecraft:entity.glow_squid.death",
		spawnWeight: 10, passive: true, aquatic: true,
	},
	mobHappyGhast: {
		// 反编译 cwk.p()：MAX_HEALTH=20、MOVEMENT_SPEED=FLYING_SPEED=0.05。
		// 被动生物不使用 gmcs 的索敌 followRange（保持 0）。HappyGhast
		// 继承 Animal/AgeableMob，幼年 Ghastling 使用 Baby 元数据成长。
		name: "minecraft:happy_ghast", health: 20, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.happy_ghast.hurt", deathSound: "minecraft:entity.happy_ghast.death",
		spawnWeight: 0, passive: true, flying: true, ageable: true,
	},
	mobCamelHusk: {
		// 1.21.11 CamelHusk 继承 Camel，属性沿用 Camel.createAttributes
		// （32 生命、0.09 移速、0.42 跳跃强度、1.5 步骤高度），没有
		// ATTACK_DAMAGE 属性；MobCategory 为 monster，但 CamelAi 只有
		// Float/Panic/Look/RandomSit 等行为，没有攻击目标。
		name: "minecraft:camel_husk", health: 32, walkSpeed: 0.09, followRange: 0, damage: 0,
		experience: 1, hurtSound: "minecraft:entity.camel_husk.hurt", deathSound: "minecraft:entity.camel_husk.death",
		spawnWeight: 1, passive: true,
	},
	mobCreaking: {
		// Creaking.createAttributes：MAX_HEALTH=1、MOVEMENT_SPEED=0.4、
		// ATTACK_DAMAGE=3.0、FOLLOW_RANGE=32。Creaking 只在心脏唤醒时
		// 由 CreakingHeartBlockEntity 生成；它不出现在 biomeHostileMobs 的
		// pale_garden 列表中，因此不会进入通用群系刷怪池。
		name: "minecraft:creaking", health: 1, walkSpeed: 0.05, followRange: 32, damage: 3,
		experience: 0, hurtSound: "minecraft:entity.creaking.attack", deathSound: "minecraft:entity.creaking.death",
		spawnWeight: 1,
	},
	mobParched: {
		name: "minecraft:parched", health: 16, walkSpeed: 0.055, followRange: 24, damage: 2,
		experience: 5, hurtSound: "minecraft:entity.parched.hurt", deathSound: "minecraft:entity.parched.death",
		spawnWeight: 1,
	},
	mobZombieNautilus: {
		// 反编译 ZombieNautilus.createAttributes：AbstractNautilus 基础
		// 生命 15、攻击伤害 3.0、击退抗性 0.3，僵尸鹦鹉螺再把移动速度
		// 从 1.0 提到 1.1；ZombieNautilus.isBaby 恒为 false。
		name: "minecraft:zombie_nautilus", health: 15, walkSpeed: 0.055, followRange: 24, damage: 3,
		experience: 1, hurtSound: "minecraft:entity.zombie_nautilus.hurt", deathSound: "minecraft:entity.zombie_nautilus.death",
		spawnWeight: 1, aquatic: true, knockbackResistance: 0.3,
	},
	mobIllusioner: {
		name: "minecraft:illusioner", health: 32, walkSpeed: 0.05, followRange: 24, damage: 5,
		experience: 5, hurtSound: "minecraft:entity.illusioner.hurt", deathSound: "minecraft:entity.illusioner.death",
		spawnWeight: 1,
	},
	mobGiant: {
		name: "minecraft:giant", health: 100, walkSpeed: 0.05, followRange: 24, damage: 7,
		experience: 5, hurtSound: "minecraft:entity.zombie.hurt", deathSound: "minecraft:entity.zombie.death",
		spawnWeight: 1,
	},
	mobCopperGolem: {
		name: "minecraft:copper_golem", health: 12, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.copper_golem.hurt", deathSound: "minecraft:entity.copper_golem.death",
		spawnWeight: 0, passive: true,
	},
	mobNautilus: {
		name: "minecraft:nautilus", health: 20, walkSpeed: 0.05, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.nautilus.hurt", deathSound: "minecraft:entity.nautilus.death",
		spawnWeight: 0, passive: true, aquatic: true, ageable: true,
	},
	mobMannequin: {
		// Mannequin 继承 Avatar → LivingEntity；没有覆写 getHurtSound/
		// getDeathSound，因此使用 LivingEntity 默认的 generic 音效，而不是
		// ArmorStand 的 hit 音效。
		name: "minecraft:mannequin", health: 20, walkSpeed: 0, followRange: 0, damage: 0,
		experience: 0, hurtSound: "minecraft:entity.generic.hurt", deathSound: "minecraft:entity.generic.death",
		spawnWeight: 0, passive: true, stationary: true,
	}}

// 村民职业的固定编号；0 = 无业。编号只用于服务端交易表选择与
// entities.json 持久化，不要求与原版 villager_profession 注册表 ID 对齐；
// 同步 DATA_VILLAGER_DATA 时由 villagerProfessionRegistryID 映射为原版
// 注册表 ID（见 entity_part2.go）。
const (
	villagerProfessionUnemployed uint8 = iota
	villagerProfessionFarmer
	villagerProfessionFisherman
	villagerProfessionShepherd
	villagerProfessionFletcher
	villagerProfessionLibrarian
	villagerProfessionCartographer
	villagerProfessionCleric
	villagerProfessionArmorer
	villagerProfessionWeaponsmith
	villagerProfessionToolsmith
	villagerProfessionButcher
	villagerProfessionLeatherworker
	villagerProfessionStoneMason
	villagerProfessionNitwit
)

// mob 是一只服务器控制的生物。字段由 Server.entityMu 保护，
// 只在 Tick 与攻击处理中修改。
type mob struct {
	ID     int32
	UUID   [16]byte
	TypeID int32
	Kind   mobKind
	// Dim 是该生物所在维度（下界传送门跨维度传送时更新）。
	Dim world.Dimension

	X, Y, Z    float64
	Yaw, Pitch float32
	// HeadYaw 是最近一次发送给客户端的头部朝向（用于控制 Rotate Head 频率）。
	HeadYaw float32

	Health float32
	// ArrowCount 是插在生物身上的箭矢数量（原版 LivingEntity.DATA_ARROW_COUNT_ID，
	// 元数据索引 12）：非穿透箭命中存活/受伤目标时递增，每 20 tick 递减并同步。
	ArrowCount int32
	// Dead 为 true 时播放死亡动画，DeadTicks 到达上限后移除。
	Dead      bool
	DeadTicks int
	// Baby 表示幼年个体（AgeableMob 元数据索引 16）；AgeTicks 是剩余成长
	// tick，到 0 时转为成年（原版 BABY_START_AGE = -24000）。
	Baby     bool
	AgeTicks int
	// TadpoleAge 是蝌蚪的成长计时（原版 Tadpole.age：每 tick +1，达到
	// mobTadpoleGrowTicks 后长成青蛙，见 froglight.go）。entities_file.go
	// 没有对应字段，因此不随 entities.json 持久化；重载后的蝌蚪从 0 重新
	// 计时（不会立即成长）。
	TadpoleAge int
	// TicksLived 只用于猫/豹猫的 removeWhenFarAway 成年门槛，饱和在
	// 2401，避免为所有生物增加更大的计时字段。
	TicksLived uint16
	// LoveTicks 是求偶剩余 tick（原版 Animal.inLove，600 tick）；BreedCooldown
	// 是繁殖后的冷却（原版 ageUp(6000) 前不能再求偶）。
	LoveTicks     int
	BreedCooldown int
	// EggTicks 是鸡/海龟下一次下蛋（产卵）的倒计时（原版 Chicken.eggTime
	// 与海龟产卵计时都是 6000–12000 tick；两者按 Kind 分流，共用该字段）。
	EggTicks int
	// CureTicks 是僵尸村民用金苹果开始治愈后的剩余转化 tick（原版
	// ZombieVillager.villagerConversionTime，3600–5999）；0 表示未在治愈。
	CureTicks int
	// CatGiftTicks 是已驯服猫距下一次送礼累计的 tick：每 tick 自增，达到
	// mobCatGiftIntervalTicks 后若主人在附近就送出礼物并清零。不持久化，
	// 生物重新载入后从 0 重新计时。
	CatGiftTicks int
	// CatHissCooldown 是猫对幻翼发出嘶嘶声/开始躲避后的剩余冷却（见
	// mob_ai.go 的 tickCatPhantomHiss）；不持久化，重载后从 0 重新计时。
	CatHissCooldown int
	// Size 是岩浆怪/史莱姆体型（原版 Slime.getSize）；其他生物为 0。
	// Split 防止死亡动画期间重复分裂。
	Size  int
	Split bool
	// Saddle 表示可骑乘生物已装备鞍/挽具（猪、快乐恶魂、鹦鹉螺等；
	// 具体同步方式由各生物分支决定）。
	Saddle bool
	// Sheared 表示羊已被剪毛（原版 Sheep.getSheared）。
	Sheared bool
	// CatCollarColor 是猫的项圈颜色（原版 Cat.DATA_COLLAR_COLOR，
	// DyeColor 枚举序号：0 white … 15 black）。原版 defineSynchedData 的
	// 默认值是红色 14；旧存档缺少该项圈字段时也按红色恢复。
	CatCollarColor uint8
	// CustomName/CustomNameVisible 是命名牌设置的自定义名称。
	CustomName        string
	CustomNameVisible bool
	// LeashHolder 是牵引到玩家的 UUID；LeashHolderID 是本 tick 解析出的
	// 运行时实体 ID（0 表示未解析/无牵引）。
	LeashHolder   [16]byte
	LeashHolderID int32
	// Tamed/Sitting 是可驯服生物（猫/狼/鹦鹉/鹦鹉螺）的 TamableAnimal
	// 状态；豹猫不可驯服，只使用 Trusting（见下）。Owner 是最近一次驯服
	// 它的玩家名。
	Tamed   bool
	Sitting bool
	Owner   string
	// Trusting 是豹猫的信任状态（原版 Ocelot.DATA_TRUSTING）：喂食猫食
	// （生鳕鱼/生鲑鱼）后按原版 1/3 概率建立信任。信任不是驯服，不设置
	// Tamed/Owner，只让豹猫停止躲避玩家。entities_file.go 没有对应字段，
	// 因此该状态不随 entities.json 持久化，存档重载后会丢失。
	Trusting bool
	// Passenger 是坐在该生物上的主骑手（控制 Move Vehicle/跳跃的玩家）；
	// Passenger2–Passenger4 是后续乘客。骆驼/骆驼尸壳最多 2 名，快乐恶魂
	// 最多 4 名（1.21.11 HappyGhast.canAddPassenger），其他生物恒为 nil。
	Passenger  *session
	Passenger2 *session
	Passenger3 *session
	Passenger4 *session
	// HappyGhastHealTicks 是快乐恶魂自生成起累计的 tick 数，用于原版
	// HappyGhast.continuousHeal 的 tickCount % 20/600 治疗判定；不持久化
	// （原版 tickCount 也在重载后重新计数）。
	HappyGhastHealTicks int
	// Chest 表示箱子驴/骡/羊驼已装备箱子（AbstractChestedHorse.DATA_ID_CHEST，
	// 元数据索引 18）。LlamaStrength 是羊驼强度 1–5，与 Chest 一起决定
	// 箱子库存格数（3 × strength）；其他生物忽略该字段。
	Chest         bool
	LlamaStrength int
	// TraderLlamaLeashedToTrader 标记商队羊驼是经流浪商人行为自动拴到
	// 商人身上的（原版 WanderingTraderSpawner 的 setLeashedTo）。玩家/绳结
	// 牵引不会设置该标记，因此商人消失时只解除自动牵引。
	TraderLlamaLeashedToTrader bool
	// Storage 是箱子驴/骡/羊驼的库存（驴/骡 15 格，羊驼 3 × strength 格）；
	// nil 表示没有箱子。由 entityMu 与容器窗口共同保护，随 entities.json
	// 持久化。
	Storage []item.Stack
	// Equipment 是生物的 7 个协议装备槽（0–6，含 body；自然生成时随机装备）。
	Equipment [protocol.EquipmentSlotCount]item.Stack
	// EquipmentDropped 防止死亡后重复掉落装备。
	EquipmentDropped bool
	// ArmorStandFlags 是 1.21.11 ArmorStand.DATA_CLIENT_FLAGS 的位掩码：
	// bit0 小号、bit2 显示手臂、bit3 无底座、bit4 Marker。
	ArmorStandFlags byte
	// ArmorStandPose 依次保存 Head/Body/LeftArm/RightArm/LeftLeg/RightLeg
	// 的 (x,y,z) 旋转；默认值见 armorStandDefaultPose。
	ArmorStandPose [6][3]float32
	// ArmorStandInvisible 是 ArmorStand.NBT 的 Invisible；它通过实体共享
	// flags 的 bit5 同步给客户端，而不是 ArmorStand 自己的 flags。
	ArmorStandInvisible bool
	// ArmorStandDisabledSlots 是 ArmorStand.DisabledSlots：bit0–6 禁止交互，
	// bit8–14 禁止取出，bit16–22 禁止放入。
	ArmorStandDisabledSlots int32
	// ArmorStandLastHit 是上一次挥击音效的世界 tick（原版 ArmorStand.lastHit）；
	// 5 tick 内的重复攻击只播放晃动/受击音效，不破坏盔甲架。
	ArmorStandLastHit int64
	// ArmorStandDropStandItem 表示破坏时应掉落盔甲架物品本身；
	// ArmorStandItemDropped 防止死亡动画期间重复掉落。
	ArmorStandDropStandItem bool
	ArmorStandItemDropped   bool
	// MannequinLayers 是 1.21.11 Avatar.DATA_PLAYER_MODE_CUSTOMISATION 的
	// 可见模型层位掩码（bit=1 显示，默认 0x7F 显示全部）；NBT/数据命令中的
	// hidden_layers 保存它的反码列表。MainHand/Pose 对应 main_hand、pose；
	// 默认右手、站立姿态。
	MannequinLayers      byte
	MannequinMainHand    byte
	MannequinPose        byte
	MannequinImmovable   bool
	MannequinDescription string
	MannequinHideDesc    bool
	MannequinProfileName string
	MannequinProfileUUID [16]byte
	// MannequinProfileProperties 是 profile.properties 的顺序列表。
	// 使用指针让非 Mannequin 生物不承担 slice header 的常驻缓存成本。
	MannequinProfileProperties *profileProperties

	AttackCooldown int
	// PufferPoisonCooldown 是河豚下一次给附近玩家施加中毒的冷却 tick。
	PufferPoisonCooldown int
	// DolphinGraceCooldown 是海豚下一次扫描并刷新“海豚的恩惠”的剩余冷却
	// tick（见 dolphin.go）；0 表示本 tick 扫描并给附近水中玩家施加效果。
	DolphinGraceCooldown int
	// FrogEatCooldown 是青蛙吞食小史莱姆/岩浆怪后的冷却 tick。
	FrogEatCooldown int
	// FrogVariant 是青蛙变体（0 temperate、1 warm、2 cold，见 froglight.go）；
	// 生成时按群系判定，只决定吞食后生成的蛙明灯，并随 entities.json 持久化。
	FrogVariant uint8
	// FrogTongueState/FrogTongueTicks/FrogTongueTargetID 是 ShootTongue
	// 的舌头攻击状态：目标为 minecraft:frog_food 且 Size==1 的史莱姆/
	// 岩浆怪；FrogTongueTargetID 同步到 DATA_TONGUE_TARGET_ID（索引 18）。
	FrogTongueState    frogTongueState
	FrogTongueTicks    int
	FrogTongueTargetID int32
	// DuplicationCooldown 是 Allay 复制后的冷却 tick（见 allay.go）；
	// 剩余值随 entities.json 的 duplication_cooldown 字段持久化。
	DuplicationCooldown int
	// AllayDancing 是最近一次同步给客户端的 Allay 跳舞元数据状态（原版
	// DATA_DANCING，索引 16）。只在状态变化时广播，不持久化。
	AllayDancing bool
	// AllayHeld/AllayHeldTicks 是 Allay 携带的物品与投递倒计时（拾取或
	// 玩家给予时设置，见 allay_delivery.go）。两者随 entities.json 持久化，
	// 避免重启时携带中的物品被静默丢弃（原版 Allay 的 Inventory NBT）。
	AllayHeld      item.Stack
	AllayHeldTicks int
	// AllayPickupCooldown 是 Allay 投递物品后的拾取冷却 tick（避免它立刻
	// 捡回自己刚放下的物品）。
	AllayPickupCooldown int
	// AllayTargetID 是 Allay 当前飞向的拾取目标（掉落物实体 ID，0 表示没有
	// 目标）。只记实体 ID：位置每 tick 按 s.items 里的当前坐标重新读取，
	// 目标消失/走远时按 ID 立即失效（见 allay_delivery.go）。
	AllayTargetID int32
	// AllayLikedPlayer/AllayLikedPlayerSet 是最后一次从玩家手里接过物品时
	// 记录的 UUID（原版 Brain LIKED_PLAYER 记忆，AllayAi.getLikedPlayer 在
	// 64 格内解析）。Set 区分“没有记忆”与全零 UUID 的测试会话。原版 Allay
	// 的 NBT 只保存 listener 与 DuplicationCooldown，不保存 brain 记忆，
	// 因此这两个字段不随 entities.json 持久化。
	AllayLikedPlayer    [16]byte
	AllayLikedPlayerSet bool
	// CopperHeld 是铜傀儡最多携带的一件物品（见 copper_golem.go）。
	// CopperTargetID 是旧的掉落物近似路径正在走向的实体 ID；
	// CopperTargetTicks 用于放弃长时间不可达的掉落物目标。
	// CopperContainer/HasCopperContainer 是已选中的铜箱子源或箱子投递目标，
	// CopperSearchCooldown 避免每 tick 重新扫描方块。
	// CopperDeliveryQueued 防止同一 tick 重复排队取物/投递事务。
	// CopperLightningBoltID 记录最近一次已处理的闪电实体 ID，避免同一道
	// 闪电每 tick 重置氧化计时（对应原版 lastLightningBoltUUID）。
	CopperHeld            item.Stack
	CopperTargetID        int32
	CopperTargetTicks     int
	CopperPickupCooldown  int
	CopperContainer       [3]int
	HasCopperContainer    bool
	CopperSearchCooldown  int
	CopperDeliveryQueued  bool
	CopperLightningBoltID int32
	// CopperWeatherState 对应 1.21.11 CopperGolem.DATA_WEATHER_STATE
	// （0 unaffected、1 exposed、2 weathered、3 oxidized），随元数据索引 16
	// 同步；CopperWeatherAt 对应服务端字段 next_weather_age：-1 表示尚未
	// 排程，-2 表示已打蜡（原版用该哨兵值停止氧化），0 表示已进入 oxidized
	// 后的“可转化”状态，其余为绝对 worldAge。CopperWaxed 只是服务端的
	// 可测试镜像，原版没有单独的 "waxed" 实体元数据。CopperHeld 与这三者
	// 都随 entities.json 持久化（原版 CopperGolem 的 NBT 字段）。
	CopperWeatherState uint8
	CopperWeatherAt    int64
	CopperWaxed        bool
	// HasHeart 与 HeartDim/HeartX/HeartY/HeartZ 记录鸣骇者绑定的
	// minecraft:creaking_heart 方块。原版心脏没有生命值：本体受到的伤害只
	// 刷新 CreakingHeartCrackTicks（100 tick 裂纹发射器），8 tick 无敌动画
	// 内的重复命中被 CreakingHurtTicks 忽略（见 creaking_heart.go）。
	HasHeart               bool
	HeartDim               world.Dimension
	HeartX, HeartY, HeartZ int
	// CreakingHeartCrackTicks 是心脏裂纹发射器剩余 tick（原版
	// HURT_CALL_TOTAL_TICKS=100）；只存内存。
	CreakingHeartCrackTicks int
	// CreakingHurtTicks 是原版 INVULNERABILITY_ANIMATION_DURATION 的剩余。
	CreakingHurtTicks int
	// CreakingActive/CreakingCanMove 对应原版 DATA_IS_ACTIVE/DATA_CAN_MOVE
	// 的服务器端状态：被注视激活后冻结，玩家移开视线后恢复移动。
	CreakingActive  bool
	CreakingCanMove bool
	// CreakingSpawnChecked 在新建鸣骇者（addMob）时置 true；从 entities.json
	// 恢复的实体保持 false，由 restoreCreakingHeartBindings 依据已保存的
	// 心脏方块状态重建绑定。CreakingRestoreTicks 限制等待区块加载的重试窗口。
	CreakingSpawnChecked bool
	CreakingRestoreTicks int
	// SheepEatCooldown 是剪毛后的羊吃草重新长毛的冷却 tick。
	SheepEatCooldown int
	// ParrotImitateCooldown 是鹦鹉模仿附近敌对生物音效的冷却 tick
	// （原版 Parrot 的模仿行为；见 tickParrotImitationLocked）。
	ParrotImitateCooldown int
	// PortalCooldown 是跨维度传送后的冷却剩余 tick；PortalTicks 是在下界
	// 传送门方块内连续停留的 tick，达到 entityPortalDelayTicks 后传送
	// （非玩家实体的近似实现，见 portals.go）。两者都不随存档持久化。
	PortalCooldown int
	PortalTicks    int
	// WolfWet 记录狼离开水体后仍处于湿身状态；WolfShakeCooldown 是抖水
	// 音效的冷却 tick。两者都是瞬时状态，不写入 entities.json。
	WolfWet           bool
	WolfShakeCooldown int
	// WolfHealthSynced 是最近一次同步给客户端的狼生命值（LivingEntity
	// health，索引 9），供原版客户端计算尾巴角度。
	WolfHealthSynced float32
	// StriderCold 表示炽足兽正在主世界离开岩浆后颤抖/受寒（原版
	// Strider.DATA_SUFFOCATING，索引 18）。该状态降低服务端驱动的移动速度。
	StriderCold bool
	// NoActionTime 对应原版 Mob.noActionTime：远离玩家且长期未进入
	// 32 格范围时，每 tick 有 1/800 概率触发随机消失。
	NoActionTime int
	// PersistenceRequired 对应原版 PersistenceRequired；显式标记后不按距离
	// despawn（命令/NBT 生成常用于固定刷怪点）。
	PersistenceRequired bool
	// NoAI 对应原版 NoAI；停止寻路、游荡和主动攻击，但基础环境/生命
	// 结算仍会继续。
	NoAI bool
	// Invulnerable 对应原版 Invulnerable；普通伤害不生效，/kill 仍可移除。
	Invulnerable bool
	// Glowing 对应实体共享 flags 的发光位（bit 6）。
	Glowing bool
	// WasInRange 记录上一帧是否处于可攻击状态（用于进入攻击距离时的抬手）。
	WasInRange bool
	// HurtCooldown 是受击无敌帧剩余 tick。
	HurtCooldown int
	// PrevHealth 是上一帧结算后的生命值，用于检测在 tickMobs 之外结算的
	// 伤害（箭矢/投掷物/爆炸/环境），供末影人受伤传送判定使用
	// （见 tickEndermanTeleport）。由 entities.json 恢复的生物为 0，
	// 首次 tickMobs 只同步基准、不会误判受伤。
	PrevHealth float32
	// CarriedBlock 是末影人 DATA_CARRY_STATE（元数据索引 16，
	// OPTIONAL_BLOCK_STATE）的服务端状态：0 表示空手，否则为方块状态
	// 全局 ID。拾取只接受 #minecraft:enderman_holdable 标签内的方块
	// （见 enderman.go），随 entities.json 持久化。
	CarriedBlock uint16
	// StuckTicks 记录被挡住而无法移动的 tick 数（触发侧移避障）。
	StuckTicks int
	// Path/PathStep/PathGoalX/PathGoalZ 是 A* 寻路状态：路径跟随到完成为止；
	// 目标移动超过 2 格（或路径与地形不符）时重算。
	Path      []world.PathNode
	PathStep  int
	PathGoalX float64
	PathGoalZ float64
	// Path3D 表示 Path 由三维寻路生成（水生/飞行），followMobPath3D 使
	// 用三维移动而不是地表 mobGroundY。
	Path3D bool
	// PathCooldown 是 A* 搜索失败后的重试冷却（避免对不可达目标每 tick 搜索）。
	PathCooldown int
	// DoorClosePos/DoorCloseTicks 是生物打开的木门/栅栏门位置与关门倒计时：
	// 生物离开门（mobDoorCloseDistance）或倒计时归零后关门（见
	// advanceMobDoorClose）。瞬时状态，不写入 entities.json。
	DoorClosePos   [3]int
	DoorCloseTicks int
	// WanderX/WanderY/WanderZ 是游荡目标；WanderTicks 归零时重新选择。
	// WanderY 只被水生生物使用（水下三维游动）。
	WanderX, WanderY, WanderZ float64
	WanderTicks               int
	// PanicTicks 是受击后逃跑的剩余 tick（原版 PanicGoal：
	// getLastHurtByMobTimestamp 起 100 tick 内逃跑）；PanicX/PanicZ 是
	// 逃跑时远离的威胁位置（攻击者）。
	PanicTicks int
	PanicX     float64
	PanicZ     float64
	// SwimTicks 是水生生物重新选择游动方向的倒计时（见 swimMob）。
	SwimTicks int
	// Fuse 是苦力怕引信剩余 tick（>0 表示已点燃）。
	Fuse int
	// ReinforcementChance 是原版 Zombie 的 spawn_reinforcements 属性
	// （0–0.1，生成时随机）；ReinforcementCalls 是已呼叫增援次数，
	// gmcs 用它限制单只僵尸最多呼叫 3 次。
	ReinforcementChance float64
	ReinforcementCalls  int
	// BreakDoorPos/BreakDoorTicks/BreakDoorProgress 是僵尸 BreakDoorGoal
	// 正在破坏的木门位置、已累计 tick（原版上限 240）与已广播的 0–10
	// 破坏进度。只在僵尸与目标之间检测到关闭木门时非零。
	BreakDoorPos      [3]int
	BreakDoorTicks    int
	BreakDoorProgress int8
	// Charged 表示苦力怕被闪电充能（原版 powered）。
	Charged bool
	// ShootCooldown 是骷髅的射击冷却（tick）；SummonCooldown 是唤魔者
	// 召唤恼鬼的独立冷却，避免每 tick 重复召唤。
	ShootCooldown  int
	SummonCooldown int
	// ShulkerTeleportCooldown 是潜影贝距离下一次可尝试传送的剩余 tick
	// （受击传送与失支撑传送共用，见 shulker.go）。
	ShulkerTeleportCooldown int
	// RoarCooldown 是劫掠兽咆哮的剩余冷却。
	RoarCooldown int
	// SilverfishWakeTicks 是蠹虫“唤醒同伴”的剩余倒计时（原版 daf$b /
	// SilverfishWakeUpFriendsGoal）：受击时置为 20，归零时扫描附近的
	// infested 方块并生成蠹虫（见 silverfish.go）。
	SilverfishWakeTicks int
	// WitchDrinkTicks/WitchPotionID 是女巫自饮药水（原版 daj.d_()）的剩余
	// tick 与正在饮用的药水（1-based potion_contents id）；WitchFireHurtTicks
	// 是最近一次火焰伤害的记忆窗口（原版 getLastDamageSource 的 40 tick
	// 有效期，见 mob_ai.go 的 tickWitchDrinking）。
	WitchDrinkTicks    int
	WitchPotionID      int32
	WitchFireHurtTicks int
	// RamCooldown 是山羊冲撞后的剩余冷却（命中后写入，每 tick 递减）；
	// Ramming 表示本 tick 处于冲撞冲刺中；RamChargeTicks 是本次冲刺已
	// 持续的 tick 数（蓄力判定，见 goatRamStep）。
	RamCooldown    int
	Ramming        bool
	RamChargeTicks int
	// CamelDashCooldown 是骆驼冲刺剩余冷却（原版 Camel.dashCooldown，
	// 触发后为 55 tick）；CamelDashing 对应同步字段 Camel.DASH（元数据
	// 索引 18，驱动冲刺动画）。
	CamelDashCooldown int
	CamelDashing      bool
	// CamelDashVelX/Y/Z 是服务端推进冲刺时的速度（方块/tick），仅冲刺
	// 期间使用；原版客户端用同一冲量移动，服务端按相同的重力/摩擦推进。
	CamelDashVelX, CamelDashVelY, CamelDashVelZ float64
	// NautilusDashCooldown/NautilusDashing 对应 1.21.11 AbstractNautilus 的
	// dashCooldown 与 DASH 同步字段：骑手释放 START_RIDING_JUMP 后进入 40
	// tick 冷却，DASH 在约 5 tick 后自动清除（见 tickNautilusDash）。
	NautilusDashCooldown int
	NautilusDashing      bool
	// NautilusDashVelX/Y/Z 是服务端推进鹦鹉螺冲刺时的速度（方块/tick）。
	NautilusDashVelX, NautilusDashVelY, NautilusDashVelZ float64
	// NautilusRiderEffectTicks 是骑手 Breath of the Nautilus 的刷新倒计时：
	// AbstractNautilus.applyEffects 每 40 tick 刷新 60 tick 效果，缺少效果时
	// 立即补上。该计时是瞬时状态，不写入 entities.json。
	NautilusRiderEffectTicks int
	// BatResting 是蝙蝠倒挂休息状态（原版 Bat.DATA_IDLE bit0）。休息时
	// 服务端把蝙蝠贴到上方实心方块下并停止移动；附近玩家、受击或头顶
	// 方块消失时唤醒。该状态是瞬时状态，不写入 entities.json。
	BatResting bool
	// FoxSleeping/FoxIdleTicks/FoxRestX/FoxRestZ 是狐狸白天睡觉状态（见
	// tickFoxSleep）：连续静止达到 foxSleepIdleTicks 后进入 Pose.SLEEPING，
	// 受击/玩家靠近/夜晚唤醒。睡觉姿态是瞬时状态，不写入 entities.json。
	FoxSleeping  bool
	FoxIdleTicks int
	FoxRestX     float64
	FoxRestZ     float64
	// HoglinOverworldTicks 是疣猪兽在主世界连续停留的 tick 数；达到
	// hoglinZoglinConversionTicks（原版 15 秒）后转化为僵尸疣猪兽，回到
	// 下界清零。该计时是瞬时状态，不写入 entities.json。
	HoglinOverworldTicks int
	// HorseJumpStrength 是 AbstractHorse 的 jump_strength 属性（原版
	// Horse/SkeletonHorse 生成时为 0.4–1.0、Donkey/Mule 为 0.5、
	// ZombieHorse 为 0.5–0.7），由 addMob 写入；entities.json 未持久化该
	// 属性，读档后由 horseJumpStrength 回退到基础值。HorseJumping/HorseJumpVelY
	// 是服务端推进的跳跃竖直速度（水平移动仍以客户端 Move Vehicle 为准）。
	HorseJumpStrength float64
	HorseJumping      bool
	HorseJumpVelY     float64
	// HorseStanding/HorseStandingTicks 对应 AbstractHorse.DATA_ID_FLAGS
	// bit5（0x20）：handleStartJump 后保持 20 tick，用于客户端跳跃抬身动画。
	HorseStanding      bool
	HorseStandingTicks int
	// LeapCooldown 是旋风人跳跃规避的剩余冷却。
	LeapCooldown int
	// WitherBreakTicks 是凋灵下一次破坏周围方块的倒计时。
	WitherBreakTicks int
	// AirTicks/DrownCooldown 是生物水下氧气与溺水伤害间隔。
	AirTicks      int
	DrownCooldown int
	// BubbleColumnVelY 是气泡柱对生物的每 tick 垂直速度（方块/tick）。
	// 灵魂沙柱持续向上加速、岩浆柱向下加速，离开柱体后按阻力衰减到 0
	// （见 mobBubbleColumnStep）。瞬时状态，不写入 entities.json。
	BubbleColumnVelY float64
	// WardenAnger/WardenDarknessCooldown 是监守者的愤怒值与黑暗脉冲冷却。
	WardenAnger            int
	WardenDarknessCooldown int
	// WitherSummoned 标记凋灵是否已经在半血阶段召唤过凋灵骷髅。
	WitherSummoned bool
	// PandaVariant/PandaHiddenVariant 是熊猫主基因与隐藏基因（0 normal、
	// 1 lazy、2 worried、3 playful、4 brown、5 weak、6 aggressive）。
	// 隐藏基因参与繁殖时的子代基因选择；主基因同步到客户端。
	PandaVariant       uint8
	PandaHiddenVariant uint8
	// PandaFlags 是 metadata 22 的标志位（bit2 打喷嚏、bit4 翻滚、
	// bit8 坐下、bit16 仰卧）。PandaRollTicks 是翻滚剩余 tick；
	// PandaSneezeTicks 是当前喷嚏已持续的 tick（原版 sneezeTime）；
	// PandaEatTicks 是进食计数（原版 eatCounter，metadata 19，0 表示未进食）。
	PandaFlags       uint8
	PandaRollTicks   int
	PandaSneezeTicks int
	PandaEatTicks    int
	// PandaOnBackCooldown 是仰卧结束后的再次仰卧冷却（原版 200 tick）。
	PandaOnBackCooldown int
	// PandaHopVelocity/PandaHopGroundY 是跳跃的垂直速度与起跳地面高度。
	// 熊猫打喷嚏惊吓跳跃与兔子平地跳跃共用同一套原版跳跃初速 0.42、
	// 重力 0.08、阻力 0.98 驱动的有界跳跃（字段名沿用熊猫的历史命名）。
	PandaHopVelocity float64
	PandaHopGroundY  float64
	// ArmadilloState 是犰狳 DATA_STATE（1.21.11 Armadillo.State 枚举序号：
	// idle=0、rolling=1、scared=2、unrolling=3）。ArmadilloStateTicks 是
	// 当前状态已持续的 tick；ArmadilloDangerTicks 是 danger_detected_recently
	// 记忆的剩余 TTL（0–80，威胁存在时每 tick 重置为 80）；
	// ArmadilloPeekTicks 是 scared 状态下下一次 peek 的倒计时。
	ArmadilloState       armadilloState
	ArmadilloStateTicks  int
	ArmadilloDangerTicks int
	ArmadilloPeekTicks   int
	// AxolotlPlayingDead 是 Axolotl.DATA_PLAYING_DEAD（索引 18）的服务端
	// 状态；AxolotlPlayDeadTicks 是剩余 200 tick 的倒计时。受击时由
	// Axolotl.hurtServer 的 1/3 概率与水中/非致命条件触发，装死期间停止
	// 移动与攻击，结束后自动恢复。
	AxolotlPlayingDead   bool
	AxolotlPlayDeadTicks int
	// AxolotlVariant 是美西螈变体（0 lucy、1 wild、2 gold、3 cyan、4 blue）。
	// 原版在 Axolotl.finalizeSpawn 的生成组数据里从 5 种变体随机选取；
	// 当前生成路径还没随机（自然生成固定为 0 lucy），只由美西螈桶
	// 收起/释放往返这个值。
	AxolotlVariant uint8
	// BeeNectar/BeeStay/BeeCooldown/BeeTarget* 是蜜蜂授粉与归巢状态。
	// BeeTarget 为花朵或蜂巢坐标；BeeStay 表示在蜂巢内停留的剩余 tick。
	BeeNectar   bool
	BeeStay     int
	BeeCooldown int
	BeeTargetX  float64
	BeeTargetY  float64
	BeeTargetZ  float64
	// BeeStung/BeeStingTicks 记录蜜蜂已蜇刺（失去螫针）与距死亡的剩余 tick。
	BeeStung      bool
	BeeStingTicks int
	// SnifferState/SnifferTicks/SnifferCooldown 是嗅探兽的挖掘循环状态
	// （原版 Sniffer.State：空闲/嗅探/挖掘）。SnifferTicks 是当前状态的
	// 剩余 tick，SnifferCooldown 是距离下一次可挖掘的剩余 tick。
	SnifferState    snifferState
	SnifferTicks    int
	SnifferCooldown int
	// Angry 标记末影人是否已被激怒（被注视或受击后敌视玩家）。
	Angry bool
	// HurtByName/HurtByTicks 记录最近一次近战攻击者的玩家名与仇恨剩余
	// tick（原版 LivingEntity.getLastHurtByMob）；用于中立/敌对生物优先
	// 追打刚刚攻击自己的玩家，而不是永远选择最近的玩家。
	HurtByName  string
	HurtByTicks int
	// HurtByMobID/HurtByMobTicks 是最近攻击自己的生物实体 ID 与仇恨窗口；
	// 供僵尸/傀儡/狼等生物间仇恨与反击使用。
	HurtByMobID    int32
	HurtByMobTicks int
	// TargetName 是当前玩家目标名；同一目标仍有效时保持，避免每 tick
	// 在多个玩家之间抖动（原版 TargetGoal 的持续性）。
	TargetName string
	// LifeTicks 是唤魔者召唤的恼鬼剩余寿命（原版 Vex 约 60 秒）。
	LifeTicks int
	// RaidCaptain 标记该生物是袭击波次/巡逻队生成的袭击队长（原版
	// Raider 的 isCaptain）：每个波次只标记一只劫掠者，死亡时给击杀玩家
	// 施加不祥之兆。该标记通过 Raider.DATA_IS_CAPTAIN 元数据同步给客户端
	// （见 entity_part2.go 的 mobMetadataPackets）。
	RaidCaptain bool
	// FireTicks 是剩余着火 tick（原版 Entity.remainingFireTicks）：> 0 时每秒
	// 受 1 点火焰伤害、入水清零，并通过实体共享标志 bit0 同步给客户端。
	FireTicks int
	// TicksFrozen 是累计冻结 tick（原版 Entity.ticksFrozen，0–140）：处于细雪
	// 时按重叠的细雪方块数累加，离开后每 tick 降 2，火/岩浆清零；
	// FreezeHurtCooldown 是完全冻结后下一次冻结伤害的倒计时。
	TicksFrozen        int
	FreezeHurtCooldown int
	// FireSynced 是最近一次同步给客户端的着火标志（变化时才发包）。
	FireSynced bool
	// PrevX/PrevZ 是上一 tick 的水平位置（原版 Entity.oldPosition），
	// 供甜浆果丛等“方块内移动”判定使用；不持久化，
	// (0,0) 表示基准位置尚未初始化。
	PrevX, PrevZ float64
	// LookTarget/LookTicks 是“看向玩家”的当前目标与剩余注视 tick
	// （原版 LookAtPlayerGoal，不持久化）。
	LookTarget *session
	LookTicks  int
	// Effects 是药箭/药水施加在生物上的状态效果（固定数组避免每只生物
	// 持有一个 map；由 entityMu 保护）。目前实现了持续时间的递减，
	// 以及中毒/凋零/再生的周期结算。
	Effects [mobEffectCount]mobEffectInstance

	// TradeOffers/TradeXP/TradeLevel/TradeRestockAt 是村民/流浪商人的
	// 交易状态；由 entityMu 保护。TradeRestockAt 为世界时间，到期后
	// 打开交易窗口时重置所有报价的使用次数。
	TradeOffers    []merchantOffer
	TradeXP        int32
	TradeLevel     int32
	TradeRestockAt int64
	// WanderingTraderInvisible 是最近一次同步给客户端的隐身共享 flags
	// （原版 WanderingTrader 夜晚喝隐身药水、白天喝牛奶）。
	WanderingTraderInvisible bool
	// Profession 是村民职业（villagerProfession* 常量，0 = 无业）；
	// JobSite 是被认领的工作站方块坐标，HasJobSite 为 false 时无意义。
	// 放置工作站方块时转职（见 merchant.go 的 claimVillagerJobSite），
	// 工作站被移除时清除坐标但保留职业；由 entityMu 保护。
	Profession uint8
	JobSite    [3]int
	HasJobSite bool
	// VillagerProfessionSynced/VillagerLevelSynced 是最近一次通过
	// DATA_VILLAGER_DATA 元数据发给客户端的职业与等级（等级已按原版
	// VillagerData 规则钳制到至少 1）；tickMobs 用它们检测变化并避免
	// 重复广播。由 entityMu 保护。
	VillagerProfessionSynced uint8
	VillagerLevelSynced      int32
	// VillagerGossipName/Reputation/Ticks 是简化 gossip：只保存最近一次
	// 攻击者的名字/类型名与负面声望，Ticks 归零后清空。原版维护最多
	// MAX_GOSSIP_TOPICS 个条目并每天衰减；gmcs 用单槽近似（见 ai_village.go）。
	VillagerGossipName       string
	VillagerGossipReputation int
	VillagerGossipTicks      int
	// VillageGolemSpawnPending 表示村民受击后需要在下一次 tick 重新检查
	// 村庄铁傀儡生成条件。VillageGolemCooldown 防止连续受击反复生成。
	VillageGolemSpawnPending bool
	VillageGolemCooldown     int
	// VillagerSchedulePhase/Target/TargetSet/Cooldown 是简化工作/休息日程的
	// 运行时状态（见 ai_village.go）：Phase 是当前时段，Target 是工作站或
	// 床方块坐标，Cooldown 用于限制床扫描重试。均为内存态，不持久化。
	VillagerSchedulePhase     uint8
	VillagerScheduleTarget    [3]int
	VillagerScheduleTargetSet bool
	VillagerScheduleCooldown  int
	// IronGolemPatrolX/Z 是铁傀儡首次 tick 时记录的巡逻中心；PatrolSet
	// 区分未初始化与合法坐标，PatrolWait 是到达巡逻点后的停留倒计时
	// （见 ai_iron_golem.go）。巡逻目标复用 WanderX/WanderZ/WanderTicks。
	IronGolemPatrolX, IronGolemPatrolZ float64
	IronGolemPatrolSet                 bool
	IronGolemPatrolWait                int

	// AI 是新 Goal/Selector 架构的每生物运行状态；legacy 生物保持 0。
	AI mobAIState
}

// armadilloState 是 1.21.11 Armadillo.State 的枚举序号，同时作为
// DATA_STATE 元数据的 VarInt 负载。
type armadilloState uint8

const (
	armadilloIdle armadilloState = iota
	armadilloRolling
	armadilloScared
	armadilloUnrolling
)

const (
	// armadilloDangerMemoryTicks 是 ArmadilloScareDetectedSensor 写入
	// danger_detected_recently 记忆的 TTL（反编译 cse.k / crt：80 tick）。
	armadilloDangerMemoryTicks = 80
	// armadilloRollingTicks 是 rolling 状态持续时间（cto$a.b = 10）。
	armadilloRollingTicks = 10
	// armadilloScaredUnrollTicks 是 scared 开始转为 unrolling 的剩余威胁
	// TTL 阈值（cto.a.d.b() = 30）。
	armadilloScaredUnrollTicks = 30
	// armadilloUnrollingTicks 是 unrolling 状态持续时间（cto$a.d = 30）。
	armadilloUnrollingTicks = 30
	// armadilloPeekRefreshTicks 是威胁记忆刚刷新（TTL > 75）时允许 peeking
	// 的阈值（ctp.a 的 75L）。
	armadilloPeekRefreshTicks = 75
	// armadilloPeekBaseTicks 是 scared 状态 peek 的基础间隔（scared.b()=50
	// 加上原版 nextInt(100,400) 的 100 最小偏移）。
	armadilloPeekBaseTicks = 150
	// armadilloPeekRandomTicks 是 nextInt(100,400) 的 300 个取值。
	armadilloPeekRandomTicks = 300
	// armadilloThreatRange/Height 是 ArmadilloScareDetectedSensor 的
	// AABB 扩张（7 × 2 × 7，反编译 cto.i）。
	armadilloThreatRange  = 7.0
	armadilloThreatHeight = 2.0
)

// armadilloReducedDamage 按 1.21.11 Armadillo.hurt 结算蜷缩减伤：状态不为
// idle 时伤害变为 (amount - 1) / 2（整数截断），结果小于 0 时按 0 处理。
// 调用方负责在结果为 0 时跳过受击结算（原版 LivingEntity.hurt 对 <=0 的
// 伤害直接返回 false）。
func armadilloReducedDamage(m *mob, damage float32) float32 {
	if m == nil || m.Kind != mobArmadillo || m.ArmadilloState == armadilloIdle {
		return damage
	}
	damage = (damage - 1) / 2
	if damage < 0 {
		return 0
	}
	return damage
}

// mannequinPoseValid 报告 Mannequin 允许的 POSE 枚举值。对照 1.21.11
// Mannequin.VALID_POSES：STANDING(0)、FALL_FLYING(1)、SLEEPING(2)、
// SWIMMING(3)、CROUCHING(5)；SPIN_ATTACK(4) 等其它姿态不允许。
func mannequinPoseValid(pose byte) bool {
	switch pose {
	case 0, 1, 2, 3, 5:
		return true
	}
	return false
}

// mannequinVisibleLayersFromHidden 把 NBT/数据命令的 hidden_layers 位掩码
// 转成同步元数据使用的可见层掩码。hidden_layers 的 bit=1 表示隐藏。
func mannequinVisibleLayersFromHidden(hidden byte) byte {
	return ^hidden & 0x7F
}

// mannequinHiddenLayersFromVisible 是 mannequinVisibleLayersFromHidden 的反向。
func mannequinHiddenLayersFromVisible(visible byte) byte {
	return ^visible & 0x7F
}

// normalizeMannequinState 按原版 ValueInput 读取失败时的默认值修正
// Mannequin 状态：非法 main_hand 回退右手、非法 pose 回退站立、模型层
// 只保留 7 个已知位、缺省描述回退官方翻译键。
func (m *mob) normalizeMannequinState() {
	if m == nil || m.Kind != mobMannequin {
		return
	}
	m.MannequinLayers &= 0x7F
	if m.MannequinMainHand > 1 {
		m.MannequinMainHand = 1
	}
	if !mannequinPoseValid(m.MannequinPose) {
		m.MannequinPose = 0
	}
	if m.MannequinDescription == "" {
		m.MannequinDescription = "entity.minecraft.mannequin.label"
	}
}

// profileProperty 是 Mannequin ResolvableProfile 的一个皮肤属性。
type profileProperty struct {
	Name      string `json:"name"`
	Value     string `json:"value"`
	Signature string `json:"signature,omitempty"`
}

type profileProperties []profileProperty

func (m *mob) mannequinProfileProperties() []profileProperty {
	if m == nil || m.MannequinProfileProperties == nil {
		return nil
	}
	return []profileProperty(*m.MannequinProfileProperties)
}

func (m *mob) setMannequinProfileProperties(properties []profileProperty) {
	if m == nil {
		return
	}
	if len(properties) == 0 {
		m.MannequinProfileProperties = nil
		return
	}
	value := append(profileProperties(nil), properties...)
	m.MannequinProfileProperties = &value
}

// mobSplit 是一次岩浆怪死亡分裂（在解锁后生成子个体，避免 addMob 重入 entityMu）。
type mobSplit struct {
	dim     world.Dimension
	kind    mobKind
	x, y, z float64
	size    int
}

// pendingCatGift 是一次猫礼物（entityMu 解锁后调用 spawnItem，避免在
// 实体锁内重入 entityMu）。
type pendingCatGift struct {
	dim     world.Dimension
	x, y, z float64
}

// pendingSnifferDig 是一次嗅探兽挖掘的待生成掉落物（entityMu 解锁后
// 调用 spawnItem，避免在实体锁内重入 entityMu）。
type pendingSnifferDig struct {
	dim     world.Dimension
	x, y, z float64
	item    string
}

// pendingSnowTrail 是雪傀儡走过时留下的一处雪迹（entityMu 解锁后写方块并
// 广播，避免在实体锁内做区块写入与方块更新）。
type pendingSnowTrail struct {
	dim     world.Dimension
	x, y, z int
}

// mobEquipmentDrop 是死亡生物装备的待掉落快照（entityMu 解锁后生成）。
type mobEquipmentDrop struct {
	dim       world.Dimension
	x, y, z   float64
	equipment [protocol.EquipmentSlotCount]item.Stack
}

// mobStorageDrop 是箱子驴/骡/羊驼死亡时需要掉落的箱子物品与库存内容。
// 只有在死亡帧才创建，避免每 tick 为普通生物分配切片。
type mobStorageDrop struct {
	dim     world.Dimension
	x, y, z float64
	stacks  []item.Stack
}

// entityContainerRef 是待关闭的实体容器（死亡生物），在解锁后再调用
// closeEntityContainer，避免持 entityMu 获取容器锁。
type entityContainerRef struct {
	dim world.Dimension
	id  int32
}

// wolfArmorItemName 是狼铠的物品名（1.21.11 Items.WOLF_ARMOR）。
const wolfArmorItemName = "minecraft:wolf_armor"

const (
	// wolfUntamedMaxHealth 是野生狼的最大生命（官方 1.21.11 jar 的
	// Wolf.createAttributes 中 MAX_HEALTH 基础值为 8）。
	wolfUntamedMaxHealth float32 = 8
	// wolfTamedMaxHealth 是驯服狼的最大生命。1.21.11 官方 jar 的
	// Wolf.applyTamingSideEffects（cxu.gP）把 MAX_HEALTH 设为 40，并在
	// 驯服时补满；未驯服基础值仍为 8。
	wolfTamedMaxHealth float32 = 40
	// wolfFeedHealAmount 是驯服狼吃下狼食物恢复的生命值（原版
	// Wolf.mobInteract 的 heal(2.0F)）。
	wolfFeedHealAmount float32 = 2
)

// wolfMaxHealth 返回狼的当前最大生命：驯服后 40，未驯服为 8。
// 其它生物返回 0；通用生物生命上限仍使用 mobKinds 的基础值。
func wolfMaxHealth(m *mob) float32 {
	if m == nil || m.Kind != mobWolf {
		return 0
	}
	if m.Tamed {
		return wolfTamedMaxHealth
	}
	return wolfUntamedMaxHealth
}

// mobMaxHealth 返回生物当前最大生命；狼在驯服后使用 40，其余生物使用
// mobKinds 的静态基础值。涉及治疗、药水与 /data 的上限时必须走这里。
func mobMaxHealth(m *mob) float32 {
	if m != nil && m.Kind == mobWolf {
		return wolfMaxHealth(m)
	}
	if m == nil {
		return 0
	}
	return mobKinds[m.Kind].health
}

// wolfArmorAbsorbs 报告狼铠是否吸收本次伤害。对照 1.21.11 的
// Wolf.canArmorAbsorb：body 槽是狼铠，且伤害类型不在
// #minecraft:bypasses_wolf_armor 标签内（摔落、火焰、虚空、魔法、
// 饥饿、仙人掌等穿透狼铠，标签内容取自 jar 的
// data/minecraft/tags/damage_type/bypasses_wolf_armor.json）。
func wolfArmorAbsorbs(m *mob, damageTypeID int32) bool {
	if m == nil || m.Kind != mobWolf || !isItem(m.Equipment[protocol.EquipmentBody], wolfArmorItemName) {
		return false
	}
	return !registry.DamageTypeInTag("minecraft:bypasses_wolf_armor", damageTypeID)
}

// absorbWolfArmorDamage 按原版 Wolf.actuallyHurt 结算被狼铠吸收的伤害：
// 生命值保持不变，耐久按 ceil(伤害) 消耗（原版
// armor.hurtAndBreak(Mth.ceil(amount), this, EquipmentSlot.BODY)），
// 耐久耗尽的铠甲直接损坏消失（不掉落物品）。吸收时会追加
// item.wolf_armor.damage（损坏时为 item.wolf_armor.break）的实体音效，
// 调用方不应再发送生物自身的受击音效。
//
// 返回 true 表示伤害已被吸收：调用方不得再扣血。
// 调用方必须持有 entityMu。
func (s *Server) absorbWolfArmorDamage(m *mob, damage float32, damageTypeID int32, packets *[][]byte) bool {
	// ArmorStand.hurtServer 不停留在生命值伤害路径上：火焰/燃烧/爆炸与
	// can_break_armor_stand 标签只触发晃动或破坏。这里借用同一个“伤害被吸收”
	// 钩子，在所有 damageMobFrom 来源上统一实现该语义。
	if m != nil && m.Kind == mobArmorStand {
		return s.absorbArmorStandDamageLocked(m, damage, damageTypeID, packets)
	}
	if damage <= 0 || !wolfArmorAbsorbs(m, damageTypeID) {
		return false
	}
	armor := m.Equipment[protocol.EquipmentBody]
	limit, ok := registry.MaxDamage(armor.ItemID)
	if !ok || limit <= 0 {
		return false
	}
	// 不灭附魔按原版“非护甲”公式（L/(L+1)）概率免除本次损耗：
	// 原版 wolf armor 的 Unbreaking 按工具处理（100%/200%/300% 有效耐久）。
	if !unbreakingSavesDurability(s, armor, false) {
		armor.Damage += int32(math.Ceil(float64(damage)))
	}
	if armor.Damage >= limit {
		m.Equipment[protocol.EquipmentBody] = item.Empty()
		*packets = append(*packets, encodeEquipmentPacket(m.ID, &m.Equipment))
		if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.wolf_armor.break"); ok {
			*packets = append(*packets, protocol.EncodeEntitySoundEffect(
				sound, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
		}
		return true
	}
	m.Equipment[protocol.EquipmentBody] = armor
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.wolf_armor.damage"); ok {
		*packets = append(*packets, protocol.EncodeEntitySoundEffect(
			sound, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
	}
	return true
}

// pendingAttack 是一次待结算的生物攻击（位置为判定时的快照）。
type pendingAttack struct {
	mobID   int32
	dim     world.Dimension
	player  *session
	damage  float32
	name    string
	kind    mobKind
	x, y, z float64
	// source 是攻击者快照，用于力量/虚弱效果结算；为 nil 时按原 damage。
	source *mob
	// ram 表示这次命中是山羊冲撞：performMobAttack 对它使用更强的击退。
	ram bool
	// f23ZNautilusCharge 表示这次命中是僵尸鹦鹉螺的 ChargeAttack：
	// performMobAttack 按原版 ChargeAttack.dealKnockBack 发送击退速度。
	f23ZNautilusCharge bool
	// roar 表示这次命中来自劫掠兽的咆哮（原版 Ravager.roar）：伤害是固定的
	// 6 点（不参与力量/虚弱修正），击退用原版 push(dx/d²*4, 0.2, dz/d²*4)，
	// 且不发送近战挥击动画（咆哮由 roarTick 驱动）。
	roar bool
}

// pendingArrow 是一次待发射的骷髅箭矢（位置/目标为判定时的快照）。
type pendingArrow struct {
	mobID       int32
	dim         world.Dimension
	player      *session
	x, y, z     float64
	targetX     float64
	targetY     float64
	targetZ     float64
	damage      float32
	potionID    int32
	poisonTicks int32
	typeID      int32
	itemID      int32
	speed       float64
	name        string
	flame       bool
	noDrop      bool
	explode     bool
	windCharge  bool
	witherSkull bool
	// weaknessTicks 大于 0 时命中后施加 Weakness I 该 tick 数。
	weaknessTicks int32
}

// pendingPriming 是苦力怕点燃引信时的事件（播放 priming 音效）。
// pendingPotion 是女巫待投掷的喷溅药水（在 entityMu 解锁后生成）。
// pendingSonicBoom 是监守者待结算的声波攻击。
// pendingSummon 是唤魔者等生物在解锁后生成仆从的请求。
type pendingSummon struct {
	dim     world.Dimension
	x, y, z float64
	kind    mobKind
}

type pendingSonicBoom struct {
	mobID   int32
	dim     world.Dimension
	player  *session
	x, y, z float64
	damage  float32
	// damageTypeID 是结算用的伤害类型：监守者声波用 minecraft:sonic_boom
	// （穿护甲/附魔/盾牌），守卫者光束与唤魔者尖牙用近似的 magic。
	damageTypeID  int32
	name          string
	darkness      bool
	miningFatigue bool
	levitation    bool
}

type pendingPotion struct {
	dim              world.Dimension
	x, y, z          float64
	vx, vy, vz       float64
	potionID, itemID int32
}

type pendingPriming struct {
	mobID   int32
	dim     world.Dimension
	x, y, z float64
}

// pendingExplosion 是一次待结算的爆炸（苦力怕引信结束）。
type pendingExplosion struct {
	mobID   int32
	dim     world.Dimension
	x, y, z float64
	charged bool
}

// creeperExplosionStats 返回苦力怕爆炸半径与爆心伤害。
func creeperExplosionStats(charged bool) (float32, float32) {
	if charged {
		return chargedCreeperExplosionRadius, chargedCreeperExplosionPower
	}
	return creeperExplosionRadius, creeperExplosionPower
}

// playerSnapshot 返回在线玩家列表快照。
//
// playersSnap 在玩家注册/注销时于 s.mu 下重建；Tick 与广播只读该不可变
// 快照，避免每帧重新分配切片。首次使用（尚未注册玩家）回退到加锁构建。
func (s *Server) playerSnapshot() []*session {
	if snapshot := s.playersSnap.Load(); snapshot != nil {
		return *snapshot
	}
	s.mu.Lock()
	if len(s.players) == 0 {
		s.mu.Unlock()
		return nil
	}
	players := make([]*session, 0, len(s.players))
	for _, player := range s.players {
		players = append(players, player)
	}
	s.mu.Unlock()
	return players
}

// tick 推进一帧世界逻辑（玩家生命恢复、生物 AI、生成与清理、掉落物、世界时间）。
// 测试直接调用它以获得确定性；生产路径由 tickBackground 驱动，在没有
// 已加入玩家时跳过实体模拟（见 tickBackground）。
func (s *Server) tick() {
	s.tickFrame(s.playerSnapshot(), true)
}

// tickBackground 是 tickLoop 每帧调用的入口。原版只有实体 ticking chunk
// （玩家附近的区块）才会推进实体；服务器没有已加入玩家时不存在实体
// ticking chunk，因此跳过生物/投射物/掉落物等实体模拟，避免它们在空闲
// 卸载后反复重新加载区块（每 5 秒产生一次 unload→load→save 抖动）。
// 世界时间、天气与光照等世界级状态仍照常推进；方块实体与计划刻在无玩家
// 时暂停（区块已被空闲卸载，重新加载后恢复）。
// 测试使用 tick() 保留“无玩家也能确定性地推进实体”的旧行为。
func (s *Server) tickBackground() {
	players := s.playerSnapshot()
	simulateEntities := false
	for _, player := range players {
		if player != nil && player.isJoined() {
			simulateEntities = true
			break
		}
	}
	s.tickFrame(players, simulateEntities)
}

// tickFrame 推进一帧世界逻辑；simulateEntities 为 false 时跳过需要实体
// ticking chunk 的模拟（无玩家在线）。
func (s *Server) tickFrame(players []*session, simulateEntities bool) {
	start := time.Now()
	s.metrics.ticks.Add(1)
	defer func() {
		elapsed := time.Since(start)
		s.metrics.tickNanos.Add(elapsed.Nanoseconds())
		// 记录单帧峰值与超时次数（P99 需要直方图；这里先提供尖峰诊断）。
		for {
			previous := s.metrics.maxTickNanos.Load()
			if elapsed.Nanoseconds() <= previous ||
				s.metrics.maxTickNanos.CompareAndSwap(previous, elapsed.Nanoseconds()) {
				break
			}
		}
		interval := s.currentTickInterval()
		if elapsed > interval {
			s.metrics.tickOverruns.Add(1)
		}
		index := s.metrics.tickSampleCount.Add(1) - 1
		s.metrics.tickSamples[index%tickDurationSamples].Store(elapsed.Nanoseconds())
	}()
	s.gameTicks.Add(1)
	s.tickPlayerEffects(players)
	s.tickPlayerAttackCharge(players)
	s.tickPlayerArrowCount(players)
	s.tickPlayerCorpses(players)
	s.tickPlayerShoulders(players)
	s.tickPlayerGravity(players)
	s.tickHunger(players)
	// 回溯指南针：死亡后把指南针目标写到死亡点（见 tickRecoveryCompasses）。
	s.tickRecoveryCompasses(players)
	s.tickPlayerEnvironment(players)
	// 潮涌核心：每 conduitTickInterval 为范围内玩家刷新潮涌能量，满框架时
	// 攻击附近敌对生物（见 blocks.go）。
	s.tickConduits(players)
	// 踩踏海龟蛋（原版 TurtleEggBlock.stepOn）：玩家脚下是蛋块时按概率破坏。
	s.tickPlayerTurtleEgg(players)
	// 甜浆果丛：丛内水平移动的玩家受到 1 点伤害（原版
	// SweetBerryBushBlock.entityInside）。
	s.tickSweetBerryBushPlayers(players)
	s.tickScoreboardCriteria(players)
	s.tickPlayerEquipment(players)
	s.tickSleep(players)
	// 挖掘进度推进与 Block Changed Ack（原版 ServerPlayerGameMode.tick）。
	s.tickMining(players)
	// 生成阶段产生的实体（地物展示框等）必须被接管，否则 pendingEntities
	// 会一直积累；该路径只读取世界列表，不加载区块。
	s.tickGeneratedEntities()
	if simulateEntities {
		s.tickPhantomSpawns(players)
		// 铁傀儡搭建：玩家附近的南瓜 + 铁块结构在原版中放下南瓜即生成铁傀儡，
		// gmcs 没有方块放置回调，改为生物 tick 前按区块扫描检测（见 spawners.go）。
		s.tickIronGolemBuilds(players)
		// 大滴水叶：实体脚部站在叶面格内时启动 20 tick 倾斜计时（见 blocks.go）。
		// 无玩家时没有 ticking entity，不能因 mob 坐标查询反向加载已卸载区块。
		s.tickBigDripleaf(players)
		// 流浪商人：冷却到期后在玩家附近生成一只，并处理寿命/远离消失。
		s.tickWanderingTrader(players)
		s.tickMobs(players)
		s.tickLeashes(players)
		s.tickEvokerFangs(players)
		// 试炼密室：刷怪笼清空冷却、宝库解锁与不祥物品生成器倒计时。
		s.tickTrialSpawners()
		s.tickVaults()
		s.tickOminousItemSpawners(players)
		// 最小袭击系统：波次切换、离场失败与清空胜利判定。
		s.tickRaids(players)
		s.tickVehicles(players)
		s.tickDragon(players)
		s.spawnerTicks++
		if s.spawnerTicks >= 20 {
			s.spawnerTicks = 0
			s.tickSpawners(players)
		}
		s.tickArrows(players)
		s.tickPotionClouds(players)
		// 龙火球命中后留下的龙息区域云（必须在 tickArrows 之后结算命中）。
		s.tickDragonBreath(players)
		s.tickItems(players)
		s.tickXPOrbs(players)
	}
	s.tickMaps(players)
	s.tickWorldBorder()
	s.tickWorldTime(players)
	// 函数生命周期：#minecraft:load 首次、#minecraft:tick 每帧，以及
	// 到期的 /schedule 计划函数（使用已推进的 worldAge 判断到期）。
	s.tickFunctions()
	s.tickWeather(players)
	s.tickLightning(players)
	s.tickPrecipitation(players)
	// 方块实体（熔炉/酿造台/漏斗/堆肥桶/营火）与作物随机刻只在区块加载时
	// 存在；空闲卸载会丢弃这些缓存，因此无玩家时不再推进它们，避免
	// 反向加载已卸载区块（原版只有 ticking chunk 的方块实体才 tick）。
	if simulateEntities {
		s.tickHoppers()
		s.tickComposters()
		s.tickCrops()
		s.tickFurnaces()
		s.tickBrewingStands()
		s.tickCampfires()
		// 干燥恶魂：水中每阶段推进 hydration，完全水合后复活为快乐恶魂
		// （见 dried_ghast.go）。
		s.tickDriedGhasts(1)
		// 信标：每 80 tick 向已激活信标范围内的玩家重新施加效果（见 blocks.go）。
		s.tickBeacons(players)
		// 幽匿传感器/尖啸者相位与尖啸警告等级（见 sculk.go）。
		s.tickSculk()
		s.tickRedstoneOnce()
		s.tickMovingPistons()
		s.tickFluids()
		s.tickTnts(players)
		s.tickFallingBlocks()
		s.tickShulkerBullets()
	}
	s.tickPortals(players)
	if simulateEntities {
		// 实体跟踪：为靠近的玩家补发实体、移除离开范围的实体（见 entity_tracking.go）。
		s.tickEntityTracking(players)
		// 类别独立刷怪计时（见 spawn_quota.go）：被动动物每 400 tick、其余
		// 类别每 spawnCheckInterval tick 各尝试一次。
		s.tickMobSpawning(players)
	}
	// 兼容路径：旧的心脏生命实现可能登记待移除方块；1.21.11 的鸣骇者受击
	// 只刷新裂纹计时，不会自动破坏心脏（见 creaking_heart.go）。
	s.drainCreakingHeartBreaks()
	// 把本帧全部广播写入会话写缓冲的数据刷出：动画/伤害/移动等广播
	// （tryWrite）聚合成更少的系统调用；没有写入的会话无锁直接跳过。
	s.drainPlayerWrites()
}

// tickPortals 递减玩家的传送门冷却（传送后 300 tick 内不响应传送门方块）。
func (s *Server) tickPortals(players []*session) {
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		if cooldown := player.portalCooldown.Load(); cooldown > 0 {
			player.portalCooldown.Add(-1)
		}
		if cooldown := player.enderPearlCooldown.Load(); cooldown > 0 {
			player.enderPearlCooldown.Add(-1)
		}
		if cooldown := player.goatHornCooldown.Load(); cooldown > 0 {
			player.goatHornCooldown.Add(-1)
		}
		if cooldown := player.chorusFruitCooldown.Load(); cooldown > 0 {
			player.chorusFruitCooldown.Add(-1)
		}
	}
}

// tickHunger 推进玩家的饥饿系统并把变化同步给客户端。
// 饥饿伤害必须走 damagePlayer 的死亡/护甲/无敌帧流程，因此由 applyHungerTick
// 只返回“本 tick 应受伤”，在释放 stateMu 后结算。
func (s *Server) tickHunger(players []*session) {
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		status := player.applyHungerTick()
		if status.starvation {
			s.damagePlayerWithMessage(player, 1, "starvation", 0, s.starveDamageTypeID, nil, "%s starved to death")
			continue
		}
		if status.changed {
			player.tryWrite(protocol.EncodeUpdateHealth(status.health, status.food, status.saturation))
		}
	}
}

// recoveryCompassItemName 是回溯指南针的物品名（指向玩家最近死亡点）。
const recoveryCompassItemName = "minecraft:recovery_compass"

// tickRecoveryCompasses 为处于死亡状态的玩家绑定回溯指南针。
//
// 原版 ServerPlayer 在死亡时把 lastDeathLocation 更新为当前维度与方块坐标，
// 回溯指南针的 lodestone_tracker 组件据此指向该点。死亡（含死亡掉落）在
// 伤害结算内完成，本函数由每帧 Tick 驱动：以“指南针目标是否已等于当前
// 死亡点”幂等判定，同一次死亡的后续帧不再写组件，重生后再次死亡会把目标
// 更新为新的死亡点（“最近一次死亡”语义）。
func (s *Server) tickRecoveryCompasses(players []*session) {
	for _, player := range players {
		if player == nil || !player.isJoined() || !player.isDead() {
			continue
		}
		s.bindRecoveryCompass(player)
	}
}

// bindRecoveryCompass 把玩家的回溯指南针指向当前死亡点：物品栏里已有指南针
// 时更新它的 lodestone_tracker 组件，一件也没有时生成一件。物品栏放不下时
// 不生成也不掉落：死亡状态会在多个 Tick 中保持，掉落会造成重复生成。
func (s *Server) bindRecoveryCompass(player *session) {
	x, y, z, _, _ := player.playerPosition()
	target := item.LodestoneTracker{
		HasTarget: true,
		Tracked:   true,
		Target: item.LodestoneTarget{
			Dimension: dimensionName(player.dimensionID()),
			X:         int32(math.Floor(x)),
			Y:         int32(math.Floor(y)),
			Z:         int32(math.Floor(z)),
		},
	}
	for slot := 0; slot < item.InventorySlots; slot++ {
		stack := player.inventory.Get(slot)
		if stack.IsEmpty() || !isItem(stack, recoveryCompassItemName) {
			continue
		}
		if current, ok := stack.LodestoneTracker(); ok && current == target {
			return
		}
		player.inventory.Set(slot, stack.WithLodestoneTracker(target))
		player.syncInventorySlot(slot)
		return
	}
	id, err := registry.ItemID(recoveryCompassItemName)
	if err != nil {
		return
	}
	_, changed := player.inventory.Add(item.Stack{ItemID: id, Count: 1}.WithLodestoneTracker(target))
	for _, slot := range changed {
		player.syncInventorySlot(slot)
	}
}

// tickWorldTime 推进世界时间并按间隔广播（首个玩家加入时也会单独发送）。
func (s *Server) tickWorldTime(players []*session) {
	dayTime := s.advanceWorldTime()
	if dayTime%worldTimeBroadcastInterval != 0 {
		return
	}
	packet := protocol.EncodeUpdateTime(s.worldAge.Load(), dayTime, true)
	for _, player := range players {
		if player.isJoined() {
			player.tryWrite(packet)
		}
	}
}

// advanceWorldTime 推进一帧世界时间并返回当前时刻（0–23999）。
func (s *Server) advanceWorldTime() int64 {
	if !s.rules.doDaylightCycle.Load() {
		return s.worldAge.Load() % worldDayLength
	}
	age := s.worldAge.Add(1)
	return age % worldDayLength
}

// isNight 报告服务器当前是否处于夜晚（怪物只在夜晚生成）。
func (s *Server) isNight() bool {
	dayTime := s.worldAge.Load() % worldDayLength
	return dayTime >= worldNightStart && dayTime < worldNightEnd
}

// skyDarken 是玩法光照查询使用的天光扣减近似：白天 1、夜晚 11。
// 原版 Level.getSkyDarken 由 timeline 的 sky_light_level 推导，取值范围
// 0..11；这里保留既有的昼夜二值近似，但刷怪阈值与阳光燃烧不再使用
// “头顶是否有碰撞方块”。
func (s *Server) skyDarken() int {
	if s.isNight() {
		return 11
	}
	return 1
}

// mobTargetPlayer 是 tickMobs 内层循环使用的玩家快照：位置、维度、
// 可攻击性与隐身状态每帧只读一次，避免在“生物 × 玩家”循环里反复
// 获取 stateMu（隐身效果）或物品栏锁（金盔甲）。
//
// goldState：0 = 尚未计算，1 = 未穿戴，2 = 穿戴金盔甲（懒计算，
// 没有猪灵时不付任何代价）。
type mobTargetPlayer struct {
	player     *session
	dim        world.Dimension
	x, y, z    float64
	attackable bool
	invisible  bool
	goldState  int8
}

// wearsGoldArmor 懒计算并缓存玩家是否穿戴任意金质盔甲（原版猪灵索敌规则）。
func (t *mobTargetPlayer) wearsGoldArmor() bool {
	if t.goldState == 0 {
		t.goldState = 1
		if playerWearsGoldArmor(t.player) {
			t.goldState = 2
		}
	}
	return t.goldState == 2
}

// nearestHostileMobLocked 查找铁傀儡附近最近的敌对生物。调用方持有
// entityMu；排除苦力怕和傀儡，避免铁傀儡互相攻击或追击不自爆的苦力怕。
func (s *Server) nearestHostileMobLocked(source *mob) *mob {
	if source.HurtByMobTicks > 0 && source.HurtByMobID != 0 {
		if preferred := s.mobs[source.HurtByMobID]; preferred != nil && !preferred.Dead &&
			preferred.Dim == source.Dim && !mobKinds[preferred.Kind].passive {
			distance := math.Hypot(preferred.X-source.X, preferred.Z-source.Z)
			if distance <= sourceFollowRange(source) {
				return preferred
			}
		}
	}
	var best *mob
	bestDistance := math.MaxFloat64
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != source.Dim {
			continue
		}
		if mobKinds[candidate.Kind].passive {
			continue
		}
		switch candidate.Kind {
		case mobCreeper, mobIronGolem, mobSnowGolem:
			continue
		}
		distance := math.Hypot(candidate.X-source.X, candidate.Z-source.Z)
		if distance <= sourceFollowRange(source) && distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

func sourceFollowRange(m *mob) float64 {
	if m == nil {
		return 0
	}
	return mobKinds[m.Kind].followRange
}

// ironGolemVillageThreatRange 是“敌对生物威胁村民”的判定距离（格）。
// 原版 DefendVillageTargetGoal 通过村民 600 tick 内的 getLastHurtByMob 记忆
// 定位攻击者；gmcs 还没有敌对生物攻击村民的行为，因此用“敌对生物贴近村民”
// 作为近似判据。
const ironGolemVillageThreatRange = 8.0

// ironGolemTargetLocked 选择铁傀儡的攻击目标（调用方持有 entityMu）：优先正在
// 威胁村民的敌对生物（原版 DefendVillageTargetGoal），否则选择最近的敌对生物
// （原版 ActiveTargetGoal）。
func (s *Server) ironGolemTargetLocked(source *mob) *mob {
	if threat := s.nearestVillageThreatLocked(source); threat != nil {
		return threat
	}
	return s.nearestHostileMobLocked(source)
}

// nearestVillageThreatLocked 返回铁傀儡跟随范围内、距任意村民不超过
// ironGolemVillageThreatRange 的最近敌对生物。调用方持有 entityMu。
// 排除规则与 nearestHostileMobLocked 一致（苦力怕与傀儡不在攻击列表）。
func (s *Server) nearestVillageThreatLocked(source *mob) *mob {
	if source == nil {
		return nil
	}
	var villagers []*mob
	for _, candidate := range s.mobs {
		if candidate != nil && !candidate.Dead && candidate.Kind == mobVillager &&
			candidate.Dim == source.Dim {
			villagers = append(villagers, candidate)
		}
	}
	if len(villagers) == 0 {
		return nil
	}
	followRange := sourceFollowRange(source)
	var best *mob
	bestDistance := math.MaxFloat64
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != source.Dim {
			continue
		}
		if mobKinds[candidate.Kind].passive {
			continue
		}
		switch candidate.Kind {
		case mobCreeper, mobIronGolem, mobSnowGolem:
			continue
		}
		distance := math.Hypot(candidate.X-source.X, candidate.Z-source.Z)
		if distance > followRange || distance >= bestDistance {
			continue
		}
		for _, villager := range villagers {
			if math.Hypot(candidate.X-villager.X, candidate.Z-villager.Z) <= ironGolemVillageThreatRange {
				best, bestDistance = candidate, distance
				break
			}
		}
	}
	return best
}

// mobPersistenceRequired 对应原版 Mob.isPersistenceRequired 与常见的
// requiresCustomPersistence 路径：命名、驯服、豹猫信任、牵引或载客生物
// 不按距离消失。
func mobPersistenceRequired(m *mob) bool {
	if m == nil {
		return false
	}
	// CamelHusk 的 Camel.isTamed() 恒为 true，但原版 Mob.requiresCustomPersistence
	// 只检查 isPassenger；CamelHusk 的持久化来自 interact 中的
	// setPersistenceRequired，而不是驯服状态。
	tamedPersistent := m.Tamed && m.Kind != mobCamelHusk
	return m.PersistenceRequired || m.CustomName != "" || tamedPersistent || m.Trusting ||
		m.LeashHolder != ([16]byte{}) || m.passengerCount() > 0
}

const (
	// f24GhastFastHealingTicks/f24GhastSlowHealingTicks 来自原版
	// HappyGhast.continuousHeal：云层或降水中每 20 tick 恢复 1 点，否则
	// 每 600 tick 恢复 1 点。
	f24GhastFastHealingTicks = 20
	f24GhastSlowHealingTicks = 600
	// f24GhastCloudMinY/f24GhastCloudMaxY 对应 Entity.isInClouds：主世界
	// 云层高度 192，实体包围盒顶部进入云层且脚部不超过 192+4。
	f24GhastCloudMinY = 192.0
	f24GhastCloudMaxY = 196.0
	// f24GhastHeight 是 EntityType.happy_ghast 的碰撞箱高度（4.0）。
	f24GhastHeight = 4.0
)

// f24GhastInClouds 对应 1.21.11 Entity.isInClouds：只有主世界有云层，
// 脚部 y+实体高度 >= 云层高度且脚部 y <= 云层高度+4 时处于云中。
func f24GhastInClouds(m *mob) bool {
	return m != nil && m.Dim == world.DimensionOverworld &&
		m.Y+f24GhastHeight >= f24GhastCloudMinY && m.Y <= f24GhastCloudMaxY
}

// f24GhastTickHealing 推进一 tick 的 HappyGhast.continuousHeal。
// 原版判定使用绝对 tickCount % 周期，因此这里的计数器不因受伤/满血重置；
// 受伤（hurtTime > 0）或生命已满时只跳过本次治疗。返回 true 表示生命值
// 发生变化，调用方需要同步 LivingEntity health 元数据。
func (s *Server) f24GhastTickHealing(m *mob) bool {
	if m == nil || m.Kind != mobHappyGhast || m.Dead {
		return false
	}
	m.HappyGhastHealTicks++
	// gmcs 的 HurtCooldown 是受击后的无敌帧（10 tick），对应原版
	// LivingEntity.hurtTime > 0 期间不治疗；满血也在原版提前返回。
	maxHealth := mobMaxHealth(m)
	if m.HurtCooldown > 0 || m.Health >= maxHealth {
		return false
	}
	interval := f24GhastSlowHealingTicks
	if f24GhastInClouds(m) || s.isRainingAt(m.Dim, int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))) {
		interval = f24GhastFastHealingTicks
	}
	if m.HappyGhastHealTicks%interval != 0 {
		return false
	}
	m.Health = min(maxHealth, m.Health+1)
	return true
}

// mobRemoveWhenFarAway 对应 1.21.11 Mob.removeWhenFarAway 的主要继承规则。
// Animal、AbstractGolem、Allay、Villager、WanderingTrader、Warden、Wither 与
// ElderGuardian 返回 false；MONSTER、AMBIENT、鱼、蝾螈、僵尸马与鹦鹉螺
// 返回 true。
func mobRemoveWhenFarAway(m *mob) bool {
	if m == nil || mobPersistenceRequired(m) {
		return false
	}
	if m.Kind == mobCat || m.Kind == mobOcelot {
		return !m.Tamed && !m.Trusting && int(m.TicksLived) > mobFelineDespawnAge
	}
	if m.Kind == mobAxolotl && m.Baby {
		return false
	}
	// 正在治愈的僵尸村民不按距离反弃用：治愈倒计时会在远离玩家时继续走完，
	// 不应因玩家走远而丢掉转化结果。
	if m.Kind == mobZombieVillager && m.CureTicks > 0 {
		return false
	}
	switch m.Kind {
	case mobAllay, mobIronGolem, mobSnowGolem, mobCopperGolem,
		mobShulker, mobVillager, mobWanderingTrader, mobWither, mobWarden, mobElderGuardian:
		return false
	}
	switch mobVanillaCategoryOf(m.Kind) {
	case vanillaMobMonster, vanillaMobAmbient, vanillaMobAxolotls, vanillaMobWaterAmbient:
		return true
	case vanillaMobWaterCreature:
		return m.Kind == mobNautilus
	default:
		return false
	}
}

// mobDespawnDistance 对应 MobCategory.getDespawnDistance；WATER_AMBIENT
// 使用 64 格，其余类别使用 128 格。
func mobDespawnDistance(m *mob) float64 {
	if m == nil {
		return mobDespawnRange
	}
	switch m.Kind {
	case mobCod, mobSalmon, mobTropicalFish, mobPufferfish:
		return mobWaterAmbientRange
	default:
		return mobDespawnRange
	}
}

// 气泡柱对生物的垂直推动。
//
// 原版 BubbleColumnBlock.entityInside → Entity.onInsideBubbleColumn 每 tick 给
// 竖直速度叠加一个小增量（灵魂沙向上、岩浆块向下）并由柱体限制上限。gmcs 的
// 生物没有连续重力弹道（高度由 mobGroundY 的离散网格吸附决定），因此这里用
// 一个有界速度场补充垂直位移：柱内加速到上限、离开柱体后按阻力衰减到零。
// 下列数值是量级近似，未与原版反编译源码逐值对拍。
const (
	// mobBubbleRiseAccel 是气泡柱每 tick 的向上加速度（方块/tick）。
	mobBubbleRiseAccel = 0.05
	// mobBubbleSinkAccel 是气泡柱每 tick 的向下加速度（方块/tick）。
	mobBubbleSinkAccel = 0.06
	// mobBubbleRiseMax / mobBubbleSinkMax 是柱内垂直速度上限（方块/tick），
	// 保证单 tick 位移有界。
	mobBubbleRiseMax = 0.4
	mobBubbleSinkMax = 0.6
	// mobBubbleDrag 是离开柱体后每 tick 的垂直速度衰减系数。
	mobBubbleDrag = 0.8
	// mobBubbleRest 是垂直速度归零阈值（方块/tick）：低于该值即终止推力。
	mobBubbleRest = 0.02
)

// mobBubbleColumnStep 推进一次气泡柱对生物的垂直推动，返回是否改变了位置。
// 灵魂沙柱向上加速、岩浆柱向下加速（均以 mobBubbleRiseMax/mobBubbleSinkMax
// 为上限），离开柱体后保留惯性但按 mobBubbleDrag 衰减，低于 mobBubbleRest
// 时归零（推力终止）；被方块挡住时速度清零，避免贴顶/贴底反复累积。
// 调用方必须持有 entityMu（由 tickMobs 保证）。
func mobBubbleColumnStep(w *world.World, m *mob) bool {
	if w == nil || m == nil || m.Dead {
		return false
	}
	inColumn, upward := bubbleColumnAt(w, m.X, m.Y, m.Z)
	switch {
	case inColumn && upward:
		m.BubbleColumnVelY = math.Min(mobBubbleRiseMax, m.BubbleColumnVelY+mobBubbleRiseAccel)
	case inColumn:
		m.BubbleColumnVelY = math.Max(-mobBubbleSinkMax, m.BubbleColumnVelY-mobBubbleSinkAccel)
	default:
		m.BubbleColumnVelY *= mobBubbleDrag
		if math.Abs(m.BubbleColumnVelY) < mobBubbleRest {
			m.BubbleColumnVelY = 0
			return false
		}
	}
	dy := w.ClipMove(mobBox(m.X, m.Y, m.Z), 1, m.BubbleColumnVelY)
	if dy != m.BubbleColumnVelY {
		m.BubbleColumnVelY = 0
	}
	if dy == 0 {
		return false
	}
	m.Y += dy
	return true
}

// appendMobMove 把特殊 AI 分支内完成的一次移动写入本 tick 的实体同步
// 列表；否则这些分支在主循环的公共移动同步之前 continue，客户端会看到
// 生物停在原地。
func appendMobMove(m *mob, w *world.World, moves *[]pendingMove, insides *[]insideCheck, heads *[]pendingMove) {
	*moves = append(*moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	*insides = append(*insides, insideCheck{dim: m.Dim, box: mobBox(m.X, m.Y, m.Z), w: w})
	if absAngleDelta(m.Yaw, m.HeadYaw) >= mobHeadYawThreshold {
		m.HeadYaw = m.Yaw
		*heads = append(*heads, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
}

// pendingHoglinConversion 是一次疣猪兽在主世界停留过久后的转化。与僵尸
// 村民治愈相同：旧实体在 entityMu 内移除，锁外再生成僵尸疣猪兽（addMob
// 需要重新获取 entityMu）。
type pendingHoglinConversion struct {
	dim     world.Dimension
	x, y, z float64
}

// pendingPandaBirth 是一次熊猫繁殖的幼年个体与其继承的基因。熊猫基因
// 必须在 Add Entity 元数据发出前写入，因此单独于通用 pendingBirth 处理。
type pendingPandaBirth struct {
	dim          world.Dimension
	x, y, z      float64
	main, hidden uint8
}

// pendingPandaDrop 是熊猫打喷嚏产生的礼物掉落（slime_ball）。
type pendingPandaDrop struct {
	dim     world.Dimension
	x, y, z float64
}

// pandaGeneFromRoll 复刻原版 Panda.Gene.getRandom：先 nextInt(16)，
// 再按 1 lazy、2 worried、3 playful、4 aggressive、5–8 weak、9–10 brown、
// 其余 normal 映射。
func pandaGeneFromRoll(roll uint64) uint8 {
	n := roll % 16
	switch {
	case n == 0:
		return pandaGeneLazy
	case n == 1:
		return pandaGeneWorried
	case n == 2:
		return pandaGenePlayful
	case n == 4:
		return pandaGeneAggressive
	case n < 9:
		return pandaGeneWeak
	case n < 11:
		return pandaGeneBrown
	default:
		return pandaGeneNormal
	}
}

// pandaVariant 对应原版 Panda.getVariant：recessive 基因（brown/weak）只在
// 主基因与隐藏基因相同时表现，否则表现为 normal；显性基因由主基因决定。
// 客户端使用同一规则计算外观变体。
func pandaVariant(m *mob) uint8 {
	main := m.PandaVariant
	if main == pandaGeneBrown || main == pandaGeneWeak {
		if main == m.PandaHiddenVariant {
			return main
		}
		return pandaGeneNormal
	}
	return main
}

// pandaOneOfGenes 对应原版 Panda.getOneOfGenes：随机返回主基因或隐藏基因。
func pandaOneOfGenes(m *mob, roll uint64) uint8 {
	if roll&1 == 0 {
		return m.PandaVariant
	}
	return m.PandaHiddenVariant
}

// pandaOffspringGenes 复刻原版 Panda.setGenesFromParents：先按 50% 决定
// 哪个亲代提供主基因、哪个提供隐藏基因，再各自有 1/32 概率重掷为
// Gene.getRandom 的随机基因。调用方必须持有 entityMu（s.nextRandom 可重入）。
func (s *Server) pandaOffspringGenes(mother, father *mob) (main, hidden uint8) {
	if s.nextRandom()&1 == 0 {
		main = pandaOneOfGenes(mother, s.nextRandom())
		hidden = pandaOneOfGenes(father, s.nextRandom())
	} else {
		main = pandaOneOfGenes(father, s.nextRandom())
		hidden = pandaOneOfGenes(mother, s.nextRandom())
	}
	if s.nextRandom()%32 == 0 {
		main = pandaGeneFromRoll(s.nextRandom())
	}
	if s.nextRandom()%32 == 0 {
		hidden = pandaGeneFromRoll(s.nextRandom())
	}
	return main, hidden
}

// pandaCanAct 对应原版 Panda.canPerformAction（cww.hn）：坐下、仰卧、
// 进食、翻滚时不能开始其他动作。gmcs 同时检查喷嚏标志（原版只靠目标
// 选择阻止，这里保留既有行为），并保留 PandaRollTicks 作为翻滚剩余 tick。
func pandaCanAct(m *mob) bool {
	return m.PandaRollTicks == 0 && m.PandaEatTicks == 0 &&
		m.PandaFlags&(pandaFlagSneezing|pandaFlagRolling|pandaFlagSitting|pandaFlagOnBack) == 0
}

// pandaFlagsUpdate 生成一次 metadata 22 同步包（标志变化时使用）。
func pandaFlagsUpdate(m *mob) pendingPacket {
	return pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataPandaFlagsIndex, m.PandaFlags),
	}
}

// pandaEatCounterUpdate 生成一次 metadata 19（进食计数）同步包。
func pandaEatCounterUpdate(m *mob) pendingPacket {
	return pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeEntityMetadataVarInt(m.ID, protocol.EntityMetadataPandaEatCounterIndex, int32(m.PandaEatTicks)),
	}
}

// mobSlotEquipmentPacket 生成只包含一个装备槽的 Set Equipment 包。
// mobEquipmentPacket 在所有槽位为空时返回 nil，无法通知客户端“手里的竹子
// 已被吃掉”，因此清空主手时需要单独下发该槽（空堆栈编码为数量 0）。
func mobSlotEquipmentPacket(m *mob, slot int) pendingPacket {
	return pendingPacket{
		dim: m.Dim, x: m.X, z: m.Z,
		packet: protocol.EncodeSetEquipment(m.ID, []protocol.EquipmentSlotEntry{
			{Slot: byte(slot), Data: m.Equipment[slot].AppendSlot(nil)},
		}),
	}
}

// tickPandaEating 推进一 tick 的熊猫进食状态（原版 Panda.aiStep →
// handleEating，服务端部分），并把需要广播的元数据、音效与装备包追加到
// packets。调用方必须持有 entityMu（s.nextRandom 与 mob 状态都在锁内）。
//
// 原版语义：只有坐着、主手拿着物品、且没有被雷雨惊吓（worried + thundering）
// 时才可能开始进食（每 tick 1/80）；主手为空或站起时立即停止。进食计数从 1
// 开始每 tick 递增，计数 > 80 后每 tick 1/20 结束；结束时若计数 > 100 且主手
// 物品属于 panda_eats_from_ground 标签，则整叠物品被吃掉并站起。进食期间
// 每 5 tick 播放一次进食音效（原版同时生成物品粒子，gmcs 的粒子编码不支持
// 物品数据，故未实现）。
func (s *Server) tickPandaEating(m *mob, packets *[]pendingPacket) {
	sitting := m.PandaFlags&pandaFlagSitting != 0
	held := m.Equipment[protocol.EquipmentMainHand]
	scared := pandaVariant(m) == pandaGeneWorried && s.weather.thundering
	if m.PandaEatTicks == 0 && sitting && !scared && !held.IsEmpty() &&
		s.nextRandom()%pandaEatStartChance == 0 {
		// 起始 tick 置 1 后同 tick 递增到 2；只在递增后同步一次，避免先发
		// 一个马上被覆盖的 metadata 19=1。
		m.PandaEatTicks = 1
	} else if held.IsEmpty() || !sitting {
		if m.PandaEatTicks != 0 {
			m.PandaEatTicks = 0
			*packets = append(*packets, pandaEatCounterUpdate(m))
		}
	}
	if m.PandaEatTicks == 0 {
		return
	}
	if m.PandaEatTicks%pandaEatSoundPeriod == 0 {
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.panda.eat"); ok {
			// 原版音量 0.5+0.5×nextInt(2)，音高约 1.0。
			*packets = append(*packets, pendingPacket{
				dim: m.Dim, x: m.X, z: m.Z,
				packet: protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, m.ID,
					0.5+0.5*float32(s.nextRandom()&1), 1, 0),
			})
		}
	}
	if m.PandaEatTicks > pandaEatStopTicks && s.nextRandom()%pandaEatStopChance == 0 {
		if m.PandaEatTicks > pandaEatConsumeTicks &&
			registry.ItemInTag(pandaEatsFromGroundTag, held.ItemID) {
			// 原版同时触发 GameEvent.EAT（潜影/监守者振动），gmcs 未实现
			// GameEvent 广播，因此只保留清空主手与站起。
			m.Equipment[protocol.EquipmentMainHand] = item.Empty()
			*packets = append(*packets, mobSlotEquipmentPacket(m, protocol.EquipmentMainHand))
			m.PandaFlags &^= pandaFlagSitting
			*packets = append(*packets, pandaFlagsUpdate(m))
		}
		m.PandaEatTicks = 0
		*packets = append(*packets, pandaEatCounterUpdate(m))
		return
	}
	m.PandaEatTicks++
	*packets = append(*packets, pandaEatCounterUpdate(m))
}

// pandaSneezeDropsSlime 对应 gameplay/panda_sneeze 礼物表：1/700 掉落
// 1 个 slime_ball，其余 699 权重为空。
func pandaSneezeDropsSlime(roll uint64) bool {
	return roll%pandaSneezeSlimeRolls == 0
}

// pandaSneezeLocked 触发一次喷嚏：粒子、音效、附近成年熊猫惊吓跳跃，
// 以及 1/700 的 slime_ball 礼物掉落。调用方必须持有 entityMu；
// 掉落延后到解锁后生成（spawnItem 会再次加 entityMu）。
func (s *Server) pandaSneezeLocked(m *mob, w *world.World, ageUps *[]pendingPacket, drops *[]pendingPandaDrop) {
	yaw := float64(m.Yaw) * math.Pi / 180
	x := m.X - (pandaWidth+1)*0.5*math.Sin(yaw)
	y := m.Y - 0.1
	z := m.Z + (pandaWidth+1)*0.5*math.Cos(yaw)
	if particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:sneeze"); ok {
		*ageUps = append(*ageUps, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeLevelParticles(x, y, z, 0, 0, 0, 0, 1, particleID, false),
		})
	}
	if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.panda.sneeze"); ok {
		*ageUps = append(*ageUps, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z,
			packet: protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0),
		})
	}
	for _, other := range s.mobs {
		if other == m || other.Dead || other.Kind != mobPanda || other.Dim != m.Dim {
			continue
		}
		if other.Baby || other.PandaHopVelocity != 0 || !pandaCanAct(other) {
			continue
		}
		if math.Abs(other.X-m.X) > pandaSneezeReactionRange ||
			math.Abs(other.Y-m.Y) > pandaSneezeReactionRange ||
			math.Abs(other.Z-m.Z) > pandaSneezeReactionRange {
			continue
		}
		if w != nil && mobBoxHasWater(w, mobBox(other.X, other.Y, other.Z)) {
			continue
		}
		// 原版 jumpFromGround：nearby 熊猫获得一次垂直跳跃速度。
		other.PandaHopGroundY = other.Y
		other.PandaHopVelocity = mobJumpVelocity
	}
	if pandaSneezeDropsSlime(s.nextRandom()) {
		*drops = append(*drops, pendingPandaDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
	}
}

// 流浪商人的夜晚/白天行为与敌对生物规避（反编译 1.21.11 dde
// WanderingTrader）：
//   - registerGoals 添加 UseItemGoal(Potions.INVISIBILITY)，条件为
//     level.isDarkOutside() && !isInvisible()；另有一个 UseItemGoal(MILK_BUCKET)，
//     条件为 level.isBrightOutside() && isInvisible()。饮用完成后隐身药水
//     持续 3600 tick，牛奶清除全部效果；
//   - registerGoals 还添加了 AvoidEntityGoal：僵尸 8 格、唤魔者 12 格、
//     卫道士 8 格、恼鬼 8 格、掠夺者 15 格、幻术师 12 格、僵尸猪灵 10 格。
//
// gmcs 没有 UseItemGoal/Goal 系统，用每个 tick 的状态机近似；饮用音效与
// 20 tick 使用动画未实现。
const (
	wanderingTraderPotionDurationTicks = int32(3600)
	// wanderingTraderInvisibleFlag 是 Entity 共享 flags 的 bit 5
	// （反编译 cgk.setInvisible 调用 setSharedFlag(5, ...)）；与
	// entity_metadata.go 的 entitySharedFlagInvisible 同一位。
	wanderingTraderInvisibleFlag = entitySharedFlagInvisible
)

// wanderingTraderAvoidRange 返回流浪商人主动躲避该生物的距离；不躲避时
// 返回 false。距离取自反编译 registerGoals 中 AvoidEntityGoal 的构造参数。
func wanderingTraderAvoidRange(kind mobKind) (float64, bool) {
	switch kind {
	case mobZombie:
		return 8, true
	case mobEvoker:
		return 12, true
	case mobVindicator, mobVex:
		return 8, true
	case mobPillager:
		return 15, true
	case mobIllusioner:
		return 12, true
	case mobZoglin:
		return 10, true
	}
	return 0, false
}

// tickWanderingTraderAvoidLocked 让流浪商人躲避附近的原版 AvoidEntityGoal
// 目标。调用方持有 entityMu；只写入 PanicTicks/PanicX/PanicZ，实际逃跑
// 由 tickMobs 后续的被动生物 PanicGoal 分支完成。
func (s *Server) tickWanderingTraderAvoidLocked(m *mob) bool {
	if m == nil || m.Dead || m.NoAI || m.Baby {
		return false
	}
	var threat *mob
	best := math.Inf(1)
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != m.Dim {
			continue
		}
		rangeLimit, ok := wanderingTraderAvoidRange(other.Kind)
		if !ok {
			continue
		}
		distance := math.Hypot(other.X-m.X, other.Z-m.Z)
		if distance > rangeLimit || distance >= best {
			continue
		}
		best, threat = distance, other
	}
	if threat == nil {
		return false
	}
	m.PanicTicks = mobPanicTicks
	m.PanicX, m.PanicZ = threat.X, threat.Z
	return true
}

// tickWanderingTraderPotionLocked 近似原版流浪商人的两个 UseItemGoal：
// 夜晚未隐身时喝隐身药水；白天隐身时喝牛奶清除全部效果。调用方持有
// entityMu。返回需要广播的效果/元数据包。
func (s *Server) tickWanderingTraderPotionLocked(m *mob) (mobEnvironment, bool) {
	if m == nil || m.Dead || m.NoAI || m.Baby {
		return mobEnvironment{}, false
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	invisible := m.Effects[registry.MobEffectInvisibility].active
	if s.isNight() {
		if !invisible {
			applyMobEffectInstance(&m.Effects, registry.MobEffectInvisibility,
				wanderingTraderPotionDurationTicks, 0)
			effect := m.Effects[registry.MobEffectInvisibility]
			env.packets = append(env.packets, mobEffectPacket(m.ID, registry.MobEffectInvisibility, effect))
		}
	} else if invisible {
		// 牛奶清除全部状态效果（原版 MilkBucketItem 的 finishUsingItem）。
		for id := range m.Effects {
			effect := &m.Effects[id]
			if !effect.active {
				continue
			}
			effect.active = false
			env.packets = append(env.packets, protocol.EncodeRemoveMobEffect(m.ID, int32(id)))
			if id == registry.MobEffectGlowing {
				m.Glowing = false
			}
		}
	}
	nowInvisible := m.Effects[registry.MobEffectInvisibility].active
	if nowInvisible != m.WanderingTraderInvisible {
		m.WanderingTraderInvisible = nowInvisible
		// mobSharedFlags 已从效果状态推导隐身位，不再单独 OR。
		flags := mobSharedFlags(m)
		env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, flags))
	}
	return env, len(env.packets) > 0
}

// tickMobs 更新全部生物：追击/游荡、攻击玩家、清理死亡与远离的生物。
func (s *Server) tickMobs(players []*session) {
	if !s.mobsEnabled {
		return
	}
	// 心脏方块没有注册方块实体：每 20 tick 更新已加载心脏的方块状态并在
	// 夜晚生成保护者；载入后的鸣骇者绑定也在同一节拍重建。
	if s.gameTicks.Load()%creakingHeartUpdateInterval == 0 {
		s.restoreCreakingHeartBindings()
		s.tickCreakingHearts(players)
	}
	// 复用临时切片：入口截断、退出时把结果写回（容量保留供下一帧使用）。
	scratch := &s.tickScratch
	attacks := scratch.attacks[:0]
	arrows := scratch.arrows[:0]
	potions := scratch.potions[:0]
	sonicBooms := scratch.sonicBooms[:0]
	shulkerShots := scratch.shulkerShots[:0]
	summons := scratch.summons[:0]
	fangs := scratch.fangs[:0]
	priming := scratch.priming[:0]
	explosions := scratch.explosions[:0]
	moves := scratch.moves[:0]
	heads := scratch.heads[:0]
	removals := scratch.removals[:0]
	insides := scratch.insides[:0]
	envs := scratch.envs[:0]
	ageUps := scratch.ageUps[:0]
	births := scratch.births[:0]
	eggs := scratch.eggs[:0]
	splits := scratch.splits[:0]
	equipmentDrops := scratch.equipmentDrops[:0]
	riderDismounts := scratch.riderDismounts[:0]
	// 嗅探兽挖掘掉落与猫礼物都需要 spawnItem（会再次加 entityMu），因此
	// 锁内只排队，解锁后结算；这些事件很少发生，没有事件的帧不分配切片。
	var snifferDigs []pendingSnifferDig
	// 治愈到期的僵尸村民同样要在锁外生成村民（addMob 需要再次加 entityMu）；
	// 没有到期治愈的帧不分配切片。
	var cures []pendingZombieVillagerCure
	// 村庄铁傀儡生成与铜傀儡拾取/投递都在锁内排队，解锁后结算：
	// 生成/丢弃需要重入 entityMu，投递要按 containerTransferMu → entityMu
	// 的顺序获取容器与实体锁。
	var villageGolemSpawns []pendingVillageGolemSpawn
	var copperPickups []pendingCopperPickup
	var copperSources []pendingCopperSource
	var copperDeliveries []pendingCopperDelivery
	// 铜傀儡完全氧化后的雕像转化在锁外写方块/广播，步骤同其它转化事件。
	var copperStatues []pendingCopperGolemStatue
	// 疣猪兽在主世界停留过久后转化为僵尸疣猪兽：锁内只排队，解锁后
	// 再生成新实体；事件稀少，无转化的帧不分配切片。
	var hoglinConversions []pendingHoglinConversion
	// 蝌蚪成长同样在锁内移除旧实体、锁外生成青蛙（见 froglight.go）。
	var tadpoleGrowths []pendingTadpoleGrowth
	// 雪傀儡雪迹同理：锁内只记录位置，解锁后再写方块并广播。
	var snowTrails []pendingSnowTrail
	var catGifts []pendingCatGift
	// 熊猫繁殖需要把继承的基因带到解锁后的生成阶段；喷嚏礼物掉落同样
	// 要等解锁后调用 spawnItem。事件稀少，无事件帧不分配切片。
	var pandaBirths []pendingPandaBirth
	var pandaDrops []pendingPandaDrop
	var pufferPoisonTargets []*session
	// 海豚给附近水中玩家施加的“海豚的恩惠”同样在锁外施加（applyEffect/
	// tryWrite 会取玩家 stateMu）；无受益玩家的帧不分配切片。
	var dolphinGraceTargets []*session
	// 骑乘鹦鹉螺的玩家需要 Breath of the Nautilus；与海豚恩惠一样在锁外施加。
	var nautilusRiderTargets []*session
	// 传送门：锁内只累计进入时间并排队，解锁后再解析/构建目标门并移动
	// 实体（建门会广播方块更新）；无实体进入传送门的帧不分配切片。
	var portalMoves []pendingEntityPortal
	// 袭击队长死亡的击杀玩家：不祥之兆在锁外施加（applyEffect/tryWrite
	// 会获取玩家 stateMu/写锁）；事件稀少，无事件的帧不分配切片。
	var raidCaptainKills []*session
	// 蠹虫受击唤醒要写方块/生成蠹虫（两者都会重入 entityMu），锁内只排队；
	// 没有唤醒的帧不分配切片。
	var silverfishWakes []pendingSilverfishWake
	var froglightDrops []pendingFroglight
	var sheepGrassEats []pendingSheepGrass
	// 僵尸 BreakDoorGoal 的敲门/破坏进度包在锁内排队；木门移除需要写方块
	// 并广播更新，同样在解锁后执行。无破门事件的帧不分配切片。
	var doorBreakPackets []pendingPacket
	var zombieDoorBreaks []pendingZombieDoorBreak
	var turtleScutes []pendingTurtleScute
	// 海龟产卵要在锁外写方块并登记随机刻（广播/registerCrop 会获取其它锁），
	// 锁内只排队；事件稀少，无产卵的帧不分配切片。
	var turtleEggLays []pendingTurtleEggLay
	var allayDrops []pendingAllayDrop
	var allayGives []pendingAllayGive
	var allayPickups []pendingAllayPickup
	// allayEquipmentPackets 承载 Allay 主手装备（携带物品）变化时的 Set
	// Equipment 包：AllayHeld 与通用 Equipment 分离，拾取/投递/死亡都只在
	// 锁内排队，解锁后广播。
	var allayEquipmentPackets []pendingPacket
	// dancePackets 承载 Allay 跳舞元数据的待广播包（状态变化时才发包的表现
	// 事件）。Parrot 没有 DATA_DANCING 字段，跳舞动画由客户端本地驱动。
	var dancePackets []pendingPacket
	// 末影人拿取方块/死亡掉落同样在锁内排队，解锁后广播/生成掉落物。
	var endermanCarryChanges []pendingEndermanBlockChange
	var endermanBlockPlaces []pendingEndermanBlockPlace
	var endermanCarriedDrops []pendingEndermanCarriedDrop
	// 箱子驴/骡/羊驼死亡时掉落箱子与库存，并关闭可能打开的骑乘容器窗口。
	// 这些事件很少发生，无事件的帧不分配切片。
	var storageDrops []mobStorageDrop
	var closedEntityContainers []entityContainerRef
	// 猪灵丢弃物交易：锁内只移除/减堆叠金锭并掷出战利品，解锁后再广播
	// 实体更新并生成掉落物（spawnItem 会重入 entityMu）。
	var piglinBarters []pendingPiglinBarter
	// 骆驼冲刺的 DASH 元数据/音效事件在锁内排队，解锁后广播（与 dancePackets
	// 相同）；骑手座位位置同理，解锁后写入避免持 entityMu 获取玩家 stateMu。
	var camelPackets []pendingPacket
	var camelRiders []camelRiderUpdate
	// 商队羊驼自动牵引到商人时产生的 Set Entity Link 包，锁外广播。
	var traderLlamaLinks []pendingPacket
	defer func() {
		scratch.attacks = attacks
		scratch.arrows = arrows
		scratch.potions = potions
		scratch.sonicBooms = sonicBooms
		scratch.shulkerShots = shulkerShots
		scratch.summons = summons
		scratch.fangs = fangs
		scratch.priming = priming
		scratch.explosions = explosions
		scratch.moves = moves
		scratch.heads = heads
		scratch.removals = removals
		scratch.insides = insides
		scratch.envs = envs
		scratch.ageUps = ageUps
		scratch.births = births
		scratch.eggs = eggs
		scratch.splits = splits
		scratch.equipmentDrops = equipmentDrops
		scratch.riderDismounts = riderDismounts
	}()

	s.entityMu.Lock()
	// 没有生物也没有末影龙时，本帧没有任何实体逻辑可做。常见空服务器
	// （未刷怪/生物已清空）不应为每名玩家加锁构建索敌快照；Boss 血条
	// 仍需同步（清掉可能残留的旧血条）。
	if len(s.mobs) == 0 && s.dragon == nil {
		s.entityMu.Unlock()
		s.syncBossBars(players)
		return
	}
	// 玩家快照只构建一次：后续每只生物的内层循环复用。隐身状态在 tick
	// 期间不会变化（玩家效果在本函数之前推进），因此无需逐生物加锁读取。
	// 快照按维度分桶：生物只扫描同维度玩家，内层循环不再比较维度。
	targetsByDim := &scratch.mobTargetsByDim
	for i := range targetsByDim {
		targetsByDim[i] = targetsByDim[i][:0]
	}
	for _, player := range players {
		x, y, z, _, _ := player.playerPosition()
		dim := player.dimensionID()
		if int(dim) >= len(targetsByDim) {
			// 未知维度：原逻辑下它也不会匹配任何生物的有效维度。
			continue
		}
		targetsByDim[dim] = append(targetsByDim[dim], mobTargetPlayer{
			player:     player,
			dim:        dim,
			x:          x,
			y:          y,
			z:          z,
			attackable: player.canBeAttacked(),
			invisible:  player.hasEffect(registry.MobEffectInvisibility),
		})
	}
	simulationDistance := s.mobSimulationDistance()
	for id, m := range s.mobs {
		var targets []mobTargetPlayer
		if int(m.Dim) < len(targetsByDim) {
			targets = targetsByDim[m.Dim]
		}
		if m.Dead {
			// 僵尸在破门过程中死亡/被移除时清除客户端的破坏进度动画。
			doorBreakPackets = append(doorBreakPackets, s.resetZombieDoorBreakLocked(m)...)
			for _, passenger := range []*session{m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4} {
				if passenger == nil {
					continue
				}
				// 死亡坐骑必须解除座位；否则玩家会继续保留 mountedVehicle ID，
				// 在坐骑移除后反复发送无效 Move Vehicle 包。
				passenger.mountedVehicle.Store(0)
				passenger.vehicleInput.Store(0)
				riderDismounts = append(riderDismounts, pendingRiderDismount{
					player: passenger,
					id:     id,
					dim:    m.Dim,
					x:      m.X,
					y:      m.Y,
					z:      m.Z,
					yaw:    m.Yaw,
				})
			}
			m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4 = nil, nil, nil, nil
			if m.Chest || len(m.Storage) > 0 {
				stacks := make([]item.Stack, 0, len(m.Storage)+1)
				if m.Chest {
					if chest, err := item.FromName("minecraft:chest", 1); err == nil {
						stacks = append(stacks, chest)
					}
				}
				for _, stack := range m.Storage {
					if !stack.IsEmpty() {
						stacks = append(stacks, stack)
					}
				}
				if len(stacks) > 0 {
					storageDrops = append(storageDrops, mobStorageDrop{
						dim: m.Dim, x: m.X, y: m.Y, z: m.Z, stacks: stacks,
					})
				}
				// 清空库存，避免死亡动画期间重复掉落。
				m.Chest = false
				m.Storage = nil
				closedEntityContainers = append(closedEntityContainers, entityContainerRef{dim: m.Dim, id: id})
			}
			if !m.EquipmentDropped && mobHasEquipment(m) {
				m.EquipmentDropped = true
				equipmentDrops = append(equipmentDrops, mobEquipmentDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z, equipment: m.Equipment})
			}
			if m.Kind == mobArmorStand && m.ArmorStandDropStandItem && !m.ArmorStandItemDropped {
				// ArmorStand.brokenByPlayer：破坏时把带自定义名称的盔甲架物品
				// 放回地面；爆炸只掉装备，因此由破坏来源决定该标记。
				m.ArmorStandItemDropped = true
				if stack, err := item.FromName("minecraft:armor_stand", 1); err == nil {
					stack.CustomName = m.CustomName
					storageDrops = append(storageDrops, mobStorageDrop{
						dim: m.Dim, x: m.X, y: m.Y, z: m.Z, stacks: []item.Stack{stack},
					})
				}
			}
			if !m.AllayHeld.IsEmpty() && s.itemsEnabled {
				// 携带中的 Allay 死亡时把物品放回地面（清空 AllayHeld 保证
				// 死亡动画期间只掉一次）。物品不写入通用 Equipment，因此不会
				// 走 mobHasEquipment 的重复掉落；主手装备包单独清空。
				allayDrops = append(allayDrops, pendingAllayDrop{
					dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z, stack: m.AllayHeld,
				})
				m.AllayHeld = item.Empty()
				allayEquipmentPackets = append(allayEquipmentPackets, pendingPacket{
					dim: m.Dim, x: m.X, z: m.Z, packet: allayHeldEquipmentMetadata(m),
				})
			}
			if m.Kind == mobCopperGolem && !m.CopperHeld.IsEmpty() && s.itemsEnabled {
				// 铜傀儡死亡时同样把携带的一件物品放回地面，避免物品丢失。
				allayDrops = append(allayDrops, pendingAllayDrop{
					dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z, stack: m.CopperHeld,
				})
				m.CopperHeld = item.Empty()
			}
			if m.Kind == mobEnderman && m.CarriedBlock != 0 {
				// 原版 Enderman.dropCustomDeathLoot：携带方块按方块战利品表
				// 掉落（不是放回世界）；清空状态避免死亡动画期间重复掉落。
				endermanCarriedDrops = append(endermanCarriedDrops, pendingEndermanCarriedDrop{
					dim: m.Dim, x: m.X, y: m.Y, z: m.Z, state: m.CarriedBlock,
				})
				m.CarriedBlock = 0
			}
			if (m.Kind == mobMagmaCube || m.Kind == mobSlime) && !m.Split && m.Size > 1 {
				m.Split = true
				splits = append(splits, mobSplit{dim: m.Dim, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, size: m.Size})
			}
			// 袭击队长死亡：在死亡后的第一个 tick 结算一次，记录击杀的在线
			// 玩家（HurtByName）；击杀者不在线时不补发。结算后清除标记，
			// 死亡实体不再需要该字段。
			if m.RaidCaptain && m.DeadTicks == 0 {
				if killer := raidCaptainKillerLocked(m, players); killer != nil {
					raidCaptainKills = append(raidCaptainKills, killer)
				}
				m.RaidCaptain = false
			}
			m.DeadTicks++
			if m.DeadTicks >= mobDeathTicks {
				delete(s.mobs, id)
				removals = append(removals, id)
			}
			continue
		}
		// 职业由工作站认领（merchant.go）或交易升级（storeMerchantState）
		// 在锁外路径修改；这里比较已同步快照，只在变化时补发一次
		// DATA_VILLAGER_DATA。
		if m.Kind == mobVillager {
			if packet := villagerDataUpdatePacketLocked(m); packet != nil {
				envs = append(envs, mobEnvironment{
					dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
					packets: [][]byte{packet},
				})
			}
			if spawn, ok := s.tickVillagerGossipLocked(m); ok {
				villageGolemSpawns = append(villageGolemSpawns, spawn)
			}
		}
		// 下界传送门：非玩家实体在门内停留达到 entityPortalDelayTicks 后
		// 排队传送；目标维度解析与建门在锁外结算。骑乘玩家的生物不在此
		// 处理（玩家维度切换走既有的 checkPortalTravel）。
		if m.PortalCooldown > 0 {
			m.PortalCooldown--
		}
		if m.passengerCount() == 0 {
			if m.PortalCooldown == 0 && s.entityInNetherPortal(m.Dim, m.X, m.Y, m.Z) {
				m.PortalTicks++
				if m.PortalTicks >= entityPortalDelayTicks {
					m.PortalTicks = 0
					portalMoves = append(portalMoves, pendingEntityPortal{
						id: m.ID, from: m.Dim, x: m.X, y: m.Y, z: m.Z,
					})
					continue
				}
			} else {
				m.PortalTicks = 0
			}
		}
		if (m.Kind == mobCat || m.Kind == mobOcelot) && m.TicksLived <= mobFelineDespawnAge {
			m.TicksLived++
		}
		// 生物插箭视觉的计数衰减：与玩家侧 tickPlayerArrowCount 相同的
		// 20 tick 节拍，递减后同步 DATA_ARROW_COUNT_ID（元数据索引 12）。
		if m.ArrowCount > 0 && s.worldAge.Load()%20 == 0 {
			m.ArrowCount--
			envs = append(envs, mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{protocol.EncodeEntityMetadataVarInt(
					m.ID, protocol.EntityMetadataArrowCountIndex, m.ArrowCount)},
			})
		}

		if m.LifeTicks > 0 {
			m.LifeTicks--
			if m.LifeTicks == 0 {
				delete(s.mobs, id)
				removals = append(removals, id)
				continue
			}
		}
		// 僵尸村民治愈倒计时：存活期间每 tick 递减，与 AI/NoAI 无关；
		// 归零后移除旧实体并排队在原位置生成村民。
		if m.CureTicks > 0 {
			m.CureTicks--
			if m.CureTicks == 0 {
				delete(s.mobs, id)
				removals = append(removals, id)
				cures = append(cures, pendingZombieVillagerCure{
					dim: m.Dim, x: m.X, y: m.Y, z: m.Z, baby: m.Baby,
					trades: m.TradeOffers, tradeXP: m.TradeXP, tradeLevel: m.TradeLevel,
				})
				continue
			}
		}
		if m.HurtByTicks > 0 {
			m.HurtByTicks--
			if m.HurtByTicks == 0 {
				m.HurtByName = ""
			}
		}
		// 山羊冲撞冷却：命中后写入，按 tick 独立倒计时（与是否有目标无关）。
		// 冲刺/蓄力状态由 goatRamStep 在攻击分支里维护。
		if m.Kind == mobGoat && m.RamCooldown > 0 {
			m.RamCooldown--
		}
		// 马跳跃抬身状态（AbstractHorse.DATA_ID_FLAGS bit5）维持 20 tick；
		// 到期时广播清除，迟到的观察者由 mobMetadataPackets 补发当前值。
		if isHorseJumpMob(m.Kind) && m.HorseStandingTicks > 0 {
			m.HorseStandingTicks--
			if m.HorseStandingTicks == 0 && m.HorseStanding {
				m.HorseStanding = false
				envs = append(envs, mobEnvironment{
					dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
					packets: [][]byte{horseStandingMetadata(m.ID, false)},
				})
			}
		}
		if m.HurtByMobTicks > 0 {
			m.HurtByMobTicks--
			if m.HurtByMobTicks == 0 {
				m.HurtByMobID = 0
			}
		}
		if env, ok := s.tickMobEffects(m); ok {
			envs = append(envs, env)
			if m.Dead {
				continue
			}
		}
		// 快乐恶魂连续治疗（原版 HappyGhast.aiStep → continuousHeal）：
		// 未受伤且生命未满时，每 20 tick 在云层/降水中或每 600 tick 恢复 1 点。
		if m.Kind == mobHappyGhast && s.f24GhastTickHealing(m) {
			ageUps = append(ageUps, pendingPacket{
				dim: m.Dim, x: m.X, z: m.Z,
				packet: protocol.EncodeEntityMetadataFloat(
					m.ID, protocol.EntityMetadataLivingHealthIndex, m.Health),
			})
		}
		if m.Kind == mobWanderingTrader {
			// 原版 registerGoals 的 AvoidEntityGoal 与夜晚隐身/白天牛奶
			// UseItemGoal（反编译见上方辅助函数注释）。
			s.tickWanderingTraderAvoidLocked(m)
			if env, ok := s.tickWanderingTraderPotionLocked(m); ok {
				envs = append(envs, env)
			}
		}
		// 骑乘鹦鹉螺的玩家获得 Breath of the Nautilus（AbstractNautilus.
		// applyEffects）：效果 60 tick，每 40 tick 刷新一次，缺失时立即补上。
		if rider := s.tickNautilusRiderEffect(m); rider != nil {
			nautilusRiderTargets = append(nautilusRiderTargets, rider)
		}
		// 成年猪灵拾取附近掉落的金锭并掷出以物易物结果（见
		// tickPiglinBarterPickupLocked 的原版依据与近似说明）。
		if barter, ok := s.tickPiglinBarterPickupLocked(m); ok {
			piglinBarters = append(piglinBarters, barter)
		}
		// 蜇刺后的蜜蜂失去螫针，并在约 20 tick 后死亡（原版）。
		if m.Kind == mobBee {
			if env, ok := s.tickBeeStinger(m); ok {
				envs = append(envs, env)
				continue
			}
		}
		// 鹦鹉螺冲刺与骆驼同属 PlayerRideableJumping：冷却 40 tick、DASH
		// 元数据约 5 tick 后清除，冲量在水中是陆地的 1.2/0.5 倍。
		if m.Kind == mobNautilus && (m.NautilusDashCooldown > 0 || m.NautilusDashing) {
			nautilusWorld := s.worldFor(m.Dim)
			if s.tickNautilusDash(m, nautilusWorld, &camelPackets) {
				moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
				insides = append(insides, insideCheck{dim: m.Dim, box: mobBox(m.X, m.Y, m.Z), w: nautilusWorld})
				if m.Passenger != nil {
					seatX, seatY, seatZ := mobSeatPosition(m, 0)
					camelRiders = append(camelRiders, camelRiderUpdate{
						player: m.Passenger, dim: m.Dim,
						x: seatX, y: seatY, z: seatZ,
						yaw: m.Yaw, pitch: m.Pitch,
					})
				}
			}
		}
		// 骆驼/骆驼尸壳冲刺由服务端推进：原版客户端在跳跃释放时发送
		// START_RIDING_JUMP，服务端只需维护 DASH 元数据、冷却与音效；这里
		// 同时按原版冲量推进位置，让没有发送 Move Vehicle 的骑手/观测者也能
		// 看到冲刺结果。CamelHusk 继承 Camel 的同一套冲刺路径，只替换音效。
		if (m.Kind == mobCamel || m.Kind == mobCamelHusk) &&
			(m.CamelDashCooldown > 0 || m.CamelDashing) {
			camelWorld := s.worldFor(m.Dim)
			if s.tickCamelDash(m, camelWorld, &camelPackets) {
				moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
				insides = append(insides, insideCheck{dim: m.Dim, box: mobBox(m.X, m.Y, m.Z), w: camelWorld})
				if m.Passenger != nil {
					if m.Passenger2 != nil {
						seatX, seatY, seatZ := mobSeatPosition(m, 0)
						camelRiders = append(camelRiders, camelRiderUpdate{
							player: m.Passenger, dim: m.Dim,
							x: seatX, y: seatY, z: seatZ,
							yaw: m.Yaw, pitch: m.Pitch,
						})
					} else {
						camelRiders = append(camelRiders, camelRiderUpdate{
							player: m.Passenger, dim: m.Dim,
							x: m.X, y: m.Y + mountedMobSeatHeightFor(m.Kind), z: m.Z,
							yaw: m.Yaw, pitch: m.Pitch,
						})
					}
				}
				if m.Passenger2 != nil {
					seatX, seatY, seatZ := mobSeatPosition(m, 1)
					camelRiders = append(camelRiders, camelRiderUpdate{
						player: m.Passenger2, dim: m.Dim,
						x: seatX, y: seatY, z: seatZ,
						yaw: m.Yaw, pitch: m.Pitch,
					})
				}
			}
		}
		// 马/驴/骡等 AbstractHorse 的跳跃竖直速度由服务端推进（原版客户端
		// 只在本地 travel 应用跳跃，gmcs 为没有 Move Vehicle 的观测者补上
		// 相同的重力/阻力轨迹）；水平位置仍由骑手的 Move Vehicle 提供。
		if isHorseJumpMob(m.Kind) && m.HorseJumping && m.Passenger != nil {
			horseWorld := s.worldFor(m.Dim)
			if s.tickHorseJump(m, horseWorld) {
				moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
				insides = append(insides, insideCheck{dim: m.Dim, box: mobBox(m.X, m.Y, m.Z), w: horseWorld})
				seatX, seatY, seatZ := mobSeatPosition(m, 0)
				camelRiders = append(camelRiders, camelRiderUpdate{
					player: m.Passenger, dim: m.Dim,
					x: seatX, y: seatY, z: seatZ,
					yaw: m.Yaw, pitch: m.Pitch,
				})
			}
		}
		// 被玩家骑乘的生物冻结 AI；位置由 Move Vehicle 包驱动。
		if m.Passenger != nil {
			continue
		}
		// stats 需要提前取值：下面的“最近可见玩家”扫描要用 followRange 限定
		// 视线判定的候选，后续移动/AI 分支复用同一份副本。
		stats := mobKinds[m.Kind]
		// 寻找最近的玩家（含旁观者，用于反弃用检查）与最近的可攻击玩家（AI 目标）。
		// 只有同维度的玩家可见/可攻击该生物。Goal 迁移生物的挂接点放在公共
		// 前置逻辑（反弃用、模拟距离、环境/流体、NoAI）之后，保证迁移不会
		// 绕过这些所有生物共享的结算。
		var (
			nearest                 *session
			nearestDistance         = math.MaxFloat64
			nearestDistanceSq       = math.MaxFloat64
			nearestPlayer           *session
			nearestPlayerDistanceSq = math.MaxFloat64
			ownerPlayer             *session
			ownerAttacker           *session
			ownerAttackDist         = math.MaxFloat64
			ownerAttackDistSq       = math.MaxFloat64
			ownerTarget             *session
			ownerTargetDist         = math.MaxFloat64
			ownerTargetDistSq       = math.MaxFloat64
			attackerPlayer          *session
			attackerDistance        = math.MaxFloat64
			attackerDistanceSq      = math.MaxFloat64
			retained                *session
			retainedDistance        = math.MaxFloat64
			retainedDistanceSq      = math.MaxFloat64
			playerDistance          = math.MaxFloat64
			playerDistanceSq        = math.MaxFloat64
		)
		for i := range targets {
			target := &targets[i]
			dx := target.x - m.X
			dy := target.y - m.Y
			dz := target.z - m.Z
			horizontalDistanceSq := dx*dx + dz*dz
			distanceSq := horizontalDistanceSq + dy*dy
			if horizontalDistanceSq < playerDistanceSq {
				playerDistanceSq = horizontalDistanceSq
				nearestPlayer = target.player
			}
			if distanceSq < nearestPlayerDistanceSq {
				nearestPlayerDistanceSq = distanceSq
			}
			if m.Tamed && m.Owner != "" && target.player.name == m.Owner {
				ownerPlayer = target.player
			}
			// 驯服狼的主人的最近攻击者（玩家）优先级高于普通索敌。
			if m.Kind == mobWolf && m.Tamed && ownerPlayer != nil && target.attackable &&
				target.player.entityID == ownerPlayer.lastHurtEntityID.Load() &&
				s.worldAge.Load()-ownerPlayer.lastHurtAt.Load() <= 200 {
				ownerAttacker = target.player
				ownerAttackDistSq = horizontalDistanceSq
			}
			if m.Kind == mobWolf && m.Tamed && ownerPlayer != nil && target.attackable &&
				target.player.entityID == ownerPlayer.lastAttackEntityID.Load() &&
				s.worldAge.Load()-ownerPlayer.lastAttackAt.Load() <= 200 {
				ownerTarget = target.player
				ownerTargetDistSq = horizontalDistanceSq
			}
			if m.HurtByName != "" && target.player.name == m.HurtByName && target.attackable &&
				!(horizontalDistanceSq > 4 && target.invisible) {
				attackerPlayer = target.player
				attackerDistanceSq = horizontalDistanceSq
			}
			if m.TargetName != "" && target.player.name == m.TargetName && target.attackable &&
				!(horizontalDistanceSq > 4 && target.invisible) {
				retained = target.player
				retainedDistanceSq = horizontalDistanceSq
			}
			// 距离先判：大多数玩家都比当前最近目标远，能跳过效果/装备查询。
			if horizontalDistanceSq < nearestDistanceSq && target.attackable &&
				!(m.Kind == mobPiglin && !m.Angry && target.wearsGoldArmor()) &&
				!(horizontalDistanceSq > 4 && target.invisible) {
				// 普通索敌要求视线（近似原版 NearestAttackableTargetGoal 的
				// mustSee）：被墙挡住的玩家不算“最近的可见玩家”。挡墙时继续
				// 扫描更远但可见的玩家；只在候选优于当前最近目标、且已在
				// followRange 内时判定，避免逐生物对所有玩家做视线检查。
				// 攻击者（HurtByName）、保留目标（TargetName）与主人保护目标
				// 不走这里，由下面的覆盖顺序设置，仍可穿墙保持。
				if horizontalDistanceSq <= stats.followRange*stats.followRange &&
					!s.aiTargetSightClear(m, target.x, target.y, target.z) {
					continue
				}
				nearestDistanceSq = horizontalDistanceSq
				nearest = target.player
			}
		}
		if nearest != nil {
			nearestDistance = math.Sqrt(nearestDistanceSq)
		}
		if ownerAttacker != nil {
			ownerAttackDist = math.Sqrt(ownerAttackDistSq)
		}
		if ownerTarget != nil {
			ownerTargetDist = math.Sqrt(ownerTargetDistSq)
		}
		if attackerPlayer != nil {
			attackerDistance = math.Sqrt(attackerDistanceSq)
		}
		if retained != nil {
			retainedDistance = math.Sqrt(retainedDistanceSq)
		}
		if nearestPlayer != nil {
			playerDistance = math.Sqrt(playerDistanceSq)
		}
		// 反弃用（despawn）：严格区分 Mob.removeWhenFarAway、MobCategory
		// 距离与 noActionTime；没有玩家、命名/驯服/牵引/载客生物不会被清空。
		if nearestPlayer != nil {
			if !mobRemoveWhenFarAway(m) {
				m.NoActionTime = 0
			} else {
				despawnRange := mobDespawnDistance(m)
				if nearestPlayerDistanceSq > despawnRange*despawnRange {
					delete(s.mobs, id)
					removals = append(removals, id)
					continue
				}
				noDespawnRange := float64(mobNoDespawnRange * mobNoDespawnRange)
				if m.NoActionTime > mobNoActionDespawnAge &&
					nearestPlayerDistanceSq > noDespawnRange &&
					s.nextRandom()%800 == 0 {
					delete(s.mobs, id)
					removals = append(removals, id)
					continue
				}
				if nearestPlayerDistanceSq < noDespawnRange {
					m.NoActionTime = 0
				}
				m.NoActionTime++
			}
		}

		// 炽足兽在主世界离开岩浆后进入寒冷/颤抖状态（原版
		// Strider.DATA_SUFFOCATING）；该状态按原版移动速度修饰量降低服务端
		// 驱动的行走速度，并在状态变化时同步索引 18 的布尔元数据。
		if m.Kind == mobStrider {
			if env, ok := s.tickStriderCold(s.worldFor(m.Dim), m); ok {
				envs = append(envs, env)
			}
			stats.walkSpeed = striderWalkSpeed(m)
		}
		if m.Kind == mobAxolotl {
			s.tickAxolotlPlayDead(m, &ageUps)
		}
		// 蠹虫受击后 20 tick 扫描附近的 infested 方块并生成蠹虫
		// （原版 daf$b SilverfishWakeUpFriendsGoal，见 silverfish.go）。
		if m.Kind == mobSilverfish {
			s.tickSilverfishWake(s.worldFor(m.Dim), m, &silverfishWakes)
		}
		// 超出模拟距离的生物不推进 AI/移动（原版未加载区块中的生物不 tick）；
		// 仍保留效果/燃烧等前面的基础结算，并由玩家靠近后恢复。
		if nearestPlayer != nil && playerDistance > simulationDistance {
			continue
		}
		// 保留上一 tick 仍有效的玩家目标；攻击者/主人保护目标在下面覆盖。
		if retained != nil && retainedDistance <= stats.followRange {
			nearest = retained
			nearestDistance = retainedDistance
		}
		// 刚被近战攻击的中立/敌对生物优先追打攻击者（原版
		// HurtByTargetGoal）；攻击者已离开 follow range 时仍回退到最近玩家。
		if attackerPlayer != nil && attackerDistance <= stats.followRange {
			nearest = attackerPlayer
			nearestDistance = attackerDistance
		}
		// 幼年生物成长：AgeTicks 归零时转为成年并广播元数据（原版
		// AgeableMob.ageUp → setAge(0) 同步 Baby 字段）。
		if m.Baby {
			m.AgeTicks--
			if m.AgeTicks <= 0 {
				m.Baby = false
				ageUps = append(ageUps, pendingPacket{
					dim:    m.Dim,
					packet: protocol.EncodeEntityMetadataBool(m.ID, mobBabyMetadataIndex(m.Kind), false),
					x:      m.X, z: m.Z,
				})
				if m.Kind == mobTurtle {
					turtleScutes = append(turtleScutes, pendingTurtleScute{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
				}
			}
		}
		// 蝌蚪成长：计时每 tick +1，达到 mobTadpoleGrowTicks 后替换为青蛙
		// （原版 Tadpole 的 age 累计与 ageUp）。旧实体在锁内移除，青蛙在
		// 锁外生成：addMobSpawn 需要重新获取 entityMu，且变体要按蝌蚪所在
		// 位置的群系判定。
		if m.Kind == mobTadpole {
			m.TadpoleAge++
			if m.TadpoleAge >= mobTadpoleGrowTicks {
				delete(s.mobs, id)
				removals = append(removals, id)
				tadpoleGrowths = append(tadpoleGrowths, pendingTadpoleGrowth{
					id: id, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
					yaw: m.Yaw, pitch: m.Pitch,
					name: m.CustomName, nameVisible: m.CustomNameVisible,
				})
				continue
			}
		}
		// 和平难度：只清除官方 Monster 类别，中立生物与生物盟友保留。
		if s.peaceful() && mobVanillaCategoryOf(m.Kind) == vanillaMobMonster {
			delete(s.mobs, id)
			removals = append(removals, id)
			continue
		}
		if m.Kind == mobHoglin {
			// 疣猪兽在主世界停留 15 秒后转化为僵尸疣猪兽（原版 Hoglin
			// aiStep 的 timeInOverworld 计数，回到下界时清零）。旧实体
			// 在锁内移除，僵尸疣猪兽在锁外生成（addMob 需要 entityMu）。
			if m.Dim == world.DimensionOverworld {
				m.HoglinOverworldTicks++
				if m.HoglinOverworldTicks >= hoglinZoglinConversionTicks {
					delete(s.mobs, id)
					removals = append(removals, id)
					hoglinConversions = append(hoglinConversions, pendingHoglinConversion{
						dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
					})
					continue
				}
			} else if m.HoglinOverworldTicks != 0 {
				m.HoglinOverworldTicks = 0
			}
		}
		if m.Kind == mobFox {
			if !m.FoxSleeping {
				s.tickFoxPounce(s.worldFor(m.Dim), m, &moves, &envs)
			}
			// 白天在 8 格内没有玩家时开始睡觉（见 tickFoxSleep）。
			playerNear := nearestPlayer != nil &&
				nearestPlayerDistanceSq <= foxSleepWakeRadius*foxSleepWakeRadius
			s.tickFoxSleep(s.worldFor(m.Dim), m, playerNear, &envs)
		}
		if m.Kind == mobAllay {
			s.tickAllayDelivery(m, targets, &allayGives, &allayEquipmentPackets)
			s.tickAllayTarget(m)
			if packet := s.allayDancingUpdate(m); packet != nil {
				dancePackets = append(dancePackets, pendingPacket{
					dim: m.Dim, packet: packet, x: m.X, z: m.Z,
				})
			}
		}
		if m.Kind == mobArmadillo {
			ageUps = append(ageUps, s.tickArmadillo(m, targets)...)
		}
		// 女巫自饮药水（原版 daj.d_()）：第 4 分支按 getTarget 与女巫的
		// distanceToSqr > 121 选择迅捷，因此需要本 tick 已解析出的最近目标；
		// 饮用完成的药水效果经 pendingPacket 广播。
		if m.Kind == mobWitch {
			// 原版 distanceToSqr 含 Y 轴；-1 表示本 tick 没有玩家目标，避免把
			// 0 距离误当成“目标就在女巫身上”。
			targetDistanceSq := -1.0
			if nearest != nil {
				tx, ty, tz, _, _ := nearest.playerPosition()
				dx, dy, dz := tx-m.X, ty-m.Y, tz-m.Z
				targetDistanceSq = dx*dx + dy*dy + dz*dz
			}
			var witchPackets []pendingPacket
			s.tickWitchDrinking(s.worldFor(m.Dim), m, targetDistanceSq, &witchPackets)
			if len(witchPackets) > 0 {
				env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
				for _, packet := range witchPackets {
					env.packets = append(env.packets, packet.packet)
				}
				envs = append(envs, env)
			}
		}
		// 猫对幻翼的嘶嘶与躲避（原版 Cat 的 hiss/AvoidEntityGoal 近似）：
		// 与索敌无关的表现事件，音效经 envs 在解锁后广播。
		if m.Kind == mobCat {
			if env, ok := s.tickCatPhantomHiss(m); ok {
				envs = append(envs, env)
			}
		}
		// 鹦鹉模仿附近敌对生物（原版 Parrot 的模仿音效）与狼离开水体后
		// 抖水（原版 WolfShakeGoal）：都是与索敌无关的周期性表现事件。
		// 鹦鹉跳舞没有元数据：客户端按附近唱片机本地播放动画（见
		// parrot_dance.go）。
		if m.Kind == mobParrot {
			if env, ok := s.tickParrotImitationLocked(m); ok {
				envs = append(envs, env)
			}
		}
		if m.Kind == mobWolf {
			if env, ok := s.tickWolfShakeLocked(s.worldFor(m.Dim), m); ok {
				envs = append(envs, env)
			}
			// 生命值变化会改变客户端本地计算的尾巴角度；每 tick 比较一次
			// 已同步值，覆盖箭矢/爆炸/命令等非近战伤害与再生治疗路径。
			var wolfPackets [][]byte
			if packet := wolfHealthUpdateLocked(m); packet != nil {
				wolfPackets = append(wolfPackets, packet)
			}
			if len(wolfPackets) > 0 {
				envs = append(envs, mobEnvironment{
					dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
					packets: wolfPackets,
				})
			}
		}
		if m.Kind == mobTraderLlama {
			s.tickTraderLlamaFollow(s.worldFor(m.Dim), m, &moves, &traderLlamaLinks)
		}
		m.tickAllayDuplicationCooldown()
		if m.Kind == mobCreaking {
			// 绑定边界、裂纹/无敌计时与注视冻结（原版 Creaking.checkCanMove）。
			s.tickCreakingHeartBindingLocked(m)
			if m.Dead {
				continue
			}
			if m.CreakingHurtTicks > 0 {
				m.CreakingHurtTicks--
			}
			if m.CreakingHeartCrackTicks > 0 {
				m.CreakingHeartCrackTicks--
			}
			if !s.tickCreakingGazeLocked(m, targets) {
				continue
			}
		}
		if m.Kind == mobPufferfish {
			// 河豚膨胀时使附近玩家中毒；原版在接触时施加，gmcs 用 2.5 格
			// 邻近 + 100 tick 冷却近似（客户端膨胀动画未实现）。
			if m.PufferPoisonCooldown > 0 {
				m.PufferPoisonCooldown--
			}
			if nearestPlayer != nil && playerDistance <= 2.5 && m.PufferPoisonCooldown <= 0 &&
				nearestPlayer.gameModeID() != uint8(config.GameModeSpectator) {
				m.PufferPoisonCooldown = 100
				pufferPoisonTargets = append(pufferPoisonTargets, nearestPlayer)
			}
		}
		if m.Kind == mobDolphin {
			// 海豚给附近水中的玩家施加“海豚的恩惠”（见 dolphin.go）；效果在
			// 锁外施加，这里只排队受益玩家。
			dolphinGraceTargets = append(dolphinGraceTargets, s.dolphinGracePlayersLocked(m, targets)...)
		}
		if m.Kind == mobPanda {
			pandaWorld := s.worldFor(m.Dim)
			pandaInWater := pandaWorld != nil && mobBoxHasWater(pandaWorld, mobBox(m.X, m.Y, m.Z))
			// 打喷嚏惊吓跳跃：用原版跳跃初速/重力/阻力推进高度，逐 tick
			// 位置同步；落地后精确回到起跳高度（物理见 tickMobHop）。
			if s.tickMobHop(m) {
				moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			}
			// 担心基因的熊猫在雷雨中坐下（原版 Panda.aiStep）。
			sitting := m.PandaFlags&pandaFlagSitting != 0
			wantSitting := pandaVariant(m) == pandaGeneWorried && s.weather.thundering && !pandaInWater
			if sitting != wantSitting {
				if wantSitting {
					m.PandaFlags |= pandaFlagSitting
				} else {
					m.PandaFlags &^= pandaFlagSitting
				}
				ageUps = append(ageUps, pandaFlagsUpdate(m))
			}
			// 喷嚏状态机：原版 PandaSneezeGoal 只由幼年熊猫触发（weak
			// 基因概率更高）；sneezeTime > 20 时结算一次喷嚏。
			if m.PandaFlags&pandaFlagSneezing != 0 {
				m.PandaSneezeTicks++
				if m.PandaSneezeTicks > pandaSneezeTicks {
					m.PandaFlags &^= pandaFlagSneezing
					m.PandaSneezeTicks = 0
					ageUps = append(ageUps, pandaFlagsUpdate(m), pendingPacket{
						dim: m.Dim, x: m.X, z: m.Z,
						packet: protocol.EncodeEntityMetadataVarInt(m.ID, protocol.EntityMetadataPandaSneezeTimeIndex, 0),
					})
					s.pandaSneezeLocked(m, pandaWorld, &ageUps, &pandaDrops)
				} else {
					// 客户端熊猫模型用 metadata 18 的计时播放喷嚏动画；
					// 原版每 tick 同步 SynchedEntityData 的变化。
					ageUps = append(ageUps, pendingPacket{
						dim: m.Dim, x: m.X, z: m.Z,
						packet: protocol.EncodeEntityMetadataVarInt(m.ID, protocol.EntityMetadataPandaSneezeTimeIndex, int32(m.PandaSneezeTicks)),
					})
					if m.PandaSneezeTicks == 1 {
						if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.panda.pre_sneeze"); ok {
							ageUps = append(ageUps, pendingPacket{
								dim: m.Dim, x: m.X, z: m.Z,
								packet: protocol.EncodeEntitySoundEffect(soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0),
							})
						}
					}
				}
			} else if m.Baby && pandaCanAct(m) {
				chance := uint64(pandaSneezeChance)
				if pandaVariant(m) == pandaGeneWeak {
					chance = pandaWeakSneezeChance
				}
				if s.nextRandom()%chance == 0 {
					m.PandaFlags |= pandaFlagSneezing
					ageUps = append(ageUps, pandaFlagsUpdate(m))
				}
			}
			// lazy 熊猫随机仰卧；水中或 1/2000 概率结束，结束后冷却
			// 200 tick（原版 PandaLieOnBackGoal）。
			if m.PandaOnBackCooldown > 0 {
				m.PandaOnBackCooldown--
			}
			if m.PandaFlags&pandaFlagOnBack != 0 {
				if pandaInWater || s.nextRandom()%pandaOnBackStopChance == 0 {
					m.PandaFlags &^= pandaFlagOnBack
					m.PandaOnBackCooldown = pandaOnBackCooldownTicks
					ageUps = append(ageUps, pandaFlagsUpdate(m))
				}
			} else if pandaVariant(m) == pandaGeneLazy && m.PandaOnBackCooldown == 0 && pandaCanAct(m) &&
				s.nextRandom()%pandaOnBackChance == 0 {
				m.PandaFlags |= pandaFlagOnBack
				ageUps = append(ageUps, pandaFlagsUpdate(m))
			}
			if m.PandaRollTicks > 0 {
				m.PandaRollTicks--
				// 翻滚期间实际向前移动；原版 PandaRollGoal 也会推动实体。
				// 直接调用 tryMoveMob 并排队位置同步，不等待 AI。
				if m.PandaRollTicks%2 == 0 {
					yaw := float64(m.Yaw) * math.Pi / 180
					nx := m.X - math.Sin(yaw)*0.18
					nz := m.Z + math.Cos(yaw)*0.18
					if w := s.worldFor(m.Dim); w != nil && s.tryMoveMob(w, m, nx, nz) {
						moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
					}
				}
				if m.PandaRollTicks == 0 {
					m.PandaFlags &^= pandaFlagRolling
					ageUps = append(ageUps, pandaFlagsUpdate(m))
				}
			} else if pandaVariant(m) == pandaGenePlayful && pandaCanAct(m) && s.nextRandom()%800 == 0 {
				m.PandaFlags |= pandaFlagRolling
				m.PandaRollTicks = 40
				ageUps = append(ageUps, pandaFlagsUpdate(m))
			}
			// 进食状态机见 tickPandaEating（原版 Panda.aiStep → handleEating）。
			s.tickPandaEating(m, &ageUps)
		}
		mobWorld := s.worldFor(m.Dim)
		// 僵尸鹦鹉螺（1.21.11 ZombieNautilusAi）只主动攻击
		// #minecraft:nautilus_hostiles（数据包当前仅河豚），且只在水中
		// 搜索该目标；受到攻击时按 NautilusAi.setAngerTarget 反击
		// 400 tick。它不会像普通敌对生物那样主动追击附近玩家。
		if m.Kind == mobZombieNautilus {
			if handled, moved := s.tickF23ZNautilusHostile(mobWorld, m, stats, targets, &attacks, &envs); handled {
				if moved {
					appendMobMove(m, mobWorld, &moves, &insides, &heads)
				}
				if m.HurtCooldown > 0 {
					m.HurtCooldown--
				}
				if m.AttackCooldown > 0 {
					m.AttackCooldown--
				}
				continue
			}
			// 未找到合法目标时清除通用玩家索敌，保留后面的水生游荡。
			nearest = nil
			nearestDistance = math.MaxFloat64
			m.TargetName = ""
		}
		if m.Kind == mobCopperGolem && s.tickCopperGolemWeathering(
			mobWorld, m, s.worldAge.Load(), &envs, &copperStatues) {
			// 原版 turnToStatue 在移除实体前掉落装备；CopperHeld 是 gmcs 的
			// 携带物品，转化时同样放回地面，避免雕像化时丢失物品。
			if !m.CopperHeld.IsEmpty() && s.itemsEnabled {
				allayDrops = append(allayDrops, pendingAllayDrop{
					dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z, stack: m.CopperHeld,
				})
				m.CopperHeld = item.Empty()
			}
			delete(s.mobs, id)
			removals = append(removals, id)
			continue
		}
		if m.Kind == mobSheep && m.Sheared && mobWorld != nil {
			if m.SheepEatCooldown > 0 {
				m.SheepEatCooldown--
			} else {
				bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y))-1, int(math.Floor(m.Z))
				if name, ok := registry.BlockNameByState(mobWorld.BlockAt(bx, by, bz)); ok && name == "minecraft:grass_block" {
					m.Sheared = false
					m.SheepEatCooldown = 1000
					sheepGrassEats = append(sheepGrassEats, pendingSheepGrass{dim: m.Dim, x: bx, y: by, z: bz})
				}
			}
		}
		fluidMoved := false
		if !stats.stationary && !m.NoAI && !(m.Kind == mobAxolotl && m.AxolotlPlayingDead) {
			// 1.21.11 AbstractNautilus.isPushedByFluid 返回 false：水流不会推动
			// 鹦鹉螺（气泡柱的独立推力仍由下面的 mobBubbleColumnStep 处理）。
			if m.Kind != mobNautilus {
				fluidMoved = s.mobFluidPush(mobWorld, m)
			}
		}
		// 气泡柱垂直推动：灵魂沙柱把生物向上推、岩浆柱向下拽。与原版
		// BubbleColumnBlock.entityInside 一样不区分 NoAI，因此放在上面的流体
		// 漂流条件之外；垂直位移由本函数直接写入 m.Y，AI 的地面吸附在柱内
		// 不再改高度（见 mobGroundY）。
		bubbleMoved := mobBubbleColumnStep(mobWorld, m)
		if bubbleMoved {
			fluidMoved = true
		}
		var airEnv mobEnvironment
		// 鹦鹉螺的氧气语义与普通水生生物相反：Nautilus.handleAirSupply 在水里
		// 重置 300 tick，离水后才递减并周期性受到溺水伤害（搁浅窒息）。
		if m.Kind == mobNautilus {
			s.tickNautilusLandAir(mobWorld, m, &airEnv)
		} else if !s.witherImmuneToDrowning(m) {
			// 凋灵通过原版 #minecraft:wither_immune_to 标签免疫溺水；tickMobAir
			// 只结算溺水，因此直接跳过氧气推进。其他生物仍照常溺水。
			s.tickMobAir(mobWorld, m, &airEnv)
		}
		if len(airEnv.packets) > 0 || airEnv.drop {
			envs = append(envs, airEnv)
			if m.Dead {
				continue
			}
		}
		// 环境燃烧：接触火/岩浆的点燃、着火伤害与入水熄灭（原版 Entity.baseTick
		// 与 BaseFireBlock 的方块内效果）。
		if env, ok := s.tickMobEnvironment(mobWorld, m); ok {
			envs = append(envs, env)
			if m.Dead {
				continue
			}
		}
		// 岩浆块踩踏：站在顶部时每 0.5 秒受到 1 点 hot_floor 伤害（原版
		// MagmaBlock.stepOn；NoAI 生物同样生效）。
		if env, ok := s.tickMobMagma(mobWorld, m); ok {
			envs = append(envs, env)
			if m.Dead {
				continue
			}
		}
		// 细雪冻结：累计冻结 tick，完全冻结后周期受到冻结伤害（原版
		// InsideBlockEffectType.FREEZE 与 LivingEntity.tick 的 freezing 段）。
		// NoAI 生物同样会冻结，因此放在 NoAI 分支之前。
		if env, ok := s.tickMobFreeze(mobWorld, m); ok {
			envs = append(envs, env)
			if m.Dead {
				continue
			}
		}
		// 甜浆果丛：丛内水平移动的生物受到 1 点伤害，丛中移动减速（原版
		// SweetBerryBushBlock.entityInside）。减速乘数只作用于服务端驱动的
		// 移动速度（玩家的减速由原版客户端本地应用）。
		berryEnv, berrySlow, berryHit := s.tickMobSweetBerry(mobWorld, m)
		if berrySlow {
			stats.walkSpeed *= sweetBerryStuckHorizontal
		}
		if berryHit {
			envs = append(envs, berryEnv)
			if m.Dead {
				continue
			}
		}
		if m.NoAI {
			// 原版 NoAI 停止 Goal/移动，但保留生命、环境与受击冷却。
			if m.Kind == mobFrog {
				// 保留既有 NoAI 青蛙的即时吞食行为（舌头 Goal 不会运行）。
				s.tickFrogEat(m, &froglightDrops, &removals)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			if bubbleMoved {
				// NoAI 生物没有 AI 移动，但气泡柱推动仍要广播给客户端。
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			continue
		}
		// 疣猪兽躲避诡异菌（原版 #minecraft:hoglin_repellents 的
		// AvoidBlockGoal 近似）：附近有排斥方块时放弃当前目标，先朝反方向
		// 走一步；环境/燃烧/氧气结算已在上面完成，不受影响。
		if m.Kind == mobHoglin && s.tickHoglinRepellent(mobWorld, m, stats) {
			appendMobMove(m, mobWorld, &moves, &insides, &heads)
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			if m.AttackCooldown > 0 {
				m.AttackCooldown--
			}
			continue
		}
		// 原版 Axolotl 装死时 AxolotlMoveControl/AxolotlLookControl 不 tick：
		// 停止游荡、逃跑、寻路与看向目标，保留环境/受击结算。
		if m.Kind == mobAxolotl && m.AxolotlPlayingDead {
			m.PanicTicks = 0
			m.WanderTicks = 0
			m.Path = nil
			m.PathStep = 0
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			if m.AttackCooldown > 0 {
				m.AttackCooldown--
			}
			continue
		}
		if m.Kind == mobFrog {
			if s.tickFrogTongue(m, mobWorld, stats, &froglightDrops, &removals, &ageUps, &moves, &insides, &heads) {
				if m.HurtCooldown > 0 {
					m.HurtCooldown--
				}
				if m.AttackCooldown > 0 {
					m.AttackCooldown--
				}
				continue
			}
		}
		// 求偶与繁殖：喂食后的成年动物会靠近同类求偶个体，接触后生成幼年
		// 个体（原版 BreedGoal + Animal.spawnChildFromBreeding）。
		// HappyGhast.canFallInLove 恒为 false，即使命令/NBT 写入了 InLove
		// 也不参与求偶与繁殖。
		if stats.ageable && !m.Baby && m.Kind != mobHappyGhast {
			if m.BreedCooldown > 0 {
				m.BreedCooldown--
			}
			if m.LoveTicks > 0 {
				m.LoveTicks--
				if partner := s.findBreedPartnerLocked(m); partner != nil {
					distance := math.Hypot(partner.X-m.X, partner.Z-m.Z)
					if distance > 1.4 {
						s.moveMobToward(mobWorld, m, partner.X, partner.Z, stats.walkSpeed)
					} else {
						m.LoveTicks = 0
						partner.LoveTicks = 0
						m.BreedCooldown = mobBreedCooldownTicks
						partner.BreedCooldown = mobBreedCooldownTicks
						birthX := (m.X + partner.X) / 2
						birthZ := (m.Z + partner.Z) / 2
						if m.Kind == mobPanda {
							// 熊猫基因在生成包发出前按原版规则继承。
							main, hidden := s.pandaOffspringGenes(m, partner)
							pandaBirths = append(pandaBirths, pendingPandaBirth{
								dim: m.Dim, x: birthX, y: m.Y, z: birthZ, main: main, hidden: hidden,
							})
						} else {
							births = append(births, pendingBirth{
								dim: m.Dim, kind: m.Kind,
								x: birthX, y: m.Y, z: birthZ,
							})
						}
						ageUps = append(ageUps,
							pendingPacket{dim: m.Dim, packet: protocol.EncodeEntityEvent(m.ID, protocol.EntityEventLove), x: m.X, z: m.Z},
							pendingPacket{dim: partner.Dim, packet: protocol.EncodeEntityEvent(partner.ID, protocol.EntityEventLove), x: partner.X, z: partner.Z},
						)
					}
				}
			}
		}
		// 雪傀儡走过留下雪层（原版 SnowGolem.aiStep）：脚下格是空气而下方
		// 是可站立方块时记录一处雪迹，解锁后放置 layers=1 的雪。
		if m.Kind == mobSnowGolem {
			if trail, ok := s.snowTrailAt(mobWorld, m); ok {
				snowTrails = append(snowTrails, trail)
			}
		}
		// 成年鸡下蛋：原版 Chicken.aiStep 每 6000–12000 tick 在脚下生成鸡蛋。
		if m.Kind == mobChicken && !m.Baby {
			if m.EggTicks <= 0 {
				m.EggTicks = mobChickenEggMinTicks
			}
			m.EggTicks--
			if m.EggTicks <= 0 {
				m.EggTicks = mobChickenEggMinTicks + s.nextInt(mobChickenEggMaxTicks-mobChickenEggMinTicks+1)
				eggs = append(eggs, pendingEgg{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
			}
		}
		// 成年海龟在沙地上产卵（原版 Turtle 的 LayEggGoal 近似）：每
		// 6000–12000 tick 尝试在脚下放置一个 1–4 枚蛋的蛋块。原版会先
		// 回到出生沙滩并寻找空沙格；gmcs 无归巢/沙滩记忆，只检查脚下
		// 是否为沙子标签方块、目标格是否为空，并且每周期只尝试一次。
		if m.Kind == mobTurtle && !m.Baby {
			if m.EggTicks <= 0 {
				m.EggTicks = mobChickenEggMinTicks
			}
			m.EggTicks--
			if m.EggTicks <= 0 {
				m.EggTicks = mobChickenEggMinTicks + s.nextInt(mobChickenEggMaxTicks-mobChickenEggMinTicks+1)
				if lay, ok := s.turtleEggLayFor(mobWorld, m); ok {
					turtleEggLays = append(turtleEggLays, lay)
				}
			}
		}
		// 已驯服猫的礼物：累计到一个游戏日后，若主人在附近就在猫脚下
		// 生成 gameplay/cat_morning_gift 战利品。主人不在附近时计时停在
		// 上限等待（礼物不会掉落在地上等人），主人回来后立即送出。
		if m.Kind == mobCat && m.Tamed && !m.Baby {
			if m.CatGiftTicks < mobCatGiftIntervalTicks {
				m.CatGiftTicks++
			}
			if m.CatGiftTicks >= mobCatGiftIntervalTicks && catGiftReady(m, ownerPlayer) {
				m.CatGiftTicks = 0
				catGifts = append(catGifts, pendingCatGift{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
			}
		}
		if stats.stationary {
			// 固定结构实体（潜影贝等）不执行寻路/游荡；潜影贝仍会开壳射击。
			if m.Kind == mobShulker {
				// 失去支撑（附着方块被破坏）时周期性尝试传送到可站立位置。
				if s.tickShulkerTeleport(mobWorld, m) {
					appendMobMove(m, mobWorld, &moves, &insides, &heads)
				}
				if nearest != nil && nearestDistance <= 16 {
					px, py, pz, _, _ := nearest.playerPosition()
					if attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
						m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
						if m.ShootCooldown > 0 {
							m.ShootCooldown--
						}
						if m.ShootCooldown <= 0 {
							m.ShootCooldown = skeletonShootCooldown
							shulkerShots = append(shulkerShots, pendingShulkerShot{
								dim: m.Dim, x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
								target: nearest,
							})
						}
					}
				}
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			continue
		}
		// 铁傀儡主动寻找敌对生物（原版 IronGolem 的 ActiveTargetGoal：
		// 排除苦力怕/其他傀儡，且不需要先被激怒）；正在威胁村民的敌对生物
		// 优先（原版 DefendVillageTargetGoal，见 ironGolemTargetLocked）。
		if m.Kind == mobIronGolem {
			if target := s.ironGolemTargetLocked(m); target != nil {
				tx, ty, tz := target.X, target.Y, target.Z
				distance := math.Hypot(tx-m.X, tz-m.Z)
				if distance <= 2.2 && math.Abs(ty-m.Y) <= 2 {
					if m.AttackCooldown > 0 {
						m.AttackCooldown--
					}
					if m.AttackCooldown <= 0 && attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
						m.AttackCooldown = mobAttackCooldown
						m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
						var env mobEnvironment
						s.damageMobFrom(m, target, stats.damage, s.mobAttackDamageTypeID, &env)
						envs = append(envs, env)
					}
				} else {
					s.navigateMob(mobWorld, m, tx, ty, tz, stats.walkSpeed)
				}
				if m.HurtCooldown > 0 {
					m.HurtCooldown--
				}
				continue
			}
		}
		// 雪傀儡同样会向敌对生物投掷雪球；箭矢碰撞已支持生物目标，
		// 因此不需要额外投射物类型。
		if m.Kind == mobSnowGolem {
			if target := s.nearestHostileMobLocked(m); target != nil {
				tx, ty, tz := target.X, target.Y, target.Z
				distance := math.Hypot(tx-m.X, tz-m.Z)
				if distance >= 2 && distance <= 12 &&
					attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: tx, targetY: ty + 1.0, targetZ: tz, damage: 1,
							typeID: s.snowballTypeID, speed: 0.8, name: "a snowball", noDrop: true,
						})
					}
				} else if distance < 2 {
					s.moveMobAway(mobWorld, m, tx, tz, stats.walkSpeed)
				} else {
					s.navigateMob(mobWorld, m, tx, ty, tz, stats.walkSpeed)
				}
				if m.HurtCooldown > 0 {
					m.HurtCooldown--
				}
				continue
			}
		}
		// 驯服狼保护主人：主人最近被生物攻击时优先攻击该生物；否则
		// 攻击主人附近 10 格内的敌对生物（原版 OwnerHurtByTargetGoal +
		// DefendOwnerGoal 的简化）。狼仍不会主动攻击玩家。
		if m.Kind == mobWolf && m.Tamed && ownerPlayer != nil {
			if handled, moved := s.tickWolfDefense(mobWorld, m, ownerPlayer, stats, &envs); handled {
				if moved {
					appendMobMove(m, mobWorld, &moves, &insides, &heads)
				}
				if m.HurtCooldown > 0 {
					m.HurtCooldown--
				}
				continue
			}
		}
		// 僵尸疣猪兽攻击附近的活体生物（原版 Zoglin 的
		// NearestAttackableTargetGoal：除苦力怕与同类外的生物）；玩家目标
		// 仍走下面的通用近战分支，只在生物目标更近时才优先攻击生物。
		if m.Kind == mobZoglin {
			if prey := s.zoglinPreyLocked(m); prey != nil {
				preyDistance := math.Hypot(prey.X-m.X, prey.Z-m.Z)
				if nearest == nil || preyDistance <= nearestDistance {
					if handled, moved := s.tickZoglinPrey(mobWorld, m, prey, stats, &envs); handled {
						if moved {
							appendMobMove(m, mobWorld, &moves, &insides, &heads)
						}
						if m.HurtCooldown > 0 {
							m.HurtCooldown--
						}
						continue
					}
				}
			}
		}
		// Phase 1 opt-in Goal 挂接点：到这里为止的公共前置逻辑（反弃用、
		// 模拟距离、目标快照、环境/流体/气泡柱、NoAI 与生物专属前置行为）
		// 已经完成；Goal 生物在这里接管 AI，并跳过 legacy 目标选择/行为。
		if spec := mobAISpecs[m.Kind]; spec.tick != nil {
			ctx := s.resetAIContext(m, mobWorld, targets, stats)
			ctx.fluidMoved = fluidMoved
			ctx.q = aiQueues{
				attacks: attacks, arrows: arrows, potions: potions,
				summons: summons, fangs: fangs, priming: priming,
				explosions: explosions, moves: moves, heads: heads,
				insides: insides, envs: envs, removals: removals,
				doorBreakPackets: doorBreakPackets, zombieDoorBreaks: zombieDoorBreaks,
			}
			spec.tick(ctx)
			attacks, arrows, potions = ctx.q.attacks, ctx.q.arrows, ctx.q.potions
			summons, fangs, priming = ctx.q.summons, ctx.q.fangs, ctx.q.priming
			explosions = ctx.q.explosions
			moves, heads, insides = ctx.q.moves, ctx.q.heads, ctx.q.insides
			envs = ctx.q.envs
			removals = ctx.q.removals
			doorBreakPackets = ctx.q.doorBreakPackets
			zombieDoorBreaks = ctx.q.zombieDoorBreaks
			continue
		}
		// 蜘蛛在白天（非夜晚）且未被激怒时保持中立；夜间或受击后敌对。
		// 原版 Spider 还要求光照/亮度判定，这里用昼夜近似，洞穴蜘蛛不适用。
		if m.Kind == mobSpider && !m.Angry && !s.isNight() {
			nearest = nil
		}
		// 被动生物只游荡；猪灵未被激怒时保持中立；末影人未被激怒
		// （被注视/受击）时同样不索敌。
		neutral := mobNeutralUntilProvoked(m.Kind) && !m.Angry
		if m.Kind == mobPanda && pandaVariant(m) == pandaGeneAggressive {
			neutral = false // aggressive 变体的熊猫主动攻击玩家
		}
		if stats.passive || neutral {
			nearest = nil
		}
		if m.Kind == mobEnderman && !m.Angry {
			if nearest != nil && playerLooksAtMob(nearest, m) {
				m.Angry = true
			} else {
				nearest = nil
			}
		}
		// 主人被玩家攻击：驯服狼把该玩家设为当前目标，并进入激怒状态，
		// 避免后面的中性生物清除逻辑把目标清空。
		if ownerAttacker != nil && ownerAttackDist <= stats.followRange {
			nearest = ownerAttacker
			nearestDistance = ownerAttackDist
			m.Angry = true
		} else if ownerTarget != nil && ownerTargetDist <= stats.followRange {
			nearest = ownerTarget
			nearestDistance = ownerTargetDist
			m.Angry = true
		}
		if nearest != nil {
			m.TargetName = nearest.name
		} else {
			m.TargetName = ""
		}
		attemptedMove := false
		moved := false
		// 苦力怕躲避猫/豹猫（原版 Creeper 的 AvoidEntityGoal(Cat/Ocelot,
		// 6.0) 近似）：在攻击/引信逻辑之前接管本 tick，避免同一 tick 又
		// 朝玩家追击。已点燃的苦力怕由 helper 跳过，保留既有引信行为。
		if moved, handled := s.tickCreeperAvoidCats(mobWorld, m, stats); handled {
			if moved {
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			if m.AttackCooldown > 0 {
				m.AttackCooldown--
			}
			continue
		}
		// 已驯服且未坐下的宠物跟随主人（原版 FollowOwnerGoal 的简化版）。
		// 鹦鹉螺是 TamableAnimal 但原版没有 FollowOwnerGoal；驯服只用于
		// 打开背包/骑乘，因此不套用宠物跟随。
		if m.Tamed && !m.Sitting && ownerPlayer != nil && isTamableMob(m.Kind) &&
			m.Kind != mobZombieNautilus {
			ox, _, oz, _, _ := ownerPlayer.playerPosition()
			if distance := math.Hypot(ox-m.X, oz-m.Z); distance > 3 {
				attemptedMove = true
				moved = s.navigateMob(mobWorld, m, ox, m.Y, oz, stats.walkSpeed)
			}
		}
		// 未信任的豹猫躲避附近玩家（原版 Ocelot 的 AvoidEntityGoal 简化）；
		// 信任后的豹猫不再躲避，见 handleInteract 的喂食分支。
		if handled, moved := s.tickOcelotAvoid(mobWorld, m, targets, stats); handled {
			if moved {
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			if m.AttackCooldown > 0 {
				m.AttackCooldown--
			}
			continue
		}
		// 僵尸家族会主动攻击村民/傀儡（原版 Zombie 的 NearestAttackableTargetGoal）。
		if handled, moved := s.tickZombiePrey(mobWorld, m, stats, targets, &envs); handled {
			if moved {
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			continue
		}
		// 灾厄村民会主动攻击村民/流浪商人/铁傀儡（原版 Raider 的
		// NearestAttackableTargetGoal；袭击波次同样复用该路径）。
		if handled, moved := s.tickRaiderPrey(mobWorld, m, stats, targets, &envs); handled {
			if moved {
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			continue
		}
		// 成年猪灵狩猎疣猪兽（原版 PiglinAi 的 HUNTING 活动；猪灵蛮兵
		// 的目标集合不同，未纳入）。
		if handled, moved := s.tickPiglinHunt(mobWorld, m, stats, targets, &envs); handled {
			if moved {
				appendMobMove(m, mobWorld, &moves, &insides, &heads)
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			continue
		}
		if nearest != nil && nearestDistance <= stats.followRange {
			px, py, pz, _, _ := nearest.playerPosition()
			switch m.Kind {
			case mobDrowned:
				if !mobHoldsTrident(m) || s.tridentTypeID == 0 {
					// 无三叉戟：按普通近战处理。
					inAttack := nearestDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
					clear := inAttack && attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
					if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
						m.AttackCooldown = mobAttackWindupTicks
					}
					m.WasInRange = clear
					if clear && m.AttackCooldown <= 0 {
						m.AttackCooldown = mobAttackCooldown
						attacks = append(attacks, pendingAttack{
							mobID: m.ID, dim: m.Dim, player: nearest, damage: stats.damage,
							name: stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
						})
					} else if !clear {
						attemptedMove = true
						moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
					}
					break
				}
				fallthrough
			case mobSkeleton, mobStray, mobBogged, mobPillager, mobParched:
				minRange, maxRange := skeletonMinRange, skeletonMaxRange
				damageName, typeID, itemID := "", int32(0), int32(0)
				speed := 0.0
				cooldown := skeletonShootCooldown
				if m.Kind == mobDrowned {
					minRange, maxRange = 3.0, 10.0
					speed = 1.5
					damageName, typeID, itemID = "a trident", s.tridentTypeID, tridentItemID()
				}
				if m.Kind == mobParched {
					// Parched 继承 AbstractSkeleton 的 RangedBowAttackGoal
					// （攻击半径 15）；它没有骷髅分支的贴脸后退近似。
					minRange, maxRange = 0, 15.0
					cooldown = parchedShootCooldown(s.difficultyID())
				}
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				switch {
				case clear && nearestDistance >= minRange && nearestDistance <= maxRange:
					// 在射程内且视线通畅：站定射击（转向目标）。
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = cooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
							potionID: strayArrowPotion(m.Kind), poisonTicks: strayArrowPoisonTicks(m.Kind),
							weaknessTicks: parchedArrowWeaknessTicksFor(m.Kind),
							typeID:        typeID, itemID: itemID,
							speed: speed, name: damageName,
						})
					}
				case clear && nearestDistance < minRange:
					// 玩家贴脸：后退保持距离。
					attemptedMove = true
					moved = s.moveMobAway(mobWorld, m, px, pz, stats.walkSpeed)
				default:
					attemptedMove = true
					moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
				}
			case mobWitch:
				// 饮用期间移动速度为 0（原版 "Drinking speed penalty"，见
				// witchDrinkSpeedScale）：既不后退也不追击，但仍照常消耗远程
				// 攻击冷却（原版 performRangedAttack 在饮用时早退）。
				walkSpeed := stats.walkSpeed * witchDrinkSpeedScale(m)
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance >= 3 && nearestDistance <= 10 {
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						// 原版 daj.a(chl,float) 开头在 isDrinkingPotion() 为 true 时
						// 直接返回：自饮期间不投掷。原版 RangedAttackGoal 无论
						// performRangedAttack 是否早退都会重置 attackTime，因此这里的
						// 冷却也照常重置。
						if m.WitchDrinkTicks == 0 {
							targetHealth, _, _ := nearest.healthStatus()
							dx, dy, dz := px-m.X, py+1.0-(m.Y+mobEyeHeight), pz-m.Z
							distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
							if distance > 1e-3 {
								const speed = 0.5
								target := aiWitchAttackTarget{
									health: targetHealth, distance: nearestDistance,
									hasPoison:   nearest.hasEffect(registry.MobEffectPoison),
									hasSlowness: nearest.hasEffect(registry.MobEffectSlowness),
									hasWeakness: nearest.hasEffect(registry.MobEffectWeakness),
								}
								// 原版 nextFloat()<0.25 只在真正进入虚弱分支时消耗：
								// 距离<=3 排除缓慢分支，生命<8 或已中毒排除中毒分支。
								weaknessRoll := 100
								if target.distance <= 3 && !target.hasWeakness &&
									(target.health < 8 || target.hasPoison) {
									weaknessRoll = s.nextInt(100)
								}
								potions = append(potions, pendingPotion{
									dim: m.Dim, x: m.X + dx/distance, y: m.Y + mobEyeHeight, z: m.Z + dz/distance,
									vx: dx / distance * speed, vy: dy / distance * speed, vz: dz / distance * speed,
									potionID: aiWitchAttackPotion(target, weaknessRoll), itemID: splashPotionItemID(),
								})
							}
						}
					}
				} else if walkSpeed > 0 && clear && nearestDistance < 3 {
					attemptedMove = true
					moved = s.moveMobAway(mobWorld, m, px, pz, walkSpeed)
				} else if walkSpeed > 0 {
					attemptedMove = true
					moved = s.navigateMob(mobWorld, m, px, py, pz, walkSpeed)
				}
			case mobLlama:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance >= 2 && nearestDistance <= 12 {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
							typeID: s.llamaSpitTypeID, speed: 0.7, name: "a llama spit", noDrop: true,
						})
					}
					break
				}
				fallthrough
			case mobSnowGolem:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance >= 2 && nearestDistance <= 12 {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: 1,
							typeID: s.snowballTypeID, speed: 0.8, name: "a snowball", noDrop: true,
						})
					}
					break
				}
				fallthrough
			case mobWarden:
				// 监守者愤怒随近距离玩家增加；愤怒分档见 warden.go 的
				// wardenAngerLevelFor（39/79 分界）。只有 ANGRY（>= 80）才施加黑暗，
				// 射程外每 20 tick 衰减 1 点并夹在 [0, 150]。
				if nearestDistance <= 16 {
					m.WardenAnger = wardenSetAnger(m.WardenAnger + wardenAngerGainNearby)
					if wardenAngerLevelFor(m.WardenAnger) == wardenAngerAngry {
						if m.WardenDarknessCooldown > 0 {
							m.WardenDarknessCooldown--
						} else {
							m.WardenDarknessCooldown = 200
							if packet := nearest.applyEffect(registry.MobEffectDarkness, 200, 0, false); packet != nil {
								nearest.tryWrite(packet)
							}
						}
					}
				} else if m.WardenAnger > 0 && s.worldAge.Load()%wardenAngerDecayInterval == 0 {
					m.WardenAnger = wardenDecayAnger(m.WardenAnger)
				}
				// 声波：射程内蓄力 34 tick 后发射，发射后 100 tick 周期内不再发射
				// （见 warden.go 的常量注释）。倒计时只在射程内推进，射程外保留
				// 已累积的蓄力进度。原版 SonicBoom 是声波，不要求视线畅通，
				// 隔着方块也能命中；近战仍走下面的 default 分支做视线判定。
				if wardenSonicBoomInRange(nearestDistance, py-m.Y) {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = wardenSonicBoomCycleTicks
						sonicBooms = append(sonicBooms, pendingSonicBoom{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: px, y: py, z: pz,
							damage: wardenSonicBoomDamage, name: "a sonic boom",
							damageTypeID: wardenSonicBoomDamageTypeID(s.magicDamageTypeID),
							darkness:     true,
						})
					}
					break
				}
				fallthrough
			case mobPhantom, mobVex, mobBee:
				// 已失去螫针的蜜蜂不再攻击（蜇刺后约 1 秒内死亡）。
				inRange := nearestDistance <= 2.2 && math.Abs(py-m.Y) <= 2 &&
					!(m.Kind == mobBee && m.BeeStung)
				if inRange && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
					m.AttackCooldown = mobAttackWindupTicks
				}
				m.WasInRange = inRange
				if inRange && m.AttackCooldown <= 0 {
					m.AttackCooldown = mobAttackCooldown
					if m.Kind == mobBee {
						// 蜇刺后失去螫针，倒计时由 tickBeeStinger 推进。
						m.beeSting()
					}
					attacks = append(attacks, pendingAttack{
						mobID: m.ID, dim: m.Dim, player: nearest, damage: stats.damage,
						name: stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
					})
				} else if !inRange {
					attemptedMove = true
					if m.Kind == mobPhantom {
						moved = s.moveFlyingMobTowardWorld(mobWorld, m, px, py+1, pz, stats.walkSpeed)
					} else {
						moved = s.moveFlyingMobToward(m, px, py+1, pz, stats.walkSpeed)
					}
				}
			case mobGuardian, mobElderGuardian:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance <= 20 {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						beamDamage := float32(8)
						miningFatigue := true
						if m.Kind == mobGuardian {
							beamDamage = 4
							miningFatigue = false
						}
						sonicBooms = append(sonicBooms, pendingSonicBoom{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: px, y: py, z: pz, damage: beamDamage, name: "a guardian beam",
							damageTypeID: s.magicDamageTypeID, miningFatigue: miningFatigue,
						})
					}
					break
				}
				fallthrough
			case mobWither:
				if m.WitherBreakTicks <= 0 {
					s.witherBreakAround(mobWorld, m)
					m.WitherBreakTicks = 20
				} else {
					m.WitherBreakTicks--
				}
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				// 阶段 1/2 缩短凋灵头颅冷却（原版护甲阶段的狂暴化近似）。
				phase := witherPhase(m.Health)
				if phase >= 1 && !m.WitherSummoned {
					m.WitherSummoned = true
					for i := 0; i < 3; i++ {
						summons = append(summons, pendingSummon{
							dim: m.Dim, x: m.X + float64(i-1), y: m.Y, z: m.Z,
							kind: mobWitherSkeleton,
						})
					}
				}
				cooldown := skeletonShootCooldown
				if phase >= 1 {
					cooldown = 30
				}
				if phase >= 2 {
					cooldown = 20
				}
				if clear && nearestDistance >= 4 && nearestDistance <= 30 {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = cooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: 8,
							typeID: s.witherSkullTypeID, speed: 0.6, name: "a wither skull",
							noDrop: true, witherSkull: true,
						})
					}
					break
				}
				fallthrough
			case mobEvoker:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance >= 2 && nearestDistance <= 12 {
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						if s.evokerFangTypeID == 0 {
							// 注册表缺少尖牙实体时退回即时伤害。
							sonicBooms = append(sonicBooms, pendingSonicBoom{
								mobID: m.ID, dim: m.Dim, player: nearest,
								x: px, y: py, z: pz, damage: evokerFangDamage, name: "Evoker Fangs",
								damageTypeID: s.magicDamageTypeID,
							})
						} else {
							fangs = append(fangs, pendingEvokerFang{
								dim: m.Dim, x: m.X, y: m.Y, z: m.Z, target: nearest,
								ownerID: m.ID, ownerName: mobKinds[m.Kind].name,
							})
						}
					}
					if m.SummonCooldown > 0 {
						m.SummonCooldown--
					}
					if m.SummonCooldown <= 0 {
						// 10 秒召唤冷却（原版 Evoker 召唤间隔近似）。
						m.SummonCooldown = 200
						// 原版 16 格内已有 8 只及以上恼鬼时不施放召唤法术；gmcs 仍重置
						// 冷却，避免每 tick 扫描恼鬼表（近似）。
						if s.evokerCanSummonVexLocked(m) {
							for i := 0; i < evokerSummonVexCount; i++ {
								summons = append(summons, pendingSummon{dim: m.Dim, x: m.X, y: m.Y, z: m.Z, kind: mobVex})
							}
						}
					}
					break
				}
				// 视线受阻或超出召唤范围：寻路接近；唤魔者不进入旋风人分支，
				// 避免非旋风人生物发射风弹。
				attemptedMove = true
				moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
			case mobBreeze:
				// 风弹间隔与原版 Brain 记忆一致地每 tick 递减，与是否在射程内无关。
				if m.ShootCooldown > 0 {
					m.ShootCooldown--
				}
				// 玩家贴脸时旋风人先向上跳跃拉开距离；服务端用一次位置
				// 上移近似原版 Breeze 的跳跃，下一 tick 由重力/地面吸附回落。
				if nearestDistance < breezeShootMinRange && m.LeapCooldown <= 0 {
					m.LeapCooldown = 40
					dx, dz := m.X-px, m.Z-pz
					if distance := math.Hypot(dx, dz); distance > 1e-3 && mobWorld != nil {
						targetX := m.X + dx/distance*1.5
						targetZ := m.Z + dz/distance*1.5
						// 原版 Breeze 的 LongJump 会选择不会被方块阻挡的跳跃落点；
						// gmcs 不做完整落点搜索，只拒绝跳进实心方块（否则会穿模），
						// 被挡住时改为原地向上跳。
						if s.insideBorder(targetX, targetZ) &&
							!mobWorld.Collides(mobBox(targetX, m.Y+1.5, targetZ)) {
							m.X, m.Z = targetX, targetZ
						}
					}
					m.Y += 1.5
					m.Yaw = float32(math.Atan2(-(m.X-px), m.Z-pz) * 180 / math.Pi)
					moved = true
					break
				}
				if m.LeapCooldown > 0 {
					m.LeapCooldown--
				}
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				switch {
				case clear && nearestDistance <= breezeShootRange:
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = breezeShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
							typeID: s.breezeWindChargeTypeID, speed: breezeWindChargeSpeed,
							name: "a wind charge", noDrop: true, windCharge: true,
						})
					}
				case nearestDistance < breezeShootMinRange:
					attemptedMove = true
					moved = s.moveMobAway(mobWorld, m, px, pz, stats.walkSpeed)
				default:
					// 视线受阻或超出射程：滑行接近目标；旋风人不再复用烈焰人
					// 分支，避免发射小火球。
					attemptedMove = true
					moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
				}
			case mobBlaze:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				switch {
				case clear && nearestDistance >= 4 && nearestDistance <= 24:
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
							typeID: s.smallFireballTypeID, speed: 0.7, name: "a fireball",
							flame: true, noDrop: true,
						})
					}
				case clear && nearestDistance < 4:
					attemptedMove = true
					moved = s.moveMobAway(mobWorld, m, px, pz, stats.walkSpeed)
				default:
					attemptedMove = true
					moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
				}
			case mobGhast:
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				switch {
				case clear && nearestDistance >= 8 && nearestDistance <= 32:
					m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
					if m.ShootCooldown > 0 {
						m.ShootCooldown--
					}
					if m.ShootCooldown <= 0 {
						m.ShootCooldown = skeletonShootCooldown
						arrows = append(arrows, pendingArrow{
							mobID: m.ID, dim: m.Dim, player: nearest,
							x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
							targetX: px, targetY: py + 1.0, targetZ: pz, damage: stats.damage,
							typeID: s.largeFireballTypeID, speed: 0.4, name: "a fireball",
							flame: true, noDrop: true, explode: true,
						})
					}
				default:
					// 恶魂是飞行生物，不能使用地表寻路；用三维空气路径绕开方块。
					attemptedMove = true
					moved = s.moveFlyingMobTowardWorld(mobWorld, m, px, py+1, pz, stats.walkSpeed)
				}
			case mobCreeper:
				clear := nearestDistance <= creeperResetRange && math.Abs(py-m.Y) < 3 &&
					attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance <= creeperTriggerRange {
					if m.Fuse == 0 {
						priming = append(priming, pendingPriming{mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
					}
					m.Fuse++
					if m.Fuse >= creeperFuseTicks {
						// 引信结束：从表中移除并在锁外结算爆炸。
						delete(s.mobs, id)
						removals = append(removals, id)
						explosions = append(explosions, pendingExplosion{
							mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z,
							charged: m.Charged,
						})
					}
				} else {
					m.Fuse = 0
					attemptedMove = true
					moved = s.navigateMob(mobWorld, m, px, py, pz, stats.walkSpeed)
				}
			case mobRavager:
				// 劫掠兽在近距离（但够不着）发出咆哮：原版 Ravager#roar 对 4 格包围盒
				// 内所有非灾厄村民活体（玩家也算）造成 6 点伤害并击退。gmcs 以
				// 2.2–8 格近似该半径（见 ai_raider.go 的常量注释）。
				clear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if clear && nearestDistance > ravagerRoarMinRange && nearestDistance <= ravagerRoarRange {
					if m.RoarCooldown > 0 {
						m.RoarCooldown--
					}
					if m.RoarCooldown <= 0 {
						m.RoarCooldown = ravagerRoarCooldownTicks
						m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
						for _, target := range players {
							if target == nil || !target.canBeAttacked() || target.dimensionID() != m.Dim {
								continue
							}
							tx, ty, tz, _, _ := target.playerPosition()
							roarDistance := math.Hypot(tx-m.X, tz-m.Z)
							if roarDistance <= ravagerRoarMinRange || roarDistance > ravagerRoarRange ||
								math.Abs(ty-m.Y) > 4 {
								continue
							}
							attacks = append(attacks, pendingAttack{
								mobID: m.ID, dim: m.Dim, player: target, damage: ravagerRoarDamage,
								name: "Ravager", kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m, roar: true,
							})
						}
						// 同一道咆哮也伤害附近非灾厄村民的生物（灾厄村民与劫掠兽
						// 自身免疫）。这里在 entityMu 内结算，envs 解锁后广播/掉落。
						for _, other := range s.mobs {
							if other == m || !ravagerRoarAffectsMob(other) || other.Dim != m.Dim {
								continue
							}
							roarDistance := math.Hypot(other.X-m.X, other.Z-m.Z)
							if roarDistance <= ravagerRoarMinRange || roarDistance > ravagerRoarRange ||
								math.Abs(other.Y-m.Y) > 4 {
								continue
							}
							var env mobEnvironment
							if s.damageMobFrom(m, other, ravagerRoarDamage, s.mobAttackDamageTypeID, &env) {
								envs = append(envs, env)
							}
						}
					}
					break
				}
				fallthrough
			default:
				moveSpeed := stats.walkSpeed
				damage := stats.damage
				ramHit := false
				if m.Kind == mobGoat {
					// 山羊冲撞（Ram）：3–8 格外、视线畅通、站在可站立地面且
					// 不在水中时低头蓄力，蓄力结束后加速冲刺；冲刺命中按冲撞
					// 结算并进入冷却，冷却期间或已经贴身时走普通近战。
					ramClear := attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
					ram := goatRamStep(mobWorld, m, nearestDistance, py, ramClear)
					if ram.started {
						ageUps = append(ageUps, goatRamEvent(m, protocol.EntityEventGoatRamStart))
					} else if ram.stopped {
						ageUps = append(ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
					}
					if m.Ramming {
						if m.RamChargeTicks >= goatRamPrepareTicks {
							if m.RamChargeTicks == goatRamPrepareTicks {
								// 蓄力结束的一瞬：原版在此刻播放 prepare_ram。
								if packet, ok := goatRamSound(m, "minecraft:entity.goat.prepare_ram"); ok {
									ageUps = append(ageUps, packet)
								}
							}
							moveSpeed *= goatRamSpeedMultiplier
							damage *= goatRamDamageMultiplier
							ramHit = true
						} else {
							moveSpeed *= goatRamPrepareSpeedMultiplier
						}
					}
				}
				// 僵尸/蜘蛛：抬手近战。
				inAttack := nearestDistance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange
				clear := inAttack && attackPathClear(mobWorld, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
				if m.Ramming && m.RamChargeTicks < goatRamPrepareTicks {
					// 低头蓄力阶段不做普通近战（原版此时只有 PrepareRamTask，
					// 伤害只由蓄力结束后的 RamImpactTask 结算）。
					clear = false
				}
				if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
					// 刚进入攻击距离：先抬手 0.5 秒再出手。
					m.AttackCooldown = mobAttackWindupTicks
				}
				m.WasInRange = clear
				if clear && m.AttackCooldown <= 0 {
					m.AttackCooldown = mobAttackCooldown
					if m.Kind == mobCreaking {
						// CreakingAi 的 MeleeAttack 冷却为 ATTACK_INTERVAL=40。
						m.AttackCooldown = creakingAttackIntervalTicks
					}
					if ramHit {
						// 冲撞命中：广播结束低头动画、播放撞击音效并写入随机
						// 冷却，结束本次冲刺，避免每 tick 反复击退。
						m.RamCooldown = s.goatRamCooldownTicks()
						m.Ramming = false
						m.RamChargeTicks = 0
						ageUps = append(ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
						if packet, ok := goatRamSound(m, "minecraft:entity.goat.ram_impact"); ok {
							ageUps = append(ageUps, packet)
						}
					}
					attacks = append(attacks, pendingAttack{
						mobID: m.ID, dim: m.Dim, player: nearest, damage: damage, ram: ramHit,
						name: stats.name, kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
					})
				} else if !clear {
					attemptedMove = true
					// 僵尸破门（原版 BreakDoorGoal）：只在僵尸与目标之间夹着
					// 关闭木门且距离足够近时推进；村民开门路径不受影响。
					if zombieFamily(m.Kind) && nearestDistance <= 5 {
						if packets, broken := s.zombieDoorBreakStepLocked(mobWorld, m, px, pz); len(packets) > 0 || broken != nil {
							doorBreakPackets = append(doorBreakPackets, packets...)
							if broken != nil {
								zombieDoorBreaks = append(zombieDoorBreaks, *broken)
							}
						}
					}
					moved = s.navigateMob(mobWorld, m, px, py, pz, moveSpeed)
				}
			}
		} else {
			// 没有可攻击目标（或目标超出索敌范围）：结束山羊的冲刺/蓄力，
			// 冲撞冷却仍每 tick 独立倒数。
			doorBreakPackets = append(doorBreakPackets, s.resetZombieDoorBreakLocked(m)...)
			if m.Kind == mobGoat {
				if m.Ramming {
					ageUps = append(ageUps, goatRamEvent(m, protocol.EntityEventGoatRamEnd))
				}
				m.Ramming = false
				m.RamChargeTicks = 0
			}
			// 铜傀儡：空手时走向铜箱子取物（没有铜箱子时退回掉落物近似）；
			// 携带时走向最近的箱子/陷阱箱并排队投递。没有任务时交回普通
			// 被动生物游荡。
			copperHandled, copperMoved := false, false
			if m.Kind == mobCopperGolem {
				copperHandled, copperMoved = s.tickCopperGolem(mobWorld, m,
					&copperPickups, &copperSources, &copperDeliveries, &envs)
			}
			// 村民工作/休息日程：受击逃跑优先，其余时间走向工作站/床；
			// 没有可执行目标时交回下面的普通游荡。
			villagerScheduleHandled, villagerScheduleMoved := false, false
			if m.Kind == mobVillager && m.PanicTicks == 0 {
				villagerScheduleHandled, villagerScheduleMoved = s.tickVillagerSchedule(mobWorld, m, stats)
			}
			// 铁傀儡没有敌对目标时围绕首次 tick 的位置巡逻（原版
			// MoveThroughVillageGoal/RandomStrollGoal 的最小近似）。
			ironGolemPatrolHandled, ironGolemPatrolMoved := false, false
			if m.Kind == mobIronGolem {
				ironGolemPatrolHandled, ironGolemPatrolMoved = s.tickIronGolemPatrol(mobWorld, m, stats)
			}
			switch {
			case copperHandled:
				attemptedMove = true
				moved = copperMoved
			case villagerScheduleHandled:
				moved = villagerScheduleMoved
			case ironGolemPatrolHandled:
				moved = ironGolemPatrolMoved
			case m.Kind == mobSilverfish && s.nextRandom()%100 == 0 && s.silverfishCanHide(mobWorld, m):
				// 蠹虫空闲时钻进附近的 infested 方块（原版 MergeWithStoneGoal）。
				delete(s.mobs, id)
				removals = append(removals, id)
				continue
			case stats.flying:
				// 蝙蝠有独立的倒挂/唤醒状态；休息时保持身体朝向不动，
				// 位置与元数据由 tickBat 处理，清醒时保留原有的盘旋转向。
				if m.Kind == mobBat {
					var batPackets [][]byte
					if s.tickBat(m, mobWorld, nearestPlayerDistanceSq, &batPackets) {
						appendMobMove(m, mobWorld, &moves, &insides, &heads)
					}
					if len(batPackets) > 0 {
						envs = append(envs, mobEnvironment{
							dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z, packets: batPackets,
						})
					}
					if m.BatResting {
						break
					}
					// 清醒时保留原有的缓慢盘旋转向。
					m.Yaw += 2
					break
				}
				// 蜜蜂有独立的授粉/归巢目标；其他飞行生物无目标时缓慢盘旋。
				if m.Kind == mobBee && s.tickBee(mobWorld, m) {
					attemptedMove = true
					moved = true
					break
				}
				// Allay 有掉落物目标时向它飞行（位置经本函数末尾的移动同步
				// 广播给客户端）；没有目标时保持原来的缓慢盘旋，不与之打架。
				if m.Kind == mobAllay && s.tickAllayChase(m, &allayPickups, &allayEquipmentPackets) {
					moved = true
					break
				}
				m.Yaw += 2
			case stats.aquatic:
				// 水生生物：在水体内三维游动（受击后加速游动）。
				swimSpeed := stats.walkSpeed
				if m.PanicTicks > 0 {
					m.PanicTicks--
					swimSpeed *= mobPanicSpeed
				}
				attemptedMove = true
				moved = s.swimMob(mobWorld, m, swimSpeed)
			case m.Kind == mobSniffer && s.tickSniffer(mobWorld, m, &snifferDigs):
				// 嗅探/挖掘动画期间原地不动（原版 Sniffer 在这些状态停止移动）；
				// 返回 false 时交给下面的受击逃跑/游荡分支。
			case m.Kind == mobArmadillo && m.ArmadilloState != armadilloIdle:
				// 蜷缩/窥视/展开动画期间停止游荡与逃跑（原版状态机由
				// Armadillo AI 接管移动）；PanicTicks 仍递减，避免解除蜷缩后
				// 一直保留逃跑计时。
				if m.PanicTicks > 0 {
					m.PanicTicks--
				}
				m.WanderTicks = 0
			case m.Kind == mobFox && m.FoxSleeping:
				// 睡觉中的狐狸不游荡（原版 Fox 睡觉时停止移动），直到
				// tickFoxSleep 因受伤/玩家靠近/夜晚将其唤醒。
				m.WanderTicks = 0
			case stats.passive && m.PanicTicks > 0:
				// 受击逃跑（原版 PanicGoal）：受伤后 100 tick 内远离攻击者。
				m.PanicTicks--
				attemptedMove = true
				moved = s.fleeMob(mobWorld, m, stats.walkSpeed*mobPanicSpeed)
			default:
				if witchDrinkSpeedScale(m) == 0 {
					// 女巫自饮期间移动速度为 0（见 witchDrinkSpeedScale）：
					// 不游荡，也不累积“被挡住”的侧移计时。
					m.WanderTicks = 0
					break
				}
				if m.Sitting || (m.Kind == mobRabbit && m.PandaHopVelocity != 0) ||
					(m.Kind == mobPanda &&
						(m.PandaFlags&(pandaFlagSitting|pandaFlagOnBack) != 0 || m.PandaHopVelocity != 0)) {
					// 坐下/仰卧时停止游荡/跟随；熊猫喷嚏跳跃与兔子跳跃期间也
					// 不驱动 AI 水平移动，避免与垂直位置同步互相覆盖。
					m.WanderTicks = 0
					break
				}
				// 幼年个体跟随 8 格内的同类成年个体（原版 FollowParentGoal）。
				if m.Baby {
					if parent := s.findParentLocked(m); parent != nil {
						if distance := math.Hypot(parent.X-m.X, parent.Z-m.Z); distance > 3 {
							attemptedMove = true
							moved = s.navigateMob(mobWorld, m, parent.X, parent.Y, parent.Z, stats.walkSpeed)
							break
						}
					}
				}
				m.WanderTicks--
				if m.WanderTicks <= 0 {
					m.WanderTicks = 40 + int(s.nextRandom()%80)
					angle := float64(s.nextRandom()%6283185) / 1000000
					m.WanderX = m.X + math.Cos(angle)*6
					m.WanderZ = m.Z + math.Sin(angle)*6
				}
				attemptedMove = true
				wanderSpeed := mobWanderSpeed
				if m.Kind == mobStrider && m.StriderCold {
					// 普通被动游荡使用 mobWanderSpeed 而不是 stats.walkSpeed；
					// 寒冷状态同样要降低这个分支的速度。
					wanderSpeed *= striderColdSpeedMultiplier
				}
				moved = s.navigateMob(mobWorld, m, m.WanderX, m.Y, m.WanderZ, wanderSpeed)
			}
		}

		// 末影人传送：箭矢/投掷物在 tickMobs 之外结算伤害，因此在这里
		// 根据生命值下降与伤害来源触发传送（见 tickEndermanTeleport）。
		// 放在 AI 之后，保证本帧的位置同步包含传送落点。
		if env, teleported := s.tickEndermanTeleport(m); teleported {
			envs = append(envs, env)
			moved = true
		}
		// 末影人拾取方块（原版 EnderManPickUpBlockGoal）：与传送一样放在
		// AI 之后，空手且 mobGriefing 开启时按 1/20 概率尝试。
		if env, picked := s.tickEndermanCarry(mobWorld, m, &endermanCarryChanges); picked {
			envs = append(envs, env)
		}
		// 末影人放置携带方块（原版 EnderManLeaveBlockGoal）：与世界变更一样
		// 在锁内排队，解锁后广播方块更新与振动。
		if place, placed := s.tickEndermanLeaveBlockLocked(mobWorld, m, players); placed {
			endermanBlockPlaces = append(endermanBlockPlaces, place)
		}
		// 兔子跳跃：着地且本 tick 在移动时按概率起跳，空中按弹道推进高度。
		// 与熊猫共用垂直跳跃字段与物理（见 mob_ai.go 的 tickRabbitHop）。
		if m.Kind == mobRabbit && s.tickRabbitHop(m, moved) {
			moved = true
		}
		if moved || fluidMoved {
			m.StuckTicks = 0
		} else if attemptedMove && !stats.aquatic {
			// 被挡住：积累一段时间后随机侧移一步（简单避障，无寻路）。
			m.StuckTicks++
			if m.StuckTicks >= mobStuckTicks {
				m.StuckTicks = 0
				moved = s.trySideStep(mobWorld, m)
			}
		}

		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		// 看向玩家（原版 Monster 的 LookAtPlayerGoal）：只在未移动时转动身体，
		// 避免与行走朝向互相覆盖（原版由 LookControl 与 tickHeadTurn 细分，
		// gmcs 用同一角度近似）。
		rotated := false
		if !moved && !fluidMoved && !(m.Kind == mobBat && m.BatResting) {
			rotated = s.tickMobLook(m, nearestPlayer, playerDistance)
		}
		if moved || fluidMoved {
			moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			insides = append(insides, insideCheck{dim: m.Dim, box: mobBox(m.X, m.Y, m.Z), w: mobWorld})
			if absAngleDelta(m.Yaw, m.HeadYaw) >= mobHeadYawThreshold {
				m.HeadYaw = m.Yaw
				heads = append(heads, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			}
		} else if rotated {
			moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			if absAngleDelta(m.Yaw, m.HeadYaw) >= mobHeadYawThreshold {
				m.HeadYaw = m.Yaw
				heads = append(heads, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			}
		}
	}
	s.entityMu.Unlock()

	// 传送门：锁外解析目标维度（可能建门/广播方块更新）并移动实体；
	// 旧维度观察者的跟踪记录与实体一并清理。
	for _, travel := range portalMoves {
		s.applyEntityNetherPortalTravel(travel)
	}

	// 铜傀儡取物/投递：在实体锁外获取 containerTransferMu/容器锁，避免与
	// “打开窗口 → 读取方块实体”的锁顺序相反。取物失败/空箱子不消耗物品，
	// 投递失败/已满时保留携带物品。
	for _, source := range copperSources {
		s.takeCopperFromChest(source)
	}
	for _, delivery := range copperDeliveries {
		s.deliverCopperHeld(delivery)
	}
	// Allay 到期投递：先在锁外尝试玩家物品栏（锁内只排队），再把未放下的
	// 剩余物品生成到安全落点。
	for _, give := range allayGives {
		s.deliverAllayGive(give)
	}
	for _, drop := range allayDrops {
		s.spawnItem(drop.dim, drop.stack, drop.x, drop.y, drop.z, 0, 0.15, 0, itemPickupDelayPlayer)
	}
	// Allay 拾取的掉落物已在锁内从 s.items 删除：先广播拾取动画（引用尚未
	// 移除的物品实体），再把实体 ID 并入下面的 Destroy 广播。
	for _, pickup := range allayPickups {
		s.writeToNearbyPlayers(protocol.EncodeCollect(pickup.itemID, pickup.allayID, pickup.count), pickup.dim, pickup.x, pickup.z, nil)
		if pickup.removed {
			removals = append(removals, pickup.itemID)
		} else if !pickup.remaining.IsEmpty() {
			// 部分拾取：掉落物实体仍在，同步减少后的 Item 元数据。
			s.writeToNearbyPlayers(protocol.EncodeEntityMetadataItem(
				pickup.itemID, pickup.remaining.AppendSlot(nil)), pickup.dim, pickup.x, pickup.z, nil)
		}
	}
	// 铜傀儡拾取一件物品：先广播 Collect 动画（引用尚未销毁的物品实体），
	// 只把真正清空的掉落物并入 Destroy 广播；整堆剩余部分已通过元数据更新。
	for _, pickup := range copperPickups {
		s.writeToNearbyPlayers(protocol.EncodeCollect(pickup.itemID, pickup.mobID, pickup.count), pickup.dim, pickup.x, pickup.z, nil)
		if pickup.removed {
			removals = append(removals, pickup.itemID)
		}
	}
	// 猪灵以物易物：先同步被消耗的金锭实体（整堆消失用 Destroy，剩余堆叠用
	// 元数据），再生成战利品掉落物。
	for _, barter := range piglinBarters {
		s.broadcastToNearby(barter.packet.dim, barter.packet.packet, barter.packet.x, barter.packet.z, players)
		s.spawnItem(barter.dim, barter.stack, barter.x, barter.y+0.5, barter.z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	for _, scute := range turtleScutes {
		if stack, err := item.FromName("minecraft:turtle_scute", 1); err == nil {
			s.spawnItem(scute.dim, stack, scute.x, scute.y+0.5, scute.z, 0, 0.2, 0, itemPickupDelayPlayer)
		}
	}
	for _, eat := range sheepGrassEats {
		w := s.worldFor(eat.dim)
		if w == nil {
			continue
		}
		dirt, ok := registry.BlockStateIDs["minecraft:dirt"]
		if ok && w.SetBlock(eat.x, eat.y, eat.z, dirt) {
			s.broadcastBlockUpdate(eat.dim, eat.x, eat.y, eat.z, int32(dirt))
		}
	}
	for _, drop := range froglightDrops {
		w := s.worldFor(drop.dim)
		if w == nil || !w.SetBlock(drop.x, drop.y, drop.z, drop.state) {
			continue
		}
		s.broadcastBlockUpdate(drop.dim, drop.x, drop.y, drop.z, int32(drop.state))
	}
	for _, target := range pufferPoisonTargets {
		if target == nil || target.isDead() {
			continue
		}
		if packet := target.applyEffect(registry.MobEffectPoison, 60, 0, false); packet != nil {
			target.tryWrite(packet)
		}
	}
	// 海豚的恩惠：范围内水中的玩家在离开范围/上岸后不再刷新，效果自然
	// 到期（参见 dolphin.go 的 dolphinGraceTicks）。
	for _, target := range dolphinGraceTargets {
		if target == nil || target.isDead() {
			continue
		}
		if packet := target.applyEffect(registry.MobEffectDolphinsGrace, dolphinGraceTicks, 0, false); packet != nil {
			target.tryWrite(packet)
		}
	}
	// 鹦鹉螺骑手：ambient=true（与 AbstractNautilus.applyEffects 的
	// new MobEffectInstance(..., true, true, true) 一致）。
	for _, target := range nautilusRiderTargets {
		if target == nil || target.isDead() {
			continue
		}
		if packet := target.applyEffect(registry.MobEffectBreathOfTheNautilus,
			nautilusRiderEffectDurationTicks, 0, true); packet != nil {
			target.tryWrite(packet)
		}
	}
	// 袭击队长击杀奖励：不祥之兆 I，120000 tick（原版 Raid 队长机制；
	// ambient=false 与不祥旗帜/命令施加的不祥之兆保持一致）。
	for _, player := range raidCaptainKills {
		if packet := player.applyEffect(registry.MobEffectBadOmen, raidCaptainBadOmenTicks, 0, false); packet != nil {
			player.tryWrite(packet)
		}
	}

	// Wither 血条按维度同步（死亡/移除后自动 remove）。
	s.syncBossBars(players)

	for _, dismount := range riderDismounts {
		dismount.player.setPlayerPosition(dismount.x, dismount.y+0.7, dismount.z, dismount.yaw, 0)
		dismount.player.resetMovementState()
		dismount.player.resyncPosition()
		packet := protocol.EncodeSetPassengers(dismount.id, nil)
		s.broadcastToNearby(dismount.dim, packet, dismount.x, dismount.z, players)
	}

	// 骆驼冲刺的 DASH 状态与冲刺/就绪音效（锁外广播，避免持锁写网络）。
	for _, event := range camelPackets {
		s.broadcastToNearby(event.dim, event.packet, event.x, event.z, players)
	}
	for _, link := range traderLlamaLinks {
		s.broadcastToNearby(link.dim, link.packet, link.x, link.z, players)
	}
	for _, rider := range camelRiders {
		rider.player.setPlayerPosition(rider.x, rider.y, rider.z, rider.yaw, rider.pitch)
		// 骑手实体也随座位同步给其他观测者；骑手自己的客户端已按座位预测。
		s.writeToNearbyPlayers(
			protocol.EncodeEntityPositionSync(rider.player.entityID, rider.x, rider.y, rider.z, 0, 0, 0, rider.yaw, rider.pitch, true),
			rider.dim, rider.x, rider.z, rider.player)
	}

	// 池缓冲构造移动包：同一缓冲顺序复用，广播是同步写，完成即归还。
	buf := packetBufferPool.Get().(*[]byte)
	for _, move := range moves {
		packet := protocol.AppendEntityPositionSync((*buf)[:0],
			move.id, move.x, move.y, move.z, 0, 0, 0, move.yaw, move.pitch, true)
		*buf = packet
		s.broadcastToNearby(move.dim, packet, move.x, move.z, players)
	}
	for _, head := range heads {
		packet := protocol.AppendEntityHeadRotation((*buf)[:0], head.id, head.yaw)
		*buf = packet
		s.broadcastToNearby(head.dim, packet, head.x, head.z, players)
	}
	packetBufferPool.Put(buf)
	for _, dig := range snifferDigs {
		s.spawnMobLootItem(dig.dim, dig.x, dig.y, dig.z, dig.item, 1)
	}
	for _, trail := range snowTrails {
		s.placeSnowTrail(trail)
	}
	for _, lay := range turtleEggLays {
		s.applyTurtleEggLay(lay)
	}
	// 蠹虫唤醒同伴：按 mobGriefing 移除 infested 方块并生成蠹虫，或还原宿主方块。
	for _, wake := range silverfishWakes {
		s.applySilverfishWake(wake)
	}
	for _, gift := range catGifts {
		s.spawnMobLootItem(gift.dim, gift.x, gift.y, gift.z, s.catGiftItem(), 1)
	}
	for _, drop := range pandaDrops {
		s.spawnMobLootItem(drop.dim, drop.x, drop.y, drop.z, "minecraft:slime_ball", 1)
	}
	for _, drop := range equipmentDrops {
		for _, stack := range drop.equipment {
			if stack.IsEmpty() {
				continue
			}
			vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			s.spawnItem(drop.dim, stack, drop.x, drop.y+0.5, drop.z, vx, 0.2, vz, itemPickupDelayPlayer)
		}
	}
	for _, ref := range closedEntityContainers {
		s.closeEntityContainer(ref.dim, ref.id)
	}
	for _, change := range endermanCarryChanges {
		// 末影人拾取等同于原版 Level.destroyBlock(pos, false)：方块更新 +
		// 2001 破坏粒子/音效，并发出 block_destroy 振动。
		s.broadcastBlockUpdate(change.dim, change.x, change.y, change.z, int32(world.AirBlock))
		s.broadcastWorldEvent(change.dim, [3]int{change.x, change.y, change.z}, worldEventBlockBreak, int32(change.previous))
		s.emitVibration(change.dim, float64(change.x)+0.5, float64(change.y)+0.5, float64(change.z)+0.5, vibrationBlockDestroy)
	}
	for _, place := range endermanBlockPlaces {
		s.applyEndermanBlockPlace(place)
	}
	for _, drop := range endermanCarriedDrops {
		if s.rules.doMobLoot.Load() {
			s.dropEndermanCarriedBlock(drop)
		}
	}
	for _, drop := range storageDrops {
		for _, stack := range drop.stacks {
			vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			s.spawnItem(drop.dim, stack, drop.x, drop.y+0.5, drop.z, vx, 0.2, vz, itemPickupDelayPlayer)
		}
	}
	for _, split := range splits {
		for i := 0; i < 2+int(s.nextRandom()%3); i++ {
			s.addMobSized(split.dim, split.kind, split.x, split.y, split.z, split.size/2)
		}
	}
	if len(removals) > 0 {
		s.broadcastPacket(protocol.EncodeEntityDestroy(removals))
	}
	// 治愈完成的僵尸村民在移除包之后生成村民：客户端先销毁旧实体，再收到
	// 村民的 Add Entity，与原版转化（旧实体移除 + 新实体生成）一致。
	for _, cure := range cures {
		s.finishZombieVillagerCure(cure)
	}
	// 村庄铁傀儡生成：addMobSpawn 会重新获取 entityMu，必须在锁外调用。
	for _, spawn := range villageGolemSpawns {
		s.addMobSpawn(spawn.dim, mobIronGolem, spawn.x, spawn.y, spawn.z, 0, false)
	}
	// 疣猪兽转化：旧实体的移除包已经广播，这里先广播转化音效
	// （原版 entity.hoglin.converted_to_zombified，HOSTILE 分类），再在原位置
	// 生成僵尸疣猪兽，客户端看到的行为与原版转化（音效 + 旧实体移除 +
	// 新实体生成）一致。僵尸疣猪兽不是疣猪兽，不会再次进入转化计时。
	for _, conversion := range hoglinConversions {
		if sound, ok := registry.StaticEntryID("minecraft:sound_event", hoglinConversionSound); ok {
			s.broadcastToNearby(conversion.dim,
				protocol.EncodeSoundEffect(sound, protocol.SoundCategoryHostile,
					conversion.x, conversion.y, conversion.z, 1, 1, 0),
				conversion.x, conversion.z, players)
		}
		s.addMob(conversion.dim, mobZoglin, conversion.x, conversion.y, conversion.z)
	}
	// 蝌蚪成长：旧实体的 Destroy 包已在上方广播，这里在原位置生成青蛙。
	for _, growth := range tadpoleGrowths {
		s.applyTadpoleGrowth(growth)
	}
	// 铜傀儡氧化雕像：旧实体已在 removals 广播中移除，这里在锁外写方块、
	// 广播方块更新与 become_statue 音效。
	for _, statue := range copperStatues {
		s.applyCopperGolemStatue(statue)
	}
	// 移动过的生物通知压力板（原版 Entity.checkInsideBlocks 在移动后调用）。
	for _, inside := range insides {
		s.entityInsideBlocks(inside.w, inside.dim, inside.box)
	}
	// 踩踏海龟蛋（原版 TurtleEggBlock.stepOn）：生物脚下是蛋块时按概率破坏。
	// 必须在实体锁外结算：破坏会生成掉落物实体（spawnItem 需要 entityMu）。
	for _, move := range moves {
		s.tryTrampleTurtleEgg(move.dim, s.worldFor(move.dim), move.x, move.y, move.z, 0)
	}
	for _, prime := range priming {
		s.broadcastPacket(protocol.EncodeEntitySoundEffect(s.soundCreeperPrime, protocol.SoundCategoryHostile, prime.mobID, 1, 1, 0))
	}
	for _, attack := range attacks {
		s.performMobAttack(attack)
	}
	for _, arrow := range arrows {
		s.fireArrow(arrow)
	}
	for _, shot := range shulkerShots {
		s.spawnShulkerBullet(shot)
	}
	for _, summon := range summons {
		s.addMob(summon.dim, summon.kind, summon.x, summon.y, summon.z)
	}
	for _, fang := range fangs {
		s.spawnEvokerFangPattern(fang)
	}
	for _, boom := range sonicBooms {
		position := [3]float64{boom.x, boom.y + 1, boom.z}
		s.damagePlayer(boom.player, boom.damage, boom.name, boom.mobID, boom.damageTypeID, &position)
		if boom.darkness {
			if packet := boom.player.applyEffect(registry.MobEffectDarkness, 10*20, 0, false); packet != nil {
				boom.player.tryWrite(packet)
			}
		}
		if boom.miningFatigue {
			if packet := boom.player.applyEffect(registry.MobEffectMiningFatigue, 300*20, 0, false); packet != nil {
				boom.player.tryWrite(packet)
			}
		}
		if boom.levitation {
			if packet := boom.player.applyEffect(registry.MobEffectLevitation, 10*20, 0, false); packet != nil {
				boom.player.tryWrite(packet)
			}
		}
	}
	for _, potion := range potions {
		s.spawnPotionProjectile(potion.dim, potion.x, potion.y, potion.z,
			potion.vx, potion.vy, potion.vz, potion.potionID, potion.itemID, 0, false)
	}
	for _, explosion := range explosions {
		radius, power := creeperExplosionStats(explosion.charged)
		s.explode(explosion.dim, explosion.x, explosion.y, explosion.z, radius, power, "Creeper", explosion.charged)
	}
	for _, birth := range births {
		child := s.addMob(birth.dim, birth.kind, birth.x, birth.y, birth.z)
		if child == nil {
			continue
		}
		// 繁殖产物必为幼年（覆盖 addMob 的 5% 随机判定）。
		s.entityMu.Lock()
		bornBaby := !child.Baby
		if bornBaby {
			child.Baby = true
			child.AgeTicks = mobBabyGrowTicks
		}
		x, z, dim := child.X, child.Z, child.Dim
		s.entityMu.Unlock()
		if bornBaby {
			packet := protocol.EncodeEntityMetadataBool(child.ID, mobBabyMetadataIndex(child.Kind), true)
			s.broadcastToNearby(dim, packet, x, z, players)
		}
		s.spawnXPOrbs(birth.dim, birth.x, birth.y+0.5, birth.z, 1+int32(s.nextInt(7)))
	}
	for _, birth := range pandaBirths {
		// addPandaOffspringMob 直接以幼年形态生成，基因在 Add Entity
		// 元数据包发出前已确定，不会出现随机基因的中间态。
		if child := s.addPandaOffspringMob(birth.dim, birth.x, birth.y, birth.z, birth.main, birth.hidden); child != nil {
			s.spawnXPOrbs(birth.dim, birth.x, birth.y+0.5, birth.z, 1+int32(s.nextInt(7)))
		}
	}
	for _, egg := range eggs {
		stack, err := item.FromName("minecraft:egg", 1)
		if err == nil {
			s.spawnItem(egg.dim, stack, egg.x, egg.y+0.3, egg.z, 0, 0.05, 0, mobDropPickupDelay)
		}
	}
	for _, packet := range ageUps {
		s.broadcastToNearby(packet.dim, packet.packet, packet.x, packet.z, players)
	}
	for _, packet := range doorBreakPackets {
		s.broadcastToNearby(packet.dim, packet.packet, packet.x, packet.z, players)
	}
	for _, broken := range zombieDoorBreaks {
		s.applyZombieDoorBreak(broken)
	}
	for _, dance := range dancePackets {
		s.broadcastToNearby(dance.dim, dance.packet, dance.x, dance.z, players)
	}
	for _, equipment := range allayEquipmentPackets {
		s.broadcastToNearby(equipment.dim, equipment.packet, equipment.x, equipment.z, players)
	}
	for _, env := range envs {
		for _, packet := range env.packets {
			s.broadcastToNearby(env.dim, packet, env.x, env.z, players)
		}
		if env.drop {
			s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
	}
}

// broadcastToNearby 把数据包发送给指定维度内 (x, z) 半径
// mobMoveBroadcastRange 内的玩家（平方距离比较，省去开方）。
// 压缩帧惰性构造：范围内有多名玩家时才编码一次并共享同一份只读字节；
// 无目标时不产生任何压缩与分配（无玩家场景的 tick 常见路径）。
func (s *Server) broadcastToNearby(dim world.Dimension, packet []byte, x, z float64, players []*session) {
	const limitSquared = mobMoveBroadcastRange * mobMoveBroadcastRange
	var frame []byte
	for _, player := range players {
		if player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if dx*dx+dz*dz > limitSquared {
			continue
		}
		if frame == nil {
			var err error
			frame, err = protocol.CompressPacketFrame(packet, compressionThreshold)
			if err != nil {
				slog.Error("构造广播帧失败", "error", err)
				return
			}
		}
		if err := player.writeFrameCoalesced(frame); err != nil {
			_ = player.conn.Close()
		}
	}
}

// performMobAttack 让生物攻击玩家：先广播挥手动画，再结算伤害，
// 使玩家能看到攻击动作而不是“凭空掉血”。位置取攻击判定时的快照，
// 不在锁外修改生物状态（避免与读循环的攻击处理并发）。
func (s *Server) performMobAttack(attack pendingAttack) {
	if !attack.roar {
		// 咆哮没有近战挥击动画（原版 Ravager 的咆哮由 roarTick 驱动）。
		s.broadcastToNearby(attack.dim, protocol.EncodeAnimate(attack.mobID, 0), attack.x, attack.z, s.playerSnapshot())
	}
	position := [3]float64{attack.x, attack.y + 1, attack.z}
	damage := attack.damage
	if attack.source != nil && !attack.roar {
		// 咆哮伤害是固定的 6 点（原版直接 hurt(mobAttack, 6.0F)），
		// 不参与力量/虚弱修正。
		damage = mobAttackDamage(attack.source, damage)
	}
	if attack.kind == mobBee {
		// 蜇刺固定造成 1 点伤害（见 beeStingDamage）。
		damage = beeStingDamage
	}
	s.damagePlayer(attack.player, damage, attack.name, attack.mobID, s.mobAttackDamageTypeID, &position)
	if effect, ok := mobAttackEffectFor(attack.kind, s.difficultyID()); ok {
		if packet := attack.player.applyEffect(effect.id, effect.duration, effect.amplifier, false); packet != nil {
			attack.player.tryWrite(packet)
		}
	}
	if attack.f23ZNautilusCharge {
		// 原版 ChargeAttack.dealKnockBack 用攻击者速度与移动速度计算
		// 击退；这里按同等水平强度 1.1、垂直 0.4 同步给玩家。
		px, _, pz, _, _ := attack.player.playerPosition()
		dx, dz := px-attack.x, pz-attack.z
		if distance := math.Hypot(dx, dz); distance > 1e-3 {
			attack.player.tryWrite(protocol.EncodeEntityVelocity(attack.player.entityID,
				dx/distance*f23ZNautilusKnockback, f23ZNautilusKnockbackRise,
				dz/distance*f23ZNautilusKnockback))
		}
	}
	if attack.roar {
		// 原版 Ravager.roar 的击退：push(dx/d²*4, 0.2, dz/d²*4)，
		// d² = max(dx²+dz², 0.001)，因此近处目标被推得更远。
		px, _, pz, _, _ := attack.player.playerPosition()
		dx, dz := px-attack.x, pz-attack.z
		d2 := math.Max(dx*dx+dz*dz, 0.001)
		attack.player.tryWrite(protocol.EncodeEntityVelocity(attack.player.entityID,
			dx/d2*ravagerRoarKnockback, ravagerRoarKnockbackRise, dz/d2*ravagerRoarKnockback))
	} else if attack.kind == mobHoglin || attack.kind == mobRavager || attack.kind == mobIronGolem || attack.kind == mobGoat {
		px, _, pz, _, _ := attack.player.playerPosition()
		dx, dz := px-attack.x, pz-attack.z
		if distance := math.Hypot(dx, dz); distance > 1e-3 {
			randomHorizontal := float64(s.nextInt(101)) / 100
			randomVertical := float64(s.nextInt(101)) / 100
			horizontal, vertical := hoglinKnockback(randomHorizontal, randomVertical)
			if attack.ram {
				// 山羊冲撞把目标推得比普通近战（以及疣猪兽/劫掠兽）明显更远。
				horizontal, vertical = goatRamKnockback(randomHorizontal, randomVertical)
			}
			attack.player.tryWrite(protocol.EncodeEntityVelocity(attack.player.entityID,
				dx/distance*horizontal, vertical, dz/distance*horizontal))
		}
	}
}

// absAngleDelta 返回两个角度（度）之间的最小差值（0–180）。
func absAngleDelta(a, b float32) float32 {
	difference := math.Mod(float64(a-b), 360)
	if difference < 0 {
		difference += 360
	}
	if difference > 180 {
		difference = 360 - difference
	}
	return float32(difference)
}

// findParentLocked 在已持有 entityMu 时寻找 8 格内最近的同类成年个体，
// 供幼年个体 FollowParentGoal 使用。
func (s *Server) findParentLocked(m *mob) *mob {
	var best *mob
	bestDistance := 8.0
	for _, candidate := range s.mobs {
		if candidate == m || candidate.Dead || candidate.Kind != m.Kind ||
			candidate.Dim != m.Dim || candidate.Baby {
			continue
		}
		distance := math.Hypot(candidate.X-m.X, candidate.Z-m.Z)
		if distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// findBreedPartnerLocked 在已持有 entityMu 时寻找最近的同类求偶个体
// （原版 Animal.canMate：同类、均处于求偶状态、非幼年，距离不超过 8 格）。
func (s *Server) findBreedPartnerLocked(m *mob) *mob {
	var best *mob
	bestDistance := 8.0
	for _, candidate := range s.mobs {
		if candidate == m || candidate.Dead || candidate.Kind != m.Kind ||
			candidate.Dim != m.Dim || candidate.Baby || candidate.LoveTicks <= 0 {
			continue
		}
		distance := math.Hypot(candidate.X-m.X, candidate.Z-m.Z)
		if distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// moveMobToward 让生物朝目标水平移动一步；路径被水或高低差挡住时返回 false。
// 会同步更新朝向。调用方必须持有 entityMu。
func (s *Server) moveMobToward(w *world.World, m *mob, targetX, targetZ, speed float64) bool {
	speed *= mobMovementMultiplier(m)
	dx, dz := targetX-m.X, targetZ-m.Z
	distance := math.Hypot(dx, dz)
	if distance < 0.05 {
		return false
	}
	stepX := dx / distance * speed
	stepZ := dz / distance * speed
	if stepX == 0 && stepZ == 0 {
		return false
	}
	move := func(offsetX, offsetZ float64) bool {
		if offsetX == 0 && offsetZ == 0 {
			return false
		}
		if !s.tryMoveMob(w, m, m.X+offsetX, m.Z+offsetZ) {
			return false
		}
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		return true
	}
	if move(stepX, stepZ) {
		return true
	}
	// 被挡住时尝试沿单轴滑动。
	return move(stepX, 0) || move(0, stepZ)
}

// ---------------------------------------------------------------------------
// 雪傀儡：南瓜结构生成与雪迹
// ---------------------------------------------------------------------------

const (
	// snowGolemBodyBlocks 是雪傀儡结构里头部下方的雪块层数：原版
	// CarvedPumpkinBlock 要求雕刻南瓜正下方竖直堆叠两块雪块。
	snowGolemBodyBlocks = 2
	// snowGolemBodyBlock 是雪傀儡身体的方块名。
	snowGolemBodyBlock = "minecraft:snow_block"
)

// snowGolemHeadNames 是能拼成雪傀儡的头部方块：原版 CarvedPumpkinBlock 及其
// 子类 jack_o_lantern 放置时都会尝试生成傀儡。
var snowGolemHeadNames = map[string]bool{
	"minecraft:carved_pumpkin": true,
	"minecraft:jack_o_lantern": true,
}

// isSnowBlockState 报告方块状态是否为雪块（雪傀儡身体）。
func isSnowBlockState(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	return ok && name == snowGolemBodyBlock
}

// trySpawnSnowGolemOnPumpkin 复刻原版 CarvedPumpkinBlock.onPlace → trySpawnGolem：
// 头部方块（雕刻南瓜或南瓜灯）正下方是竖直堆叠的两个雪块时，清空这三个方块并在
// 最下方雪块的位置生成一只雪傀儡（自带南瓜头）。其他摆放方式——普通南瓜、雪块
// 数量不足、雪块之间夹了别的方块——都不生成实体，方块保持原样。
//
// 原版生成后不设置朝向，这里同样保持默认朝向 0。原版剪雪傀儡会掉落雕刻南瓜，
// 本仓库暂无该交互，故不涉及。调用点只有玩家放置方块（handleUseItemOn）；
// /setblock 与发射器放置路径尚未接线，因此也不会触发。
func (s *Server) trySpawnSnowGolemOnPumpkin(w *world.World, dim world.Dimension, x, y, z int, headState uint16) bool {
	headName, ok := s.blockNameOf(headState)
	if !ok || !snowGolemHeadNames[headName] {
		return false
	}
	feetY := y - snowGolemBodyBlocks
	if _, ok := world.SectionIndex(feetY); !ok {
		return false
	}
	if !isSnowBlockState(w.BlockAtNoLoad(x, y-1, z)) || !isSnowBlockState(w.BlockAtNoLoad(x, feetY, z)) {
		return false
	}
	// 生物未注册（addMob 会返回 nil）时不要吞掉玩家的方块。
	if _, ok := s.mobTypeIDs[mobSnowGolem]; !ok {
		return false
	}
	// 原版按 setBlock(..., 2) 依次清空头部、上层雪块、下层雪块。
	for bodyY := y; bodyY >= feetY; bodyY-- {
		if !w.SetBlock(x, bodyY, z, world.AirBlock) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, bodyY, z, int32(world.AirBlock))
	}
	return s.addMob(dim, mobSnowGolem, float64(x)+0.5, float64(feetY), float64(z)+0.5) != nil
}

// snowTrailAt 返回雪傀儡这一 tick 应留下雪迹的位置（脚下那一格的方块坐标）。
//
// 原版 SnowGolem.aiStep 在自己的脚下格是空气、且 SnowLayerBlock.canSurvive 成立
// 时放置一层雪。gmcs 用整格方块模型近似 canSurvive：下方格必须是可站立的实心
// 方块，而且不能已经是一层雪——雪傀儡踩在已有雪层上时原版脚下格不是空气、同样
// 不会放置；这条同时避免 gmcs 把雪层当整格地面时把雪迹叠成雪柱（叠加会让生物
// 逐层升高）。
func (s *Server) snowTrailAt(w *world.World, m *mob) (pendingSnowTrail, bool) {
	var trail pendingSnowTrail
	if w == nil {
		return trail, false
	}
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if _, ok := world.SectionIndex(y); !ok {
		return trail, false
	}
	if !s.isAirState(w.BlockAtNoLoad(x, y, z)) {
		return trail, false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if below == world.AirBlock || isWaterState(below) || isLavaState(below) {
		return trail, false
	}
	if _, snowLayer := snowLayerCount(below); snowLayer {
		return trail, false
	}
	return pendingSnowTrail{dim: m.Dim, x: x, y: y, z: z}, true
}

// placeSnowTrail 在记录的位置放置一层雪并广播（entityMu 解锁后调用：方块写入与
// 方块更新广播不能在实体锁内进行）。重新读取世界，维度已不存在时跳过。
func (s *Server) placeSnowTrail(trail pendingSnowTrail) {
	w := s.worldFor(trail.dim)
	if w == nil {
		return
	}
	state, ok := snowLayerState(1)
	if !ok || !w.SetBlock(trail.x, trail.y, trail.z, state) {
		return
	}
	s.broadcastBlockUpdate(trail.dim, trail.x, trail.y, trail.z, int32(state))
}

// 1.21.11 Nautilus 的陆地窒息参数（反编译 cwo.java / cwn.java 核对）：
// NAUTILUS_TOTAL_AIR_SUPPLY = 300，离水后每 tick 递减，降到 -20 时清零并
// 受到 2 点溺水伤害；Breath of the Nautilus 每次施加 60 tick、每 40 tick
// 刷新一次。
const (
	nautilusLandAirMax               = 300
	nautilusLandAirDamageThreshold   = -20
	nautilusLandDrownDamage          = 2
	nautilusRiderEffectDurationTicks = 60
	nautilusRiderEffectRefreshTicks  = 40
)

// tickNautilusLandAir 对应 1.21.11 Nautilus.handleAirSupply：鹦鹉螺在水里
// 重置氧气，离开水体后才会耗尽氧气并周期性受到溺水伤害，即“搁浅/陆地窒息”。
// 普通水生生物由 tickMobAir 直接跳过，因此鹦鹉螺单独走这条路径。
//
// 调用方必须持有 entityMu；伤害与死亡掉落沿 damageMob 的既有路径排队。
func (s *Server) tickNautilusLandAir(w *world.World, m *mob, env *mobEnvironment) {
	if m == nil || m.Dead {
		return
	}
	if s.waterBodyAt(w, m.X, m.Y, m.Z) {
		m.AirTicks = nautilusLandAirMax
		m.DrownCooldown = 0
		return
	}
	if m.AirTicks > nautilusLandAirDamageThreshold {
		m.AirTicks--
	}
	if m.AirTicks > nautilusLandAirDamageThreshold {
		return
	}
	m.AirTicks = 0
	s.damageMob(m, nautilusLandDrownDamage, s.drownDamageTypeID, env)
}

// tickNautilusRiderEffect 返回本 tick 需要获得 Breath of the Nautilus 的骑手。
// 原版 AbstractNautilus.applyEffects 在每 tick 检查首个乘客：效果缺失或
// 玩家 tickCount % 40 == 0 时施加 60 tick、amplifier 0、ambient/visible/
// showIcon 全为 true 的效果。gmcs 用独立倒计时复刻同样的 40 tick 刷新节奏。
// 调用方必须持有 entityMu；实际 applyEffect/tryWrite 在解锁后执行。
func (s *Server) tickNautilusRiderEffect(m *mob) *session {
	if m == nil || m.Kind != mobNautilus || m.Dead || m.Passenger == nil {
		return nil
	}
	if m.NautilusRiderEffectTicks > 0 {
		m.NautilusRiderEffectTicks--
	}
	if m.NautilusRiderEffectTicks > 0 &&
		m.Passenger.hasEffect(registry.MobEffectBreathOfTheNautilus) {
		return nil
	}
	m.NautilusRiderEffectTicks = nautilusRiderEffectRefreshTicks
	return m.Passenger
}

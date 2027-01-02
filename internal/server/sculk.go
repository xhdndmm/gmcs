//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sort"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 幽匿（sculk）振动系统：sculk_sensor / calibrated_sculk_sensor 监听振动并
// 输出红石，sculk_shrieker 监听传感器发出的尖啸、累计警告等级并在第 4 级
// 召唤监守者。
//
// 原版依据（本仓库可核对的部分）：
//   - minecraft:game_event 标签 shrieker_can_listen 只含 shriek，说明尖啸者
//     只听传感器发出的 SHRIEK 事件，而不是直接听玩家的 step 振动；
//   - 同一标签集里的 vibrations 不含 shriek，说明传感器不会把尖啸当成新的
//     振动再转发（否则会自激）。
//
// 因此本文件实现的可达链路是：
//
//	玩家 step 振动 → sculk_sensor 激活（红石强度按距离 1–15）→ 传感器发出 SHRIEK
//	→ sculk_shrieker 累计警告等级 → 第 4 级且 can_summon=true 时生成监守者
//
// 已知近似（未与原版逐项对拍，见 docs/TODO.md）：
//   - 振动频率表取自 1.21.11 server.jar 反编译的 VibrationSystem
//     （VIBRATION_FREQUENCY_FOR_EVENT，见 vibrationFrequencies），覆盖全部
//     GameEvent；gmcs 目前会在玩家 step/swim/离开水、放置/破坏方块、投射物
//     命中、物品拾取与物品使用时发出振动；flap 等其余来源尚无调用点；
//   - calibrated_sculk_sensor 的校准输入已按原版
//     CalibratedSculkSensorBlockEntity.VibrationListener 建模：facing 侧红石
//     输入非 0 时只接收频率等于输入的振动，输入为 0 时接收全部频率；
//   - 传感器给比较器的频率只保留到它回到 inactive 为止（此时运行时表项被丢弃，
//     比较器读回 0）；原版把频率存在方块实体里是否长期保留未对拍；
//   - 传感器/尖啸者的方块状态（sculk_sensor_phase、shrieking）已通过
//     setSculkSensorPhase / setSculkShriekerShrieking 写回世界并广播方块更新；
//   - 遮挡判定沿振动路径按固定步长采样 #occludes_vibration_signals 方块，
//     没有按原版 VibrationSystem 的精确射线规则；
//   - 尖啸警告等级按服务器单份计数（原版按玩家/警告管理器分别计数）；
//   - 第 3 级警告施加的 Darkness 只按半径筛选玩家（原版精确筛选范围未核对），
//     持续时间 260 tick 取自公开资料（见 sculkShriekerDarknessTicks）；
//   - 监守者直接生成在尖啸者方块上方，没有钻出地表的动画状态。

const (
	sculkSensorBlockName           = "minecraft:sculk_sensor"
	calibratedSculkSensorBlockName = "minecraft:calibrated_sculk_sensor"
	sculkShriekerBlockName         = "minecraft:sculk_shrieker"
	sculkCatalystBlockName         = "minecraft:sculk_catalyst"
	sculkBlockName                 = "minecraft:sculk"
	sculkVeinBlockName             = "minecraft:sculk_vein"
	creakingHeartBlockName         = "minecraft:creaking_heart"

	// 幽匿催化剂（1.21.11 SculkSpreader.createLevelSpreader）：
	// new SculkSpreader(false, #sculk_replaceable, 10, 4, 10, 5)，参数依次为
	// growthSpawnCost / noGrowthRadius / chargeDecayRate / additionalDecayRate。
	// 监听半径 8（SculkCatalystBlockEntity.CatalystListener#getListenerRadius），
	// 单个方块最多 1000 charge、最多 32 个 cursor（本源仅产生一个）。
	sculkCatalystBloomRadius           = 8.0
	sculkCatalystMaxCharge             = 1000
	sculkCatalystGrowthSpawnCost       = 10
	sculkCatalystNoGrowthRadius        = 4.0
	sculkCatalystChargeDecayRate       = 10
	sculkCatalystAdditionalDecayRate   = 5
	sculkCatalystShriekerPlacementRate = 11
	// SculkBlock.canPlaceGrowth 在 cursor 周围 9×3×9 内统计传感器/尖啸者，
	// 数量超过 2 时不再生长。
	sculkCatalystMaxGrowthNeighbours = 2
	// 每次死亡同步模拟的 cursor 步数与方块写入上限：防止一次异常死亡
	// 在 tick 内做无界工作（本源不把 cursor 持久化到方块实体）。
	sculkBloomMaxSteps  = 512
	sculkBloomMaxWrites = 512
	// sculkCatalystBloomTicks 对应原版 SculkCatalystBlockEntity.PULSE_TICKS = 8。
	sculkCatalystBloomTicks = 8

	// 监听半径（原版：sculk_sensor 8 格、calibrated_sculk_sensor 16 格、
	// sculk_shrieker 8 格）。
	sculkSensorListenerRadius           = 8
	calibratedSculkSensorListenerRadius = 16
	sculkShriekerListenerRadius         = 8
	sculkMaxListenerRadius              = calibratedSculkSensorListenerRadius

	// 传感器相位计时（原版 SculkSensorBlock 的 ACTIVE_TICKS=30、
	// COOLDOWN_TICKS=10：激活 30 tick 后进入 10 tick 冷却，冷却期间不再响应）。
	sculkSensorActiveTicks   = 30
	sculkSensorCooldownTicks = 10
	// 尖啸者的尖啸持续 90 tick，期间忽略新的尖啸。
	sculkShriekerShriekingTicks = 90
	// 警告等级上限：达到该等级时召唤监守者并把等级清零。
	sculkShriekerMaxWarningLevel = 4
	// 施加 Darkness 的警告等级：原版第 3 次尖啸（警告等级 3）时对附近玩家
	// 施加 Darkness，第 4 级才召唤监守者。
	sculkShriekerDarknessWarningLevel = 3
	// Darkness 持续时间（tick）。原版公开资料给出 260 tick（13 秒），本仓库
	// 没有与官方源码逐项核对，按该值实现；重复触发只刷新时长。
	sculkShriekerDarknessTicks = 260
	// Darkness 作用半径（格）。原版对“尖啸者附近的玩家”施加该效果，精确
	// 筛选半径未在本仓库核对，这里取 40 格的球形近似。
	sculkShriekerDarknessRadius = 40
	// 警告等级在连续这么多 tick 没有新的尖啸后下降 1 级。
	sculkWarningIdleDecayTicks = 12000
	// 传感器激活期间向红石网络发射的强度上限。原版 getSignal 输出 1–15（按振动
	// 源到传感器的距离衰减），上限即 sculkSensorSignalStrength（见
	// sculkSensorSignalStrengthFor）。
	sculkSensorSignalStrength = 15

	// 振动频率（原版 GameEvent 的 frequency，范围 1–15）：sculk_sensor 给比较器
	// 的模拟输出、calibrated_sculk_sensor 的频率过滤读这个值；向红石网络发射的
	// 强度按距离衰减到 1–15（sculkSensorSignalStrengthFor），两者是不同通道，
	// 频率不随距离改变。
	//
	// 频率档位来自 1.21.11 server.jar 反编译的 VibrationSystem
	// （VIBRATION_FREQUENCY_FOR_EVENT，见 vibrationFrequencies）。多个 GameEvent
	// 共用一档；常量按档位命名，括号内是该档的 GameEvent。
	//
	// 1：step / swim / flap
	vibrationFrequencyStep = 1
	// 2：projectile_land / hit_ground / splash
	vibrationFrequencyProjectile = 2
	// 3：item_interact_finish / projectile_shoot / instrument_play
	vibrationFrequencyItemInteract = 3
	// 4：entity_action / elytra_glide / unequip
	vibrationFrequencyEntityAction = 4
	// 5：entity_dismount / equip
	vibrationFrequencyEntityDismount = 5
	// 6：entity_interact / shear / entity_mount
	vibrationFrequencyEntityInteract = 6
	// 7：entity_damage
	vibrationFrequencyEntityDamage = 7
	// 8：drink / eat
	vibrationFrequencyDrink = 8
	// 9：container_close / block_close / block_deactivate / block_detach
	vibrationFrequencyContainerClose = 9
	// 10：container_open / block_open / block_activate / block_attach /
	// prime_fuse / note_block_play
	vibrationFrequencyContainerOpen = 10
	// 11：block_change
	vibrationFrequencyBlockChange = 11
	// 12：block_destroy / fluid_pickup
	vibrationFrequencyBlockDestroy = 12
	// 13：block_place / fluid_place
	vibrationFrequencyBlockPlace = 13
	// 14：entity_place / lightning_strike / teleport
	vibrationFrequencyEntityPlace = 14
	// 15：entity_die / explode
	vibrationFrequencyEntityDie = 15

	// sculkStepVibrationDistance 是玩家累计水平位移达到该距离时发出一次
	// step 振动（近似原版按 Entity.walkDist 节拍发出 GameEvent.STEP）。
	sculkStepVibrationDistance = 1.0
	// sculkSwimVibrationDistance 是玩家游泳时累计水平位移的节拍。原版
	// LivingEntity 的 SWIM 事件触发间隔未在仓库内对拍，这里沿用 step 的
	// 1.0 格节拍。
	sculkSwimVibrationDistance = 1.0
	// sculkOcclusionSampleStep 是遮挡判定沿振动路径的采样步长（方块）。
	sculkOcclusionSampleStep = 0.5
)

// vibrationKind 是振动来源，取值为原版 GameEvent 的注册名（1.21.11
// GameEvent 注册表，server.jar 反编译 etk）。只有 gmcs 已经会发出的来源才
// 定义为常量；其余已验证的名称仍可通过 vibrationFrequencies 查询频率。
type vibrationKind string

const (
	// vibrationStep 是玩家步行发出的振动（原版 GameEvent.STEP）。
	vibrationStep vibrationKind = "step"
	// vibrationBlockPlace 是玩家放置方块发出的振动（原版 GameEvent.BLOCK_PLACE）。
	vibrationBlockPlace vibrationKind = "block_place"
	// vibrationBlockDestroy 是玩家破坏方块发出的振动（原版 GameEvent.BLOCK_DESTROY）。
	vibrationBlockDestroy vibrationKind = "block_destroy"
	// vibrationSwim 是玩家在水中的游泳振动（原版 GameEvent.SWIM）。
	vibrationSwim vibrationKind = "swim"
	// vibrationSplash 是玩家离开水面时的溅水振动（原版 GameEvent.SPLASH）。
	vibrationSplash vibrationKind = "splash"
	// vibrationProjectileLand 是投射物命中方块/实体的落地振动
	// （原版 Projectile.onHit 的 GameEvent.PROJECTILE_LAND）。
	vibrationProjectileLand vibrationKind = "projectile_land"
	// vibrationEntityInteract 是物品拾取等实体交互振动
	// （原版 ItemEntity.playerTouch 的 GameEvent.ENTITY_INTERACT）。
	vibrationEntityInteract vibrationKind = "entity_interact"
	// vibrationItemInteractFinish 是玩家完成一次物品使用的振动
	// （原版 GameEvent.ITEM_INTERACT_FINISH）。
	vibrationItemInteractFinish vibrationKind = "item_interact_finish"
	// vibrationShriek 是传感器响应振动后发出的尖啸事件（原版 GameEvent.SHRIEK）。
	vibrationShriek vibrationKind = "shriek"
	// vibrationEat / vibrationDrink 是玩家完成进食/饮用时的振动
	// （原版 GameEvent.EAT / DRINK，共用频率 8）。
	vibrationEat   vibrationKind = "eat"
	vibrationDrink vibrationKind = "drink"
	// 其余原版 1.21.11 GameEvent 振动来源常量（共 40 种常规振动事件）。
	vibrationBlockActivate   vibrationKind = "block_activate"
	vibrationBlockAttach     vibrationKind = "block_attach"
	vibrationBlockChange     vibrationKind = "block_change"
	vibrationBlockClose      vibrationKind = "block_close"
	vibrationBlockDeactivate vibrationKind = "block_deactivate"
	vibrationBlockDetach     vibrationKind = "block_detach"
	vibrationBlockOpen       vibrationKind = "block_open"
	vibrationContainerClose  vibrationKind = "container_close"
	vibrationContainerOpen   vibrationKind = "container_open"
	vibrationElytraGlide     vibrationKind = "elytra_glide"
	vibrationEntityAction    vibrationKind = "entity_action"
	vibrationEntityDamage    vibrationKind = "entity_damage"
	vibrationEntityDie       vibrationKind = "entity_die"
	vibrationEntityDismount  vibrationKind = "entity_dismount"
	vibrationEntityMount     vibrationKind = "entity_mount"
	vibrationEntityPlace     vibrationKind = "entity_place"
	vibrationEquip           vibrationKind = "equip"
	vibrationExplode         vibrationKind = "explode"
	vibrationFlap            vibrationKind = "flap"
	vibrationFluidPickup     vibrationKind = "fluid_pickup"
	vibrationFluidPlace      vibrationKind = "fluid_place"
	vibrationHitGround       vibrationKind = "hit_ground"
	vibrationInstrumentPlay  vibrationKind = "instrument_play"
	vibrationLightningStrike vibrationKind = "lightning_strike"
	vibrationNoteBlockPlay   vibrationKind = "note_block_play"
	vibrationPrimeFuse       vibrationKind = "prime_fuse"
	vibrationProjectileShoot vibrationKind = "projectile_shoot"
	vibrationShear           vibrationKind = "shear"
	vibrationTeleport        vibrationKind = "teleport"
	vibrationUnequip         vibrationKind = "unequip"
)

// allSculkGameEvents 列出全部 40 种原版可产生振动频率的 GameEvent（不含 resonate_1..15）。
var allSculkGameEvents = []vibrationKind{
	vibrationBlockActivate, vibrationBlockAttach, vibrationBlockChange, vibrationBlockClose,
	vibrationBlockDeactivate, vibrationBlockDestroy, vibrationBlockDetach, vibrationBlockOpen,
	vibrationBlockPlace, vibrationContainerClose, vibrationContainerOpen, vibrationDrink,
	vibrationEat, vibrationElytraGlide, vibrationEntityAction, vibrationEntityDamage,
	vibrationEntityDie, vibrationEntityDismount, vibrationEntityInteract, vibrationEntityMount,
	vibrationEntityPlace, vibrationEquip, vibrationExplode, vibrationFlap,
	vibrationFluidPickup, vibrationFluidPlace, vibrationHitGround, vibrationInstrumentPlay,
	vibrationItemInteractFinish, vibrationLightningStrike, vibrationNoteBlockPlay, vibrationPrimeFuse,
	vibrationProjectileLand, vibrationProjectileShoot, vibrationShear, vibrationSplash,
	vibrationStep, vibrationSwim, vibrationTeleport, vibrationUnequip,
}

type sculkPlayerWarningState struct {
	level     int
	idleTicks int
}

// sculkBlockKind 是本文件需要按状态区间识别的方块类别。
type sculkBlockKind uint8

const (
	sculkBlockNone sculkBlockKind = iota
	sculkBlockSensor
	sculkBlockCalibratedSensor
	sculkBlockShrieker
	sculkBlockCreakingHeart
	sculkBlockCatalyst
	sculkBlockSculk
	sculkBlockVein
)

// sculkSensorPhase 是幽匿传感器的运行时相位。
type sculkSensorPhase uint8

const (
	sculkSensorInactive sculkSensorPhase = iota
	sculkSensorActive
	sculkSensorCooldown
)

// sculkSensorState 是一个传感器的运行时相位、剩余 tick 与最近一次被接收
// 振动的频率（比较器模拟输出，0 表示还没有接收到振动），以及本次振动的
// 振动源到传感器中心的距离与传感器监听半径（红石强度按距离衰减）。
type sculkSensorState struct {
	phase     sculkSensorPhase
	ticks     int
	frequency int
	distance  float64
	radius    int
}

// sculkBlockRange 是一个方块的全部连续状态 ID 区间。
type sculkBlockRange struct {
	kind       sculkBlockKind
	name       string
	start, end uint16
}

// sculkBlockRanges 是 sculk 系列方块（含鸣骇者心脏）的状态区间。
//
// 这些方块不在 registry.BlockPropertyStates 中（生成器只收录需要按属性查询的
// 方块），因此按 block_state_names_generated.go 的连续区间做 O(1) 识别。
// 区间在启用前自校验：区间内每个状态都必须属于同名方块；任一区间不满足时
// 整张表 fail-closed（禁用所有 sculk 行为，而不是退化成猜错的状态）。
var sculkBlockRanges = sync.OnceValue(func() []sculkBlockRange {
	names := []struct {
		kind sculkBlockKind
		name string
	}{
		{sculkBlockSensor, sculkSensorBlockName},
		{sculkBlockCalibratedSensor, calibratedSculkSensorBlockName},
		{sculkBlockShrieker, sculkShriekerBlockName},
		{sculkBlockCreakingHeart, creakingHeartBlockName},
		{sculkBlockCatalyst, sculkCatalystBlockName},
		{sculkBlockSculk, sculkBlockName},
		{sculkBlockVein, sculkVeinBlockName},
	}
	ranges := make([]sculkBlockRange, 0, len(names))
	for _, entry := range names {
		defaultState, ok := registry.BlockStateIDs[entry.name]
		if !ok {
			return nil
		}
		blockRange, ok := registry.BlockStateRangeOf(defaultState)
		if !ok || blockRange.End < blockRange.Start {
			return nil
		}
		for state := blockRange.Start; ; state++ {
			if name, ok := registry.BlockNameByState(state); !ok || name != entry.name {
				return nil
			}
			if state == blockRange.End {
				break
			}
		}
		ranges = append(ranges, sculkBlockRange{
			kind: entry.kind, name: entry.name, start: blockRange.Start, end: blockRange.End,
		})
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].start < ranges[j].start })
	return ranges
})

type r1506SculkLookup struct {
	minStart uint16
	maxEnd   uint16
	kinds    []sculkBlockKind
	ranges   [8]sculkBlockRange
	hasRange [8]bool
}

var r1506SculkLookupTable = sync.OnceValue(func() *r1506SculkLookup {
	ranges := sculkBlockRanges()
	if len(ranges) == 0 {
		return nil
	}
	minStart := ranges[0].start
	maxEnd := ranges[len(ranges)-1].end
	kinds := make([]sculkBlockKind, int(maxEnd-minStart)+1)
	lut := &r1506SculkLookup{
		minStart: minStart,
		maxEnd:   maxEnd,
		kinds:    kinds,
	}
	for _, r := range ranges {
		if int(r.kind) < len(lut.ranges) {
			lut.ranges[r.kind] = r
			lut.hasRange[r.kind] = true
		}
		for st := int(r.start); st <= int(r.end); st++ {
			kinds[st-int(minStart)] = r.kind
		}
	}
	return lut
})

// sculkBlockKindOf 返回方块状态所属的 sculk 类别；非 sculk 方块返回 sculkBlockNone。
// 区间表自校验失败时恒返回 sculkBlockNone。
func sculkBlockKindOf(state uint16) sculkBlockKind {
	if state == world.AirBlock {
		return sculkBlockNone
	}
	lut := r1506SculkLookupTable()
	if lut == nil || state < lut.minStart || state > lut.maxEnd {
		return sculkBlockNone
	}
	return lut.kinds[state-lut.minStart]
}

func isSculkBlockState(state uint16) bool {
	return sculkBlockKindOf(state) != sculkBlockNone
}

type r2107SculkIDsData struct {
	sculkID               uint16
	hasSculk              bool
	catalystFalseID       uint16
	hasCatalystFalse      bool
	catalystTrueID        uint16
	hasCatalystTrue       bool
	waterStart            uint16
	waterEnd              uint16
	hasWaterRange         bool
	waterSourceID         uint16
	hasWaterSource        bool
	soundShriekID         int32
	hasSoundShriek        bool
	soundWardenEmergeID   int32
	hasSoundWardenEmerge  bool
	soundCatalystBloomID  int32
	hasSoundCatalystBloom bool
	soundSculkSpreadID    int32
	hasSoundSculkSpread   bool
}

var r2107SculkIDs = sync.OnceValue(func() r2107SculkIDsData {
	var c r2107SculkIDsData
	c.sculkID, c.hasSculk = registry.BlockStateIDs[sculkBlockName]
	if base, ok := registry.BlockStateIDs[sculkCatalystBlockName]; ok {
		c.catalystFalseID = base
		c.hasCatalystFalse = true
		if base > 0 {
			if name, ok := registry.BlockNameByState(base - 1); ok && name == sculkCatalystBlockName {
				c.catalystTrueID = base - 1
				c.hasCatalystTrue = true
			}
		}
	}
	if waterID, ok := registry.BlockStateIDs[waterBlockName]; ok {
		c.waterSourceID = waterID
		c.hasWaterSource = true
		if r, ok := registry.BlockStateRangeOf(waterID); ok && r.Name == waterBlockName {
			c.waterStart = r.Start
			c.waterEnd = r.End
			c.hasWaterRange = true
		}
	}
	c.soundShriekID, c.hasSoundShriek = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sculk_shrieker.shriek")
	c.soundWardenEmergeID, c.hasSoundWardenEmerge = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.warden.emerge")
	c.soundCatalystBloomID, c.hasSoundCatalystBloom = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sculk_catalyst.bloom")
	c.soundSculkSpreadID, c.hasSoundSculkSpread = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sculk.spread")
	return c
})

func r2107IsSculkWaterState(state uint16) bool {
	c := r2107SculkIDs()
	if !c.hasWaterRange {
		return sculkBlockNameOf(state) == "minecraft:water"
	}
	return state >= c.waterStart && state <= c.waterEnd
}

// sculkSensorStateWithPhase 返回保留 power/waterlogged、只改 phase 的传感器
// 状态（reports/blocks.json：power 外层、phase 中层、waterlogged 内层）。
func sculkSensorStateWithPhase(state uint16, phase sculkSensorPhase) (uint16, bool) {
	lut := r1506SculkLookupTable()
	if lut == nil || state < lut.minStart || state > lut.maxEnd {
		return 0, false
	}
	kind := lut.kinds[state-lut.minStart]
	if kind != sculkBlockSensor && kind != sculkBlockCalibratedSensor {
		return 0, false
	}
	r := lut.ranges[kind]
	// Calibrated sensor has facing outer (4) × power (16) × phase (3) ×
	// waterlogged (2) = 384 states; normal sensor has power (16) × phase (3) ×
	// waterlogged (2) = 96. We only need preserve the low 6-bit power/phase/wl
	// suffix; the offset within the range gives it directly.
	offset := int(state - r.start)
	suffix := offset % 96
	power := suffix / 6
	waterlogged := suffix%2 == 0
	next := r.start + uint16((offset/96)*96+power*6+int(phase)*2)
	if !waterlogged {
		next++
	}
	if next < r.start || next > r.end {
		return 0, false
	}
	return next, true
}

// sculkSensorPhaseOf 返回传感器状态中的 phase。
func sculkSensorPhaseOf(state uint16) (sculkSensorPhase, bool) {
	lut := r1506SculkLookupTable()
	if lut == nil || state < lut.minStart || state > lut.maxEnd {
		return sculkSensorInactive, false
	}
	kind := lut.kinds[state-lut.minStart]
	if kind != sculkBlockSensor && kind != sculkBlockCalibratedSensor {
		return sculkSensorInactive, false
	}
	r := lut.ranges[kind]
	offset := int(state-r.start) % 96
	phase := offset % 6 / 2
	return sculkSensorPhase(phase), true
}

// calibratedSculkSensorFacings 是 calibrated_sculk_sensor 的 facing 取值顺序。
// 原版该属性是 EnumProperty（eox.T，谓词 Direction.Plane.HORIZONTAL），
// 取值按 Direction 枚举顺序过滤：NORTH、SOUTH、WEST、EAST；
// blocks.json 的属性值顺序与之一致（对照 furnace 等同一属性）。
// facing 是状态布局的最外层属性。
var calibratedSculkSensorFacings = [...]string{"north", "south", "west", "east"}

// calibratedSculkSensorFacingOf 返回 calibrated_sculk_sensor 状态的 facing。
// 状态布局：facing(4) × power(16) × phase(3) × waterlogged(2) = 384，
// 每 facing 占 96 个状态（offset/96）。区间长度与下标越界时返回 false，
// 不猜测布局。
func calibratedSculkSensorFacingOf(state uint16) (string, bool) {
	lut := r1506SculkLookupTable()
	if lut == nil || !lut.hasRange[sculkBlockCalibratedSensor] {
		return "", false
	}
	r := lut.ranges[sculkBlockCalibratedSensor]
	if r.end-r.start != 383 || state < r.start || state > r.end {
		return "", false
	}
	index := int(state-r.start) / 96
	if index < 0 || index >= len(calibratedSculkSensorFacings) {
		return "", false
	}
	return calibratedSculkSensorFacings[index], true
}

// calibratedSculkSensorAcceptsFrequency 对应原版
// CalibratedSculkSensorBlockEntity.VibrationListener#canReceiveVibration：
// 校准输入为 0 时不过滤（接收所有频率），非 0 时只接收频率恰好等于输入的振动。
func calibratedSculkSensorAcceptsFrequency(frequency, calibrationSignal int) bool {
	return calibrationSignal == 0 || frequency == calibrationSignal
}

// calibratedSculkSensorCalibrationSignal 读取校准输入强度：原版
// CalibratedSculkSensorBlockEntity#getInputSignal 读取 facing 方向相邻方块
// 沿 facing 的 getSignal（facing 是传感器的输入面；原版
// CalibratedSculkSensorBlock.getSignal 不向该方向发射红石）。gmcs 对应
// emittedSignal。无法解析 facing 时返回 0（不过滤）。
func (s *Server) calibratedSculkSensorCalibrationSignal(w *world.World, pos [3]int, state uint16) int {
	facing, ok := calibratedSculkSensorFacingOf(state)
	if !ok {
		return 0
	}
	return s.emittedSignal(w, offsetDir(pos, facing), facing)
}

// calibratedSculkSensorBlocksOutput 报告校准幽匿传感器是否禁止向 dir 方向的
// 接收者发射红石：原版 CalibratedSculkSensorBlock.getSignal 在 facing 侧
// （校准输入面，见 calibratedSculkSensorCalibrationSignal）不输出红石，
// 避免与输入信号互相反馈。dir 沿用本仓库“接收者 → 发射者”的方向约定，
// 因此接收者在 facing 侧时 dir == oppositeDir(facing)。
func calibratedSculkSensorBlocksOutput(state uint16, dir string) bool {
	if sculkBlockKindOf(state) != sculkBlockCalibratedSensor {
		return false
	}
	facing, ok := calibratedSculkSensorFacingOf(state)
	if !ok {
		return false
	}
	return dir == oppositeDir(facing)
}

// setSculkSensorPhase 写回传感器的 sculk_sensor_phase 方块状态。
func (s *Server) setSculkSensorPhase(dim world.Dimension, pos [3]int, phase sculkSensorPhase) bool {
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return false
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	next, ok := sculkSensorStateWithPhase(current, phase)
	if !ok || next == current {
		return false
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}

// sculkShriekerStateFor 返回 can_summon / shrieking 取指定值的尖啸者方块状态，
// 保留 waterlogged。
//
// 尖啸者共有 8 个连续状态（can_summon × shrieking × waterlogged）。生成状态表
// 的属性顺序按 registry/block_states_generated.go 中其它方块的排列规律推断：
// 属性名按字母序（can_summon → shrieking → waterlogged）、布尔值 true 先于
// false。该顺序与本仓库数据一致：默认状态（registry.BlockStateIDs，三个属性
// 均为 false/upright 的方块默认值）正好落在区间的最后一个状态。映射在
// 自校验（区间长度必须是 8）通过后才使用，否则返回 false。
func sculkShriekerStateFor(canSummon, shrieking, waterlogged bool) (uint16, bool) {
	blockRange, ok := sculkShriekerRange()
	if !ok || blockRange.end-blockRange.start != 7 {
		return 0, false
	}
	index := uint16(0)
	if !canSummon {
		index |= 4
	}
	if !shrieking {
		index |= 2
	}
	if !waterlogged {
		index |= 1
	}
	return blockRange.start + index, true
}

// sculkShriekerCanSummon 报告尖啸者方块是否允许召唤监守者（原版 can_summon
// 属性：自然生成的尖啸者为 true，玩家放置的为 false）。
func sculkShriekerCanSummon(state uint16) bool {
	blockRange, ok := sculkShriekerRange()
	if !ok || state < blockRange.start || state > blockRange.end {
		return false
	}
	return state-blockRange.start < 4
}

// sculkShriekerFlags 返回 (can_summon, shrieking, waterlogged)。
func sculkShriekerFlags(state uint16) (canSummon, shrieking, waterlogged, ok bool) {
	blockRange, found := sculkShriekerRange()
	if !found || state < blockRange.start || state > blockRange.end {
		return false, false, false, false
	}
	offset := int(state - blockRange.start)
	return offset < 4, (offset % 4) < 2, offset%2 == 0, true
}

// setSculkShriekerShrieking 写回尖啸者的 shrieking 方块属性，保留
// can_summon/waterlogged；返回是否发生变化。
func (s *Server) setSculkShriekerShrieking(dim world.Dimension, pos [3]int, shrieking bool) bool {
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return false
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	canSummon, current, waterlogged, ok := sculkShriekerFlags(state)
	if !ok || current == shrieking {
		return false
	}
	next, ok := sculkShriekerStateFor(canSummon, shrieking, waterlogged)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}

// sculkShriekerRange 返回自校验通过的尖啸者状态区间。
func sculkShriekerRange() (sculkBlockRange, bool) {
	lut := r1506SculkLookupTable()
	if lut == nil || !lut.hasRange[sculkBlockShrieker] {
		return sculkBlockRange{}, false
	}
	return lut.ranges[sculkBlockShrieker], true
}

// vibrationFrequencies 是 1.21.11 的 GameEvent 振幅频率表，直接对应 server.jar
// 反编译的 VibrationSystem.VIBRATION_FREQUENCY_FOR_EVENT（etk.f_）：键是
// GameEvent 注册名，值是 sculk_sensor 写入比较器的频率，也是
// calibrated_sculk_sensor 过滤用的频率。
//
// 原版表中没有频率的 GameEvent（item_interact_start、jukebox_play、
// jukebox_stop_play、sculk_sensor_tendrils_clicking、shriek）保持缺省：
// vibrationFrequency 返回 0，普通传感器按原版拒收（emo.a 中
// getGameEventFrequency == 0 时返回 false）。
var vibrationFrequencies = map[vibrationKind]int{
	"block_activate":       vibrationFrequencyContainerOpen,
	"block_attach":         vibrationFrequencyContainerOpen,
	"block_change":         vibrationFrequencyBlockChange,
	"block_close":          vibrationFrequencyContainerClose,
	"block_deactivate":     vibrationFrequencyContainerClose,
	"block_destroy":        vibrationFrequencyBlockDestroy,
	"block_detach":         vibrationFrequencyContainerClose,
	"block_open":           vibrationFrequencyContainerOpen,
	"block_place":          vibrationFrequencyBlockPlace,
	"container_close":      vibrationFrequencyContainerClose,
	"container_open":       vibrationFrequencyContainerOpen,
	"drink":                vibrationFrequencyDrink,
	"eat":                  vibrationFrequencyDrink,
	"elytra_glide":         vibrationFrequencyEntityAction,
	"entity_damage":        vibrationFrequencyEntityDamage,
	"entity_die":           vibrationFrequencyEntityDie,
	"entity_dismount":      vibrationFrequencyEntityDismount,
	"entity_interact":      vibrationFrequencyEntityInteract,
	"entity_mount":         vibrationFrequencyEntityInteract,
	"entity_place":         vibrationFrequencyEntityPlace,
	"entity_action":        vibrationFrequencyEntityAction,
	"equip":                vibrationFrequencyEntityDismount,
	"explode":              vibrationFrequencyEntityDie,
	"flap":                 vibrationFrequencyStep,
	"fluid_pickup":         vibrationFrequencyBlockDestroy,
	"fluid_place":          vibrationFrequencyBlockPlace,
	"hit_ground":           vibrationFrequencyProjectile,
	"instrument_play":      vibrationFrequencyItemInteract,
	"item_interact_finish": vibrationFrequencyItemInteract,
	"lightning_strike":     vibrationFrequencyEntityPlace,
	"note_block_play":      vibrationFrequencyContainerOpen,
	"prime_fuse":           vibrationFrequencyContainerOpen,
	"projectile_land":      vibrationFrequencyProjectile,
	"projectile_shoot":     vibrationFrequencyItemInteract,
	"shear":                vibrationFrequencyEntityInteract,
	"splash":               vibrationFrequencyProjectile,
	"step":                 vibrationFrequencyStep,
	"swim":                 vibrationFrequencyStep,
	"teleport":             vibrationFrequencyEntityPlace,
	"unequip":              vibrationFrequencyEntityAction,
	// resonate_1..resonate_15：原版循环把编号直接作为频率。
	"resonate_1":  1,
	"resonate_2":  2,
	"resonate_3":  3,
	"resonate_4":  4,
	"resonate_5":  5,
	"resonate_6":  6,
	"resonate_7":  7,
	"resonate_8":  8,
	"resonate_9":  9,
	"resonate_10": 10,
	"resonate_11": 11,
	"resonate_12": 12,
	"resonate_13": 13,
	"resonate_14": 14,
	"resonate_15": 15,
}

// vibrationFrequency 返回一种振动在比较器模拟输出里使用的频率。
//
// 尖啸与其它不在原版频率表里的来源返回 0：game_event 的 vibrations 标签不含
// shriek（尖啸只投递给尖啸者），传感器不会把它当成振动接收，因此没有频率可言。
// 未知来源同样返回 0，而不是猜一个档位。
func vibrationFrequency(kind vibrationKind) int {
	return vibrationFrequencies[kind]
}

// vibrationEvent 是一次待派发的振动。tick 热路径在持有实体锁时先收集，
// 解锁后再调用 emitVibration，避免在实体锁内扫描方块/刷新红石。
type vibrationEvent struct {
	dim     world.Dimension
	x, y, z float64
	kind    vibrationKind
}

// 监守者振动听觉（原版 Warden 的 VibrationSystem.VibrationListener）：
// 监听半径 16 格；玩家来源的振动增加 35 点愤怒，非玩家实体/投射物来源增加
// 10 点。gmcs 的 vibrationEvent 没有记录来源实体，因此按事件类型近似：
// step/swim/splash/放置/破坏方块/物品使用视为玩家来源，投射物落地与物品
// 拾取视为非玩家来源。数值取自 Warden.handleEntityEvent 的资料值，未逐行
// 比对 1.21.11 jar；愤怒值与近战/投射物命中路径共用 0–150 的存储范围。
const (
	wardenVibrationListenRadius    = 16.0
	wardenVibrationAngerFromPlayer = 35
	wardenVibrationAngerFromEntity = 10
	wardenMaxAnger                 = 150
	sculkMaxSensors                = 4096
	sculkMaxShriekers              = 1024
	sculkMaxBloomTimers            = 1024
	sculkMaxPlayerWarnings         = 4096
	sculkMaxWardens                = 16
	sculkMaxEventsPerVibration     = 64
	sculkMaxVeinQueue              = 2048
)

// wardenVibrationAnger 返回一次振动给监守者增加的愤怒值；0 表示监守者
// 不监听该事件（尖啸没有频率，原版监听器也不会把它作为振动接收）。
func wardenVibrationAnger(kind vibrationKind) int {
	switch kind {
	case vibrationStep, vibrationSwim, vibrationSplash,
		vibrationBlockPlace, vibrationBlockDestroy, vibrationItemInteractFinish,
		vibrationEat, vibrationDrink:
		return wardenVibrationAngerFromPlayer
	case vibrationProjectileLand, vibrationEntityInteract:
		return wardenVibrationAngerFromEntity
	}
	return 0
}

// deliverWardenVibrations 把一次振动投递给监听半径内的监守者并累积愤怒。
// 原版 Warden 在振动监听回调里按来源增加 anger；这里以事件类型近似来源
// （见 wardenVibrationAnger），并在达到 wardenMaxAnger 时封顶。调用方不得
// 持有 entityMu：本函数会临时获取它以扫描生物表。
func (s *Server) deliverWardenVibrations(dim world.Dimension, x, y, z float64, kind vibrationKind) {
	if math.IsNaN(x) || math.IsInf(x, 0) ||
		math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	anger := wardenVibrationAnger(kind)
	if anger == 0 {
		return
	}
	radiusSquared := wardenVibrationListenRadius * wardenVibrationListenRadius
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Kind != mobWarden || m.Dim != dim {
			continue
		}
		dx, dy, dz := m.X-x, m.Y-y, m.Z-z
		if dx*dx+dy*dy+dz*dz > radiusSquared {
			continue
		}
		// 原版 increaseAngerAt 会把同一来源的愤怒累加并封顶；gmcs 不区分
		// 来源实体，只保留累积值与上限。
		m.WardenAnger = min(wardenMaxAnger, m.WardenAnger+anger)
		// 尚未进入 ANGRY 时，振动同时写入 DISTURBANCE_LOCATION（100 tick）
		// 并刷新 SNIFF_COOLDOWN（原版 WardenAi.setDisturbanceLocation）。
		if wardenAngerLevelFor(m.WardenAnger) != wardenAngerAngry && m.WardenEmergeTicks <= 0 {
			m.WardenDisturbanceX, m.WardenDisturbanceY, m.WardenDisturbanceZ = x, y, z
			m.WardenDisturbanceTicks = 100
			m.WardenSniffCooldown = 100
		}
	}
}

// emitVibration 广播一次振动。传感器监听频率表中的全部振动，尖啸者只监听
// 传感器发出的尖啸（见文件头的标签依据）；监守者监听全部有频率的振动。
// 调用方不得持有 entityMu（监守者投递会临时加锁扫描生物表）。
func (s *Server) emitVibration(dim world.Dimension, x, y, z float64, kind vibrationKind) {
	if kind == vibrationShriek {
		s.deliverShrieks(dim, x, y, z)
		return
	}
	s.deliverWardenVibrations(dim, x, y, z, kind)
	s.deliverSculkVibrations(dim, x, y, z, kind)
}

// notePlayerStep 累计玩家水平位移，每 sculkStepVibrationDistance 发出一次
// step 振动；余量不累积（近似按节拍整块重置）。
func (s *Server) notePlayerStep(sess *session, x, y, z, prevX, prevZ float64) {
	sess.stepVibrationDistance += math.Hypot(x-prevX, z-prevZ)
	if sess.stepVibrationDistance < sculkStepVibrationDistance {
		return
	}
	sess.stepVibrationDistance = 0
	// F45：同一脚步节拍补广播 SoundType 脚步音效。
	s.playPlayerFootstepSoundF45(sess, x, y, z)
	s.emitVibration(sess.dimensionID(), x, y, z, vibrationStep)
}

// notePlayerSwim 累计玩家水中水平位移，每 sculkSwimVibrationDistance 发出一次
// swim 振动；余量不累积（与 notePlayerStep 的节拍一致）。
func (s *Server) notePlayerSwim(sess *session, x, y, z, prevX, prevZ float64) {
	sess.swimVibrationDistance += math.Hypot(x-prevX, z-prevZ)
	if sess.swimVibrationDistance < sculkSwimVibrationDistance {
		return
	}
	sess.swimVibrationDistance = 0
	s.emitVibration(sess.dimensionID(), x, y, z, vibrationSwim)
}

// notePlayerLeaveWater 在玩家从水中移动到非水位置时发出 splash 振动。
func (s *Server) notePlayerLeaveWater(sess *session, x, y, z float64) {
	s.emitVibration(sess.dimensionID(), x, y, z, vibrationSplash)
}

// notePlayerItemUse 在玩家成功开始一次物品使用时发出 item_interact_finish
// 振动。原版该事件在物品交互结束时发出；gmcs 的物品使用状态（进食/蓄力）
// 没有统一的结束回调，因此在开始使用处发一次近似。
func (s *Server) notePlayerItemUse(sess *session) {
	x, y, z, _, _ := sess.playerPosition()
	s.emitVibration(sess.dimensionID(), x, y+1.0, z, vibrationItemInteractFinish)
}

var r2308OccludesVibrationLUT = sync.OnceValue(func() []bool {
	var maxState uint16
	for _, def := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]bool, int(maxState)+1)
	for st := 0; st <= int(maxState); st++ {
		state := uint16(st)
		if state != world.AirBlock && registry.BlockTagContains("minecraft:occludes_vibration_signals", state) {
			table[st] = true
		}
	}
	return table
})

// sculkVibrationOccluded 使用精确三维体素 DDA 射线遍历（对应原版
// VibrationSystem.Listener.isOccluded / BlockGetter.traverseBlocks）检查
// 振动起点到监听方块之间是否穿过任意 #occludes_vibration_signals 方块。
func (s *Server) sculkVibrationOccluded(w *world.World, fromX, fromY, fromZ, toX, toY, toZ float64) bool {
	if w == nil ||
		math.IsNaN(fromX) || math.IsInf(fromX, 0) ||
		math.IsNaN(fromY) || math.IsInf(fromY, 0) ||
		math.IsNaN(fromZ) || math.IsInf(fromZ, 0) ||
		math.IsNaN(toX) || math.IsInf(toX, 0) ||
		math.IsNaN(toY) || math.IsInf(toY, 0) ||
		math.IsNaN(toZ) || math.IsInf(toZ, 0) {
		return false
	}
	dx, dy, dz := toX-fromX, toY-fromY, toZ-fromZ
	if dx == 0 && dy == 0 && dz == 0 {
		return false
	}
	// 稍微向内收缩两端避免起点/终点落在整数网格面时误判自身方块。
	const eps = 1e-5
	sx, sy, sz := fromX+dx*eps, fromY+dy*eps, fromZ+dz*eps
	ex, ey, ez := toX-dx*eps, toY-dy*eps, toZ-dz*eps
	x, y, z := int(math.Floor(sx)), int(math.Floor(sy)), int(math.Floor(sz))
	endX, endY, endZ := int(math.Floor(ex)), int(math.Floor(ey)), int(math.Floor(ez))

	stepX, stepY, stepZ := 0, 0, 0
	tMaxX, tMaxY, tMaxZ := math.Inf(1), math.Inf(1), math.Inf(1)
	tDeltaX, tDeltaY, tDeltaZ := math.Inf(1), math.Inf(1), math.Inf(1)
	if dx > 0 {
		stepX = 1
		tDeltaX = 1 / dx
		tMaxX = (math.Floor(sx) + 1 - sx) * tDeltaX
	} else if dx < 0 {
		stepX = -1
		tDeltaX = -1 / dx
		tMaxX = (sx - math.Floor(sx)) * tDeltaX
	}
	if dy > 0 {
		stepY = 1
		tDeltaY = 1 / dy
		tMaxY = (math.Floor(sy) + 1 - sy) * tDeltaY
	} else if dy < 0 {
		stepY = -1
		tDeltaY = -1 / dy
		tMaxY = (sy - math.Floor(sy)) * tDeltaY
	}
	if dz > 0 {
		stepZ = 1
		tDeltaZ = 1 / dz
		tMaxZ = (math.Floor(sz) + 1 - sz) * tDeltaZ
	} else if dz < 0 {
		stepZ = -1
		tDeltaZ = -1 / dz
		tMaxZ = (sz - math.Floor(sz)) * tDeltaZ
	}

	occludesLUT := r2308OccludesVibrationLUT()
	startX, startY, startZ := x, y, z
	const maxSteps = 128
	for step := 0; step < maxSteps; step++ {
		if (x != startX || y != startY || z != startZ) &&
			(x != endX || y != endY || z != endZ) {
			if state := s.blockIfLoaded(w, [3]int{x, y, z}); state != world.AirBlock {
				if int(state) < len(occludesLUT) {
					if occludesLUT[state] {
						return true
					}
				} else if registry.BlockTagContains("minecraft:occludes_vibration_signals", state) {
					return true
				}
			}
		}
		if x == endX && y == endY && z == endZ {
			break
		}
		if tMaxX <= tMaxY && tMaxX <= tMaxZ {
			x += stepX
			tMaxX += tDeltaX
		} else if tMaxY <= tMaxZ {
			y += stepY
			tMaxY += tDeltaY
		} else {
			z += stepZ
			tMaxZ += tDeltaZ
		}
	}
	return false
}

// scanSculkBlocks 遍历以 (x, y, z) 为中心、半径 radius 的球形范围内的已加载
// 方块，对 sculk 系列方块调用 visit。按列读取（World.LoadedColumn）避免逐格
// 加锁，且不触发区块加载或地形生成。
func (s *Server) scanSculkBlocks(dim world.Dimension, x, y, z float64, radius int, visit func(pos [3]int, kind sculkBlockKind, state uint16)) {
	if len(sculkBlockRanges()) == 0 {
		return
	}
	if radius <= 0 || radius > sculkMaxListenerRadius {
		return
	}
	if math.IsNaN(x) || math.IsInf(x, 0) ||
		math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	centerX, centerY, centerZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	maxDistanceSquared := float64(radius * radius)
	w.ScanLoadedBox(
		centerX-radius, centerY-radius, centerZ-radius,
		centerX+radius, centerY+radius, centerZ+radius,
		isSculkBlockState,
		func(blockX, blockY, blockZ int, state uint16) {
			dx := blockX - centerX
			dz := blockZ - centerZ
			horizSq := float64(dx*dx + dz*dz)
			if horizSq > maxDistanceSquared {
				return
			}
			dy := float64(blockY) - y
			if horizSq+dy*dy > maxDistanceSquared {
				return
			}
			kind := sculkBlockKindOf(state)
			if kind == sculkBlockNone {
				return
			}
			visit([3]int{blockX, blockY, blockZ}, kind, state)
		},
	)
}

// deliverSculkVibrations 把一次振动投递给半径内的幽匿传感器；被激活的传感器
// 随后向周围发出尖啸事件并刷新红石网络。激活的传感器把该振动的频率记为
// 最近一次频率，供比较器读取（见 sculkSensorAnalogSignal），并把振动源到
// 传感器中心的距离记为红石强度依据（见 sculkSensorSignalStrengthFor）。
//
// 过滤：普通传感器接收频率表中所有非零频率；calibrated_sculk_sensor 额外
// 读取 facing 侧的校准输入，输入非 0 时只接收频率等于输入的振动（原版
// CalibratedSculkSensorBlockEntity.VibrationListener#canReceiveVibration）。
// 没有频率的事件（如 shriek）普通传感器也会拒收（原版 emo.a 中
// getGameEventFrequency == 0 时返回 false）。
func (s *Server) deliverSculkVibrations(dim world.Dimension, x, y, z float64, kind vibrationKind) {
	if math.IsNaN(x) || math.IsInf(x, 0) ||
		math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	frequency := vibrationFrequency(kind)
	if frequency == 0 {
		return
	}
	var activatedBuf [8][3]int
	activated := activatedBuf[:0]
	s.scanSculkBlocks(dim, x, y, z, sculkMaxListenerRadius, func(pos [3]int, sensorKind sculkBlockKind, state uint16) {
		if len(activated) >= sculkMaxEventsPerVibration {
			return
		}
		radius := sculkSensorListenerRadius
		switch sensorKind {
		case sculkBlockSensor:
		case sculkBlockCalibratedSensor:
			radius = calibratedSculkSensorListenerRadius
			if !calibratedSculkSensorAcceptsFrequency(frequency, s.calibratedSculkSensorCalibrationSignal(w, pos, state)) {
				return
			}
		default:
			return
		}
		sensorX, sensorY, sensorZ := float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5
		dx, dy, dz := sensorX-x, sensorY-y, sensorZ-z
		distanceSquared := dx*dx + dy*dy + dz*dz
		if distanceSquared > float64(radius*radius) {
			return
		}
		if s.sculkVibrationOccluded(w, x, y, z, sensorX, sensorY, sensorZ) {
			return
		}
		if s.activateSculkSensor(dim, pos, math.Sqrt(distanceSquared), radius, frequency) {
			activated = append(activated, pos)
		}
	})
	for _, pos := range activated {
		// 传感器响应后向周围发出尖啸事件（原版 shrieker_can_listen 标签只含
		// shriek），再刷新自身红石输出。
		s.emitVibration(dim, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, vibrationShriek)
		s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
	}
}

// activateSculkSensor 让传感器进入 active 相位并记下这次振动的频率、振动源
// 到传感器中心的距离与监听半径。已在 active/cooldown 相位时忽略（原版
// SculkSensorBlock.canActivate 只在 inactive 时返回 true），频率与距离也不更新。
func (s *Server) activateSculkSensor(dim world.Dimension, pos [3]int, distance float64, radius, frequency int) bool {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.sculkMu.Lock()
	if s.sculkSensors == nil {
		s.sculkSensors = make(map[containerKey]sculkSensorState)
	}
	if state, ok := s.sculkSensors[key]; ok {
		if state.phase != sculkSensorInactive {
			s.sculkMu.Unlock()
			return false
		}
	} else if len(s.sculkSensors) >= sculkMaxSensors {
		s.sculkMu.Unlock()
		return false
	}
	s.sculkSensors[key] = sculkSensorState{
		phase: sculkSensorActive, ticks: sculkSensorActiveTicks, frequency: frequency,
		distance: distance, radius: radius,
	}
	s.sculkMu.Unlock()
	s.setSculkSensorPhase(dim, pos, sculkSensorActive)
	return true
}

// sculkSensorSignal 返回传感器当前的自身红石输出：激活期按最近一次振动的
// 距离计算 1–15，其余相位为 0。
func (s *Server) sculkSensorSignal(dim world.Dimension, pos [3]int) int {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.sculkMu.Lock()
	state, ok := s.sculkSensors[key]
	s.sculkMu.Unlock()
	if !ok || state.phase != sculkSensorActive {
		return 0
	}
	return sculkSensorSignalStrengthFor(state.distance, state.radius)
}

// sculkSensorSignalStrengthFor 按振动源到传感器中心的距离计算红石强度。
//
// 公式取公开资料常见的近似：max(1, 15 - floor(15 / detectionRange * distance))，
// 其中 detectionRange 是传感器监听半径（普通 8、calibrated 16）。结果限制在
// 1..sculkSensorSignalStrength（15）：距离 0 为 15，距离达到监听半径时为 1。
func sculkSensorSignalStrengthFor(distance float64, detectionRange int) int {
	if detectionRange <= 0 {
		return sculkSensorSignalStrength
	}
	if math.IsNaN(distance) || math.IsInf(distance, 0) {
		return 1
	}
	strength := sculkSensorSignalStrength - int(math.Floor(float64(sculkSensorSignalStrength)/float64(detectionRange)*distance))
	if strength < 1 {
		return 1
	}
	if strength > sculkSensorSignalStrength {
		return sculkSensorSignalStrength
	}
	return strength
}

// sculkSensorAnalogSignal 返回传感器写给比较器的模拟输出：最近一次被接收振动的
// 频率（原版 SculkSensorBlock.getAnalogOutputSignal 读方块实体里的 last
// vibration frequency），与 sculkSensorSignal 返回的红石强度是不同通道。
func (s *Server) sculkSensorAnalogSignal(dim world.Dimension, pos [3]int) int {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.sculkMu.Lock()
	state, ok := s.sculkSensors[key]
	s.sculkMu.Unlock()
	if !ok {
		return 0
	}
	return state.frequency
}

// deliverShrieks 把一次尖啸事件投递给半径内的尖啸者。
func (s *Server) deliverShrieks(dim world.Dimension, x, y, z float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) ||
		math.IsNaN(y) || math.IsInf(y, 0) ||
		math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	type shriekerHit struct {
		pos   [3]int
		state uint16
	}
	var hitsBuf [4]shriekerHit
	hits := hitsBuf[:0]
	s.scanSculkBlocks(dim, x, y, z, sculkShriekerListenerRadius, func(pos [3]int, kind sculkBlockKind, state uint16) {
		if kind != sculkBlockShrieker || len(hits) >= sculkMaxEventsPerVibration {
			return
		}
		shriekerX, shriekerY, shriekerZ := float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5
		dx, dy, dz := shriekerX-x, shriekerY-y, shriekerZ-z
		if dx*dx+dy*dy+dz*dz > float64(sculkShriekerListenerRadius*sculkShriekerListenerRadius) {
			return
		}
		if s.sculkVibrationOccluded(w, x, y, z, shriekerX, shriekerY, shriekerZ) {
			return
		}
		if s.startSculkShrieker(dim, pos) {
			hits = append(hits, shriekerHit{pos: pos, state: state})
		}
	})
	for _, hit := range hits {
		s.respondToShrieker(dim, hit.pos, hit.state)
	}
}

// startSculkShrieker 让尖啸者进入尖啸状态；尖啸期间忽略新的尖啸。
func (s *Server) startSculkShrieker(dim world.Dimension, pos [3]int) bool {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.sculkMu.Lock()
	if s.sculkShriekers == nil {
		s.sculkShriekers = make(map[containerKey]int)
	}
	if _, busy := s.sculkShriekers[key]; busy {
		s.sculkMu.Unlock()
		return false
	}
	if len(s.sculkShriekers) >= sculkMaxShriekers {
		s.sculkMu.Unlock()
		return false
	}
	s.sculkShriekers[key] = sculkShriekerShriekingTicks
	s.sculkMu.Unlock()
	s.setSculkShriekerShrieking(dim, pos, true)
	return true
}

// respondToShrieker 结算一次尖啸：播放尖啸音效、警告等级 +1；等级达到上限且
// 方块 can_summon=true 时把等级清零并生成监守者。警告等级升到第 3 级时
// 对附近玩家施加 Darkness（见 applySculkShriekerDarkness）。
// sculkNearestWarningPlayer 返回尖啸者 48 格内最近的可受警告玩家（生存/冒险）。
func (s *Server) sculkNearestWarningPlayer(dim world.Dimension, pos [3]int) *session {
	x, y, z := float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5
	const maxRangeSq = 48.0 * 48.0
	var best *session
	bestDistSq := maxRangeSq
	for _, player := range s.playerSnapshot() {
		if player == nil || player.dimensionID() != dim || !player.canBeAttacked() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if math.IsNaN(px) || math.IsInf(px, 0) ||
			math.IsNaN(py) || math.IsInf(py, 0) ||
			math.IsNaN(pz) || math.IsInf(pz, 0) {
			continue
		}
		dx, dy, dz := px-x, py-y, pz-z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq <= bestDistSq {
			bestDistSq = distSq
			best = player
		}
	}
	return best
}

// playerSculkWarningLevel 返回指定玩家当前的尖啸警告等级（0–4）。
func (s *Server) playerSculkWarningLevel(player *session) int {
	if player == nil {
		return 0
	}
	s.sculkMu.Lock()
	defer s.sculkMu.Unlock()
	if st := s.sculkPlayerWarnings[player.uuid]; st != nil {
		return st.level
	}
	return 0
}

func (s *Server) respondToShrieker(dim world.Dimension, pos [3]int, state uint16) {
	x, y, z := float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5
	if ids := r2107SculkIDs(); ids.hasSoundShriek {
		s.playSculkSound(dim, x, y, z, ids.soundShriekID, protocol.SoundCategoryBlock)
	}
	triggerPlayer := s.sculkNearestWarningPlayer(dim, pos)
	s.sculkMu.Lock()
	var level int
	if triggerPlayer != nil {
		if s.sculkPlayerWarnings == nil {
			s.sculkPlayerWarnings = make(map[[16]byte]*sculkPlayerWarningState)
		}
		st := s.sculkPlayerWarnings[triggerPlayer.uuid]
		if st == nil {
			if len(s.sculkPlayerWarnings) >= sculkMaxPlayerWarnings {
				s.sculkMu.Unlock()
				return
			}
			st = &sculkPlayerWarningState{}
			s.sculkPlayerWarnings[triggerPlayer.uuid] = st
		}
		st.idleTicks = 0
		if st.level < sculkShriekerMaxWarningLevel {
			st.level++
		}
		level = st.level
		if level >= sculkShriekerMaxWarningLevel && sculkShriekerCanSummon(state) {
			st.level = 0
		}
		s.sculkWarning = st.level
		s.sculkWarningIdle = 0
	} else {
		s.sculkWarningIdle = 0
		if s.sculkWarning < sculkShriekerMaxWarningLevel {
			s.sculkWarning++
		}
		level = s.sculkWarning
		if level >= sculkShriekerMaxWarningLevel && sculkShriekerCanSummon(state) {
			s.sculkWarning = 0
		}
	}
	darken := level == sculkShriekerDarknessWarningLevel
	summon := level >= sculkShriekerMaxWarningLevel && sculkShriekerCanSummon(state)
	s.sculkMu.Unlock()
	if darken {
		s.applySculkShriekerDarkness(dim, pos)
	}
	if summon {
		s.summonWarden(dim, pos)
	}
}

// applySculkShriekerDarkness 给尖啸者周围 sculkShriekerDarknessRadius 格内的
// 玩家施加 Darkness。
//
// 原版依据：尖啸者的警告等级升到第 3 级时，尖啸会对附近玩家施加 Darkness，
// 第 4 级才召唤监守者（公开资料：260 tick = 13 秒）。本仓库未与官方源码核对
// 精确半径与时长，按上述近似实现。
//
// 效果通过 session.applyEffect 施加：同等级重复施加取较长时长，因此反复触发
// 只会把时长刷新回 sculkShriekerDarknessTicks，不会无限累积。创造/旁观者
// 与死亡玩家按 canBeAttacked 的同一套筛选跳过。
func (s *Server) applySculkShriekerDarkness(dim world.Dimension, pos [3]int) {
	x, z := float64(pos[0])+0.5, float64(pos[2])+0.5
	maxDistanceSquared := float64(sculkShriekerDarknessRadius * sculkShriekerDarknessRadius)
	for _, player := range s.playerSnapshot() {
		if player == nil || player.dimensionID() != dim || !player.canBeAttacked() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if math.IsNaN(px) || math.IsInf(px, 0) ||
			math.IsNaN(py) || math.IsInf(py, 0) ||
			math.IsNaN(pz) || math.IsInf(pz, 0) {
			continue
		}
		dx, dy, dz := px-x, py-float64(pos[1]), pz-z
		if dx*dx+dy*dy+dz*dz > maxDistanceSquared {
			continue
		}
		// 每个玩家的效果包携带自己的实体 ID，不能复用同一个包。
		if packet := player.applyEffect(registry.MobEffectDarkness, sculkShriekerDarknessTicks, 0, false); packet != nil {
			player.tryWrite(packet)
		}
	}
}

// summonWarden 在尖啸者方块上方生成监守者（原版由尖啸者召唤）。位置被占用时
// 仍按原版“站上方块顶面”的近似处理，不做安全落点搜索。
func (s *Server) summonWarden(dim world.Dimension, pos [3]int) {
	w := s.worldFor(dim)
	if !s.rules.spawnWardensEnabled() || w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	if _, ok := world.SectionIndex(pos[1] + 1); !ok {
		return
	}
	s.entityMu.Lock()
	wardens := 0
	for _, m := range s.mobs {
		if m != nil && !m.Dead && m.Kind == mobWarden && m.Dim == dim {
			wardens++
		}
	}
	s.entityMu.Unlock()
	if wardens >= sculkMaxWardens {
		return
	}
	x, y, z := float64(pos[0])+0.5, float64(pos[1])+1, float64(pos[2])+0.5
	if s.addMob(dim, mobWarden, x, y, z) == nil {
		return
	}
	if ids := r2107SculkIDs(); ids.hasSoundWardenEmerge {
		s.playSculkSound(dim, x, y, z, ids.soundWardenEmergeID, protocol.SoundCategoryHostile)
	}
}

// playSculkSound 在坐标处向附近玩家播放一次音效。
func (s *Server) playSculkSound(dim world.Dimension, x, y, z float64, sound, category int32) {
	packet := protocol.EncodeSoundEffect(sound, category, x, y, z, 1, 1, 0)
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

// tickSculk 推进传感器相位、尖啸者尖啸计时与警告等级衰减。相位结束时刷新
// 红石网络，使相邻用电器跟随传感器输出变化。
func (s *Server) tickSculk() {
	s.tickSculkCatalystCursors()
	s.tickSculkCatalystBloomTimers()
	var redstoneBuf [8]containerKey
	redstoneUpdates := redstoneBuf[:0]
	var expiredShriekersBuf [4]containerKey
	expiredShriekers := expiredShriekersBuf[:0]
	s.sculkMu.Lock()
	if len(s.sculkSensors) == 0 && len(s.sculkShriekers) == 0 && s.sculkWarning == 0 && len(s.sculkPlayerWarnings) == 0 {
		s.sculkWarningIdle = 0
		s.sculkMu.Unlock()
		return
	}
	for key, state := range s.sculkSensors {
		w := s.worldFor(key.dim)
		if w == nil || !w.ChunkLoaded(key.x, key.z) {
			delete(s.sculkSensors, key)
			continue
		}
		kind := sculkBlockKindOf(w.BlockAtNoLoad(key.x, key.y, key.z))
		if !isSculkSensorKind(kind) {
			// 方块已被替换/破坏：丢弃运行时状态并刷新残留的红石输出。
			delete(s.sculkSensors, key)
			if state.phase == sculkSensorActive {
				redstoneUpdates = append(redstoneUpdates, key)
			}
			continue
		}
		if state.ticks > 0 {
			state.ticks--
		}
		switch {
		case state.ticks > 0:
			s.sculkSensors[key] = state
		case state.phase == sculkSensorActive:
			// active → cooldown：红石输出归零，需要重算相邻用电器。
			state.phase = sculkSensorCooldown
			state.ticks = sculkSensorCooldownTicks
			s.sculkSensors[key] = state
			s.sculkMu.Unlock()
			s.setSculkSensorPhase(key.dim, [3]int{key.x, key.y, key.z}, sculkSensorCooldown)
			s.sculkMu.Lock()
			redstoneUpdates = append(redstoneUpdates, key)
		default:
			// cooldown → inactive：运行时表项（包括比较器读的频率）被丢弃，
			// 比较器模拟输出也会走到 0，因此同样要重算相邻用电器。
			delete(s.sculkSensors, key)
			s.sculkMu.Unlock()
			s.setSculkSensorPhase(key.dim, [3]int{key.x, key.y, key.z}, sculkSensorInactive)
			s.sculkMu.Lock()
			redstoneUpdates = append(redstoneUpdates, key)
		}
	}
	for key, ticks := range s.sculkShriekers {
		ticks--
		if ticks <= 0 {
			delete(s.sculkShriekers, key)
			expiredShriekers = append(expiredShriekers, key)
			continue
		}
		s.sculkShriekers[key] = ticks
	}
	if s.sculkWarning > 0 {
		s.sculkWarningIdle++
		if s.sculkWarningIdle >= sculkWarningIdleDecayTicks {
			s.sculkWarningIdle = 0
			s.sculkWarning--
		}
	} else {
		s.sculkWarningIdle = 0
	}
	for uuid, st := range s.sculkPlayerWarnings {
		if st == nil || st.level <= 0 {
			delete(s.sculkPlayerWarnings, uuid)
			continue
		}
		st.idleTicks++
		if st.idleTicks >= sculkWarningIdleDecayTicks {
			st.idleTicks = 0
			st.level--
			if st.level <= 0 {
				delete(s.sculkPlayerWarnings, uuid)
			}
		}
	}
	s.sculkMu.Unlock()
	for _, key := range expiredShriekers {
		s.setSculkShriekerShrieking(key.dim, [3]int{key.x, key.y, key.z}, false)
	}
	for _, key := range redstoneUpdates {
		s.updateRedstoneAround(key.dim, key.x, key.y, key.z)
	}
}

// isSculkSensorKind 报告方块类别是否幽匿传感器（两种）。
func isSculkSensorKind(kind sculkBlockKind) bool {
	return kind == sculkBlockSensor || kind == sculkBlockCalibratedSensor
}

// ---------------------------------------------------------------------------
// Sculk catalyst bloom（1.21.11）
//
// 原版依据（server.jar 1.21.11 反编译 + Mojang server mappings）：
//   - SculkCatalystBlockEntity.CatalystListener 监听 ENTITY_DIE：经验奖励 > 0
//     且 shouldDropExperience()（非幼年）时，把死亡位置向上 0.5 格所在方块
//     加入 cursor，随后 LivingEntity.skipDropExperience() 阻止经验球掉落；
//   - 每次死亡在 8 格 Euclidean 距离内只让最近的催化剂 bloom；
//   - SculkSpreader 每 tick 推进 cursor：先尝试铺幽匿脉络，再按当前方块的
//     SculkBehaviour 消耗/衰减 charge；
//   - SculkBlock：10% 概率结算一次；距催化剂中心 <4 格时 1/5 概率只衰减
//     1，否则按距离衰减；可生长时 random(10) < charge 就在上方生长，
//     1/11 为 can_summon=false 的 sculk_shrieker，其余为 sculk_sensor，
//     每次消耗 10 charge；
//   - SculkVeinBlock：铺到一个 #sculk_replaceable 方块时消耗 1 charge，
//     否则 1/10 概率把 charge 减半；
//   - 非幽匿方块使用默认行为：attemptUseCharge 只在 decayDelay>0 时返回
//     原 charge，decayDelay 每 tick 递减，因此无支撑的死亡位置不会蔓延。
//
// 已知近似（本仓库未持久化 catalyst 方块实体）：这里在死亡当次 tick 内
// 同步推进最多 sculkBloomMaxSteps 步，不保存 cursor、不播放方块 bloom
// 状态动画（bloom 属性）。多 tick 传播、catalyst NBT 持久化与粒子动画
// 未实现。

// sculkDirection 是 1.21.11 Direction.values() 的顺序（down、up、north、
// south、west、east）。幽匿脉络的 7 个布尔属性按 blocks.json 排列：
// down(64) east(32) north(16) south(8) up(4) waterlogged(2) west(1)，
// 每个属性 true 排在 false 之前，因此状态偏移 = 127 - true 位之和。
type sculkDirection struct {
	dx, dy, dz int
}

var sculkDirections = [6]sculkDirection{
	{0, -1, 0}, // down
	{0, 1, 0},  // up
	{0, 0, -1}, // north
	{0, 0, 1},  // south
	{-1, 0, 0}, // west
	{1, 0, 0},  // east
}

var sculkVeinFaceBits = [6]uint16{64, 4, 16, 8, 1, 32}

// sculkOpposite 返回相反方向的下标（本数组顺序下 down/up、north/south、
// west/east 的下标异或 1 即为相反方向）。
func sculkOpposite(dir int) int {
	return dir ^ 1
}

// sculkVeinStateFor 按 faces（sculkDirections 下标）与 waterlogged 构造
// sculk_vein 状态；区间自校验失败时返回 false。
func sculkVeinStateFor(faces [6]bool, waterlogged bool) (uint16, bool) {
	lut := r1506SculkLookupTable()
	if lut == nil || !lut.hasRange[sculkBlockVein] {
		return 0, false
	}
	r := lut.ranges[sculkBlockVein]
	if r.end-r.start != 127 {
		return 0, false
	}
	offset := uint16(125)
	for i, face := range faces {
		if face {
			offset -= sculkVeinFaceBits[i]
		}
	}
	if !waterlogged {
		offset += 2
	}
	state := r.start + offset
	if state < r.start || state > r.end {
		return 0, false
	}
	return state, true
}

// sculkVeinFaces 返回 sculk_vein 状态的面与 waterlogged。
func sculkVeinFaces(state uint16) ([6]bool, bool, bool) {
	var faces [6]bool
	lut := r1506SculkLookupTable()
	if lut == nil || !lut.hasRange[sculkBlockVein] {
		return faces, false, false
	}
	r := lut.ranges[sculkBlockVein]
	if state < r.start || state > r.end {
		return faces, false, false
	}
	offset := state - r.start
	for i := range faces {
		faces[i] = offset&sculkVeinFaceBits[i] == 0
	}
	return faces, offset&2 == 0, true
}

// sculkGrowthStateFor 返回一次生长的方块状态：roll 为 random.nextInt(11)，
// roll==0 时生长 can_summon=false 的尖啸者，其余生长传感器。两种方块都
// 保留 waterlogged=true 的可能（生长位置是水时）。
func sculkGrowthStateFor(roll int, waterlogged bool) (uint16, bool) {
	if roll == 0 {
		return sculkShriekerStateFor(false, false, waterlogged)
	}
	defaultState, ok := registry.BlockStateIDs[sculkSensorBlockName]
	if !ok {
		return 0, false
	}
	state, ok := sculkSensorStateWithPhase(defaultState, sculkSensorInactive)
	if !ok {
		return 0, false
	}
	if waterlogged {
		// blocks.json：每个 power 内 inactive 的 waterlogged=true 状态
		// 紧跟在 false 之前。
		state--
	}
	return state, true
}

// sculkCatalystDecayPenalty 对应 SculkBlock.getDecayPenalty：
// max(1, charge × min(1, (distance-noGrowthRadius)² / (24-noGrowthRadius)²) / 2)。
func sculkCatalystDecayPenalty(charge int, distance float64) int {
	if charge <= 0 {
		return 0
	}
	delta := distance - sculkCatalystNoGrowthRadius
	if delta < 0 {
		delta = 0
	}
	factor := delta * delta / ((24 - sculkCatalystNoGrowthRadius) * (24 - sculkCatalystNoGrowthRadius))
	if factor > 1 {
		factor = 1
	}
	penalty := int(float64(charge) * factor * 0.5)
	if penalty < 1 {
		return 1
	}
	return penalty
}

// sculkBloom 是一次催化剂 bloom 的同步 cursor 状态。
type sculkBloom struct {
	s        *Server
	dim      world.Dimension
	w        *world.World
	catalyst [3]int
	pos      [3]int
	charge   int
	update   int
	decay    int
	nilFaces bool
	writes   int
}

// nearestSculkCatalyst 返回 8 格内距死亡位置最近的催化剂；没有时 ok=false。
func (s *Server) nearestSculkCatalyst(dim world.Dimension, x, y, z float64) ([3]int, bool) {
	var (
		best     [3]int
		bestDist = sculkCatalystBloomRadius * sculkCatalystBloomRadius
		found    bool
	)
	s.scanSculkBlocks(dim, x, y, z, int(sculkCatalystBloomRadius), func(pos [3]int, kind sculkBlockKind, _ uint16) {
		if kind != sculkBlockCatalyst {
			return
		}
		dx := float64(pos[0]) + 0.5 - x
		dy := float64(pos[1]) + 0.5 - y
		dz := float64(pos[2]) + 0.5 - z
		dist := dx*dx + dy*dy + dz*dz
		if dist > sculkCatalystBloomRadius*sculkCatalystBloomRadius {
			return
		}
		if !found || dist < bestDist {
			best, bestDist, found = pos, dist, true
		}
	})
	return best, found
}

// bloomSculkCatalyst 把一次死亡的经验转换成最近催化剂的 sculk charge，并在
// 当前 tick 内同步推进有界数量的 cursor 步。返回 true 表示 8 格内存在催化剂
// （原版此时会调用 skipDropExperience，调用方不应再生成经验球）。
// sculkCatalystBloomState 返回 minecraft:sculk_catalyst 的 bloom=true/false 状态 ID。
func sculkCatalystBloomState(bloom bool) (uint16, bool) {
	ids := r2107SculkIDs()
	if !ids.hasCatalystFalse {
		return 0, false
	}
	if bloom && ids.hasCatalystTrue {
		return ids.catalystTrueID, true
	}
	return ids.catalystFalseID, true
}

// tickSculkCatalystBloomTimers 递减幽匿催发体的 bloom 动画计时，到期恢复 bloom=false。
func (s *Server) tickSculkCatalystBloomTimers() {
	var expiredBuf [8]containerKey
	expired := expiredBuf[:0]
	s.sculkMu.Lock()
	for key, ticks := range s.sculkBloomTimers {
		if ticks <= 1 {
			delete(s.sculkBloomTimers, key)
			expired = append(expired, key)
		} else {
			s.sculkBloomTimers[key] = ticks - 1
		}
	}
	s.sculkMu.Unlock()
	if len(expired) == 0 {
		return
	}
	bloomFalse, okFalse := sculkCatalystBloomState(false)
	bloomTrue, okTrue := sculkCatalystBloomState(true)
	if !okFalse || !okTrue {
		return
	}
	for _, key := range expired {
		w := s.worldFor(key.dim)
		if w == nil || !w.ChunkLoaded(key.x, key.z) {
			continue
		}
		if w.BlockAtNoLoad(key.x, key.y, key.z) == bloomTrue {
			if w.SetBlock(key.x, key.y, key.z, bloomFalse) {
				s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(bloomFalse))
			}
		}
	}
}

func (s *Server) bloomSculkCatalyst(dim world.Dimension, x, y, z float64, charge int) bool {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return false
	}
	catalyst, ok := s.nearestSculkCatalyst(dim, x, y, z)
	if !ok {
		return false
	}
	if w := s.worldFor(dim); w != nil && w.ChunkLoaded(catalyst[0], catalyst[2]) {
		if bloomTrue, ok := sculkCatalystBloomState(true); ok {
			if w.SetBlock(catalyst[0], catalyst[1], catalyst[2], bloomTrue) {
				s.broadcastBlockUpdate(dim, catalyst[0], catalyst[1], catalyst[2], int32(bloomTrue))
			}
			s.sculkMu.Lock()
			if s.sculkBloomTimers == nil {
				s.sculkBloomTimers = make(map[containerKey]int)
			}
			key := containerKey{dim: dim, x: catalyst[0], y: catalyst[1], z: catalyst[2]}
			if _, exists := s.sculkBloomTimers[key]; exists || len(s.sculkBloomTimers) < sculkMaxBloomTimers {
				s.sculkBloomTimers[key] = sculkCatalystBloomTicks
			}
			s.sculkMu.Unlock()
		}
	}
	s.broadcastParticleF45(dim, float64(catalyst[0])+0.5, float64(catalyst[1])+1.15, float64(catalyst[2])+0.5,
		0.0, 0.0, 0.0, 0.0, 1, "minecraft:sculk_soul")
	if ids := r2107SculkIDs(); ids.hasSoundCatalystBloom {
		pitch := 0.6 + float64(s.nextRandom()%1000)/1000*0.4
		packet := protocol.EncodeSoundEffect(ids.soundCatalystBloomID, protocol.SoundCategoryBlock,
			float64(catalyst[0])+0.5, float64(catalyst[1])+0.5, float64(catalyst[2])+0.5, 2, float32(pitch), 0)
		s.writeToNearbyPlayers(packet, dim, float64(catalyst[0])+0.5, float64(catalyst[2])+0.5, nil)
	}
	if charge <= 0 {
		return true
	}
	if charge > sculkCatalystMaxCharge {
		charge = sculkCatalystMaxCharge
	}
	w := s.worldFor(dim)
	if w == nil {
		return true
	}
	b := &sculkBloom{
		s: s, dim: dim, w: w, catalyst: catalyst, charge: charge, decay: 1, nilFaces: true,
		pos: [3]int{int(math.Floor(x)), int(math.Floor(y + 0.5)), int(math.Floor(z))},
	}
	b.run()
	if b.charge > 0 {
		s.enqueueSculkCursor(sculkCursorRecord{
			Dimension: dim.Name(),
			Catalyst:  catalyst,
			Pos:       b.pos,
			Charge:    b.charge,
			Update:    b.update,
			Decay:     b.decay,
			NilFaces:  b.nilFaces,
		})
	}
	return true
}

func (b *sculkBloom) block(pos [3]int) (uint16, bool) {
	if !b.w.ChunkLoaded(pos[0], pos[2]) {
		return world.AirBlock, false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return world.AirBlock, false
	}
	return b.w.BlockAtNoLoad(pos[0], pos[1], pos[2]), true
}

func (b *sculkBloom) setBlock(pos [3]int, state uint16) bool {
	if b.writes >= sculkBloomMaxWrites || !b.w.ChunkLoaded(pos[0], pos[2]) {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	if b.w.BlockAtNoLoad(pos[0], pos[1], pos[2]) == state {
		return false
	}
	if !b.w.SetBlock(pos[0], pos[1], pos[2], state) {
		return false
	}
	b.writes++
	b.s.broadcastBlockUpdate(b.dim, pos[0], pos[1], pos[2], int32(state))
	return true
}

func sculkBlockNameOf(state uint16) string {
	name, _ := registry.BlockNameByState(state)
	return name
}

func isSculkWater(state uint16) bool {
	return r2107IsSculkWaterState(state)
}

// veinFacesAt 返回在 target 单元格放置幽匿脉络时可用的朝向：邻居在朝向
// target 的面上必须是完整面（MultifaceBlock.canAttachTo）。
func (b *sculkBloom) veinFacesAt(target [3]int) ([6]bool, bool) {
	var faces [6]bool
	any := false
	for i, d := range sculkDirections {
		n := [3]int{target[0] + d.dx, target[1] + d.dy, target[2] + d.dz}
		state, ok := b.block(n)
		if !ok {
			continue
		}
		if b.s.faceSturdy(state, sculkDirectionName(sculkOpposite(i))) {
			faces[i] = true
			any = true
		}
	}
	return faces, any
}

// sculkDirectionName 返回方向对应的 faceSturdy 名称（调用方传入的是
// 邻居朝向 target 的方向，即该方向的反向）。
func sculkDirectionName(dir int) string {
	switch dir {
	case 0:
		return "down"
	case 1:
		return "up"
	case 2:
		return "north"
	case 3:
		return "south"
	case 4:
		return "west"
	default:
		return "east"
	}
}

// putVein 在 target 放置/合并幽匿脉络。
func (b *sculkBloom) putVein(target [3]int, faces [6]bool) bool {
	current, ok := b.block(target)
	if !ok {
		return false
	}
	waterlogged := false
	switch {
	case current == world.AirBlock:
	case r2107IsSculkWaterState(current):
		waterlogged = true
	case sculkBlockKindOf(current) == sculkBlockVein:
		existing, wl, ok := sculkVeinFaces(current)
		if !ok {
			return false
		}
		waterlogged = wl
		for i := range faces {
			faces[i] = faces[i] || existing[i]
		}
	default:
		return false
	}
	state, ok := sculkVeinStateFor(faces, waterlogged)
	if !ok {
		return false
	}
	return b.setBlock(target, state)
}

// spreadVeinsAround 近似 MultifaceSpreader.spreadAll：在新的 sculk 方块周围
// 的 18 个非角落邻格（原版 cursor 的 NON_CORNER_NEIGHBOURS）尝试铺脉络。
func (b *sculkBloom) spreadVeinsAround(center [3]int) {
	for _, d1 := range sculkDirections {
		for _, d2 := range sculkDirections {
			if d1 == d2 {
				continue
			}
			target := [3]int{center[0] + d1.dx + d2.dx, center[1] + d1.dy + d2.dy, center[2] + d1.dz + d2.dz}
			if target == center {
				continue
			}
			state, ok := b.block(target)
			if !ok {
				continue
			}
			if state != world.AirBlock && !r2107IsSculkWaterState(state) && sculkBlockKindOf(state) != sculkBlockVein {
				continue
			}
			faces, any := b.veinFacesAt(target)
			if !any {
				continue
			}
			b.putVein(target, faces)
		}
	}
}

func (b *sculkBloom) convertToSculk(pos [3]int) bool {
	c := r2107SculkIDs()
	if !c.hasSculk {
		return false
	}
	if !b.setBlock(pos, c.sculkID) {
		return false
	}
	if c.hasSoundSculkSpread {
		pitch := 1.0
		packet := protocol.EncodeSoundEffect(c.soundSculkSpreadID, protocol.SoundCategoryBlock,
			float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, 1, float32(pitch), 0)
		b.s.writeToNearbyPlayers(packet, b.dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
	}
	b.spreadVeinsAround(pos)
	return true
}

// attemptPlaceSculk 对应 SculkVeinBlock.attemptPlaceSculk：遍历脉络的朝向，
// 把该方向上的 #sculk_replaceable 方块转换成 sculk（消耗 1 charge），并递归
// 处理新 sculk 方块周围相邻的脉络。
func (b *sculkBloom) attemptPlaceSculk(start [3]int) bool {
	var queueBuf [32][3]int
	queue := queueBuf[:1]
	queue[0] = start
	converted := false
	for head := 0; head < len(queue) && b.writes < sculkBloomMaxWrites; head++ {
		pos := queue[head]
		state, ok := b.block(pos)
		if !ok {
			continue
		}
		faces, _, ok := sculkVeinFaces(state)
		if !ok {
			continue
		}
		order := b.shuffledDirections()
		for _, dir := range order {
			if !faces[dir] {
				continue
			}
			d := sculkDirections[dir]
			n := [3]int{pos[0] + d.dx, pos[1] + d.dy, pos[2] + d.dz}
			neighbor, loaded := b.block(n)
			if !loaded || !registry.BlockTagContains("minecraft:sculk_replaceable", neighbor) {
				continue
			}
			if !b.convertToSculk(n) {
				continue
			}
			converted = true
			for i, d2 := range sculkDirections {
				if i == sculkOpposite(dir) {
					continue
				}
				vp := [3]int{n[0] + d2.dx, n[1] + d2.dy, n[2] + d2.dz}
				vs, loaded := b.block(vp)
				if loaded && sculkBlockKindOf(vs) == sculkBlockVein {
					if len(queue) < sculkMaxVeinQueue {
						queue = append(queue, vp)
					}
				}
			}
			break
		}
	}
	return converted
}

func (b *sculkBloom) shuffledDirections() [6]int {
	var order [6]int
	for i := range order {
		order[i] = i
	}
	for i := len(order) - 1; i > 0; i-- {
		j := b.s.nextInt(i + 1)
		order[i], order[j] = order[j], order[i]
	}
	return order
}

func (b *sculkBloom) canPlaceGrowth(pos [3]int) bool {
	above := [3]int{pos[0], pos[1] + 1, pos[2]}
	state, ok := b.block(above)
	if !ok {
		return false
	}
	if state != world.AirBlock && !r2107IsSculkWaterState(state) {
		return false
	}
	count := 0
	for dx := -4; dx <= 4; dx++ {
		for dy := 0; dy <= 2; dy++ {
			for dz := -4; dz <= 4; dz++ {
				p := [3]int{pos[0] + dx, pos[1] + dy, pos[2] + dz}
				s, loaded := b.block(p)
				if !loaded {
					continue
				}
				kind := sculkBlockKindOf(s)
				if kind == sculkBlockSensor || kind == sculkBlockCalibratedSensor || kind == sculkBlockShrieker {
					count++
					if count > sculkCatalystMaxGrowthNeighbours {
						return false
					}
				}
			}
		}
	}
	return true
}

func (b *sculkBloom) distanceToCatalyst(pos [3]int) float64 {
	dx := float64(pos[0] - b.catalyst[0])
	dy := float64(pos[1] - b.catalyst[1])
	dz := float64(pos[2] - b.catalyst[2])
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

// sculkBlockCharge 对应 SculkBlock.attemptUseCharge。
func (b *sculkBloom) sculkBlockCharge(pos [3]int, charge int) int {
	if charge == 0 || b.s.nextInt(sculkCatalystChargeDecayRate) != 0 {
		return charge
	}
	distance := b.distanceToCatalyst(pos)
	within := distance < sculkCatalystNoGrowthRadius
	if within || !b.canPlaceGrowth(pos) {
		if b.s.nextInt(sculkCatalystAdditionalDecayRate) != 0 {
			return charge
		}
		if within {
			return charge - 1
		}
		decayed := charge - sculkCatalystDecayPenalty(charge, distance)
		if decayed < 0 {
			return 0
		}
		return decayed
	}
	if b.s.nextInt(sculkCatalystGrowthSpawnCost) < charge {
		growthPos := [3]int{pos[0], pos[1] + 1, pos[2]}
		waterlogged := false
		if state, ok := b.block(growthPos); ok {
			waterlogged = isSculkWater(state)
		}
		if state, ok := sculkGrowthStateFor(b.s.nextInt(sculkCatalystShriekerPlacementRate), waterlogged); ok {
			b.setBlock(growthPos, state)
		}
	}
	charge -= sculkCatalystGrowthSpawnCost
	if charge < 0 {
		return 0
	}
	return charge
}

// movementPos 对应 ChargeCursor.getValidMovementPos：在 18 个非角落邻格中
// 随机选择一个 sculk/sculk_vein，且移动路径不被完整面阻挡；目标脉络必须有
// #sculk_replaceable 基底。
func (b *sculkBloom) movementPos(pos [3]int) ([3]int, bool) {
	order := b.shuffledDirections()
	for _, d1 := range order {
		for d2, dir2 := range sculkDirections {
			if d1 == d2 {
				continue
			}
			target := [3]int{pos[0] + sculkDirections[d1].dx + dir2.dx, pos[1] + sculkDirections[d1].dy + dir2.dy, pos[2] + sculkDirections[d1].dz + dir2.dz}
			if target == pos {
				continue
			}
			state, ok := b.block(target)
			if !ok {
				continue
			}
			kind := sculkBlockKindOf(state)
			if kind != sculkBlockSculk && kind != sculkBlockVein {
				continue
			}
			if !b.movementUnobstructed(pos, target) {
				continue
			}
			if kind == sculkBlockVein && !b.hasSubstrateAccess(target, state) {
				continue
			}
			return target, true
		}
	}
	return [3]int{}, false
}

func (b *sculkBloom) movementUnobstructed(from, to [3]int) bool {
	dx, dy, dz := to[0]-from[0], to[1]-from[1], to[2]-from[2]
	if absInt(dx)+absInt(dy)+absInt(dz) == 1 {
		return true
	}
	var dirsBuf [3]int
	dirs := dirsBuf[:0]
	if dx != 0 {
		dirs = append(dirs, 4+boolInt(dx > 0)) // west/east
	}
	if dy != 0 {
		dirs = append(dirs, boolInt(dy > 0)) // down/up
	}
	if dz != 0 {
		dirs = append(dirs, 2+boolInt(dz > 0)) // north/south
	}
	for _, dir := range dirs {
		d := sculkDirections[dir]
		n := [3]int{from[0] + d.dx, from[1] + d.dy, from[2] + d.dz}
		state, ok := b.block(n)
		if ok && b.s.faceSturdy(state, sculkDirectionName(sculkOpposite(dir))) {
			return false
		}
	}
	return true
}

func (b *sculkBloom) hasSubstrateAccess(pos [3]int, state uint16) bool {
	faces, _, ok := sculkVeinFaces(state)
	if !ok {
		return false
	}
	for i, d := range sculkDirections {
		if !faces[i] {
			continue
		}
		n := [3]int{pos[0] + d.dx, pos[1] + d.dy, pos[2] + d.dz}
		neighbor, ok := b.block(n)
		if ok && registry.BlockTagContains("minecraft:sculk_replaceable", neighbor) {
			return true
		}
	}
	return false
}

// attemptSpreadVein 近似 SculkBehaviour 的三条分支：未移动过（facings=nil）
// 时在同一格铺脉络；已有朝向但非空（在脉络上）时不重复铺；在 sculk 方块上
// 时向周围铺脉络。
func (b *sculkBloom) attemptSpreadVein(pos [3]int, state *uint16, kind *sculkBlockKind) {
	if b.nilFaces {
		if *state != world.AirBlock && !r2107IsSculkWaterState(*state) {
			return
		}
		faces, any := b.veinFacesAt(pos)
		if !any || !b.putVein(pos, faces) {
			return
		}
		if updated, ok := b.block(pos); ok {
			*state = updated
			*kind = sculkBlockKindOf(updated)
		}
		return
	}
	if *kind == sculkBlockSculk {
		b.spreadVeinsAround(pos)
	}
}

// onDischarged 对应 SculkVeinBlock.onDischarged：脉络失去 charge 时移除朝向
// sculk 方块的面；没有剩余面时恢复为空气/水。
func (b *sculkBloom) onDischarged(pos [3]int, state uint16) {
	if sculkBlockKindOf(state) != sculkBlockVein {
		return
	}
	faces, waterlogged, ok := sculkVeinFaces(state)
	if !ok {
		return
	}
	changed := false
	for i, d := range sculkDirections {
		if !faces[i] {
			continue
		}
		n := [3]int{pos[0] + d.dx, pos[1] + d.dy, pos[2] + d.dz}
		neighbor, loaded := b.block(n)
		if loaded && sculkBlockKindOf(neighbor) == sculkBlockSculk {
			faces[i] = false
			changed = true
		}
	}
	if !changed {
		return
	}
	any := false
	for _, face := range faces {
		any = any || face
	}
	if !any {
		if waterlogged {
			if water, ok := fluidSourceState(waterBlockName); ok {
				b.setBlock(pos, water)
			}
			return
		}
		b.setBlock(pos, world.AirBlock)
		return
	}
	if updated, ok := sculkVeinStateFor(faces, waterlogged); ok {
		b.setBlock(pos, updated)
	}
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// run 推进一次 bloom。原版 cursor 每 tick 至多一步；这里同步执行，步数与
// 方块写入都受上限约束。
func (b *sculkBloom) run() {
	for step := 0; step < sculkBloomMaxSteps && b.charge > 0 && b.writes < sculkBloomMaxWrites; step++ {
		if b.update > 0 {
			b.update--
			continue
		}
		state, ok := b.block(b.pos)
		if !ok {
			break
		}
		kind := sculkBlockKindOf(state)
		b.attemptSpreadVein(b.pos, &state, &kind)
		switch kind {
		case sculkBlockVein:
			if b.attemptPlaceSculk(b.pos) {
				b.charge--
			} else if b.s.nextInt(sculkCatalystChargeDecayRate) == 0 {
				b.charge /= 2
			}
		case sculkBlockSculk:
			b.charge = b.sculkBlockCharge(b.pos, b.charge)
		default:
			// SculkBehaviour.DEFAULT.attemptUseCharge：decayDelay>0 时保留 charge。
			if b.decay <= 0 {
				b.charge = 0
			}
		}
		oldKind := kind
		if b.charge <= 0 {
			b.onDischarged(b.pos, state)
			break
		}
		if next, moved := b.movementPos(b.pos); moved {
			b.onDischarged(b.pos, state)
			b.pos = next
			state, _ = b.block(next)
			kind = sculkBlockKindOf(state)
		}
		b.nilFaces = false
		b.decay = sculkUpdateDecayDelay(oldKind, b.decay)
		b.update = 1
	}
}

// sculkUpdateDecayDelay 对应 SculkBehaviour.updateDecayDelay：只有默认行为
// 递减，sculk 方块与脉络重置为 1。
func sculkUpdateDecayDelay(kind sculkBlockKind, delay int) int {
	if kind == sculkBlockSculk || kind == sculkBlockVein {
		return 1
	}
	if delay > 0 {
		return delay - 1
	}
	return 0
}

// sculkCatalystChargeForMob 返回一次死亡转换的 sculk charge：原版经验奖励
// 的整数值（幼年生物 shouldDropExperience=false，不产生 charge）。
func sculkCatalystChargeForMob(kind mobKind, baby bool) int {
	if baby {
		return 0
	}
	xp := mobKinds[kind].experience
	if xp <= 0 {
		return 0
	}
	if xp > sculkCatalystMaxCharge {
		return sculkCatalystMaxCharge
	}
	return int(xp)
}

const (
	sculkMaxPendingCursors  = 1024 // 全局待推进游标上限
	sculkCursorMaxIdleTicks = 1200 // 未加载区块游标最大保留 tick（60s）
)

// sculkCursorRecord 是持久化的幽匿催发体传播游标状态。
type sculkCursorRecord struct {
	Dimension string `json:"dimension"`
	Catalyst  [3]int `json:"catalyst"`
	Pos       [3]int `json:"pos"`
	Charge    int    `json:"charge"`
	Update    int    `json:"update,omitempty"`
	Decay     int    `json:"decay,omitempty"`
	NilFaces  bool   `json:"nil_faces,omitempty"`
	IdleTicks int    `json:"idle_ticks,omitempty"`
}

func (s *Server) enqueueSculkCursor(rec sculkCursorRecord) {
	if rec.Charge <= 0 {
		return
	}
	if rec.Charge > sculkCatalystMaxCharge {
		rec.Charge = sculkCatalystMaxCharge
	}
	if _, ok := world.SectionIndex(rec.Pos[1]); !ok {
		return
	}
	s.sculkCursorsMu.Lock()
	if len(s.sculkCursors) < sculkMaxPendingCursors {
		s.sculkCursors = append(s.sculkCursors, rec)
	}
	s.sculkCursorsMu.Unlock()
}

func (s *Server) snapshotSculkCursors() []sculkCursorRecord {
	s.sculkCursorsMu.Lock()
	defer s.sculkCursorsMu.Unlock()
	if len(s.sculkCursors) == 0 {
		return nil
	}
	out := make([]sculkCursorRecord, len(s.sculkCursors))
	copy(out, s.sculkCursors)
	return out
}

func (s *Server) restoreSculkCursors(records []sculkCursorRecord) {
	s.sculkCursorsMu.Lock()
	s.sculkCursors = s.sculkCursors[:0]
	for _, rec := range records {
		if len(s.sculkCursors) >= sculkMaxPendingCursors {
			break
		}
		if rec.Charge <= 0 {
			continue
		}
		if rec.Charge > sculkCatalystMaxCharge {
			rec.Charge = sculkCatalystMaxCharge
		}
		if _, ok := world.SectionIndex(rec.Pos[1]); !ok {
			continue
		}
		if _, ok := world.ParseDimension(rec.Dimension); !ok {
			continue
		}
		if rec.Decay <= 0 {
			rec.Decay = 1
		}
		s.sculkCursors = append(s.sculkCursors, rec)
	}
	s.sculkCursorsMu.Unlock()
}

// tickSculkCatalystCursors 推进持久化/跨 tick 遗留的幽匿催发体游标。
func (s *Server) tickSculkCatalystCursors() {
	s.sculkCursorsMu.Lock()
	if len(s.sculkCursors) == 0 {
		s.sculkCursorsMu.Unlock()
		return
	}
	pending := s.sculkCursors
	s.sculkCursors = nil
	s.sculkCursorsMu.Unlock()

	remaining := pending[:0]
	for _, rec := range pending {
		dim, ok := world.ParseDimension(rec.Dimension)
		if !ok || rec.Charge <= 0 {
			continue
		}
		w := s.worldFor(dim)
		if w == nil || !w.ChunkLoaded(rec.Pos[0], rec.Pos[2]) {
			// 区块尚未加载时保留游标，超过 TTL 则丢弃防止长期泄漏。
			rec.IdleTicks++
			if rec.IdleTicks <= sculkCursorMaxIdleTicks {
				remaining = append(remaining, rec)
			}
			continue
		}
		rec.IdleTicks = 0
		decay := rec.Decay
		if decay <= 0 {
			decay = 1
		}
		b := sculkBloom{
			s: s, dim: dim, w: w, catalyst: rec.Catalyst, pos: rec.Pos,
			charge: rec.Charge, update: rec.Update, decay: decay, nilFaces: rec.NilFaces,
		}
		b.run()
		if b.charge > 0 {
			rec.Pos = b.pos
			rec.Charge = b.charge
			rec.Update = b.update
			rec.Decay = b.decay
			rec.NilFaces = b.nilFaces
			remaining = append(remaining, rec)
		}
	}
	if len(remaining) > 0 {
		s.sculkCursorsMu.Lock()
		avail := sculkMaxPendingCursors - len(s.sculkCursors)
		if avail > 0 {
			if len(remaining) > avail {
				remaining = remaining[:avail]
			}
			s.sculkCursors = append(s.sculkCursors, remaining...)
		}
		s.sculkCursorsMu.Unlock()
	}
}

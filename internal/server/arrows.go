//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 箭矢（骷髅的远程攻击）与爆炸（苦力怕）的实现。
//
// 箭矢是服务器控制的投射物实体：重力 + 阻力推进、逐轴方块碰撞、
// 命中玩家结算伤害，超时/命中/落地后移除。箭矢不持久化（重启后消失）。
//
// 爆炸为简化模型：球半径内的方块（跳过高抗性方块）直接销毁（无掉落），
// 半径 2 倍内的玩家按线性衰减受到伤害并被击退。

// arrowEntity 是一支飞行中的箭。字段由 Server.entityMu 保护。
type arrowEntity struct {
	ID   int32
	UUID [16]byte
	Dim  world.Dimension

	X, Y, Z          float64
	VelX, VelY, VelZ float64
	Damage           float32
	AgeTicks         int
	// OwnerID 是射出该箭的玩家实体 ID（0 = 生物/环境箭矢）。
	// 用于避免自伤、决定击杀经验归属。
	OwnerID int32
	// OwnerName 是射手玩家名（仅玩家箭矢）；用于命中后设置生物的
	// HurtBy 目标，让中立/敌对生物追打刚刚射箭的玩家。
	OwnerName string
	// ShooterMobID 是射出该箭的生物实体 ID（0 = 玩家/环境箭矢）。
	// 扫掠命中会跳过射手自身（箭矢生成在射手碰撞盒内）。
	ShooterMobID int32
	// Knockback 是冲击附魔等级（命中生物时额外击退）。
	Knockback int32
	// Flame 表示火焰附魔（命中时点燃目标 5 秒）。
	Flame bool
	// PotionID 是药箭/药水投射物携带的药水内容（0 = 普通箭/水瓶）；
	// N > 0 表示药水 ID N-1。
	PotionID int32
	// PoisonTicks 大于 0 时表示箭矢命中后施加 Poison I（等级 0）该 tick 数，
	// 取代 PotionID 的药水效果（PotionID 仍用于箭矢物品与元数据）。
	// 目前只有沼骸毒箭使用（见 boggedPoisonTicks）。
	PoisonTicks int32
	// WeaknessTicks 大于 0 时表示箭矢命中后施加 Weakness I（等级 0）
	// 该 tick 数；1.21.11 Parched.getArrow 给普通箭附加 600 tick。
	WeaknessTicks int32
	// TypeID 非 0 时覆盖箭矢实体类型（喷溅/滞留药水投射物）。
	TypeID int32
	// Spectral 标记光灵箭：命中生物/玩家时施加 200 tick Glowing。
	Spectral bool
	// Splash/Lingering 标记药水投射物，接触后碎裂而不是结算箭矢伤害。
	Splash    bool
	Lingering bool
	// ItemID 是投射物对应的物品（用于 Set Entity Data 的物品元数据）。
	ItemID int32
	// DamageName 是命中玩家时的死亡消息来源名（如 "a trident"）。
	DamageName string
	// NoDrop 为 true 时命中方块后不留下可拾取投射物（火球）。
	NoDrop bool
	// Explode 为 true 时命中后按恶魂火球结算爆炸而不是直接伤害。
	Explode bool
	// DragonFireball 标记末影龙火球：命中不爆炸、不破坏方块，只在命中点
	// 生成龙息区域云（由 dragon_breath.go 的 tickDragonBreath 结算）。
	DragonFireball bool
	// EnderPearl 为 true 时命中后把射手传送到落点并造成摔落伤害。
	EnderPearl bool
	// WindCharge 为 true 时命中玩家后施加风弹击退。
	WindCharge bool
	// WitherSkull 为 true 时命中玩家后施加凋零。
	WitherSkull bool
	// Snowball/Egg 标记玩家投掷的雪球/鸡蛋：命中不造成常规伤害
	// （雪球仅对烈焰人造成 3 点），鸡蛋有 1/8 概率生成幼年鸡。
	Snowball         bool
	Egg              bool
	ExperienceBottle bool
	// Firework 标记烟花火箭；寿命结束时播放爆炸粒子。
	Firework           bool
	FireworkLife       int
	FireworkExplosions []item.FireworkExplosion
	// FireworkAttachedPlayerID 非 0 表示滑翔烟花挂载到该玩家：实体位置
	// 每 tick 跟随玩家，寿命内不施加重力/碰撞，仅作客户端可见的挂载火箭。
	FireworkAttachedPlayerID int32
	// Piercing 是穿透箭可命中的实体总数上限（原版 pierce_level）；0 表示
	// 普通箭。弩的穿透等级 L 设为 L+1，因此可命中 L+1 个实体。
	Piercing int32
	// Pierced 是已经命中的实体数（生物与玩家共用）。
	Pierced int32
	// HitEntities 记录穿透箭已经命中的生物/玩家实体 ID，避免同一实体
	// 重复结算（对应原版 AbstractArrow.piercingIgnoreEntityIds）。
	HitEntities map[int32]struct{}
	// Loyalty/Impaling/Channeling 是三叉戟附魔；DealtDamage 标记已经命中过
	// 目标，忠诚三叉戟从此时开始返回。
	Loyalty     int32
	Impaling    int32
	Channeling  bool
	DealtDamage bool
	// ItemStack 是投射物对应的完整物品堆栈（保留附魔/组件），用于落地/忠诚
	// 返回时恢复；普通箭矢可为零值。
	ItemStack item.Stack
	// Returning 表示该投射物正在执行忠诚返回，跳过普通碰撞。
	Returning bool
	// Yaw/Pitch 是投射物的旋转（官方 Projectile.shoot 公式：由初速度推导，
	// yaw = atan2(vx, vz)、pitch = atan2(vy, 水平速度)，度）。原版服务端只在
	// shoot 时设置一次并在 Add Entity / Entity Position Sync 中沿用，客户端
	// 用它驱动箭矢模型朝向；发 0 会让真实客户端看到姿态错误的箭。
	Yaw   float32
	Pitch float32
	// Stuck 表示箭矢/三叉戟已插进方块（原版 inGround）：停止移动，等待
	// 玩家拾取或 StuckTicks 达到 1200 后静默消失（不生成掉落物）。
	// StuckBlock 是命中时插住的方块：箭的中心点通常停在方块边界外侧，
	// 沿命中速度方向偏移后才是被插入的方块。
	Stuck      bool
	StuckTicks int
	StuckBlock [3]int
	// DeflectedPlayerID 记录最近一次被盾牌偏转的玩家实体 ID：偏转后的箭
	// 仍从玩家碰撞盒内起步，在离开该玩家碰撞盒前忽略对该玩家的重复命中，
	// 避免同一支箭每 tick 反复触发格挡（原版依赖反射后的速度离开碰撞盒）。
	DeflectedPlayerID int32

	// Fishing 标记钓鱼浮标；FishingInWater 表示浮标已落入水体并开始等待。
	// FishingWait 是下一次咬钩的倒计时，FishingBite 是咬钩窗口剩余 tick，
	// FishingLure 是鱼饵附魔等级（每级减少 100 tick 等待）。
	// FishingLuck/FishingLure 在抛竿时从鱼竿捕获，收杆使用捕获值而不是
	// 当前手持鱼竿（原版 FishingHook 构造时读取 luck/lureSpeed）。
	// FishingFishAngle 是靠近阶段鱼群绕浮标游动的角度（原版 fishAngle，
	// 单位度）；FishingOnGround 近似原版 onGround，用于收杆耐久分档。
	Fishing             bool
	FishingInWater      bool
	FishingWait         int
	FishingApproach     int
	FishingBite         int
	FishingLure         int32
	FishingLuck         int32
	FishingFishAngle    float64
	FishingOnGround     bool
	FishingHookedItem   int32
	FishingHookedMob    int32
	FishingHookedPlayer int32
}

// explosionResistantBlocks 是爆炸不会摧毁的方块（与原版高爆炸抗性方块一致）。
var explosionResistantBlocks = map[string]bool{
	"minecraft:bedrock":              true,
	"minecraft:obsidian":             true,
	"minecraft:crying_obsidian":      true,
	"minecraft:ancient_debris":       true,
	"minecraft:respawn_anchor":       true,
	"minecraft:enchanting_table":     true,
	"minecraft:end_portal_frame":     true,
	"minecraft:end_portal":           true,
	"minecraft:nether_portal":        true,
	"minecraft:anvil":                true,
	"minecraft:netherite_block":      true,
	"minecraft:reinforced_deepslate": true,
}

const (
	explosionBlockResistant uint8 = 1 << 0
	explosionBlockTnt       uint8 = 1 << 1
)

var r2207ExplosionBlockFlagsLUT = sync.OnceValue(func() []uint8 {
	var maxState uint16
	mark := func(name string, flag uint8, table *[]uint8) {
		base, ok := registry.BlockStateIDs[name]
		if !ok {
			return
		}
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End >= r.Start {
			if table == nil {
				if r.End > maxState {
					maxState = r.End
				}
				return
			}
			for st := int(r.Start); st <= int(r.End); st++ {
				(*table)[st] |= flag
			}
			return
		}
		if table == nil {
			if base > maxState {
				maxState = base
			}
			return
		}
		(*table)[base] |= flag
	}
	for name := range explosionResistantBlocks {
		mark(name, explosionBlockResistant, nil)
	}
	mark(tntBlockName, explosionBlockTnt, nil)
	if maxState == 0 {
		return nil
	}
	table := make([]uint8, int(maxState)+1)
	for name := range explosionResistantBlocks {
		mark(name, explosionBlockResistant, &table)
	}
	mark(tntBlockName, explosionBlockTnt, &table)
	return table
})

func explosionBlockFlags(state uint16) uint8 {
	lut := r2207ExplosionBlockFlagsLUT()
	if int(state) < len(lut) {
		return lut[state]
	}
	return 0
}

// spawnArrow 创建一个飞行中的箭并广播 Add Entity。
// ownerID 为 0 表示生物/环境箭矢。
func (s *Server) spawnArrow(dim world.Dimension, x, y, z, vx, vy, vz float64,
	damage float32, ownerID int32, knockback int32, flame bool, potionID int32) *arrowEntity {
	return s.spawnProjectile(dim, x, y, z, vx, vy, vz, damage, ownerID, knockback, flame,
		potionID, 0, 0, "")
}

const maxArrows = 512

// spawnProjectile 创建箭矢/三叉戟投射物；typeID、itemID 非 0 时覆盖
// 实体类型并下发物品元数据，damageName 用于命中玩家的死亡消息。
func (s *Server) spawnProjectile(dim world.Dimension, x, y, z, vx, vy, vz float64,
	damage float32, ownerID int32, knockback int32, flame bool, potionID int32,
	typeID, itemID int32, damageName string) *arrowEntity {
	if s == nil || !s.arrowsEnabled {
		return nil
	}
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(vx) || !finiteFloat(vy) || !finiteFloat(vz) ||
		!finiteFloat(float64(damage)) {
		return nil
	}
	if itemID != 0 {
		if name, ok := registry.ItemName(itemID); ok && name == "minecraft:spectral_arrow" {
			typeID = s.spectralArrowTypeID
		}
	}
	yaw, pitch := projectileRotFromVelocity(vx, vy, vz)
	arrow := &arrowEntity{
		ID:         s.entityIDs.Add(1),
		UUID:       newEntityUUID(),
		Dim:        dim,
		X:          x,
		Y:          y,
		Z:          z,
		VelX:       vx,
		VelY:       vy,
		VelZ:       vz,
		Damage:     damage,
		OwnerID:    ownerID,
		Knockback:  knockback,
		Flame:      flame,
		PotionID:   potionID,
		TypeID:     typeID,
		Spectral:   typeID != 0 && typeID == s.spectralArrowTypeID,
		ItemID:     itemID,
		DamageName: damageName,
		Yaw:        yaw,
		Pitch:      pitch,
	}
	s.entityMu.Lock()
	if s.arrows == nil {
		s.arrows = make(map[int32]*arrowEntity)
	}
	if len(s.arrows) >= maxArrows {
		s.entityMu.Unlock()
		return nil
	}
	s.arrows[arrow.ID] = arrow
	targets := s.markTrackedNearbyLocked(dim, arrow.X, arrow.Z, nil, arrow.ID)
	// 包体必须在同一把锁内构造：tickArrows 会在锁内推进 X/Y/Z/Vel，
	// 解锁后再读 arrow 字段会与后台 tick 形成数据竞争。
	add := s.arrowAddEntityPacket(arrow)
	metadata := s.arrowMetadataPackets(arrow)
	s.entityMu.Unlock()

	for _, player := range targets {
		player.tryWrite(add)
		for _, packet := range metadata {
			player.tryWrite(packet)
		}
	}
	return arrow
}

// arrowTypeIDFor 返回投射物使用的实体类型：药水投射物使用自身 TypeID，
// 普通箭矢回退到服务器解析的 arrowTypeID。
func (s *Server) arrowTypeIDFor(a *arrowEntity) int32 {
	if a.TypeID != 0 {
		return a.TypeID
	}
	return s.arrowTypeID
}

// projectileRotFromVelocity 按官方 Projectile.shoot 的旋转公式从初速度推导
// 朝向（客户端 jar/server jar 字节码核对）：yaw = atan2(vx, vz)、
// pitch = atan2(vy, 水平速度)，单位度。原版在 shoot 时设置一次并在 Add
// Entity 与 Entity Position Sync 中沿用。
func projectileRotFromVelocity(vx, vy, vz float64) (float32, float32) {
	horizontal := math.Sqrt(vx*vx + vz*vz)
	yaw := math.Atan2(vx, vz) * 180 / math.Pi
	pitch := math.Atan2(vy, horizontal) * 180 / math.Pi
	return float32(yaw), float32(pitch)
}

// sticksInGround 报告该投射物命中方块后是否插地（原版 AbstractArrow 家族
// 的 inGround 行为）：箭/光灵箭/三叉戟插地等待拾取；烟花/雪球/鸡蛋/药水/
// 火球/风弹等投射物命中即消失，浮标挂在方块上（独立路径）。spawnArrow 与
// 骷髅类箭矢 TypeID 为 0（由 arrowTypeIDFor 解析为箭）。
func (s *Server) sticksInGround(a *arrowEntity) bool {
	return a.TypeID == 0 || a.TypeID == s.arrowTypeID ||
		a.TypeID == s.spectralArrowTypeID || a.TypeID == s.tridentTypeID
}

// arrowGroundPickup 是插地箭矢被玩家拾取的锁外结算单元。
type arrowGroundPickup struct {
	player   *session
	arrowID  int32
	dim      world.Dimension
	x, y, z  float64
	potionID int32
	itemID   int32
	stack    item.Stack
}

// arrowAddEntityPacket 编码投射物的 Add Entity 包。
func (s *Server) arrowAddEntityPacket(a *arrowEntity) []byte {
	return protocol.EncodeAddEntity(a.ID, a.UUID, s.arrowTypeIDFor(a),
		a.X, a.Y, a.Z, a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch)
}

// throwableItemStackTypeID 报告该实体类型的元数据索引 8 是否为
// DATA_ITEM_STACK（item_stack）：1.21.11 的 ThrowableItemProjectile 家族
// （喷溅/滞留药水、雪球、鸡蛋、末影珍珠、附魔之瓶）与烟花火箭
// （官方客户端 jar 反射导出）。
func (s *Server) throwableItemStackTypeID(typeID int32) bool {
	return typeID != 0 && (typeID == s.splashPotionTypeID ||
		typeID == s.lingeringPotionTypeID ||
		typeID == s.snowballTypeID ||
		typeID == s.eggTypeID ||
		typeID == s.experienceBottleTypeID ||
		typeID == s.enderPearlTypeID ||
		typeID == s.fireworkRocketTypeID)
}

// arrowMetadataPackets 返回投射物需要的初始元数据（药水颜色与携带物品）。
//
// 1.21.11 各投射物实体类型的索引 8 语义不同（官方客户端 jar 反射导出）：
//   - ThrowableItemProjectile 家族与烟花火箭：索引 8 = DATA_ITEM_STACK
//     （item_stack）；
//   - AbstractArrow 家族（箭/光灵箭/三叉戟）：索引 8 = ID_FLAGS（Byte），
//     向它发送 item_stack 会让真实客户端报网络协议错误断线（与 issue 52/57
//     同类问题）。三叉戟的附魔信息由投掷方补发 ID_LOYALTY(11)/ID_FOIL(12)。
//   - SpectralArrow 没有自己的同步字段，无需元数据。
//
// 药水箭（普通箭实体，玩家弓/骷髅/沼骸）走 Arrow.ID_EFFECT_COLOR
// （索引 11，INT）：原版在 setPotionContents 时写入
// PotionContents.getColor()（见 registry.PotionColor），客户端据此渲染
// 药水箭的着色贴图；普通箭不发（默认 -1）。
//
// item_stack 只对索引 8 确实是 item_stack 的类型白名单发送；未知类型不
// 发送，宁可少一个物品显示也不能让客户端断线。
func (s *Server) arrowMetadataPackets(a *arrowEntity) [][]byte {
	var packets [][]byte
	if a.Stuck {
		// 插地箭矢：迟到跟踪的玩家需要 IN_GROUND（索引 10），否则客户端
		// 会把插着的箭渲染成飞行状态。
		packets = append(packets, protocol.EncodeEntityMetadataBool(
			a.ID, protocol.EntityMetadataArrowInGroundIndex, true))
	}
	if a.PotionID > 0 && (a.TypeID == 0 || a.TypeID == s.arrowTypeID) {
		if color := registry.PotionColor(a.PotionID - 1); color != 0 {
			packets = append(packets, protocol.EncodeEntityMetadataVarInt(
				a.ID, protocol.EntityMetadataArrowEffectColorIndex, color))
		}
	}
	if a.ItemID != 0 && s.throwableItemStackTypeID(a.TypeID) {
		stack := item.Stack{ItemID: a.ItemID, Count: 1, PotionID: a.PotionID}
		if a.Firework && !a.ItemStack.IsEmpty() {
			stack = a.ItemStack
			stack.Count = 1
		}
		packets = append(packets, protocol.EncodeEntityMetadataItem(a.ID, stack.AppendSlot(nil)))
	}
	return packets
}

// fireArrow 生成一支由骷髅射出的箭，并广播生成包与射击音效。
func (s *Server) fireArrow(p pendingArrow) {
	if s == nil || !finiteFloat(p.x) || !finiteFloat(p.y) || !finiteFloat(p.z) ||
		!finiteFloat(p.targetX) || !finiteFloat(p.targetY) || !finiteFloat(p.targetZ) ||
		!finiteFloat(p.speed) || !finiteFloat(p.spread) || !finiteFloat(float64(p.damage)) {
		return
	}
	dx, dy, dz := p.targetX-p.x, p.targetY-p.y, p.targetZ-p.z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance < 1e-3 {
		distance = 1e-3
	}
	speed := skeletonArrowSpeed
	if p.speed > 0 {
		speed = p.speed
	}
	if p.spread > 0 {
		dx += float64(s.nextInt(2001)-1000) / 1000 * p.spread
		dy += float64(s.nextInt(2001)-1000) / 1000 * p.spread
		dz += float64(s.nextInt(2001)-1000) / 1000 * p.spread
		distance = math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance < 1e-3 {
			distance = 1e-3
		}
	}
	arrow := s.spawnProjectile(p.dim, p.x, p.y, p.z,
		dx/distance*speed, dy/distance*speed+0.08, dz/distance*speed,
		p.damage, 0, 0, p.flame, p.potionID, p.typeID, p.itemID, p.name)
	if arrow == nil {
		return
	}
	s.entityMu.Lock()
	arrow.ShooterMobID = p.mobID
	arrow.PoisonTicks = p.poisonTicks
	arrow.WeaknessTicks = p.weaknessTicks
	arrow.NoDrop = p.noDrop
	arrow.Explode = p.explode
	arrow.WindCharge = p.windCharge
	arrow.WitherSkull = p.witherSkull
	soundX, soundZ := arrow.X, arrow.Z
	s.entityMu.Unlock()
	s.broadcastToNearby(p.dim,
		protocol.EncodeEntitySoundEffect(s.soundArrowShoot, protocol.SoundCategoryHostile, p.mobID, 1, 1.2, 0),
		soundX, soundZ, s.playerSnapshot())
}

// segmentIntersectsBox 报告线段 (x0,y0,z0)-(x1,y1,z1) 是否与轴对齐盒相交
// （slab 方法）。用于箭矢的扫掠命中判定：箭速可达 3 格/tick，只在终点
// 检测会直接穿过 0.6 格宽的生物。
func segmentIntersectsBox(x0, y0, z0, x1, y1, z1 float64, box world.Box) bool {
	tmin, tmax := 0.0, 1.0

	dx := x1 - x0
	if dx > -1e-12 && dx < 1e-12 {
		if x0 < box.MinX || x0 > box.MaxX {
			return false
		}
	} else {
		inv := 1.0 / dx
		t1 := (box.MinX - x0) * inv
		t2 := (box.MaxX - x0) * inv
		if dx < 0 {
			t1, t2 = t2, t1
		}
		if t1 > tmin {
			tmin = t1
		}
		if t2 < tmax {
			tmax = t2
		}
		if tmin > tmax {
			return false
		}
	}

	dy := y1 - y0
	if dy > -1e-12 && dy < 1e-12 {
		if y0 < box.MinY || y0 > box.MaxY {
			return false
		}
	} else {
		inv := 1.0 / dy
		t1 := (box.MinY - y0) * inv
		t2 := (box.MaxY - y0) * inv
		if dy < 0 {
			t1, t2 = t2, t1
		}
		if t1 > tmin {
			tmin = t1
		}
		if t2 < tmax {
			tmax = t2
		}
		if tmin > tmax {
			return false
		}
	}

	dz := z1 - z0
	if dz > -1e-12 && dz < 1e-12 {
		return z0 >= box.MinZ && z0 <= box.MaxZ
	}
	inv := 1.0 / dz
	t1 := (box.MinZ - z0) * inv
	t2 := (box.MaxZ - z0) * inv
	if dz < 0 {
		t1, t2 = t2, t1
	}
	if t1 > tmin {
		tmin = t1
	}
	if t2 < tmax {
		tmax = t2
	}
	return tmin <= tmax
}

// clipSlab 用一条轴上的区间裁剪参数区间 [tmin, tmax]。
func clipSlab(d, origin, minValue, maxValue float64, tmin, tmax *float64) bool {
	if math.Abs(d) < 1e-12 {
		return origin >= minValue && origin <= maxValue
	}
	inv := 1.0 / d
	t1 := (minValue - origin) * inv
	t2 := (maxValue - origin) * inv
	if d < 0 {
		t1, t2 = t2, t1
	}
	if t1 > *tmin {
		*tmin = t1
	}
	if t2 < *tmax {
		*tmax = t2
	}
	return *tmin <= *tmax
}

// expandBox 返回盒向外扩张 radius 的副本。
func expandBox(box world.Box, radius float64) world.Box {
	return world.Box{
		MinX: box.MinX - radius, MinY: box.MinY - radius, MinZ: box.MinZ - radius,
		MaxX: box.MaxX + radius, MaxY: box.MaxY + radius, MaxZ: box.MaxZ + radius,
	}
}

// arrowHit 是一次待结算的箭矢玩家命中（位置为命中瞬间的快照）。
type arrowHit struct {
	player           *session
	ownerID          int32
	damage           float32
	x, y, z          float64
	srcX, srcY, srcZ float64
	// velX/velZ 是命中时的水平速度（用于计算击退方向）；
	// knockback 是冲击（punch）附魔等级。
	velX          float64
	velZ          float64
	knockback     int32
	flame         bool
	potionID      int32
	poisonTicks   int32
	weaknessTicks int32
	name          string
	wind          bool
	wither        bool
	spectral      bool
	// pierce 是穿透附魔的命中实体上限（原版 pierce_level，0 表示普通箭）；
	// 大于 0 的箭矢无视盾牌（见 applyArrowPlayerHit）。
	pierce int32
	// shieldDeflected 表示该命中已在锁内判定为盾牌偏转：箭矢保留并按原版
	// 反弹速度继续飞行，后续只结算盾牌耐久/音效，不走命中附加效果。
	shieldDeflected bool
}

// arrowMobHit 是一次待结算的箭矢生物命中（env 持锁时收集，解锁后广播/掉落）。
type arrowMobHit struct {
	env         mobEnvironment
	ownerPlayer bool
	ownerID     int32
	potionID    int32
	// musicDisc 表示被骷髅类生物射死的苦力怕应额外掉落唱片。
	musicDisc bool
}

// creeperMusicDiscs 是 1.21.11 creeper_drop_music_discs 物品标签。
var creeperMusicDiscs = [...]string{
	"minecraft:music_disc_13", "minecraft:music_disc_cat", "minecraft:music_disc_blocks",
	"minecraft:music_disc_chirp", "minecraft:music_disc_far", "minecraft:music_disc_mall",
	"minecraft:music_disc_mellohi", "minecraft:music_disc_stal", "minecraft:music_disc_strad",
	"minecraft:music_disc_ward", "minecraft:music_disc_11", "minecraft:music_disc_wait",
}

// boggedPoisonTicks 是沼骸毒箭施加的中毒时长（tick）。
// 原版沼骸在箭矢实体上附加 Poison I 4 秒（Minecraft Wiki・Bogged：
// "Poison for 4 seconds, dealing 3 damage total"），与毒药水本身
// 45 秒（PotionPoison 注册表时长）不同。
const boggedPoisonTicks = 4 * 20

// strayArrowPoisonTicks 返回怪物箭矢命中时附加中毒的时长（0 = 不施加中毒）。
// 只有沼骸的箭附带中毒，普通骷髅/流浪者的箭不受影响。
func strayArrowPoisonTicks(kind mobKind) int32 {
	if kind == mobBogged {
		return boggedPoisonTicks
	}
	return 0
}

// parchedArrowWeaknessTicksFor 返回怪物箭矢命中时附加 Weakness 的时长。
// 1.21.11 Parched.getArrow 只给普通 Arrow 附加 Weakness I 600 tick；
// 其他骷髅类生物返回 0。
func parchedArrowWeaknessTicksFor(kind mobKind) int32 {
	if kind == mobParched {
		return parchedArrowWeaknessTicks
	}
	return 0
}

// parchedCanBeAffected 对应 1.21.11 Parched.canBeAffected：Parched 免疫
// Weakness，其余效果正常接受。
func parchedCanBeAffected(kind mobKind, effectID int32) bool {
	return kind != mobParched || effectID != registry.MobEffectWeakness
}

// parchedWeaknessPotion 报告 potionID 是否是只含 Weakness 的药水/药箭。
// 这类药水对 Parched 完全无效（Parched.canBeAffected 返回 false）。
func parchedWeaknessPotion(potionID int32) bool {
	return potionID == registry.PotionWeakness+1 || potionID == registry.PotionLongWeakness+1
}

// skeletonKind 报告生物是否属于 entity_type 标签 minecraft:skeletons
// （骷髅/流浪者/沼泽骸骨/凋灵骷髅；当前 gmcs 只实现这四种）。
func skeletonKind(kind mobKind) bool {
	switch kind {
	case mobSkeleton, mobStray, mobBogged, mobWitherSkeleton:
		return true
	}
	return false
}

// spawnCreeperMusicDisc 在苦力怕死亡位置随机掉落一张唱片。
func (s *Server) spawnCreeperMusicDisc(dim world.Dimension, x, y, z float64) {
	name := creeperMusicDiscs[s.nextRandom()%uint64(len(creeperMusicDiscs))]
	s.spawnMobLootItem(dim, x, y, z, name, 1)
}

// arrowDrop 是命中方块后留在世界中的箭（玩家可拾取）。
type arrowDrop struct {
	dim      world.Dimension
	x, y, z  float64
	potionID int32
	itemID   int32
	stack    item.Stack
}

// potionShatter 是一次喷溅药水碎裂（位置/药水内容在解锁后结算）。
type potionShatter struct {
	dim       world.Dimension
	x, y, z   float64
	potionID  int32
	lingering bool
}

// arrowRemoval 是一支待移除的箭（原因用于选择音效）。
type pearlTeleport struct {
	dim     world.Dimension
	x, y, z float64
	ownerID int32
}

type fireballExplosion struct {
	dim     world.Dimension
	x, y, z float64
}

type arrowRemoval struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	block   bool
	potion  bool
	trident bool
	// silent 为 true 时不播放箭矢命中/落地音效（钓鱼浮标等非箭投射物）。
	silent bool
}

// loyaltyReturn 是一支命中的忠诚三叉戟返回主人时待恢复的物品。
type loyaltyReturn struct {
	ownerID int32
	dim     world.Dimension
	x, y, z float64
	stack   item.Stack
}

// lightningStrike 是引雷三叉戟命中后待生成的闪电位置。
type lightningStrike struct {
	dim     world.Dimension
	x, y, z float64
	ownerID int32
}

// eggHatch 是投掷鸡蛋命中后待结算的孵化位置。
type eggHatch struct {
	dim     world.Dimension
	x, y, z float64
}

// experienceBottleBreak 是附魔之瓶命中后待结算的碎裂位置。
type experienceBottleBreak struct {
	dim     world.Dimension
	x, y, z float64
}

// tntArrowIgnite 是带火焰箭命中 TNT 方块后待点燃的坐标。
type tntArrowIgnite struct {
	dim     world.Dimension
	x, y, z int
}

// dripstoneProjectileBreak 是高速弹射物命中滴水石锥后待破坏的方块位置。
type dripstoneProjectileBreak struct {
	dim     world.Dimension
	x, y, z int
}

// windChargeBurst 是风弹命中命中点后待结算的范围击退事件。
// 原版 BreezeWindCharge.explode 半径为 3.0，damagesEntities=false，
// 只对范围内实体施加击退，不造成范围伤害；直接命中玩家仍为 1 点伤害。
type windChargeBurst struct {
	dim             world.Dimension
	x, y, z         float64
	excludePlayerID int32
}

// windPlayerKick 是风弹爆炸对玩家施加的 Set Entity Motion 请求。
type windPlayerKick struct {
	dim        world.Dimension
	player     *session
	vx, vy, vz float64
}

const (
	windChargeBurstRadius    = 3.0
	windChargeBurstKnockback = 1.2
	windChargeBurstRise      = 0.5
)

// arrowMove 是一条待广播的投射物位置同步包。
type arrowMove struct {
	dim    world.Dimension
	packet []byte
	x, z   float64
}

// fireworkBurst 是烟花火箭寿命结束时的爆炸伤害结算参数。
// 原版 FireworkRocketEntity：每个 FireworkExplosion 对中心 5 格内实体造成
// 带距离衰减的爆炸伤害（最多 5 点/爆炸），伤害类型为 fireworks，不破坏方块。
// gmcs 用 damage = 5 * (1 - distance/5) 近似，保留逐爆炸叠加。
type fireworkBurst struct {
	dim        world.Dimension
	x, y, z    float64
	ownerID    int32
	explosions int
}

// fireworkEffectExplosionCount 返回会实际造成伤害/效果的爆炸组件数量：
// 原版 FireworkExplosion.hasEffects 要求颜色、淡出颜色、尾迹或闪烁至少一项。
func fireworkEffectExplosionCount(explosions []item.FireworkExplosion) int {
	count := 0
	for _, explosion := range explosions {
		if len(explosion.Colors) > 0 || len(explosion.FadeColors) > 0 || explosion.Trail || explosion.Twinkle {
			count++
		}
	}
	return count
}

func fireworkBurstLineOfSight(w *world.World, bx, by, bz, tx, ty, tz, halfHeight float64) bool {
	if w == nil {
		return true
	}
	// 原版 FireworkRocketEntity.dealExplosionDamage 对目标脚底与身体中点两处做视线检测，任一畅通即命中。
	return attackPathClear(w, bx, by, bz, tx, ty+0.05, tz) ||
		attackPathClear(w, bx, by, bz, tx, ty+halfHeight, tz)
}

func (s *Server) damageFireworkBurst(burst fireworkBurst, players []*session) {
	const radius = 5.0
	const radiusSq = radius * radius
	if s == nil || burst.explosions <= 0 || !finiteFloat(burst.x) || !finiteFloat(burst.y) || !finiteFloat(burst.z) {
		return
	}
	explosions := burst.explosions
	if explosions > 100 {
		explosions = 100
	}
	// 原版 1.21.11 FireworkRocketEntity.dealExplosionDamage：
	// baseDamage = 5.0 + 2.0 * explosions（1 颗烟花之星最高 7 点，每多 1 颗 +2 点），
	// 按 (radius - distance) / radius 线性衰减，并附带向外爆炸击退。
	baseDamage := float32(5 + explosions*2)
	damageType := s.fireworkDamageTypeID
	if damageType == 0 {
		damageType = s.magicDamageTypeID
	}
	w := s.worldFor(burst.dim)
	// 生物：锁内扣血、施加爆炸击退并收集死亡结果（与爆炸伤害路径一致）。
	s.entityMu.Lock()
	type killed struct {
		dim     world.Dimension
		kind    mobKind
		baby    bool
		x, y, z float64
	}
	type knockPacket struct {
		x, z   float64
		packet []byte
	}
	var killsBuf [4]killed
	kills := killsBuf[:0]
	var knocksBuf [4]knockPacket
	knocks := knocksBuf[:0]
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != burst.dim {
			continue
		}
		halfHeight := float64(mobBodyHeight(m.Kind)) * 0.5
		dx, dy, dz := m.X-burst.x, m.Y+halfHeight-burst.y, m.Z-burst.z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq >= radiusSq {
			continue
		}
		distance := math.Sqrt(distSq)
		if !fireworkBurstLineOfSight(w, burst.x, burst.y, burst.z, m.X, m.Y, m.Z, halfHeight) {
			continue
		}
		scale := float32(1 - distance/radius)
		damage := baseDamage * scale
		if damage <= 0 {
			continue
		}
		m.Health -= damage
		if m.Health <= 0 {
			m.Health = 0
			m.Dead = true
			kills = append(kills, killed{dim: m.Dim, kind: m.Kind, baby: m.Baby, x: m.X, y: m.Y, z: m.Z})
		} else if packet := s.knockbackMob(m, burst.x, burst.z, 0.5*float64(scale)); packet != nil {
			knocks = append(knocks, knockPacket{x: m.X, z: m.Z, packet: packet})
		}
	}
	s.entityMu.Unlock()
	for _, knock := range knocks {
		s.broadcastToNearby(burst.dim, knock.packet, knock.x, knock.z, players)
	}
	for _, kill := range kills {
		sculkConsumed := s.dropMobLoot(kill.kind, kill.dim, kill.x, kill.y, kill.z, 0, kill.baby, burst.ownerID != 0)
		if sculkConsumed {
			if owner := s.playerByEntityID(burst.ownerID); owner != nil {
				advancementTriggerKillMobNearSculkCatalyst(s, owner, mobKinds[kill.kind].name)
			}
		}
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != burst.dim ||
			player.entityID == burst.ownerID || !player.canBeAttacked() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx, dy, dz := px-burst.x, py+0.9-burst.y, pz-burst.z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq >= radiusSq {
			continue
		}
		distance := math.Sqrt(distSq)
		if !fireworkBurstLineOfSight(w, burst.x, burst.y, burst.z, px, py, pz, 0.9) {
			continue
		}
		scale := float32(1 - distance/radius)
		damage := baseDamage * scale
		if damage <= 0 {
			continue
		}
		position := [3]float64{burst.x, burst.y, burst.z}
		if !s.damagePlayer(player, damage, "fireworks", 0, damageType, &position) {
			continue
		}
		knockX, knockZ := dx, dz
		norm := math.Sqrt(knockX*knockX + knockZ*knockZ)
		if norm < 1e-3 {
			knockX, knockZ, norm = 0, 1, 1
		}
		kb := 0.5 * float64(scale)
		player.tryWrite(protocol.EncodeEntityVelocity(player.entityID,
			(knockX/norm)*kb, kb*0.5, (knockZ/norm)*kb))
	}
}

var (
	r2207WindBurstSoundID = sync.OnceValue(func() (id int32) {
		id, _ = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.wind_charge.wind_burst")
		return id
	})
	r2207GustEmitterLargeID = sync.OnceValue(func() (id int32) {
		id, _ = registry.StaticEntryID("minecraft:particle_type", "minecraft:gust_emitter_large")
		return id
	})
	r2207GustEmitterSmallID = sync.OnceValue(func() (id int32) {
		id, _ = registry.StaticEntryID("minecraft:particle_type", "minecraft:gust_emitter_small")
		return id
	})
)

// playWindChargeBurstEffects 广播风弹爆炸的原版音效与 gust 粒子（仅表现，
// 不参与伤害/击退结算）。
func (s *Server) playWindChargeBurstEffects(dim world.Dimension, x, y, z float64, players []*session) {
	if id := r2207WindBurstSoundID(); id != 0 {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(id, protocol.SoundCategoryBlock,
			x, y, z, 1, 1, 0), x, z, players)
	}
	if id := r2207GustEmitterLargeID(); id != 0 {
		s.broadcastToNearby(dim, protocol.EncodeLevelParticles(x, y, z, 0, 0, 0, 0, 1, id, false), x, z, players)
	}
	if id := r2207GustEmitterSmallID(); id != 0 {
		s.broadcastToNearby(dim, protocol.EncodeLevelParticles(x, y, z, 0.5, 0.5, 0.5, 0.1, 8, id, false), x, z, players)
	}
}

type r2404ArrowPlayerSnap struct {
	player        *session
	entityID      int32
	dim           world.Dimension
	x, y, z       float64
	canAttack     bool
	canPickGround bool
}

type r2009ArrowScratch struct {
	moves       []arrowMove
	removals    []arrowRemoval
	hits        []arrowHit
	mobHits     []arrowMobHit
	playerSnaps []r2404ArrowPlayerSnap
	liveMobs    []*mob
}

var r2009ArrowScratchPool = sync.Pool{
	New: func() any {
		return &r2009ArrowScratch{
			moves:       make([]arrowMove, 0, 16),
			removals:    make([]arrowRemoval, 0, 8),
			hits:        make([]arrowHit, 0, 4),
			mobHits:     make([]arrowMobHit, 0, 4),
			playerSnaps: make([]r2404ArrowPlayerSnap, 0, 16),
			liveMobs:    make([]*mob, 0, 64),
		}
	},
}

// tickArrows 推进全部箭矢：物理、方块碰撞、玩家命中与超时移除。
// 由 tick() 每帧调用。
func (s *Server) tickArrows(players []*session) {
	if !s.arrowsEnabled {
		return
	}
	s.entityMu.Lock()
	if len(s.arrows) == 0 {
		s.entityMu.Unlock()
		return
	}
	s.entityMu.Unlock()

	scratch := r2009ArrowScratchPool.Get().(*r2009ArrowScratch)
	moves := scratch.moves[:0]
	removals := scratch.removals[:0]
	hits := scratch.hits[:0]
	mobHits := scratch.mobHits[:0]
	playerSnaps := scratch.playerSnaps[:0]
	liveMobs := scratch.liveMobs[:0]
	liveMobsBuilt := false
	defer func() {
		clear(moves)
		clear(hits)
		clear(mobHits)
		clear(playerSnaps)
		clear(liveMobs)
		scratch.moves = moves[:0]
		scratch.removals = removals[:0]
		scratch.hits = hits[:0]
		scratch.mobHits = mobHits[:0]
		scratch.playerSnaps = playerSnaps[:0]
		scratch.liveMobs = liveMobs[:0]
		r2009ArrowScratchPool.Put(scratch)
	}()
	for _, player := range players {
		if player == nil {
			continue
		}
		dim := player.dimensionID()
		px, py, pz, _, _ := player.playerPosition()
		playerSnaps = append(playerSnaps, r2404ArrowPlayerSnap{
			player:        player,
			entityID:      player.entityID,
			dim:           dim,
			x:             px,
			y:             py,
			z:             pz,
			canAttack:     player.canBeAttacked(),
			canPickGround: !player.isDead() && player.gameModeID() != uint8(config.GameModeSpectator),
		})
	}
	s.entityMu.Lock()
	if len(s.arrows) == 0 {
		s.entityMu.Unlock()
		return
	}
	getLiveMobs := func() []*mob {
		if !liveMobsBuilt {
			liveMobsBuilt = true
			if len(s.mobs) > 0 {
				if cap(liveMobs) < len(s.mobs) {
					liveMobs = make([]*mob, 0, len(s.mobs))
				}
				for _, m := range s.mobs {
					if m != nil && !m.Dead {
						liveMobs = append(liveMobs, m)
					}
				}
			}
		}
		return liveMobs
	}
	var (
		tridentReturns         []fishingSound
		tridentStuckSounds     []fishingSound
		shatters               []potionShatter
		drops                  []arrowDrop
		explosions             []fireballExplosion
		pearls                 []pearlTeleport
		returns                []loyaltyReturn
		strikes                []lightningStrike
		eggHatches             []eggHatch
		experienceBottleBreaks []experienceBottleBreak
		tntArrowIgnites        []tntArrowIgnite
		dripstoneBreaks        []dripstoneProjectileBreak
		targetHits             []targetBlockHit
		groundPickups          []arrowGroundPickup
		vibrations             []vibrationEvent
		windBursts             []windChargeBurst
		windPlayerKicks        []windPlayerKick
		fireworkBursts         []fireworkBurst
		// zombieReinforcements 是箭矢命中僵尸家族时排队的增援请求；
		// entityMu 解锁后由 spawnZombieReinforcements 生成（与近战路径同机制）。
		zombieReinforcements []zombieReinforcement
	)

	var fishingSounds []fishingSound
	var fishingParticles []fishingParticle
	var (
		lastDim   world.Dimension
		lastWorld *world.World
		haveWorld bool
	)
	for id, a := range s.arrows {
		if a == nil {
			delete(s.arrows, id)
			continue
		}
		a.AgeTicks++
		if a.Fishing {
			s.tickFishingBobberLocked(a, players, &moves, &removals, &fishingSounds, &fishingParticles)
			continue
		}
		if a.Firework {
			expired := a.AgeTicks >= a.FireworkLife
			if a.FireworkAttachedPlayerID != 0 {
				var owner *session
				for _, candidate := range players {
					if candidate != nil && candidate.entityID == a.FireworkAttachedPlayerID {
						owner = candidate
						break
					}
				}
				if owner == nil || owner.isDead() || owner.dimensionID() != a.Dim || !owner.elytraGliding.Load() {
					expired = true
				} else {
					px, py, pz, _, _ := owner.playerPosition()
					a.X, a.Y, a.Z = px, py+0.5, pz
					a.VelX, a.VelY, a.VelZ = 0, 0, 0
				}
			}
			if expired {
				delete(s.arrows, id)
				removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, trident: a.TypeID == s.tridentTypeID})
				packet := protocol.EncodeExplosion(a.X, a.Y, a.Z, 0, 0, protocol.ParticleExplosion)
				s.broadcastToNearby(a.Dim, packet, a.X, a.Z, players)
				if effects := fireworkEffectExplosionCount(a.FireworkExplosions); effects > 0 {
					fireworkBursts = append(fireworkBursts, fireworkBurst{
						dim: a.Dim, x: a.X, y: a.Y, z: a.Z,
						ownerID: a.OwnerID, explosions: effects,
					})
				}
				continue
			}
			if a.FireworkAttachedPlayerID == 0 {
				a.VelY -= 0.04
				a.VelX *= 0.98
				a.VelY *= 0.98
				a.VelZ *= 0.98
				a.X += a.VelX
				a.Y += a.VelY
				a.Z += a.VelZ
			}
			moves = append(moves, arrowMove{
				dim: a.Dim,
				packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
					a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
				x: a.X, z: a.Z,
			})
			continue
		}
		// 忠诚三叉戟命中后飞回主人；返回途中跳过方块/实体碰撞。
		if a.Loyalty > 0 && a.DealtDamage {
			if !a.Returning && s.soundTridentReturn != 0 {
				tridentReturns = append(tridentReturns, fishingSound{
					dim: a.Dim, x: a.X, y: a.Y, z: a.Z,
					id: s.soundTridentReturn, volume: 1, pitch: 1,
				})
			}
			a.Returning = true
			owner := s.playerByEntityID(a.OwnerID)
			stack := a.ItemStack
			if stack.IsEmpty() && a.ItemID != 0 {
				stack = item.Stack{ItemID: a.ItemID, Count: 1}
			}
			if owner == nil || owner.isDead() || owner.dimensionID() != a.Dim {
				delete(s.arrows, id)
				removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, trident: a.TypeID == s.tridentTypeID})
				if !stack.IsEmpty() {
					returns = append(returns, loyaltyReturn{ownerID: a.OwnerID, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, stack: stack})
				}
				continue
			}
			ox, oy, oz, _, _ := owner.playerPosition()
			dx, dy, dz := ox-a.X, oy+0.5-a.Y, oz-a.Z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq < 1.0 {
				delete(s.arrows, id)
				removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, trident: a.TypeID == s.tridentTypeID})
				if !stack.IsEmpty() {
					returns = append(returns, loyaltyReturn{ownerID: a.OwnerID, dim: a.Dim, x: ox, y: oy, z: oz, stack: stack})
				}
				continue
			}
			distance := math.Sqrt(distSq)
			speed := 0.05 * float64(a.Loyalty)
			a.VelX, a.VelY, a.VelZ = dx/distance*speed, dy/distance*speed, dz/distance*speed
			a.X += a.VelX
			a.Y += a.VelY
			a.Z += a.VelZ
			moves = append(moves, arrowMove{
				dim: a.Dim,
				packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
					a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
				x: a.X, z: a.Z,
			})
			continue
		}
		// 插地箭矢（原版 inGround）：停止移动，等待玩家拾取或 1200 tick 后
		// 静默消失（原版 tickDespawn discard，不生成掉落物）；插着的方块
		// 变成空气时脱出并恢复下落。
		if a.Stuck {
			if !haveWorld || a.Dim != lastDim {
				lastDim = a.Dim
				lastWorld = s.worldFor(a.Dim)
				haveWorld = true
			}
			if w := lastWorld; w != nil &&
				w.BlockAtNoLoad(a.StuckBlock[0], a.StuckBlock[1], a.StuckBlock[2]) != 0 {
				a.StuckTicks++
				if a.StuckTicks >= arrowStuckDespawnTicks {
					delete(s.arrows, id)
					removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, silent: true, trident: a.TypeID == s.tridentTypeID})
					continue
				}
				// 原版 Player.aiStep 的拾取范围：玩家碰撞盒 inflate(1.0, 0.5, 1.0)。
				// 仅玩家射出的箭可拾取（OwnerID != 0 对应原版 Pickup.ALLOWED；
				// 骷髅/溺尸箭为 DISALLOWED）。
				if a.OwnerID != 0 {
					picked := false
					for i := range playerSnaps {
						ps := &playerSnaps[i]
						if !ps.canPickGround || ps.dim != a.Dim {
							continue
						}
						px, py, pz := ps.x, ps.y, ps.z
						if a.X < px-1.3 || a.X > px+1.3 || a.Z < pz-1.3 || a.Z > pz+1.3 ||
							a.Y < py-0.5 || a.Y > py+2.3 {
							continue
						}
						groundPickups = append(groundPickups, arrowGroundPickup{
							player: ps.player, arrowID: a.ID, dim: a.Dim,
							x: a.X, y: a.Y, z: a.Z,
							potionID: a.PotionID, itemID: a.ItemID, stack: a.ItemStack,
						})
						delete(s.arrows, id)
						removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, silent: true, trident: a.TypeID == s.tridentTypeID})
						picked = true
						break
					}
					if picked {
						continue
					}
				}
				continue
			}
			// 方块已消失：脱出（速度已在命中时清零，恢复自由落体）。
			a.Stuck = false
			a.StuckTicks = 0
		}
		if a.AgeTicks > arrowLifetimeTicks {
			delete(s.arrows, id)
			removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, trident: a.TypeID == s.tridentTypeID})
			continue
		}
		if !haveWorld || a.Dim != lastDim {
			lastDim = a.Dim
			lastWorld = s.worldFor(a.Dim)
			haveWorld = true
		}
		w := lastWorld
		if w == nil {
			continue
		}
		// 速度：重力 + 阻力。
		a.VelY -= arrowGravityPerTick
		a.VelX *= arrowDrag
		a.VelY *= arrowDrag
		a.VelZ *= arrowDrag

		startX, startY, startZ := a.X, a.Y, a.Z
		box := world.Box{
			MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
			MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15,
		}
		hitBlock := false
		if clipped := w.ClipMove(box, 1, a.VelY); clipped != a.VelY {
			a.Y += clipped
			hitBlock = true
		} else {
			a.Y += a.VelY
		}
		box.MinY, box.MaxY = a.Y-0.15, a.Y+0.15
		if clipped := w.ClipMove(box, 0, a.VelX); clipped != a.VelX {
			a.X += clipped
			hitBlock = true
		} else {
			a.X += a.VelX
		}
		box.MinX, box.MaxX = a.X-0.15, a.X+0.15
		if clipped := w.ClipMove(box, 2, a.VelZ); clipped != a.VelZ {
			a.Z += clipped
			hitBlock = true
		} else {
			a.Z += a.VelZ
		}

		segPadXZ := 0.3 + arrowHitRadius
		segMinX, segMaxX := min(startX, a.X)-segPadXZ, max(startX, a.X)+segPadXZ
		segMinZ, segMaxZ := min(startZ, a.Z)-segPadXZ, max(startZ, a.Z)+segPadXZ
		segMinY, segMaxY := min(startY, a.Y)-arrowHitRadius, max(startY, a.Y)+arrowHitRadius

		// 喷溅/滞留药水：接触方块、生物或玩家后碎裂，不结算箭矢伤害。
		if a.Splash || a.Lingering {
			shatter := hitBlock || a.Y < float64(world.WorldMinY)-16
			if !shatter {
				for _, m := range getLiveMobs() {
					if m.Dim != a.Dim || m.Dead {
						continue
					}
					if m.X < segMinX || m.X > segMaxX || m.Z < segMinZ || m.Z > segMaxZ || m.Y > segMaxY || m.Y+1.95 < segMinY {
						continue
					}
					if segmentIntersectsBox(startX, startY, startZ, a.X, a.Y, a.Z,
						expandBox(mobBox(m.X, m.Y, m.Z), arrowHitRadius)) {
						shatter = true
						break
					}
				}
			}
			if !shatter {
				for i := range playerSnaps {
					ps := &playerSnaps[i]
					if ps.dim != a.Dim || !ps.canAttack || ps.entityID == a.OwnerID {
						continue
					}
					px, py, pz := ps.x, ps.y, ps.z
					if px < segMinX || px > segMaxX || pz < segMinZ || pz > segMaxZ ||
						py+1.8 < segMinY || py > segMaxY {
						continue
					}
					if segmentIntersectsBox(startX, startY, startZ, a.X, a.Y, a.Z,
						expandBox(playerBox(px, py, pz), arrowHitRadius)) {
						shatter = true
						break
					}
				}
			}
			if shatter {
				delete(s.arrows, id)
				removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, potion: true, trident: a.TypeID == s.tridentTypeID})
				if a.Splash || a.Lingering {
					shatters = append(shatters, potionShatter{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, potionID: a.PotionID, lingering: a.Lingering})
				}
				vibrations = append(vibrations, vibrationEvent{
					dim: a.Dim, x: a.X, y: a.Y, z: a.Z, kind: vibrationProjectileLand,
				})
				continue
			}
			if a.X != startX || a.Y != startY || a.Z != startZ {
				moves = append(moves, arrowMove{
					dim: a.Dim,
					packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
						a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
					x: a.X, z: a.Z,
				})
			}
			continue
		}

		// 标靶：只在此处（非喷溅/滞留药水路径）结算弹射物对方块的命中，
		// 实际方块与计划刻写入在解锁后执行（避免持 entityMu 时广播包）。
		if hitBlock {
			if hit, ok := projectileTargetHit(w, startX, startY, startZ, a.X, a.Y, a.Z); ok {
				targetHits = append(targetHits, hit)
			}
		}

		// 生物命中（在玩家之前检查；跳过死亡生物）。
		hitMob := false
		for _, m := range getLiveMobs() {
			if m.Dim != a.Dim || m.Dead || m.ID == a.ShooterMobID {
				continue
			}
			if m.X < segMinX || m.X > segMaxX || m.Z < segMinZ || m.Z > segMaxZ || m.Y > segMaxY || m.Y+1.95 < segMinY {
				continue
			}
			box := expandBox(mobBox(m.X, m.Y, m.Z), arrowHitRadius)
			if !segmentIntersectsBox(startX, startY, startZ, a.X, a.Y, a.Z, box) {
				continue
			}
			if a.Piercing > 0 && a.HitEntities != nil {
				if _, seen := a.HitEntities[m.ID]; seen {
					continue
				}
			}
			if a.DragonFireball {
				hitMob = true
				break
			}
			if a.Explode {
				explosions = append(explosions, fireballExplosion{dim: a.Dim, x: a.X, y: a.Y, z: a.Z})
				hitMob = true
				break
			}
			if a.EnderPearl {
				hitMob = true
				break
			}
			if m.Kind == mobBreeze {
				// 原版 Breeze.deflection：反弹所有弹射物，反转速度并将归属改为旋风人自身，不受伤害。
				a.VelX, a.VelY, a.VelZ = -a.VelX, -a.VelY, -a.VelZ
				a.X, a.Y, a.Z = startX, startY, startZ
				a.ShooterMobID = m.ID
				a.OwnerID = 0
				a.OwnerName = ""
				a.NoDrop = true
				break
			}
			a.DealtDamage = true
			damage := a.Damage
			if a.Snowball {
				// 原版 ThrownSnowball：只对烈焰人造成 3 点伤害，其余目标 0 点
				// （仍走 hurt 流程触发受伤动画/仇恨）。
				damage = 0
				if m.Kind == mobBlaze {
					damage = 3
				}
			} else if a.Egg || a.ExperienceBottle {
				damage = 0
			}
			if a.Impaling > 0 {
				if typeID, ok := s.mobTypeIDs[m.Kind]; ok &&
					registry.EntityTypeInTag("minecraft:sensitive_to_impaling", typeID) {
					damage += 2.5 * float32(a.Impaling)
				}
			}
			env := mobEnvironment{dim: a.Dim, kind: m.Kind, x: m.X, z: m.Z}
			if s.damageMob(m, damage, s.arrowDamageTypeID, &env) {
				// 原版 AbstractArrow.onHitEntity：命中成功且 pierce_level <= 0
				// 时递增目标的 DATA_ARROW_COUNT_ID（插箭视觉），同步元数据。
				if a.Piercing <= 0 && s.sticksInGround(a) {
					m.ArrowCount++
					env.packets = append(env.packets, protocol.EncodeEntityMetadataVarInt(
						m.ID, protocol.EntityMetadataArrowCountIndex, m.ArrowCount))
				}
				// 监守者被玩家投掷物（箭/三叉戟/雪球等）命中：原版
				// Warden.hurtServer 会把玩家伤害源的愤怒提高到 150（与近战
				// 路径一致）。OwnerID 非 0 即玩家发射的投射物。
				if m.Kind == mobWarden && !m.Dead && a.OwnerID != 0 {
					m.WardenAnger = 150
				}
				if a.OwnerName != "" {
					// 死亡时也保留射手名：袭击队长击杀奖励读取 HurtByName
					// （原版 getKillCredit 同样保留玩家伤害来源）。
					m.HurtByName = a.OwnerName
					m.HurtByTicks = 200
					if !m.Dead {
						s.alertZombieGroupLocked(m, a.OwnerName)
					}
					// 僵尸被玩家箭矢命中：沿用 Zombie.hurtServer 的困难难度
					// 增援判定；锁内只排队，解锁后生成（见下方
					// spawnZombieReinforcements）。
					if zombieFamily(m.Kind) {
						zombieReinforcements = append(zombieReinforcements,
							s.zombieReinforcementLocked(m, a.OwnerName)...)
					}
				}
				if a.ShooterMobID != 0 && !m.Dead {
					if shooter := s.mobs[a.ShooterMobID]; shooter != nil {
						m.HurtByMobID = shooter.ID
						m.HurtByMobTicks = 200
					}
				}
				if a.PoisonTicks > 0 && !m.Dead {
					// 沼骸毒箭：固定 4 秒中毒 I，不套用毒药水的 45 秒。
					applyMobEffectInstance(&m.Effects, registry.MobEffectPoison, a.PoisonTicks, 0)
					env.packets = append(env.packets,
						mobEffectPacket(m.ID, registry.MobEffectPoison, m.Effects[registry.MobEffectPoison]))
				} else if a.PotionID > 0 {
					if m.Kind != mobParched || !parchedWeaknessPotion(a.PotionID) {
						s.applyPotionToMobLocked(m, a.PotionID, &env)
					}
				}
				if a.WeaknessTicks > 0 && !m.Dead && parchedCanBeAffected(m.Kind, registry.MobEffectWeakness) {
					applyMobEffectInstance(&m.Effects, registry.MobEffectWeakness, a.WeaknessTicks, 0)
					env.packets = append(env.packets,
						mobEffectPacket(m.ID, registry.MobEffectWeakness, m.Effects[registry.MobEffectWeakness]))
				}
				if a.Spectral && !m.Dead {
					applyMobEffectInstance(&m.Effects, registry.MobEffectGlowing, 200, 0)
					instance := m.Effects[registry.MobEffectGlowing]
					env.packets = append(env.packets, mobEffectPacket(m.ID, registry.MobEffectGlowing, instance))
					m.Glowing = true
					env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, 0, mobSharedFlags(m)))
				}
				// 被动生物中箭后逃跑（原版 PanicGoal 由 hurt 设置 hurtBy）。
				if mobKinds[m.Kind].passive && !m.Dead {
					m.PanicTicks = mobPanicTicks
					m.PanicX, m.PanicZ = a.X, a.Z
				}
				if a.Flame && !m.Dead {
					if m.FireTicks < arrowFlameTicks {
						m.FireTicks = arrowFlameTicks
					}
				}
				if a.Knockback > 0 && !m.Dead {
					if packet := s.knockbackMob(m, m.X-a.VelX, m.Z-a.VelZ,
						mobKnockback+0.5*float64(a.Knockback)); packet != nil {
						env.packets = append(env.packets, packet)
					}
				}
				musicDisc := false
				if m.Kind == mobCreeper && a.ShooterMobID != 0 {
					if shooter := s.mobs[a.ShooterMobID]; shooter != nil && skeletonKind(shooter.Kind) {
						musicDisc = true
					}
				}
				mobHits = append(mobHits, arrowMobHit{
					env: env, ownerPlayer: a.OwnerID != 0, ownerID: a.OwnerID,
					potionID: a.PotionID, musicDisc: musicDisc,
				})
				if a.Piercing > 0 {
					if a.HitEntities == nil {
						a.HitEntities = make(map[int32]struct{}, a.Piercing)
					}
					a.HitEntities[m.ID] = struct{}{}
					a.Pierced++
					hitMob = true
					if a.Pierced >= a.Piercing {
						break
					}
					continue
				}
			} else if a.Piercing > 0 {
				continue
			}
			hitMob = true
			break
		}

		// 玩家命中（同维度，扩张碰撞盒包含箭尖；跳过射手本人）。
		hitPlayer := false
		hitPlayerEntityID := int32(0)
		shieldDeflected := false
		if !hitMob {
			// 偏转后的箭仍在目标碰撞盒内起步：离开该玩家碰撞盒前忽略对
			// 其的重复命中；一旦当前扫掠线段不再与目标相交则清除标记。
			if a.DeflectedPlayerID != 0 {
				stillIntersecting := false
				for i := range playerSnaps {
					ps := &playerSnaps[i]
					if ps.entityID != a.DeflectedPlayerID || ps.dim != a.Dim {
						continue
					}
					stillIntersecting = segmentIntersectsBox(startX, startY, startZ, a.X, a.Y, a.Z,
						expandBox(playerBox(ps.x, ps.y, ps.z), arrowHitRadius))
					break
				}
				if !stillIntersecting {
					a.DeflectedPlayerID = 0
				}
			}
			for i := range playerSnaps {
				ps := &playerSnaps[i]
				if ps.dim != a.Dim || !ps.canAttack || ps.entityID == a.OwnerID {
					continue
				}
				if ps.entityID == a.DeflectedPlayerID {
					continue
				}
				if a.Piercing > 0 && a.HitEntities != nil {
					if _, seen := a.HitEntities[ps.entityID]; seen {
						continue
					}
				}
				player := ps.player
				px, py, pz := ps.x, ps.y, ps.z
				if px < segMinX || px > segMaxX || pz < segMinZ || pz > segMaxZ ||
					py+1.8 < segMinY || py > segMaxY {
					continue
				}
				box := expandBox(playerBox(px, py, pz), arrowHitRadius)
				if !segmentIntersectsBox(startX, startY, startZ, a.X, a.Y, a.Z, box) {
					continue
				}
				if a.DragonFireball {
					hitPlayer = true
					break
				}
				if a.Explode {
					explosions = append(explosions, fireballExplosion{dim: a.Dim, x: a.X, y: a.Y, z: a.Z})
					hitPlayer = true
					break
				}
				if a.EnderPearl {
					hitPlayer = true
					break
				}
				a.DealtDamage = true
				damage := a.Damage
				if a.Snowball || a.Egg || a.ExperienceBottle {
					damage = 0
				}
				srcX, srcY, srcZ := a.X-a.VelX, a.Y-a.VelY, a.Z-a.VelZ
				// 原版 AbstractArrow.onHitEntity：hurt 返回 false（盾牌完全
				// 格挡、pierce_level <= 0）时 Projectile.deflect(REVERSE)
				// 并按箭矢/三叉戟各自系数衰减速度；箭实体保留继续飞行，
				// 不递增插箭数也不施加火矢/药水等附加效果。
				if a.Piercing <= 0 && s.sticksInGround(a) && !a.WindCharge {
					sourcePosition := [3]float64{srcX, srcY, srcZ}
					if player.canBlockDamage(damage, s.arrowDamageTypeID, &sourcePosition) {
						hits = append(hits, arrowHit{
							player: player, ownerID: a.OwnerID, damage: damage, x: a.X, y: a.Y, z: a.Z,
							srcX: srcX, srcY: srcY, srcZ: srcZ,
							velX: a.VelX, velZ: a.VelZ, knockback: a.Knockback,
							flame: a.Flame, potionID: a.PotionID, poisonTicks: a.PoisonTicks,
							weaknessTicks: a.WeaknessTicks,
							name:          a.DamageName, wind: a.WindCharge, wither: a.WitherSkull,
							spectral: a.Spectral, pierce: a.Piercing, shieldDeflected: true,
						})
						s.deflectArrowFromShieldLocked(a, player.entityID)
						moves = append(moves, arrowMove{
							dim: a.Dim,
							packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
								a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
							x: a.X, z: a.Z,
						})
						shieldDeflected = true
						break
					}
				}
				hitPlayerEntityID = player.entityID
				hits = append(hits, arrowHit{
					player: player, ownerID: a.OwnerID, damage: damage, x: a.X, y: a.Y, z: a.Z,
					srcX: srcX, srcY: srcY, srcZ: srcZ,
					velX: a.VelX, velZ: a.VelZ, knockback: a.Knockback,
					flame: a.Flame, potionID: a.PotionID, poisonTicks: a.PoisonTicks,
					weaknessTicks: a.WeaknessTicks,
					name:          a.DamageName, wind: a.WindCharge, wither: a.WitherSkull,
					spectral: a.Spectral, pierce: a.Piercing,
				})
				if a.Piercing > 0 {
					// 原版 piercingIgnoreEntityIds 同样记录玩家；达到 pierce_level
					// 上限才移除，否则下一 tick 继续飞行。
					if a.HitEntities == nil {
						a.HitEntities = make(map[int32]struct{}, a.Piercing)
					}
					a.HitEntities[player.entityID] = struct{}{}
					a.Pierced++
					hitPlayer = true
					if a.Pierced >= a.Piercing {
						break
					}
					continue
				}
				hitPlayer = true
				break
			}
		}
		if shieldDeflected {
			// 偏转箭保留实体，位置/速度/朝向同步已加入 moves。
			continue
		}

		if hitMob || hitPlayer || hitBlock || a.Y < float64(world.WorldMinY)-16 {
			if a.WindCharge {
				windBursts = append(windBursts, windChargeBurst{
					dim: a.Dim, x: a.X, y: a.Y, z: a.Z,
					excludePlayerID: hitPlayerEntityID,
				})
			}
			if hitMob || hitPlayer || hitBlock {
				// 原版 Projectile.onHit 对方块与实体命中都发出 PROJECTILE_LAND。
				vibrations = append(vibrations, vibrationEvent{
					dim: a.Dim, x: a.X, y: a.Y, z: a.Z, kind: vibrationProjectileLand,
				})
			}
			a.DealtDamage = true
			if a.Egg {
				eggHatches = append(eggHatches, eggHatch{dim: a.Dim, x: a.X, y: a.Y, z: a.Z})
			}
			if a.ExperienceBottle {
				experienceBottleBreaks = append(experienceBottleBreaks,
					experienceBottleBreak{dim: a.Dim, x: a.X, y: a.Y, z: a.Z})
			}
			// F45：雪球命中碎片粒子；沿用现有的锁外粒子发送列表。
			if a.Snowball {
				if particle, ok := snowballHitParticleF45(a.Dim, a.X, a.Y, a.Z); ok {
					fishingParticles = append(fishingParticles, particle)
				}
			}
			speedSq := a.VelX*a.VelX + a.VelY*a.VelY + a.VelZ*a.VelZ
			var cachedFirstHit projectileBlockHit
			cachedFirstHitDone := false
			cachedFirstHitOK := false
			firstBlockHit := func() (projectileBlockHit, bool) {
				if !cachedFirstHitDone {
					cachedFirstHit, cachedFirstHitOK = projectileFirstBlockHit(w, startX, startY, startZ, a.X, a.Y, a.Z)
					cachedFirstHitDone = true
				}
				return cachedFirstHit, cachedFirstHitOK
			}
			if hitBlock && !hitMob && !hitPlayer && a.Flame {
				if hit, ok := firstBlockHit(); ok {
					tntArrowIgnites = append(tntArrowIgnites, tntArrowIgnite{
						dim: a.Dim, x: hit.pos[0], y: hit.pos[1], z: hit.pos[2],
					})
				}
			}
			// 原版 PointedDripstoneBlock.onProjectileHit：弹射物速度 > 0.6
			// 命中时直接破坏锥体并掉落。
			if hitBlock && !hitMob && !hitPlayer {
				if speedSq > 0.36 {
					if hit, ok := firstBlockHit(); ok {
						state := w.BlockAtNoLoad(hit.pos[0], hit.pos[1], hit.pos[2])
						if _, isDripstone := pointedDripstonePropertiesOf(state); isDripstone {
							dripstoneBreaks = append(dripstoneBreaks, dripstoneProjectileBreak{
								dim: a.Dim, x: hit.pos[0], y: hit.pos[1], z: hit.pos[2],
							})
						}
					}
				}
			}
			if a.Channeling && (hitMob || hitPlayer || hitBlock) {
				strikes = append(strikes, lightningStrike{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, ownerID: a.OwnerID})
			}
			if a.EnderPearl {
				pearls = append(pearls, pearlTeleport{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, ownerID: a.OwnerID})
			} else if hitBlock && !hitMob && !hitPlayer {
				if a.DragonFireball {
					// 命中方块：仅移除投射物，由 tickDragonBreath 生成龙息云。
				} else if a.Explode {
					explosions = append(explosions, fireballExplosion{dim: a.Dim, x: a.X, y: a.Y, z: a.Z})
				} else if s.sticksInGround(a) {
					// 原版 inGround：箭矢/三叉戟停在命中点，等待拾取或超时
					// 消失，而不是立即变成掉落物。IN_GROUND 元数据与终位在
					// 下一帧经 moves 下发；后续跟踪经 arrowMetadataPackets
					// 一并带上 IN_GROUND。
					a.Stuck = true
					a.StuckTicks = 0
					// 记录被插入的方块：沿命中速度方向偏移半格（箭中心停在
					// 方块边界外侧，顶面命中时 floor(中心) 是上方空气）。
					if speedSq > 1e-18 {
						speed := math.Sqrt(speedSq)
						a.StuckBlock = [3]int{
							int(math.Floor(a.X + a.VelX/speed*0.2)),
							int(math.Floor(a.Y + a.VelY/speed*0.2)),
							int(math.Floor(a.Z + a.VelZ/speed*0.2)),
						}
					} else {
						a.StuckBlock = [3]int{int(math.Floor(a.X)), int(math.Floor(a.Y)), int(math.Floor(a.Z))}
					}
					a.VelX, a.VelY, a.VelZ = 0, 0, 0
					moves = append(moves, arrowMove{
						dim: a.Dim,
						packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
							0, 0, 0, a.Yaw, a.Pitch, true),
						x: a.X, z: a.Z,
					}, arrowMove{
						dim:    a.Dim,
						packet: protocol.EncodeEntityMetadataBool(a.ID, protocol.EntityMetadataArrowInGroundIndex, true),
						x:      a.X, z: a.Z,
					})
					if a.TypeID == s.tridentTypeID && s.soundTridentHitGround != 0 {
						tridentStuckSounds = append(tridentStuckSounds, fishingSound{
							dim: a.Dim, x: a.X, y: a.Y, z: a.Z,
							id: s.soundTridentHitGround, volume: 1, pitch: 1,
						})
					}
				} else if !a.NoDrop {
					drops = append(drops, arrowDrop{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, potionID: a.PotionID, itemID: a.ItemID, stack: a.ItemStack})
				}
			}
			if a.Stuck {
				// 插地箭矢保留实体；本次命中的位置同步与元数据已入 moves。
				continue
			}
			// 穿透箭在命中数未达到上限时继续飞行（生物与玩家共用命中集合）。
			if !hitBlock && (hitMob || hitPlayer) && a.Piercing > 0 && a.Pierced < a.Piercing {
				// fall through to movement sync below
			} else {
				delete(s.arrows, id)
				removals = append(removals, arrowRemoval{id: id, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, block: hitBlock && !hitMob && !hitPlayer, trident: a.TypeID == s.tridentTypeID})
				continue
			}
		}
		if a.X != startX || a.Y != startY || a.Z != startZ {
			moves = append(moves, arrowMove{
				dim: a.Dim,
				packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
					a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
				x: a.X, z: a.Z,
			})
		}
	}
	// 风弹范围击退在锁内处理生物（knockbackMob 需持有 entityMu），
	// 玩家冲量在解锁后发送。
	const r2009WindRadiusSq = windChargeBurstRadius * windChargeBurstRadius
	for _, burst := range windBursts {
		for _, m := range s.mobs {
			if m == nil || m.Dead || m.Dim != burst.dim {
				continue
			}
			dx, dy, dz := m.X-burst.x, m.Y+mobEyeHeight-burst.y, m.Z-burst.z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq >= r2009WindRadiusSq || distSq < 1e-12 {
				continue
			}
			distance := math.Sqrt(distSq)
			factor := 1 - distance/windChargeBurstRadius
			horizontal := windChargeBurstKnockback * factor * math.Sqrt(dx*dx+dz*dz) / distance
			if packet := s.knockbackMob(m, burst.x, burst.z, horizontal); packet != nil {
				moves = append(moves, arrowMove{dim: burst.dim, packet: packet, x: m.X, z: m.Z})
			}
		}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.isDead() ||
				player.gameModeID() == uint8(config.GameModeSpectator) ||
				player.dimensionID() != burst.dim || player.entityID == burst.excludePlayerID {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			dx, dy, dz := px-burst.x, py+player.eyeHeight()-burst.y, pz-burst.z
			distSq := dx*dx + dy*dy + dz*dz
			if distSq >= r2009WindRadiusSq {
				continue
			}
			distance := math.Sqrt(distSq)
			if distance < 1e-6 {
				dx, dy, dz, distance = 0, 1, 0, 1
			}
			factor := 1 - distance/windChargeBurstRadius
			if factor <= 0 {
				continue
			}
			windPlayerKicks = append(windPlayerKicks, windPlayerKick{
				dim: burst.dim, player: player,
				vx: dx / distance * windChargeBurstKnockback * factor,
				vy: dy / distance * windChargeBurstRise * factor,
				vz: dz / distance * windChargeBurstKnockback * factor,
			})
		}
	}
	s.entityMu.Unlock()

	for _, kick := range windPlayerKicks {
		kick.player.tryWrite(protocol.EncodeEntityVelocity(kick.player.entityID, kick.vx, kick.vy, kick.vz))
	}
	for _, burst := range windBursts {
		s.playWindChargeBurstEffects(burst.dim, burst.x, burst.y, burst.z, players)
	}
	s.spawnZombieReinforcements(zombieReinforcements)
	for _, vibration := range vibrations {
		s.emitVibration(vibration.dim, vibration.x, vibration.y, vibration.z, vibration.kind)
	}
	for _, pearl := range pearls {
		if !s.insideBorder(pearl.x, pearl.z) {
			continue
		}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.isDead() ||
				player.entityID != pearl.ownerID || player.dimensionID() != pearl.dim {
				continue
			}
			player.teleportToPosition(pearl.x, pearl.y, pearl.z)
			position := [3]float64{pearl.x, pearl.y, pearl.z}
			s.damagePlayer(player, 5, "an ender pearl", 0, s.fallDamageTypeID, &position)
			if s.nextRandom()%100 < 5 {
				s.addMob(pearl.dim, mobEndermite, pearl.x, pearl.y, pearl.z)
			}
		}
	}
	for _, explosion := range explosions {
		s.explode(explosion.dim, explosion.x, explosion.y, explosion.z, 2, 1, "Ghast", false)
	}
	for _, burst := range fireworkBursts {
		s.damageFireworkBurst(burst, players)
	}
	for _, ret := range returns {
		owner := s.playerByEntityID(ret.ownerID)
		stack := ret.stack
		if owner != nil && !owner.isDead() && owner.dimensionID() == ret.dim && !stack.IsEmpty() {
			remaining, changed := owner.inventory.Add(stack)
			for _, slot := range changed {
				owner.syncInventorySlot(slot)
			}
			if remaining > 0 {
				stack.Count = remaining
				s.spawnItem(ret.dim, stack, ret.x, ret.y, ret.z, 0, 0.1, 0, itemPickupDelayPlayer)
			}
			continue
		}
		if !stack.IsEmpty() {
			s.spawnItem(ret.dim, stack, ret.x, ret.y, ret.z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
	}
	for _, strike := range strikes {
		s.strikeLightningAtPointOwned(strike.dim, strike.x, strike.y, strike.z, strike.ownerID)
	}
	for _, hatch := range eggHatches {
		s.hatchEgg(hatch.dim, hatch.x, hatch.y, hatch.z)
	}
	for _, bottle := range experienceBottleBreaks {
		s.breakExperienceBottle(bottle)
	}
	for _, ignite := range tntArrowIgnites {
		w := s.worldFor(ignite.dim)
		if w == nil {
			continue
		}
		if !isTntBlockState(w.BlockAtNoLoad(ignite.x, ignite.y, ignite.z)) {
			continue
		}
		s.primeTntBlock(ignite.dim, w, ignite.x, ignite.y, ignite.z)
	}
	for _, hit := range targetHits {
		s.applyTargetHit(hit)
	}
	for _, hit := range dripstoneBreaks {
		w := s.worldFor(hit.dim)
		if w == nil {
			continue
		}
		state := w.BlockAtNoLoad(hit.x, hit.y, hit.z)
		if _, ok := pointedDripstonePropertiesOf(state); !ok {
			continue
		}
		s.removeUnsupportedBlock(w, hit.dim, hit.x, hit.y, hit.z, state)
	}
	for _, drop := range drops {
		var stack item.Stack
		if !drop.stack.IsEmpty() {
			stack = drop.stack
		} else if drop.itemID != 0 {
			stack = item.Stack{ItemID: drop.itemID, Count: 1}
		} else {
			name := "minecraft:arrow"
			if drop.potionID > 0 {
				name = "minecraft:tipped_arrow"
			}
			var err error
			stack, err = item.FromName(name, 1)
			if err != nil {
				continue
			}
			stack.PotionID = drop.potionID
		}
		s.spawnItem(drop.dim, stack, drop.x, drop.y, drop.z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
	for _, pickup := range groundPickups {
		stack := pickup.stack
		if stack.IsEmpty() {
			if pickup.itemID != 0 {
				stack = item.Stack{ItemID: pickup.itemID, Count: 1}
			} else {
				name := "minecraft:arrow"
				if pickup.potionID > 0 {
					name = "minecraft:tipped_arrow"
				}
				var err error
				stack, err = item.FromName(name, 1)
				if err != nil {
					continue
				}
				stack.PotionID = pickup.potionID
			}
		}
		remaining, changed := pickup.player.inventory.Add(stack)
		for _, slot := range changed {
			pickup.player.syncInventorySlot(slot)
		}
		if remaining > 0 {
			left := stack
			left.Count = remaining
			s.spawnItem(pickup.dim, left, pickup.x, pickup.y, pickup.z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
		s.broadcastToNearby(pickup.dim, protocol.EncodeCollect(pickup.arrowID, pickup.player.entityID, 1),
			pickup.x, pickup.z, players)
	}
	for _, shatter := range shatters {
		// F45：喷溅/滞留药水碎裂音效与水花粒子（原版 2002 世界事件的观感）。
		s.playPotionBreakSoundF45(shatter.dim, shatter.x, shatter.y, shatter.z)
		s.playPotionBreakParticlesF45(shatter.dim, shatter.x, shatter.y, shatter.z)
		if shatter.lingering {
			s.addPotionCloud(shatter)
			s.applyPotionAoe(shatter.dim, shatter.x, shatter.y, shatter.z, shatter.potionID, 3, players)
		} else {
			s.applySplashPotion(shatter.dim, shatter.x, shatter.y, shatter.z, shatter.potionID, players)
		}
	}
	for _, move := range moves {
		s.broadcastToNearby(move.dim, move.packet, move.x, move.z, players)
	}
	for _, removal := range removals {
		var idBuf [1]int32
		idBuf[0] = removal.id
		destroy := protocol.EncodeEntityDestroy(idBuf[:])
		for _, player := range players {
			if player != nil && player.dimensionID() == removal.dim {
				player.tryWrite(destroy)
			}
		}
		if removal.potion || removal.silent {
			continue
		}
		sound := s.soundArrowHit
		category := int32(protocol.SoundCategoryNeutral)
		volume, pitch := float32(0.6), float32(1.2)
		if removal.trident {
			sound = s.soundTridentHit
			category = protocol.SoundCategoryPlayer
			volume, pitch = 1, 1
			if removal.block {
				sound = s.soundTridentHitGround
			}
		} else if removal.block {
			sound = s.soundArrowHitBlock
		}
		if sound != 0 {
			s.broadcastToNearby(removal.dim,
				protocol.EncodeSoundEffect(sound, category, removal.x, removal.y, removal.z, volume, pitch, 0),
				removal.x, removal.z, players)
		}
	}
	for _, sound := range fishingSounds {
		s.broadcastToNearby(sound.dim,
			protocol.EncodeSoundEffect(sound.id, protocol.SoundCategoryNeutral,
				sound.x, sound.y, sound.z, sound.volume, sound.pitch, 0),
			sound.x, sound.z, players)
	}
	for _, sound := range tridentReturns {
		s.broadcastToNearby(sound.dim,
			protocol.EncodeSoundEffect(sound.id, protocol.SoundCategoryPlayer,
				sound.x, sound.y, sound.z, sound.volume, sound.pitch, 0),
			sound.x, sound.z, players)
	}
	for _, sound := range tridentStuckSounds {
		s.broadcastToNearby(sound.dim,
			protocol.EncodeSoundEffect(sound.id, protocol.SoundCategoryPlayer,
				sound.x, sound.y, sound.z, sound.volume, sound.pitch, 0),
			sound.x, sound.z, players)
	}
	for _, particle := range fishingParticles {
		s.broadcastToNearby(particle.dim,
			protocol.EncodeLevelParticles(particle.x, particle.y, particle.z,
				particle.distX, particle.distY, particle.distZ,
				particle.speed, particle.count, particle.id, false),
			particle.x, particle.z, players)
	}
	for _, hit := range hits {
		s.applyArrowPlayerHit(hit)
	}
	for _, hit := range mobHits {
		for _, packet := range hit.env.packets {
			s.broadcastToNearby(hit.env.dim, packet, hit.env.x, hit.env.z, players)
		}
		if hit.env.drop {
			sculkConsumed := s.dropMobLoot(hit.env.kind, hit.env.dim, hit.env.lootX, hit.env.lootY, hit.env.lootZ, 0, hit.env.baby, hit.ownerPlayer)
			if hit.musicDisc && s.rules.doMobLoot.Load() {
				s.spawnCreeperMusicDisc(hit.env.dim, hit.env.lootX, hit.env.lootY, hit.env.lootZ)
			}
			if hit.ownerPlayer {
				owner := s.playerByEntityID(hit.ownerID)
				if sculkConsumed {
					if owner != nil {
						advancementTriggerKillMobNearSculkCatalyst(s, owner, mobKinds[hit.env.kind].name)
					}
				} else if s.rules.doMobLoot.Load() {
					s.spawnXPOrbs(hit.env.dim, hit.env.lootX, hit.env.lootY+0.5, hit.env.lootZ,
						mobKinds[hit.env.kind].experience)
				}
				if owner != nil {
					s.incrementScoreboardCriteria(owner.name, "totalKillCount", 1)
					// 原版 Player.awardKillScore 按受害者实体类型累加 killed 统计。
					s.awardPlayerStat(owner, scoreboardStatKilled, mobKinds[hit.env.kind].name, 1)
				}
			}
		}
	}
}

// deflectArrowFromShieldLocked 按 1.21.11 原版 ProjectileDeflection.REVERSE
// 语义偏转被盾牌格挡的箭：速度先 scale(-0.5)，随后 AbstractArrow 再乘 0.2
// （普通箭/光灵箭 → 原速度 * -0.1），三叉戟按 ThrownTrident 的
// multiply(0.02, 0.2, 0.02) → x/z * -0.01、y * -0.1；同时随机旋转 yaw
// 170..190 度并标记最近格挡者，防止在离开碰撞盒前重复结算。调用方必须
// 持有 entityMu。
func (s *Server) deflectArrowFromShieldLocked(a *arrowEntity, playerID int32) {
	if a == nil {
		return
	}
	if a.TypeID == s.tridentTypeID {
		a.VelX *= -0.01
		a.VelY *= -0.1
		a.VelZ *= -0.01
	} else {
		a.VelX *= -0.1
		a.VelY *= -0.1
		a.VelZ *= -0.1
	}
	a.Yaw += 170 + float32(s.nextRandomFloat24()*20)
	a.DeflectedPlayerID = playerID
}

// applyArrowPlayerHit 结算一支箭矢对玩家的命中：盾牌判定、伤害、击退与
// 命中附加效果。原版 AbstractArrow 的附加效果（冲击击退、插箭数、火矢、
// 药水、光灵）只在 hurt 返回 true 时执行；盾牌完全格挡时 LivingEntity.hurt
// 返回 false，因此这些效果全部跳过。gmcs 的 damagePlayer 在格挡成功时也
// 返回 true，需要先用 canBlockDamage 区分“格挡”与“实际受伤”。
func (s *Server) applyArrowPlayerHit(hit arrowHit) {
	if s == nil || hit.player == nil || !finiteFloat(float64(hit.damage)) ||
		!finiteFloat(hit.srcX) || !finiteFloat(hit.srcY) || !finiteFloat(hit.srcZ) {
		return
	}
	position := [3]float64{hit.srcX, hit.srcY, hit.srcZ}
	name := hit.name
	if name == "" {
		name = "an arrow"
	}
	blocked := hit.shieldDeflected || hit.player.canBlockDamage(hit.damage, s.arrowDamageTypeID, &position)
	sourcePosition := &position
	if blocked && hit.pierce > 0 {
		// 原版 LivingEntity.hurt 的投射物格挡分支只在箭矢 getPierceLevel()==0
		// 时格挡；穿透箭无视盾牌。canBlockDamage 只按来源坐标判断，这里改用
		// nil 来源让 damagePlayer 跳过盾牌判定。damagePlayer 对 nil 来源不发
		// Hurt Animation，因此先按来向补发一次。
		s.broadcastArrowHurtAnimation(hit.player, position)
		sourcePosition = nil
	}
	if !s.damagePlayer(hit.player, hit.damage, name, hit.ownerID, s.arrowDamageTypeID, sourcePosition) {
		return
	}
	if blocked && sourcePosition != nil && !hit.wind {
		// 盾牌格挡成功：damagePlayer 已扣除盾牌耐久并播放格挡音效，
		// 与原版一致，击退/插箭数/火矢/药水等附加效果全部不执行。
		// 风弹例外：原版 minecraft:wind_charge 带 bypasses_shield 标签，
		// 击退不受盾牌影响；gmcs 的投射物统一复用 arrow 伤害类型，
		// 因此保留风弹原有的击退分支。
		return
	}
	// 原版 LivingEntity.hurt 对带来源的伤害施加 0.4 基础击退，箭矢
	// 另外按冲击附魔追加 0.6×level 的水平推力（AbstractArrow.doKnockback）；
	// 客户端靠 Set Entity Motion 才会被击退。风弹/雪球/鸡蛋等伤害为 0
	// 或有专用推力（风弹）的投射物不套用箭矢击退。
	if hit.damage > 0 && !hit.wind {
		strength := mobKnockback + 0.6*float64(hit.knockback)
		s.applyPlayerKnockback(hit.player, hit.velX, hit.velZ, strength)
	}
	// 命中后递增插在目标身上的箭数量（DATA_ARROW_COUNT_ID）。
	s.addPlayerArrowCount(hit.player)
	if hit.wither {
		if packet := hit.player.applyEffect(registry.MobEffectWither, 10*20, 0, false); packet != nil {
			hit.player.tryWrite(packet)
		}
	}
	if hit.wind {
		dx, dz := hit.x-hit.srcX, hit.z-hit.srcZ
		distance := math.Hypot(dx, dz)
		if distance < 1e-3 {
			dx, dz, distance = 0, 1, 1
		}
		hit.player.tryWrite(protocol.EncodeEntityVelocity(hit.player.entityID,
			dx/distance*1.2, 0.5, dz/distance*1.2))
	}
	if hit.flame && hit.player.fireTicks.Load() < arrowFlameTicks {
		hit.player.fireTicks.Store(arrowFlameTicks)
	}
	if hit.poisonTicks > 0 {
		// 沼骸毒箭：固定 4 秒中毒 I，不套用毒药水的 45 秒。
		if packet := hit.player.applyEffect(registry.MobEffectPoison, hit.poisonTicks, 0, false); packet != nil {
			hit.player.tryWrite(packet)
		}
	} else if hit.potionID > 0 {
		for _, packet := range s.applyPotionEffects(hit.player, registry.PotionEffectList(hit.potionID-1)) {
			hit.player.tryWrite(packet)
		}
	}
	if hit.weaknessTicks > 0 {
		if packet := hit.player.applyEffect(registry.MobEffectWeakness, hit.weaknessTicks, 0, false); packet != nil {
			hit.player.tryWrite(packet)
		}
	}
	if hit.spectral {
		if packet := hit.player.applyEffect(registry.MobEffectGlowing, 200, 0, false); packet != nil {
			hit.player.tryWrite(packet)
		}
	}
}

// broadcastArrowHurtAnimation 在穿透箭无视盾牌时补发受伤动画：damagePlayer
// 对 nil 来源不发送 Hurt Animation，方向算法与 damagePlayer 保持一致。
func (s *Server) broadcastArrowHurtAnimation(player *session, sourcePosition [3]float64) {
	px, _, pz, _, _ := player.playerPosition()
	hurtYaw := float32(math.Atan2(-(sourcePosition[0]-px), sourcePosition[2]-pz) * 180 / math.Pi)
	s.writeToNearbyPlayers(protocol.EncodeHurtAnimation(player.entityID, hurtYaw),
		player.dimensionID(), px, pz, nil)
}

const maxExplosionRadius = 32

// explode 结算一次爆炸：销毁方块、广播爆炸包与更新，并对玩家造成伤害与击退。
// 方块销毁为简化模型：无掉落、跳过爆炸抗性方块（见 explosionResistantBlocks）。
func (s *Server) explode(dim world.Dimension, x, y, z float64, radius float32, power float32, sourceName string, chargedCreeper bool) {
	w := s.worldFor(dim)
	if w == nil || !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(float64(radius)) || !finiteFloat(float64(power)) || radius <= 0 {
		return
	}
	if radius > maxExplosionRadius {
		radius = maxExplosionRadius
	}
	// mobGriefing=false 时苦力怕仍造成伤害/击退，但不破坏方块（原版 Creeper）。
	destroyBlocks := (sourceName != "Creeper" && sourceName != "Ghast") || s.rules.mobGriefing.Load()
	baseX, baseY, baseZ := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	rangeInt := int(math.Ceil(float64(radius)))
	radiusSquared := float64(radius) * float64(radius)
	var updates [][]byte
	var destroyedCells [][3]int
	var destroyedStates []uint16
	players := s.playerSnapshot()
	blockFlagsLUT := r2207ExplosionBlockFlagsLUT()
	lutLen := len(blockFlagsLUT)
	destroyed := 0
	for dx := -rangeInt; dx <= rangeInt; dx++ {
		dx2 := float64(dx * dx)
		if dx2 > radiusSquared {
			continue
		}
		bx := baseX + dx
		for dy := -rangeInt; dy <= rangeInt; dy++ {
			dx2dy2 := dx2 + float64(dy*dy)
			if dx2dy2 > radiusSquared {
				continue
			}
			by := baseY + dy
			if _, ok := world.SectionIndex(by); !ok {
				continue
			}
			for dz := -rangeInt; dz <= rangeInt; dz++ {
				if dx2dy2+float64(dz*dz) > radiusSquared {
					continue
				}
				bz := baseZ + dz
				state := w.BlockAtNoLoad(bx, by, bz)
				if state == world.AirBlock || isWaterState(state) || isLavaState(state) {
					continue
				}
				if !destroyBlocks {
					continue
				}
				var flags uint8
				if int(state) < lutLen {
					flags = blockFlagsLUT[state]
				}
				if flags&explosionBlockResistant != 0 {
					continue
				}
				// 原版 TntBlock.onExplosionHit：被爆炸波及的 TNT 不直接消失，
				// 而是生成 10 + random(20) tick 引信的点燃 TNT（连锁引爆）。
				if flags&explosionBlockTnt != 0 {
					if s.primeTntBlockFromExplosion(dim, w, bx, by, bz) {
						destroyed++
						updates = append(updates, protocol.EncodeBlockUpdate(bx, by, bz, int32(world.AirBlock)))
					}
					continue
				}
				if !w.SetBlockDeferred(bx, by, bz, world.AirBlock) {
					continue
				}
				s.spawnSilverfishFromInfested(dim, state, bx, by, bz)
				destroyed++
				// 原版 Explosion.finalizeExplosion：每个被炸毁方块以 1/power
				// 的概率掉落自身战利品；容器内容物仍由 destroyBlockByExplosion
				// 额外掉落。
				if power > 0 && float64(s.nextRandom()%1_000_000)/1_000_000 < 1/float64(power) {
					name, hasName := s.blockNameOf(state)
					if hasName && name == decoratedPotName {
						if potStack, ok := decoratedPotDropStack(w, bx, by, bz); ok {
							vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
							vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
							s.spawnItem(dim, potStack, float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, vx, 0.2, vz, itemPickupDelayPlayer)
						} else {
							s.dropBlockItem(dim, state, bx, by, bz, item.Empty())
						}
					} else {
						s.dropBlockItem(dim, state, bx, by, bz, item.Empty())
					}
				}
				destroyedCells = append(destroyedCells, [3]int{bx, by, bz})
				destroyedStates = append(destroyedStates, state)
				updates = append(updates, protocol.EncodeBlockUpdate(bx, by, bz, int32(world.AirBlock)))
				// 容器/处理型方块被炸毁：注销运行时状态、关闭观察窗口并把
				// 内容物掉落到世界（原版爆炸摧毁容器会掉落内容物）。
				s.destroyBlockByExplosionWithPlayers(dim, w, bx, by, bz, state, players)
			}
		}
	}
	// 爆炸改变了大量方块：通知周围的流体重新评估（注：邻域扇出可能很大，
	// 但仅调度计划刻、不在此处扩散），并重新判定被摧毁原木/树叶周围的树叶衰减。
	for i, cell := range destroyedCells {
		s.updateFluidsAround(dim, cell[0], cell[1], cell[2])
		s.updateLeafLitterAbove(dim, w, cell[0], cell[1], cell[2])
		s.decayLeavesAround(dim, w, cell[0], cell[1], cell[2], destroyedStates[i])
		// 爆炸批量 SetBlock 不逐格走 broadcastBlockUpdate，这里显式复核
		// 依赖支撑墙的画与物品展示框。
		s.refreshPaintingsAt(dim, cell[0], cell[1], cell[2])
		s.refreshFramesAt(dim, cell[0], cell[1], cell[2])
	}

	// 超大范围爆炸把受影响的全部区块交由延迟光照重发队列分帧收敛，
	// 常规小范围爆炸仍同步下发中心 3×3 区块的 Light Update 保证即时观感。
	var lightPackets [][]byte
	if len(destroyedCells) >= explosionDeferredLightThreshold {
		affected := make([]world.ChunkPos, 0, len(destroyedCells))
		for _, cell := range destroyedCells {
			affected = append(affected, world.ChunkPos{X: cell[0] >> 4, Z: cell[2] >> 4})
		}
		s.enqueueLightResendChunks(dim, affected)
	} else {
		lightPackets = w.EncodeLightUpdatesAround(baseX, baseZ)
	}
	explosionPacket := protocol.EncodeExplosion(x, y, z, radius, int32(destroyed), protocol.ParticleExplosionEmitter)
	const moveRangeSq = mobMoveBroadcastRange * mobMoveBroadcastRange
	for _, player := range players {
		if player.dimensionID() != dim || !player.isJoined() {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if dx*dx+dz*dz > moveRangeSq {
			continue
		}
		player.tryWrite(explosionPacket)
		for _, update := range updates {
			player.tryWrite(update)
		}
		for _, lightPacket := range lightPackets {
			player.tryWrite(lightPacket)
		}
	}

	// 伤害与击退：半径 2 倍内线性衰减。
	damageRadius := float64(radius) * 2
	damageRadiusSq := damageRadius * damageRadius
	for _, player := range players {
		if player.dimensionID() != dim || !player.canBeAttacked() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx, dy, dz := px-x, py-(y-0.5), pz-z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq > damageRadiusSq {
			continue
		}
		distance := math.Sqrt(distSq)
		damage := float32(1-distance/damageRadius) * power
		if damage < 1 {
			continue
		}
		position := [3]float64{x, y, z}
		blocked := player.canBlockDamage(damage, s.explosionDamageTypeID, &position)
		if !s.damagePlayer(player, damage, sourceName, 0, s.explosionDamageTypeID, &position) {
			continue
		}
		if chargedCreeper && sourceName == "Creeper" && player.isDead() {
			s.spawnPlayerHead(dim, px, py, pz, player)
		}
		knockX, knockZ := dx, dz
		norm := math.Sqrt(knockX*knockX + knockZ*knockZ)
		if norm < 1e-3 {
			knockX, knockZ, norm = 0, 1, 1
		}
		scale := creeperKnockback * float32(1-distance/damageRadius)
		if blocked {
			scale *= 0.5 // 盾牌格挡将爆炸击退减半（服务端近似）
		}
		player.tryWrite(protocol.EncodeEntityVelocity(player.entityID,
			float64(knockX/norm)*float64(scale), float64(scale)*0.5, float64(knockZ/norm)*float64(scale)))
	}
	// 范围内的生物同样受到爆炸伤害；掉落物被炸飞（不销毁）。
	s.damageMobsInExplosionWithPlayers(dim, x, y, z, float32(damageRadius), power, chargedCreeper, players)
	s.damageVehiclesInExplosion(dim, x, y, z, float32(damageRadius), power)
	s.knockbackItemsInExplosion(dim, x, y, z, float32(damageRadius))
}

// destroyBlockByExplosion 处理爆炸摧毁的方块：注销处理型容器的运行时状态、
// 关闭打开中的窗口并把内容物掉落到世界（原版爆炸摧毁容器会掉落内容物；
// 此处不再写回方块实体，因为方块已被置为空气）。
func (s *Server) destroyBlockByExplosion(dim world.Dimension, w *world.World, x, y, z int, state uint16) {
	s.destroyBlockByExplosionWithPlayers(dim, w, x, y, z, state, s.playerSnapshot())
}

func (s *Server) destroyBlockByExplosionWithPlayers(dim world.Dimension, w *world.World, x, y, z int, state uint16, players []*session) {
	name, hasName := s.blockNameOf(state)
	if !hasName {
		return
	}
	s.closeExplosionBlockWindowsWithPlayers(players, dim, x, y, z)
	// 营火/合成器的内容物由运行时状态或专属掉落函数管理，必须在通用
	// 方块实体移除前结算，否则 Items 会被丢弃。
	if isCampfireBlockName(name) {
		s.destroyCampfire(dim, x, y, z)
		return
	}
	if name == crafterBlockName {
		s.dropCrafterContents(dim, x, y, z)
		return
	}
	if name == jukeboxBlockName {
		s.dropJukeboxRecord(dim, w, x, y, z)
		return
	}
	if name == chiseledBookshelfName {
		s.dropChiseledBookshelfContents(dim, x, y, z)
		return
	}
	if isShelfBlockName(name) {
		s.dropShelfContents(dim, x, y, z)
		return
	}
	if name == "minecraft:lectern" {
		s.dropLecternBook(dim, nil, x, y, z)
		return
	}
	def, isContainer := s.containerDefs[name]
	key := containerKey{dim: dim, x: x, y: y, z: z}
	var dropped []item.Stack
	stateHandled := false
	if isContainer {
		switch {
		case def.IsFurnace:
			s.furnaceMu.Lock()
			state := s.furnaces[key]
			delete(s.furnaces, key)
			s.furnaceMu.Unlock()
			if state != nil {
				state.mu.Lock()
				dropped = append(dropped, state.slots[:]...)
				for i := range state.slots {
					state.slots[i] = item.Empty()
				}
				state.mu.Unlock()
				stateHandled = true
			}
		case def.IsHopper:
			s.hopperMu.Lock()
			state := s.hoppers[key]
			delete(s.hoppers, key)
			s.hopperMu.Unlock()
			if state != nil {
				state.mu.Lock()
				dropped = append(dropped, state.slots[:]...)
				for i := range state.slots {
					state.slots[i] = item.Empty()
				}
				state.mu.Unlock()
				stateHandled = true
			}
		case def.IsBrewing:
			s.brewingMu.Lock()
			state := s.brewings[key]
			delete(s.brewings, key)
			s.brewingMu.Unlock()
			if state != nil {
				state.mu.Lock()
				dropped = append(dropped, state.slots[:]...)
				for i := range state.slots {
					state.slots[i] = item.Empty()
				}
				state.mu.Unlock()
				stateHandled = true
			}
		}
		// 打开中的窗口：标记关闭并通知观察者（内容随掉落物离开）。
		s.containerMu.Lock()
		container := s.containers[key]
		if s.containers[key] == container {
			delete(s.containers, key)
		}
		s.containerMu.Unlock()
		if container != nil {
			container.mu.Lock()
			container.closed = true
			if !stateHandled && container.furnace == nil && container.hopper == nil && container.brewing == nil {
				if !def.IsShulkerBox {
					dropped = append(dropped, container.slots...)
				}
				for i := range container.slots {
					container.slots[i] = item.Empty()
				}
				stateHandled = true
			}
			viewers := make([]*session, 0, len(container.viewers))
			for viewer := range container.viewers {
				viewers = append(viewers, viewer)
			}
			container.mu.Unlock()
			for _, viewer := range viewers {
				viewer.tryWrite(protocol.EncodeContainerClose(viewer.windowID))
			}
			s.broadcastContainerAction(container, false, nil)
		}
	}
	// 未由运行时状态接管的内容：读取方块实体（潜影盒内容已随掉落物品组件保留，不散落地面）。
	if !stateHandled && !(isContainer && def.IsShulkerBox) {
		if entity, err := w.BlockEntityAt(x, y, z); err == nil {
			for _, slot := range entity.Items {
				if !slot.IsEmpty() {
					dropped = append(dropped, stackFromContainer(slot))
				}
			}
		}
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除爆炸方块实体失败", "x", x, "y", y, "z", z, "error", err)
	}
	for _, stack := range dropped {
		if stack.IsEmpty() {
			continue
		}
		s.spawnContainerDrop(dim, stack, x, y, z)
	}
}

// closeExplosionBlockWindows 在爆炸摧毁带交互窗口的方块时关闭所有玩家
// 正在查看该坐标的窗口，并把可返还物写回/通知客户端。容器窗口由
// destroyBlockByExplosion 的容器分支单独处理。
func (s *Server) closeExplosionBlockWindows(dim world.Dimension, x, y, z int) {
	s.closeExplosionBlockWindowsWithPlayers(s.playerSnapshot(), dim, x, y, z)
}

func (s *Server) closeExplosionBlockWindowsWithPlayers(players []*session, dim world.Dimension, x, y, z int) {
	for _, player := range players {
		if player == nil || player.dimensionID() != dim {
			continue
		}
		if state := player.getAnvil(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeAnvil(player, true)
			}
		}
		if state := player.getGrindstone(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeGrindstone(player, true)
			}
		}
		if state := player.getEnchanting(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeEnchanting(player, true)
			}
		}
		if state := player.getLoom(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeLoom(player, true)
			}
		}
		if state := player.getCartography(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeCartography(player, true)
			}
		}
		if state := player.getLectern(); state != nil {
			state.mu.Lock()
			d, pos := state.dim, state.pos
			state.mu.Unlock()
			if d == dim && pos == [3]int{x, y, z} {
				s.closeLectern(player, true)
			}
		}
	}
}

// damageMobsInExplosion 对爆炸范围内的生物结算伤害（按距离线性衰减），
// 死亡时走正常的死亡动画与掉落流程。chargedCreeper 为 true 时，每只
// 充能苦力怕最多额外掉落一个对应头颅（原版 Creeper.killedEntity 的
// charged_creeper/root 掉落表）。
func (s *Server) damageMobsInExplosion(dim world.Dimension, x, y, z float64, damageRadius, power float32, chargedCreeper bool) {
	s.damageMobsInExplosionWithPlayers(dim, x, y, z, damageRadius, power, chargedCreeper, s.playerSnapshot())
}

func (s *Server) damageMobsInExplosionWithPlayers(dim world.Dimension, x, y, z float64, damageRadius, power float32, chargedCreeper bool, players []*session) {
	type result struct {
		dim     world.Dimension
		kind    mobKind
		packets [][]byte
		drop    bool
		head    string
		baby    bool
		lootX   float64
		lootY   float64
		lootZ   float64
	}
	var resultsBuf [8]result
	results := resultsBuf[:0]
	headDropped := false
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(float64(damageRadius)) || !finiteFloat(float64(power)) ||
		damageRadius <= 0 || power <= 0 {
		return
	}
	damageRadiusF := float64(damageRadius)
	damageRadiusSq := damageRadiusF * damageRadiusF
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dim != dim || m.Dead {
			continue
		}
		dx, dy, dz := m.X-x, m.Y-(y-0.5), m.Z-z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq > damageRadiusSq {
			continue
		}
		distance := math.Sqrt(distSq)
		damage := float32(1-distance/damageRadiusF) * power
		if damage < 1 {
			continue
		}
		position := [3]float64{x, y, z}
		m.Health -= damage
		packets := [][]byte{
			protocol.EncodeHurtAnimation(m.ID, m.Yaw),
			protocol.EncodeDamageEvent(m.ID, s.explosionDamageTypeID, 0, 0, &position),
			protocol.EncodeEntitySoundEffect(s.mobHurtSound(m.Kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0),
		}
		entry := result{dim: m.Dim, kind: m.Kind, packets: packets, baby: m.Baby}
		if m.Health <= 0 {
			m.Health = 0
			m.Dead = true
			m.DeadTicks = 0
			entry.packets = append(entry.packets,
				protocol.EncodeEntityEvent(m.ID, protocol.EntityEventDeath),
				protocol.EncodeEntitySoundEffect(s.mobDeathSound(m.Kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0),
			)
			entry.drop = true
			entry.lootX, entry.lootY, entry.lootZ = m.X, m.Y, m.Z
			if chargedCreeper && !headDropped {
				if head := chargedCreeperHead(m.Kind); head != "" {
					entry.head = head
					headDropped = true
				}
			}
		}
		results = append(results, entry)
	}
	s.entityMu.Unlock()
	for _, entry := range results {
		for _, packet := range entry.packets {
			s.broadcastToNearby(entry.dim, packet, x, z, players)
		}
		if entry.drop {
			s.dropMobLoot(entry.kind, entry.dim, entry.lootX, entry.lootY, entry.lootZ, 0, entry.baby, false)
			if entry.head != "" && s.rules.doMobLoot.Load() {
				s.spawnMobLootItem(entry.dim, entry.lootX, entry.lootY, entry.lootZ, entry.head, 1)
			}
		}
	}
}

// knockbackItemsInExplosion 对爆炸范围内的掉落物施加击飞速度（不销毁物品）。
func (s *Server) knockbackItemsInExplosion(dim world.Dimension, x, y, z float64, damageRadius float32) {
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(float64(damageRadius)) || damageRadius <= 0 {
		return
	}
	damageRadiusF := float64(damageRadius)
	damageRadiusSq := damageRadiusF * damageRadiusF
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, e := range s.items {
		if e == nil || e.Dim != dim {
			continue
		}
		dx, dy, dz := e.X-x, e.Y-y, e.Z-z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq > damageRadiusSq || distSq < 1e-6 {
			continue
		}
		distance := math.Sqrt(distSq)
		scale := 0.4 * (1 - distance/damageRadiusF)
		e.VelX += dx / distance * scale
		e.VelY += scale * 0.8
		e.VelZ += dz / distance * scale
	}
}

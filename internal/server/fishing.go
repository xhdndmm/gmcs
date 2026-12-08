//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 钓鱼：鱼竿抛出后生成服务器控制的 fishing_bobber 投射物，浮标落入水体后
// 等待 100–599 tick（鱼饵每级减少 100 tick），随后进入 20 tick 的咬钩窗口。
// 玩家在窗口内再次使用鱼竿收杆，按原版三类战利品（鱼/垃圾/宝藏）抽取并
// 损耗 1 点鱼竿耐久。创造模式不损耗耐久。
//
// 实现边界：浮标不作为独立实体表管理，而是复用 arrows 投射物表（同样需要
// 实体跟踪、Add/Remove 与位置同步）；没有实现浮标钩住玩家/生物、雨中等待
// 时间缩短、鱼群靠近粒子、经验修补/海之眷顾的完整原版权重表与附魔书随机
// 附魔。这些差异记录在 docs/TODO.md，不能把本实现描述为“与原版完全一致”。

const (
	// fishingBobberGravity/Drag 是浮标飞行阶段的重力与阻力（原版投射物近似）。
	fishingBobberGravity = 0.04
	fishingBobberDrag    = 0.92
	// fishingWaitMin/Range 产生原版 100–599 tick 的基础等待时间。
	fishingWaitMin   = 100
	fishingWaitRange = 500
	// fishingLureReduction 是每级鱼饵减少的等待 tick（原版 5 秒）。
	fishingLureReduction = 100
	// fishingApproachMin/Range 是鱼靠近浮标的 20–80 tick（原版 l = nextInt(61)+20）。
	fishingApproachMin   = 20
	fishingApproachRange = 61
	// fishingBiteMin/Range 是咬钩窗口 20–40 tick（原版 j = nextInt(21)+20）。
	fishingBiteMin   = 20
	fishingBiteRange = 21
	// fishingMaxDistance 是浮标与玩家的最大有效距离（原版约 32 格）。
	fishingMaxDistance = 32.0
)

// fishingSound 是一次待广播的浮标音效（tick 锁外发送）。
type fishingSound struct {
	dim           world.Dimension
	x, y, z       float64
	id            int32
	volume, pitch float32
}

// tickFishingBobberLocked 推进一支钓鱼浮标。调用方持有 s.entityMu。
// 返回后由 tickArrows 统一发送位置包、移除包和音效。
func (s *Server) tickFishingBobberLocked(a *arrowEntity,
	moves *[]arrowMove, removals *[]arrowRemoval, sounds *[]fishingSound) {
	owner := s.playerByEntityID(a.OwnerID)
	if a.AgeTicks > arrowLifetimeTicks || owner == nil || owner.isDead() || owner.dimensionID() != a.Dim {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}
	ox, oy, oz, _, _ := owner.playerPosition()
	if math.Hypot(ox-a.X, oz-a.Z) > fishingMaxDistance {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}

	// 已钩住掉落物：把掉落物持续拉向玩家，并让浮标跟随掉落物。
	if a.FishingHookedItem != 0 {
		item := s.items[a.FishingHookedItem]
		if item == nil || item.Dim != a.Dim {
			s.removeFishingBobberLocked(a, owner, removals)
			return
		}
		dx, dy, dz := ox-item.X, oy+0.5-item.Y, oz-item.Z
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance > 1.0 {
			item.VelX += dx / distance * 0.1
			item.VelY += dy/distance*0.1 + 0.04
			item.VelZ += dz / distance * 0.1
		}
		a.X, a.Y, a.Z = item.X, item.Y+0.2, item.Z
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				0, 0, 0, 0, 0, true),
			x: a.X, z: a.Z,
		})
		return
	}

	// 浮标飞行/漂浮时碰到掉落物会钩住它（原版 FishingHook.checkCollision
	// 的掉落物分支）；钩住后不再钓鱼，收杆时把掉落物拉向玩家。
	for id, item := range s.items {
		if item == nil || item.Dim != a.Dim {
			continue
		}
		if math.Abs(item.X-a.X) > 0.55 || math.Abs(item.Y+0.1-a.Y) > 0.55 || math.Abs(item.Z-a.Z) > 0.55 {
			continue
		}
		a.FishingHookedItem = id
		a.FishingInWater = false
		a.FishingWait = 0
		a.FishingApproach = 0
		a.FishingBite = 0
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
		a.X, a.Y, a.Z = item.X, item.Y+0.2, item.Z
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				0, 0, 0, 0, 0, true),
			x: a.X, z: a.Z,
		})
		return
	}

	if a.FishingInWater {
		// 水体被移除/替换后浮标重新下落；否则保持在水面并推进等待/咬钩计时。
		if !fishingWaterAt(s.worldFor(a.Dim), a.X, a.Y-0.1, a.Z) {
			a.FishingInWater = false
			a.FishingWait = 0
			a.FishingApproach = 0
			a.FishingBite = 0
		} else {
			if a.FishingBite > 0 {
				a.FishingBite--
				if a.FishingBite == 0 {
					// 咬钩窗口结束仍未收杆：鱼逃走，重新等待。
					a.FishingWait = s.fishingWaitTicks(a.FishingLure)
				}
			} else if a.FishingApproach > 0 {
				a.FishingApproach--
				if a.FishingApproach == 0 {
					a.FishingBite = fishingBiteMin + s.nextInt(fishingBiteRange)
					if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.splash"); ok {
						*sounds = append(*sounds, fishingSound{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, id: sound, volume: 1, pitch: 1})
					}
				}
			} else if a.FishingWait > 0 {
				a.FishingWait--
				if a.FishingWait <= 0 {
					a.FishingApproach = fishingApproachMin + s.nextInt(fishingApproachRange)
				}
			}
			return
		}
	}

	startX, startY, startZ := a.X, a.Y, a.Z
	a.VelY -= fishingBobberGravity
	a.VelX *= fishingBobberDrag
	a.VelY *= fishingBobberDrag
	a.VelZ *= fishingBobberDrag
	w := s.worldFor(a.Dim)
	hitBlock := false
	box := world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
		MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
	if clipped := w.ClipMove(box, 1, a.VelY); clipped != a.VelY {
		a.Y += clipped
		hitBlock = true
	} else {
		a.Y += a.VelY
	}
	box = world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
		MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
	if clipped := w.ClipMove(box, 0, a.VelX); clipped != a.VelX {
		a.X += clipped
		hitBlock = true
	} else {
		a.X += a.VelX
	}
	box = world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
		MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
	if clipped := w.ClipMove(box, 2, a.VelZ); clipped != a.VelZ {
		a.Z += clipped
		hitBlock = true
	} else {
		a.Z += a.VelZ
	}
	if hitBlock {
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
	}

	// 浮标中心进入水方块即开始钓鱼；把高度贴到水面附近，避免客户端看到
	// 浮标沉入水底。原版还会根据水体类型/雨量修正等待时间，此处未实现。
	if fishingWaterAt(w, a.X, a.Y, a.Z) {
		a.FishingInWater = true
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
		a.Y = math.Floor(a.Y) + 0.8
		a.FishingWait = s.fishingWaitTicks(a.FishingLure)
		if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.splash"); ok {
			*sounds = append(*sounds, fishingSound{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, id: sound, volume: 1, pitch: 1})
		}
	}

	if a.X != startX || a.Y != startY || a.Z != startZ {
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				a.VelX, a.VelY, a.VelZ, 0, 0, true),
			x: a.X, z: a.Z,
		})
	}
}

// removeFishingBobberLocked 从 arrows 表删除浮标并清空主人的活动 ID。
func (s *Server) removeFishingBobberLocked(a *arrowEntity, owner *session, removals *[]arrowRemoval) {
	delete(s.arrows, a.ID)
	*removals = append(*removals, arrowRemoval{id: a.ID, dim: a.Dim, x: a.X, y: a.Y, z: a.Z, silent: true})
	if owner != nil {
		owner.fishingBobberID.CompareAndSwap(a.ID, 0)
	}
}

// fishingWaterAt 报告坐标中心所在的方块是否为水（任意 level/waterlogged）。
func fishingWaterAt(w *world.World, x, y, z float64) bool {
	if w == nil {
		return false
	}
	return isWaterState(w.BlockAt(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))))
}

// fishingWaitTicks 返回下一次咬钩的等待 tick（原版 100–599，鱼饵每级 −100）。
func (s *Server) fishingWaitTicks(lure int32) int {
	wait := fishingWaitMin + s.nextInt(fishingWaitRange)
	if lure > 0 {
		wait -= int(lure) * fishingLureReduction
	}
	if wait < 20 {
		wait = 20
	}
	return wait
}

// useFishingRod 处理鱼竿的 Use Item：已放出浮标则收杆，否则抛竿。
func (s *Server) useFishingRod(player *session, slot int, stack item.Stack) {
	if id := player.fishingBobberID.Load(); id != 0 {
		if s.retrieveFishingBobber(player, id, slot, stack) {
			return
		}
		// 浮标已被 Tick 清理：清除陈旧 ID 后继续抛竿。
		player.fishingBobberID.Store(0)
	}
	s.castFishingBobber(player, slot, stack)
}

// castFishingBobber 沿玩家视线抛出浮标并广播 Add Entity。
func (s *Server) castFishingBobber(player *session, slot int, stack item.Stack) {
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
	if !ok {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	const speed = 1.5
	bobber := s.spawnProjectile(player.dimensionID(),
		x+dirX*0.6, y+player.eyeHeight()-0.1+dirY*0.6, z+dirZ*0.6,
		dirX*speed, dirY*speed, dirZ*speed,
		0, player.entityID, 0, false, 0, typeID, 0, "")
	if bobber == nil {
		return
	}
	ids := enchants()
	lure := enchantLevel(stack, ids.lure)
	s.entityMu.Lock()
	bobber.Fishing = true
	bobber.NoDrop = true
	bobber.FishingLure = lure
	s.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.throw"); ok {
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(sound, protocol.SoundCategoryPlayer, bobber.X, bobber.Y, bobber.Z, 0.5, 0.4, 0),
			bobber.X, bobber.Z, s.playerSnapshot())
	}
}

// retrieveFishingBobber 收杆：删除浮标，咬钩窗口内则产出战利品并损耗耐久。
// 浮标不存在（已被 Tick 清理）时返回 false，让调用方继续抛竿。
func (s *Server) retrieveFishingBobber(player *session, id int32, slot int, stack item.Stack) bool {
	s.entityMu.Lock()
	bobber := s.arrows[id]
	if bobber == nil || !bobber.Fishing || bobber.OwnerID != player.entityID {
		s.entityMu.Unlock()
		return false
	}
	caught := bobber.FishingBite > 0 && bobber.FishingHookedItem == 0
	dim, x, y, z := bobber.Dim, bobber.X, bobber.Y, bobber.Z
	// 钩住掉落物时收杆给它一个朝向玩家的速度（原版 FishingHook.pullEntity）。
	if bobber.FishingHookedItem != 0 {
		if hooked := s.items[bobber.FishingHookedItem]; hooked != nil && hooked.Dim == bobber.Dim {
			px, py, pz, _, _ := player.playerPosition()
			dx, dy, dz := px-hooked.X, py+0.5-hooked.Y, pz-hooked.Z
			distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if distance < 1e-3 {
				dx, dy, dz, distance = 0, 0.1, 0, 1
			}
			hooked.VelX += dx / distance * 0.1
			hooked.VelY += dy/distance*0.1 + 0.04
			hooked.VelZ += dz / distance * 0.1
		}
	}
	delete(s.arrows, id)
	player.fishingBobberID.CompareAndSwap(id, 0)
	s.entityMu.Unlock()

	players := s.playerSnapshot()
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy([]int32{id}), x, z, players)
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.retrieve"); ok {
		s.broadcastToNearby(dim,
			protocol.EncodeSoundEffect(sound, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0),
			x, z, players)
	}
	if caught {
		ids := enchants()
		loot := s.rollFishingLoot(enchantLevel(stack, ids.luckOfTheSea),
			fishingOpenWater(s.worldFor(dim), x, y, z))
		if !loot.IsEmpty() {
			ox, _, oz, _, _ := player.playerPosition()
			dx, dz := ox-x, oz-z
			distance := math.Hypot(dx, dz)
			if distance < 1e-3 {
				dx, dz, distance = 0, 1, 1
			}
			s.spawnItem(dim, loot, x, y, z,
				dx/distance*0.12, 0.2, dz/distance*0.12, itemPickupDelayPlayer)
		}
		s.spawnXPOrbs(dim, x, y, z, int32(1+s.nextInt(6)))
	}
	s.damageFishingRod(player, slot, stack)
	return true
}

// damageFishingRod 对鱼竿施加 1 点耐久损耗并同步槽位。
func (s *Server) damageFishingRod(player *session, slot int, stack item.Stack) {
	if player.gameModeID() == uint8(config.GameModeCreative) ||
		unbreakingSavesDurability(s, stack, false) {
		return
	}
	updated, maxDamage, ok := player.inventory.Damage(slot, 1)
	if !ok {
		return
	}
	if updated.Damage >= maxDamage {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
		return
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
}

// fishingOpenWater 近似原版 FishingHook.isOpenWater：以浮标所在方块为基准，
// 检查 x/z ±2、y−1..+2 的 5×5×4 体积是否全部为水（含水方块也计入）。
// 原版还要求流体源与空碰撞形状；本实现未区分流动水，已在 TODO 记录。
func fishingOpenWater(w *world.World, x, y, z float64) bool {
	if w == nil {
		return false
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	for dy := -1; dy <= 2; dy++ {
		if _, ok := world.SectionIndex(by + dy); !ok {
			return false
		}
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				state := w.BlockAt(bx+dx, by+dy, bz+dz)
				if !isWaterState(state) && !registry.IsWaterloggedState(state) {
					return false
				}
			}
		}
	}
	return true
}

// fishingLootEntry 是钓鱼战利品表中的一项。权重对应原版 fishing 战利品表
// 的常用近似值；未建模的随机附魔/损坏状态在文档中标注。
type fishingLootEntry struct {
	name   string
	weight int
}

var fishingFishLoot = []fishingLootEntry{
	{"minecraft:cod", 60},
	{"minecraft:salmon", 25},
	{"minecraft:tropical_fish", 2},
	{"minecraft:pufferfish", 13},
}

var fishingJunkLoot = []fishingLootEntry{
	{"minecraft:lily_pad", 17},
	{"minecraft:leather_boots", 10},
	{"minecraft:leather", 10},
	{"minecraft:bone", 10},
	{"minecraft:potion", 10},
	{"minecraft:string", 5},
	{"minecraft:fishing_rod", 2},
	{"minecraft:bowl", 10},
	{"minecraft:stick", 5},
	{"minecraft:ink_sac", 1},
	{"minecraft:tripwire_hook", 10},
	{"minecraft:rotten_flesh", 10},
}

var fishingTreasureLoot = []fishingLootEntry{
	{"minecraft:bow", 1},
	{"minecraft:enchanted_book", 1},
	{"minecraft:fishing_rod", 1},
	{"minecraft:name_tag", 1},
	{"minecraft:nautilus_shell", 1},
	{"minecraft:saddle", 1},
}

// fishingCategoryWeights 返回原版 fishing 根战利品表的三类权重。
//
// 原版条目：fish weight=85 quality=-1、junk weight=10 quality=-2、
// treasure weight=5 quality=+2；luck（海之眷顾）通过 weight+quality*luck
// 调整，权重下限为 0。宝藏还要求 in_open_water，本实现暂未建模。
func fishingCategoryWeights(luck int32, openWater bool) (fish, junk, treasure int) {
	if luck < 0 {
		luck = 0
	}
	level := int(luck)
	fish = max(0, 85-level)
	junk = max(0, 10-2*level)
	if openWater {
		treasure = max(0, 5+2*level)
	}
	return fish, junk, treasure
}

// rollFishingLoot 按海之眷顾等级抽取钓鱼战利品。
// 使用原版根表的 quality 权重；不模拟 open_water、天气和每项战利品的
// 独立随机附魔/损坏状态。
func (s *Server) rollFishingLoot(luck int32, openWater bool) item.Stack {
	fishWeight, junkWeight, treasureWeight := fishingCategoryWeights(luck, openWater)
	if fishWeight+junkWeight+treasureWeight <= 0 {
		return item.Empty()
	}
	roll := s.nextInt(fishWeight + junkWeight + treasureWeight)
	var table []fishingLootEntry
	switch {
	case roll < fishWeight:
		table = fishingFishLoot
	case roll < fishWeight+junkWeight:
		table = fishingJunkLoot
	default:
		table = fishingTreasureLoot
	}
	total := 0
	for _, entry := range table {
		total += entry.weight
	}
	pick := s.nextInt(total)
	name := table[0].name
	for _, entry := range table {
		if pick < entry.weight {
			name = entry.name
			break
		}
		pick -= entry.weight
	}
	count := int32(1)
	if name == "minecraft:ink_sac" {
		count = 10 // 原版 junk 表用 set_count(10) 设置墨囊数量。
	}
	stack, err := item.FromName(name, count)
	if err != nil {
		return item.Empty()
	}
	return stack
}

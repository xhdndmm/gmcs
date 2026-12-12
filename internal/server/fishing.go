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
// 等待 100–599 tick（鱼饵每级减少 100 tick），再经过 20–80 tick 靠近与
// 20–40 tick 咬钩窗口。玩家在窗口内再次使用鱼竿收杆，按原版三类战利品
// （鱼/垃圾/宝藏）抽取并损耗 1 点鱼竿耐久。创造模式不损耗耐久。
// 浮标只在玩家主手或副手仍持有鱼竿时存活；切换物品后浮标消失且不扣耐久
// （原版 FishingRodItem/钓鱼浮标生命周期的近似，见 tickFishingBobberLocked）。
//
// 实现边界：浮标不作为独立实体表管理，而是复用 arrows 投射物表（同样需要
// 实体跟踪、Add/Remove 与位置同步）；已实现钩住掉落物/生物/玩家的基础跟随
// 与收杆拉力、天气等待修正、靠近粒子、垃圾耐久和宝藏随机附魔。仍未与原版
// 逐项对拍流体源/开阔水域体积、实体钩住的全部边界以及粒子/音效节奏。
// 这些差异记录在 docs/TODO.md，不能把本实现描述为“与原版完全一致”。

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

// fishingParticle 是一次待广播的鱼群靠近粒子。
type fishingParticle struct {
	dim     world.Dimension
	x, y, z float64
	id      int32
}

// tickFishingBobberLocked 推进一支钓鱼浮标。调用方持有 s.entityMu。
// 返回后由 tickArrows 统一发送位置包、移除包和音效。
func (s *Server) tickFishingBobberLocked(a *arrowEntity, players []*session,
	moves *[]arrowMove, removals *[]arrowRemoval, sounds *[]fishingSound, particles *[]fishingParticle) {
	owner := s.playerByEntityID(a.OwnerID)
	if a.AgeTicks > arrowLifetimeTicks || owner == nil || owner.isDead() || owner.dimensionID() != a.Dim {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}
	// 原版玩家切走鱼竿后浮标与钓线消失，且不扣除鱼竿耐久。只在收杆时
	// 检查手持物品不足以覆盖该生命周期；这里每 tick 检查主手/副手。
	if !fishingRodHeld(owner) {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}
	ox, _, oz, _, _ := owner.playerPosition()
	if math.Hypot(ox-a.X, oz-a.Z) > fishingMaxDistance {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}

	// 已钩住实体：浮标跟随目标；收杆时才施加拉力（原版 FishingHook 的
	// hookedIn 只在 retrieve 时 pullEntity）。
	if a.FishingHookedItem != 0 || a.FishingHookedMob != 0 || a.FishingHookedPlayer != 0 {
		var x, y, z float64
		valid := false
		switch {
		case a.FishingHookedItem != 0:
			if item := s.items[a.FishingHookedItem]; item != nil && item.Dim == a.Dim {
				x, y, z, valid = item.X, item.Y, item.Z, true
			}
		case a.FishingHookedMob != 0:
			if m := s.mobs[a.FishingHookedMob]; m != nil && !m.Dead && m.Dim == a.Dim {
				x, y, z, valid = m.X, m.Y, m.Z, true
			}
		case a.FishingHookedPlayer != 0:
			if target := s.playerByEntityID(a.FishingHookedPlayer); target != nil && target.dimensionID() == a.Dim {
				tx, ty, tz, _, _ := target.playerPosition()
				x, y, z, valid = tx, ty, tz, true
			}
		}
		if !valid {
			s.removeFishingBobberLocked(a, owner, removals)
			return
		}
		a.X, a.Y, a.Z = x, y+0.8, z
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				0, 0, 0, 0, 0, true),
			x: a.X, z: a.Z,
		})
		return
	}

	// 浮标飞行/漂浮时碰到实体会钩住它（原版 FishingHook.checkCollision）。
	// 掉落物优先，生物/玩家其次；跳过浮标主人。
	for id, item := range s.items {
		if item == nil || item.Dim != a.Dim {
			continue
		}
		if math.Abs(item.X-a.X) > 0.55 || math.Abs(item.Y+0.1-a.Y) > 0.55 || math.Abs(item.Z-a.Z) > 0.55 {
			continue
		}
		a.FishingHookedItem = id
		a.X, a.Y, a.Z = item.X, item.Y+0.2, item.Z
		s.pauseFishingForHookLocked(a)
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, 0, 0, true), x: a.X, z: a.Z})
		return
	}
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != a.Dim {
			continue
		}
		if math.Abs(m.X-a.X) > 0.55 || math.Abs(m.Y+0.5-a.Y) > 0.75 || math.Abs(m.Z-a.Z) > 0.55 {
			continue
		}
		a.FishingHookedMob = m.ID
		a.X, a.Y, a.Z = m.X, m.Y+0.8, m.Z
		s.pauseFishingForHookLocked(a)
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, 0, 0, true), x: a.X, z: a.Z})
		return
	}
	for _, target := range players {
		if target == nil || target.entityID == a.OwnerID || !target.isJoined() || target.dimensionID() != a.Dim {
			continue
		}
		px, py, pz, _, _ := target.playerPosition()
		if math.Abs(px-a.X) > 0.55 || math.Abs(py+0.9-a.Y) > 0.9 || math.Abs(pz-a.Z) > 0.55 {
			continue
		}
		a.FishingHookedPlayer = target.entityID
		a.X, a.Y, a.Z = px, py+0.8, pz
		s.pauseFishingForHookLocked(a)
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, 0, 0, true), x: a.X, z: a.Z})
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
				if a.AgeTicks%4 == 0 {
					if particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:fishing"); ok {
						*particles = append(*particles, fishingParticle{dim: a.Dim, x: a.X, y: a.Y + 0.2, z: a.Z, id: particleID})
					}
				}
				// 原版 FishingHook.catchingFish：靠近计时器按 weather 修正
				// step（雨天 +1、上方被遮挡 -1）。两个 nextFloat 判定在
				// 每 tick 都消耗，保持随机流顺序。
				step := 1
				if s.fxNextFloat() < 0.25 && s.isRainingAt(a.Dim, int(math.Floor(a.X)), int(math.Floor(a.Y+1)), int(math.Floor(a.Z))) {
					step++
				}
				if s.fxNextFloat() < 0.5 {
					if w := s.worldFor(a.Dim); w != nil && !skyExposedAt(w, int(math.Floor(a.X)), int(math.Floor(a.Y+1)), int(math.Floor(a.Z))) {
						step--
					}
				}
				if step < 0 {
					step = 0
				}
				a.FishingApproach -= step
				if a.FishingApproach <= 0 {
					a.FishingBite = fishingBiteMin + s.nextInt(fishingBiteRange)
					if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.splash"); ok {
						*sounds = append(*sounds, fishingSound{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, id: sound, volume: 1, pitch: 1})
					}
				}
			} else if a.FishingWait > 0 {
				// 原版雨天会缩短等待时间（FishingHook 在雨中额外推进 wait）。
				// gmcs 用"雨中每 tick 扣 2、晴天扣 1"近似；只影响等待阶段，
				// 不改变靠近/咬钩窗口与随机数消费顺序。
				decrease := 1
				if s.isRainingAt(a.Dim, int(math.Floor(a.X)), int(math.Floor(a.Y+1)), int(math.Floor(a.Z))) {
					decrease = 2
				}
				a.FishingWait -= decrease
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
	// 浮标沉入水底。等待阶段固定每 tick -1；靠近阶段的天气修正见上方。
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

// fishingRodHeld 报告玩家主手或副手是否仍持有鱼竿。原版钓鱼浮标只在这两种
// 手持槽位仍有鱼竿时继续存在；切换物品会立即清除浮标（不损耗耐久）。
func fishingRodHeld(player *session) bool {
	if player == nil {
		return false
	}
	for _, slot := range [2]int{player.selectedHotbarSlot(), item.SlotOffhand} {
		if isItem(player.inventory.Get(slot), "minecraft:fishing_rod") {
			return true
		}
	}
	return false
}

// pauseFishingForHookLocked 清空浮标的钓鱼计时（钩住实体后不再咬钩）。
func (s *Server) pauseFishingForHookLocked(a *arrowEntity) {
	a.FishingInWater = false
	a.FishingWait = 0
	a.FishingApproach = 0
	a.FishingBite = 0
	a.VelX, a.VelY, a.VelZ = 0, 0, 0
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
	return isWaterState(w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))))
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
	soundX, soundY, soundZ := bobber.X, bobber.Y, bobber.Z
	s.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.throw"); ok {
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(sound, protocol.SoundCategoryPlayer, soundX, soundY, soundZ, 0.5, 0.4, 0),
			soundX, soundZ, s.playerSnapshot())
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
	caught := bobber.FishingBite > 0 && bobber.FishingHookedItem == 0 &&
		bobber.FishingHookedMob == 0 && bobber.FishingHookedPlayer == 0
	dim, x, y, z := bobber.Dim, bobber.X, bobber.Y, bobber.Z
	// 钩住实体时收杆施加一次朝向玩家的拉力（原版 FishingHook.pullEntity）。
	px, py, pz, _, _ := player.playerPosition()
	pull := func(ex, ey, ez float64) (float64, float64, float64) {
		dx, dy, dz := px-ex, py+0.5-ey, pz-ez
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance < 1e-3 {
			return 0, 0.1, 0
		}
		return dx / distance * 0.25, dy/distance*0.25 + 0.04, dz / distance * 0.25
	}
	switch {
	case bobber.FishingHookedItem != 0:
		if hooked := s.items[bobber.FishingHookedItem]; hooked != nil && hooked.Dim == bobber.Dim {
			vx, vy, vz := pull(hooked.X, hooked.Y, hooked.Z)
			hooked.VelX += vx
			hooked.VelY += vy
			hooked.VelZ += vz
		}
	case bobber.FishingHookedMob != 0:
		if hooked := s.mobs[bobber.FishingHookedMob]; hooked != nil && !hooked.Dead && hooked.Dim == bobber.Dim {
			if w := s.worldFor(bobber.Dim); w != nil {
				s.moveMobToward(w, hooked, px, pz, 0.35)
			}
		}
	case bobber.FishingHookedPlayer != 0:
		if hooked := s.playerByEntityID(bobber.FishingHookedPlayer); hooked != nil {
			hx, hy, hz, _, _ := hooked.playerPosition()
			vx, vy, vz := pull(hx, hy, hz)
			hooked.tryWrite(protocol.EncodeEntityVelocity(hooked.entityID, vx, vy, vz))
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

// fishingOpenWater 复刻原版 FishingHook.isOpenWater 的方块谓词：以浮标
// 所在方块为基准，检查 x/z ±2、y−1..+2 的 5×5×4 体积是否全部为水源
// 且碰撞形状为空。流动水和 stair/slab 等 waterlogged 固体都不算 open water。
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
				state := w.BlockAtNoLoad(bx+dx, by+dy, bz+dz)
				info, ok := fluidInfoForFlow(state)
				if !ok || info.name != waterBlockName || !info.source ||
					len(registry.BlockStateShape(state)) != 0 {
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
// 使用原版根表的 quality 权重；junk 皮革靴/鱼竿模拟 set_damage，
// 仍不模拟每项战利品的独立随机附魔。
func (s *Server) rollFishingLoot(luck int32, openWater bool) item.Stack {
	fishWeight, junkWeight, treasureWeight := fishingCategoryWeights(luck, openWater)
	if fishWeight+junkWeight+treasureWeight <= 0 {
		return item.Empty()
	}
	roll := s.nextInt(fishWeight + junkWeight + treasureWeight)
	var table []fishingLootEntry
	junkCategory := false
	switch {
	case roll < fishWeight:
		table = fishingFishLoot
	case roll < fishWeight+junkWeight:
		table = fishingJunkLoot
		junkCategory = true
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
	// 原版 junk 表中的皮革靴/鱼竿带 set_damage；不生成已损坏物品。
	if junkCategory && (name == "minecraft:leather_boots" || name == "minecraft:fishing_rod") {
		if maxDamage, ok := registry.MaxDamage(stack.ItemID); ok && maxDamage > 1 {
			stack.Damage = 1 + int32(s.nextInt(int(maxDamage-1)))
		}
	}
	if !junkCategory && (name == "minecraft:bow" || name == "minecraft:fishing_rod" || name == "minecraft:enchanted_book") {
		s.enchantFishingTreasure(&stack)
	}
	return stack
}

// enchantFishingTreasure 近似原版 enchant_randomly：随机选择一条可作用于
// 该物品（附魔书除外）的非诅咒附魔，等级 1..max。未使用官方 on_random_loot
// 标签，具体附魔池可能与原版不同，已在文档标注。
func (s *Server) enchantFishingTreasure(stack *item.Stack) {
	candidates := make([]int32, 0, 16)
	book := registry.HasStoredEnchantments(stack.ItemID)
	for id := int32(0); id < int32(len(registry.EnchantmentNames)); id++ {
		if registry.EnchantmentIsCurse(id) {
			continue
		}
		if book || registry.EnchantmentSupported(id, stack.ItemID) {
			candidates = append(candidates, id)
		}
	}
	if len(candidates) == 0 {
		return
	}
	id := candidates[s.nextInt(len(candidates))]
	maxLevel, ok := registry.EnchantmentMaxLevel(id)
	if !ok || maxLevel < 1 {
		maxLevel = 1
	}
	level := int32(1)
	if maxLevel > 1 {
		level += int32(s.nextInt(int(maxLevel)))
	}
	stack.Enchantments = []item.EnchantmentEntry{{ID: id, Level: level}}
}

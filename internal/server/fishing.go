//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type fishingCachedIDs struct {
	rodItemID        int32
	bobberEntityID   int32
	bobberEntityOK   bool
	splashSoundID    int32
	splashSoundOK    bool
	throwSoundID     int32
	throwSoundOK     bool
	retrieveSoundID  int32
	retrieveSoundOK  bool
	bubbleParticleID int32
	bubbleParticleOK bool
	fishParticleID   int32
	fishParticleOK   bool
}

var (
	fishingIDsOnce  sync.Once
	fishingIDsCache fishingCachedIDs
)

func fishingIDs() fishingCachedIDs {
	fishingIDsOnce.Do(func() {
		fishingIDsCache.rodItemID = registry.ItemIDs["minecraft:fishing_rod"]
		fishingIDsCache.bobberEntityID, fishingIDsCache.bobberEntityOK = registry.StaticEntryID("minecraft:entity_type", "minecraft:fishing_bobber")
		fishingIDsCache.splashSoundID, fishingIDsCache.splashSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.splash")
		fishingIDsCache.throwSoundID, fishingIDsCache.throwSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.throw")
		fishingIDsCache.retrieveSoundID, fishingIDsCache.retrieveSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.fishing_bobber.retrieve")
		fishingIDsCache.bubbleParticleID, fishingIDsCache.bubbleParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:bubble")
		fishingIDsCache.fishParticleID, fishingIDsCache.fishParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:fishing")
	})
	return fishingIDsCache
}

// 钓鱼：鱼竿抛出后生成服务器控制的 fishing_bobber 投射物，浮标落入水体后
// 等待 100–599 tick（鱼饵每级减少 100 tick），再经过 20–80 tick 靠近与
// 20–40 tick 咬钩窗口。玩家在窗口内再次使用鱼竿收杆，按原版三类战利品
// （鱼/垃圾/宝藏）抽取，并按收杆结果损耗 0/1/2/3/5 点鱼竿耐久。
// 创造模式不损耗耐久。
// 浮标只在玩家主手或副手仍持有鱼竿时存活；切换物品后浮标消失且不扣耐久
// （原版 FishingRodItem/钓鱼浮标生命周期的近似，见 tickFishingBobberLocked）。
//
// 实现边界：浮标不作为独立实体表管理，而是复用 arrows 投射物表（同样需要
// 实体跟踪、Add/Remove 与位置同步）；已实现钩住掉落物/生物/玩家的基础跟随
// 与收杆拉力、天气等待修正、靠近阶段鱼群/气泡粒子、宝藏随机附魔、鱼竿
// 耐久分档（空竿/落地/钓获/钩住实体）以及 5×5×4 open_water 判定。
// 粒子轨迹、耐久分档与 open_water 的水下方块按 1.21.11 反编译行为近似，
// 仍未与真实客户端逐帧对拍；差异记录在 docs/TODO.md，不能把本实现描述为
// “与原版完全一致”。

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
	fishingMaxDistance   = 32.0
	fishingMaxDistanceSq = fishingMaxDistance * fishingMaxDistance
)

// fishingSound 是一次待广播的浮标音效（tick 锁外发送）。
type fishingSound struct {
	dim           world.Dimension
	x, y, z       float64
	id            int32
	volume, pitch float32
}

// fishingParticle 是一次待广播的鱼群靠近粒子。
// distX/distY/distZ、speed、count 对应原版 Level.sendParticles 的偏移/速度、
// 速度上限与数量参数；count=0 表示单个带速度的钓鱼粒子。
type fishingParticle struct {
	dim                 world.Dimension
	x, y, z             float64
	distX, distY, distZ float32
	speed               float32
	count               int32
	id                  int32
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
	if !finiteFloat(a.X) || !finiteFloat(a.Y) || !finiteFloat(a.Z) ||
		!finiteFloat(a.VelX) || !finiteFloat(a.VelY) || !finiteFloat(a.VelZ) {
		s.removeFishingBobberLocked(a, owner, removals)
		return
	}
	ox, _, oz, _, _ := owner.playerPosition()
	dxOwner, dzOwner := ox-a.X, oz-a.Z
	if !finiteFloat(dxOwner) || !finiteFloat(dzOwner) || dxOwner*dxOwner+dzOwner*dzOwner > fishingMaxDistanceSq {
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
			if target := s.playerByEntityID(a.FishingHookedPlayer); target != nil && target.isJoined() && !target.isDead() && target.dimensionID() == a.Dim {
				tx, ty, tz, _, _ := target.playerPosition()
				x, y, z, valid = tx, ty, tz, true
			}
		}
		if !valid {
			s.removeFishingBobberLocked(a, owner, removals)
			return
		}
		a.FishingOnGround = false
		a.X, a.Y, a.Z = x, y+0.8, z
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				0, 0, 0, a.Yaw, a.Pitch, true),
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
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, a.Yaw, a.Pitch, true), x: a.X, z: a.Z})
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
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, a.Yaw, a.Pitch, true), x: a.X, z: a.Z})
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
		*moves = append(*moves, arrowMove{dim: a.Dim, packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z, 0, 0, 0, a.Yaw, a.Pitch, true), x: a.X, z: a.Z})
		return
	}

	w := s.worldFor(a.Dim)
	if a.FishingInWater {
		// 水体被移除/替换后浮标重新下落；否则保持在水面并推进等待/咬钩计时。
		if !fishingWaterAt(w, a.X, a.Y-0.1, a.Z) {
			a.FishingInWater = false
			a.FishingWait = 0
			a.FishingApproach = 0
			a.FishingBite = 0
		} else {
			a.FishingOnGround = false
			// 漂浮阶段仍受水流与气泡柱推动：原版钓鱼浮标不是静止锚点。
			oldX, oldY, oldZ := a.X, a.Y, a.Z
			if w != nil {
				if inBubble, upward := bubbleColumnAt(w, a.X, a.Y-0.1, a.Z); inBubble {
					a.VelX, a.VelY, a.VelZ = 0, 0, 0
					step := 0.1
					if !upward {
						step = -0.1
					}
					box := world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
						MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
					a.Y += w.ClipMove(box, 1, step)
				} else {
					box := world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
						MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
					fx, _, fz := s.itemWaterFlowPush(w, box, a.VelX, a.VelZ)
					a.VelX = (a.VelX + fx) * 0.98
					a.VelZ = (a.VelZ + fz) * 0.98
					dx := w.ClipMove(box, 0, a.VelX)
					a.X += dx
					box = world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
						MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
					dz := w.ClipMove(box, 2, a.VelZ)
					a.Z += dz
				}
			}
			if a.FishingBite > 0 {
				a.FishingBite--
				if a.FishingBite == 0 {
					// 咬钩窗口结束仍未收杆：鱼逃走，重新等待。
					a.FishingWait = s.fishingWaitTicks(a.FishingLure)
				}
			} else if a.FishingApproach > 0 {
				// 原版 FishingHook.catchingFish：靠近计时器按 weather 修正
				// step（雨天 +1、上方被遮挡 -1）。两个 nextFloat 判定在
				// 每 tick 都消耗，保持随机流顺序；先递减再生成粒子，与
				// 原版 timeUntilHooked 的消费顺序一致。
				step := 1
				if s.fxNextFloat() < 0.25 && s.isRainingAt(a.Dim, int(math.Floor(a.X)), int(math.Floor(a.Y+1)), int(math.Floor(a.Z))) {
					step++
				}
				if s.fxNextFloat() < 0.5 {
					if w != nil && !skyExposedAt(w, int(math.Floor(a.X)), int(math.Floor(a.Y+1)), int(math.Floor(a.Z))) {
						step--
					}
				}
				if step < 0 {
					step = 0
				}
				a.FishingApproach -= step
				if a.FishingApproach > 0 {
					s.fishingApproachParticlesLocked(a, particles)
				} else {
					a.FishingBite = fishingBiteMin + s.nextInt(fishingBiteRange)
					if ids := fishingIDs(); ids.splashSoundOK {
						*sounds = append(*sounds, fishingSound{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, id: ids.splashSoundID, volume: 1, pitch: 1})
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
			if a.X != oldX || a.Y != oldY || a.Z != oldZ {
				*moves = append(*moves, arrowMove{
					dim: a.Dim,
					packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
						a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
					x: a.X, z: a.Z,
				})
			}
			return
		}
	}

	if w == nil {
		return
	}
	startX, startY, startZ := a.X, a.Y, a.Z
	a.VelY -= fishingBobberGravity
	a.VelX *= fishingBobberDrag
	a.VelY *= fishingBobberDrag
	a.VelZ *= fishingBobberDrag
	hitBlock := false
	hitGround := false
	box := world.Box{MinX: a.X - 0.15, MinY: a.Y - 0.15, MinZ: a.Z - 0.15,
		MaxX: a.X + 0.15, MaxY: a.Y + 0.15, MaxZ: a.Z + 0.15}
	if clipped := w.ClipMove(box, 1, a.VelY); clipped != a.VelY {
		a.Y += clipped
		hitBlock = true
		hitGround = a.VelY < 0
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
	// 只有向下碰撞才算落地（原版 onGround）；水平撞墙不应让收杆耐久
	// 跳到“落地”分档。
	a.FishingOnGround = hitGround
	if hitBlock {
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
	}

	// 浮标中心进入水方块即开始钓鱼；把高度贴到水面附近，避免客户端看到
	// 浮标沉入水底。等待阶段固定每 tick -1；靠近阶段的天气修正见上方。
	if fishingWaterAt(w, a.X, a.Y, a.Z) {
		a.FishingInWater = true
		a.FishingOnGround = false
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
		a.Y = math.Floor(a.Y) + 0.8
		// 入水后取消飞行阶段残留下落速度，后续由漂浮分支处理水流/气泡。
		a.FishingWait = s.fishingWaitTicks(a.FishingLure)
		if ids := fishingIDs(); ids.splashSoundOK {
			*sounds = append(*sounds, fishingSound{dim: a.Dim, x: a.X, y: a.Y, z: a.Z, id: ids.splashSoundID, volume: 1, pitch: 1})
		}
		// F45：入水同一帧补水花粒子（只新增广播）。
		if particle, ok := fishingWaterEntryParticleF45(a.Dim, a.X, a.Y, a.Z); ok {
			*particles = append(*particles, particle)
		}
	}

	if a.X != startX || a.Y != startY || a.Z != startZ {
		*moves = append(*moves, arrowMove{
			dim: a.Dim,
			packet: protocol.EncodeEntityPositionSync(a.ID, a.X, a.Y, a.Z,
				a.VelX, a.VelY, a.VelZ, a.Yaw, a.Pitch, true),
			x: a.X, z: a.Z,
		})
	}
}

// fishingApproachParticlesLocked 生成原版 FishingHook.catchingFish 靠近阶段
// 的鱼群粒子：每 tick 按 fishAngle 围绕浮标偏移，偏移量随 timeUntilHooked
// （FishingApproach）缩短而收拢；15% 概率额外生成气泡。原版用 nextGaussian
// 更新角度并做客户端粒子随机化，gmcs 用 Box-Muller 近似同一分布；粒子
// 数量/速度按 1.21.11 sendParticles 参数设置。
func (s *Server) fishingApproachParticlesLocked(a *arrowEntity, particles *[]fishingParticle) {
	w := s.worldFor(a.Dim)
	if w == nil {
		return
	}
	a.FishingFishAngle += s.fishingNextGaussian() * 4
	angle := a.FishingFishAngle * math.Pi / 180
	sin, cos := math.Sincos(angle)
	fishX := a.X + sin*float64(a.FishingApproach)*0.1
	fishY := math.Floor(a.Y) + 0.1
	fishZ := a.Z + cos*float64(a.FishingApproach)*0.1
	// 原版检查 e-1 处方块（水面方块下方）是否为 minecraft:water；一格
	// 浅水或水下植物不会生成鱼群粒子。这里的 isWaterState 对应
	// BlockState.is(Blocks.WATER)，包含任意 level 的水方块。
	below := w.BlockAtNoLoad(int(math.Floor(fishX)), int(math.Floor(fishY-1)), int(math.Floor(fishZ)))
	if !isWaterState(below) {
		return
	}
	ids := fishingIDs()
	if s.fxNextFloat() < 0.15 {
		if ids.bubbleParticleOK {
			*particles = append(*particles, fishingParticle{
				dim: a.Dim, x: fishX, y: fishY - 0.1, z: fishZ,
				distX: float32(sin), distY: 0.1, distZ: float32(cos),
				count: 1, id: ids.bubbleParticleID,
			})
		}
	}
	if ids.fishParticleOK {
		*particles = append(*particles, fishingParticle{
			dim: a.Dim, x: fishX, y: fishY, z: fishZ,
			distX: float32(cos * 0.04), distY: 0.01, distZ: float32(-sin * 0.04),
			speed: 1, id: ids.fishParticleID,
		})
	}
}

// fishingNextGaussian 用 Box-Muller 近似原版 RandomSource.nextGaussian。
// 原版每个靠近 tick 消耗一次高斯随机；gmcs 的随机流独立于 Java，
// 只保证分布近似，不逐 tick 对拍。
func (s *Server) fishingNextGaussian() float64 {
	u1 := float64(s.fxNextFloat())
	if u1 < 1e-12 {
		u1 = 1e-12
	}
	u2 := float64(s.fxNextFloat())
	return math.Sqrt(-2*math.Log(u1)) * math.Cos(2*math.Pi*u2)
}

// fishingRodHeld 报告玩家主手或副手是否仍持有鱼竿。原版钓鱼浮标只在这两种
// 手持槽位仍有鱼竿时继续存在；切换物品会立即清除浮标（不损耗耐久）。
func fishingRodHeld(player *session) bool {
	if player == nil {
		return false
	}
	rodID := fishingIDs().rodItemID
	if rodID <= 0 {
		return false
	}
	main := player.inventory.Get(player.selectedHotbarSlot())
	if !main.IsEmpty() && main.ItemID == rodID {
		return true
	}
	off := player.inventory.Get(item.SlotOffhand)
	return !off.IsEmpty() && off.ItemID == rodID
}

// pauseFishingForHookLocked 清空浮标的钓鱼计时（钩住实体后不再咬钩）。
func (s *Server) pauseFishingForHookLocked(a *arrowEntity) {
	a.FishingInWater = false
	a.FishingOnGround = false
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

// fishingWaterFluidBlocks 是原版流体状态为水源、碰撞形状为空的水下方块。
// 依据 1.21.11 SeagrassBlock/KelpBlock/BubbleColumnBlock 的 getFluidState()
// 返回水源；FishingHook.isOpenWater 只要求流体为水源且碰撞形状为空，因此
// 这些方块应计入 open water，浮标落入其中也应开始钓鱼。
var fishingWaterFluidBlocks = map[string]bool{
	"minecraft:seagrass":      true,
	"minecraft:tall_seagrass": true,
	"minecraft:kelp":          true,
	"minecraft:kelp_plant":    true,
	"minecraft:bubble_column": true,
}

type r2107FishingWaterLUTData struct {
	minID uint16
	maxID uint16
	has   bool
	ids   []bool
}

var r2107FishingWaterLUT = sync.OnceValue(func() r2107FishingWaterLUTData {
	var data r2107FishingWaterLUTData
	var temp [64]uint16
	n := 0
	var overflow []uint16
	add := func(id uint16) {
		if !data.has || id < data.minID {
			data.minID = id
		}
		if !data.has || id > data.maxID {
			data.maxID = id
		}
		data.has = true
		if n < len(temp) {
			temp[n] = id
			n++
		} else {
			overflow = append(overflow, id)
		}
	}
	for name := range fishingWaterFluidBlocks {
		id, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(id); ok && r.Name == name {
			for s := r.Start; ; s++ {
				add(s)
				if s == r.End {
					break
				}
			}
		} else {
			add(id)
		}
	}
	if !data.has {
		return data
	}
	data.ids = make([]bool, int(data.maxID-data.minID)+1)
	for i := 0; i < n; i++ {
		data.ids[temp[i]-data.minID] = true
	}
	for _, id := range overflow {
		data.ids[id-data.minID] = true
	}
	return data
})

func r2107IsFishingWaterFluidState(state uint16) bool {
	lut := r2107FishingWaterLUT()
	if !lut.has || state < lut.minID || state > lut.maxID {
		return false
	}
	return lut.ids[state-lut.minID]
}

// fishingWaterAt 报告坐标中心是否处于水或水下方块（任意 level）。
// waterlogged 固体不在此列：它们的碰撞形状会阻止浮标进入，若按水处理会把
// 浮标高度贴到方块内部；open_water 谓词另行按 source+空碰撞判定。
func fishingWaterAt(w *world.World, x, y, z float64) bool {
	if w == nil {
		return false
	}
	state := w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	if state == world.AirBlock {
		return false
	}
	if isWaterState(state) {
		return true
	}
	// 空碰撞的 waterlogged 方块（如发光地衣）流体状态也是水源，浮标可
	// 进入；带碰撞的含水台阶/楼梯不在此列，避免浮标被贴到方块内部。
	if registry.IsWaterloggedState(state) && !registry.BlockStateCollides(state) {
		return true
	}
	return r2107IsFishingWaterFluidState(state)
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
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	idsCache := fishingIDs()
	if !idsCache.bobberEntityOK {
		return
	}
	typeID := idsCache.bobberEntityID
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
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
	// 原版 FishingHook 构造时保存 lureSpeed/luck（仅海之眷顾），之后收杆
	// 使用捕获值；玩家中途换鱼竿不会改变已抛出浮标的鱼饵/海之眷顾等级。
	// 原版收杆时还会叠加玩家当前的 generic.luck 属性与幸运/霉运效果
	// （效果每级 ±1，属性含基础值与全部修饰符），见 fishingLuckBonus。
	luck := enchantLevel(stack, ids.luckOfTheSea)
	s.entityMu.Lock()
	bobber.Fishing = true
	bobber.NoDrop = true
	bobber.FishingLure = lure
	bobber.FishingLuck = luck
	soundX, soundY, soundZ := bobber.X, bobber.Y, bobber.Z
	s.entityMu.Unlock()
	player.fishingBobberID.Store(bobber.ID)
	if idsCache.throwSoundOK {
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(idsCache.throwSoundID, protocol.SoundCategoryPlayer, soundX, soundY, soundZ, 0.5, 0.4, 0),
			soundX, soundZ, s.playerSnapshot())
	}
}

// retrieveFishingBobber 收杆：删除浮标，咬钩窗口内则产出战利品并损耗耐久。
// 浮标不存在（已被 Tick 清理）时返回 false，让调用方继续抛竿。
func (s *Server) retrieveFishingBobber(player *session, id int32, slot int, stack item.Stack) bool {
	if s == nil || player == nil {
		return false
	}
	s.entityMu.Lock()
	bobber := s.arrows[id]
	if bobber == nil || !bobber.Fishing || bobber.OwnerID != player.entityID {
		s.entityMu.Unlock()
		return false
	}
	caught := bobber.FishingBite > 0 && bobber.FishingHookedItem == 0 &&
		bobber.FishingHookedMob == 0 && bobber.FishingHookedPlayer == 0
	damage := fishingRetrieveDamage(bobber.FishingHookedItem, bobber.FishingHookedMob,
		bobber.FishingHookedPlayer, caught, bobber.FishingOnGround)
	// 原版 FishingHook.retrieve 用「抛竿捕获的海之眷顾 + player.getLuck()」
	// 构造钓鱼战利品上下文；幸运/霉运在收杆时读取，抛竿后获得的效果同样
	// 影响本次战利品。
	luck := float64(bobber.FishingLuck) + player.fishingLuckBonus()
	dim, x, y, z := bobber.Dim, bobber.X, bobber.Y, bobber.Z
	// 钩住实体时收杆施加一次朝向玩家的拉力（原版 FishingHook.pullEntity）。
	px, py, pz, _, _ := player.playerPosition()
	pull := func(ex, ey, ez float64) (float64, float64, float64, bool) {
		if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) ||
			!finiteFloat(ex) || !finiteFloat(ey) || !finiteFloat(ez) {
			return 0, 0, 0, false
		}
		dx, dy, dz := px-ex, py+0.5-ey, pz-ez
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if !finiteFloat(distance) {
			return 0, 0, 0, false
		}
		if distance < 1e-3 {
			return 0, 0.1, 0, true
		}
		vx, vy, vz := dx/distance*0.25, dy/distance*0.25+0.04, dz/distance*0.25
		if !finiteFloat(vx) || !finiteFloat(vy) || !finiteFloat(vz) {
			return 0, 0, 0, false
		}
		return vx, vy, vz, true
	}
	switch {
	case bobber.FishingHookedItem != 0:
		if hooked := s.items[bobber.FishingHookedItem]; hooked != nil && hooked.Dim == bobber.Dim {
			if vx, vy, vz, ok := pull(hooked.X, hooked.Y, hooked.Z); ok {
				hooked.VelX += vx
				hooked.VelY += vy
				hooked.VelZ += vz
			}
		}
	case bobber.FishingHookedMob != 0:
		if hooked := s.mobs[bobber.FishingHookedMob]; hooked != nil && !hooked.Dead && hooked.Dim == bobber.Dim {
			if w := s.worldFor(bobber.Dim); w != nil {
				s.moveMobToward(w, hooked, px, pz, 0.35)
			}
		}
	case bobber.FishingHookedPlayer != 0:
		if hooked := s.playerByEntityID(bobber.FishingHookedPlayer); hooked != nil && hooked.isJoined() && !hooked.isDead() && hooked.dimensionID() == dim {
			hx, hy, hz, _, _ := hooked.playerPosition()
			if vx, vy, vz, ok := pull(hx, hy, hz); ok {
				hooked.tryWrite(protocol.EncodeEntityVelocity(hooked.entityID, vx, vy, vz))
			}
		}
	}
	delete(s.arrows, id)
	player.fishingBobberID.CompareAndSwap(id, 0)
	s.entityMu.Unlock()

	players := s.playerSnapshot()
	destroyID := [1]int32{id}
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy(destroyID[:]), x, z, players)
	if ids := fishingIDs(); ids.retrieveSoundOK {
		s.broadcastToNearby(dim,
			protocol.EncodeSoundEffect(ids.retrieveSoundID, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0),
			x, z, players)
	}
	if caught {
		loot := s.rollFishingLootLuck(luck, fishingOpenWater(s.worldFor(dim), x, y, z))
		if !loot.IsEmpty() {
			ox, _, oz, _, _ := player.playerPosition()
			dx, dz := ox-x, oz-z
			distance := math.Hypot(dx, dz)
			if distance < 1e-3 {
				dx, dz, distance = 0, 1, 1
			}
			s.spawnItem(dim, loot, x, y, z,
				dx/distance*0.12, 0.2, dz/distance*0.12, itemPickupDelayPlayer)
			player.awardCustomStat(protocol.CustomStatFishCaught, 1)
		}
		s.spawnXPOrbs(dim, x, y, z, int32(1+s.nextInt(6)))
	}
	s.damageFishingRod(player, slot, stack, damage)
	return true
}

// fishingRetrieveDamage 返回原版 FishingHook.retrieve 的鱼竿耐久损耗：
// 钩住掉落物 3、钩住生物/玩家 5、钓到鱼 1、空竿落在方块上 2、其余 0。
// 原版在 onGround 时用 2 覆盖，本实现让钩住实体优先；浮标跟随实体时通常
// 不满足 onGround，两个分支实际很少同时成立。
func fishingRetrieveDamage(hookedItem, hookedMob, hookedPlayer int32, caught, onGround bool) int32 {
	switch {
	case hookedItem != 0:
		return 3
	case hookedMob != 0 || hookedPlayer != 0:
		return 5
	case caught:
		return 1
	case onGround:
		return 2
	default:
		return 0
	}
}

// damageFishingRod 对鱼竿逐点判定不灭附魔后施加耐久损耗并同步槽位。
// 原版 ItemStack.hurtAndBreak 对 amount 个耐久点分别掷不灭概率，因此多点数
// 收杆（钩住实体 3/5 点）不能只掷一次。
func (s *Server) damageFishingRod(player *session, slot int, stack item.Stack, amount int32) {
	if s == nil || player == nil || amount <= 0 || player.gameModeID() == uint8(config.GameModeCreative) {
		return
	}
	applied := int32(0)
	for i := int32(0); i < amount; i++ {
		if !unbreakingSavesDurability(s, stack, false) {
			applied++
		}
	}
	if applied == 0 {
		return
	}
	expectedID := stack.ItemID
	player.damageInventoryItemMatching(slot, applied, func(cur item.Stack) bool {
		return cur.ItemID == expectedID
	})
}

// fishingOpenWaterState 复刻原版 FishingHook.isOpenWater 的单方块谓词：
// 碰撞形状为空，且流体状态为水源（含 waterlogged=true 的含水状态）或
// 水下方块（海草/海带/气泡柱）。流动水/下落水 level>0 的 source=false。
func fishingOpenWaterState(state uint16) bool {
	if registry.BlockStateCollides(state) {
		return false
	}
	if info, ok := fluidInfoForFlow(state); ok {
		return info.name == waterBlockName && info.source
	}
	return r2107IsFishingWaterFluidState(state)
}

// fishingOpenWater 复刻原版 FishingHook.isOpenWater 的方块谓词：以浮标
// 所在方块为基准，检查 x/z ±2、y−1..+2 的 5×5×4 体积是否全部为水源
// 且碰撞形状为空。流动水、下落水和 stair/slab 等 waterlogged 固体都不算
// open water；水草/气泡柱等无碰撞含水方块按原版计入。
func fishingOpenWater(w *world.World, x, y, z float64) bool {
	if w == nil {
		return false
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	yMin, yMax := by-1, by+2
	if _, ok := world.SectionIndex(yMin); !ok {
		return false
	}
	if _, ok := world.SectionIndex(yMax); !ok {
		return false
	}
	var colBuf [4]uint16
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			if w.LoadedColumn(bx+dx, yMin, yMax, bz+dz, colBuf[:]) < 4 {
				return false
			}
			for i := 0; i < 4; i++ {
				if !fishingOpenWaterState(colBuf[i]) {
					return false
				}
			}
		}
	}
	return true
}

// fishingLootEntry 是钓鱼战利品表中的一项。权重对应原版 fishing 战利品表
// 的常用近似值；宝藏随机附魔与 junk 损坏由 rollFishingLoot 处理。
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
// treasure weight=5 quality=+2；luck（海之眷顾 + 玩家幸运/霉运效果）通过
// weight+quality*luck 调整，每项权重下限为 0。luck 可以为负：霉运提高
// fish/junk 权重并降低 treasure 权重（原版
// LootPoolSingletonContainer.getWeight 的 max(floor(weight+quality*luck), 0)）。
// openWater=false 时 treasure 权重为 0（原版 in_open_water 条件）。
func fishingCategoryWeights(luck int32, openWater bool) (fish, junk, treasure int) {
	return fishingCategoryWeightsFloat(float64(luck), openWater)
}

// fishingCategoryWeightsFloat 按原版 LootPoolSingletonContainer.getWeight 的
// floor(weight + quality*luck) 计算三类权重（每项下限 0），支持非整数 luck。
func fishingCategoryWeightsFloat(luck float64, openWater bool) (fish, junk, treasure int) {
	if math.IsNaN(luck) || math.IsInf(luck, 0) {
		luck = 0
	}
	if luck < -1e6 {
		luck = -1e6
	} else if luck > 1e6 {
		luck = 1e6
	}
	fish = max(0, int(math.Floor(85-luck)))
	junk = max(0, int(math.Floor(10-2*luck)))
	if openWater {
		treasure = max(0, int(math.Floor(5+2*luck)))
	}
	return fish, junk, treasure
}

// fishingEffectLuck 返回幸运/霉运效果提供的钓鱼幸运加成：幸运每级 +1，
// 霉运每级 -1。与 generic.luck 属性的叠加见 fishingLuckBonus。
func (s *session) fishingEffectLuck() int32 {
	return s.effectLevel(registry.MobEffectLuck) - s.effectLevel(registry.MobEffectUnluck)
}

// fishingLuckBonus 对应原版 player.getLuck() 与幸运/霉运效果的合并：
// generic.luck 属性的最终值（含基础值与全部修饰符）加上效果等级差。
func (s *session) fishingLuckBonus() float64 {
	return s.attributeValue(attrLuck) + float64(s.fishingEffectLuck())
}

// rollFishingLoot 按总幸运值（海之眷顾 + 幸运/霉运效果）抽取钓鱼战利品（整数版本，
// 保留给既有调用方；支持浮点 generic.luck 的入口是 rollFishingLootLuck）。
// 使用原版根表的 quality 权重；junk 皮革靴/鱼竿模拟 set_damage，
// 宝藏弓/鱼竿/附魔书调用 enchantFishingTreasure 生成随机附魔。
func (s *Server) rollFishingLoot(luck int32, openWater bool) item.Stack {
	return s.rollFishingLootLuck(float64(luck), openWater)
}

const (
	fishingFishWeightTotal     = 100
	fishingJunkWeightTotal     = 100
	fishingTreasureWeightTotal = 6
)

// rollFishingLootLuck 使用浮点幸运值抽取钓鱼战利品（见 fishingCategoryWeightsFloat）。
func (s *Server) rollFishingLootLuck(luck float64, openWater bool) item.Stack {
	fishWeight, junkWeight, treasureWeight := fishingCategoryWeightsFloat(luck, openWater)
	if fishWeight+junkWeight+treasureWeight <= 0 {
		return item.Empty()
	}
	roll := s.nextInt(fishWeight + junkWeight + treasureWeight)
	var table []fishingLootEntry
	var total int
	junkCategory := false
	switch {
	case roll < fishWeight:
		table = fishingFishLoot
		total = fishingFishWeightTotal
	case roll < fishWeight+junkWeight:
		table = fishingJunkLoot
		total = fishingJunkWeightTotal
		junkCategory = true
	default:
		table = fishingTreasureLoot
		total = fishingTreasureWeightTotal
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

var r1508TreasureEnchantCache sync.Map // int32 -> []int32

// fishingTreasureEnchantCandidates 返回原版 treasure 表 enchant_randomly 的
// 候选附魔池：附魔书使用 #minecraft:on_random_loot 标签（原版带 options
// 时不再额外过滤诅咒）；弓/鱼竿等普通物品只取 supported_items 命中且
// 非诅咒的附魔（原版 enchant_randomly 无 options 时的 canEnchant 过滤）。
func fishingTreasureEnchantCandidates(itemID int32) []int32 {
	if cached, ok := r1508TreasureEnchantCache.Load(itemID); ok {
		return cached.([]int32)
	}
	var candidates []int32
	if registry.HasStoredEnchantments(itemID) {
		candidates = append([]int32(nil),
			registry.SyncTagEntries("minecraft:enchantment", "minecraft:on_random_loot")...)
	} else {
		candidates = make([]int32, 0, len(registry.EnchantmentNames))
		for id := int32(0); id < int32(len(registry.EnchantmentNames)); id++ {
			if registry.EnchantmentIsCurse(id) {
				continue
			}
			if registry.EnchantmentSupported(id, itemID) {
				candidates = append(candidates, id)
			}
		}
	}
	r1508TreasureEnchantCache.Store(itemID, candidates)
	return candidates
}

// enchantFishingTreasure 生成宝藏附魔。弓/鱼竿使用原版
// enchant_randomly：从 supported_items 命中的非诅咒附魔中随机选择一条，
// 等级在 1..max 之间（附魔注册表未暴露 min_level，按最小等级 1 处理）。
// 附魔书在原版宝藏表中使用 enchant_with_levels（5–17 级）；注册表没有
// 附魔能力/权重/min_level，无法逐项复刻附魔台选择，这里用等级预算近似
// 单条附魔的等级，仍保证不超过该附魔的 max_level。
func (s *Server) enchantFishingTreasure(stack *item.Stack) {
	candidates := fishingTreasureEnchantCandidates(stack.ItemID)
	if len(candidates) == 0 {
		return
	}
	id := candidates[s.nextInt(len(candidates))]
	maxLevel, ok := registry.EnchantmentMaxLevel(id)
	if !ok || maxLevel < 1 {
		maxLevel = 1
	}
	level := int32(1)
	if registry.HasStoredEnchantments(stack.ItemID) {
		level = s.fishingBookEnchantLevel(maxLevel)
	} else if maxLevel > 1 {
		level += int32(s.nextInt(int(maxLevel)))
	}
	stack.Enchantments = []item.EnchantmentEntry{{ID: id, Level: level}}
}

// fishingBookEnchantLevel 近似原版 EnchantWithLevelsFunction：先按
// [5,17] 抽取附魔等级预算，再叠加两次 nextInt(level/4+1)（对应
// EnchantmentHelper.getEnchantmentCost 的随机加成），最后按预算的四分之一加一
// 估计单条附魔等级。原版还可能生成多条附魔；gmcs 仍只生成一条，避免在
// 缺少 min_level/weight/enchantability 数据时伪造附魔台逐项选择。
func (s *Server) fishingBookEnchantLevel(maxLevel int32) int32 {
	budget := 5 + s.nextInt(13)
	budget += s.nextInt(budget/4 + 1)
	budget += s.nextInt(budget/4 + 1)
	cap := 1 + budget/4
	if int(maxLevel) < cap {
		cap = int(maxLevel)
	}
	if cap < 1 {
		cap = 1
	}
	return int32(1 + s.nextInt(cap))
}

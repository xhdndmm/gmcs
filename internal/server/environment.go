//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 玩家环境效果：岩浆/着火/溺水/岩浆块。数值与判定对齐原版
// Entity.baseTick / lavaHurt / lavaIgnite 与 LivingEntity 的氧气结算：
//
//   - 接触岩浆：点燃 15 秒，并受到 4 点岩浆伤害（伤害受 0.5 秒受伤
//     无敌帧限制，即每秒约 8 点）；
//   - 着火：每 20 tick（1 秒）受到 1 点火焰伤害；在岩浆中不结算
//     （由岩浆伤害取代）；身体入水立即熄灭；
//   - 溺水：头部浸水时氧气每 tick 下降，耗尽（-20）后归零并立即受到
//     2 点溺水伤害，之后约每秒一次；
//   - 岩浆块：站在其顶面时每 0.5 秒 1 点伤害（潜行不免疫）；
//   - 创造/旁观模式的免伤与死亡消息细节由 applyDamage / damagePlayerWithMessage 处理。
//
// 着火与氧气通过 Set Entity Data 同步（变化时才发送）：
// 索引 0 的字节是实体共享标志（bit0 = 着火），索引 1 的 VarInt 是氧气值。
const (
	// maxPlayerAir 是满氧气值（15 秒 = 300 tick）。
	maxPlayerAir = 300
	// lavaFireTicks 是岩浆点燃的着火时长（15 秒）。
	lavaFireTicks = 15 * 20
	// envLavaDamage 是每次岩浆伤害结算的数值（4 点）。
	envLavaDamage = 4
	// envFireDamage 是每秒火焰伤害（1 点）。
	envFireDamage = 1
	// envDrownDamage 是每次溺水伤害结算的数值（2 点）。
	envDrownDamage = 2
	// envMagmaDamage 是岩浆块每 0.5 秒的伤害（1 点）。
	envMagmaDamage = 1
	// envCactusDamage 是接触仙人掌每次结算的伤害（原版 CactusBlock.entityInside
	// 造成 1 点，频率由 0.5 秒受伤无敌帧限制）。
	envCactusDamage = 1
)

// tickPlayerEnvironment 推进所有在线玩家的环境效果（由服务器 Tick 调用）。
func (s *Server) tickPlayerEnvironment(players []*session) {
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		player.tickPlayerRest()
		player.tickEnvironment(s, players)
	}
}

// tickEnvironment 推进单个玩家一帧的环境效果。
// 仅由服务器 Tick goroutine 调用。
func (s *session) tickEnvironment(server *Server, players []*session) {
	w := s.playerWorld()
	if w == nil {
		return
	}
	x, y, z, _, _ := s.playerPosition()
	s.tickWorldBorderDamage(server, x, z)
	// 火/水/岩浆/仙人掌判定：扫描玩家碰撞盒覆盖的方块（收缩 1e-7，与原版
	// Entity.checkInsideBlocks 的“与方块立方体严格重叠”一致），
	// 而不是只看脚部与上方一格。
	blocks := environmentInBox(w, playerBox(x, y, z))
	inFire, inWater, inLava := blocks.fire, blocks.water, blocks.lava

	// 岩浆：点燃 15 秒 + 结算岩浆伤害（无敌帧限制频率）。
	if inLava {
		if s.fireTicks.Load() < lavaFireTicks {
			s.fireTicks.Store(lavaFireTicks)
		}
		server.damagePlayerWithMessage(s, envLavaDamage, "lava", 0, server.lavaDamageTypeID, nil,
			"%s tried to swim in lava")
	}
	// 仙人掌：接触时受到 1 点伤害（原版 CactusBlock.entityInside 的
	// entity.hurt(damageSources().cactus(), 1.0F)；频率由 0.5 秒无敌帧限制）。
	if blocks.cactus {
		server.damagePlayerWithMessage(s, envCactusDamage, "cactus", 0, server.cactusDamageTypeID, nil,
			"%s was pricked to death")
	}
	// 流体推动：原版玩家在水中同样受水流/岩浆流推动。客户端负责位移，
	// 服务端发送实体速度包；骑乘载具时由载具物理处理，避免双重推动。
	if (inWater || inLava) && s.mountedVehicle.Load() == 0 {
		pushX, _, pushZ := server.itemWaterFlowPush(w, playerBox(x, y, z), 0, 0)
		if math.Hypot(pushX, pushZ) > 1e-8 {
			s.tryWrite(protocol.EncodeEntityVelocity(s.entityID, pushX, 0, pushZ))
		}
	}
	// 入水/细雪/降雨熄灭（原版 Entity.baseTick：入水、细雪、雨中或气泡柱
	// 时 clearFire；雨中判定为脚部方块与包围盒顶部方块各一次，见 entityInRain）。
	if inWater || blocks.powderSnow || server.entityInRain(s.dimensionID(), x, y, z, playerBox(x, y, z).MaxY) {
		s.fireTicks.Store(0)
	}
	// 着火：每秒 1 点火焰伤害并递减；岩浆中由岩浆伤害取代。
	if ticks := s.fireTicks.Load(); ticks > 0 {
		if ticks%20 == 0 && !inLava {
			server.damagePlayerWithMessage(s, envFireDamage, "fire", 0, server.fireDamageTypeID, nil,
				"%s burned to death")
		}
		s.fireTicks.Add(-1)
	}
	// 火方块：点燃 8 秒；玩家在火中每 tick 额外 +rand(1..2)（原版 BaseFireBlock
	// 的方块内效果：非火免实体先累加再取 igniteForSeconds(8) 下限；
	// 方块内效果在 baseTick 之后应用，因此入火当帧结束时着火时长就是完整值）。
	if inFire {
		ticks := s.fireTicks.Load() + 1 + int32(server.nextRandom()%2)
		if ticks < mobFireBlockTicks {
			ticks = mobFireBlockTicks
		}
		s.fireTicks.Store(ticks)
	}
	// 岩浆块：站在顶面时周期性伤害。
	if supportedAt(w, x, y, z) && fluidAt(w, x, y-0.1, z, world.MagmaBlock) {
		server.damagePlayerWithMessage(s, envMagmaDamage, "magma", 0, server.hotFloorDamageTypeID, nil,
			"%s discovered the floor was lava")
	}
	// 溺水：仅当眼睛（头部）浸水时氧气下降。
	// 呼吸附魔按原版 oxygen_bonus 属性把上限提高到 300 + 等级×20
	// （LivingEntity.getMaxAirSupply）；上限缓存在 airCapacity。
	maxAir := s.airCapacityValue()
	air := s.air.Load()
	waterBreathing := s.hasEffect(registry.MobEffectWaterBreathing)
	if headInWater(w, x, y, z) && !waterBreathing {
		if air > -20 {
			air--
		}
		if air <= -20 {
			air = 0
			server.damagePlayerWithMessage(s, envDrownDamage, "drowning", 0, server.drownDamageTypeID, nil,
				"%s drowned")
		}
	} else if waterBreathing && air < int32(maxAir) {
		air = int32(maxAir)
	} else if air < int32(maxAir) {
		air = int32(maxAir)
	}
	s.air.Store(air)
	s.syncEnvironmentMetadata(server, players, x, z)
}

// syncEnvironmentMetadata 把着火与氧气状态变化同步给附近玩家（含本人）。
func (s *session) syncEnvironmentMetadata(server *Server, players []*session, x, z float64) {
	onFire := s.fireTicks.Load() > 0
	if onFire != s.envFireSynced {
		s.envFireSynced = onFire
		var flags byte
		if onFire {
			flags = 1 // 实体共享标志 bit0：着火。
		}
		packet := protocol.EncodeEntityMetadataByte(s.entityID, 0, flags)
		server.broadcastToNearby(s.dimensionID(), packet, x, z, players)
	}
	// 氧气：跨过 20 的整数倍、重置或耗尽时同步（降低包量；客户端气泡
	// 按步长刷新，视觉可接受）。呼吸附魔会提高上限，重置值也随之变化。
	maxAir := int32(s.airCapacityValue())
	air := s.air.Load()
	if air != s.envAirSynced && (air == maxAir || air <= 0 || air%20 == 0) {
		s.envAirSynced = air
		packet := protocol.EncodeEntityMetadataVarInt(s.entityID, 1, air)
		server.broadcastToNearby(s.dimensionID(), packet, x, z, players)
	}
}

// fluidAt 报告方块坐标处的方块状态是否为指定方块（水/岩浆/岩浆块）。
func fluidAt(w *world.World, x, y, z float64, state uint16) bool {
	return w.BlockAt(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))) == state
}

// fluidKindAt 返回方块坐标处的流体种类（""=非流体、water、lava；任意等级）。
func fluidKindAt(w *world.World, x, y, z float64) string {
	state := w.BlockAt(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	if isWaterState(state) {
		return waterBlockName
	}
	if isLavaState(state) {
		return lavaBlockName
	}
	return ""
}

// entityBlockSpan 返回实体盒覆盖的方块坐标范围（盒内收 1e-7，与原版
// Entity.checkInsideBlocks 对 AABB 的处理一致：与方块立方体严格重叠的
// 方块才会触发方块内效果）。
func entityBlockSpan(box world.Box) (x0, y0, z0, x1, y1, z1 int) {
	const epsilon = 1e-7
	x0 = int(math.Floor(box.MinX + epsilon))
	y0 = int(math.Floor(box.MinY + epsilon))
	z0 = int(math.Floor(box.MinZ + epsilon))
	x1 = int(math.Floor(box.MaxX - epsilon))
	y1 = int(math.Floor(box.MaxY - epsilon))
	z1 = int(math.Floor(box.MaxZ - epsilon))
	return x0, y0, z0, x1, y1, z1
}

// environmentBlocks 是实体盒覆盖方块中包含的环境危害类别。
type environmentBlocks struct {
	fire, water, lava, cactus, powderSnow bool
}

// environmentInBox 扫描实体盒覆盖的方块，报告是否包含火/灵魂火、
// 水、岩浆（任意等级）或仙人掌。每 (x,z) 列做一次按列批量读取
// （玩家/生物盒最多覆盖 2×2 列、每列 1–3 层）。
func environmentInBox(w *world.World, box world.Box) environmentBlocks {
	var blocks environmentBlocks
	if w == nil {
		return blocks
	}
	x0, y0, z0, x1, y1, z1 := entityBlockSpan(box)
	var buf [8]uint16
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y += len(buf) {
				to := y + len(buf) - 1
				if to > y1 {
					to = y1
				}
				n := w.LoadedColumn(x, y, to, z, buf[:to-y+1])
				for i := 0; i < n; i++ {
					// 一次位表查询判定各类别（消息热路径每格一次）。
					kind := registry.StateKindOf(buf[i])
					switch {
					case kind&registry.StateKindFire != 0:
						blocks.fire = true
					case kind&registry.StateKindWater != 0:
						blocks.water = true
					case kind&registry.StateKindWaterlogged != 0:
						blocks.water = true
					case kind&registry.StateKindLava != 0:
						blocks.lava = true
					case kind&registry.StateKindCactus != 0:
						blocks.cactus = true
					case kind&registry.StateKindPowderSnow != 0:
						blocks.powderSnow = true
					}
				}
			}
		}
	}
	return blocks
}

// headInWater 报告玩家眼睛位置浸水（原版溺水判定按眼睛；任意等级的水）。
func headInWater(w *world.World, x, y, z float64) bool {
	return fluidKindAt(w, x, y+1.5, z) == waterBlockName
}

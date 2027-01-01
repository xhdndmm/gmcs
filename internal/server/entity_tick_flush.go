//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

var (
	r1310EggOnce  sync.Once
	r1310EggCache item.Stack
	r1310EggOK    bool
)

func r1310EggStack() (item.Stack, bool) {
	r1310EggOnce.Do(func() {
		stack, err := item.FromName("minecraft:egg", 1)
		if err == nil && !stack.IsEmpty() && len(stack.Enchantments) == 0 && len(stack.Components) == 0 {
			r1310EggCache = stack
			r1310EggOK = true
		}
	})
	return r1310EggCache, r1310EggOK
}

// flushMobSonicBooms 在实体锁外结算监守者/远古守卫者/潜影贝的穿透音波伤害、击退与状态效果。
func (s *Server) flushMobSonicBooms(sonicBooms []pendingSonicBoom) {
	if len(sonicBooms) == 0 {
		return
	}
	for i := range sonicBooms {
		boom := &sonicBooms[i]
		position := [3]float64{boom.x, boom.y + 1, boom.z}
		if s.damagePlayer(boom.player, boom.damage, boom.name, boom.mobID, boom.damageTypeID, &position) &&
			boom.knockback {
			px, py, pz, _, _ := boom.player.playerPosition()
			dx := px - boom.srcX
			dy := py + boom.player.eyeHeight() - (boom.srcY + mobEyeHeight)
			dz := pz - boom.srcZ
			distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if distance > 1e-6 {
				// 玩家当前没有装备/效果击退抗性属性；按 0 结算。
				const resistance = 0.0
				horizontal := wardenSonicBoomKnockbackHorizontal * (1 - resistance)
				vertical := wardenSonicBoomKnockbackVertical * (1 - resistance)
				boom.player.tryWrite(protocol.EncodeEntityVelocity(boom.player.entityID,
					dx/distance*horizontal, dy/distance*vertical, dz/distance*horizontal))
			}
		}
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
}

// flushMobBirthsAndEggs 在实体锁外生成繁殖幼崽（含变体/熊猫基因继承）、掉落鸡蛋与繁殖经验球。
func (s *Server) flushMobBirthsAndEggs(players []*session, births []pendingBirth, pandaBirths []pendingPandaBirth, eggs []pendingEgg) {
	if len(births) == 0 && len(pandaBirths) == 0 && len(eggs) == 0 {
		return
	}
	for i := range births {
		birth := &births[i]
		var configure func(*mob)
		switch birth.kind {
		case mobAxolotl:
			variant := birth.axolotlVariant
			configure = func(child *mob) { child.AxolotlVariant = variant }
		case mobMooshroom:
			variant := birth.mooshroomVariant
			configure = func(child *mob) { child.MooshroomVariant = variant }
		case mobLlama, mobTraderLlama:
			strength := birth.llamaStrength
			configure = func(child *mob) { child.LlamaStrength = strength }
		case mobCow:
			variant := birth.cowVariant
			configure = func(child *mob) { child.CowVariant = variant }
		case mobPig:
			variant := birth.pigVariant
			configure = func(child *mob) { child.PigVariant = variant }
		case mobChicken:
			variant := birth.chickenVariant
			configure = func(child *mob) { child.ChickenVariant = variant }
		case mobCat:
			variant := birth.catVariant
			configure = func(child *mob) { child.CatVariant = variant }
		case mobWolf:
			variant, sound := birth.wolfVariant, birth.wolfSoundVariant
			configure = func(child *mob) {
				child.WolfVariant = variant
				child.WolfSoundVariant = sound
			}
		case mobRabbit:
			variant := birth.rabbitVariant
			configure = func(child *mob) { child.RabbitVariant = variant }
		case mobSheep:
			color := birth.sheepColor
			configure = func(child *mob) { child.SheepColor = color }
		}
		var child *mob
		if configure != nil {
			child = s.addMobSpawnConfigured(birth.dim, birth.kind, birth.x, birth.y, birth.z, 0, false, configure)
		} else {
			child = s.addMob(birth.dim, birth.kind, birth.x, birth.y, birth.z)
		}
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
	for i := range pandaBirths {
		birth := &pandaBirths[i]
		// addPandaOffspringMob 直接以幼年形态生成，基因在 Add Entity
		// 元数据包发出前已确定，不会出现随机基因的中间态。
		if child := s.addPandaOffspringMob(birth.dim, birth.x, birth.y, birth.z, birth.main, birth.hidden); child != nil {
			s.spawnXPOrbs(birth.dim, birth.x, birth.y+0.5, birth.z, 1+int32(s.nextInt(7)))
		}
	}
	if len(eggs) > 0 {
		if stack, ok := r1310EggStack(); ok {
			for i := range eggs {
				egg := &eggs[i]
				s.spawnItem(egg.dim, stack, egg.x, egg.y+0.3, egg.z, 0, 0.05, 0, mobDropPickupDelay)
			}
		}
	}
}

// flushMobTrailingPackets 在实体锁外广播幼年长大、破门、海龟蛋破坏、跳舞、装备、环境掉落与幽匿振动事件。
func (s *Server) flushMobTrailingPackets(
	players []*session,
	ageUps, doorBreakPackets []pendingPacket,
	zombieDoorBreaks []pendingZombieDoorBreak,
	zombieEggBreaks []pendingZombieTurtleEggBreak,
	dancePackets, allayEquipmentPackets []pendingPacket,
	envs []mobEnvironment,
	mobVibrations []vibrationEvent,
) {
	if len(ageUps) == 0 && len(doorBreakPackets) == 0 &&
		len(zombieDoorBreaks) == 0 && len(zombieEggBreaks) == 0 &&
		len(dancePackets) == 0 && len(allayEquipmentPackets) == 0 &&
		len(envs) == 0 && len(mobVibrations) == 0 {
		return
	}
	for i := range ageUps {
		packet := &ageUps[i]
		s.broadcastToNearby(packet.dim, packet.packet, packet.x, packet.z, players)
	}
	for i := range doorBreakPackets {
		packet := &doorBreakPackets[i]
		s.broadcastToNearby(packet.dim, packet.packet, packet.x, packet.z, players)
	}
	for i := range zombieDoorBreaks {
		s.applyZombieDoorBreak(zombieDoorBreaks[i])
	}
	for i := range zombieEggBreaks {
		s.applyZombieTurtleEggBreak(zombieEggBreaks[i])
	}
	for i := range dancePackets {
		dance := &dancePackets[i]
		s.broadcastToNearby(dance.dim, dance.packet, dance.x, dance.z, players)
	}
	for i := range allayEquipmentPackets {
		equipment := &allayEquipmentPackets[i]
		s.broadcastToNearby(equipment.dim, equipment.packet, equipment.x, equipment.z, players)
	}
	for i := range envs {
		env := &envs[i]
		for _, packet := range env.packets {
			s.broadcastToNearby(env.dim, packet, env.x, env.z, players)
		}
		if env.drop {
			s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
	}
	for i := range mobVibrations {
		vibration := &mobVibrations[i]
		s.emitVibration(vibration.dim, vibration.x, vibration.y, vibration.z, vibration.kind)
	}
}

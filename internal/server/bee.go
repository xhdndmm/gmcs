//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 蜜蜂蜇刺：被激怒的蜜蜂命中玩家时造成 1 点伤害并施加约 10 秒中毒 I
// （中毒由 mobAttackEffectFor 施加，见 mob_attack_effects.go），随后蜜蜂
// 失去螫针并在约 20 tick 内死亡（原版行为；gmcs 用倒计时近似，且不发送
// "has_stung" 元数据，仅靠死亡动画表现）。
const (
	// beeStingDamage 是蜇刺的固定伤害。mobKinds[mobBee].damage 是原版
	// Bee 的 ATTACK_DAMAGE 属性值（2），蜇刺本身不按该属性结算。
	beeStingDamage float32 = 1
	// beeStingerDeathTicks 是失去螫针后到死亡的 tick 数（原版约 20 tick）。
	beeStingerDeathTicks = 20
)

// 蜜蜂的简化 BeeGoal：寻找花朵 → 采蜜并催熟附近作物 → 寻找蜂巢 →
// 在蜂巢内停留一段时间。原版还会处理蜂巢占用/天气/归巢路径；gmcs 用
// 方块扫描与直线飞行近似，避免新增每 tick 全局路径搜索。

var beeFlowerBlocks = map[string]bool{
	"minecraft:dandelion":          true,
	"minecraft:poppy":              true,
	"minecraft:blue_orchid":        true,
	"minecraft:allium":             true,
	"minecraft:azure_bluet":        true,
	"minecraft:red_tulip":          true,
	"minecraft:orange_tulip":       true,
	"minecraft:white_tulip":        true,
	"minecraft:pink_tulip":         true,
	"minecraft:oxeye_daisy":        true,
	"minecraft:cornflower":         true,
	"minecraft:lily_of_the_valley": true,
	"minecraft:sunflower":          true,
	"minecraft:lilac":              true,
	"minecraft:rose_bush":          true,
	"minecraft:peony":              true,
	"minecraft:torchflower":        true,
}

// beePollinates 报告该方块是否可被蜜蜂授粉催熟（作物类）。
func beePollinates(name string) bool {
	switch name {
	case "minecraft:wheat", "minecraft:carrots", "minecraft:potatoes",
		"minecraft:beetroots", "minecraft:melon_stem", "minecraft:pumpkin_stem",
		"minecraft:sweet_berry_bush", "minecraft:torchflower_crop":
		return true
	}
	return false
}

// pollinateNearbyCrops 把蜜蜂周围 2 格内的作物年龄 +1（受 maxAge 限制）。
func (s *Server) pollinateNearbyCrops(w *world.World, dim world.Dimension, x, y, z float64) {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	for dx := -2; dx <= 2; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -2; dz <= 2; dz++ {
				state := w.BlockAtNoLoad(bx+dx, by+dy, bz+dz)
				name, ok := registry.BlockNameByState(state)
				if !ok || !beePollinates(name) {
					continue
				}
				age, ok := registry.BlockStateAge(state)
				maxAge, maxOK := registry.BlockStateMaxAge(state)
				if !ok || !maxOK || age >= maxAge {
					continue
				}
				next, ok := registry.BlockStateWithAge(state, age+1)
				if ok && w.SetBlock(bx+dx, by+dy, bz+dz, next) {
					s.broadcastBlockUpdate(dim, bx+dx, by+dy, bz+dz, int32(next))
				}
			}
		}
	}
}

// findBeeFlower 在 8 格范围内寻找最近的花朵。
func (s *Server) findBeeFlower(w *world.World, x, y, z float64) (float64, float64, float64, bool) {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	bestX, bestY, bestZ, best := 0, 0, 0, math.MaxFloat64
	for dx := -8; dx <= 8; dx++ {
		for dz := -8; dz <= 8; dz++ {
			for dy := -3; dy <= 3; dy++ {
				name, ok := registry.BlockNameByState(w.BlockAtNoLoad(bx+dx, by+dy, bz+dz))
				if !ok || !beeFlowerBlocks[name] {
					continue
				}
				dist := float64(dx*dx + dz*dz + dy*dy)
				if dist < best {
					best = dist
					bestX, bestY, bestZ = bx+dx, by+dy, bz+dz
				}
			}
		}
	}
	if best == math.MaxFloat64 {
		return 0, 0, 0, false
	}
	return float64(bestX) + 0.5, float64(bestY) + 0.5, float64(bestZ) + 0.5, true
}

// findBeeHive 在 16 格范围内寻找最近的蜂箱/蜂巢。
func (s *Server) findBeeHive(w *world.World, x, y, z float64) (float64, float64, float64, bool) {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	bestX, bestY, bestZ, best := 0, 0, 0, math.MaxFloat64
	for dx := -16; dx <= 16; dx++ {
		for dz := -16; dz <= 16; dz++ {
			for dy := -6; dy <= 6; dy++ {
				name, ok := registry.BlockNameByState(w.BlockAtNoLoad(bx+dx, by+dy, bz+dz))
				if !ok || (name != "minecraft:bee_nest" && name != "minecraft:beehive") {
					continue
				}
				dist := float64(dx*dx + dz*dz + dy*dy)
				if dist < best {
					best = dist
					bestX, bestY, bestZ = bx+dx, by+dy, bz+dz
				}
			}
		}
	}
	if best == math.MaxFloat64 {
		return 0, 0, 0, false
	}
	return float64(bestX) + 0.5, float64(bestY) + 0.5, float64(bestZ) + 0.5, true
}

// tickBee 推进一帧蜜蜂授粉/归巢。返回 true 表示本 tick 已经移动或停留。
// 调用方必须持有 entityMu。
func (s *Server) tickBee(w *world.World, m *mob) bool {
	if m.BeeStay > 0 {
		m.BeeStay--
		return true
	}
	if m.BeeCooldown > 0 {
		m.BeeCooldown--
	}
	if m.BeeNectar {
		// 带着花蜜归巢；目标失效时重新搜索蜂巢。
		if m.BeeTargetX == 0 && m.BeeTargetY == 0 && m.BeeTargetZ == 0 {
			if x, y, z, ok := s.findBeeHive(w, m.X, m.Y, m.Z); ok {
				m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ = x, y, z
			} else {
				m.BeeCooldown = 80
				return false
			}
		}
		dx, dy, dz := m.BeeTargetX-m.X, m.BeeTargetY-m.Y, m.BeeTargetZ-m.Z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 1.6 {
			s.fillBeeHive(w, m.Dim, m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ)
			m.BeeNectar = false
			m.BeeStay = 100 + int(s.nextRandom()%100)
			m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ = 0, 0, 0
			return true
		}
		return s.moveFlyingMobToward(m, m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ, mobKinds[mobBee].walkSpeed)
	}
	// 寻找花朵；没有目标时按冷却重新扫描。
	if m.BeeTargetX == 0 && m.BeeTargetY == 0 && m.BeeTargetZ == 0 {
		if m.BeeCooldown > 0 {
			return false
		}
		if x, y, z, ok := s.findBeeFlower(w, m.X, m.Y, m.Z); ok {
			m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ = x, y, z
		} else {
			m.BeeCooldown = 100
			return false
		}
	}
	dx, dy, dz := m.BeeTargetX-m.X, m.BeeTargetY-m.Y, m.BeeTargetZ-m.Z
	if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 1.2 {
		m.BeeNectar = true
		s.pollinateNearbyCrops(w, m.Dim, m.X, m.Y, m.Z)
		m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ = 0, 0, 0
		return true
	}
	return s.moveFlyingMobToward(m, m.BeeTargetX, m.BeeTargetY, m.BeeTargetZ, mobKinds[mobBee].walkSpeed)
}

// beeSting 记录一次蜇刺：蜜蜂失去螫针并开始死亡倒计时。
// 蜇刺动作本身即触发（与目标是否受到伤害无关，创造/旁观玩家不会被
// 选作目标，因此不会触发）。调用方必须持有 entityMu。
func (m *mob) beeSting() {
	m.BeeStung = true
	m.BeeStingTicks = beeStingerDeathTicks
}

// tickBeeStinger 推进失去螫针后的死亡倒计时；倒计时结束时结算死亡，
// 通过 env 在锁外广播死亡动画/音效并记录掉落（蜜蜂无物品掉落）。
// 调用方必须持有 entityMu；ok 为 true 表示本 tick 死亡。
func (s *Server) tickBeeStinger(m *mob) (env mobEnvironment, ok bool) {
	if !m.BeeStung || m.Dead {
		return env, false
	}
	if m.BeeStingTicks > 0 {
		m.BeeStingTicks--
		return env, false
	}
	env.dim, env.kind = m.Dim, m.Kind
	env.x, env.z, env.drop = m.X, m.Z, true
	env.baby, env.lootX, env.lootY, env.lootZ = m.Baby, m.X, m.Y, m.Z
	m.Health = 0
	m.Dead = true
	m.DeadTicks = 0
	env.packets = append(env.packets,
		protocol.EncodeEntityEvent(m.ID, protocol.EntityEventDeath),
		protocol.EncodeEntitySoundEffect(s.mobDeathSound(m.Kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0),
	)
	return env, true
}

// fillBeeHive 把蜂箱/蜂巢的 honey_level 设为 5，保留 facing；供蜜蜂归巢。
func (s *Server) fillBeeHive(w *world.World, dim world.Dimension, x, y, z float64) {
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	state := w.BlockAtNoLoad(bx, by, bz)
	name, props, ok := registry.StateProps(state)
	if !ok || (name != "minecraft:bee_nest" && name != "minecraft:beehive") {
		return
	}
	nextProps := make(map[string]string, len(props)+1)
	for key, value := range props {
		nextProps[key] = value
	}
	nextProps["honey_level"] = "5"
	next, ok := registry.BlockStateWithProps(name, nextProps)
	if !ok || next == state {
		return
	}
	if w.SetBlock(bx, by, bz, next) {
		s.broadcastBlockUpdate(dim, bx, by, bz, int32(next))
	}
}

// tryUseBeeHive 处理满蜜蜂箱/蜂巢的采集（原版 BeehiveBlock.useItemOn）：
// 剪刀优先，掉落 3 个蜜脾并损耗 1 点耐久；否则玻璃瓶取 1 个蜂蜜瓶。两者都
// 把 honey_level 重置为 0 并广播方块更新/音效。蜂蜜未满返回 false，让调用方
// 继续其它交互。采集本身不建模蜜蜂出巢/被激怒（已知限制）；蜜蜂激怒只建模在
// 蜂箱/蜂巢被破坏时（见 releaseBeehiveBees）。
func (s *Server) tryUseBeeHive(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	name, props, ok := registry.StateProps(current)
	if !ok || (name != "minecraft:bee_nest" && name != "minecraft:beehive") || props["honey_level"] != "5" {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName, _ := registry.ItemName(held.ItemID)
	nextProps := make(map[string]string, len(props))
	for key, value := range props {
		nextProps[key] = value
	}
	nextProps["honey_level"] = "0"
	next, ok := registry.BlockStateWithProps(name, nextProps)
	if !ok {
		return false
	}
	switch heldName {
	case "minecraft:shears":
		if !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		// honey_level 变化会改变比较器模拟输出（见 beehiveAnalogSignal），
		// 按原版方块状态变化的邻居更新重算周边红石。
		s.updateRedstoneAround(dim, x, y, z)
		if player.gameModeID() != uint8(config.GameModeCreative) {
			player.damageInventoryItem(player.selectedHotbarSlot(), 1)
		}
		if honeycomb, err := item.FromName("minecraft:honeycomb", 3); err == nil {
			s.spawnItem(dim, honeycomb, float64(x)+0.5, float64(y)+1, float64(z)+0.5,
				0, 0.2, 0, itemPickupDelayPlayer)
		}
		s.playBeeHiveSound(dim, x, y, z, "minecraft:block.beehive.shear")
		return true
	case "minecraft:glass_bottle":
		if !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		s.updateRedstoneAround(dim, x, y, z)
		player.replaceGlassBottleWith(player.selectedHotbarSlot(), "minecraft:honey_bottle")
		s.playBeeHiveSound(dim, x, y, z, "minecraft:item.bottle.fill")
		return true
	}
	return false
}

// playBeeHiveSound 在蜂巢位置广播采集音效；静态注册表缺项时静默跳过。
func (s *Server) playBeeHiveSound(dim world.Dimension, x, y, z int, soundName string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		return
	}
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0),
		dim, float64(x)+0.5, float64(z)+0.5, nil)
}

// releaseBeehiveBees 处理蜂箱/蜂巢被玩家破坏时的蜜蜂释放
// （原版 BeehiveBlock.playerDestroy → BeehiveBlockEntity.emptyAllLivingFromHive）：
// 读出方块实体里持久化的 bees 列表，删除该方块实体，按条目数量在原位置生成蜜蜂
// 并把它们激怒（原版只在玩家距蜂箱 4 格内时给蜜蜂设置目标，且蜂箱下方有营火时
// 改为“出巢后 400 tick 不回巢”）。
//
// silkTouch=true（精准采集）时蜜蜂随方块保留：只清除方块实体、不释放，gmcs
// 不把 bees 数据复制到掉落的蜂箱物品上（已知限制）。
//
// 已知近似：生成的蜜蜂统一位于方块中心（原版带随机水平偏移），且没有建模
// 营火安抚与 stay_out_of_hive 计时；只有玩家破坏（destroyBlockByPlayer）会释放
// 蜜蜂，爆炸/活塞等其它方块移除路径不释放（未建模）。
func (s *Server) releaseBeehiveBees(dim world.Dimension, x, y, z int, player *session, silkTouch bool) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		slog.Error("读取蜂箱方块实体失败", "x", x, "y", y, "z", z, "error", err)
		return
	}
	if len(entity.Bees) == 0 {
		return
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除蜂箱方块实体失败", "x", x, "y", y, "z", z, "error", err)
	}
	if silkTouch {
		return
	}
	for range entity.Bees {
		spawned := s.addMobSpawnConfigured(dim, mobBee,
			float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, false,
			func(bee *mob) {
				// 被破坏蜂箱的蜜蜂进入激怒状态（原版 Bee.setTarget），
				// 并优先追打破坏者（受击仇恨窗口与近战一致）。
				bee.Angry = true
				if player != nil {
					bee.HurtByName = player.name
					bee.HurtByTicks = 200
				}
			})
		if spawned == nil {
			// 注册表缺少蜜蜂实体类型时只能放弃释放（方块实体已清除，
			// 不会在之后重复释放）。
			return
		}
	}
}

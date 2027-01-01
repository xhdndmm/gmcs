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

type beeBlockStateSet struct {
	flower [65536]bool
	hive   [65536]bool
	crop   [65536]bool
}

var beeBlockStates = sync.OnceValue(func() *beeBlockStateSet {
	set := &beeBlockStateSet{}
	for name := range beeFlowerBlocks {
		if base, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok {
				for st := int(r.Start); st <= int(r.End); st++ {
					set.flower[st] = true
				}
			} else {
				set.flower[base] = true
			}
		}
	}
	for _, name := range [2]string{"minecraft:bee_nest", "minecraft:beehive"} {
		if base, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok {
				for st := int(r.Start); st <= int(r.End); st++ {
					set.hive[st] = true
				}
			} else {
				set.hive[base] = true
			}
		}
	}
	for _, name := range [8]string{
		"minecraft:wheat", "minecraft:carrots", "minecraft:potatoes",
		"minecraft:beetroots", "minecraft:melon_stem", "minecraft:pumpkin_stem",
		"minecraft:sweet_berry_bush", "minecraft:torchflower_crop",
	} {
		if base, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok {
				for st := int(r.Start); st <= int(r.End); st++ {
					set.crop[st] = true
				}
			} else {
				set.crop[base] = true
			}
		}
	}
	return set
})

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
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	states := beeBlockStates()
	var col [3]uint16
	for dx := -2; dx <= 2; dx++ {
		cx := bx + dx
		for dz := -2; dz <= 2; dz++ {
			cz := bz + dz
			n := w.LoadedColumn(cx, by-1, by+1, cz, col[:])
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock || !states.crop[state] {
					continue
				}
				age, ok := registry.BlockStateAge(state)
				maxAge, maxOK := registry.BlockStateMaxAge(state)
				if !ok || !maxOK || age >= maxAge {
					continue
				}
				next, ok := registry.BlockStateWithAge(state, age+1)
				cy := by - 1 + i
				if ok && w.SetBlock(cx, cy, cz, next) {
					s.broadcastBlockUpdate(dim, cx, cy, cz, int32(next))
				}
			}
		}
	}
}

// findBeeFlower 在 8 格范围内寻找最近的花朵。
func (s *Server) findBeeFlower(w *world.World, x, y, z float64) (float64, float64, float64, bool) {
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return 0, 0, 0, false
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	states := beeBlockStates()
	bestX, bestY, bestZ := 0, 0, 0
	best := math.MaxInt
	var col [7]uint16
	for dx := -8; dx <= 8; dx++ {
		dx2 := dx * dx
		if dx2 >= best {
			continue
		}
		cx := bx + dx
		for dz := -8; dz <= 8; dz++ {
			dxz2 := dx2 + dz*dz
			if dxz2 >= best {
				continue
			}
			cz := bz + dz
			n := w.LoadedColumn(cx, by-3, by+3, cz, col[:])
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock || !states.flower[state] {
					continue
				}
				dy := i - 3
				dist := dxz2 + dy*dy
				if dist < best {
					best = dist
					bestX, bestY, bestZ = cx, by+dy, cz
				}
			}
		}
	}
	if best == math.MaxInt {
		return 0, 0, 0, false
	}
	return float64(bestX) + 0.5, float64(bestY) + 0.5, float64(bestZ) + 0.5, true
}

// findBeeHive 在 16 格范围内寻找最近的蜂箱/蜂巢。
func (s *Server) findBeeHive(w *world.World, x, y, z float64) (float64, float64, float64, bool) {
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return 0, 0, 0, false
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	states := beeBlockStates()
	bestX, bestY, bestZ := 0, 0, 0
	best := math.MaxInt
	var col [13]uint16
	for dx := -16; dx <= 16; dx++ {
		dx2 := dx * dx
		if dx2 >= best {
			continue
		}
		cx := bx + dx
		for dz := -16; dz <= 16; dz++ {
			dxz2 := dx2 + dz*dz
			if dxz2 >= best {
				continue
			}
			cz := bz + dz
			n := w.LoadedColumn(cx, by-6, by+6, cz, col[:])
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock || !states.hive[state] {
					continue
				}
				dy := i - 6
				dist := dxz2 + dy*dy
				if dist < best {
					best = dist
					bestX, bestY, bestZ = cx, by+dy, cz
				}
			}
		}
	}
	if best == math.MaxInt {
		return 0, 0, 0, false
	}
	return float64(bestX) + 0.5, float64(bestY) + 0.5, float64(bestZ) + 0.5, true
}

// beeHiveBlockName 报告方块名是否是蜂箱/蜂巢。
func beeHiveBlockName(name string) bool {
	return name == "minecraft:bee_nest" || name == "minecraft:beehive"
}

// beeTargetIsHive 报告蜜蜂当前目标坐标处是否仍是蜂箱/蜂巢。
func (s *Server) beeTargetIsHive(w *world.World, x, y, z float64) bool {
	if w == nil || (x == 0 && y == 0 && z == 0) {
		return false
	}
	state := w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	return state != world.AirBlock && beeBlockStates().hive[state]
}

// beeShouldReturnToHive 近似原版 Bee.isNightOrRaining 分支：夜晚或降雨时，
// 未携带花蜜且未激怒的蜜蜂会回巢。原版还会检查蜂箱是否可用、蜜蜂是否
// 正在战斗中；gmcs 用 BeeStay 表示在巢内停留，不建模蜂箱占用与出巢时间。
func (s *Server) beeShouldReturnToHive(m *mob) bool {
	if s == nil || m == nil || m.Kind != mobBee || m.Dead || m.Angry {
		return false
	}
	if s.isNight() {
		return true
	}
	// gmcs 的天气标记是全局的；只有主世界的降雨会影响蜜蜂。
	return m.Dim == world.DimensionOverworld && s.isRaining()
}

// tickBee 推进一帧蜜蜂授粉/归巢。返回 true 表示本 tick 已经移动或停留。
// 调用方必须持有 entityMu。
func (s *Server) tickBee(w *world.World, m *mob) bool {
	if m == nil {
		return false
	}
	if math.IsNaN(m.X) || math.IsInf(m.X, 0) || math.IsNaN(m.Y) || math.IsInf(m.Y, 0) || math.IsNaN(m.Z) || math.IsInf(m.Z, 0) {
		return false
	}
	if m.beeState().Stay > 0 {
		m.beeState().Stay--
		return true
	}
	if m.beeState().Cooldown > 0 {
		m.beeState().Cooldown--
	}
	// 携带花蜜时归巢；夜晚/降雨时即使没有花蜜也回巢（原版蜜蜂不会在
	// 雨中或夜间继续外出采蜜）。归巢期间目标失效（例如蜂箱被破坏）时
	// 重新搜索。
	if returning := m.beeState().Nectar || s.beeShouldReturnToHive(m); returning {
		if !s.beeTargetIsHive(w, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ) {
			m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = 0, 0, 0
			if m.beeState().Cooldown > 0 {
				// 上次没有找到蜂箱：按冷却重试，避免夜晚每 tick 扫描大量
				// 方块（原版靠 POI 查询，gmcs 用冷却限制扫描）。
				return false
			}
			if x, y, z, ok := s.findBeeHive(w, m.X, m.Y, m.Z); ok {
				m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = x, y, z
			} else {
				m.beeState().Cooldown = 80
				return false
			}
		}
		dx, dy, dz := m.beeState().TargetX-m.X, m.beeState().TargetY-m.Y, m.beeState().TargetZ-m.Z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 1.6 {
			if m.beeState().Nectar {
				// 只有带回花蜜时才提升蜂箱 honey_level；夜间空手回巢
				// 不应改变方块状态。
				s.fillBeeHive(w, m.Dim, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ)
			}
			m.beeState().Nectar = false
			m.beeState().Stay = 100 + int(s.nextRandom()%100)
			m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = 0, 0, 0
			return true
		}
		if w != nil {
			return s.moveFlyingMobTowardWorld(w, m, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ, mobKinds[mobBee].walkSpeed)
		}
		return s.moveFlyingMobToward(m, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ, mobKinds[mobBee].walkSpeed)
	}
	// 白天/未降雨时，若目标仍是蜂箱（刚从蜂箱出来或天气转晴），
	// 清掉归巢目标，避免把蜂箱误当成花朵采蜜。
	if s.beeTargetIsHive(w, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ) {
		m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = 0, 0, 0
	}
	// 寻找花朵；没有目标时按冷却重新扫描。
	if m.beeState().TargetX == 0 && m.beeState().TargetY == 0 && m.beeState().TargetZ == 0 {
		if m.beeState().Cooldown > 0 {
			return false
		}
		if x, y, z, ok := s.findBeeFlower(w, m.X, m.Y, m.Z); ok {
			m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = x, y, z
		} else {
			m.beeState().Cooldown = 100
			return false
		}
	}
	dx, dy, dz := m.beeState().TargetX-m.X, m.beeState().TargetY-m.Y, m.beeState().TargetZ-m.Z
	if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 1.2 {
		m.beeState().Nectar = true
		s.pollinateNearbyCrops(w, m.Dim, m.X, m.Y, m.Z)
		m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ = 0, 0, 0
		return true
	}
	if w != nil {
		return s.moveFlyingMobTowardWorld(w, m, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ, mobKinds[mobBee].walkSpeed)
	}
	return s.moveFlyingMobToward(m, m.beeState().TargetX, m.beeState().TargetY, m.beeState().TargetZ, mobKinds[mobBee].walkSpeed)
}

// beeSting 记录一次蜇刺：蜜蜂失去螫针并开始死亡倒计时。
// 蜇刺动作本身即触发（与目标是否受到伤害无关，创造/旁观玩家不会被
// 选作目标，因此不会触发）。调用方必须持有 entityMu。
func (m *mob) beeSting() {
	m.beeState().Stung = true
	m.beeState().StingTicks = beeStingerDeathTicks
}

// tickBeeStinger 推进失去螫针后的死亡倒计时；倒计时结束时结算死亡，
// 通过 env 在锁外广播死亡动画/音效并记录掉落（蜜蜂无物品掉落）。
// 调用方必须持有 entityMu；ok 为 true 表示本 tick 死亡。
func (s *Server) tickBeeStinger(m *mob) (env mobEnvironment, ok bool) {
	if !m.beeState().Stung || m.Dead {
		return env, false
	}
	if m.beeState().StingTicks > 0 {
		m.beeState().StingTicks--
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
	if w == nil || math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	if _, ok := world.SectionIndex(by); !ok {
		return
	}
	state := w.BlockAtNoLoad(bx, by, bz)
	name, props, ok := registry.StateProps(state)
	if !ok || !beeHiveBlockName(name) {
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
		const maxPendingBeeHiveUpdates = 4096
		if len(s.pendingBeeHiveUpdates) < maxPendingBeeHiveUpdates {
			s.pendingBeeHiveUpdates = append(s.pendingBeeHiveUpdates, containerKey{dim: dim, x: bx, y: by, z: bz})
		}
	}
}

// tryUseBeeHive 处理满蜜蜂箱/蜂巢的采集（原版 BeehiveBlock.useItemOn）：
// 剪刀优先，掉落 3 个蜜脾并损耗 1 点耐久；否则玻璃瓶取 1 个蜂蜜瓶。两者都
// 把 honey_level 重置为 0 并广播方块更新/音效。蜂蜜未满返回 false，让调用方
// 继续其它交互。采集本身不建模蜜蜂出巢/被激怒（已知限制）；蜜蜂激怒只建模在
// 蜂箱/蜂巢被破坏时（见 releaseBeehiveBees）。
func (s *Server) tryUseBeeHive(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	if player == nil || w == nil {
		return false
	}
	name, props, ok := registry.StateProps(current)
	if !ok || !beeHiveBlockName(name) || props["honey_level"] != "5" {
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
const maxBeesPerHive = 3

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
	releaseCount := min(len(entity.Bees), maxBeesPerHive)
	for i := 0; i < releaseCount; i++ {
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

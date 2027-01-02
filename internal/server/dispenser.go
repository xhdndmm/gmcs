//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 发射器/投掷器（对照 1.21.11 反编译的 DispenserBlock/DropperBlock/
// DispenserBlockEntity/DispenseItemBehavior 逐字节码移植）。
//
// 语义要点：
//   - 红石触发：neighborChanged 里 isPowered = hasNeighborSignal(pos) ||
//     hasNeighborSignal(pos.above())；上升沿调度 4 tick 计划刻并把
//     triggered 置 true，下降沿置 false；到期 tick 在 triggered 为 true 时
//     执行一次发射；
//   - 发射位置 = 方块中心 + 0.7 × facing；默认弹出行为的物品实体位置在
//     水平朝向时 y −= 0.15625、竖直朝向时 y −= 0.125，速度 =
//     triangle(发射方向 × speed, 0.0172275 × 6)（speed = rand × 0.1 + 0.2，
//     triangle(mean, dev) = mean + dev × (rand − rand)）；
//   - 随机槽位 = 蓄水池采样（每满槽 1/count 概率替换，count 从 1 递增）；
//   - 空槽位/放不下时播放失败音效（世界事件 1001）；成功播放 1000 与
//     朝向粒子动画（世界事件 2000，data = 朝向序号）；
//   - 投掷器：前方是容器时插入 1 个（面规则与漏斗一致），否则按默认行为
//     弹出；插入成功时槽位物品数 −1，失败保持不变。
//
// 已实现的行为（其余物品回退为默认弹出，与原版的差异见 docs/TODO.md）：
//   - 箭/光灵箭：按 facing 发射箭矢（速度 1.1、散布 6°，与原版
//     ProjectileDispenseBehavior 的 DispenseConfig 默认值一致）；
//   - 打火石：目标位置可放火时放置火方块（下方为支撑面），点击 TNT 时点燃；
//   - TNT：生成点燃的 TNT 实体（80 tick 引信）；
//   - 生成蛋：在主世界/下界/末地生成对应生物（不支持的种类回退为弹出）；
//   - 潜影盒：在发射位置放置潜影盒方块；
//   - 水桶/岩浆桶/空桶：放置/收集流体（见 fluids.go）；
//   - 可装备物品（PlayerEquippableSlot 命中头/胸/腿/脚）：装备到发射口
//     前方方块内的玩家或盔甲架对应空槽（原版 EquipmentDispenseItemBehavior）；
//     没有可装备目标或槽位非空时回退为弹出；
//   - 喷溅/滞留药水：按 ProjectileDispenseBehavior/ThrowablePotionItem 的
//     投掷配置发射药水投射物（位置 +0.1、速度 1.375、散布 3）；普通药水
//     没有注册发射行为，仍回退为弹出；
//   - 剪刀：剪前方方块内的成年羊/哞菇（掉落羊毛/蘑菇并播放剪取音效，
//     羊保留在原实体上，哞菇按原版转换为牛）；
//   - 船/矿车：按原版 BoatDispenseItemBehavior/MinecartDispenseItemBehavior
//     检查前方水/铁轨并放置载具；条件不满足时回退为弹出；
//   - 烟花火箭：按原版 ProjectileDispenseBehavior 的发射位置、速度与
//     寿命（10×(flight+1)+nextInt(6)+nextInt(7)）生成火箭。

const (
	dispenserBlockName = "minecraft:dispenser"
	dropperBlockName   = "minecraft:dropper"
	// dispenserTriggerDelay 是触发后到发射的计划刻延迟（原版 TRIGGER_DURATION）。
	dispenserTriggerDelay = 4
)

type r2107DispenserCacheData struct {
	sheepShearSoundID      int32
	hasSheepShearSound     bool
	mooshroomShearSoundID  int32
	hasMooshroomShearSound bool
	spectralArrowItemID    int32
	hasSpectralArrowItem   bool
	dandelionStateID       uint16
	hasDandelion           bool
	poppyStateID           uint16
	hasPoppy               bool
	cornflowerStateID      uint16
	hasCornflower          bool
	shortGrassStateID      uint16
	hasShortGrass          bool
}

var r2107DispenserCache = sync.OnceValue(func() r2107DispenserCacheData {
	var c r2107DispenserCacheData
	c.sheepShearSoundID, c.hasSheepShearSound = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.sheep.shear")
	c.mooshroomShearSoundID, c.hasMooshroomShearSound = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.mooshroom.shear")
	if id, err := registry.ItemID("minecraft:spectral_arrow"); err == nil {
		c.spectralArrowItemID = id
		c.hasSpectralArrowItem = true
	}
	c.dandelionStateID, c.hasDandelion = registry.BlockStateIDs["minecraft:dandelion"]
	c.poppyStateID, c.hasPoppy = registry.BlockStateIDs["minecraft:poppy"]
	c.cornflowerStateID, c.hasCornflower = registry.BlockStateIDs["minecraft:cornflower"]
	c.shortGrassStateID, c.hasShortGrass = registry.BlockStateIDs["minecraft:short_grass"]
	return c
})

// dispenserFacingOffset 返回 facing 属性对应的方块偏移（协议朝向序号顺序）。
func dispenserFacingOffset(facing string) [3]int {
	switch facing {
	case "down":
		return [3]int{0, -1, 0}
	case "up":
		return [3]int{0, 1, 0}
	case "north":
		return [3]int{0, 0, -1}
	case "south":
		return [3]int{0, 0, 1}
	case "west":
		return [3]int{-1, 0, 0}
	case "east":
		return [3]int{1, 0, 0}
	}
	return [3]int{0, -1, 0}
}

// dispenserFacingOrdinal 返回方向的协议序号（down=0、up=1、north=2、
// south=3、west=4、east=5；世界事件 2000 的 data）。
func dispenserFacingOrdinal(facing string) int32 {
	switch facing {
	case "down":
		return 0
	case "up":
		return 1
	case "north":
		return 2
	case "south":
		return 3
	case "west":
		return 4
	case "east":
		return 5
	}
	return 0
}

// isDispenserBlockName 报告方块名是否为发射器/投掷器。
func isDispenserBlockName(name string) bool {
	return name == dispenserBlockName || name == dropperBlockName
}

// refreshDispenser 处理发射器/投掷器的邻居变化（原版 DispenserBlock.neighborChanged）：
// 电源上升沿调度 4 tick 后的发射计划刻并置 triggered；下降沿清除 triggered。
func (s *Server) refreshDispenser(w *world.World, pos [3]int, state uint16) {
	if name, info, ok := r2309DispenserStateLookup(state); ok {
		above := [3]int{pos[0], pos[1] + 1, pos[2]}
		powered := s.bestNeighborSignal(w, pos) > 0 || s.bestNeighborSignal(w, above) > 0
		if powered == info.triggered {
			return
		}
		_, props, pok := registry.StateProps(state)
		if !pok {
			return
		}
		next := cloneProps(props)
		if powered {
			next["triggered"] = "true"
			if s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next) {
				s.rescheduleRedstoneTick(w.Dimension(), pos, dispenserTriggerDelay)
			}
		} else {
			next["triggered"] = "false"
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
		}
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || !isDispenserBlockName(name) {
		return
	}
	above := [3]int{pos[0], pos[1] + 1, pos[2]}
	powered := s.bestNeighborSignal(w, pos) > 0 || s.bestNeighborSignal(w, above) > 0
	triggered := props["triggered"] == "true"
	switch {
	case powered && !triggered:
		next := cloneProps(props)
		next["triggered"] = "true"
		if s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next) {
			// 原版 scheduleTick 在已有计划刻时更新为更早的时间；这里直接覆盖
			// 延迟，保证快速脉冲的多次上升沿都能得到自己的发射。
			s.rescheduleRedstoneTick(w.Dimension(), pos, dispenserTriggerDelay)
		}
	case !powered && triggered:
		next := cloneProps(props)
		next["triggered"] = "false"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
	}
}

// rescheduleRedstoneTick 覆盖式安排计划刻（与 scheduleRedstoneTick 的
// “已有则忽略”相对；用于发射器快速脉冲语义）。
func (s *Server) rescheduleRedstoneTick(dim world.Dimension, pos [3]int, ticks int) {
	if ticks < 1 {
		ticks = 1
	}
	priority := s.redstoneBlockPriority(dim, pos)
	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]},
		kind:         s.scheduledBlockKindAt(dim, pos),
	}
	s.redstoneMu.Lock()
	s.putRedstoneTickLocked(key, ticks, priority, true, false)
	s.redstoneMu.Unlock()
}

type r2309DispenserStateInfo struct {
	facing    string
	triggered bool
	valid     bool
}

type r2309DispenserRange struct {
	start uint16
	end   uint16
	items []r2309DispenserStateInfo
}

var r2309DispenserTables = sync.OnceValue(func() [2]r2309DispenserRange {
	build := func(blockName string) r2309DispenserRange {
		def, ok := registry.BlockStateIDs[blockName]
		if !ok {
			return r2309DispenserRange{}
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok || r.End < r.Start {
			return r2309DispenserRange{}
		}
		items := make([]r2309DispenserStateInfo, int(r.End-r.Start)+1)
		for st := r.Start; ; st++ {
			if name, props, ok := registry.StateProps(st); ok && name == blockName {
				items[st-r.Start] = r2309DispenserStateInfo{
					facing:    props["facing"],
					triggered: props["triggered"] == "true",
					valid:     true,
				}
			}
			if st == r.End {
				break
			}
		}
		return r2309DispenserRange{start: r.Start, end: r.End, items: items}
	}
	return [2]r2309DispenserRange{build(dispenserBlockName), build(dropperBlockName)}
})

func r2309DispenserStateLookup(state uint16) (name string, info r2309DispenserStateInfo, ok bool) {
	tabs := r2309DispenserTables()
	if len(tabs[0].items) > 0 && state >= tabs[0].start && state <= tabs[0].end {
		info = tabs[0].items[state-tabs[0].start]
		return dispenserBlockName, info, info.valid
	}
	if len(tabs[1].items) > 0 && state >= tabs[1].start && state <= tabs[1].end {
		info = tabs[1].items[state-tabs[1].start]
		return dropperBlockName, info, info.valid
	}
	return "", r2309DispenserStateInfo{}, false
}

// tickDispenser 处理发射器的到期计划刻（原版 DispenserBlock.tick）：
// triggered 为 true 时执行一次发射。
func (s *Server) tickDispenser(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if name, info, ok := r2309DispenserStateLookup(state); ok {
		if !info.triggered {
			return
		}
		s.dispenseFrom(w, dim, pos, name, info.facing)
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || !isDispenserBlockName(name) || props["triggered"] != "true" {
		return
	}
	s.dispenseFrom(w, dim, pos, name, props["facing"])
}

// dispenseFrom 执行一次发射（原版 DispenserBlock.dispenseFrom / DropperBlock.dispenseFrom）：
// 取随机非空槽位，应用对应行为，把结果写回槽位。
func (s *Server) dispenseFrom(w *world.World, dim world.Dimension, pos [3]int, blockName, facing string) {
	if w == nil {
		return
	}
	target := s.acquireTransferTarget(dim, pos)
	if target == nil {
		return
	}
	defer target.close()
	slot := s.dispenserRandomSlot(target.items)
	if slot < 0 || target.items[slot].IsEmpty() {
		s.broadcastWorldEvent(dim, pos, 1001, 0)
		return
	}
	stack := target.items[slot]
	var (
		remaining item.Stack
		side      item.Stack
	)
	if blockName == dropperBlockName {
		remaining = s.dropperDispense(dim, pos, facing, stack)
	} else {
		remaining, side = s.dispenserBehavior(w, dim, pos, facing, stack)
	}
	if !remaining.Equal(stack) {
		target.items[slot] = remaining
		target.markTouched(slot)
	}
	if !side.IsEmpty() {
		s.dispenserHandleSideItem(target, dim, pos, facing, side)
	}
	target.commit()
}

// dispenserHandleSideItem 把行为的副产物（如装满的桶）放回发射器，
// 放不下时弹出到世界（原版 DefaultDispenseItemBehavior.addToInventoryOrDispense）。
func (s *Server) dispenserHandleSideItem(target *transferTarget, dim world.Dimension, pos [3]int, facing string, side item.Stack) {
	for i := range target.items {
		existing := target.items[i]
		if existing.IsEmpty() {
			target.items[i] = side
			target.markTouched(i)
			return
		}
		if existing.SameKind(side) && existing.Count < existing.MaxStack() {
			move := min(existing.MaxStack()-existing.Count, side.Count)
			existing.Count += move
			target.items[i] = existing
			target.markTouched(i)
			side.Count -= move
			if side.Count <= 0 {
				return
			}
		}
	}
	if !s.itemsEnabled {
		return
	}
	offset := dispenserFacingOffset(facing)
	x := float64(pos[0]) + 0.5 + float64(offset[0])*0.7
	y := float64(pos[1]) + 0.5 + float64(offset[1])*0.7
	z := float64(pos[2]) + 0.5 + float64(offset[2])*0.7
	if offset[1] != 0 {
		y -= 0.125
	} else {
		y -= 0.15625
	}
	speed := float64(s.nextRandom()%1000)/1000*0.1 + 0.2
	s.spawnItem(dim, side, x, y, z,
		s.dispenseTriangle(float64(offset[0])*speed, 0.0172275*6),
		s.dispenseTriangle(0.2, 0.0172275*6),
		s.dispenseTriangle(float64(offset[2])*speed, 0.0172275*6),
		itemPickupDelayMining)
}

// dispenserRandomSlot 按原版蓄水池采样选择随机非空槽位（无物品返回 -1）。
func (s *Server) dispenserRandomSlot(slots []item.Stack) int {
	slot := -1
	count := uint64(1)
	for i, stack := range slots {
		if stack.IsEmpty() {
			continue
		}
		if s.nextRandom()%count == 0 {
			slot = i
		}
		count++
	}
	return slot
}

// dispenseTriangle 返回 Java RandomSource.triangle 的等价采样：
// mean + deviation × (rand − rand)。
func (s *Server) dispenseTriangle(mean, deviation float64) float64 {
	a := float64(s.nextRandom()%1_000_000) / 1_000_000
	b := float64(s.nextRandom()%1_000_000) / 1_000_000
	return mean + deviation*(a-b)
}

// dispenseEject 按原版 DefaultDispenseItemBehavior 弹出 1 个物品：
// 返回消耗后的堆栈（物品系统不可用时原样返回并播放失败音效）。
func (s *Server) dispenseEject(dim world.Dimension, pos [3]int, facing string, stack item.Stack) item.Stack {
	if !s.itemsEnabled || stack.IsEmpty() {
		s.broadcastWorldEvent(dim, pos, 1001, 0)
		return stack
	}
	offset := dispenserFacingOffset(facing)
	x := float64(pos[0]) + 0.5 + float64(offset[0])*0.7
	y := float64(pos[1]) + 0.5 + float64(offset[1])*0.7
	z := float64(pos[2]) + 0.5 + float64(offset[2])*0.7
	if offset[1] != 0 {
		y -= 0.125
	} else {
		y -= 0.15625
	}
	speed := float64(s.nextRandom()%1000)/1000*0.1 + 0.2
	vx := s.dispenseTriangle(float64(offset[0])*speed, 0.0172275*6)
	vy := s.dispenseTriangle(0.2, 0.0172275*6)
	vz := s.dispenseTriangle(float64(offset[2])*speed, 0.0172275*6)

	ejected := stack
	ejected.Count = 1
	remaining := stack
	remaining.Count--
	if remaining.Count <= 0 {
		remaining = item.Empty()
	}
	s.spawnItem(dim, ejected, x, y, z, vx, vy, vz, itemPickupDelayMining)
	s.broadcastWorldEvent(dim, pos, 1000, 0)
	s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
	return remaining
}

// dropperDispense 处理投掷器发射：前方有容器时尝试插入 1 个，
// 否则按默认行为弹出（原版 DropperBlock.dispenseFrom）。
func (s *Server) dropperDispense(dim world.Dimension, pos [3]int, facing string, stack item.Stack) item.Stack {
	offset := dispenserFacingOffset(facing)
	front := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
	if _, ok := world.SectionIndex(front[1]); !ok {
		return s.dispenseEject(dim, pos, facing, stack)
	}
	// 调用方（dispenseFrom）已持有 containerTransferMu（自身槽位事务），
	// 这里使用 locked 变体避免对箱子类目标重复加锁导致自锁。
	target := s.acquireTransferTargetLocked(dim, front)
	if target == nil {
		return s.dispenseEject(dim, pos, facing, stack)
	}
	defer target.close()
	one := stack
	one.Count = 1
	remainder := target.insert(one, oppositeDir(facing))
	if remainder.IsEmpty() {
		target.commit()
		remaining := stack
		remaining.Count--
		if remaining.Count <= 0 {
			remaining = item.Empty()
		}
		return remaining
	}
	return stack
}

// dispenserBehavior 按物品分派发射行为；返回（消耗后的槽位内容, 副产物）。
func (s *Server) dispenserBehavior(w *world.World, dim world.Dimension, pos [3]int, facing string, stack item.Stack) (item.Stack, item.Stack) {
	if stack.IsEmpty() {
		return stack, item.Empty()
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return stack, item.Empty()
	}
	if kind, ok := vehicleSpec(name); ok {
		invalid, placed := s.dispenserPlaceVehicle(w, dim, pos, facing, name, kind)
		if placed {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
		if !invalid {
			// 目标位置有效但实体生成失败（如已有载具占位）：不消耗物品。
			return stack, item.Empty()
		}
		return s.dispenseEject(dim, pos, facing, stack), item.Empty()
	}
	switch name {
	case "minecraft:arrow", "minecraft:spectral_arrow":
		if s.shootDispenserArrow(dim, pos, facing, name == "minecraft:spectral_arrow") {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	case "minecraft:flint_and_steel":
		if s.dispenserIgnite(dim, pos, facing) {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	case "minecraft:tnt":
		if s.primeTnt(dim, pos, facing) {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	case "minecraft:water_bucket", "minecraft:lava_bucket", "minecraft:powder_snow_bucket":
		if remaining, ok := s.dispenserEmptyBucket(w, dim, pos, facing, stack, name); ok {
			return succeedWith(remaining, item.Empty(), dim, pos, facing, s)
		}
		return s.dispenseEject(dim, pos, facing, stack), item.Empty()
	case "minecraft:bucket":
		if remaining, side, ok := s.dispenserFillBucket(w, dim, pos, facing, stack); ok {
			return succeedWith(remaining, side, dim, pos, facing, s)
		}
		return s.dispenseEject(dim, pos, facing, stack), item.Empty()
	case "minecraft:bone_meal":
		if s.dispenserBoneMeal(w, dim, pos, facing) {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	case "minecraft:splash_potion", "minecraft:lingering_potion":
		// 原版 ProjectileDispenseBehavior 的 playSound 覆盖为世界事件 1002。
		if s.dispensePotion(dim, pos, facing, stack, name == "minecraft:lingering_potion") {
			s.broadcastWorldEvent(dim, pos, 1002, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
		return s.dispenseEject(dim, pos, facing, stack), item.Empty()
	case "minecraft:shears":
		if s.dispenserShear(dim, pos, facing) {
			// 原版 OptionalDispenseItemBehavior：成功播放 1000 与朝向粒子。
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return s.damageDispenserItem(stack), item.Empty()
		}
		// 原版 ShearsDispenseItemBehavior：无目标时播放失败音效 1001 并保留剪刀在槽位。
		s.broadcastWorldEvent(dim, pos, 1001, 0)
		return stack, item.Empty()
	case "minecraft:firework_rocket":
		if s.dispenserLaunchFirework(dim, pos, facing, stack) {
			// 原版 ProjectileDispenseBehavior 的烟花发射音效是 1004。
			s.broadcastWorldEvent(dim, pos, 1004, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	default:
		if isShulkerBoxBlockName(name) {
			if s.dispenserPlaceBlock(w, dim, pos, facing, name, stack) {
				s.broadcastWorldEvent(dim, pos, 1000, 0)
				s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
				return consumeOne(stack), item.Empty()
			}
		}
		if kind, ok := spawnEggMobKind(name); ok {
			if s.dispenserSpawnEgg(w, dim, pos, facing, kind) {
				s.broadcastWorldEvent(dim, pos, 1000, 0)
				s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
				return consumeOne(stack), item.Empty()
			}
		}
		if s.dispenseArmor(dim, pos, facing, stack) {
			s.broadcastWorldEvent(dim, pos, 1000, 0)
			s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
			return consumeOne(stack), item.Empty()
		}
	}
	return s.dispenseEject(dim, pos, facing, stack), item.Empty()
}

// dispenseArmor 尝试把 stack 的一件装备到发射口前方方块内的玩家或盔甲架。
// 对照 1.21.11 EquipmentDispenseItemBehavior.dispenseEquipment：目标方块
// AABB 内的 LivingEntity 按 canEquipWithDispenser 过滤（存活、非旁观、
// 物品可装备、对应槽位为空），取第一个合格实体装备 1 件。
// 这里只覆盖已验证的玩家与盔甲架；其他生物即使有相同装备槽也不参与。
// 返回是否成功（成功时调用方消耗 1 件并播放 1000/2000 事件）。
func (s *Server) dispenseArmor(dim world.Dimension, pos [3]int, facing string, stack item.Stack) bool {
	part := registry.PlayerEquippableSlot(stack.ItemID)
	equipmentSlot, inventorySlot, armorSlot := dispenserArmorSlots(part)
	// 盾牌的 equippable 槽位是副手：原版 EquipmentDispenseItemBehavior 会把
	// 它装到盔甲架的 OFFHAND（玩家副手不在本函数的历史覆盖范围内）。
	offhand := part == "offhand"
	if !armorSlot && !offhand {
		return false
	}
	offset := dispenserFacingOffset(facing)
	box := world.Box{
		MinX: float64(pos[0] + offset[0]), MinY: float64(pos[1] + offset[1]), MinZ: float64(pos[2] + offset[2]),
		MaxX: float64(pos[0]+offset[0]) + 1, MaxY: float64(pos[1]+offset[1]) + 1, MaxZ: float64(pos[2]+offset[2]) + 1,
	}
	if armorSlot {
		for _, player := range s.playerSnapshot() {
			if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != dim ||
				player.gameModeID() == uint8(config.GameModeSpectator) {
				continue
			}
			x, y, z, _, _ := player.playerPosition()
			if !boxesOverlap(box, playerBox(x, y, z)) {
				continue
			}
			armor := stack
			armor.Count = 1
			if !player.inventory.SetIfEmpty(inventorySlot, armor) {
				continue
			}
			player.syncInventorySlot(inventorySlot)
			return true
		}
	}
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dim != dim || m.Dead || m.Kind != mobArmorStand {
			continue
		}
		slot := equipmentSlot
		if offhand {
			slot = protocol.EquipmentOffHand
		}
		if !boxesOverlap(box, mobBox(m.X, m.Y, m.Z)) || !m.Equipment[slot].IsEmpty() ||
			armorStandSlotDisabled(m, slot) {
			continue
		}
		armor := stack
		armor.Count = 1
		m.Equipment[slot] = armor
		packet := mobEquipmentPacket(m)
		x, z := m.X, m.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return true
	}
	s.entityMu.Unlock()
	return false
}

// dispenserArmorSlots 把原版装备槽名映射为实体装备槽与玩家物品栏槽位。
// 只接受四个盔甲槽；offhand（盾牌）不属于本行为的目标槽位。
func dispenserArmorSlots(part string) (equipmentSlot, inventorySlot int, ok bool) {
	switch part {
	case "head":
		return protocol.EquipmentHead, item.SlotHead, true
	case "chest":
		return protocol.EquipmentChest, item.SlotChest, true
	case "legs":
		return protocol.EquipmentLegs, item.SlotLegs, true
	case "feet":
		return protocol.EquipmentFeet, item.SlotFeet, true
	}
	return 0, 0, false
}

// dispensePotion 按原版 ThrowablePotionItem 的发射配置投出喷溅/滞留药水：
// 发射位置 = 方块中心 + 0.7×朝向 + (0, 0.1, 0)，速度 1.375，散布 3。
// Projectile.shoot 每轴加入 triangle(0, 0.0172275×散布) 后乘速度；
// dispenseTriangle 与 RandomSource.triangle 语义一致。
func (s *Server) dispensePotion(dim world.Dimension, pos [3]int, facing string, stack item.Stack, lingering bool) bool {
	offset := dispenserFacingOffset(facing)
	const power = 1.375
	const uncertainty = 3.0
	x := float64(pos[0]) + 0.5 + float64(offset[0])*0.7
	y := float64(pos[1]) + 0.5 + float64(offset[1])*0.7 + 0.1
	z := float64(pos[2]) + 0.5 + float64(offset[2])*0.7
	vx := float64(offset[0])*power + s.dispenseTriangle(0, 0.0172275*uncertainty)*power
	vy := float64(offset[1])*power + s.dispenseTriangle(0, 0.0172275*uncertainty)*power
	vz := float64(offset[2])*power + s.dispenseTriangle(0, 0.0172275*uncertainty)*power
	return s.spawnPotionProjectile(dim, x, y, z, vx, vy, vz, stack.PotionID, stack.ItemID, 0, lingering)
}

// succeedWith 在成功音效后返回槽位与副产物。
func succeedWith(remaining, side item.Stack, dim world.Dimension, pos [3]int, facing string, s *Server) (item.Stack, item.Stack) {
	s.broadcastWorldEvent(dim, pos, 1000, 0)
	s.broadcastWorldEvent(dim, pos, 2000, dispenserFacingOrdinal(facing))
	return remaining, side
}

// consumeOne 消耗一个物品（数量归零时返回空堆栈）。
func consumeOne(stack item.Stack) item.Stack {
	stack.Count--
	if stack.Count <= 0 {
		return item.Empty()
	}
	return stack
}

// dispenserSpawnEgg 在发射位置生成生成蛋对应的生物（原版 SpawnEggItem 的
// 发射行为：在发射位置生成、无需地面校验）。生成蛋的物品名解析与玩家右键
// 路径共用 spawnEggMobKind（见 spawn_egg.go），注册表缺少该生物时返回 false。
func (s *Server) dispenserSpawnEgg(w *world.World, dim world.Dimension, pos [3]int, facing string, kind mobKind) bool {
	if !s.mobsEnabled {
		return false
	}
	if _, ok := s.mobTypeIDs[kind]; !ok {
		return false
	}
	offset := dispenserFacingOffset(facing)
	x := float64(pos[0]) + 0.5 + float64(offset[0])
	y := float64(pos[1]) + float64(offset[1])
	z := float64(pos[2]) + 0.5 + float64(offset[2])
	if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
		return false
	}
	return s.addMob(dim, kind, x, y, z) != nil
}

// damageDispenserItem 对发射器槽位物品施加 1 点耐久损耗；耐久达到上限时
// 物品损坏（原版 ShearsDispenseItemBehavior 的 hurtAndBreak(1)）。
func (s *Server) damageDispenserItem(stack item.Stack) item.Stack {
	limit, ok := registry.MaxDamage(stack.ItemID)
	if !ok {
		return stack
	}
	if stack.Damage >= math.MaxInt32 || int64(stack.Damage)+1 >= int64(limit) {
		return item.Empty()
	}
	stack.Damage++
	return stack
}

// dispenserShear 剪发射位置方块内的成年羊/哞菇（原版
// ShearsDispenseItemBehavior.tryShearLivingEntity 的已验证子集）：羊设置
// Sheared 并掉落 1–3 个羊毛；哞菇按原版转换为牛并掉落 5 个蘑菇。
// 项目没有实体空间索引，目标选择遍历 s.mobs；命中第一个相交实体即退出，
// 不做区块/方块级全局扫描。
func (s *Server) dispenserShear(dim world.Dimension, pos [3]int, facing string) bool {
	offset := dispenserFacingOffset(facing)
	tx, ty, tz := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if _, ok := world.SectionIndex(ty); !ok {
		return false
	}
	box := world.Box{
		MinX: float64(tx), MinY: float64(ty), MinZ: float64(tz),
		MaxX: float64(tx) + 1, MaxY: float64(ty) + 1, MaxZ: float64(tz) + 1,
	}
	var (
		target            *mob
		kind              mobKind
		id                int32
		x, y, z           float64
		customName        string
		customNameVisible bool
		mooshroomVariant  uint8
	)
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim || m.Baby {
			continue
		}
		if m.Kind != mobSheep && m.Kind != mobMooshroom {
			continue
		}
		if m.Kind == mobSheep && m.Sheared {
			continue
		}
		if !boxesOverlap(box, mobBox(m.X, m.Y, m.Z)) {
			continue
		}
		target = m
		kind = m.Kind
		id, x, y, z = m.ID, m.X, m.Y, m.Z
		customName, customNameVisible = m.CustomName, m.CustomNameVisible
		mooshroomVariant = m.MooshroomVariant
		break
	}
	if target == nil {
		s.entityMu.Unlock()
		return false
	}
	woolDrop := int32(0)
	if kind == mobSheep {
		target.Sheared = true
		woolDrop = 1 + int32(s.nextInt(3))
	} else {
		// 原版 convertTo 先丢弃旧实体；Dead 防止并发 tick 继续处理哞菇。
		target.Dead = true
		delete(s.mobs, id)
	}
	s.entityMu.Unlock()

	if kind == mobSheep {
		if c := r2107DispenserCache(); c.hasSheepShearSound {
			s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
				c.sheepShearSoundID, protocol.SoundCategoryBlock, id, 1, 1, 0), x, z, s.playerSnapshot())
		}
		s.spawnMobLootItem(dim, x, y, z, "minecraft:white_wool", woolDrop)
		return true
	}
	players := s.playerSnapshot()
	if c := r2107DispenserCache(); c.hasMooshroomShearSound {
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
			c.mooshroomShearSoundID, protocol.SoundCategoryBlock, id, 1, 1, 0), x, z, players)
	}
	removeID := [1]int32{id}
	s.broadcastToNearby(dim, protocol.EncodeRemoveEntities(removeID[:]), x, z, players)
	s.addMobSpawnConfigured(dim, mobCow, x, y, z, 0, false, func(m *mob) {
		m.Baby = false
		m.AgeTicks = 0
		m.CustomName = customName
		m.CustomNameVisible = customNameVisible
	})
	mushroom := "minecraft:red_mushroom"
	if mooshroomVariant == 1 {
		mushroom = "minecraft:brown_mushroom"
	}
	for i := 0; i < 5; i++ {
		s.spawnMobLootItem(dim, x, y, z, mushroom, 1)
	}
	return true
}

// broadcastDispenserMobSound 在生物位置播放剪取音效（原版 shear 传入
// SoundSource.BLOCKS，因此使用方块声音频道）。
func (s *Server) broadcastDispenserMobSound(dim world.Dimension, id int32, x, z float64, name string) {
	sound, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return
	}
	s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
		sound, protocol.SoundCategoryBlock, id, 1, 1, 0), x, z, s.playerSnapshot())
}

// dispenserPlaceVehicle 按原版 BoatDispenseItemBehavior/MinecartDispenseItemBehavior
// 在发射位置放置船或矿车。invalid 表示目标方块不满足原版条件，调用方应回退
// 到默认弹出；placed 表示载具已生成，调用方消耗一个物品。目标有效但载具
// 生成失败（例如同位置已有载具）时 invalid=false、placed=false，不消耗物品。
func (s *Server) dispenserPlaceVehicle(w *world.World, dim world.Dimension, pos [3]int, facing, name string, kind vehicleKind) (invalid, placed bool) {
	offset := dispenserFacingOffset(facing)
	tx, ty, tz := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if _, ok := world.SectionIndex(ty); !ok {
		return true, false
	}
	cx := float64(pos[0]) + 0.5
	cy := float64(pos[1]) + 0.5
	cz := float64(pos[2]) + 0.5
	var x, y, z float64
	var yaw float32
	switch kind {
	case vehicleBoat:
		boatTarget := w.BlockAtNoLoad(tx, ty, tz)
		// 原版检查目标位置的流体状态；含水方块（waterlogged）同样含水。
		if !isWaterState(boatTarget) && !registry.IsWaterloggedState(boatTarget) {
			return true, false
		}
		// 原版：0.5625 + 船宽/2；目标为水时 y 加 1.0。
		const boatOffset = 0.5625 + 1.375/2
		x = cx + float64(offset[0])*boatOffset
		y = cy + float64(offset[1])*1.125 + 1.0
		z = cz + float64(offset[2])*boatOffset
		yaw = dispenserFacingYaw(facing)
	case vehicleMinecart:
		state := w.BlockAtNoLoad(tx, ty, tz)
		blockName, props, known := registry.StateProps(state)
		var yOffset float64
		switch {
		case known && strings.Contains(blockName, "rail"):
			if _, _, sloped, ok := railShapeAxes(props["shape"]); ok && sloped {
				yOffset = 0.6
			} else {
				yOffset = 0.1
			}
		case state == world.AirBlock:
			if _, ok := world.SectionIndex(ty - 1); !ok {
				return true, false
			}
			belowName, belowProps, belowKnown := registry.StateProps(w.BlockAtNoLoad(tx, ty-1, tz))
			if !belowKnown || !strings.Contains(belowName, "rail") {
				return true, false
			}
			_, _, sloped, _ := railShapeAxes(belowProps["shape"])
			if facing == "down" || !sloped {
				yOffset = -0.9
			} else {
				yOffset = -0.4
			}
		default:
			return true, false
		}
		x = cx + float64(offset[0])*1.125
		y = math.Floor(cy) + float64(offset[1]) + yOffset
		z = cz + float64(offset[2])*1.125
	}
	if s.spawnVehicleEntity(dim, name, kind, x, y, z, yaw, nil) == nil {
		return false, false
	}
	return false, true
}

// dispenserFacingYaw 返回 Direction.toYRot() 的朝向角（南 0、西 90、北 180、东 270）。
func dispenserFacingYaw(facing string) float32 {
	switch facing {
	case "south":
		return 0
	case "west":
		return 90
	case "north":
		return 180
	case "east":
		return 270
	}
	return 0
}

// dispenserLaunchFirework 按原版 FireworkRocketItem 的发射配置生成烟花火箭：
// 位置为方块中心沿朝向 0.5000099999997474，速度 = (朝向 + triangle(0,
// 0.0172275)) × 0.5，寿命 = 10×(flight+1) + nextInt(6) + nextInt(7)。
func (s *Server) dispenserLaunchFirework(dim world.Dimension, pos [3]int, facing string, stack item.Stack) bool {
	if !s.arrowsEnabled || s.fireworkRocketTypeID == 0 || s.fireworkRocketItemID == 0 {
		return false
	}
	offset := dispenserFacingOffset(facing)
	const placementOffset = 0.5000099999997474
	x := float64(pos[0]) + 0.5 + float64(offset[0])*placementOffset
	y := float64(pos[1]) + 0.5 + float64(offset[1])*placementOffset
	z := float64(pos[2]) + 0.5 + float64(offset[2])*placementOffset
	rocket, ok := stack.Fireworks()
	flight := int32(0)
	var explosions []item.FireworkExplosion
	if ok {
		flight = rocket.Flight
		explosions = rocket.Explosions
	}
	life := 10*(int(flight)+1) + s.nextInt(6) + s.nextInt(7)
	const power = 0.5
	const uncertainty = 1.0
	vx := (float64(offset[0]) + s.dispenseTriangle(0, 0.0172275*uncertainty)) * power
	vy := (float64(offset[1]) + s.dispenseTriangle(0, 0.0172275*uncertainty)) * power
	vz := (float64(offset[2]) + s.dispenseTriangle(0, 0.0172275*uncertainty)) * power
	// 入表前写入 Firework 字段：后台 tickArrows 可能在入表后立即处理该投射物。
	shown := stack
	shown.Count = 1
	projectile := &arrowEntity{
		ID:                 s.entityIDs.Add(1),
		UUID:               newEntityUUID(),
		Dim:                dim,
		X:                  x,
		Y:                  y,
		Z:                  z,
		VelX:               vx,
		VelY:               vy,
		VelZ:               vz,
		TypeID:             s.fireworkRocketTypeID,
		ItemID:             s.fireworkRocketItemID,
		ItemStack:          shown,
		Firework:           true,
		FireworkLife:       life,
		FireworkExplosions: explosions,
	}
	s.entityMu.Lock()
	if len(s.arrows) >= maxActiveThrownProjectiles {
		s.entityMu.Unlock()
		return false
	}
	s.arrows[projectile.ID] = projectile
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, projectile.ID)
	add := s.arrowAddEntityPacket(projectile)
	// 烟花实体需要完整的 fireworks 组件才能渲染爆炸配置；
	// arrowMetadataPackets 只发送 ItemID/Count，因此这里直接编码完整堆栈。
	metadata := protocol.EncodeEntityMetadataItem(projectile.ID, shown.AppendSlot(nil))
	s.entityMu.Unlock()
	for _, player := range targets {
		player.tryWrite(add)
		player.tryWrite(metadata)
	}
	return true
}

// shootDispenserArrow 按 facing 发射一支箭（原版 ProjectileDispenseBehavior +
// DispenseConfig 默认值：速度 1.1、散布 6°）；返回是否成功。
// 光灵箭使用 spectral_arrow 实体类型与物品元数据，命中后施加发光。
func (s *Server) shootDispenserArrow(dim world.Dimension, pos [3]int, facing string, spectral bool) bool {
	if !s.arrowsEnabled {
		return false
	}
	typeID := s.arrowTypeID
	itemID := int32(0)
	if spectral {
		typeID = s.spectralArrowTypeID
		if c := r2107DispenserCache(); c.hasSpectralArrowItem {
			itemID = c.spectralArrowItemID
		}
	}
	offset := dispenserFacingOffset(facing)
	x := float64(pos[0]) + 0.5
	y := float64(pos[1]) + 0.5
	z := float64(pos[2]) + 0.5
	const power = 1.1
	vx := float64(offset[0]) * power
	vy := float64(offset[1]) * power
	vz := float64(offset[2]) * power
	// Projectile.shoot 的散布：每轴加 6° 的随机扰动（velocity 归一化前）。
	vx += s.dispenseTriangle(0, 0.0172275*6) * 2
	vy += s.dispenseTriangle(0, 0.0172275*6) * 2
	vz += s.dispenseTriangle(0, 0.0172275*6) * 2
	arrow := &arrowEntity{
		ID:       s.entityIDs.Add(1),
		UUID:     newEntityUUID(),
		Dim:      dim,
		X:        x,
		Y:        y,
		Z:        z,
		VelX:     vx,
		VelY:     vy,
		VelZ:     vz,
		Damage:   2,
		TypeID:   typeID,
		ItemID:   itemID,
		Spectral: spectral,
	}
	arrow.Yaw, arrow.Pitch = projectileRotFromVelocity(vx, vy, vz)
	s.entityMu.Lock()
	if len(s.arrows) >= maxActiveThrownProjectiles {
		s.entityMu.Unlock()
		return false
	}
	s.arrows[arrow.ID] = arrow
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, arrow.ID)
	add := protocol.EncodeAddEntity(arrow.ID, arrow.UUID, s.arrowTypeIDFor(arrow),
		arrow.X, arrow.Y, arrow.Z, arrow.VelX, arrow.VelY, arrow.VelZ, 0, 0)
	metadata := s.arrowMetadataPackets(arrow)
	s.entityMu.Unlock()
	for _, player := range targets {
		player.tryWrite(add)
		for _, packet := range metadata {
			player.tryWrite(packet)
		}
	}
	return true
}

var (
	r1506DispenserTNTRange   = computeBlockStateRange("minecraft:tnt")
	r1506DispenserGrassRange = computeBlockStateRange("minecraft:grass_block")
)

func r1506DispenserIsGrassBlock(state uint16) bool {
	if r1506DispenserGrassRange.valid {
		return r1506DispenserGrassRange.contains(state)
	}
	name, ok := registry.BlockNameByState(state)
	return ok && name == "minecraft:grass_block"
}

func r1506DispenserIsTNT(state uint16) bool {
	if r1506DispenserTNTRange.valid {
		return r1506DispenserTNTRange.contains(state)
	}
	name, ok := registry.BlockNameByState(state)
	return ok && name == "minecraft:tnt"
}

// dispenserIgnite 处理打火石发射行为：在发射位置放置火（可放置时），
// 或点燃发射位置的 TNT 方块（原版 FlintAndSteelItem 的发射行为）。
func (s *Server) dispenserIgnite(dim world.Dimension, pos [3]int, facing string) bool {
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	offset := dispenserFacingOffset(facing)
	target := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
	if _, ok := world.SectionIndex(target[1]); !ok {
		return false
	}
	if !s.insideBorder(float64(pos[0])+0.5, float64(pos[2])+0.5) ||
		!s.insideBorder(float64(target[0])+0.5, float64(target[2])+0.5) {
		return false
	}
	if s.isInSpawnProtection(dim, target[0], target[2]) && !s.isInSpawnProtection(dim, pos[0], pos[2]) {
		return false
	}
	state := w.BlockAtNoLoad(target[0], target[1], target[2])
	if r1506DispenserIsTNT(state) {
		if s.primeTntBlock(dim, w, target[0], target[1], target[2]) {
			return true
		}
		return false
	}
	return s.placeFireAt(w, dim, target[0], target[1], target[2])
}

// dispenserPlaceBlock 在发射位置放置方块（潜影盒等）；目标不可替换时失败。
func (s *Server) dispenserPlaceBlock(w *world.World, dim world.Dimension, pos [3]int, facing, blockName string, stack item.Stack) bool {
	offset := dispenserFacingOffset(facing)
	x, y, z := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if !s.insideBorder(float64(pos[0])+0.5, float64(pos[2])+0.5) ||
		!s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	if s.isInSpawnProtection(dim, x, z) && !s.isInSpawnProtection(dim, pos[0], pos[2]) {
		return false
	}
	state, ok := registry.BlockStateIDs[blockName]
	if !ok {
		return false
	}
	existing := w.BlockAtNoLoad(x, y, z)
	if existing != world.AirBlock && !isWaterState(existing) && !isLavaState(existing) {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	if isShulkerBoxBlockName(blockName) {
		s.restoreShulkerBoxContents(w, dim, x, y, z, stack)
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	s.updateRedstoneAround(dim, x, y, z)
	s.updateFluidsAround(dim, x, y, z)
	return true
}

// dispenserBoneMeal 处理发射器的骨粉行为：对发射位置的草方块催熟
// （近似原版 BoneMealItem：目标必须是草方块；在周围 3×3 的草方块上按
// 概率生成草与花）。成功（至少放置一个方块）时消耗骨粉。
// 作物/树苗催熟仍按普通骨粉路径处理，未逐项区分。
func (s *Server) dispenserBoneMeal(w *world.World, dim world.Dimension, pos [3]int, facing string) bool {
	offset := dispenserFacingOffset(facing)
	tx, ty, tz := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if _, ok := world.SectionIndex(ty); !ok {
		return false
	}
	if !s.insideBorder(float64(pos[0])+0.5, float64(pos[2])+0.5) ||
		!s.insideBorder(float64(tx)+0.5, float64(tz)+0.5) {
		return false
	}
	if s.isInSpawnProtection(dim, tx, tz) && !s.isInSpawnProtection(dim, pos[0], pos[2]) {
		return false
	}
	state := w.BlockAtNoLoad(tx, ty, tz)
	if !r1506DispenserIsGrassBlock(state) {
		return false
	}
	if _, ok := world.SectionIndex(ty + 1); !ok {
		return false
	}
	changed := false
	plantCache := r2107DispenserCache()
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			x, z := tx+dx, tz+dz
			ground := w.BlockAtNoLoad(x, ty, z)
			if !r1506DispenserIsGrassBlock(ground) {
				continue
			}
			if w.BlockAtNoLoad(x, ty+1, z) != world.AirBlock {
				continue
			}
			roll := s.nextRandom() % 100
			var plantState uint16
			var ok bool
			switch {
			case roll < 20:
				switch s.nextRandom() % 3 {
				case 0:
					plantState, ok = plantCache.dandelionStateID, plantCache.hasDandelion
				case 1:
					plantState, ok = plantCache.poppyStateID, plantCache.hasPoppy
				default:
					plantState, ok = plantCache.cornflowerStateID, plantCache.hasCornflower
				}
			case roll < 70:
				plantState, ok = plantCache.shortGrassStateID, plantCache.hasShortGrass
			default:
				continue
			}
			if !ok {
				continue
			}
			if !w.SetBlockLoaded(x, ty+1, z, plantState) {
				continue
			}
			s.broadcastBlockUpdate(dim, x, ty+1, z, int32(plantState))
			changed = true
		}
	}
	return changed
}

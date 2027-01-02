//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	r1607CauldronNone       uint8 = 0
	r1607CauldronEmpty      uint8 = 1
	r1607CauldronWater      uint8 = 0x20
	r1607CauldronLava       uint8 = 0x30
	r1607CauldronPowderSnow uint8 = 0x40
)

type r1607BucketData struct {
	bucketID           int32
	waterBucketID      int32
	lavaBucketID       int32
	powderSnowBucketID int32
	axolotlBucketID    int32
	glassBottleID      int32
	potionID           int32
	waterPotionID      int32

	emptyCauldron     uint16
	emptyCauldronOK   bool
	lavaCauldron      uint16
	lavaCauldronOK    bool
	waterCauldronFull uint16
	waterCauldronOK   bool
	snowCauldronFull  uint16
	snowCauldronOK    bool
	cauldronMeta      []uint8
	isWater           []bool

	soundFillWater      int32
	soundFillLava       int32
	soundEmptyWater     int32
	soundEmptyLava      int32
	soundFillAxolotl    int32
	soundEmptyAxolotl   int32
	soundFillPowderSnow int32
	soundEmptyPowder    int32
	soundBottleFill     int32
}

func r1607ResolveItemID(name string) int32 {
	if id, err := registry.ItemID(name); err == nil {
		return id
	}
	return -1
}

func r1607ResolveSoundID(name string) int32 {
	if id, ok := registry.StaticEntryID("minecraft:sound_event", name); ok {
		return id
	}
	return -1
}

var r1607BucketTables = sync.OnceValue(func() *r1607BucketData {
	data := &r1607BucketData{
		bucketID:            r1607ResolveItemID(bucketItemName),
		waterBucketID:       r1607ResolveItemID(waterBucketItemName),
		lavaBucketID:        r1607ResolveItemID(lavaBucketItemName),
		powderSnowBucketID:  r1607ResolveItemID(powderSnowBucketItemName),
		axolotlBucketID:     r1607ResolveItemID(axolotlBucketItemName),
		glassBottleID:       r1607ResolveItemID("minecraft:glass_bottle"),
		potionID:            r1607ResolveItemID("minecraft:potion"),
		soundFillWater:      r1607ResolveSoundID("minecraft:item.bucket.fill"),
		soundFillLava:       r1607ResolveSoundID("minecraft:item.bucket.fill_lava"),
		soundEmptyWater:     r1607ResolveSoundID("minecraft:item.bucket.empty"),
		soundEmptyLava:      r1607ResolveSoundID("minecraft:item.bucket.empty_lava"),
		soundFillAxolotl:    r1607ResolveSoundID("minecraft:item.bucket.fill_axolotl"),
		soundEmptyAxolotl:   r1607ResolveSoundID("minecraft:item.bucket.empty_axolotl"),
		soundFillPowderSnow: r1607ResolveSoundID("minecraft:item.bucket.fill_powder_snow"),
		soundEmptyPowder:    r1607ResolveSoundID("minecraft:item.bucket.empty_powder_snow"),
		soundBottleFill:     r1607ResolveSoundID("minecraft:item.bottle.fill"),
	}
	if pid, ok := registry.PotionIDByName("minecraft:water"); ok {
		data.waterPotionID = pid
	}
	data.emptyCauldron, data.emptyCauldronOK = registry.BlockStateIDs["minecraft:cauldron"]
	data.lavaCauldron, data.lavaCauldronOK = registry.BlockStateIDs["minecraft:lava_cauldron"]
	data.waterCauldronFull, data.waterCauldronOK = cauldronWaterState(3)
	data.snowCauldronFull, data.snowCauldronOK = snowCauldronState(3)

	var tmp [65536]uint8
	maxID := 0
	if data.emptyCauldronOK && int(data.emptyCauldron) > 0 {
		id := int(data.emptyCauldron)
		tmp[id] = r1607CauldronEmpty
		if id > maxID {
			maxID = id
		}
	}
	if data.lavaCauldronOK && int(data.lavaCauldron) > 0 {
		id := int(data.lavaCauldron)
		tmp[id] = r1607CauldronLava
		if id > maxID {
			maxID = id
		}
	}
	for level := 1; level <= 3; level++ {
		if st, ok := cauldronWaterState(level); ok && int(st) > 0 {
			id := int(st)
			tmp[id] = r1607CauldronWater | uint8(level)
			if id > maxID {
				maxID = id
			}
		}
		if st, ok := snowCauldronState(level); ok && int(st) > 0 {
			id := int(st)
			tmp[id] = r1607CauldronPowderSnow | uint8(level)
			if id > maxID {
				maxID = id
			}
		}
	}
	if maxID > 0 {
		data.cauldronMeta = make([]uint8, maxID+1)
		copy(data.cauldronMeta, tmp[:maxID+1])
	}
	var waterTmp [65536]bool
	waterMax := 0
	for st := uint32(1); st < 65536; st++ {
		if info, ok := fluidInfoOf(uint16(st)); ok && info.name == waterBlockName {
			waterTmp[st] = true
			waterMax = int(st)
		}
	}
	if waterMax > 0 {
		data.isWater = make([]bool, waterMax+1)
		copy(data.isWater, waterTmp[:waterMax+1])
	}
	return data
})

func r1607CauldronMetaOf(tbl *r1607BucketData, state uint16) uint8 {
	if int(state) >= len(tbl.cauldronMeta) {
		return r1607CauldronNone
	}
	return tbl.cauldronMeta[state]
}

// 桶（对照 1.21.11 反编译的 BucketItem 与发射器的桶行为 lg$10/lg$11）。
//
//   - 空桶点击源流体（level 0 的水/岩浆）→ 收起流体并把装满的桶交给玩家；
//   - 水桶/岩浆桶点击可替换位置 → 放置源流体并退还空桶；
//   - 下界倒水：不放置流体，播放咝咝声（世界事件 1501），桶仍被消耗；
//   - 发射器：空桶收集前方源流体（lg$11，consumeWithRemainder：数量归零时
//     返回装满的桶，否则把装满的桶放回发射器、放不下时弹出）；
//     水桶/岩浆桶在前方放置流体（lg$10，成功时变为空桶）。

const (
	bucketItemName      = "minecraft:bucket"
	waterBucketItemName = "minecraft:water_bucket"
	lavaBucketItemName  = "minecraft:lava_bucket"
	// powderSnowBucketItemName 在下界/放置逻辑中不可放置（无细雪方块模拟）：
	// 与一个普通桶一致地回退为移除/弹出。
	powderSnowBucketItemName = "minecraft:powder_snow_bucket"
)

// 美西螈桶（对照 1.21.11 反编译的 Bucketable/cti 与 Axolotl/ctr）：
//
//   - 水桶右键美西螈（Mob.interact 的 Bucketable 分支要求手持水桶）→ 收起为
//     minecraft:axolotl_bucket，桶里保存变体（minecraft:axolotl/variant）与
//     年龄（minecraft:bucket_entity_data 的 Age，负值表示幼年）；
//   - 美西螈桶右键水面 → 在点击面外侧生成对应变体/年龄的美西螈并变回空桶；
//   - 创造模式不消耗手持物品（与其它桶一致）。
const (
	axolotlBucketItemName = "minecraft:axolotl_bucket"
	// bucketEntityDataComponentID / axolotlVariantComponentID 是 1.21.11
	// reports/registries.json 的 minecraft:data_component_type ID（与
	// internal/item 中 damage=3、potion_contents=49 等常量同一份注册表）。
	// internal/item 没有美西螈桶的专用字段，因此本文件按原始网络负载读写。
	bucketEntityDataComponentID = 57 // NBT Compound：原版存 Age 等实体字段
	axolotlVariantComponentID   = 99 // VarInt：变体 ID（0 lucy、1 wild、2 gold、3 cyan、4 blue）
	axolotlVariantBlue          = 4
	axolotlVariantCount         = 5
)

// 网络 NBT 单标签编码所需的终止符（1.20.2 起根 Compound 省略标签名；
// 其余标签类型常量复用 tellraw.go 中的 nbtTagInt/nbtTagCompound）。
const nbtTagEnd = 0x00

// bucketFluidName 返回桶物品对应的流体名（非流体桶返回 false）。
func bucketFluidName(name string) (string, bool) {
	switch name {
	case waterBucketItemName:
		return waterBlockName, true
	case lavaBucketItemName:
		return lavaBlockName, true
	}
	return "", false
}

// r1607PlayBucketSoundID 使用预解析音效 ID 播放桶音效。
func (s *Server) r1607PlayBucketSoundID(dim world.Dimension, x, y, z int, soundID int32) {
	if soundID < 0 {
		return
	}
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0), dim, float64(x), float64(z), nil)
}

// playBucketSound 向附近玩家播放桶音效（空/满、水/岩浆）。
func (s *Server) playBucketSound(dim world.Dimension, x, y, z int, name string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return
	}
	s.r1607PlayBucketSoundID(dim, x, y, z, soundID)
}

// placeFluidSource 在 (x,y,z) 放置流体源（可替换且非同一流体源时）。
// ultraWarmDim 为 true（下界）时不放置水（返回 fizz=true, placed=false）。
// 返回 (placed, fizz)。
func (s *Server) placeFluidSource(w *world.World, dim world.Dimension, x, y, z int, name string) (bool, bool) {
	if w == nil {
		return false, false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false, false
	}
	state := w.BlockAtNoLoad(x, y, z)
	if info, ok := fluidInfoOf(state); ok && info.name == name && info.source {
		return false, false // 原版：不把流体倒入同种源方块
	}
	if name == waterBlockName {
		if next, ok := registry.WaterloggedState(state, true); ok {
			if registry.IsWaterloggedState(state) {
				return false, false
			}
			if !w.SetBlockLoaded(x, y, z, next) {
				return false, false
			}
			s.broadcastBlockUpdate(dim, x, y, z, int32(next))
			return true, false
		}
	}
	if !s.fluidReplaceable(state) && state != world.AirBlock {
		return false, false
	}
	if name == waterBlockName && s.envWaterEvaporates(dim) {
		return false, true
	}
	source, ok := fluidSourceState(name)
	if !ok {
		return false, false
	}
	if !w.SetBlockLoaded(x, y, z, source) {
		return false, false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(source))
	s.updateFluidsAround(dim, x, y, z)
	s.scheduleFluidTick(dim, [3]int{x, y, z}, fluidTickDelay(name, dim))
	return true, false
}

// tryUseBucket 处理玩家右键方块时的桶逻辑（放在容器交互之后、方块放置之前）。
// 返回 true 表示已处理（调用方跳过后续放置流程）。
func (s *Server) tryUseBucket(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player == nil || w == nil || player.isDead() {
		return false
	}
	if mode := player.gameModeID(); mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	stack := player.inventory.Get(player.selectedHotbarSlot())
	if stack.IsEmpty() {
		return false
	}
	tbl := r1607BucketTables()
	itemID := stack.ItemID
	// 快速拒绝非桶物品（绝大多数玩家右键都不是拿着桶）。
	if itemID != tbl.bucketID && itemID != tbl.waterBucketID && itemID != tbl.lavaBucketID &&
		itemID != tbl.powderSnowBucketID && itemID != tbl.axolotlBucketID {
		return false
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	dim := w.Dimension()
	offset := blockFaceOffsets[use.Direction]
	// 炼药锅：岩浆/细雪锅的桶装入与取出（原版 Cauldron 的
	// LayeredCauldronBlock / LavaCauldronBlock 交互）。
	if s.r1607TryUseCauldronBucketID(player, w, use, itemID, tbl) {
		return true
	}
	// 空桶：收集点击位置的源流体（原版 SOURCE_ONLY 射线检测）。
	if itemID == tbl.bucketID {
		if _, ok := world.SectionIndex(use.Y); !ok || !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
			return false
		}
		targetState := w.BlockAtNoLoad(use.X, use.Y, use.Z)
		info, isFluid := fluidInfoOf(targetState)
		if !isFluid && registry.IsWaterloggedState(targetState) {
			if tbl.waterBucketID < 0 {
				return false
			}
			next, ok := registry.WaterloggedState(targetState, false)
			if !ok || !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
				return false
			}
			s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
			s.r1607PlayBucketSoundID(dim, use.X, use.Y, use.Z, tbl.soundFillWater)
			s.replaceHeldItemWithRemainder(player, stack.ItemID, tbl.waterBucketID)
			advancementTriggerFilledBucket(s, player, item.Stack{ItemID: tbl.waterBucketID, Count: 1})
			return true
		}
		if !isFluid || !info.source {
			return false
		}
		filled := tbl.waterBucketID
		soundID := tbl.soundFillWater
		if info.name == lavaBlockName {
			filled = tbl.lavaBucketID
			soundID = tbl.soundFillLava
		}
		if filled < 0 {
			return false
		}
		if !w.SetBlockLoaded(use.X, use.Y, use.Z, world.AirBlock) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(world.AirBlock))
		s.updateFluidsAround(dim, use.X, use.Y, use.Z)
		s.r1607PlayBucketSoundID(dim, use.X, use.Y, use.Z, soundID)
		s.replaceHeldItemWithRemainder(player, stack.ItemID, filled)
		advancementTriggerFilledBucket(s, player, item.Stack{ItemID: filled, Count: 1})
		return true
	}
	// 美西螈桶：在点击面外侧的水面释放美西螈并变回空桶。
	if itemID == tbl.axolotlBucketID {
		return s.releaseAxolotlBucket(player, w, use)
	}
	// 水桶/岩浆桶：在点击面外侧放置源流体。
	var fluidName string
	var emptySound int32
	switch itemID {
	case tbl.waterBucketID:
		fluidName = waterBlockName
		emptySound = tbl.soundEmptyWater
	case tbl.lavaBucketID:
		fluidName = lavaBlockName
		emptySound = tbl.soundEmptyLava
	default:
		return false
	}
	tx, ty, tz := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if !s.insideBorder(float64(tx)+0.5, float64(tz)+0.5) {
		return false
	}
	placed, fizz := s.placeFluidSource(w, dim, tx, ty, tz, fluidName)
	if fizz {
		s.broadcastWorldEvent(dim, [3]int{tx, ty, tz}, 1501, 0)
		placed = true // 桶被消耗但流体蒸发
	}
	if !placed {
		return false
	}
	s.r1607PlayBucketSoundID(dim, tx, ty, tz, emptySound)
	// 生存模式消耗水桶并退还空桶；创造模式保留当前桶（原版创造不消耗）。
	if player.gameModeID() == uint8(config.GameModeCreative) || tbl.bucketID < 0 {
		return true
	}
	s.replaceHeldItemWithRemainder(player, stack.ItemID, tbl.bucketID)
	return true
}

// tryBucketAxolotl 处理水桶右键美西螈：收起为美西螈桶（原版 Bucketable 的
// Mob.interact 路径，cti.a 要求手持 minecraft:water_bucket）。
// 返回 true 表示本次交互已被处理。
func (s *Server) tryBucketAxolotl(player *session, details protocol.InteractDetails) bool {
	if player == nil || player.isDead() {
		return false
	}
	mode := player.gameModeID()
	if mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	tbl := r1607BucketTables()
	held := player.inventory.Get(handSlot)
	if tbl.waterBucketID < 0 || held.ItemID != tbl.waterBucketID || held.IsEmpty() {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Kind != mobAxolotl || m.Dim != player.dimensionID() ||
		math.Hypot(px-m.X, pz-m.Z) > playerEntityInteractionRange(player) || math.Abs(py-m.Y) > 4 {
		s.entityMu.Unlock()
		return false
	}
	bucket, ok := axolotlBucketStack(m)
	if !ok {
		s.entityMu.Unlock()
		return false
	}
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	m.Dead = true // 原版 Bucketable 走 discard()：不再被 AI/同步视为存活实体
	delete(s.mobs, id)
	s.entityMu.Unlock()
	// 原版先播放实体音效再移除实体（cti.a 的 playSound 早于 discard）。
	if tbl.soundFillAxolotl >= 0 {
		s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(tbl.soundFillAxolotl, protocol.SoundCategoryNeutral,
			id, 1, 1, 0), x, z, s.playerSnapshot())
	}
	var removeIDs [1]int32
	removeIDs[0] = id
	s.broadcastToNearby(dim, protocol.EncodeRemoveEntities(removeIDs[:]), x, z, s.playerSnapshot())
	if mode == uint8(config.GameModeCreative) { // 创造模式保留水桶
		return true
	}
	remaining, ok := player.inventory.ConsumeMatching(handSlot, held.ItemID, 1)
	if !ok {
		return true
	}
	if remaining.IsEmpty() {
		player.inventory.Set(handSlot, bucket)
		player.syncInventorySlot(handSlot)
	} else {
		player.syncInventorySlot(handSlot)
		left, changed := player.inventory.Add(bucket)
		for _, changedSlot := range changed {
			player.syncInventorySlot(changedSlot)
		}
		if left > 0 {
			bucket.Count = left
			s.dropItemFromPlayerStack(player, bucket)
		}
	}
	advancementTriggerFilledBucket(s, player, bucket)
	return true
}

// releaseAxolotlBucket 处理美西螈桶右键水面：在点击面外侧生成生物并变回空桶
// （原版 FishBucketItem.use；gmcs 以点击水面作为释放条件）。
func (s *Server) releaseAxolotlBucket(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player == nil || w == nil || player.isDead() {
		return false
	}
	if mode := player.gameModeID(); mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	tx, ty, tz := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(ty); !ok || !s.insideBorder(float64(tx)+0.5, float64(tz)+0.5) {
		return false
	}
	if !isWaterBlockState(w.BlockAtNoLoad(use.X, use.Y, use.Z)) && !isWaterBlockState(w.BlockAtNoLoad(tx, ty, tz)) {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if !isItem(held, axolotlBucketItemName) {
		return false
	}
	dim := w.Dimension()
	m := s.addMob(dim, mobAxolotl, float64(tx)+0.5, float64(ty), float64(tz)+0.5)
	if m == nil {
		return false
	}
	tbl := r1607BucketTables()
	s.applyAxolotlBucketState(m, axolotlBucketVariant(held), axolotlBucketAge(held))
	s.r1607PlayBucketSoundID(dim, tx, ty, tz, tbl.soundEmptyAxolotl)
	if player.gameModeID() == uint8(config.GameModeCreative) || tbl.bucketID < 0 { // 创造模式保留美西螈桶
		return true
	}
	s.replaceHeldItemWithRemainder(player, held.ItemID, tbl.bucketID)
	return true
}

// isWaterBlockState 报告状态是否为水（含流动水；含水方块不算水面）。
func isWaterBlockState(state uint16) bool {
	tbl := r1607BucketTables().isWater
	return int(state) < len(tbl) && tbl[state]
}

// applyAxolotlBucketState 把桶里保存的变体/年龄写回新生成的生物。
// 年龄按原版 getAge 语义换算：负值表示幼年，取反得到剩余成长 tick。
// 变体与年龄都要在生成包/后续同步中体现：若与 addMob 的随机初始值不同，
// 补发 DATA_VARIANT_ID 与 AgeableMob 的 Baby 元数据。
func (s *Server) applyAxolotlBucketState(m *mob, variant uint8, age int32) {
	if variant >= axolotlVariantCount {
		variant = 0
	}
	baby := age < 0
	ageTicks := 0
	if baby {
		ageTicks = int(min(max(-int64(age), 1), int64(mobBabyGrowTicks)))
	}
	s.entityMu.Lock()
	variantChanged := m.AxolotlVariant != variant
	m.AxolotlVariant = variant
	ageChanged := m.Baby != baby || m.AgeTicks != ageTicks
	m.Baby = baby
	m.AgeTicks = ageTicks
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	if variantChanged {
		s.broadcastToNearby(dim, protocol.EncodeEntityMetadataVarInt(id,
			protocol.EntityMetadataAxolotlVariantIndex, int32(variant)), x, z, s.playerSnapshot())
	}
	if ageChanged {
		s.broadcastToNearby(dim, protocol.EncodeEntityMetadataBool(id,
			protocol.EntityMetadataAgeableBabyIndex, baby), x, z, s.playerSnapshot())
	}
}

// axolotlBucketStack 构造收起的美西螈桶：写入变体与 Age 组件。
func axolotlBucketStack(m *mob) (item.Stack, bool) {
	id := r1607BucketTables().axolotlBucketID
	if id < 0 {
		return item.Empty(), false
	}
	variant := m.AxolotlVariant
	if variant >= axolotlVariantCount {
		variant = 0
	}
	age := int32(0)
	if m.Baby {
		age = -int32(m.AgeTicks)
	}
	stack := item.Stack{ItemID: id, Count: 1}
	stack = stack.WithComponent(bucketEntityDataComponentID, axolotlBucketEntityData(age))
	stack = stack.WithComponent(axolotlVariantComponentID, protocol.AppendVarInt(nil, int32(variant)))
	return stack, true
}

// axolotlBucketEntityData 构造 bucket_entity_data 组件负载：无名根 Compound
// （1.20.2 起的网络 NBT），只含原版 Axolotl.saveToBucketTag 写入的 Age。
func axolotlBucketEntityData(age int32) []byte {
	data := make([]byte, 12)
	data[0] = nbtTagCompound
	data[1] = nbtTagInt
	data[2] = 0
	data[3] = 3
	data[4] = 'A'
	data[5] = 'g'
	data[6] = 'e'
	binary.BigEndian.PutUint32(data[7:11], uint32(age))
	data[11] = nbtTagEnd
	return data
}

// axolotlBucketAge 从 bucket_entity_data 组件读取 Age；组件缺失或负载不是
// 本服务器写出的 Compound{Age:int} 时返回 0（成年）。
func axolotlBucketAge(stack item.Stack) int32 {
	payload, ok := stack.Component(bucketEntityDataComponentID)
	if !ok || len(payload) != 12 || payload[0] != nbtTagCompound || payload[1] != nbtTagInt ||
		payload[2] != 0 || payload[3] != 3 || payload[4] != 'A' || payload[5] != 'g' || payload[6] != 'e' || payload[11] != nbtTagEnd {
		return 0
	}
	return int32(binary.BigEndian.Uint32(payload[7:11]))
}

// axolotlBucketVariant 从 axolotl/variant 组件读取变体 ID；组件缺失、负载
// 损坏或 ID 越界时返回 0（lucy）。
func axolotlBucketVariant(stack item.Stack) uint8 {
	payload, ok := stack.Component(axolotlVariantComponentID)
	if !ok {
		return 0
	}
	value, n, err := protocol.DecodeVarInt(payload)
	if err != nil || n != len(payload) || value < 0 || value >= axolotlVariantCount {
		return 0
	}
	return uint8(value)
}

// filledBucketItemName 返回流体对应的装满桶物品名。
func filledBucketItemName(fluidName string) string {
	if fluidName == lavaBlockName {
		return lavaBucketItemName
	}
	return waterBucketItemName
}

// bucketFillSound / bucketEmptySound 返回桶音效名（水/岩浆不同）。
func bucketFillSound(fluidName string) string {
	if fluidName == lavaBlockName {
		return "minecraft:item.bucket.fill_lava"
	}
	return "minecraft:item.bucket.fill"
}

func bucketEmptySound(fluidName string) string {
	if fluidName == lavaBlockName {
		return "minecraft:item.bucket.empty_lava"
	}
	return "minecraft:item.bucket.empty"
}

// replaceHeldItemWithRemainder 消耗手中 1 个预期物品并把 result 放回（原版
// consumeWithRemainder 的玩家版本）：数量归零时直接替换槽位物品，
// 否则把 result 放入背包（放不下时掉落）。
func (s *Server) replaceHeldItemWithRemainder(player *session, expectedItemID, resultItemID int32) {
	if player == nil {
		return
	}
	slot := player.selectedHotbarSlot()
	stack, ok := player.inventory.ConsumeMatching(slot, expectedItemID, 1)
	if !ok {
		return
	}
	var slotBuf [64]byte
	if stack.IsEmpty() {
		replacement := item.Stack{ItemID: resultItemID, Count: 1}
		player.inventory.Set(slot, replacement)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), replacement.AppendSlot(slotBuf[:0])))
		return
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(slotBuf[:0])))
	remainder := item.Stack{ItemID: resultItemID, Count: 1}
	remaining, changed := player.inventory.Add(remainder)
	for _, changedSlot := range changed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(changedSlot), player.inventory.Get(changedSlot).AppendSlot(slotBuf[:0])))
	}
	if remaining > 0 {
		remainder.Count = remaining
		s.dropItemFromPlayerStack(player, remainder)
	}
}

// dropItemFromPlayerStack 把剩余物品以掉落物形式在玩家脚边生成。
func (s *Server) dropItemFromPlayerStack(player *session, stack item.Stack) {
	if stack.IsEmpty() {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	s.spawnItem(player.dimensionID(), stack, x, y+0.25, z, 0, 0.1, 0, itemPickupDelayPlayer)
}

// dispenserEmptyBucket 处理发射器的“倒出流体”行为（原版 lg$10）：
// 在前方放置流体，成功时返回空桶；失败时返回 (stack, false) 由调用方弹出。
func (s *Server) dispenserEmptyBucket(w *world.World, dim world.Dimension, pos [3]int, facing string, stack item.Stack, name string) (item.Stack, bool) {
	fluidName, ok := bucketFluidName(name)
	if !ok {
		return stack, false
	}
	offset := dispenserFacingOffset(facing)
	x, y, z := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if !s.insideBorder(float64(pos[0])+0.5, float64(pos[2])+0.5) ||
		!s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return stack, false
	}
	if s.isInSpawnProtection(dim, x, z) && !s.isInSpawnProtection(dim, pos[0], pos[2]) {
		return stack, false
	}
	placed, fizz := s.placeFluidSource(w, dim, x, y, z, fluidName)
	if fizz {
		s.broadcastWorldEvent(dim, [3]int{x, y, z}, 1501, 0)
	}
	if !placed && !fizz {
		return stack, false
	}
	bucketID := r1607BucketTables().bucketID
	if bucketID < 0 {
		return stack, false
	}
	return item.Stack{ItemID: bucketID, Count: 1}, true
}

// dispenserFillBucket 处理发射器的“装满桶”行为（原版 lg$11）：
// 前方是源流体时收起并消耗 1 个空桶；返回 (槽位剩余, 装满的桶, 是否成功)。
// 装满的桶由调用方放回发射器（放不下时弹出）。
func (s *Server) dispenserFillBucket(w *world.World, dim world.Dimension, pos [3]int, facing string, stack item.Stack) (item.Stack, item.Stack, bool) {
	offset := dispenserFacingOffset(facing)
	x, y, z := pos[0]+offset[0], pos[1]+offset[1], pos[2]+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return stack, item.Empty(), false
	}
	if !s.insideBorder(float64(pos[0])+0.5, float64(pos[2])+0.5) ||
		!s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return stack, item.Empty(), false
	}
	if s.isInSpawnProtection(dim, x, z) && !s.isInSpawnProtection(dim, pos[0], pos[2]) {
		return stack, item.Empty(), false
	}
	state := w.BlockAtNoLoad(x, y, z)
	info, isFluid := fluidInfoOf(state)
	if !isFluid || !info.source {
		return stack, item.Empty(), false
	}
	tbl := r1607BucketTables()
	filledID := tbl.waterBucketID
	if info.name == lavaBlockName {
		filledID = tbl.lavaBucketID
	}
	if filledID < 0 {
		return stack, item.Empty(), false
	}
	if !w.SetBlockLoaded(x, y, z, world.AirBlock) {
		return stack, item.Empty(), false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	s.updateFluidsAround(dim, x, y, z)
	s.broadcastWorldEvent(dim, [3]int{x, y, z}, 1000, 0)
	// consumeWithRemainder：槽位减少 1；数量归零时返回装满的桶作为槽位内容。
	remaining := stack
	remaining.Count--
	filled := item.Stack{ItemID: filledID, Count: 1}
	if remaining.Count <= 0 {
		return filled, item.Empty(), true
	}
	return remaining, filled, true
}

// tryUseCauldronBucket 处理炼药锅的桶交互：
//   - 空桶从满水（level=3）water_cauldron 取出水桶，锅变回空 cauldron；
//   - 水桶倒入空 cauldron 或已有水的 water_cauldron，水位直接变为 3；
//     原版 1.21.11 CauldronInteraction 对水桶没有满层判断，满水锅同样会
//     播放倒水音效并在生存模式把水桶换成空桶；
//   - 空桶从 lava_cauldron 取出岩浆桶，锅变回空 cauldron；
//   - 岩浆桶倒入空 cauldron，锅变为 lava_cauldron，桶变回空桶；
//   - 空桶从满层（level=3）powder_snow_cauldron 取出细雪桶，锅变空；
//   - 细雪桶倒入空 cauldron，直接填满 3 层。
//
// 返回 true 表示交互已被处理。创造模式保留手持桶（与原版一致）。
func (s *Server) tryUseCauldronBucket(player *session, w *world.World, use protocol.UseItemOn, heldName string) bool {
	tbl := r1607BucketTables()
	var heldID int32 = -1
	switch heldName {
	case bucketItemName:
		heldID = tbl.bucketID
	case waterBucketItemName:
		heldID = tbl.waterBucketID
	case lavaBucketItemName:
		heldID = tbl.lavaBucketID
	case powderSnowBucketItemName:
		heldID = tbl.powderSnowBucketID
	default:
		return false
	}
	if heldID < 0 {
		return false
	}
	return s.r1607TryUseCauldronBucketID(player, w, use, heldID, tbl)
}

func (s *Server) r1607TryUseCauldronBucketID(player *session, w *world.World, use protocol.UseItemOn, heldID int32, tbl *r1607BucketData) bool {
	if player == nil || w == nil || player.isDead() {
		return false
	}
	if mode := player.gameModeID(); mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok || !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
		return false
	}
	current := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	meta := r1607CauldronMetaOf(tbl, current)
	if meta == r1607CauldronNone || !tbl.emptyCauldronOK {
		return false
	}
	dim := w.Dimension()
	setCauldron := func(next uint16, soundID int32) bool {
		if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
		s.r1607PlayBucketSoundID(dim, use.X, use.Y, use.Z, soundID)
		return true
	}
	switch {
	case heldID == tbl.bucketID && (meta&0xf0) == r1607CauldronWater:
		// 原版 WATER 交互表只允许空桶从 level=3 的水锅取水。
		if (meta & 0x0f) != 3 {
			return false
		}
		if !setCauldron(tbl.emptyCauldron, tbl.soundFillWater) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.waterBucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.waterBucketID)
		}
		return true
	case heldID == tbl.waterBucketID && (meta == r1607CauldronEmpty || (meta&0xf0) == r1607CauldronWater):
		if !tbl.waterCauldronOK {
			return false
		}
		if !setCauldron(tbl.waterCauldronFull, tbl.soundEmptyWater) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.bucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.bucketID)
		}
		return true
	case heldID == tbl.bucketID && meta == r1607CauldronLava:
		if !setCauldron(tbl.emptyCauldron, tbl.soundFillLava) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.lavaBucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.lavaBucketID)
		}
		return true
	case heldID == tbl.lavaBucketID && meta == r1607CauldronEmpty:
		if !tbl.lavaCauldronOK {
			return false
		}
		if !setCauldron(tbl.lavaCauldron, tbl.soundEmptyLava) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.bucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.bucketID)
		}
		return true
	case heldID == tbl.bucketID && (meta&0xf0) == r1607CauldronPowderSnow:
		if (meta & 0x0f) != 3 {
			return false
		}
		if !setCauldron(tbl.emptyCauldron, tbl.soundFillPowderSnow) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.powderSnowBucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.powderSnowBucketID)
		}
		return true
	case heldID == tbl.powderSnowBucketID && meta == r1607CauldronEmpty:
		if !tbl.snowCauldronOK {
			return false
		}
		if !setCauldron(tbl.snowCauldronFull, tbl.soundEmptyPowder) {
			return false
		}
		if player.gameModeID() != uint8(config.GameModeCreative) && tbl.bucketID >= 0 {
			s.replaceHeldItemWithRemainder(player, heldID, tbl.bucketID)
		}
		return true
	}
	return false
}

// powderSnowCauldronLevel 返回细雪锅的层数（1–3）；非细雪锅返回 false。
func powderSnowCauldronLevel(state uint16) (int, bool) {
	meta := r1607CauldronMetaOf(r1607BucketTables(), state)
	if (meta & 0xf0) != r1607CauldronPowderSnow {
		return 0, false
	}
	level := int(meta & 0x0f)
	if level < 1 || level > 3 {
		return 0, false
	}
	return level, true
}

// tryUseCauldronBottle 处理玻璃瓶从水炼药锅取水：水位 -1，玻璃瓶变为水瓶；
// 取完最后一格后炼药锅变为空锅。
func (s *Server) tryUseCauldronBottle(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player == nil || w == nil || player.isDead() {
		return false
	}
	if mode := player.gameModeID(); mode == uint8(config.GameModeSpectator) || mode == uint8(config.GameModeAdventure) {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok || !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
		return false
	}
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	if held.IsEmpty() {
		return false
	}
	tbl := r1607BucketTables()
	if tbl.glassBottleID < 0 || held.ItemID != tbl.glassBottleID {
		return false
	}
	state := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	meta := r1607CauldronMetaOf(tbl, state)
	if (meta & 0xf0) != r1607CauldronWater {
		return false
	}
	level := int(meta & 0x0f)
	if level <= 0 {
		return false
	}
	next, ok := cauldronWaterState(level - 1)
	if !ok || !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	dim := w.Dimension()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	if tbl.potionID < 0 {
		return true
	}
	bottle := item.Stack{ItemID: tbl.potionID, Count: 1, PotionID: tbl.waterPotionID + 1}
	var slotBuf [64]byte
	if player.gameModeID() == uint8(config.GameModeCreative) {
		remaining, changed := player.inventory.Add(bottle)
		for _, changedSlot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(changedSlot), player.inventory.Get(changedSlot).AppendSlot(slotBuf[:0])))
		}
		if remaining > 0 {
			bottle.Count = remaining
			s.dropItemFromPlayerStack(player, bottle)
		}
		s.r1607PlayBucketSoundID(dim, use.X, use.Y, use.Z, tbl.soundBottleFill)
		return true
	}
	remainingStack, ok := player.inventory.ConsumeMatching(slot, held.ItemID, 1)
	if !ok {
		return true
	}
	if remainingStack.IsEmpty() {
		player.inventory.Set(slot, bottle)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), bottle.AppendSlot(slotBuf[:0])))
	} else {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), remainingStack.AppendSlot(slotBuf[:0])))
		remaining, changed := player.inventory.Add(bottle)
		for _, changedSlot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(changedSlot), player.inventory.Get(changedSlot).AppendSlot(slotBuf[:0])))
		}
		if remaining > 0 {
			bottle.Count = remaining
			s.dropItemFromPlayerStack(player, bottle)
		}
	}
	s.r1607PlayBucketSoundID(dim, use.X, use.Y, use.Z, tbl.soundBottleFill)
	return true
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 刷子考古（原版 BrushableBlock / BrushItem / BrushableBlockEntity 的服务端
// 近似）：
//
//   - 手持刷子右键 suspicious_sand / suspicious_gravel 开始刷拭，方块的 dusted
//     阶段（0–3）随进度推进并广播方块更新；
//   - 连续刷拭 10 tick（约 0.5 秒）完成后方块变为 definition.turns_into
//     （sand / gravel），并按方块实体里的 LootTable 弹出战利品；
//   - 每次完成消耗刷子 1 点耐久（创造模式不消耗，不灭附魔按既有规则豁免）；
//   - 松开使用键、切换物品、与副手交换、死亡或离开交互距离时取消，
//     dusted 阶段复位为 0。
//
// 未验证项（没有可对照的服务端源码）：
//   - 原版由 BrushableBlockEntity 累计 10 次 brush tick，超过 40 tick 没有
//     继续时清零；这里按“连续使用 10 tick”计时，不实现 40 tick 断连窗口。
//   - 刷拭音效只播放开始与完成两次（原版每 10 tick 循环播放）。
//   - 只支持主手刷拭：方块交互入口只处理主手（use.Hand == 0），与原版
//     支持副手刷拭不同。
//   - 方块实体缺失或 LootTable 为空时不产出物品（与原版一致：战利品表由
//     世界生成写入方块实体；gmcs 的结构生成尚未写入该字段）。

const (
	// brushItemName 是刷子物品名。
	brushItemName = "minecraft:brush"
	// brushDurationTicks 是完成一次刷拭需要的连续使用 tick（原版
	// BrushableBlockEntity 需要累计 10 次 brush tick）。
	brushDurationTicks = 10
	// brushDustedStages 是 dusted 属性的取值个数（0–3）。
	brushDustedStages = 4
	// brushTickDuration 是一个原版 tick 的时长。服务器 tick 间隔可配置，
	// 这里与进食的固定 1.6 秒一致，按原版 20 TPS 计时。
	brushTickDuration = 50 * time.Millisecond
)

// brushableBlock 描述一种可刷方块：刷完后的方块与两个音效
// （1.21.11 reports/blocks.json 的 definition.turns_into / brush_sound /
// brush_completed_sound）。
type brushableBlock struct {
	turnsInto      string
	brushSound     string
	completedSound string
}

// brushableBlocks 是可刷方块表（1.21.11 只有这两种）。
var brushableBlocks = map[string]brushableBlock{
	"minecraft:suspicious_sand": {
		turnsInto:      "minecraft:sand",
		brushSound:     "minecraft:item.brush.brushing.sand",
		completedSound: "minecraft:item.brush.brushing.sand",
	},
	"minecraft:suspicious_gravel": {
		turnsInto:      "minecraft:gravel",
		brushSound:     "minecraft:item.brush.brushing.gravel",
		completedSound: "minecraft:item.brush.brushing.gravel",
	},
}

type r1708BrushableInfo struct {
	name             string
	baseState        uint16
	turnsIntoState   uint16
	hasTurnsInto     bool
	brushSound       string
	brushSoundID     int32
	hasBrushSound    bool
	completedSound   string
	completedSoundID int32
	hasCompletedSnd  bool
	ok               bool
}

type r1708BrushTable struct {
	brushItemID  int32
	hasBrushItem bool
	sand         r1708BrushableInfo
	gravel       r1708BrushableInfo
	ok           bool
}

var r1708BrushData = sync.OnceValue(func() r1708BrushTable {
	var t r1708BrushTable
	if id, err := registry.ItemID(brushItemName); err == nil {
		t.brushItemID, t.hasBrushItem = id, true
	}
	initEntry := func(name string) r1708BrushableInfo {
		cfg, ok := brushableBlocks[name]
		if !ok {
			return r1708BrushableInfo{}
		}
		base, ok := registry.BlockStateIDs[name]
		if !ok {
			return r1708BrushableInfo{}
		}
		info := r1708BrushableInfo{
			name:           name,
			baseState:      base,
			brushSound:     cfg.brushSound,
			completedSound: cfg.completedSound,
			ok:             true,
		}
		if turns, ok := registry.BlockStateIDs[cfg.turnsInto]; ok {
			info.turnsIntoState, info.hasTurnsInto = turns, true
		}
		if id, ok := registry.StaticEntryID("minecraft:sound_event", cfg.brushSound); ok {
			info.brushSoundID, info.hasBrushSound = id, true
		}
		if id, ok := registry.StaticEntryID("minecraft:sound_event", cfg.completedSound); ok {
			info.completedSoundID, info.hasCompletedSnd = id, true
		}
		return info
	}
	t.sand = initEntry("minecraft:suspicious_sand")
	t.gravel = initEntry("minecraft:suspicious_gravel")
	t.ok = t.sand.ok || t.gravel.ok
	return t
})

func r1708BrushableByState(state uint16) (r1708BrushableInfo, int, bool) {
	t := r1708BrushData()
	if !t.ok {
		return r1708BrushableInfo{}, 0, false
	}
	if t.sand.ok && state >= t.sand.baseState && int(state-t.sand.baseState) < brushDustedStages {
		return t.sand, int(state - t.sand.baseState), true
	}
	if t.gravel.ok && state >= t.gravel.baseState && int(state-t.gravel.baseState) < brushDustedStages {
		return t.gravel, int(state - t.gravel.baseState), true
	}
	return r1708BrushableInfo{}, 0, false
}

func r1708BrushableByName(name string) (r1708BrushableInfo, bool) {
	t := r1708BrushData()
	switch name {
	case "minecraft:suspicious_sand":
		return t.sand, t.sand.ok
	case "minecraft:suspicious_gravel":
		return t.gravel, t.gravel.ok
	default:
		return r1708BrushableInfo{}, false
	}
}

// brushDustedState 返回 dusted 阶段（0–3）对应的方块状态。
//
// blocks.json 里两者都只有一个 dusted 属性，状态按 0→3 连续编号，默认状态
// 就是 dusted=0，因此状态 ID = 默认状态 + dusted。结果会校验仍属于同一方块，
// 避免注册表版本变化时越界到相邻方块的状态。
func brushDustedState(blockName string, dusted int) (uint16, bool) {
	if dusted < 0 || dusted >= brushDustedStages {
		return 0, false
	}
	if info, ok := r1708BrushableByName(blockName); ok {
		state := info.baseState + uint16(dusted)
		return state, true
	}
	base, ok := registry.BlockStateIDs[blockName]
	if !ok {
		return 0, false
	}
	state := base + uint16(dusted)
	if name, ok := registry.BlockNameByState(state); !ok || name != blockName {
		return 0, false
	}
	return state, true
}

// brushDustedOf 返回可刷方块状态的 dusted 阶段；非可刷方块返回 false。
func brushDustedOf(state uint16) (int, bool) {
	_, dusted, ok := r1708BrushableByState(state)
	return dusted, ok
}

// brushDustedStage 把已经过的 tick 数换算为 dusted 阶段（0–3）。
// 10 tick 的进度均分到 4 个阶段：2 tick → 0，3 tick → 1，5 tick → 2，
// 8 tick → 3。
func brushDustedStage(elapsedTicks int) int {
	if elapsedTicks <= 0 {
		return 0
	}
	stage := elapsedTicks * brushDustedStages / brushDurationTicks
	if stage >= brushDustedStages {
		stage = brushDustedStages - 1
	}
	return stage
}

// beginBrushing 开始刷拭 pos 处的方块；slot/itemID 用于校验手持物品未变。
func (s *session) beginBrushing(dim world.Dimension, pos [3]int, slot int, itemID int32) {
	s.beginBrushingAt(dim, pos, slot, itemID, time.Now())
}

// beginBrushingAt 以指定开始时刻开始刷拭（测试可绕过 10 tick 等待）。
func (s *session) beginBrushingAt(dim world.Dimension, pos [3]int, slot int, itemID int32, start time.Time) {
	s.useMu.Lock()
	s.brushing = true
	s.brushDim = dim
	s.brushPos = pos
	s.brushSlot = slot
	s.brushItemID = itemID
	s.brushStart = start
	s.brushDusted = 0
	s.useMu.Unlock()
}

// isBrushing 返回是否正在进行刷拭（并发安全）。
func (s *session) isBrushing() bool {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.brushing
}

// brushingState 返回进行中的刷拭状态：目标维度/方块、槽位、物品开始时刻与
// 已写入的 dusted 阶段；没有进行中的刷拭时 active 为 false。
func (s *session) brushingState() (dim world.Dimension, pos [3]int, slot int, itemID int32, start time.Time, dusted int, active bool) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.brushDim, s.brushPos, s.brushSlot, s.brushItemID, s.brushStart, s.brushDusted, s.brushing
}

// brushingSlotItem 返回刷拭中的手持槽位与物品 ID（用于不重置进度地识别
// “仍在用同一把刷子”）。
func (s *session) brushingSlotItem() (slot int, itemID int32, active bool) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.brushSlot, s.brushItemID, s.brushing
}

// brushingAt 报告会话是否正在刷拭指定维度/方块上的同一把刷子。
func (s *session) brushingAt(dim world.Dimension, pos [3]int, slot int, itemID int32) bool {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.brushing && s.brushDim == dim && s.brushPos == pos &&
		s.brushSlot == slot && s.brushItemID == itemID
}

// tryStartBrushing 处理“手持刷子右键可刷方块”。返回 true 表示交互已被处理
// （抑制随后的方块放置）。
func (s *Server) tryStartBrushing(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	target, dusted, brushable := r1708BrushableByState(current)
	if !brushable {
		return false
	}
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	if held.IsEmpty() {
		return false
	}
	t := r1708BrushData()
	if !t.hasBrushItem || held.ItemID != t.brushItemID {
		return false
	}
	pos := [3]int{use.X, use.Y, use.Z}
	if player.brushingAt(dim, pos, slot, held.ItemID) {
		return true // 已在该方块上刷拭：保持进度，不重开计时
	}
	player.beginBrushing(dim, pos, slot, held.ItemID)
	// 上次中断遗留的 dusted 阶段复位（原版进度不跨使用保留）。
	if dusted != 0 {
		s.setBrushDusted(dim, pos, 0)
	}
	if target.hasBrushSound {
		s.r1708PlayBrushSoundID(dim, pos, target.brushSoundID)
	} else {
		s.playBrushSound(dim, pos, target.brushSound)
	}
	return true
}

// setBrushDusted 把方块 dusted 阶段设为 stage 并广播方块更新。
// 方块已不是可刷方块（被替换/区块未加载）时什么都不做。
func (s *Server) setBrushDusted(dim world.Dimension, pos [3]int, stage int) {
	if stage < 0 || stage >= brushDustedStages {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	target, _, brushable := r1708BrushableByState(current)
	if !brushable {
		return
	}
	next := target.baseState + uint16(stage)
	if next == current {
		return
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
}

// updateBrushing 由读循环在每个数据包后调用：推进 dusted 阶段并在到时结算。
// 客户端每 tick 发送 Client Tick End，因此实际接近逐 tick 推进。
func (s *session) updateBrushing() {
	s.updateBrushingAt(time.Now())
}

// updateBrushingAt 以指定时刻推进刷拭进度（测试可显式传入时刻）。
func (s *session) updateBrushingAt(now time.Time) {
	if s.server == nil {
		return
	}
	s.useMu.Lock()
	if !s.brushing {
		s.useMu.Unlock()
		return
	}
	elapsedTicks := int(now.Sub(s.brushStart) / brushTickDuration)
	if elapsedTicks < 0 {
		elapsedTicks = 0
	}
	dim, pos, slot, itemID := s.brushDim, s.brushPos, s.brushSlot, s.brushItemID
	stage := brushDustedStage(elapsedTicks)
	stageChanged := stage > s.brushDusted
	if stageChanged {
		s.brushDusted = stage
	}
	complete := elapsedTicks >= brushDurationTicks
	s.useMu.Unlock()
	if complete {
		s.server.completeBrushing(s, dim, pos, slot, itemID)
		return
	}
	if stageChanged {
		s.server.setBrushDusted(dim, pos, stage)
	}
}

// cancelBrushing 取消进行中的刷拭：把方块的 dusted 阶段复位为 0 并清除会话
// 状态。松开使用键、切换物品、与副手交换与死亡路径都会走到这里。
func (s *Server) cancelBrushing(player *session) {
	player.useMu.Lock()
	active := player.brushing
	dim, pos, dusted := player.brushDim, player.brushPos, player.brushDusted
	player.brushing = false
	player.brushDusted = 0
	player.useMu.Unlock()
	if !active || dusted == 0 {
		return
	}
	s.setBrushDusted(dim, pos, 0)
}

// completeBrushing 结算一次完成的刷拭：按方块实体的战利品表弹出物品、把方块
// 变为 turns_into、清除方块实体并消耗刷子耐久。
func (s *Server) completeBrushing(player *session, dim world.Dimension, pos [3]int, slot int, itemID int32) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	player.useMu.Lock()
	if !player.brushing || player.brushDim != dim || player.brushPos != pos || player.brushSlot != slot || player.brushItemID != itemID {
		player.useMu.Unlock()
		return
	}
	player.brushing = false
	player.brushDusted = 0
	player.useMu.Unlock()
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	// 以下任一校验失败都视为刷拭被中断：复位已广播的 dusted 阶段。
	abort := func() { s.setBrushDusted(dim, pos, 0) }
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	target, _, brushable := r1708BrushableByState(current)
	if !brushable {
		abort()
		return
	}
	held := player.inventory.Get(slot)
	if held.IsEmpty() || held.ItemID != itemID {
		abort()
		return
	}
	if !player.withinBlockReach(pos[0], pos[1], pos[2]) {
		abort()
		return
	}
	if !target.hasTurnsInto {
		abort()
		return
	}
	next := target.turnsIntoState
	stacks := s.brushLootStacks(w, pos)
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		abort()
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	if err := w.RemoveBlockEntity(pos[0], pos[1], pos[2]); err != nil {
		slog.Error("清除可刷方块实体失败", "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
	}
	for _, stack := range stacks {
		if stack.IsEmpty() {
			continue
		}
		vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		s.spawnItem(dim, stack, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5,
			vx, 0.2, vz, itemPickupDelayPlayer)
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.damageBrush(player, slot)
	}
	if target.hasCompletedSnd {
		s.r1708PlayBrushSoundID(dim, pos, target.completedSoundID)
	} else {
		s.playBrushSound(dim, pos, target.completedSound)
	}
}

// brushLootStacks 抽取可刷方块实体携带的战利品表（原版 BrushableBlockEntity
// 的 LootTable）。没有方块实体或没有 LootTable 时不产出物品。
func (s *Server) brushLootStacks(w *world.World, pos [3]int) []item.Stack {
	if w == nil {
		return nil
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil || entity.LootTable == "" {
		return nil
	}
	s.ensureLootTablesLoaded()
	table, ok := s.lootTableByID(entity.LootTable)
	if !ok {
		return nil
	}
	return rollLootTable(s, table, lootRollContext{})
}

// damageBrush 对刷子施加 1 点耐久损耗并同步槽位。耐久耗尽时清空槽位并广播
// 物品损坏动画（Entity Event 0，与原版 hurtAndBreak 的可见效果一致）。
func (s *Server) damageBrush(player *session, slot int) {
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return
	}
	t := r1708BrushData()
	if !t.hasBrushItem || stack.ItemID != t.brushItemID {
		return
	}
	if unbreakingSavesDurability(s, stack, false) {
		return
	}
	updated, maxDamage, ok := player.inventory.Damage(slot, 1)
	if !ok {
		return
	}
	if updated.Damage >= maxDamage {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
		x, _, z, _, _ := player.playerPosition()
		s.writeToNearbyPlayers(protocol.EncodeEntityEvent(player.entityID, 0), player.dimensionID(), x, z, nil)
		return
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
}

func (s *Server) r1708PlayBrushSoundID(dim world.Dimension, pos [3]int, soundID int32) {
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, 1, 1, 0)
	s.writeToNearbyPlayers(packet, dim, float64(pos[0]), float64(pos[2]), nil)
}

// playBrushSound 在方块位置播放一次刷拭音效（原版 SoundSource.BLOCKS）。
func (s *Server) playBrushSound(dim world.Dimension, pos [3]int, sound string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound)
	if !ok {
		return
	}
	s.r1708PlayBrushSoundID(dim, pos, soundID)
}

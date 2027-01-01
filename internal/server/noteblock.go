//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	noteBlockName = "minecraft:note_block"
	// noteBlockTicks 是供电沿到播放的延迟（原版 NoteBlock.neighborChanged 在
	// 上电沿 level.scheduleTick(pos, this, 1)）。
	noteBlockTicks = 1
)

func isNoteBlockState(state uint16) bool {
	name, _, ok := registry.StateProps(state)
	return ok && name == noteBlockName
}

// noteBlockInstrument 返回方块状态对应的 NoteBlockInstrument；未知方块回退
// harp。表由 1.21.11 官方 BlockState.instrument() 导出。
func (s *Server) noteBlockInstrument(state uint16) string {
	name, ok := s.blockNameOf(state)
	if !ok {
		return "harp"
	}
	if instrument, ok := noteBlockInstruments[name]; ok {
		return instrument
	}
	return "harp"
}

var noteBlockInstrumentIDs = map[string]uint8{
	"harp": 0, "basedrum": 1, "snare": 2, "hat": 3, "bass": 4, "flute": 5,
	"bell": 6, "guitar": 7, "chime": 8, "xylophone": 9, "iron_xylophone": 10,
	"cow_bell": 11, "didgeridoo": 12, "bit": 13, "banjo": 14, "pling": 15,
	"zombie": 16, "skeleton": 17, "creeper": 18, "dragon": 19,
	"wither_skeleton": 20, "piglin": 21, "custom_head": 22,
}

func noteBlockInstrumentID(state uint16) uint8 {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0
	}
	instrument, ok := noteBlockInstruments[name]
	if !ok {
		return 0
	}
	if id, ok := noteBlockInstrumentIDs[instrument]; ok {
		return id
	}
	return 0
}

func nonTunableInstrument(instrument string) bool {
	switch instrument {
	case "zombie", "skeleton", "creeper", "dragon", "wither_skeleton", "piglin", "custom_head":
		return true
	}
	return false
}

// noteBlockPlacementState 复刻 NoteBlock.getStateForPlacement：优先使用
// 下方方块乐器；下方为 harp 时使用上方方块乐器，头部/不可调音乐器回退 harp。
func (s *Server) noteBlockPlacementState(w *world.World, x, y, z int) (uint16, bool) {
	if s == nil || w == nil {
		return 0, false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0, false
	}
	if _, ok := world.SectionIndex(y - 1); ok {
		below := s.noteBlockInstrument(w.BlockAtNoLoad(x, y-1, z))
		if below != "harp" {
			return registry.BlockStateWithProps(noteBlockName, map[string]string{
				"instrument": below, "note": "0", "powered": "false",
			})
		}
	}
	if _, ok := world.SectionIndex(y + 1); ok {
		above := s.noteBlockInstrument(w.BlockAtNoLoad(x, y+1, z))
		if above != "harp" && !nonTunableInstrument(above) {
			return registry.BlockStateWithProps(noteBlockName, map[string]string{
				"instrument": above, "note": "0", "powered": "false",
			})
		}
	}
	return registry.BlockStateWithProps(noteBlockName, map[string]string{
		"instrument": "harp", "note": "0", "powered": "false",
	})
}

// tryUseNoteBlock 处理音符盒右键：note 0..24 循环，使用方块当前
// instrument 播放 block.note_block.<instrument>，音高 2^((note-12)/12)。
func (s *Server) tryUseNoteBlock(w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok {
		return false
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != noteBlockName {
		return false
	}
	note, err := strconv.Atoi(props["note"])
	if err != nil || note < 0 || note > 24 {
		note = 0
	}
	note = (note + 1) % 25
	nextProps := make(map[string]string, len(props))
	for key, value := range props {
		nextProps[key] = value
	}
	nextProps["note"] = strconv.Itoa(note)
	next, ok := registry.BlockStateWithProps(noteBlockName, nextProps)
	if !ok {
		return false
	}
	if !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.playNoteBlockSound(dim, use.X, use.Y, use.Z, props, note)
	return true
}

// playNoteBlockSound 播放音符盒音色；note 为 0–24。
func (s *Server) playNoteBlockSound(dim world.Dimension, x, y, z int, props map[string]string, note int) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	if note < 0 {
		note = 0
	} else if note > 24 {
		note = 24
	}
	instrument := props["instrument"]
	if instrument == "" || len(instrument) > 32 {
		instrument = "harp"
	}
	sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block."+instrument)
	if !ok {
		sound, ok = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block.harp")
	}
	if !ok {
		return
	}
	pitch := float32(math.Pow(2, float64(note-12)/12.0))
	packet := protocol.EncodeSoundEffect(sound, protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, pitch, 0)
	s.writeToNearbyPlayers(packet, dim, float64(x)+0.5, float64(z)+0.5, nil)
}

// refreshNoteBlock 实现 NoteBlock.neighborChanged：powered 跟随邻里信号，
// 上电沿（无→有）安排 noteBlockTicks 后的计划刻播放；断电沿只复位 powered，
// 不播放也不撤销已到点的计划刻（到点由 tickNoteBlock 检查 powered）。
// 同一位置已有计划刻时 scheduleRedstoneTick 忽略新调度，因此同一 tick 内的
// 重复邻居更新只会播放一次。
func (s *Server) refreshNoteBlock(w *world.World, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != noteBlockName {
		return
	}
	powered := props["powered"] == "true"
	signal := s.bestNeighborSignal(w, pos) > 0
	if signal == powered {
		return
	}
	next := cloneProps(props)
	next["powered"] = boolString(signal)
	nextState, ok := registry.BlockStateWithProps(noteBlockName, next)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], nextState) {
		return
	}
	s.broadcastBlockUpdate(w.Dimension(), pos[0], pos[1], pos[2], int32(nextState))
	if signal {
		s.scheduleRedstoneTick(w.Dimension(), pos, noteBlockTicks)
	}
}

// tickNoteBlock 实现 NoteBlock.tick：计划刻到点时若仍通电则按当前 note/
// instrument 播放一次（断电后到点不播放）。
func (s *Server) tickNoteBlock(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != noteBlockName || props["powered"] != "true" {
		return
	}
	note, err := strconv.Atoi(props["note"])
	if err != nil || note < 0 || note > 24 {
		note = 0
	}
	s.playNoteBlockSound(dim, pos[0], pos[1], pos[2], props, note)
}

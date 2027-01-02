//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"
	"sync"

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

type r1807NoteBlockStateEntry struct {
	nextNoteState    uint16
	togglePowerState uint16
	instrumentID     uint8
	note             uint8
	powered          bool
	hasNextNote      bool
	hasTogglePower   bool
	valid            bool
}

type r1807NoteBlockTableData struct {
	minState          uint16
	maxState          uint16
	states            []r1807NoteBlockStateEntry
	ok                bool
	blockInstrumentID []uint8
	instrumentNames   [23]string
	instrumentSoundID [23]int32
	instrumentSoundOK [23]bool
	placementState    [23]uint16
	placementOK       [23]bool
	pitches           [25]float32
	nonTunable        [23]bool
}

var r1807NoteBlockTable = sync.OnceValue(func() *r1807NoteBlockTableData {
	data := &r1807NoteBlockTableData{}
	for name, id := range noteBlockInstrumentIDs {
		if int(id) < len(data.instrumentNames) {
			data.instrumentNames[id] = name
			data.nonTunable[id] = nonTunableInstrument(name)
		}
	}
	harpSound, harpOK := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block.harp")
	for id, name := range data.instrumentNames {
		if name == "" {
			continue
		}
		if sid, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block."+name); ok {
			data.instrumentSoundID[id] = sid
			data.instrumentSoundOK[id] = true
		} else if harpOK {
			data.instrumentSoundID[id] = harpSound
			data.instrumentSoundOK[id] = true
		}
		if st, ok := registry.BlockStateWithProps(noteBlockName, map[string]string{
			"instrument": name, "note": "0", "powered": "false",
		}); ok {
			data.placementState[id] = st
			data.placementOK[id] = true
		}
	}
	for n := 0; n <= 24; n++ {
		data.pitches[n] = float32(math.Pow(2, float64(n-12)/12.0))
	}

	maxState := uint16(0)
	for _, base := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End > maxState {
			maxState = r.End
		}
	}
	blockInst := make([]uint8, int(maxState)+1)
	for name, base := range registry.BlockStateIDs {
		instName, ok := noteBlockInstruments[name]
		if !ok {
			continue
		}
		instID, ok := noteBlockInstrumentIDs[instName]
		if !ok || instID == 0 {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(base); ok {
			for st := int(r.Start); st <= int(r.End) && st < len(blockInst); st++ {
				blockInst[st] = instID
			}
		}
	}
	data.blockInstrumentID = blockInst

	if def, ok := registry.BlockStateIDs[noteBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.Name == noteBlockName {
			data.minState = r.Start
			data.maxState = r.End
			entries := make([]r1807NoteBlockStateEntry, int(r.End-r.Start)+1)
			for st := r.Start; st <= r.End; st++ {
				_, props, ok := registry.StateProps(st)
				if !ok {
					continue
				}
				instName := props["instrument"]
				instID := noteBlockInstrumentIDs[instName]
				note := uint8(0)
				if parsed, err := strconv.ParseUint(props["note"], 10, 8); err == nil && parsed <= 24 {
					note = uint8(parsed)
				}
				powered := props["powered"] == "true"
				entry := r1807NoteBlockStateEntry{
					instrumentID: instID,
					note:         note,
					powered:      powered,
					valid:        true,
				}
				nextNote := (int(note) + 1) % 25
				if nextSt, ok := registry.BlockStateWithProps(noteBlockName, map[string]string{
					"instrument": instName, "note": strconv.Itoa(nextNote), "powered": boolString(powered),
				}); ok {
					entry.nextNoteState = nextSt
					entry.hasNextNote = true
				}
				if togSt, ok := registry.BlockStateWithProps(noteBlockName, map[string]string{
					"instrument": instName, "note": strconv.Itoa(int(note)), "powered": boolString(!powered),
				}); ok {
					entry.togglePowerState = togSt
					entry.hasTogglePower = true
				}
				entries[st-r.Start] = entry
			}
			data.states = entries
			data.ok = true
		}
	}
	return data
})

func r1807LookupNoteBlock(t *r1807NoteBlockTableData, state uint16) (r1807NoteBlockStateEntry, bool) {
	if !t.ok || state < t.minState || state > t.maxState {
		return r1807NoteBlockStateEntry{}, false
	}
	entry := t.states[state-t.minState]
	return entry, entry.valid
}

func isNoteBlockState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1807NoteBlockTable()
	return t.ok && state >= t.minState && state <= t.maxState && t.states[state-t.minState].valid
}

// noteBlockInstrument 返回方块状态对应的 NoteBlockInstrument；未知方块回退
// harp。表由 1.21.11 官方 BlockState.instrument() 导出。
func (s *Server) noteBlockInstrument(state uint16) string {
	id := noteBlockInstrumentID(state)
	name := r1807NoteBlockTable().instrumentNames[id]
	if name == "" {
		return "harp"
	}
	return name
}

var noteBlockInstrumentIDs = map[string]uint8{
	"harp": 0, "basedrum": 1, "snare": 2, "hat": 3, "bass": 4, "flute": 5,
	"bell": 6, "guitar": 7, "chime": 8, "xylophone": 9, "iron_xylophone": 10,
	"cow_bell": 11, "didgeridoo": 12, "bit": 13, "banjo": 14, "pling": 15,
	"zombie": 16, "skeleton": 17, "creeper": 18, "dragon": 19,
	"wither_skeleton": 20, "piglin": 21, "custom_head": 22,
}

func noteBlockInstrumentID(state uint16) uint8 {
	if state == world.AirBlock {
		return 0
	}
	inst := r1807NoteBlockTable().blockInstrumentID
	if int(state) >= len(inst) {
		return 0
	}
	return inst[state]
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
	t := r1807NoteBlockTable()
	if _, ok := world.SectionIndex(y - 1); ok {
		below := w.BlockAtNoLoad(x, y-1, z)
		if below != world.AirBlock && int(below) < len(t.blockInstrumentID) {
			id := t.blockInstrumentID[below]
			if id != 0 {
				return t.placementState[id], t.placementOK[id]
			}
		}
	}
	if _, ok := world.SectionIndex(y + 1); ok {
		above := w.BlockAtNoLoad(x, y+1, z)
		if above != world.AirBlock && int(above) < len(t.blockInstrumentID) {
			id := t.blockInstrumentID[above]
			if id != 0 && !t.nonTunable[id] {
				return t.placementState[id], t.placementOK[id]
			}
		}
	}
	return t.placementState[0], t.placementOK[0]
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
	t := r1807NoteBlockTable()
	entry, ok := r1807LookupNoteBlock(t, state)
	if !ok || !entry.hasNextNote {
		return false
	}
	if !w.SetBlock(use.X, use.Y, use.Z, entry.nextNoteState) {
		return false
	}
	nextNote := (int(entry.note) + 1) % 25
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(entry.nextNoteState))
	s.r1807PlayNoteBlockSound(t, dim, use.X, use.Y, use.Z, entry.instrumentID, nextNote)
	return true
}

func (s *Server) r1807PlayNoteBlockSound(t *r1807NoteBlockTableData, dim world.Dimension, x, y, z int, instrumentID uint8, note int) {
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
	if int(instrumentID) >= len(t.instrumentSoundOK) || !t.instrumentSoundOK[instrumentID] {
		instrumentID = 0
		if !t.instrumentSoundOK[0] {
			return
		}
	}
	packet := protocol.EncodeSoundEffect(t.instrumentSoundID[instrumentID], protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, t.pitches[note], 0)
	s.writeToNearbyPlayers(packet, dim, float64(x)+0.5, float64(z)+0.5, nil)
}

// playNoteBlockSound 播放音符盒音色；note 为 0–24。
func (s *Server) playNoteBlockSound(dim world.Dimension, x, y, z int, props map[string]string, note int) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	t := r1807NoteBlockTable()
	instrument := props["instrument"]
	instID := noteBlockInstrumentIDs[instrument]
	if instrument == "" || len(instrument) > 32 {
		instID = 0
	}
	s.r1807PlayNoteBlockSound(t, dim, x, y, z, instID, note)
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
	t := r1807NoteBlockTable()
	entry, ok := r1807LookupNoteBlock(t, state)
	if !ok {
		return
	}
	signal := s.bestNeighborSignal(w, pos) > 0
	if signal == entry.powered {
		return
	}
	if !entry.hasTogglePower || !w.SetBlock(pos[0], pos[1], pos[2], entry.togglePowerState) {
		return
	}
	s.broadcastBlockUpdate(w.Dimension(), pos[0], pos[1], pos[2], int32(entry.togglePowerState))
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
	t := r1807NoteBlockTable()
	entry, ok := r1807LookupNoteBlock(t, state)
	if !ok || !entry.powered {
		return
	}
	s.r1807PlayNoteBlockSound(t, dim, pos[0], pos[1], pos[2], entry.instrumentID, int(entry.note))
}

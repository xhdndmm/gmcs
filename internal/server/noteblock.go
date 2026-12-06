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

const noteBlockName = "minecraft:note_block"

// tryUseNoteBlock 处理音符盒右键：note 0..24 循环，使用方块当前
// instrument 播放 block.note_block.<instrument>，音高 2^((note-12)/12)。
func (s *Server) tryUseNoteBlock(w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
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
	instrument := props["instrument"]
	if instrument == "" {
		instrument = "harp"
	}
	sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block."+instrument)
	if !ok {
		sound, ok = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.note_block.harp")
	}
	if ok {
		pitch := float32(math.Pow(2, float64(note-12)/12.0))
		packet := protocol.EncodeSoundEffect(sound, protocol.SoundCategoryBlock,
			float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, pitch, 0)
		s.writeToNearbyPlayers(packet, dim, float64(use.X)+0.5, float64(use.Z)+0.5, nil)
	}
	return true
}

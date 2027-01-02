//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const respawnAnchorName = "minecraft:respawn_anchor"

type respawnAnchorStateTable struct {
	states [5]uint16
}

var respawnAnchorTableCache = sync.OnceValue(func() respawnAnchorStateTable {
	var t respawnAnchorStateTable
	for charges := 0; charges <= 4; charges++ {
		state, ok := registry.BlockStateWithProps(respawnAnchorName, map[string]string{
			"charges": string(rune('0' + charges)),
		})
		if ok {
			t.states[charges] = state
		}
	}
	return t
})

func respawnAnchorTable() respawnAnchorStateTable {
	return respawnAnchorTableCache()
}

type r1908RespawnAnchorMeta struct {
	states         [5]uint16
	valid          [5]bool
	glowstoneID    int32
	hasGlowstone   bool
	chargeSound    int32
	hasChargeSound bool
	setSpawnSound  int32
	hasSetSpawn    bool
}

var r1908RespawnAnchorMetaCache = sync.OnceValue(func() r1908RespawnAnchorMeta {
	var m r1908RespawnAnchorMeta
	t := respawnAnchorTable()
	m.states = t.states
	for charges := 0; charges <= 4; charges++ {
		_, ok := registry.BlockStateWithProps(respawnAnchorName, map[string]string{
			"charges": string(rune('0' + charges)),
		})
		m.valid[charges] = ok
	}
	if id, err := registry.ItemID("minecraft:glowstone"); err == nil {
		m.glowstoneID = id
		m.hasGlowstone = true
	}
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.respawn_anchor.charge"); ok {
		m.chargeSound = id
		m.hasChargeSound = true
	}
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.respawn_anchor.set_spawn"); ok {
		m.setSpawnSound = id
		m.hasSetSpawn = true
	}
	return m
})

func r1308RespawnAnchorCharges(t respawnAnchorStateTable, state uint16) (int, bool) {
	for charges, candidate := range t.states {
		if candidate == state {
			return charges, true
		}
	}
	return 0, false
}

// tryUseRespawnAnchor 实现 RespawnAnchorBlock.useItemOn/useWithoutItem 的核心：
// 荧石充能 0→4；下界中消耗 1 点充能设置重生点；其他维度有充能时爆炸。
func (s *Server) tryUseRespawnAnchor(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if w.Dimension() != dim {
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok {
		return false
	}
	if !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
		return false
	}
	meta := r1908RespawnAnchorMetaCache()
	charges := -1
	for c := 0; c <= 4; c++ {
		if meta.valid[c] && meta.states[c] == state {
			charges = c
			break
		}
	}
	if charges < 0 {
		return false
	}
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	if charges < 4 && meta.hasGlowstone && held.ItemID == meta.glowstoneID && held.Count > 0 {
		creative := player.gameModeID() == uint8(config.GameModeCreative)
		if !meta.valid[charges+1] || !w.ChunkLoaded(use.X, use.Z) {
			return false
		}
		next := meta.states[charges+1]
		if !creative {
			after, ok := player.inventory.ConsumeMatching(slot, meta.glowstoneID, 1)
			if !ok {
				return false
			}
			if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
				refund := held
				refund.Count = 1
				if !player.inventory.SetIfEmpty(slot, refund) {
					player.inventory.Add(refund)
				}
				return false
			}
			var slotBuf [64]byte
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), after.AppendSlot(slotBuf[:0])))
		} else if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
		if meta.hasChargeSound {
			s.playSoundAt(dim, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, meta.chargeSound)
		}
		return true
	}
	if charges <= 0 {
		return true
	}
	if !s.envRespawnAnchorWorks(dim) {
		ex, ey, ez := float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5
		if !finitePosition(ex, ey, ez) {
			return false
		}
		// 原版 1.21.11 按 minecraft:gameplay/respawn_anchor_works 判定是否爆炸；重生锚自身
		// 爆炸抗性很高（在 explosionResistantBlocks 中），不先移除会残留。
		if !w.SetBlockLoaded(use.X, use.Y, use.Z, world.AirBlock) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(world.AirBlock))
		s.explode(dim, ex, ey, ez, 5, 5, "Respawn Anchor", false)
		return true
	}
	if !meta.valid[charges-1] {
		return false
	}
	next := meta.states[charges-1]
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	point := bedSpawnPoint{Dim: dim, X: float64(use.X) + 0.5, Y: float64(use.Y) + 1, Z: float64(use.Z) + 0.5, Anchor: true}
	player.setAnchorSpawn(point)
	// F45：消耗最后一点充能时广播耗尽音效（原版 deplete）。
	if charges == 1 {
		s.playRespawnAnchorDepleteSoundF45(dim, [3]int{use.X, use.Y, use.Z})
	}
	player.tryWrite(protocol.EncodeSystemChat("已设置重生点。"))
	if meta.hasSetSpawn {
		s.playSoundAt(dim, float64(use.X)+0.5, float64(use.Y)+1, float64(use.Z)+0.5, meta.setSpawnSound)
	}
	return true
}

// setAnchorSpawn 记录下界重生锚点；与床共用重生点存储，但允许下界维度。
func (s *session) setAnchorSpawn(point bedSpawnPoint) {
	if s == nil || point.Dim != world.DimensionNether || !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return
	}
	s.stateMu.Lock()
	s.bedSpawn = &point
	s.stateMu.Unlock()
}

// playSoundAt 播放一个无实体来源的方块音效。
func (s *Server) playSoundAt(dim world.Dimension, x, y, z float64, sound int32) {
	if s == nil || !finitePosition(x, y, z) {
		return
	}
	packet := protocol.EncodeSoundEffect(sound, protocol.SoundCategoryBlock, x, y, z, 1, 1, 0)
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

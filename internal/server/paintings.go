//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// paintingEntity 是服务器端的画实体。画是固定装饰实体，不参与 AI。
type paintingEntity struct {
	ID        int32
	UUID      [16]byte
	Dim       world.Dimension
	X, Y, Z   float64
	Direction byte
	Variant   int32
}

func (s *Server) paintingPackets(p *paintingEntity) [][]byte {
	if p == nil || s.paintingTypeID == 0 {
		return nil
	}
	return [][]byte{
		protocol.EncodeAddEntity(p.ID, p.UUID, s.paintingTypeID, p.X, p.Y, p.Z, 0, 0, 0, 0, 0),
		protocol.EncodeEntityMetadataDirection(p.ID, protocol.EntityMetadataHangingDirectionIndex, int32(p.Direction)),
		protocol.EncodeEntityMetadataPaintingVariant(p.ID, protocol.EntityMetadataPaintingVariantIndex, p.Variant),
	}
}

// paintingVariantSizes 是 1.21.11 官方 painting_variant 的宽高。
var paintingVariantSizes = map[string][2]int{
	"alban": {1, 1}, "aztec": {1, 1}, "aztec2": {1, 1},
	"backyard": {3, 4}, "baroque": {2, 2}, "bomb": {1, 1},
	"bouquet": {3, 3}, "burning_skull": {4, 4}, "bust": {2, 2},
	"cavebird": {3, 3}, "changing": {4, 2}, "cotan": {3, 3},
	"courbet": {2, 1}, "creebet": {2, 1}, "dennis": {3, 3},
	"donkey_kong": {4, 3}, "earth": {2, 2}, "endboss": {3, 3},
	"fern": {3, 3}, "fighters": {4, 2}, "finding": {4, 2},
	"fire": {2, 2}, "graham": {1, 2}, "humble": {2, 2},
	"kebab": {1, 1}, "lowmist": {4, 2}, "match": {2, 2},
	"meditative": {1, 1}, "orb": {4, 4}, "owlemons": {3, 3},
	"passage": {4, 2}, "pigscene": {4, 4}, "plant": {1, 1},
	"pointer": {4, 4}, "pond": {3, 4}, "pool": {2, 1},
	"prairie_ride": {1, 2}, "sea": {2, 1}, "skeleton": {4, 3},
	"skull_and_roses": {2, 2}, "stage": {2, 2}, "sunflowers": {3, 3},
	"sunset": {2, 1}, "tides": {3, 3}, "unpacked": {4, 4},
	"void": {2, 2}, "wanderer": {1, 2}, "wasteland": {1, 1},
	"water": {2, 2}, "wind": {2, 2}, "wither": {2, 2},
}

// paintingWallSpace 返回点击面后方墙面可用的正方向宽高。
func paintingWallSpace(w *world.World, x, y, z int, direction byte) (width, height int) {
	if direction < 2 || direction > 5 {
		return 0, 0
	}
	normal := blockFaceOffsets[direction]
	backX, backY, backZ := x-normal[0], y-normal[1], z-normal[2]
	width, height = 16, 16
	for d := 0; d < 16; d++ {
		bx, by, bz := x+d, y, z
		if direction == 4 || direction == 5 {
			bx, bz = x, z+d
		}
		if w.BlockAtNoLoad(bx, by, bz) != world.AirBlock ||
			len(registry.BlockStateShape(w.BlockAtNoLoad(bx-normal[0], by-normal[1], bz-normal[2]))) == 0 {
			width = d
			break
		}
	}
	for d := 0; d < 16; d++ {
		if w.BlockAtNoLoad(x, y+d, z) != world.AirBlock ||
			len(registry.BlockStateShape(w.BlockAtNoLoad(backX, backY+d, backZ))) == 0 {
			height = d
			break
		}
	}
	return width, height
}

// choosePaintingVariant 复刻原版“最大可容纳面积，面积相同随机”的选择。
func (s *Server) choosePaintingVariant(w *world.World, x, y, z int, direction byte) (int32, bool) {
	width, height := paintingWallSpace(w, x, y, z, direction)
	if width <= 0 || height <= 0 {
		return 0, false
	}
	bestArea := 0
	candidates := make([]int32, 0, 8)
	names := registry.SyncEntryNames("minecraft:painting_variant")
	for i, fullName := range names {
		name := strings.TrimPrefix(fullName, "minecraft:")
		size, ok := paintingVariantSizes[name]
		if !ok || size[0] > width || size[1] > height {
			continue
		}
		area := size[0] * size[1]
		if area > bestArea {
			bestArea = area
			candidates = candidates[:0]
		}
		if area == bestArea {
			candidates = append(candidates, int32(i))
		}
	}
	if len(candidates) == 0 {
		return 0, false
	}
	return candidates[int(s.nextRandom()%uint64(len(candidates)))], true
}

// tryPlacePainting 处理画物品右键：在点击面的相邻空气方块放置 1×1 画。
func (s *Server) tryPlacePainting(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s.paintingTypeID == 0 || player == nil || player.isDead() || use.Direction < 0 {
		return false
	}
	if len(registry.BlockStateShape(clicked)) == 0 {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok || !s.isAirState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	variant, ok := s.choosePaintingVariant(w, x, y, z, byte(use.Direction))
	if !ok {
		return false
	}
	p := &paintingEntity{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		Direction: byte(use.Direction), Variant: variant,
	}
	packets := s.paintingPackets(p)
	soundX, soundY, soundZ := p.X, p.Y, p.Z
	s.entityMu.Lock()
	if s.paintings == nil {
		s.paintings = make(map[int32]*paintingEntity)
	}
	s.paintings[p.ID] = p
	targets := s.markTrackedNearbyLocked(dim, p.X, p.Z, player, p.ID)
	s.entityMu.Unlock()
	for _, packet := range packets {
		player.tryWrite(packet)
		for _, target := range targets {
			target.tryWrite(packet)
		}
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeItemAt(player, player.selectedHotbarSlot())
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.place"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			soundX, soundY, soundZ, 1, 1, 0), soundX, soundZ, s.playerSnapshot())
	}
	return true
}

// tryAttackPainting 处理攻击画：掉落画物品并删除实体。
func (s *Server) tryAttackPainting(player *session, targetID int32) bool {
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	p := s.paintings[targetID]
	if p == nil || p.Dim != player.dimensionID() ||
		math.Hypot(px-p.X, pz-p.Z) > playerEntityInteractionRange(player) || math.Abs(py-p.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	delete(s.paintings, targetID)
	dim, x, y, z := p.Dim, p.X, p.Y, p.Z
	s.entityMu.Unlock()
	destroy := protocol.EncodeEntityDestroy([]int32{targetID})
	s.broadcastToNearby(dim, destroy, x, z, s.playerSnapshot())
	if s.rules.doEntityDrops.Load() {
		if stack, err := item.FromName("minecraft:painting", 1); err == nil {
			s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.break"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			x, y, z, 1, 1, 0), x, z, s.playerSnapshot())
	}
	return true
}

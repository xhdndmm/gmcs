//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// fallingBlock 是下落实体（沙/砂砾/混凝土粉末等）的服务器简化实现。
type fallingBlock struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	State   uint16
	VelY    float64
	Age     int
}

var fallingBlockNames = map[string]bool{
	"minecraft:sand":                       true,
	"minecraft:red_sand":                   true,
	"minecraft:gravel":                     true,
	"minecraft:white_concrete_powder":      true,
	"minecraft:orange_concrete_powder":     true,
	"minecraft:magenta_concrete_powder":    true,
	"minecraft:light_blue_concrete_powder": true,
	"minecraft:yellow_concrete_powder":     true,
	"minecraft:lime_concrete_powder":       true,
	"minecraft:pink_concrete_powder":       true,
	"minecraft:gray_concrete_powder":       true,
	"minecraft:light_gray_concrete_powder": true,
	"minecraft:cyan_concrete_powder":       true,
	"minecraft:purple_concrete_powder":     true,
	"minecraft:blue_concrete_powder":       true,
	"minecraft:brown_concrete_powder":      true,
	"minecraft:green_concrete_powder":      true,
	"minecraft:red_concrete_powder":        true,
	"minecraft:black_concrete_powder":      true,
	"minecraft:anvil":                      true,
	"minecraft:chipped_anvil":              true,
	"minecraft:damaged_anvil":              true,
	"minecraft:dragon_egg":                 true,
}

// tryStartFallingAt 在方块失去支撑或放置到空中时，把该位置的落方块
// 转成 falling_block 实体。返回 true 表示已消费该方块。
func (s *Server) tryStartFallingAt(w *world.World, dim world.Dimension, x, y, z int) bool {
	state := w.BlockAt(x, y, z)
	name, ok := s.blockNameOf(state)
	if !ok || !fallingBlockNames[name] {
		return false
	}
	if y <= world.WorldMinY || !s.isAirState(w.BlockAt(x, y-1, z)) {
		return false
	}
	if s.fallingTypeID == 0 {
		return false
	}
	if !w.SetBlock(x, y, z, world.AirBlock) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	f := &fallingBlock{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5, State: state,
	}
	snapshot := *f
	s.entityMu.Lock()
	if s.fallingBlocks == nil {
		s.fallingBlocks = make(map[int32]*fallingBlock)
	}
	s.fallingBlocks[f.ID] = f
	s.entityMu.Unlock()
	s.broadcastFallingAdd(snapshot)
	return true
}

func (s *Server) broadcastFallingAdd(f fallingBlock) {
	if s.fallingTypeID == 0 {
		return
	}
	packets := [][]byte{
		protocol.EncodeAddEntity(f.ID, f.UUID, s.fallingTypeID, f.X, f.Y, f.Z, 0, 0, 0, 0, 0),
		protocol.EncodeEntityMetadataBlockState(f.ID, 9, int32(f.State)),
	}
	for _, packet := range packets {
		s.writeToNearbyPlayers(packet, f.Dim, f.X, f.Z, nil)
	}
}

// tickFallingBlocks 推进掉落物理；落地/落水/超时后结算。
func (s *Server) tickFallingBlocks() {
	type fallingMove struct {
		dim    world.Dimension
		packet []byte
		x, z   float64
	}
	type fallingBlockUpdate struct {
		dim     world.Dimension
		x, y, z int
		state   uint16
	}
	type fallingRemoval struct {
		dim  world.Dimension
		id   int32
		x, z float64
	}
	type fallingDrop struct {
		dim     world.Dimension
		state   uint16
		x, y, z float64
	}
	var (
		moves   []fallingMove
		updates []fallingBlockUpdate
		removes []fallingRemoval
		drops   []fallingDrop
	)

	s.entityMu.Lock()
	for id, f := range s.fallingBlocks {
		w := s.worldFor(f.Dim)
		if w == nil {
			continue
		}
		f.Age++
		f.VelY -= 0.04
		if f.VelY < -1.2 {
			f.VelY = -1.2
		}
		newY := f.Y + f.VelY
		bx, bz := int(math.Floor(f.X)), int(math.Floor(f.Z))
		by := int(math.Floor(newY))
		below := w.BlockAt(bx, by-1, bz)
		if by-1 >= world.WorldMinY && !s.isAirState(below) {
			// 落点被占用：优先落地为方块；水/岩浆等流体中直接掉落物品。
			if isWaterState(below) || isLavaState(below) {
				drops = append(drops, fallingDrop{
					dim: f.Dim, state: f.State, x: f.X, y: f.Y, z: f.Z,
				})
			} else if w.SetBlock(bx, by, bz, f.State) {
				updates = append(updates, fallingBlockUpdate{
					dim: f.Dim, x: bx, y: by, z: bz, state: f.State,
				})
			}
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{dim: f.Dim, id: id, x: f.X, z: f.Z})
			continue
		}
		if by <= world.WorldMinY || f.Age > 600 {
			drops = append(drops, fallingDrop{
				dim: f.Dim, state: f.State, x: f.X, y: f.Y, z: f.Z,
			})
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{dim: f.Dim, id: id, x: f.X, z: f.Z})
			continue
		}
		f.Y = newY
		packet := protocol.EncodeEntityPositionSync(f.ID, f.X, f.Y, f.Z, 0, 0, 0, 0, 0, true)
		moves = append(moves, fallingMove{dim: f.Dim, packet: packet, x: f.X, z: f.Z})
	}
	s.entityMu.Unlock()

	for _, update := range updates {
		s.broadcastBlockUpdate(update.dim, update.x, update.y, update.z, int32(update.state))
	}
	for _, drop := range drops {
		s.dropFallingItem(fallingBlock{Dim: drop.dim, State: drop.state, X: drop.x, Y: drop.y, Z: drop.z})
	}
	for _, removal := range removes {
		s.writeToNearbyPlayers(protocol.EncodeRemoveEntities([]int32{removal.id}),
			removal.dim, removal.x, removal.z, nil)
	}
	for _, move := range moves {
		s.writeToNearbyPlayers(move.packet, move.dim, move.x, move.z, nil)
	}
}

func (s *Server) dropFallingItem(f fallingBlock) {
	name, ok := s.blockNameOf(f.State)
	if !ok {
		return
	}
	stack, err := itemFromBlockName(name)
	if err != nil {
		return
	}
	s.spawnItem(f.Dim, stack, f.X, f.Y, f.Z, 0, 0.2, 0, itemPickupDelayMining)
}

func itemFromBlockName(name string) (stack item.Stack, err error) {
	return item.FromName(name, 1)
}

// resolveFallingRegistryID 在启动时解析 falling_block 实体类型。
func (s *Server) resolveFallingRegistryID() {
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:falling_block")
	if !ok {
		return
	}
	s.fallingTypeID = id
}

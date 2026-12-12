//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

// placeMaxChanges 是单次 /place 最多接受的方块写入数，防止异常结构定义
// 在管理命令中产生无界的内存/磁盘写入。
const placeMaxChanges = 1 << 20

type commandPlacementKey struct {
	setting string
	seed    int64
}

var commandPlacements sync.Map // commandPlacementKey -> *vanilla.Placement

// handlePlaceCommand 实现 /place feature 与 /place structure：
//
//	/place feature <feature> [x y z]
//	/place structure <structure> [x y z]
//
// 坐标省略时使用命令来源位置。结构只使用目标方块所在的区块（与原版
// /place structure 一致），起点高度由结构生成器按地形决定。
func (s *Server) handlePlaceCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 2 && len(fields) != 5 {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/place feature|structure <名称> [x y z]"))
		return
	}
	kind := strings.ToLower(fields[0])
	if kind != "feature" && kind != "structure" {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/place feature|structure <名称> [x y z]"))
		return
	}
	name := qualifyEntityName(strings.TrimSpace(fields[1]))
	if name == "" {
		player.tryWrite(protocol.EncodeSystemChat("名称不能为空。"))
		return
	}
	x := int(math.Floor(source.x))
	y := int(math.Floor(source.y))
	z := int(math.Floor(source.z))
	if len(fields) == 5 {
		var err error
		x, y, z, err = commandBlockPositionFrom(source, fields[2], fields[3], fields[4])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"Y 坐标超出世界范围（%d..%d）", world.WorldMinY, world.WorldMinY+world.WorldHeight-1)))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	chunkX, chunkZ := x>>4, z>>4
	if _, err := w.Chunk(chunkX, chunkZ); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标区块不可用：" + err.Error()))
		return
	}
	snapshot, ok := w.VanillaChunkSnapshot(chunkX, chunkZ)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
		return
	}
	defer snapshot.Release()
	placement, err := commandPlacementFor(source.dim, s.config.WorldSeed)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("加载世界生成数据失败：" + err.Error()))
		return
	}
	var changes []vanilla.BlockChange
	if kind == "feature" {
		changes, err = placement.PlaceFeature(name, x, y, z, snapshot, s.config.WorldSeed)
	} else {
		changes, err = placement.PlaceStructure(name, chunkX, chunkZ, snapshot, s.config.WorldSeed)
	}
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	changed, err := s.applyPlacementChanges(source.dim, w, changes)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if changed == 0 {
		player.tryWrite(protocol.EncodeSystemChat("放置失败：没有方块被修改。"))
		return
	}
	if kind == "feature" {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已放置地物 %s，修改了 %d 个方块。", name, changed)))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已放置结构 %s，修改了 %d 个方块。", name, changed)))
}

// commandPlacementFor 返回指定维度的放置器。Router 的基础数据不可变，
// 每个放置调用都会创建独立会话，因此这里可以安全缓存并按需并发使用。
func commandPlacementFor(dim world.Dimension, seed int64) (*vanilla.Placement, error) {
	setting := "minecraft:overworld"
	switch dim {
	case world.DimensionNether:
		setting = "minecraft:nether"
	case world.DimensionEnd:
		setting = "minecraft:end"
	}
	key := commandPlacementKey{setting: setting, seed: seed}
	if cached, ok := commandPlacements.Load(key); ok {
		return cached.(*vanilla.Placement), nil
	}
	placement, err := vanilla.NewPlacement(setting, seed)
	if err != nil {
		return nil, err
	}
	actual, _ := commandPlacements.LoadOrStore(key, placement)
	return actual.(*vanilla.Placement), nil
}

// applyPlacementChanges 把生成结果按最终状态去重后写入世界并广播方块/光照
// 更新。重复坐标只保留最后一次写入，避免中间状态触发无意义的包。
func (s *Server) applyPlacementChanges(dim world.Dimension, w *world.World, changes []vanilla.BlockChange) (int, error) {
	if len(changes) == 0 {
		return 0, nil
	}
	if len(changes) > placeMaxChanges {
		return 0, fmt.Errorf("放置方块数 %d 超出上限 %d", len(changes), placeMaxChanges)
	}
	final := make(map[[3]int]uint16, len(changes))
	for _, change := range changes {
		if _, ok := world.SectionIndex(change.Y); !ok {
			continue
		}
		state, ok := world.SurfaceBlockState(change.Block)
		if !ok {
			continue
		}
		final[[3]int{change.X, change.Y, change.Z}] = state
	}
	positions := make([][3]int, 0, len(final))
	for pos := range final {
		positions = append(positions, pos)
	}
	sort.Slice(positions, func(i, j int) bool {
		a, b := positions[i], positions[j]
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		if a[2] != b[2] {
			return a[2] < b[2]
		}
		return a[0] < b[0]
	})
	players := s.playerSnapshot()
	lightChunks := make(map[[2]int]struct{})
	loadedChunks := make(map[[2]int]struct{})
	changed := 0
	for _, pos := range positions {
		chunkPos := [2]int{pos[0] >> 4, pos[2] >> 4}
		if _, ok := loadedChunks[chunkPos]; !ok {
			if _, err := w.Chunk(chunkPos[0], chunkPos[1]); err != nil {
				continue
			}
			loadedChunks[chunkPos] = struct{}{}
		}
		state := final[pos]
		old := w.BlockAt(pos[0], pos[1], pos[2])
		if old == state {
			continue
		}
		if !w.SetBlock(pos[0], pos[1], pos[2], state) {
			continue
		}
		if old != world.AirBlock {
			_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
		}
		s.broadcastBlockUpdateNoLightTo(players, dim, pos[0], pos[1], pos[2], int32(state))
		lightChunks[chunkPos] = struct{}{}
		changed++
	}
	for chunk := range lightChunks {
		s.broadcastLightUpdatesAroundTo(players, dim, chunk[0]<<4, chunk[1]<<4)
	}
	return changed, nil
}

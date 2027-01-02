//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type r1807BedStateEntry struct {
	table    [4][2]uint16
	bedID    uint16
	facing   uint8
	part     uint8
	occupied bool
	valid    bool
}

type r1807BedTableData struct {
	minState     uint16
	maxState     uint16
	entries      []r1807BedStateEntry
	ok           bool
	anchorRange  registry.BlockStateRange
	hasAnchorRng bool
}

var r1807BedStateTable = sync.OnceValue(func() *r1807BedTableData {
	data := &r1807BedTableData{}
	if def, ok := registry.BlockStateIDs[respawnAnchorName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			data.anchorRange = r
			data.hasAnchorRng = true
		}
	}
	tmp := make(map[uint16]r1807BedStateEntry, len(registry.PlacementBeds)*16)
	first := true
	bedID := uint16(1)
	for _, table := range registry.PlacementBeds {
		for facing := 0; facing < 4; facing++ {
			for part := 0; part < 2; part++ {
				falseState := table[facing][part]
				trueState := falseState - 2
				tmp[falseState] = r1807BedStateEntry{
					table: table, bedID: bedID, facing: uint8(facing), part: uint8(part), occupied: false, valid: true,
				}
				tmp[trueState] = r1807BedStateEntry{
					table: table, bedID: bedID, facing: uint8(facing), part: uint8(part), occupied: true, valid: true,
				}
				for _, st := range [2]uint16{falseState, trueState} {
					if first {
						data.minState, data.maxState = st, st
						first = false
					} else {
						if st < data.minState {
							data.minState = st
						}
						if st > data.maxState {
							data.maxState = st
						}
					}
				}
			}
		}
		bedID++
	}
	if first {
		return data
	}
	data.entries = make([]r1807BedStateEntry, int(data.maxState-data.minState)+1)
	for st, entry := range tmp {
		data.entries[st-data.minState] = entry
	}
	data.ok = true
	return data
})

func r1807LookupBed(t *r1807BedTableData, state uint16) (r1807BedStateEntry, bool) {
	if !t.ok || state < t.minState || state > t.maxState {
		return r1807BedStateEntry{}, false
	}
	entry := t.entries[state-t.minState]
	return entry, entry.valid
}

// bedSpawnPoint 是玩家通过床设置的重生点（脚格坐标 + 站立高度）。
// 由 stateMu 保护；只允许主世界。
type bedSpawnPoint struct {
	Dim     world.Dimension
	X, Y, Z float64
	// Anchor 为 true 时表示下界重生锚，而不是床。
	Anchor bool
	// Forced 表示 /spawnpoint 设置的强制重生点，不依赖床/锚方块。
	Forced bool
}

// bedFacingYaw 返回玩家躺在指定朝向（stairsFacingOffsets 索引：0=north,1=south,2=west,3=east）
// 床上的水平偏航角（头枕床头、脚朝床尾，因此朝向与床 facing 相反）。
func bedFacingYaw(facing int) float32 {
	switch facing {
	case 0: // north -> face south
		return 0
	case 1: // south -> face north
		return 180
	case 2: // west -> face east
		return -90
	case 3: // east -> face west
		return 90
	default:
		return 0
	}
}

// setBedSpawn 记录玩家的床重生点。
func (s *session) setBedSpawn(point bedSpawnPoint) {
	if point.Dim != world.DimensionOverworld || !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return
	}
	s.stateMu.Lock()
	s.bedSpawn = &point
	s.stateMu.Unlock()
}

// setForcedSpawn 记录 /spawnpoint 设置的强制重生点（任意维度、不校验方块）。
func (s *session) setForcedSpawn(point bedSpawnPoint) {
	if !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return
	}
	point.Forced = true
	s.stateMu.Lock()
	s.bedSpawn = &point
	s.stateMu.Unlock()
}

// bedSpawnSnapshot 返回床重生点副本；未设置时 ok=false。
func (s *session) bedSpawnSnapshot() (bedSpawnPoint, bool) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.bedSpawn == nil {
		return bedSpawnPoint{}, false
	}
	return *s.bedSpawn, true
}

// clearBedSpawn 清除床重生点。
func (s *session) clearBedSpawn() {
	s.stateMu.Lock()
	s.bedSpawn = nil
	s.stateMu.Unlock()
}

// tryUseBed 处理右键床：主世界设置重生点、夜间入睡，并同步 occupied 状态。
func (s *Server) tryUseBed(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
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
	beds := r1807BedStateTable()
	info, ok := r1807LookupBed(beds, state)
	if !ok {
		return false
	}
	if s.envBedRule(dim).Explodes {
		// 原版 1.21.11 按 minecraft:gameplay/bed_rule 决定是否爆炸；爆炸源为床中心，power 5。
		centerX := float64(use.X) + 0.5
		centerY := float64(use.Y) + 0.5
		centerZ := float64(use.Z) + 0.5
		if !finitePosition(centerX, centerY, centerZ) {
			return false
		}
		s.explode(dim, centerX, centerY, centerZ, 5, 5, "Bed", false)
		return true
	}
	if info.occupied {
		player.tryWrite(protocol.EncodeSystemChat("这张床已被占用。"))
		return true
	}
	offset := stairsFacingOffsets[info.facing]
	footX, footZ := use.X, use.Z
	if int(info.part) == bedPartHead {
		footX -= offset[0]
		footZ -= offset[2]
	}
	// 头格必须仍是同一张床，避免只破坏一半时留下失效重生点。
	headX, headZ := footX+offset[0], footZ+offset[2]
	head := w.BlockAtNoLoad(headX, use.Y, headZ)
	headInfo, headOK := r1807LookupBed(beds, head)
	if !headOK || headInfo.bedID != info.bedID {
		return false
	}
	point := bedSpawnPoint{
		Dim: dim,
		X:   float64(footX) + 0.5,
		Y:   float64(use.Y) + 1,
		Z:   float64(footZ) + 0.5,
	}
	player.setBedSpawn(point)
	player.tryWrite(protocol.EncodeSystemChat("已设置重生点。"))
	if s.isNight() {
		if !s.setBedOccupied(point, true) {
			return false
		}
		player.startSleeping(point, [3]int{headX, use.Y, headZ}, int(info.facing))
		player.tryWrite(protocol.EncodeSystemChat("你已入睡。"))
	} else {
		player.tryWrite(protocol.EncodeSystemChat("只能在夜晚睡觉。"))
	}
	return true
}

// bedStateWithOccupied 返回床在指定 facing/part 下的状态；occupied=true
// 的状态在原版状态表中总是对应 false 状态的前两个 ID。
func bedStateWithOccupied(table [4][2]uint16, facing, part int, occupied bool) uint16 {
	if facing < 0 || facing >= len(table) || part < 0 || part > 1 {
		return 0
	}
	state := table[facing][part]
	if occupied {
		if state < 2 {
			return 0
		}
		return state - 2
	}
	return state
}

// bedIsOccupied 报告床状态是否带 occupied=true。
func bedIsOccupied(table [4][2]uint16, state uint16) bool {
	facing, part, ok := bedPartsOf(table, state)
	if !ok {
		return false
	}
	return state == table[facing][part]-2
}

// setBedOccupied 把床的上下两格同步为 occupied 状态。返回 false 表示床
// 已不是完整的同种床（被破坏/替换），调用方不应进入睡眠。
func (s *Server) setBedOccupied(point bedSpawnPoint, occupied bool) bool {
	if s == nil || !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return false
	}
	w := s.worldFor(point.Dim)
	if w == nil {
		return false
	}
	footX, footZ := int(math.Floor(point.X)), int(math.Floor(point.Z))
	y := int(math.Floor(point.Y)) - 1
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	foot := w.BlockAtNoLoad(footX, y, footZ)
	beds := r1807BedStateTable()
	info, ok := r1807LookupBed(beds, foot)
	if !ok || int(info.part) != bedPartFoot {
		return false
	}
	offset := stairsFacingOffsets[info.facing]
	headX, headZ := footX+offset[0], footZ+offset[2]
	head := w.BlockAtNoLoad(headX, y, headZ)
	headInfo, ok := r1807LookupBed(beds, head)
	if !ok || headInfo.bedID != info.bedID {
		return false
	}
	desiredFoot := bedStateWithOccupied(info.table, int(info.facing), bedPartFoot, occupied)
	desiredHead := bedStateWithOccupied(info.table, int(info.facing), bedPartHead, occupied)
	if foot != desiredFoot {
		if !w.SetBlockLoaded(footX, y, footZ, desiredFoot) {
			return false
		}
		s.broadcastBlockUpdate(point.Dim, footX, y, footZ, int32(desiredFoot))
	}
	if head != desiredHead {
		if !w.SetBlockLoaded(headX, y, headZ, desiredHead) {
			return false
		}
		s.broadcastBlockUpdate(point.Dim, headX, y, headZ, int32(desiredHead))
	}
	return true
}

// startSleeping 记录当前使用的床并进入睡眠（由 tryUseBed 调用）。
// 同步设置玩家躺床坐标（床头格中心 y+0.6875）与朝向，并广播
// DATA_SLEEPING_POS_ID（索引 14）与 SLEEPING Pose（索引 6）。
func (s *session) startSleeping(point bedSpawnPoint, headPos [3]int, facing int) {
	copy := point
	headCopy := headPos
	bedX := float64(headPos[0]) + 0.5
	bedY := float64(headPos[1]) + 0.6875
	bedZ := float64(headPos[2]) + 0.5
	bedYaw := bedFacingYaw(facing)
	s.stateMu.Lock()
	s.sleepBed = &copy
	s.sleepBedHead = &headCopy
	s.sleepBedFacing = facing
	s.sleeping = true
	s.sleepTicks = 0
	s.restTicks = 0 // 睡觉重置幻翼失眠计时
	pose := *s.loadPose()
	pose.x, pose.y, pose.z, pose.yaw, pose.pitch = bedX, bedY, bedZ, bedYaw, 0
	s.pose.Store(&pose)
	s.stateMu.Unlock()
	if s.server != nil {
		// 原版 CriteriaTriggers.SLEPT_IN_BED 在 ServerPlayer.startSleeping 中
		// 触发；此时已确认玩家成功入睡（夜晚、床完整且未被占用）。
		advancementTriggerSleptInBed(s.server, s)
		s.awardCustomStat(protocol.CustomStatSleepInBed, 1)
		s.server.broadcastPlayerSleepingPos(s, &headCopy)
		s.server.broadcastPlayerMove(s)
		s.server.broadcastPlayerPose(s, playerPoseSleeping)
	}
}

// validBedSpawn 报告记录的重生点是否仍对应一张完整的床。
func (s *Server) validBedSpawn(point bedSpawnPoint) bool {
	if s == nil || !finitePose(point.X, point.Y, point.Z, 0, 0) {
		return false
	}
	if point.Forced {
		return true
	}
	w := s.worldFor(point.Dim)
	if w == nil {
		return false
	}
	beds := r1807BedStateTable()
	if point.Anchor {
		if point.Dim != world.DimensionNether {
			return false
		}
		x, z := int(math.Floor(point.X)), int(math.Floor(point.Z))
		y := int(math.Floor(point.Y)) - 1
		st := w.BlockAtNoLoad(x, y, z)
		return beds.hasAnchorRng && st >= beds.anchorRange.Start && st <= beds.anchorRange.End
	}
	if point.Dim != world.DimensionOverworld {
		return false
	}
	x, z := int(math.Floor(point.X)), int(math.Floor(point.Z))
	y := int(math.Floor(point.Y)) - 1
	info, ok := r1807LookupBed(beds, w.BlockAtNoLoad(x, y, z))
	if !ok || int(info.part) != bedPartFoot {
		return false
	}
	offset := stairsFacingOffsets[info.facing]
	headInfo, headOK := r1807LookupBed(beds, w.BlockAtNoLoad(x+offset[0], y, z+offset[2]))
	return headOK && headInfo.bedID == info.bedID
}

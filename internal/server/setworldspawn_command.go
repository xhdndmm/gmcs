//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// executeSetWorldSpawnCommand 处理 /setworldspawn [x y z]：设置当前命令
// 来源维度的出生点（不指定坐标时使用来源位置），并广播 Set Default Spawn。
func (s *Server) executeSetWorldSpawnCommand(player *session, source commandSource, args []string) {
	if s == nil || player == nil {
		return
	}
	if len(args) != 0 && len(args) != 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/setworldspawn [x y z]"))
		return
	}
	x, y, z := source.x, source.y, source.z
	if len(args) == 3 {
		var err error
		x, y, z, err = parseCommandPositionFrom(source, args[0], args[1], args[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
	}
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效。"))
		return
	}
	if math.Abs(x) > maxCommandCoordAbs || math.Abs(z) > maxCommandCoordAbs {
		player.tryWrite(protocol.EncodeSystemChat("坐标超出允许范围。"))
		return
	}
	x = math.Floor(x) + 0.5
	y = math.Floor(y)
	z = math.Floor(z) + 0.5
	if !finitePose(x, y, z, 0, 0) {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效。"))
		return
	}
	if _, ok := world.SectionIndex(int(y)); !ok {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出允许范围。"))
		return
	}
	s.spawnMu.Lock()
	s.worldMu.Lock()
	if s.spawns == nil {
		s.spawns = make(map[world.Dimension]spawnPoint)
	}
	s.spawns[source.dim] = spawnPoint{x: x, y: y, z: z}
	s.worldMu.Unlock()
	s.spawnMu.Unlock()

	s.broadcastPacket(protocol.EncodeSetDefaultSpawnPosition(
		source.dim.Name(), int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)), 0, 0))
	player.tryWrite(protocol.EncodeSystemChat("已设置世界出生点。"))
}

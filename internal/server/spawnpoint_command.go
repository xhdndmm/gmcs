//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// executeSpawnpointCommand 处理 /spawnpoint [player] [x y z]：
// 设置强制重生点（不依赖床/重生锚），坐标缺省使用执行者当前位置。
func (s *Server) executeSpawnpointCommand(executor, player *session, source commandSource, args []string) {
	if s == nil || player == nil {
		return
	}
	target := player
	if len(args) > 0 {
		first := args[0]
		if (len(first) > 0 && first[0] == '@') || s.findJoinedPlayer(first) != nil {
			resolved, err := s.findCommandTarget(executor, first)
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			if resolved == nil || (resolved != player && !resolved.isJoined()) {
				player.tryWrite(protocol.EncodeSystemChat("目标玩家不在线。"))
				return
			}
			target = resolved
			args = args[1:]
		}
	}
	if len(args) != 0 && len(args) != 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/spawnpoint [玩家] [x y z]"))
		return
	}
	var x, y, z float64
	var dim world.Dimension
	if len(args) == 3 {
		var err error
		x, y, z, err = parseCommandPositionFrom(source, args[0], args[1], args[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
		dim = source.dim
	} else {
		x, y, z, _, _ = target.playerPosition()
		dim = target.dimensionID()
	}
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效。"))
		return
	}
	if math.Abs(x) > maxCommandCoordAbs || math.Abs(z) > maxCommandCoordAbs {
		player.tryWrite(protocol.EncodeSystemChat("坐标超出允许范围。"))
		return
	}
	// 原版把命令坐标转换为方块底部中心（Vec3.atBottomCenterOf）。
	x = math.Floor(x) + 0.5
	y = math.Floor(y)
	z = math.Floor(z) + 0.5
	if _, ok := world.SectionIndex(int(y)); !ok {
		player.tryWrite(protocol.EncodeSystemChat("Y 坐标超出允许范围。"))
		return
	}
	target.setForcedSpawn(bedSpawnPoint{Dim: dim, X: x, Y: y, Z: z})
	player.tryWrite(protocol.EncodeSystemChat("已设置 " + target.name + " 的重生点。"))
}

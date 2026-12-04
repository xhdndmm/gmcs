//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

// useEnderEye 提供生存模式寻找要塞的简化路径：原版末影之眼会飞向要塞，
// 这里直接计算最近要塞并给出方向/距离提示，同时消耗一个末影之眼。
// 这是引导信息，不是真实的 EyeOfEnder 实体飞行。
func (s *Server) useEnderEye(player *session) {
	if player.dimensionID() != world.DimensionOverworld {
		player.tryWrite(protocol.EncodeSystemChat("末影之眼只在主世界指向要塞。"))
		return
	}
	px, _, pz, _, _ := player.playerPosition()
	cx, cz := int(math.Floor(px))>>4, int(math.Floor(pz))>>4
	x, z, ok := vanilla.LocateStructure(s.config.WorldSeed, "minecraft:overworld", "minecraft:stronghold", cx, cz, 12)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("没有找到要塞。"))
		return
	}
	dx, dz := float64(x*16+8)-px, float64(z*16+8)-pz
	distance := math.Hypot(dx, dz)
	direction := "东"
	switch {
	case dz < -math.Abs(dx):
		direction = "北"
	case dz > math.Abs(dx):
		direction = "南"
	case dx < 0:
		direction = "西"
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"末影之眼指向%s，最近要塞约 %.0f 格。", direction, distance)))
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeSelectedItem(player, "minecraft:ender_eye")
	}
}

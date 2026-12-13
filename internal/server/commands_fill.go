//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// fillMaxVolume 是 /fill 单次最多修改的方块数（与原版命令上限 32768 一致）。
const fillMaxVolume = 32768

// handleFillCommand 实现 /fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态>
// [keep|replace [过滤方块]|destroy|hollow|outline]。
func (s *Server) handleFillCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) < 7 || len(fields) > 9 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态> [keep|replace [过滤方块]|destroy|hollow|outline]"))
		return
	}
	x1, y1, z1, err := commandBlockPositionFrom(source, fields[0], fields[1], fields[2])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	x2, y2, z2, err := commandBlockPositionFrom(source, fields[3], fields[4], fields[5])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
		return
	}
	state, err := parseBlockStateSpec(fields[6])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("方块状态无效：" + err.Error()))
		return
	}
	mode := "replace"
	var filter commandBlockFilter
	filterSet := false
	if len(fields) >= 8 {
		mode = strings.ToLower(fields[7])
		switch mode {
		case "replace", "keep", "destroy", "hollow", "outline":
		default:
			player.tryWrite(protocol.EncodeSystemChat("未知模式：" + mode + "（keep/replace/destroy/hollow/outline）"))
			return
		}
	}
	if len(fields) == 9 {
		if mode != "replace" {
			player.tryWrite(protocol.EncodeSystemChat("只有 replace 模式支持过滤方块"))
			return
		}
		var filterErr error
		filter, filterErr = parseCommandBlockFilter(fields[8])
		if filterErr != nil {
			player.tryWrite(protocol.EncodeSystemChat("过滤方块状态无效：" + filterErr.Error()))
			return
		}
		filterSet = true
	}
	if x1 > x2 {
		x1, x2 = x2, x1
	}
	if y1 > y2 {
		y1, y2 = y2, y1
	}
	if z1 > z2 {
		z1, z2 = z2, z1
	}
	// 原版要求两个坐标都位于世界高度内；不能静默跳过越界层并报告成功。
	if _, ok := world.SectionIndex(y1); !ok {
		player.tryWrite(protocol.EncodeSystemChat("坐标超出世界高度范围。"))
		return
	}
	if _, ok := world.SectionIndex(y2); !ok {
		player.tryWrite(protocol.EncodeSystemChat("坐标超出世界高度范围。"))
		return
	}
	sizeX := int64(x2 - x1 + 1)
	sizeY := int64(y2 - y1 + 1)
	sizeZ := int64(z2 - z1 + 1)
	// 先逐轴检查，避免三个 32 位坐标差相乘时 int64 溢出后绕过上限。
	if sizeX > fillMaxVolume || sizeY > fillMaxVolume || sizeZ > fillMaxVolume {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("区域方块数超出上限 %d", fillMaxVolume)))
		return
	}
	volume := sizeX * sizeY * sizeZ
	if volume <= 0 || volume > fillMaxVolume {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("区域方块数 %d 超出上限 %d", volume, fillMaxVolume)))
		return
	}
	dim := source.dim
	w := s.worldFor(dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	changed := 0
	players := s.playerSnapshot()
	lightChunks := make(map[[2]int]struct{})
	// 台阶 shape 取决于水平邻居；批量 fill 时先把可能受影响的台阶位置
	// 收集起来，全部写入完成后统一重算并广播。
	stairsCandidates := make(map[[3]int]struct{})
	// 红石/流体邻域在全部写入完成后统一更新，避免中间状态触发额外调度。
	changedPositions := make([][3]int, 0, min(int(volume), 4096))
	for y := y1; y <= y2; y++ {
		if _, ok := world.SectionIndex(y); !ok {
			continue
		}
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				old := w.BlockAt(x, y, z)
				target := state
				if mode == "hollow" || mode == "outline" {
					shell := x == x1 || x == x2 || y == y1 || y == y2 || z == z1 || z == z2
					if !shell {
						if mode == "outline" {
							continue
						}
						target = world.AirBlock
					}
				}
				if old == target {
					continue
				}
				if filterSet && !filter.matches(old) {
					continue
				}
				if mode == "keep" && old != world.AirBlock {
					continue
				}
				if mode == "destroy" && old != world.AirBlock && s.rules.doTileDrops.Load() {
					// destroy 模式等同破坏：容器内容物也要掉落到世界。
					var shulkerDef *containerDef
					if def, _, ok := s.containerForState(old); ok {
						switch {
						case def.IsFurnace:
							s.destroyFurnace(dim, player, x, y, z, def)
						case def.IsHopper:
							s.destroyHopper(dim, player, x, y, z, def)
						case def.IsBrewing:
							s.destroyBrewing(dim, player, x, y, z, def)
						case def.IsShulkerBox:
							// 潜影盒：内容写进掉落物品的 container 组件（与玩家破坏一致），
							// 不散落到世界。
							shulkerDef = def
						default:
							s.destroyContainer(dim, player, x, y, z, def)
						}
					}
					if shulkerDef != nil {
						// 先读方块实体生成带内容的掉落，再关闭窗口（destroyContainer
						// 会按破坏者模式清理已取走内容的方块实体）。
						s.dropBlockItem(dim, old, x, y, z, held)
						s.destroyContainer(dim, player, x, y, z, shulkerDef)
					} else {
						for _, drop := range s.blockDrops(old, held) {
							if stack, dropErr := item.FromName(drop.Item, drop.Count); dropErr == nil {
								s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, 0.2, 0, itemPickupDelayPlayer)
							}
						}
					}
				}
				if !w.SetBlock(x, y, z, target) {
					continue
				}
				// 批量替换方块时清理旧方块实体，避免箱子/熔炉等内容留在
				// 已被覆盖的坐标（原版 replace/hollow/outline 不保留旧数据）。
				if old != world.AirBlock {
					_ = w.RemoveBlockEntity(x, y, z)
				}
				s.broadcastBlockUpdateNoLightTo(players, dim, x, y, z, int32(target))
				lightChunks[[2]int{x >> 4, z >> 4}] = struct{}{}
				changed++
				changedPositions = append(changedPositions, [3]int{x, y, z})
				if s.isStairState(old) || s.isStairState(target) {
					for dz := -1; dz <= 1; dz++ {
						for dx := -1; dx <= 1; dx++ {
							stairsCandidates[[3]int{x + dx, y, z + dz}] = struct{}{}
						}
					}
				}
			}
		}
	}
	for _, pos := range changedPositions {
		s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
		s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
	}
	for pos := range stairsCandidates {
		s.refreshStairsShape(dim, w, pos[0], pos[1], pos[2])
	}
	for chunk := range lightChunks {
		s.broadcastLightUpdatesAroundTo(players, dim, chunk[0]<<4, chunk[1]<<4)
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已填充 %d 个方块。", changed)))
}

// isStairState 报告状态是否为注册表中的台阶方块。
func (s *Server) isStairState(state uint16) bool {
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	_, ok = registry.PlacementStairsShape[name]
	return ok
}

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

// fillMaxVolume 是 /fill 默认的单次最多修改方块数（与原版 commandModificationBlockLimit 默认值 32768 一致）。
const fillMaxVolume = defaultCommandModificationBlockLimit

const fillUsageMessage = "用法：/fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态> [keep|replace [过滤方块]|destroy|hollow|outline] [strict]"

// sendFillFeedback 在存在玩家会话时下发系统聊天反馈（命令方块/控制台允许 player == nil）。
func sendFillFeedback(player *session, message string) {
	if player != nil {
		player.tryWrite(protocol.EncodeSystemChat(message))
	}
}

// splitFillArgs 按空白拆分 /fill 参数，保留 [...]、{...} 及引号内的空格。
func splitFillArgs(raw string) ([]string, error) {
	return splitFillArgsInto(raw, nil)
}

func splitFillArgsInto(raw string, dst []string) ([]string, error) {
	tokens := dst[:0]
	if dst == nil {
		tokens = make([]string, 0, 10)
	}
	start := -1
	bracketDepth := 0
	braceDepth := 0
	var quote byte
	escaped := false

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if quote != 0 {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			if start < 0 {
				start = i
			}
			quote = ch
			continue
		}
		switch ch {
		case '[':
			if start < 0 {
				start = i
			}
			bracketDepth++
		case ']':
			if bracketDepth == 0 {
				return nil, fmt.Errorf("多余的 ]")
			}
			bracketDepth--
		case '{':
			if start < 0 {
				start = i
			}
			braceDepth++
		case '}':
			if braceDepth == 0 {
				return nil, fmt.Errorf("多余的 }")
			}
			braceDepth--
		case ' ', '\t', '\r', '\n':
			if bracketDepth == 0 && braceDepth == 0 {
				if start >= 0 {
					tokens = append(tokens, raw[start:i])
					start = -1
				}
			}
		default:
			if start < 0 {
				start = i
			}
		}
	}
	if quote != 0 || bracketDepth != 0 || braceDepth != 0 {
		return nil, fmt.Errorf("参数括号或引号未闭合")
	}
	if start >= 0 {
		tokens = append(tokens, raw[start:])
	}
	return tokens, nil
}

// handleFillCommand 实现原版 1.21.11 /fill <x1> <y1> <z1> <x2> <y2> <z2> <方块状态>
// [keep|replace [过滤方块]|destroy|hollow|outline] [strict]。
func (s *Server) handleFillCommand(player *session, source commandSource, argument string) commandResult {
	var argBuf [10]string
	fields, err := splitFillArgsInto(argument, argBuf[:])
	if err != nil {
		sendFillFeedback(player, "语法无效："+err.Error())
		return commandFailure()
	}
	if len(fields) < 7 || len(fields) > 10 {
		sendFillFeedback(player, fillUsageMessage)
		return commandFailure()
	}
	x1, y1, z1, err := commandBlockPositionFrom(source, fields[0], fields[1], fields[2])
	if err != nil {
		sendFillFeedback(player, "坐标无效："+err.Error())
		return commandFailure()
	}
	x2, y2, z2, err := commandBlockPositionFrom(source, fields[3], fields[4], fields[5])
	if err != nil {
		sendFillFeedback(player, "坐标无效："+err.Error())
		return commandFailure()
	}
	state, err := parseBlockStateSpec(fields[6])
	if err != nil {
		sendFillFeedback(player, "方块状态无效："+err.Error())
		return commandFailure()
	}

	// 原版 1.21.11 FillCommand：strict 可跟在 <block>、模式名或 replace <filter> 之后。
	strict := false
	tail := fields[7:]
	if len(tail) > 0 && strings.EqualFold(tail[len(tail)-1], "strict") {
		strict = true
		tail = tail[:len(tail)-1]
	}

	mode := "replace"
	var filter commandBlockFilter
	filterSet := false
	switch len(tail) {
	case 0:
	case 1:
		mode = r1610LowerASCII(tail[0])
		switch mode {
		case "replace", "keep", "destroy", "hollow", "outline":
		default:
			sendFillFeedback(player, "未知模式："+mode+"（keep/replace/destroy/hollow/outline）")
			return commandFailure()
		}
	case 2:
		mode = r1610LowerASCII(tail[0])
		if mode != "replace" {
			sendFillFeedback(player, "只有 replace 模式支持过滤方块")
			return commandFailure()
		}
		var filterErr error
		filter, filterErr = parseCommandBlockFilter(tail[1])
		if filterErr != nil {
			sendFillFeedback(player, "过滤方块状态无效："+filterErr.Error())
			return commandFailure()
		}
		filterSet = true
	default:
		sendFillFeedback(player, fillUsageMessage)
		return commandFailure()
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
		sendFillFeedback(player, "坐标超出世界高度范围。")
		return commandFailure()
	}
	if _, ok := world.SectionIndex(y2); !ok {
		sendFillFeedback(player, "坐标超出世界高度范围。")
		return commandFailure()
	}

	maxVolume := s.rules.commandModificationBlockLimitValue()
	if maxVolume <= 0 {
		sendFillFeedback(player, fmt.Sprintf("区域方块数超出上限 %d", maxVolume))
		return commandFailure()
	}
	axisSpan := func(a, b int) (int64, bool) {
		if b < a {
			return 0, false
		}
		diff := int64(b) - int64(a)
		if diff < 0 || diff >= maxVolume {
			return 0, false
		}
		return diff + 1, true
	}
	sizeX, okX := axisSpan(x1, x2)
	sizeY, okY := axisSpan(y1, y2)
	sizeZ, okZ := axisSpan(z1, z2)
	if !okX || !okY || !okZ {
		sendFillFeedback(player, fmt.Sprintf("区域方块数超出上限 %d", maxVolume))
		return commandFailure()
	}
	if sizeX > maxVolume/sizeY {
		sendFillFeedback(player, fmt.Sprintf("区域方块数超出上限 %d", maxVolume))
		return commandFailure()
	}
	xy := sizeX * sizeY
	if xy > maxVolume/sizeZ {
		sendFillFeedback(player, fmt.Sprintf("区域方块数超出上限 %d", maxVolume))
		return commandFailure()
	}
	volume := xy * sizeZ
	if volume <= 0 || volume > maxVolume {
		sendFillFeedback(player, fmt.Sprintf("区域方块数 %d 超出上限 %d", volume, maxVolume))
		return commandFailure()
	}
	dim := source.dim
	w := s.worldFor(dim)
	if w == nil {
		sendFillFeedback(player, "目标维度不可用。")
		return commandFailure()
	}

	// 原版 FillCommand.Mode.DESTROY 调用 level.destroyBlock(pos, true)，不携带执行者手持工具。
	noTool := item.Empty()
	changed := 0
	players := s.playerSnapshot()
	chunkSpan := ((x2 >> 4) - (x1 >> 4) + 1) * ((z2 >> 4) - (z1 >> 4) + 1)
	if chunkSpan < 1 {
		chunkSpan = 1
	} else if chunkSpan > 1024 {
		chunkSpan = 1024
	}
	lightChunks := make(map[[2]int]struct{}, chunkSpan)
	// 台阶 shape 取决于水平邻居；批量 fill 时先把可能受影响的台阶位置
	// 收集起来，全部写入完成后统一重算并广播（strict 模式跳过邻域更新）。
	var stairsCandidates map[[3]int]struct{}
	// 红石/流体邻域在全部写入完成后统一更新，避免中间状态触发额外调度。
	var changedPositions [][3]int
	if !strict {
		changedPositions = make([][3]int, 0, min(int(volume), 4096))
	}
	isHollow := mode == "hollow"
	isOutline := mode == "outline"
	isKeep := mode == "keep"
	isDestroy := mode == "destroy"
	doTileDrops := isDestroy && s.rules.doTileDrops.Load()
	isStairTarget := !strict && s.isStairState(state)
	lastLightCX, lastLightCZ := (x1>>4)-1, (z1>>4)-1
	for y := y1; y <= y2; y++ {
		yShell := y == y1 || y == y2
		for x := x1; x <= x2; x++ {
			xShell := x == x1 || x == x2
			cx := x >> 4
			for z := z1; z <= z2; z++ {
				target := state
				if isHollow || isOutline {
					if !yShell && !xShell && z != z1 && z != z2 {
						if isOutline {
							continue
						}
						target = world.AirBlock
					}
				}
				old := w.BlockAt(x, y, z)
				if filterSet && !filter.matches(old) {
					continue
				}
				// 原版 destroy 即使 old == target 也会先破坏旧方块并产生掉落（非空气时）。
				if !isDestroy && old == target {
					continue
				}
				oldIsAir := s.isAirState(old)
				// 原版 keep 使用 blockInWorld.getState().isAir()，同时匹配 air / cave_air / void_air。
				if isKeep && !oldIsAir {
					continue
				}
				if isDestroy && !oldIsAir && doTileDrops {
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
						s.dropBlockItem(dim, old, x, y, z, noTool)
						s.destroyContainer(dim, player, x, y, z, shulkerDef)
					} else {
						for _, drop := range s.blockDrops(old, noTool) {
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
				// 已被覆盖的坐标（原版 replace/hollow/outline/destroy 不保留旧数据）。
				if !oldIsAir {
					_ = w.RemoveBlockEntity(x, y, z)
				}
				s.broadcastBlockUpdateNoLightTo(players, dim, x, y, z, int32(target))
				if cz := z >> 4; cx != lastLightCX || cz != lastLightCZ {
					lightChunks[[2]int{cx, cz}] = struct{}{}
					lastLightCX, lastLightCZ = cx, cz
				}
				changed++
				if !strict {
					changedPositions = append(changedPositions, [3]int{x, y, z})
					if isStairTarget || (!oldIsAir && s.isStairState(old)) {
						if stairsCandidates == nil {
							stairsCandidates = make(map[[3]int]struct{})
						}
						for dz := -1; dz <= 1; dz++ {
							for dx := -1; dx <= 1; dx++ {
								stairsCandidates[[3]int{x + dx, y, z + dz}] = struct{}{}
							}
						}
					}
				}
			}
		}
	}
	if !strict {
		for _, pos := range changedPositions {
			s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
			s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
		}
		for pos := range stairsCandidates {
			s.refreshStairsShape(dim, w, pos[0], pos[1], pos[2])
		}
	}
	for chunk := range lightChunks {
		s.broadcastLightUpdatesAroundTo(players, dim, chunk[0]<<4, chunk[1]<<4)
	}
	if changed == 0 {
		sendFillFeedback(player, "没有填充任何方块。")
		return commandFailure()
	}
	sendFillFeedback(player, fmt.Sprintf("已填充 %d 个方块。", changed))
	return commandSuccess(changed)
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

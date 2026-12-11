//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// executeContext 是 /execute 链中的一个执行分支。
type executeContext struct {
	source commandSource
	actor  *session
}

// executeStoreScore 是 /execute store result|success score 的写入目标。
//
// gmcs 的命令处理函数不返回数值结果，因此 result 与 success 目前都只能
// 区分“命令成功派发（1）”与“命令不存在/无权限/条件不成立（0）”。
type executeStoreScore struct {
	holder    string
	objective string
}

// handleExecuteCommand 实现 /execute 的核心子命令：
//
//	/execute as <targets> ...
//	/execute at <entities> ...
//	/execute positioned <x> <y> <z> ...
//	/execute positioned over <heightmap> <x> <z> ...
//	/execute rotated <yaw> <pitch> ...
//	/execute store <result|success> score <目标> <记分项> ...
//	/execute run <command>
//
// 子命令可链式组合；as 目前只接受玩家目标（生物不能执行玩家命令），
// at 接受玩家、生物与掉落物。
func (s *Server) handleExecuteCommand(executor, actor *session, source commandSource, argument string) {
	argument = strings.TrimSpace(argument)
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil {
		actor.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
		return
	}
	tokens := make([]string, len(spans))
	for i, span := range spans {
		tokens[i] = span.text
	}
	if len(tokens) == 0 {
		actor.tryWrite(protocol.EncodeSystemChat("用法：/execute <as|at|positioned|rotated|store> ... run <命令>"))
		return
	}
	contexts := []executeContext{{source: source, actor: actor}}
	var store *executeStoreScore
	lastWasCondition := false
	for i := 0; i < len(tokens); {
		clause := strings.ToLower(tokens[i])
		lastWasCondition = false
		switch clause {
		case "run":
			command := strings.Join(tokens[i+1:], " ")
			// tellraw 的 JSON 在引号内会被通用词法去掉引号；这里用 run 之后
			// 的原始子串重建命令，让 handleCommandWithSource 看到原始 JSON。
			if i+1 < len(tokens) &&
				(strings.EqualFold(tokens[i+1], "tellraw") ||
					strings.EqualFold(tokens[i+1], "summon") ||
					strings.EqualFold(tokens[i+1], "data")) {
				command = strings.TrimSpace(argument[spans[i].end:])
			}
			if command == "" {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute ... run <命令>"))
				return
			}
			for _, ctx := range contexts {
				if ctx.actor == nil {
					continue
				}
				succeeded := s.executeCommandSucceeds(executor, command)
				s.handleCommandWithSource(executor, ctx.actor, ctx.source, command)
				if store != nil {
					s.setExecuteStoreScore(store.holder, store.objective, executeStoreValue(succeeded))
				}
			}
			return
		case "if", "unless":
			negate := clause == "unless"
			probe := contexts[0]
			_, consumed, err := s.parseExecuteCondition(probe.actor, probe.source, tokens[i:], negate)
			if err != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			next := make([]executeContext, 0, len(contexts))
			for _, ctx := range contexts {
				matched, _, err := s.parseExecuteCondition(ctx.actor, ctx.source, tokens[i:i+consumed], negate)
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				if matched {
					next = append(next, ctx)
				} else if store != nil {
					// 条件失败的上下文也属于这次 execute 的结果，
					// 写入 0 让 store success 能观察到失败。
					s.setExecuteStoreScore(store.holder, store.objective, executeStoreValue(false))
				}
			}
			lastWasCondition = true
			if len(next) == 0 {
				return
			}
			contexts = next
			i += consumed
		case "store":
			if store != nil {
				actor.tryWrite(protocol.EncodeSystemChat("execute store 只能指定一个目标"))
				return
			}
			if i+2 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> score <目标> <记分项> ..."))
				return
			}
			mode := strings.ToLower(tokens[i+1])
			if mode != "result" && mode != "success" {
				actor.tryWrite(protocol.EncodeSystemChat("execute store 模式必须是 result 或 success"))
				return
			}
			if !strings.EqualFold(tokens[i+2], "score") {
				actor.tryWrite(protocol.EncodeSystemChat("execute store 暂只支持 score 目标：" + tokens[i+2]))
				return
			}
			if i+4 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> score <目标> <记分项> ..."))
				return
			}
			holder, objective := tokens[i+3], tokens[i+4]
			if holder == "" || strings.HasPrefix(holder, "@") {
				actor.tryWrite(protocol.EncodeSystemChat("execute store score 目标目前只支持字面量记分持有者"))
				return
			}
			if err := s.validateExecuteStoreScore(objective); err != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			store = &executeStoreScore{holder: holder, objective: objective}
			i += 5
		case "as":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute as <目标> ..."))
				return
			}
			next := make([]executeContext, 0, len(contexts))
			for _, ctx := range contexts {
				sourceSession := ctx.actor
				if sourceSession == nil {
					sourceSession = executor
				}
				entities, err := s.resolveCommandEntitiesFrom(sourceSession, ctx.source, tokens[i+1])
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				for _, entity := range entities {
					if entity.kind != commandEntityPlayer || entity.player == nil {
						actor.tryWrite(protocol.EncodeSystemChat("execute as 暂只支持玩家目标"))
						return
					}
					child := ctx
					child.actor = entity.player
					child.source.dim = entity.dim
					next = append(next, child)
				}
			}
			contexts = next
			i += 2
		case "at":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute at <实体> ..."))
				return
			}
			next := make([]executeContext, 0, len(contexts))
			for _, ctx := range contexts {
				sourceSession := ctx.actor
				if sourceSession == nil {
					sourceSession = executor
				}
				entities, err := s.resolveCommandEntitiesFrom(sourceSession, ctx.source, tokens[i+1])
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				for _, entity := range entities {
					child := ctx
					child.source.x, child.source.y, child.source.z = entity.x, entity.y, entity.z
					child.source.yaw, child.source.pitch = entity.yaw, entity.pitch
					child.source.dim = entity.dim
					next = append(next, child)
				}
			}
			contexts = next
			i += 2
		case "positioned":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned <x> <y> <z> ..."))
				return
			}
			if strings.EqualFold(tokens[i+1], "over") {
				if i+4 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned over <heightmap> <x> <z> ..."))
					return
				}
				heightmap, err := parseExecuteHeightmap(tokens[i+2])
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				for n := range contexts {
					ctx := &contexts[n]
					// 水平坐标沿用通用坐标解析（支持 ~ 相对当前上下文）；
					// Y 由高度图决定，因此该分量只占位、解析结果被丢弃。
					x, _, z, err := parseCommandPositionFrom(ctx.source, tokens[i+3], "~", tokens[i+4])
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
						return
					}
					blockX, blockZ := int(math.Floor(x)), int(math.Floor(z))
					y, err := s.executeHeightmapY(ctx.source.dim, heightmap, blockX, blockZ)
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
						return
					}
					// 与原版 Vec3.atBottomCenterOf 一致：落在列中心。
					ctx.source.x = float64(blockX) + 0.5
					ctx.source.y = y
					ctx.source.z = float64(blockZ) + 0.5
				}
				i += 5
				continue
			}
			if strings.EqualFold(tokens[i+1], "as") {
				if i+2 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned as <实体> ..."))
					return
				}
				next := make([]executeContext, 0, len(contexts))
				for _, ctx := range contexts {
					sourceSession := ctx.actor
					if sourceSession == nil {
						sourceSession = executor
					}
					entities, err := s.resolveCommandEntitiesFrom(sourceSession, ctx.source, tokens[i+2])
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
						return
					}
					for _, entity := range entities {
						child := ctx
						child.source.x, child.source.y, child.source.z = entity.x, entity.y, entity.z
						child.source.dim = entity.dim
						next = append(next, child)
					}
				}
				contexts = next
				i += 3
				continue
			}
			if i+3 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned <x> <y> <z> ..."))
				return
			}
			for n := range contexts {
				ctx := &contexts[n]
				x, y, z, err := parseCommandPositionFrom(ctx.source, tokens[i+1], tokens[i+2], tokens[i+3])
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
					return
				}
				ctx.source.x, ctx.source.y, ctx.source.z = x, y, z
			}
			i += 4
		case "rotated":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute rotated <yaw> <pitch> ..."))
				return
			}
			if strings.EqualFold(tokens[i+1], "as") {
				if i+2 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute rotated as <实体> ..."))
					return
				}
				next := make([]executeContext, 0, len(contexts))
				for _, ctx := range contexts {
					sourceSession := ctx.actor
					if sourceSession == nil {
						sourceSession = executor
					}
					entities, err := s.resolveCommandEntitiesFrom(sourceSession, ctx.source, tokens[i+2])
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
						return
					}
					for _, entity := range entities {
						child := ctx
						child.source.yaw, child.source.pitch = entity.yaw, entity.pitch
						child.source.dim = entity.dim
						next = append(next, child)
					}
				}
				contexts = next
				i += 3
				continue
			}
			if i+2 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute rotated <yaw> <pitch> ..."))
				return
			}
			for n := range contexts {
				ctx := &contexts[n]
				yaw, err := parseCommandRotationFrom(ctx.source, tokens[i+1], 0)
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat("朝向无效：" + err.Error()))
					return
				}
				pitch, err := parseCommandRotationFrom(ctx.source, tokens[i+2], 1)
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat("朝向无效：" + err.Error()))
					return
				}
				ctx.source.yaw, ctx.source.pitch = yaw, pitch
			}
			i += 3
		default:
			actor.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("不支持的 execute 子命令：%s", tokens[i])))
			return
		}
	}
	if store != nil && lastWasCondition {
		// /execute store ... if|unless ... 可以不带 run 结束，条件成立时
		// 结果为 1；条件失败的分支已经在过滤时写入 0。
		for range contexts {
			s.setExecuteStoreScore(store.holder, store.objective, executeStoreValue(true))
		}
		return
	}
	actor.tryWrite(protocol.EncodeSystemChat("用法：/execute ... run <命令>"))
}

// executeHeightmap 是 /execute positioned over 支持的高度图类型。
type executeHeightmap uint8

const (
	executeHeightmapWorldSurface executeHeightmap = iota
	executeHeightmapMotionBlocking
	executeHeightmapMotionBlockingNoLeaves
	executeHeightmapOceanFloor
)

// parseExecuteHeightmap 解析高度图名称（大小写不敏感）。
func parseExecuteHeightmap(name string) (executeHeightmap, error) {
	switch strings.ToLower(name) {
	case "world_surface":
		return executeHeightmapWorldSurface, nil
	case "motion_blocking":
		return executeHeightmapMotionBlocking, nil
	case "motion_blocking_no_leaves":
		return executeHeightmapMotionBlockingNoLeaves, nil
	case "ocean_floor":
		return executeHeightmapOceanFloor, nil
	default:
		return 0, fmt.Errorf("不支持的 heightmap：%s（支持 world_surface、motion_blocking、motion_blocking_no_leaves、ocean_floor）", name)
	}
}

// executeHeightmapY 返回列 (x, z) 在高度图上的首个可用 Y，即原版
// Heightmap.getFirstAvailable()：最高匹配方块的上一格；没有匹配方块时为
// 维度最低 Y。列所在区块按需加载/生成。
func (s *Server) executeHeightmapY(dim world.Dimension, heightmap executeHeightmap, x, z int) (float64, error) {
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return 0, fmt.Errorf("execute positioned over：维度 %d 的世界不可用", dim)
	}
	column, ok := gameWorld.ColumnAt(x, z)
	if !ok {
		return 0, fmt.Errorf("execute positioned over：(%d, %d) 所在区块不可用", x, z)
	}
	minY, maxY := dim.MinY(), dim.MinY()+dim.Height()-1
	topY := minY - 1
	if column.HasTop {
		topY = column.TopY
		if topY > maxY {
			topY = maxY
		}
	}
	for y := topY; y >= minY; y-- {
		if executeHeightmapMatches(heightmap, gameWorld.BlockAt(x, y, z)) {
			return float64(y + 1), nil
		}
	}
	return float64(minY), nil
}

// executeHeightmapMatches 实现原版 Heightmap.Types 的逐状态谓词：
//
//   - world_surface：任何非空气方块（水/岩浆也算）；
//   - ocean_floor：BlockStateBase.blocksMotion()；
//   - motion_blocking：blocksMotion() 或含流体；
//   - motion_blocking_no_leaves：motion_blocking 再排除 minecraft:leaves 标签。
func executeHeightmapMatches(heightmap executeHeightmap, state uint16) bool {
	switch heightmap {
	case executeHeightmapWorldSurface:
		return state != world.AirBlock
	case executeHeightmapOceanFloor:
		return registry.BlockStateBlocksMotion(state)
	case executeHeightmapMotionBlocking:
		return executeHeightmapBlocksMotionOrFluid(state)
	case executeHeightmapMotionBlockingNoLeaves:
		return executeHeightmapBlocksMotionOrFluid(state) && !registry.BlockTagContains("minecraft:leaves", state)
	default:
		return false
	}
}

// executeHeightmapBlocksMotionOrFluid 对应原版 MOTION_BLOCKING 谓词：
// blocksMotion() || !blockState.getFluidState().isEmpty()。
// 含水方块（waterlogged）同样持有水源 FluidState。
func executeHeightmapBlocksMotionOrFluid(state uint16) bool {
	return registry.BlockStateBlocksMotion(state) ||
		isWaterState(state) || isLavaState(state) || registry.IsWaterloggedState(state)
}

// executeStoreValue 把当前可观测的命令结果转换为 store 数值。
func executeStoreValue(succeeded bool) int32 {
	if succeeded {
		return 1
	}
	return 0
}

// executeCommandSucceeds 判断 run 后的命令能否派发（命令存在且执行者有权使用）。
// 具体命令处理函数没有返回值，因此这里只能给出派发层面的成功与否。
func (s *Server) executeCommandSucceeds(executor *session, commandLine string) bool {
	fields, err := splitCommandTokens(commandLine)
	if err != nil || len(fields) == 0 {
		return false
	}
	name := strings.ToLower(strings.TrimPrefix(fields[0], "/"))
	command, ok := commandByName(name)
	return ok && s.canUseCommand(executor, command)
}

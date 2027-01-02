//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// executeAnchor 是 /execute anchored 与 facing 使用的来源锚点。原版只有
// feet（脚部）与 eyes（眼睛）两种取值。
type executeAnchor uint8

const (
	executeAnchorFeet executeAnchor = iota
	executeAnchorEyes
)

const (
	maxExecuteNestingDepth = 32   // /execute run execute ... 最大嵌套深度
	maxCommandForkCount    = 1024 // /execute as/at/positioned/rotated/facing 最大分支上下文数
	maxExecuteClauses      = 64   // /execute 单条链最大子命令数量
)

// executeContext 是 /execute 链中的一个执行分支。
type executeContext struct {
	source commandSource
	actor  *session
	// anchor 由 /execute anchored 设置，供后续 facing 计算视线原点；
	// 零值对应原版默认的 feet。
	anchor executeAnchor
	// conditionResult 是最近一次 if/unless 条件产生的结果（if entity 为
	// 匹配实体数量），供不带 run 结束的 store 使用。
	conditionResult commandResult
}

// handleExecuteCommand 实现 /execute 的核心子命令：
//
//	/execute as <targets> ...
//	/execute at <entities> ...
//	/execute positioned <x> <y> <z> ...
//	/execute rotated <yaw> <pitch> ...
//	/execute align <axes> ...
//	/execute anchored <eyes|feet> ...
//	/execute facing <x> <y> <z> ... | facing entity <entities> [eyes|feet] ...
//	/execute in <dimension> ...
//	/execute store <result|success> score <目标> <记分项> ...
//	/execute run <command>
//
// 子命令可链式组合；as 目前只接受玩家目标（生物不能执行玩家命令），
// at 接受玩家、生物与掉落物。align/anchored/facing/in 只改命令来源，
// 不改变 actor，因此后续 run 仍由原执行者派发。
func (s *Server) handleExecuteCommand(executor, actor *session, source commandSource, argument string) (out commandResult) {
	if source.executeDepth >= maxExecuteNestingDepth {
		actor.tryWrite(protocol.EncodeSystemChat("execute 嵌套深度超过限制（" + strconv.Itoa(maxExecuteNestingDepth) + "），已停止执行"))
		return
	}
	argument = r1510TrimSpace(argument)
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil {
		actor.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
		return
	}
	var tokenBuf [16]string
	var tokens []string
	if len(spans) <= len(tokenBuf) {
		tokens = tokenBuf[:len(spans)]
	} else {
		tokens = make([]string, len(spans))
	}
	for i, span := range spans {
		tokens[i] = span.text
	}
	if len(tokens) == 0 {
		actor.tryWrite(protocol.EncodeSystemChat("用法：/execute <as|at|positioned|rotated|align|anchored|facing|in|store> ... run <命令>"))
		return
	}
	var ctxBuf [1]executeContext
	ctxBuf[0] = executeContext{source: source, actor: actor}
	contexts := ctxBuf[:1]
	var store *executeStoreTarget
	lastWasCondition := false
	clauses := 0
	for i := 0; i < len(tokens); {
		clauses++
		if clauses > maxExecuteClauses {
			actor.tryWrite(protocol.EncodeSystemChat("execute 子命令链长度超过限制（" + strconv.Itoa(maxExecuteClauses) + "），已中止执行"))
			return
		}
		clause := toLowerIfNeeded(tokens[i])
		lastWasCondition = false
		switch clause {
		case "run":
			var command string
			// tellraw/function 的 JSON 与 summon/data 的 NBT 在引号内会被通用
			// 词法去掉引号；这里用 run 之后的原始子串重建命令，让
			// handleCommandWithSource 看到原始 JSON/NBT。
			if i+1 < len(tokens) &&
				(strings.EqualFold(tokens[i+1], "tellraw") ||
					strings.EqualFold(tokens[i+1], "summon") ||
					strings.EqualFold(tokens[i+1], "data") ||
					strings.EqualFold(tokens[i+1], "function")) {
				command = r1510TrimSpace(argument[spans[i].end:])
			} else if i+2 == len(tokens) {
				command = tokens[i+1]
			} else if i+1 < len(tokens) {
				contiguous := true
				for j := i + 1; j < len(spans); j++ {
					sp := spans[j]
					if sp.end-sp.start != len(sp.text) {
						contiguous = false
						break
					}
					if j > i+1 && sp.start-spans[j-1].end != 1 {
						contiguous = false
						break
					}
					if j > i+1 && argument[spans[j-1].end] != ' ' {
						contiguous = false
						break
					}
				}
				if contiguous {
					command = argument[spans[i+1].start:spans[len(spans)-1].end]
				} else {
					command = strings.Join(tokens[i+1:], " ")
				}
			}
			if command == "" {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute ... run <命令>"))
				return
			}
			for _, ctx := range contexts {
				if ctx.actor == nil {
					continue
				}
				runSource := ctx.source
				runSource.executeDepth = source.executeDepth + 1
				if runSource.funcExec != nil && !runSource.funcExec.allow(ctx.actor) {
					return
				}
				result := s.executeCommandWithResult(executor, ctx.actor, runSource, command)
				if result.success {
					out.result += result.result
					out.success = true
				}
				if store != nil {
					s.applyExecuteStore(executor, ctx, store, result)
				}
			}
			return
		case "if", "unless":
			negate := clause == "unless"
			var next []executeContext
			singleCtx := len(contexts) == 1
			if !singleCtx {
				next = make([]executeContext, 0, len(contexts))
			}
			consumed := 0
			for idx, ctx := range contexts {
				conditionTokens := tokens[i:]
				if idx > 0 {
					conditionTokens = tokens[i : i+consumed]
				}
				condSource := ctx.source
				condSource.executeDepth = source.executeDepth + 1
				matched, used, err := s.parseExecuteConditionWithExecutor(executor, ctx.actor, condSource, conditionTokens, negate)
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				if idx == 0 {
					consumed = used
				}
				conditionResult := commandSuccess(1)
				if matched && strings.EqualFold(tokens[i+1], "entity") && !negate {
					if entities, resolveErr := s.resolveCommandEntitiesFrom(ctx.actor, ctx.source, conditionTokens[2]); resolveErr == nil {
						conditionResult.result = len(entities)
					}
				}
				if matched {
					ctx.conditionResult = conditionResult
					if singleCtx {
						contexts[0] = ctx
						next = contexts
					} else {
						next = append(next, ctx)
					}
				} else if store != nil {
					// 条件失败的上下文也属于这次 execute 的结果，
					// 写入 0 让 store success 能观察到失败。
					s.applyExecuteStore(executor, ctx, store, commandFailure())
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
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> <score|block|entity|bossbar> ..."))
				return
			}
			mode := toLowerIfNeeded(tokens[i+1])
			if mode != "result" && mode != "success" {
				actor.tryWrite(protocol.EncodeSystemChat("execute store 模式必须是 result 或 success"))
				return
			}
			targetKind := toLowerIfNeeded(tokens[i+2])
			switch targetKind {
			case "score":
				if i+4 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> score <目标> <记分项> ..."))
					return
				}
				holder, objective := tokens[i+3], tokens[i+4]
				if holder == "" {
					actor.tryWrite(protocol.EncodeSystemChat("execute store score 持有者不能为空"))
					return
				}
				if err := s.validateExecuteStoreScore(objective); err != nil {
					actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
					return
				}
				store = &executeStoreTarget{mode: mode, kind: "score", holder: holder, objective: objective}
				i += 5
			case "entity":
				if i+6 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> entity <目标> <路径> <byte|short|int|long|float|double> <缩放> ..."))
					return
				}
				selector, path, dataType := tokens[i+3], tokens[i+4], toLowerIfNeeded(tokens[i+5])
				switch dataType {
				case "byte", "short", "int", "long", "float", "double":
				default:
					actor.tryWrite(protocol.EncodeSystemChat("未知 execute store 数据类型：" + tokens[i+5]))
					return
				}
				scale, err := strconv.ParseFloat(tokens[i+6], 64)
				if err != nil || math.IsNaN(scale) || math.IsInf(scale, 0) {
					actor.tryWrite(protocol.EncodeSystemChat("execute store 缩放必须是有限数：" + tokens[i+6]))
					return
				}
				if path == "" {
					actor.tryWrite(protocol.EncodeSystemChat("execute store entity 路径不能为空"))
					return
				}
				store = &executeStoreTarget{
					mode: mode, kind: "entity", entitySelector: selector,
					path: path, dataType: dataType, scale: scale,
				}
				i += 7
			case "block":
				if i+8 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> block <x> <y> <z> <路径> <byte|short|int|long|float|double> <缩放> ..."))
					return
				}
				path, dataType := tokens[i+6], toLowerIfNeeded(tokens[i+7])
				switch dataType {
				case "byte", "short", "int", "long", "float", "double":
				default:
					actor.tryWrite(protocol.EncodeSystemChat("未知 execute store 数据类型：" + tokens[i+7]))
					return
				}
				scale, err := strconv.ParseFloat(tokens[i+8], 64)
				if err != nil || math.IsNaN(scale) || math.IsInf(scale, 0) {
					actor.tryWrite(protocol.EncodeSystemChat("execute store 缩放必须是有限数：" + tokens[i+8]))
					return
				}
				if path == "" {
					actor.tryWrite(protocol.EncodeSystemChat("execute store block 路径不能为空"))
					return
				}
				store = &executeStoreTarget{
					mode:     mode,
					kind:     "block",
					blockPos: [3]string{tokens[i+3], tokens[i+4], tokens[i+5]},
					path:     path,
					dataType: dataType,
					scale:    scale,
				}
				i += 9
			case "bossbar":
				if i+4 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute store <result|success> bossbar <id> <value|max> ..."))
					return
				}
				id := normalizeBossBarID(tokens[i+3])
				field := toLowerIfNeeded(tokens[i+4])
				if field != "value" && field != "max" {
					actor.tryWrite(protocol.EncodeSystemChat("execute store bossbar 字段必须是 value 或 max"))
					return
				}
				s.customBossMu.Lock()
				_, exists := s.customBossBars[id]
				s.customBossMu.Unlock()
				if !exists {
					actor.tryWrite(protocol.EncodeSystemChat("Boss 条不存在：" + id))
					return
				}
				store = &executeStoreTarget{
					mode: mode, kind: "bossbar", bossbarID: id, bossbarField: field,
				}
				i += 5
			default:
				actor.tryWrite(protocol.EncodeSystemChat("execute store 暂只支持 score、block、entity 或 bossbar 目标：" + tokens[i+2]))
				return
			}
		case "as":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute as <目标> ..."))
				return
			}
			var next []executeContext
			singleCtx := len(contexts) == 1
			if !singleCtx {
				next = make([]executeContext, 0, len(contexts))
			}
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
				if singleCtx && len(entities) == 1 {
					entity := entities[0]
					child := ctx
					if entity.kind == commandEntityPlayer && entity.player != nil {
						child.actor = entity.player
						child.source.actorEntity = nil
					} else {
						entityCopy := entity
						child.source.actorEntity = &entityCopy
					}
					child.source.dim = entity.dim
					contexts[0] = child
					next = contexts
					break
				}
				if next == nil && len(entities) > 0 {
					next = make([]executeContext, 0, len(entities))
				}
				for _, entity := range entities {
					child := ctx
					if entity.kind == commandEntityPlayer && entity.player != nil {
						child.actor = entity.player
						child.source.actorEntity = nil
					} else {
						// 非玩家 actor：保留消息执行者为原 actor，把实体快照
						// 放入 source.actorEntity 供 @s 解析；位置来源同步到
						// 实体位置（原版 execute as 不改位置，位置仍由
						// positioned/at 控制；这里只更新 actor 引用）。
						entityCopy := entity
						child.source.actorEntity = &entityCopy
					}
					child.source.dim = entity.dim
					if len(next) >= maxCommandForkCount {
						actor.tryWrite(protocol.EncodeSystemChat("execute 分支数量超过上限（" + strconv.Itoa(maxCommandForkCount) + "），已中止执行"))
						return
					}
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
			var next []executeContext
			singleCtx := len(contexts) == 1
			if !singleCtx {
				next = make([]executeContext, 0, len(contexts))
			}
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
				if singleCtx && len(entities) == 1 {
					entity := entities[0]
					child := ctx
					child.source.x, child.source.y, child.source.z = entity.x, entity.y, entity.z
					child.source.yaw, child.source.pitch = entity.yaw, entity.pitch
					child.source.dim = entity.dim
					contexts[0] = child
					next = contexts
					break
				}
				if next == nil && len(entities) > 0 {
					next = make([]executeContext, 0, len(entities))
				}
				for _, entity := range entities {
					child := ctx
					child.source.x, child.source.y, child.source.z = entity.x, entity.y, entity.z
					child.source.yaw, child.source.pitch = entity.yaw, entity.pitch
					child.source.dim = entity.dim
					if len(next) >= maxCommandForkCount {
						actor.tryWrite(protocol.EncodeSystemChat("execute 分支数量超过上限（" + strconv.Itoa(maxCommandForkCount) + "），已中止执行"))
						return
					}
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
			if strings.EqualFold(tokens[i+1], "as") {
				if i+2 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned as <实体> ..."))
					return
				}
				var next []executeContext
				singleCtx := len(contexts) == 1
				if !singleCtx {
					next = make([]executeContext, 0, len(contexts))
				}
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
					if singleCtx && len(entities) == 1 {
						entity := entities[0]
						ctx.source.x, ctx.source.y, ctx.source.z = entity.x, entity.y, entity.z
						ctx.source.dim = entity.dim
						contexts[0] = ctx
						next = contexts
						break
					}
					if next == nil && len(entities) > 0 {
						next = make([]executeContext, 0, len(entities))
					}
					for _, entity := range entities {
						child := ctx
						child.source.x, child.source.y, child.source.z = entity.x, entity.y, entity.z
						child.source.dim = entity.dim
						if len(next) >= maxCommandForkCount {
							actor.tryWrite(protocol.EncodeSystemChat("execute 分支数量超过上限（" + strconv.Itoa(maxCommandForkCount) + "），已中止执行"))
							return
						}
						next = append(next, child)
					}
				}
				contexts = next
				i += 3
				continue
			}
			if strings.EqualFold(tokens[i+1], "over") {
				if i+4 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute positioned over <heightmap> <x> <z> ..."))
					return
				}
				heightmap := toLowerIfNeeded(strings.TrimPrefix(tokens[i+2], "minecraft:"))
				for n := range contexts {
					ctx := &contexts[n]
					x, _, z, err := parseCommandPositionFrom(ctx.source, tokens[i+3], "~", tokens[i+4])
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
						return
					}
					w := s.worldFor(ctx.source.dim)
					if w == nil {
						actor.tryWrite(protocol.EncodeSystemChat("目标维度不可用"))
						return
					}
					y, err := commandHeightmapY(w, heightmap, int(math.Floor(x)), int(math.Floor(z)))
					if err != nil {
						actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
						return
					}
					ctx.source.x, ctx.source.y, ctx.source.z = x, float64(y), z
				}
				i += 5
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
				var next []executeContext
				singleCtx := len(contexts) == 1
				if !singleCtx {
					next = make([]executeContext, 0, len(contexts))
				}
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
					if singleCtx && len(entities) == 1 {
						entity := entities[0]
						ctx.source.yaw, ctx.source.pitch = entity.yaw, entity.pitch
						ctx.source.dim = entity.dim
						contexts[0] = ctx
						next = contexts
						break
					}
					if next == nil && len(entities) > 0 {
						next = make([]executeContext, 0, len(entities))
					}
					for _, entity := range entities {
						child := ctx
						child.source.yaw, child.source.pitch = entity.yaw, entity.pitch
						child.source.dim = entity.dim
						if len(next) >= maxCommandForkCount {
							actor.tryWrite(protocol.EncodeSystemChat("execute 分支数量超过上限（" + strconv.Itoa(maxCommandForkCount) + "），已中止执行"))
							return
						}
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
		case "align":
			// 原版 ExecuteCommand.align：按 axes 对来源坐标逐轴取 floor。
			// 1.21.11 的 align 参数是 x/y/z 的 EnumSet：接受任意顺序并
			// 拒绝重复轴；gmcs 同样处理，但要求轴集合非空（原版空集合
			// 等价于不取整，只有双空格输入才会出现，属于输入近似）。
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute align <x|y|z|xy|...> ..."))
				return
			}
			floorX, floorY, floorZ, err := parseExecuteAlignAxes(tokens[i+1])
			if err != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			for n := range contexts {
				ctx := &contexts[n]
				if floorX {
					ctx.source.x = math.Floor(ctx.source.x)
				}
				if floorY {
					ctx.source.y = math.Floor(ctx.source.y)
				}
				if floorZ {
					ctx.source.z = math.Floor(ctx.source.z)
				}
			}
			i += 2
		case "anchored":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute anchored <eyes|feet> ..."))
				return
			}
			anchor, ok := parseExecuteAnchor(tokens[i+1])
			if !ok {
				actor.tryWrite(protocol.EncodeSystemChat("execute anchored 的锚点必须是 eyes 或 feet：" + tokens[i+1]))
				return
			}
			for n := range contexts {
				contexts[n].anchor = anchor
			}
			i += 2
		case "facing":
			// 原版 facing 把来源朝向改为朝向目标；facing entity 对每个目标
			// 实体复制一个分支，锚点可省略（默认 feet）。
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute facing <x> <y> <z> ... | facing entity <目标> <eyes|feet> ..."))
				return
			}
			if strings.EqualFold(tokens[i+1], "entity") {
				if i+2 >= len(tokens) {
					actor.tryWrite(protocol.EncodeSystemChat("用法：/execute facing entity <目标> [eyes|feet] ..."))
					return
				}
				// 原版 facing entity 的锚点可省略，默认 feet；下一个 token
				// 若是 execute 子命令则说明锚点被省略。
				anchor := executeAnchorFeet
				consumed := 3
				if i+3 < len(tokens) {
					if parsed, ok := parseExecuteAnchor(tokens[i+3]); ok {
						anchor = parsed
						consumed = 4
					} else if !isExecuteSubcommand(tokens[i+3]) {
						actor.tryWrite(protocol.EncodeSystemChat("facing entity 的锚点必须是 eyes 或 feet：" + tokens[i+3]))
						return
					}
				}
				var next []executeContext
				singleCtx := len(contexts) == 1
				if !singleCtx {
					next = make([]executeContext, 0, len(contexts))
				}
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
					fromX, fromY, fromZ := ctx.executeAnchorPosition()
					if singleCtx && len(entities) == 1 {
						toX, toY, toZ := executeEntityAnchorPosition(entities[0], anchor)
						ctx.source.yaw, ctx.source.pitch = executeFacingRotation(fromX, fromY, fromZ, toX, toY, toZ)
						contexts[0] = ctx
						next = contexts
						break
					}
					if next == nil && len(entities) > 0 {
						next = make([]executeContext, 0, len(entities))
					}
					for _, entity := range entities {
						toX, toY, toZ := executeEntityAnchorPosition(entity, anchor)
						child := ctx
						child.source.yaw, child.source.pitch = executeFacingRotation(fromX, fromY, fromZ, toX, toY, toZ)
						if len(next) >= maxCommandForkCount {
							actor.tryWrite(protocol.EncodeSystemChat("execute 分支数量超过上限（" + strconv.Itoa(maxCommandForkCount) + "），已中止执行"))
							return
						}
						next = append(next, child)
					}
				}
				contexts = next
				i += consumed
				break
			}
			if i+3 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute facing <x> <y> <z> ..."))
				return
			}
			for n := range contexts {
				ctx := &contexts[n]
				// 目标坐标仍相对来源脚部解析；只有视线原点受 anchored 影响。
				toX, toY, toZ, err := parseCommandPositionFrom(ctx.source, tokens[i+1], tokens[i+2], tokens[i+3])
				if err != nil {
					actor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
					return
				}
				fromX, fromY, fromZ := ctx.executeAnchorPosition()
				ctx.source.yaw, ctx.source.pitch = executeFacingRotation(fromX, fromY, fromZ, toX, toY, toZ)
			}
			i += 4
		case "on":
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute on <vehicle|passenger|target|attacker|owner|leasher|controller|origin> ..."))
				return
			}
			next, err := s.expandExecuteOn(executor, contexts, tokens[i+1])
			if err != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
				return
			}
			contexts = next
			i += 2
		case "in":
			// 原版 execute in 只替换命令来源维度；坐标与 actor 保持不变。
			// 选择器（distance/type/...）随后按 source.dim 过滤。
			if i+1 >= len(tokens) {
				actor.tryWrite(protocol.EncodeSystemChat("用法：/execute in <维度> ..."))
				return
			}
			dim, ok := world.ParseDimension(tokens[i+1])
			if !ok {
				actor.tryWrite(protocol.EncodeSystemChat("未知维度：" + tokens[i+1] + "（可用：overworld、the_nether、the_end）"))
				return
			}
			for n := range contexts {
				contexts[n].source.dim = dim
			}
			i += 2
		default:
			actor.tryWrite(protocol.EncodeSystemChat("不支持的 execute 子命令：" + tokens[i]))
			return
		}
	}
	if store != nil && lastWasCondition {
		// /execute store ... if|unless ... 可以不带 run 结束，条件成立时
		// 结果为条件计数（if entity 为匹配实体数，其余为 1）；条件失败的
		// 分支已经在过滤时写入 0。
		for _, ctx := range contexts {
			conditionResult := ctx.conditionResult
			if !conditionResult.success {
				conditionResult = commandSuccess(1)
			}
			s.applyExecuteStore(executor, ctx, store, conditionResult)
			out.result += conditionResult.result
			out.success = true
		}
		return
	}
	if lastWasCondition {
		// 原版允许 /execute if|unless ... 不带 run 结束：条件成立即成功，
		// 不打印用法，也不执行任何命令。
		for _, ctx := range contexts {
			conditionResult := ctx.conditionResult
			if !conditionResult.success {
				conditionResult = commandSuccess(1)
			}
			out.result += conditionResult.result
			out.success = true
		}
		return
	}
	actor.tryWrite(protocol.EncodeSystemChat("用法：/execute ... run <命令>"))
	return commandFailure()
}

// commandHeightmapY 实现 /execute positioned over 的高度图查询：返回指定
// 列对应高度图最高方块上方一格（原版 Heightmap.getFirstAvailable）。
func commandHeightmapY(w *world.World, heightmap string, x, z int) (int, error) {
	switch heightmap {
	case "world_surface", "motion_blocking", "motion_blocking_no_leaves", "ocean_floor":
	default:
		return 0, fmt.Errorf("未知高度图：%s（可用：world_surface、ocean_floor、motion_blocking、motion_blocking_no_leaves）", heightmap)
	}
	if _, ok := w.ColumnAt(x, z); !ok {
		return 0, fmt.Errorf("目标区块不可用")
	}
	for y := world.WorldMinY + world.WorldHeight - 1; y >= world.WorldMinY; y-- {
		state := w.BlockAtNoLoad(x, y, z)
		if state == world.AirBlock {
			continue
		}
		name, _ := registry.BlockNameByState(state)
		isFluid := isWaterState(state) || isLavaState(state)
		switch heightmap {
		case "world_surface":
			return y + 1, nil
		case "ocean_floor":
			if isFluid {
				continue
			}
			return y + 1, nil
		case "motion_blocking":
			if isFluid || len(registry.BlockStateShape(state)) > 0 {
				return y + 1, nil
			}
		case "motion_blocking_no_leaves":
			if strings.HasSuffix(name, "_leaves") || strings.HasPrefix(name, "minecraft:azalea_leaves") {
				continue
			}
			if isFluid || len(registry.BlockStateShape(state)) > 0 {
				return y + 1, nil
			}
		}
	}
	return world.WorldMinY, nil
}

// isExecuteSubcommand 报告 token 是否是 execute 的链式子命令关键字。
// facing entity 用它区分“省略锚点后紧跟下一个子命令”与非法锚点。
func isExecuteSubcommand(text string) bool {
	switch toLowerIfNeeded(r1510TrimSpace(text)) {
	case "run", "if", "unless", "store", "as", "at", "positioned", "rotated", "align", "anchored", "facing", "in":
		return true
	default:
		return false
	}
}

// parseExecuteAnchor 解析 /execute anchored 与 facing entity 的锚点参数。
func parseExecuteAnchor(text string) (executeAnchor, bool) {
	switch toLowerIfNeeded(r1510TrimSpace(text)) {
	case "feet":
		return executeAnchorFeet, true
	case "eyes":
		return executeAnchorEyes, true
	default:
		return executeAnchorFeet, false
	}
}

// parseExecuteAlignAxes 解析 /execute align 的轴集合。1.21.11 的原版
// align 参数是 x/y/z 的 EnumSet：接受任意顺序并拒绝重复轴。
func parseExecuteAlignAxes(text string) (floorX, floorY, floorZ bool, err error) {
	text = r1510TrimSpace(text)
	if text == "" {
		return false, false, false, fmt.Errorf("align 轴不能为空")
	}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case 'x', 'X':
			if floorX {
				return false, false, false, fmt.Errorf("align 轴不能重复：%s", toLowerIfNeeded(text))
			}
			floorX = true
		case 'y', 'Y':
			if floorY {
				return false, false, false, fmt.Errorf("align 轴不能重复：%s", toLowerIfNeeded(text))
			}
			floorY = true
		case 'z', 'Z':
			if floorZ {
				return false, false, false, fmt.Errorf("align 轴不能重复：%s", toLowerIfNeeded(text))
			}
			floorZ = true
		default:
			return false, false, false, fmt.Errorf("align 轴必须是 x、y、z 的组合：%s", toLowerIfNeeded(text))
		}
	}
	return floorX, floorY, floorZ, nil
}

// executeAnchorPosition 返回 facing 使用的视线原点。eyes 使用玩家当前
// 姿态的眼睛高度（session.eyeHeight，站立 1.62，与原版 Avatar 一致）。
func (ctx executeContext) executeAnchorPosition() (float64, float64, float64) {
	if ctx.anchor == executeAnchorEyes && ctx.actor != nil {
		return ctx.source.x, ctx.source.y + ctx.actor.eyeHeight(), ctx.source.z
	}
	return ctx.source.x, ctx.source.y, ctx.source.z
}

// executeEntityAnchorPosition 返回 facing entity 的目标点。原版按实体尺寸
// 计算眼睛高度；gmcs 命令层没有统一尺寸表，玩家用当前姿态眼睛高度，
// 生物用 mobEyeHeight（近似 1.5），末影龙用 dragonEyeHeight（6.0），
// 其余非生物按脚部处理（近似）。
func executeEntityAnchorPosition(entity commandEntity, anchor executeAnchor) (float64, float64, float64) {
	if anchor != executeAnchorEyes {
		return entity.x, entity.y, entity.z
	}
	y := entity.y
	switch entity.kind {
	case commandEntityPlayer:
		if entity.player != nil {
			y += entity.player.eyeHeight()
		} else {
			y += playerEyeHeight
		}
	case commandEntityMob:
		y += mobEyeHeight
	case commandEntityDragon:
		y += dragonEyeHeight
	}
	return entity.x, y, entity.z
}

// executeFacingRotation 复刻原版 EntityAnchorArgument.Anchor.rotationTowards：
// yaw = atan2(-dx, dz)（Minecraft 0 朝 +Z、90 朝 -X），
// pitch = -atan2(dy, 水平距离)；yaw 归一化到 [-180, 180)，
// 与原版 Mth.wrapDegrees 的取值范围一致。
func executeFacingRotation(fromX, fromY, fromZ, toX, toY, toZ float64) (float32, float32) {
	dx := toX - fromX
	dy := toY - fromY
	dz := toZ - fromZ
	yaw := math.Atan2(-dx, dz) * 180 / math.Pi
	pitch := -math.Atan2(dy, math.Hypot(dx, dz)) * 180 / math.Pi
	if math.IsNaN(yaw) || math.IsInf(yaw, 0) {
		yaw = 0
	}
	if math.IsNaN(pitch) || math.IsInf(pitch, 0) {
		pitch = 0
	}
	return float32(executeWrapDegrees(yaw)), float32(pitch)
}

func executeWrapDegrees(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	value = math.Mod(value, 360)
	if value >= 180 {
		value -= 360
	}
	if value < -180 {
		value += 360
	}
	return value
}

// executeStoreValue 把统一命令结果转换为 store 数值。
func executeStoreValue(result commandResult, mode string) int32 {
	value := result.storeResultValue()
	if mode == "success" {
		value = result.storeSuccessValue()
	}
	if value > math.MaxInt32 {
		return math.MaxInt32
	}
	if value < math.MinInt32 {
		return math.MinInt32
	}
	return int32(value)
}

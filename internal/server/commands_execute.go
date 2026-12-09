//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/protocol"
)

// executeContext 是 /execute 链中的一个执行分支。
type executeContext struct {
	source commandSource
	actor  *session
}

// handleExecuteCommand 实现 /execute 的核心子命令：
//
//	/execute as <targets> ...
//	/execute at <entities> ...
//	/execute positioned <x> <y> <z> ...
//	/execute rotated <yaw> <pitch> ...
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
		actor.tryWrite(protocol.EncodeSystemChat("用法：/execute <as|at|positioned|rotated> ... run <命令>"))
		return
	}
	contexts := []executeContext{{source: source, actor: actor}}
	for i := 0; i < len(tokens); {
		clause := strings.ToLower(tokens[i])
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
				s.handleCommandWithSource(executor, ctx.actor, ctx.source, command)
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
				}
			}
			if len(next) == 0 {
				return
			}
			contexts = next
			i += consumed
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
	actor.tryWrite(protocol.EncodeSystemChat("用法：/execute ... run <命令>"))
}

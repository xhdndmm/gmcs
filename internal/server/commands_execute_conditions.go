//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/registry"
)

// executeCondition 实现 /execute if|unless 的常用条件。返回 consumed 表示
// 消耗的 token 数；matched 表示条件是否成立。
func (s *Server) executeCondition(actor *session, source commandSource, tokens []string, negate bool) (matched, consumed bool, err error) {
	if len(tokens) < 2 {
		return false, false, fmt.Errorf("用法：/execute if|unless <block|entity|score> ...")
	}
	kind := strings.ToLower(tokens[1])
	switch kind {
	case "block":
		if len(tokens) < 6 {
			return false, false, fmt.Errorf("用法：/execute if|unless block <x> <y> <z> <方块>")
		}
		x, y, z, parseErr := parseCommandPositionFrom(source, tokens[2], tokens[3], tokens[4])
		if parseErr != nil {
			return false, false, fmt.Errorf("坐标无效：%w", parseErr)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return false, false, fmt.Errorf("目标维度不可用")
		}
		want := strings.TrimSpace(tokens[5])
		state := w.BlockAt(int(x), int(y), int(z))
		name, _ := s.blockNameOf(state)
		ok := false
		if strings.HasPrefix(want, "#") {
			if stateID, idErr := registry.BlockStateID(name); idErr == nil {
				ok = registry.BlockTagContains(strings.TrimPrefix(want, "#"), stateID)
			}
		} else {
			ok = strings.EqualFold(name, qualifyBlockName(want))
		}
		return ok != negate, true, nil
	case "entity":
		if len(tokens) < 3 {
			return false, false, fmt.Errorf("用法：/execute if|unless entity <目标>")
		}
		entities, resolveErr := s.resolveCommandEntitiesFrom(actor, source, tokens[2])
		if resolveErr != nil {
			if strings.Contains(resolveErr.Error(), "没有匹配的目标") {
				return negate, true, nil
			}
			return false, false, resolveErr
		}
		return (len(entities) > 0) != negate, true, nil
	case "score":
		// if score <target> <objective> <op> <target> <objective>
		if len(tokens) < 7 {
			return false, false, fmt.Errorf("用法：/execute if|unless score <目标> <记分项> <运算符> <目标> <记分项>")
		}
		left, err := s.resolveCommandEntitiesFrom(actor, source, tokens[2])
		if err != nil || len(left) == 0 {
			return negate, true, nil
		}
		right, err := s.resolveCommandEntitiesFrom(actor, source, tokens[5])
		if err != nil || len(right) == 0 {
			return negate, true, nil
		}
		op := tokens[4]
		leftScore := s.scoreboardScore(left[0].name, tokens[3])
		rightScore := s.scoreboardScore(right[0].name, tokens[6])
		ok := compareScore(leftScore, op, rightScore)
		return ok != negate, true, nil
	default:
		return false, false, fmt.Errorf("不支持的 execute 条件：%s", kind)
	}
}

func (s *Server) scoreboardScore(target, objective string) int32 {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	if scores := s.scores[objective]; scores != nil {
		return scores[target]
	}
	return 0
}

func compareScore(left int32, op string, right int32) bool {
	switch op {
	case "=", "==":
		return left == right
	case ">":
		return left > right
	case "<":
		return left < right
	case ">=":
		return left >= right
	case "<=":
		return left <= right
	case "!=":
		return left != right
	}
	return false
}

// parseExecuteCondition 是给 /execute 主循环使用的 token 适配器。
func (s *Server) parseExecuteCondition(actor *session, source commandSource, tokens []string, negate bool) (bool, int, error) {
	if len(tokens) < 2 {
		return false, 0, fmt.Errorf("用法：/execute if|unless <条件>")
	}
	switch strings.ToLower(tokens[1]) {
	case "block":
		if len(tokens) < 6 {
			return false, 0, fmt.Errorf("用法：/execute if|unless block <x> <y> <z> <方块>")
		}
		matched, _, err := s.executeCondition(actor, source, tokens[:6], negate)
		return matched, 6, err
	case "entity":
		if len(tokens) < 3 {
			return false, 0, fmt.Errorf("用法：/execute if|unless entity <目标>")
		}
		matched, _, err := s.executeCondition(actor, source, tokens[:3], negate)
		return matched, 3, err
	case "score":
		if len(tokens) < 7 {
			return false, 0, fmt.Errorf("用法：/execute if|unless score <目标> <记分项> <运算符> <目标> <记分项>")
		}
		matched, _, err := s.executeCondition(actor, source, tokens[:7], negate)
		return matched, 7, err
	case "data":
		// data 条件需要完整 NBT 路径语义；此处明确拒绝而不是静默成功。
		return false, 0, fmt.Errorf("execute if data 暂未支持")
	}
	return false, 0, fmt.Errorf("不支持的 execute 条件：%s", tokens[1])
}

var _ = strconv.Itoa

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
)

// resolveCommandTargets 解析原版玩家目标选择器：
//
//	@a  所有在线玩家
//	@p  距离命令执行者最近的玩家（同一维度）
//	@r  随机在线玩家（同一维度）
//	@s  命令执行者自己
//
// 支持 [distance=..N]、[limit=N]、[sort=nearest|furthest|random]、
// [type=player] 与 [name=玩家名] 过滤。@e 由 resolveCommandEntities 处理；
// 本函数只负责玩家目标，因此遇到 @e 会返回明确错误。
func (s *Server) resolveCommandTargets(source *session, text string) ([]*session, error) {
	return s.resolveCommandTargetsFrom(source, commandSourceForSession(source), text)
}

// resolveCommandTargetsFrom 使用显式命令来源解析玩家目标；
// 供 /execute positioned/at 后的 distance/nearest 过滤使用。
func (s *Server) resolveCommandTargetsFrom(sourceSession *session, source commandSource, text string) ([]*session, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("缺少目标")
	}
	if !strings.HasPrefix(text, "@") {
		target := s.findJoinedPlayer(text)
		if target == nil {
			return nil, fmt.Errorf("玩家不在线：%s", text)
		}
		return []*session{target}, nil
	}
	if len(text) < 2 {
		return nil, fmt.Errorf("目标选择器无效")
	}
	kind := text[1]
	if kind == 'e' {
		return nil, fmt.Errorf("此命令路径只支持玩家目标；实体目标由实体命令解析器处理")
	}
	rest := text[2:]
	if rest != "" && !strings.HasPrefix(rest, "[") {
		return nil, fmt.Errorf("目标选择器无效：%s", text)
	}
	var (
		limit    = -1
		sortMode string
		minDist  = 0.0
		maxDist  = math.Inf(1)
		nameOnly string
	)
	if strings.HasPrefix(rest, "[") {
		if !strings.HasSuffix(rest, "]") {
			return nil, fmt.Errorf("目标选择器缺少 ]")
		}
		options := rest[1 : len(rest)-1]
		if strings.TrimSpace(options) != "" {
			for _, option := range strings.Split(options, ",") {
				option = strings.TrimSpace(option)
				key, value, ok := strings.Cut(option, "=")
				if !ok {
					return nil, fmt.Errorf("目标选择器选项无效：%s", option)
				}
				key = strings.ToLower(strings.TrimSpace(key))
				value = strings.TrimSpace(value)
				switch key {
				case "limit":
					parsed, err := strconv.Atoi(value)
					if err != nil || parsed <= 0 {
						return nil, fmt.Errorf("limit 必须是正整数")
					}
					limit = parsed
				case "sort":
					switch strings.ToLower(value) {
					case "nearest", "furthest", "random":
						sortMode = strings.ToLower(value)
					default:
						return nil, fmt.Errorf("sort 只能是 nearest/furthest/random")
					}
				case "distance":
					lower, upper, err := parseSelectorDistance(value)
					if err != nil {
						return nil, err
					}
					minDist, maxDist = lower, upper
				case "type":
					if !strings.EqualFold(value, "player") {
						return nil, fmt.Errorf("当前只支持 type=player")
					}
				case "name":
					nameOnly = strings.Trim(value, `"'`)
				default:
					return nil, fmt.Errorf("暂不支持目标选择器选项：%s", key)
				}
			}
		}
	}

	candidates := s.playerSnapshot()
	joined := make([]*session, 0, len(candidates))
	for _, candidate := range candidates {
		if candidate != nil && candidate.isJoined() && !candidate.isDead() {
			joined = append(joined, candidate)
		}
	}
	filtered := joined[:0]
	for _, candidate := range joined {
		if nameOnly != "" && !strings.EqualFold(candidate.name, nameOnly) {
			continue
		}
		sx, sy, sz := source.x, source.y, source.z
		cx, cy, cz, _, _ := candidate.playerPosition()
		distance := math.Hypot(math.Hypot(cx-sx, cy-sy), cz-sz)
		if kind == 'p' || kind == 'r' || !math.IsInf(maxDist, 1) || minDist > 0 {
			if candidate.dimensionID() != source.dim {
				continue
			}
		}
		if distance < minDist || distance > maxDist {
			continue
		}
		filtered = append(filtered, candidate)
	}
	joined = filtered

	nearest := func(a, b *session) bool {
		ax, ay, az, _, _ := a.playerPosition()
		bx, by, bz, _, _ := b.playerPosition()
		return math.Hypot(math.Hypot(ax-source.x, ay-source.y), az-source.z) < math.Hypot(math.Hypot(bx-source.x, by-source.y), bz-source.z)
	}
	if sortMode == "" {
		switch kind {
		case 'p':
			sortMode = "nearest"
		case 'r':
			sortMode = "random"
		}
	}
	sort.SliceStable(joined, func(i, j int) bool {
		switch sortMode {
		case "nearest":
			return nearest(joined[i], joined[j])
		case "furthest":
			return nearest(joined[j], joined[i])
		case "random":
			return false
		default:
			return strings.ToLower(joined[i].name) < strings.ToLower(joined[j].name)
		}
	})

	switch kind {
	case 's':
		found := false
		for _, candidate := range joined {
			if candidate == sourceSession {
				joined = []*session{candidate}
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		limit = 1
	case 'p':
		if limit < 0 {
			limit = 1
		}
	case 'r':
		if limit < 0 {
			limit = 1
		}
	case 'a':
	default:
		return nil, fmt.Errorf("未知目标选择器：@%c", kind)
	}
	if sortMode == "random" && len(joined) > 1 {
		rand.Shuffle(len(joined), func(i, j int) { joined[i], joined[j] = joined[j], joined[i] })
	}
	if limit >= 0 && len(joined) > limit {
		joined = joined[:limit]
	}
	if len(joined) == 0 {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	return joined, nil
}

// parseSelectorDistance 解析 distance=..N、N..M、N.. 或 N。
func parseSelectorDistance(text string) (float64, float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, 0, fmt.Errorf("distance 不能为空")
	}
	parse := func(raw string) (float64, error) {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			return 0, nil
		}
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, fmt.Errorf("distance 无效：%s", raw)
		}
		return value, nil
	}
	if strings.HasPrefix(text, "..") {
		upper, err := parse(text[2:])
		if err != nil {
			return 0, 0, err
		}
		return 0, upper, nil
	}
	if strings.Contains(text, "..") {
		parts := strings.SplitN(text, "..", 2)
		lower, err := parse(parts[0])
		if err != nil {
			return 0, 0, err
		}
		upper := math.Inf(1)
		if parts[1] != "" {
			upper, err = parse(parts[1])
			if err != nil {
				return 0, 0, err
			}
		}
		if lower > upper {
			return 0, 0, fmt.Errorf("distance 下界不能大于上界")
		}
		return lower, upper, nil
	}
	value, err := parse(text)
	if err != nil {
		return 0, 0, err
	}
	return value, value, nil
}

// findCommandTarget 解析必须恰好一个玩家的目标参数。
func (s *Server) findCommandTarget(source *session, text string) (*session, error) {
	return s.findCommandTargetFrom(source, commandSourceForSession(source), text)
}

func (s *Server) findCommandTargetFrom(source *session, sourceContext commandSource, text string) (*session, error) {
	targets, err := s.resolveCommandTargetsFrom(source, sourceContext, text)
	if err != nil {
		return nil, err
	}
	if len(targets) != 1 {
		return nil, fmt.Errorf("目标选择器匹配了 %d 名玩家，但这里只允许一个", len(targets))
	}
	return targets[0], nil
}

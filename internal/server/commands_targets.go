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
// [type=player]、[name=玩家名]、[tag=标签或!标签]、[team=队伍或!队伍]、
// [scores=...] 与顶层 [nbt={...}] 过滤。@e 由
// resolveCommandEntities 处理；
// 本函数只负责玩家目标，因此遇到 @e 会返回明确错误。
func (s *Server) resolveCommandTargets(source *session, text string) ([]*session, error) {
	return s.resolveCommandTargetsFrom(source, commandSourceForSession(source), text)
}

// parseCommandGameModeOption 解析 gamemode 选择器选项（支持 ! 取反）。
func parseCommandGameModeOption(value string) (uint8, bool, error) {
	spec := strings.ToLower(strings.TrimSpace(value))
	negate := false
	if strings.HasPrefix(spec, "!") {
		negate = true
		spec = strings.TrimSpace(strings.TrimPrefix(spec, "!"))
	}
	var id uint8
	switch spec {
	case "survival", "0":
		id = uint8(0)
	case "creative", "1":
		id = uint8(1)
	case "adventure", "2":
		id = uint8(2)
	case "spectator", "3":
		id = uint8(3)
	default:
		return 0, false, fmt.Errorf("gamemode 只能是 survival/creative/adventure/spectator 或 0..3")
	}
	return id, negate, nil
}

func commandGameModeMatches(actual uint8, id uint8, negate bool) bool {
	if negate {
		return actual != id
	}
	return actual == id
}

func parseCommandLevelOption(value string) (float64, float64, error) {
	lower, upper, err := parseSelectorDistance(value)
	if err != nil || lower < 0 {
		return 0, 0, fmt.Errorf("level 选择器无效：%s", value)
	}
	return lower, upper, nil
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
		limit         = -1
		sortMode      string
		minDist       = 0.0
		maxDist       = math.Inf(1)
		nameOnly      string
		tagOnly       string
		teamOnly      string
		scoresOnly    string
		scoresFilter  map[string]string
		scoresEnabled bool
		nbtOnly       string
		nbtFilter     map[string]string
		nbtEnabled    bool
		gameModeValue uint8
		gameModeSet   bool
		gameModeNeg   bool
		minLevel      = math.Inf(-1)
		maxLevel      = math.Inf(1)
		levelEnabled  bool
	)
	var spatial selectorSpatial
	spatial.init(source.x, source.y, source.z)
	if strings.HasPrefix(rest, "[") {
		if !strings.HasSuffix(rest, "]") {
			return nil, fmt.Errorf("目标选择器缺少 ]")
		}
		options := rest[1 : len(rest)-1]
		if r1101TrimSpaceASCII(options) != "" {
			optionCount := 0
			for pos := 0; pos <= len(options); {
				option, next := r1410NextTopLevel(options, ',', pos)
				optionCount++
				if optionCount > 64 {
					return nil, fmt.Errorf("目标选择器选项过多")
				}
				key, value, ok := strings.Cut(option, "=")
				if !ok {
					return nil, fmt.Errorf("目标选择器选项无效：%s", option)
				}
				key = r1101LowerASCII(r1101TrimSpaceASCII(key))
				value = r1101TrimSpaceASCII(value)
				switch key {
				case "limit":
					parsed, err := strconv.Atoi(value)
					if err != nil || parsed <= 0 {
						return nil, fmt.Errorf("limit 必须是正整数")
					}
					limit = parsed
				case "sort":
					lowerVal := r1101LowerASCII(value)
					switch lowerVal {
					case "nearest", "furthest", "random":
						sortMode = lowerVal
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
				case "tag":
					tagOnly = strings.Trim(value, `"'`)
				case "team":
					teamOnly = strings.Trim(value, `"'`)
				case "scores":
					scoresOnly = value
				case "x", "y", "z", "dx", "dy", "dz":
					if err := spatial.set(key, value); err != nil {
						return nil, err
					}
				case "nbt":
					nbtOnly = value
				case "gamemode":
					id, negate, err := parseCommandGameModeOption(value)
					if err != nil {
						return nil, err
					}
					gameModeValue, gameModeNeg, gameModeSet = id, negate, true
				case "level":
					lower, upper, err := parseCommandLevelOption(value)
					if err != nil {
						return nil, err
					}
					minLevel, maxLevel, levelEnabled = lower, upper, true
				default:
					return nil, fmt.Errorf("暂不支持目标选择器选项：%s", key)
				}
				if next < 0 {
					break
				}
				pos = next
			}
		}
	}
	if scoresOnly != "" {
		var ok bool
		scoresFilter, ok = parseCommandScoresFilter(scoresOnly)
		if !ok {
			return nil, fmt.Errorf("scores 选择器无效：%s", scoresOnly)
		}
		scoresEnabled = true
	}
	if nbtOnly != "" {
		var err error
		nbtFilter, err = parseCommandNBTFilter(nbtOnly)
		if err != nil {
			return nil, fmt.Errorf("nbt 选择器无效：%w", err)
		}
		nbtEnabled = true
	}

	sx, sy, sz := source.x, source.y, source.z
	needDim := kind == 'p' || kind == 'r' || !math.IsInf(maxDist, 1) || minDist > 0
	minDistSq := minDist * minDist
	maxDistSq := maxDist * maxDist
	if kind == 's' {
		if sourceSession == nil || !sourceSession.isJoined() || sourceSession.isDead() {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if nameOnly != "" && !commandNameMatches(sourceSession.name, nameOnly) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if needDim && sourceSession.dimensionID() != source.dim {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if gameModeSet && !commandGameModeMatches(sourceSession.gameModeID(), gameModeValue, gameModeNeg) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if levelEnabled {
			_, level, _ := sourceSession.experienceStatus()
			if float64(level) < minLevel || float64(level) > maxLevel {
				return nil, fmt.Errorf("命令执行者不在目标集合中")
			}
		}
		if tagOnly != "" && !commandTagMatches(s.entityTagsOf(sourceSession.uuid), tagOnly) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if teamOnly != "" && !commandTeamMatches(s.commandEntityTeam(sourceSession.name), teamOnly) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		cx, cy, cz, _, _ := sourceSession.playerPosition()
		if !spatial.contains(cx, cy, cz) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		dx, dy, dz := cx-sx, cy-sy, cz-sz
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq < minDistSq || distanceSq > maxDistSq {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if scoresEnabled && !s.commandScoresMatchParsed(sourceSession.name, scoresFilter) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		if nbtEnabled && !commandNBTMatches(s.commandEntityData(snapshotPlayerEntity(sourceSession)), nbtFilter) {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		return []*session{sourceSession}, nil
	}
	candidates := s.playerSnapshot()
	if sortMode == "" {
		switch kind {
		case 'p':
			sortMode = "nearest"
		case 'r':
			sortMode = "random"
		}
	}
	wantDistSort := sortMode == "nearest" || sortMode == "furthest"
	type distCandidate struct {
		player *session
		distSq float64
	}
	var (
		joined     []*session
		distJoined []distCandidate
	)
	if wantDistSort {
		distJoined = make([]distCandidate, 0, len(candidates))
	} else {
		joined = make([]*session, 0, len(candidates))
	}
	for _, candidate := range candidates {
		if candidate == nil || !candidate.isJoined() || candidate.isDead() {
			continue
		}
		if nameOnly != "" && !commandNameMatches(candidate.name, nameOnly) {
			continue
		}
		if needDim && candidate.dimensionID() != source.dim {
			continue
		}
		if gameModeSet && !commandGameModeMatches(candidate.gameModeID(), gameModeValue, gameModeNeg) {
			continue
		}
		if levelEnabled {
			_, level, _ := candidate.experienceStatus()
			if float64(level) < minLevel || float64(level) > maxLevel {
				continue
			}
		}
		if tagOnly != "" && !commandTagMatches(s.entityTagsOf(candidate.uuid), tagOnly) {
			continue
		}
		if teamOnly != "" && !commandTeamMatches(s.commandEntityTeam(candidate.name), teamOnly) {
			continue
		}
		cx, cy, cz, _, _ := candidate.playerPosition()
		if !spatial.contains(cx, cy, cz) {
			continue
		}
		dx, dy, dz := cx-sx, cy-sy, cz-sz
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq < minDistSq || distanceSq > maxDistSq {
			continue
		}
		if scoresEnabled && !s.commandScoresMatchParsed(candidate.name, scoresFilter) {
			continue
		}
		if nbtEnabled && !commandNBTMatches(s.commandEntityData(snapshotPlayerEntity(candidate)), nbtFilter) {
			continue
		}
		if wantDistSort {
			distJoined = append(distJoined, distCandidate{player: candidate, distSq: distanceSq})
		} else {
			joined = append(joined, candidate)
		}
	}

	if kind == 's' {
		var matched *session
		if wantDistSort {
			for _, dc := range distJoined {
				if dc.player == sourceSession {
					matched = dc.player
					break
				}
			}
		} else {
			for _, candidate := range joined {
				if candidate == sourceSession {
					matched = candidate
					break
				}
			}
		}
		if matched == nil {
			return nil, fmt.Errorf("命令执行者不在目标集合中")
		}
		return []*session{matched}, nil
	}

	switch kind {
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

	if wantDistSort {
		if len(distJoined) == 0 {
			return nil, fmt.Errorf("没有匹配的目标")
		}
		if limit == 1 && len(distJoined) > 1 {
			best := distJoined[0]
			if sortMode == "nearest" {
				for _, dc := range distJoined[1:] {
					if dc.distSq < best.distSq {
						best = dc
					}
				}
			} else {
				for _, dc := range distJoined[1:] {
					if dc.distSq > best.distSq {
						best = dc
					}
				}
			}
			return []*session{best.player}, nil
		}
		if len(distJoined) > 1 {
			if sortMode == "nearest" {
				sort.SliceStable(distJoined, func(i, j int) bool {
					return distJoined[i].distSq < distJoined[j].distSq
				})
			} else {
				sort.SliceStable(distJoined, func(i, j int) bool {
					return distJoined[i].distSq > distJoined[j].distSq
				})
			}
		}
		outLen := len(distJoined)
		if limit >= 0 && outLen > limit {
			outLen = limit
		}
		joined = make([]*session, outLen)
		for i := 0; i < outLen; i++ {
			joined[i] = distJoined[i].player
		}
		return joined, nil
	}

	if len(joined) == 0 {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if sortMode == "random" {
		if len(joined) > 1 {
			rand.Shuffle(len(joined), func(i, j int) { joined[i], joined[j] = joined[j], joined[i] })
		}
	} else if len(joined) > 1 {
		sort.SliceStable(joined, func(i, j int) bool {
			return compareNamesCaseInsensitive(joined[i].name, joined[j].name) < 0
		})
	}
	if limit >= 0 && len(joined) > limit {
		joined = joined[:limit]
	}
	return joined, nil
}

// compareNamesCaseInsensitive compares two player names case-insensitively.
// Fast zero-alloc path for pure ASCII names; falls back to strings.ToLower for non-ASCII.
func compareNamesCaseInsensitive(a, b string) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		ca, cb := a[i], b[i]
		if ca >= 0x80 || cb >= 0x80 {
			la, lb := strings.ToLower(a), strings.ToLower(b)
			if la < lb {
				return -1
			}
			if la > lb {
				return 1
			}
			return 0
		}
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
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
	if idx := strings.Index(text, ".."); idx >= 0 {
		lower, err := parse(text[:idx])
		if err != nil {
			return 0, 0, err
		}
		upper := math.Inf(1)
		if rest := text[idx+2:]; rest != "" {
			upper, err = parse(rest)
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

// selectorSpatial 实现目标选择器 x/y/z 与 dx/dy/dz 范围。
// 坐标支持绝对值和以命令来源为基准的 ~ 相对值；范围端点包含边界。
type selectorSpatial struct {
	x, y, z    float64
	dx, dy, dz float64
	originSet  bool
	sizeSet    bool
}

func (b *selectorSpatial) init(x, y, z float64) {
	b.x, b.y, b.z = x, y, z
}

func (b *selectorSpatial) set(key, value string) error {
	key = strings.ToLower(strings.TrimSpace(key))
	value = strings.TrimSpace(value)
	switch key {
	case "x", "y", "z":
		base := b.x
		if key == "y" {
			base = b.y
		} else if key == "z" {
			base = b.z
		}
		parsed, err := parseSelectorCoordinate(value, base)
		if err != nil {
			return fmt.Errorf("%s 坐标无效：%s", key, value)
		}
		switch key {
		case "x":
			b.x = parsed
		case "y":
			b.y = parsed
		case "z":
			b.z = parsed
		}
		b.originSet = true
	case "dx", "dy", "dz":
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || parsed < 0 || !finiteFloat(parsed) {
			return fmt.Errorf("%s 范围无效：%s", key, value)
		}
		switch key {
		case "dx":
			b.dx = parsed
		case "dy":
			b.dy = parsed
		case "dz":
			b.dz = parsed
		}
		b.sizeSet = true
	default:
		return fmt.Errorf("不支持的空间选项：%s", key)
	}
	return nil
}

func (b selectorSpatial) contains(x, y, z float64) bool {
	if !b.originSet && !b.sizeSet {
		return true
	}
	originX, originY, originZ := b.x, b.y, b.z
	return x >= originX && x <= originX+b.dx &&
		y >= originY && y <= originY+b.dy &&
		z >= originZ && z <= originZ+b.dz
}

func parseSelectorCoordinate(value string, base float64) (float64, error) {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "^") {
		return 0, fmt.Errorf("坐标无效：%s", value)
	}
	if strings.HasPrefix(value, "~") {
		offset := value[1:]
		if offset == "" {
			return base, nil
		}
		number, err := strconv.ParseFloat(offset, 64)
		if err != nil || !finiteFloat(number) {
			return 0, err
		}
		result := base + number
		if !finiteFloat(result) {
			return 0, fmt.Errorf("坐标超出范围：%s", value)
		}
		return result, nil
	}
	number, err := strconv.ParseFloat(value, 64)
	if err != nil || !finiteFloat(number) {
		return 0, err
	}
	return number, nil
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

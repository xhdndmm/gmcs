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

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// commandEntityKind 是命令目标实体的类型。
type commandEntityKind uint8

const (
	commandEntityPlayer commandEntityKind = iota
	commandEntityMob
	commandEntityItem
	commandEntityArrow
	commandEntityXPOrb
	commandEntityVehicle
	commandEntityTNT
	commandEntityFrame
	commandEntityPainting
	commandEntityDragon
	commandEntityCrystal
	commandEntityDisplay
)

const maxSelectorNBTEvaluations = 256

// commandEntity 是实体目标选择器解析后的只读快照。
// 真正修改实体前仍需按 ID 重新检查/加锁（实体可能已被移除）。
type commandEntity struct {
	kind       commandEntityKind
	id         int32
	uuid       [16]byte
	name       string
	typeName   string
	customName string
	dim        world.Dimension
	x, y, z    float64
	yaw        float32
	pitch      float32
	tags       []string
	// server 用于在真正读取 /data 时重新进入 entityMu；选择器阶段
	// 只冻结定位字段，避免为每个候选实体构造完整 SNBT。
	server *Server
	// mobKind/displayKind 在快照时冻结，避免命令线程在锁外读取
	// *mob/*displayEntity 的 Kind 字段。
	mobKind          mobKind
	mobKindKnown     bool
	displayKind      displayKind
	displayKindKnown bool

	player   *session
	mob      *mob
	item     *itemEntity
	arrow    *arrowEntity
	xpOrb    *xpOrb
	vehicle  *vehicle
	tnt      *primedTnt
	frame    *frameEntity
	painting *paintingEntity
	dragon   *dragonEntity
	crystal  *endCrystal
	display  *displayEntity
	// nbtDepth 限制 Passengers 递归深度。
	nbtDepth int
}

func (e commandEntity) isMannequin() bool {
	if e.mobKindKnown {
		return e.mobKind == mobMannequin
	}
	// 兼容测试和 /summon 内部临时构造的命令实体；生产快照始终会设置
	// mobKindKnown。此回退不会用于网络命令读取路径。
	return e.mob != nil && e.mob.Kind == mobMannequin
}

func (e commandEntity) commandDisplayKind() displayKind {
	if e.displayKindKnown {
		return e.displayKind
	}
	if e.display != nil {
		return e.display.Kind
	}
	return displayText
}

func commandNameMatches(actualName, wanted string) bool {
	wanted = r1101TrimSpaceASCII(wanted)
	negate := strings.HasPrefix(wanted, "!")
	if negate {
		wanted = strings.TrimPrefix(wanted, "!")
	}
	match := strings.EqualFold(actualName, wanted)
	if negate {
		return !match
	}
	return match
}

func parseCommandNBTFilter(expression string) (map[string]string, error) {
	expression = r1101TrimSpaceASCII(expression)
	if len(expression) < 2 || expression[0] != '{' || expression[len(expression)-1] != '}' {
		return nil, fmt.Errorf("nbt 必须是复合值")
	}
	return parseSimpleSNBT(expression)
}

func commandNBTMatches(data commandData, filter map[string]string) bool {
	for key, expected := range filter {
		actual, ok := commandDataLookup(data, key)
		if !ok || !commandNBTScalarMatches(actual, expected, 0) {
			return false
		}
	}
	return true
}

// commandNBTScalarMatches 对 compound 做递归子集匹配；数组和标量先保持
// 字符串精确比较。limit 防止畸形输入在命令解析阶段递归过深。
func commandNBTScalarMatches(actual, expected string, depth int) bool {
	if depth > 16 {
		return false
	}
	expected = strings.TrimSpace(expected)
	if len(expected) < 2 || expected[0] != '{' || expected[len(expected)-1] != '}' {
		if actual == expected {
			return true
		}
		// NBT 数值类型后缀（15.5f/7b/3L 等）与无后缀写法等价。
		actualNumber, actualOK := parseDataNumericValue(actual)
		expectedNumber, expectedOK := parseDataNumericValue(expected)
		return actualOK && expectedOK && actualNumber == expectedNumber
	}
	expectedFields, err := parseSimpleSNBT(expected)
	if err != nil {
		return false
	}
	actual = strings.TrimSpace(actual)
	if len(actual) < 2 || actual[0] != '{' || actual[len(actual)-1] != '}' {
		return false
	}
	actualFields, err := parseSimpleSNBT(actual)
	if err != nil {
		return false
	}
	for key, childExpected := range expectedFields {
		childActual, ok := actualFields[key]
		if !ok || !commandNBTScalarMatches(childActual, childExpected, depth+1) {
			return false
		}
	}
	return true
}

func snapshotCommandEntity(server *Server, entity commandEntity) commandEntity {
	entity.server = server
	return entity
}

func (e commandEntity) position() (float64, float64, float64, float32, float32) {
	return e.x, e.y, e.z, e.yaw, e.pitch
}

// resolveCommandEntities 解析 @e（以及 @a/@p/@r/@s）实体目标。
// 当前快照覆盖玩家、生物、掉落物、箭矢、经验球、载具、TNT、展示框、画、
// 末影龙、末地水晶与显示/交互实体；未接入的实体类型不会伪造到 @e。
func (s *Server) resolveCommandEntities(source *session, text string) ([]commandEntity, error) {
	return s.resolveCommandEntitiesFrom(source, commandSourceForSession(source), text)
}

// resolveCommandEntitiesFrom 使用显式命令来源解析实体目标。
func (s *Server) resolveCommandEntitiesFrom(sourceSession *session, source commandSource, text string) ([]commandEntity, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("缺少目标")
	}
	if source.actorEntity != nil && (text == "@s" || strings.HasPrefix(text, "@s[")) {
		entity := *source.actorEntity
		if text == "@s" {
			return []commandEntity{entity}, nil
		}
		rest := text[2:]
		if !strings.HasPrefix(rest, "[") || !strings.HasSuffix(rest, "]") {
			return nil, fmt.Errorf("目标选择器缺少 ]")
		}
		return s.resolveActorEntitySelectorWithSource(entity, source, rest[1:len(rest)-1])
	}
	if !strings.HasPrefix(text, "@") {
		target := s.findJoinedPlayer(text)
		if target == nil {
			return nil, fmt.Errorf("玩家不在线：%s", text)
		}
		out := []commandEntity{snapshotPlayerEntity(target)}
		s.attachCommandEntityTags(out)
		return out, nil
	}
	if len(text) < 2 {
		return nil, fmt.Errorf("目标选择器无效")
	}
	if text[1] != 'e' {
		players, err := s.resolveCommandTargetsFrom(sourceSession, source, text)
		if err != nil {
			return nil, err
		}
		out := make([]commandEntity, 0, len(players))
		for _, player := range players {
			out = append(out, snapshotPlayerEntity(player))
		}
		s.attachCommandEntityTags(out)
		return out, nil
	}
	rest := text[2:]
	if rest != "" && !strings.HasPrefix(rest, "[") {
		return nil, fmt.Errorf("目标选择器无效：%s", text)
	}
	options := ""
	if strings.HasPrefix(rest, "[") {
		if !strings.HasSuffix(rest, "]") {
			return nil, fmt.Errorf("目标选择器缺少 ]")
		}
		options = rest[1 : len(rest)-1]
	}
	var (
		limit         = -1
		sortMode      = "nearest"
		minDist       = 0.0
		maxDist       = math.Inf(1)
		typeName      string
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
		minPitch      = math.Inf(-1)
		maxPitch      = math.Inf(1)
		pitchEnabled  bool
		minYaw        = math.Inf(-1)
		maxYaw        = math.Inf(1)
		yawEnabled    bool
		advFilter     map[string]bool
	)
	var spatial selectorSpatial
	spatial.init(source.x, source.y, source.z)
	if r1101TrimSpaceASCII(options) != "" {
		for pos := 0; pos <= len(options); {
			option, next := r1410NextTopLevel(options, ',', pos)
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
				case "nearest", "furthest", "random", "arbitrary":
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
				typeName = r1101LowerASCII(r1101TrimSpaceASCII(value))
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
			case "x_rotation":
				lower, upper, err := parseSelectorFloatRange(value)
				if err != nil {
					return nil, err
				}
				minPitch, maxPitch, pitchEnabled = lower, upper, true
			case "y_rotation":
				lower, upper, err := parseSelectorFloatRange(value)
				if err != nil {
					return nil, err
				}
				minYaw, maxYaw, yawEnabled = lower, upper, true
			case "advancements":
				parsed, err := parseSelectorAdvancements(value)
				if err != nil {
					return nil, err
				}
				advFilter = parsed
			case "predicate":
				return nil, fmt.Errorf("暂不支持目标选择器选项：predicate")
			default:
				return nil, fmt.Errorf("暂不支持目标选择器选项：%s", key)
			}
			if next < 0 {
				break
			}
			pos = next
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
	entities := s.snapshotCommandEntities()
	wantDistSort := sortMode == "nearest" || sortMode == "furthest"
	type distEntity struct {
		entity commandEntity
		distSq float64
	}
	var (
		filtered     []commandEntity
		distFiltered []distEntity
	)
	if wantDistSort {
		distFiltered = make([]distEntity, 0, len(entities))
	} else {
		filtered = make([]commandEntity, 0, len(entities))
	}
	sx, sy, sz := source.x, source.y, source.z
	minDistSq := minDist * minDist
	maxDistSq := maxDist * maxDist
	nbtEvaluations := 0
	for _, entity := range entities {
		if entity.dim != source.dim {
			continue
		}
		if typeName != "" && !commandEntityTypeMatches(entity, typeName) {
			continue
		}
		if nameOnly != "" {
			actualName := entity.customName
			if entity.kind == commandEntityPlayer {
				actualName = entity.name
			}
			if !commandNameMatches(actualName, nameOnly) {
				continue
			}
		}
		if tagOnly != "" && !commandTagMatches(entity.tags, tagOnly) {
			continue
		}
		if teamOnly != "" && !commandTeamMatches(s.commandEntityTeam(entity.name), teamOnly) {
			continue
		}
		if scoresEnabled && !s.commandScoresMatchParsed(entity.name, scoresFilter) {
			continue
		}
		if pitchEnabled && !matchSelectorAngle(entity.pitch, minPitch, maxPitch) {
			continue
		}
		if yawEnabled && !matchSelectorAngle(entity.yaw, minYaw, maxYaw) {
			continue
		}
		if len(advFilter) > 0 && !matchSelectorAdvancements(entity, advFilter) {
			continue
		}
		if gameModeSet || levelEnabled {
			if entity.kind != commandEntityPlayer || entity.player == nil {
				continue
			}
			if gameModeSet && !commandGameModeMatches(entity.player.gameModeID(), gameModeValue, gameModeNeg) {
				continue
			}
			if levelEnabled {
				_, level, _ := entity.player.experienceStatus()
				if float64(level) < minLevel || float64(level) > maxLevel {
					continue
				}
			}
		}
		if !spatial.contains(entity.x, entity.y, entity.z) {
			continue
		}
		dx, dy, dz := entity.x-sx, entity.y-sy, entity.z-sz
		distanceSq := dx*dx + dy*dy + dz*dz
		if math.IsNaN(distanceSq) || math.IsInf(distanceSq, 0) || math.IsNaN(minDistSq) || math.IsNaN(maxDistSq) || distanceSq < minDistSq || distanceSq > maxDistSq {
			continue
		}
		if nbtEnabled {
			nbtEvaluations++
			if nbtEvaluations > maxSelectorNBTEvaluations {
				return nil, fmt.Errorf("nbt 选择器评估实体数量超出上限：%d", maxSelectorNBTEvaluations)
			}
			if !commandNBTMatches(s.commandEntityData(entity), nbtFilter) {
				continue
			}
		}
		if wantDistSort {
			distFiltered = append(distFiltered, distEntity{entity: entity, distSq: distanceSq})
		} else {
			filtered = append(filtered, entity)
		}
	}
	if wantDistSort {
		if len(distFiltered) == 0 {
			return nil, fmt.Errorf("没有匹配的目标")
		}
		if limit == 1 && len(distFiltered) > 1 {
			best := distFiltered[0]
			if sortMode == "nearest" {
				for _, de := range distFiltered[1:] {
					if de.distSq < best.distSq {
						best = de
					}
				}
			} else {
				for _, de := range distFiltered[1:] {
					if de.distSq > best.distSq {
						best = de
					}
				}
			}
			return []commandEntity{best.entity}, nil
		}
		if len(distFiltered) > 1 {
			if sortMode == "nearest" {
				sort.SliceStable(distFiltered, func(i, j int) bool { return distFiltered[i].distSq < distFiltered[j].distSq })
			} else {
				sort.SliceStable(distFiltered, func(i, j int) bool { return distFiltered[i].distSq > distFiltered[j].distSq })
			}
		}
		outLen := len(distFiltered)
		if limit >= 0 && outLen > limit {
			outLen = limit
		}
		out := make([]commandEntity, outLen)
		for i := 0; i < outLen; i++ {
			out[i] = distFiltered[i].entity
		}
		return out, nil
	}
	entities = filtered
	if sortMode == "random" {
		s.shuffleCommandEntities(entities)
	}
	if limit >= 0 && len(entities) > limit {
		entities = entities[:limit]
	}
	if len(entities) == 0 {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	return entities, nil
}

func (s *Server) shuffleCommandEntities(entities []commandEntity) {
	rand.Shuffle(len(entities), func(i, j int) { entities[i], entities[j] = entities[j], entities[i] })
}

// filterActorEntitySelector 对 /execute as 的非玩家 @s[...] 做单实体过滤。
// 支持与 @e 相同的 distance/type/name/tag/team/scores/x/y/z/dx/dy/dz/nbt/
// gamemode/level 选项；不匹配返回“没有匹配的目标”。
func (s *Server) filterActorEntitySelector(entity commandEntity, options string) ([]commandEntity, error) {
	var (
		typeName      string
		nameOnly      string
		tagOnly       string
		teamOnly      string
		scoresOnly    string
		nbtOnly       string
		gameModeValue uint8
		gameModeSet   bool
		gameModeNeg   bool
		minDist       = 0.0
		maxDist       = math.Inf(1)
		minLevel      = math.Inf(-1)
		maxLevel      = math.Inf(1)
		levelEnabled  bool
		minPitch      = math.Inf(-1)
		maxPitch      = math.Inf(1)
		pitchEnabled  bool
		minYaw        = math.Inf(-1)
		maxYaw        = math.Inf(1)
		yawEnabled    bool
		advFilter     map[string]bool
	)
	var spatial selectorSpatial
	spatial.init(entity.x, entity.y, entity.z)
	if strings.TrimSpace(options) != "" {
		for _, option := range splitTopLevel(options, ',') {
			option = strings.TrimSpace(option)
			key, value, ok := strings.Cut(option, "=")
			if !ok {
				return nil, fmt.Errorf("目标选择器选项无效：%s", option)
			}
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.TrimSpace(value)
			switch key {
			case "distance":
				lower, upper, err := parseSelectorDistance(value)
				if err != nil {
					return nil, err
				}
				minDist, maxDist = lower, upper
			case "type":
				typeName = strings.ToLower(strings.TrimSpace(value))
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
			case "x_rotation":
				lower, upper, err := parseSelectorFloatRange(value)
				if err != nil {
					return nil, err
				}
				minPitch, maxPitch, pitchEnabled = lower, upper, true
			case "y_rotation":
				lower, upper, err := parseSelectorFloatRange(value)
				if err != nil {
					return nil, err
				}
				minYaw, maxYaw, yawEnabled = lower, upper, true
			case "advancements":
				parsed, err := parseSelectorAdvancements(value)
				if err != nil {
					return nil, err
				}
				advFilter = parsed
			case "predicate":
				return nil, fmt.Errorf("暂不支持目标选择器选项：predicate")
			case "limit", "sort":
				// 单实体 @s 上 limit/sort 不改变结果，仅校验语法。
				if key == "limit" {
					parsed, err := strconv.Atoi(value)
					if err != nil || parsed <= 0 {
						return nil, fmt.Errorf("limit 必须是正整数")
					}
				} else {
					switch strings.ToLower(value) {
					case "nearest", "furthest", "random", "arbitrary":
					default:
						return nil, fmt.Errorf("sort 只能是 nearest/furthest/random")
					}
				}
			default:
				return nil, fmt.Errorf("暂不支持目标选择器选项：%s", key)
			}
		}
	}
	if typeName != "" && !commandEntityTypeMatches(entity, typeName) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if nameOnly != "" {
		actualName := entity.customName
		if entity.kind == commandEntityPlayer {
			actualName = entity.name
		}
		if !commandNameMatches(actualName, nameOnly) {
			return nil, fmt.Errorf("没有匹配的目标")
		}
	}
	if tagOnly != "" && !commandTagMatches(entity.tags, tagOnly) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if teamOnly != "" && !commandTeamMatches(s.commandEntityTeam(entity.name), teamOnly) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if scoresOnly != "" {
		filter, ok := parseCommandScoresFilter(scoresOnly)
		if !ok {
			return nil, fmt.Errorf("scores 选择器无效：%s", scoresOnly)
		}
		if !s.commandScoresMatchParsed(entity.name, filter) {
			return nil, fmt.Errorf("没有匹配的目标")
		}
	}
	if nbtOnly != "" {
		filter, err := parseCommandNBTFilter(nbtOnly)
		if err != nil {
			return nil, fmt.Errorf("nbt 选择器无效：%w", err)
		}
		if !commandNBTMatches(s.commandEntityData(entity), filter) {
			return nil, fmt.Errorf("没有匹配的目标")
		}
	}
	if pitchEnabled && !matchSelectorAngle(entity.pitch, minPitch, maxPitch) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if yawEnabled && !matchSelectorAngle(entity.yaw, minYaw, maxYaw) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if len(advFilter) > 0 && !matchSelectorAdvancements(entity, advFilter) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	if gameModeSet || levelEnabled {
		if entity.kind != commandEntityPlayer || entity.player == nil {
			return nil, fmt.Errorf("没有匹配的目标")
		}
		if gameModeSet && !commandGameModeMatches(entity.player.gameModeID(), gameModeValue, gameModeNeg) {
			return nil, fmt.Errorf("没有匹配的目标")
		}
		if levelEnabled {
			_, level, _ := entity.player.experienceStatus()
			if float64(level) < minLevel || float64(level) > maxLevel {
				return nil, fmt.Errorf("没有匹配的目标")
			}
		}
	}
	if !spatial.contains(entity.x, entity.y, entity.z) {
		return nil, fmt.Errorf("没有匹配的目标")
	}
	_ = minDist
	_ = maxDist
	return []commandEntity{entity}, nil
}

// resolveActorEntitySelectorWithSource 封装非玩家 @s[...] 的 distance 过滤：
// distance 以命令来源坐标（source.x/y/z）为基准。
func (s *Server) resolveActorEntitySelectorWithSource(entity commandEntity, source commandSource, options string) ([]commandEntity, error) {
	if err := validateActorSelectorDistance(entity, source, options); err != nil {
		return nil, err
	}
	return s.filterActorEntitySelector(entity, options)
}

func validateActorSelectorDistance(entity commandEntity, source commandSource, options string) error {
	if r1101TrimSpaceASCII(options) == "" {
		return nil
	}
	for pos := 0; pos <= len(options); {
		option, next := r1410NextTopLevel(options, ',', pos)
		key, value, ok := strings.Cut(option, "=")
		if ok && strings.EqualFold(r1101TrimSpaceASCII(key), "distance") {
			lower, upper, err := parseSelectorDistance(r1101TrimSpaceASCII(value))
			if err != nil {
				return err
			}
			dx, dy, dz := entity.x-source.x, entity.y-source.y, entity.z-source.z
			distanceSq := dx*dx + dy*dy + dz*dz
			minDistSq := lower * lower
			maxDistSq := upper * upper
			if math.IsNaN(distanceSq) || math.IsInf(distanceSq, 0) || math.IsNaN(minDistSq) || math.IsNaN(maxDistSq) || distanceSq < minDistSq || distanceSq > maxDistSq {
				return fmt.Errorf("没有匹配的目标")
			}
		}
		if next < 0 {
			break
		}
		pos = next
	}
	return nil
}

func r2110NormalizeSelectorType(wanted string) (normalized string, negate bool) {
	wanted = toLowerIfNeeded(r1101TrimSpaceASCII(wanted))
	if strings.HasPrefix(wanted, "!") {
		negate = true
		wanted = wanted[1:]
	}
	if wanted == "" {
		return "", negate
	}
	if strings.IndexByte(wanted, ':') < 0 {
		switch wanted {
		case "player":
			wanted = "minecraft:player"
		case "item":
			wanted = "minecraft:item"
		default:
			wanted = "minecraft:" + wanted
		}
	}
	return wanted, negate
}

func commandEntityTypeMatches(entity commandEntity, wanted string) bool {
	normalized, negate := r2110NormalizeSelectorType(wanted)
	if normalized == "" {
		return false
	}
	match := strings.EqualFold(entity.typeName, normalized)
	if negate {
		return !match
	}
	return match
}

// snapshotCommandEntities 在 entityMu 下复制生物/掉落物字段；玩家通过已有快照读取。
func (s *Server) snapshotCommandEntities() []commandEntity {
	out := make([]commandEntity, 0, 32)
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		out = append(out, snapshotPlayerEntity(player))
	}
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead {
			continue
		}
		entity := commandEntity{
			kind: commandEntityMob, id: m.ID, uuid: m.UUID,
			name: mobKinds[m.Kind].name, typeName: mobKinds[m.Kind].name,
			customName: m.CustomName,
			dim:        m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch, mob: m,
			mobKind: m.Kind, mobKindKnown: true,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	if s.itemsEnabled {
		for _, e := range s.items {
			if e == nil {
				continue
			}
			name := "minecraft:item"
			if itemName, ok := registry.ItemName(e.Stack.ItemID); ok {
				name = itemName
			}
			entity := commandEntity{
				kind: commandEntityItem, id: e.ID, uuid: e.UUID,
				name: name, typeName: "minecraft:item",
				dim: e.Dim, x: e.X, y: e.Y, z: e.Z, item: e,
			}
			out = append(out, snapshotCommandEntity(s, entity))
		}
	}
	if s.arrowsEnabled {
		for _, a := range s.arrows {
			if a == nil {
				continue
			}
			typeName := "minecraft:arrow"
			if a.TypeID != 0 {
				if name, ok := registry.StaticEntryName("minecraft:entity_type", a.TypeID); ok {
					typeName = name
				}
			}
			entity := commandEntity{
				kind: commandEntityArrow, id: a.ID, uuid: a.UUID,
				name: typeName, typeName: typeName,
				dim: a.Dim, x: a.X, y: a.Y, z: a.Z, arrow: a,
			}
			out = append(out, snapshotCommandEntity(s, entity))
		}
	}
	if s.xpOrbsEnabled {
		for _, orb := range s.xpOrbs {
			if orb == nil {
				continue
			}
			entity := commandEntity{
				kind: commandEntityXPOrb, id: orb.ID, uuid: orb.UUID,
				name: "minecraft:experience_orb", typeName: "minecraft:experience_orb",
				dim: orb.Dim, x: orb.X, y: orb.Y, z: orb.Z, xpOrb: orb,
			}
			out = append(out, snapshotCommandEntity(s, entity))
		}
	}
	for _, v := range s.vehicles {
		if v == nil {
			continue
		}
		name := vehicleEntityName(v.ItemName)
		entity := commandEntity{
			kind: commandEntityVehicle, id: v.ID, uuid: v.UUID,
			name: name, typeName: "minecraft:" + strings.TrimPrefix(name, "minecraft:"),
			dim: v.Dim, x: v.X, y: v.Y, z: v.Z, yaw: v.Yaw, pitch: v.Pitch, vehicle: v,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	if s.tntsEnabled {
		for _, t := range s.tnts {
			if t == nil {
				continue
			}
			entity := commandEntity{
				kind: commandEntityTNT, id: t.ID, uuid: t.UUID,
				name: "minecraft:tnt", typeName: "minecraft:tnt",
				dim: t.Dim, x: t.X, y: t.Y, z: t.Z, tnt: t,
			}
			out = append(out, snapshotCommandEntity(s, entity))
		}
	}
	for _, frame := range s.frames {
		if frame == nil {
			continue
		}
		entity := commandEntity{
			kind: commandEntityFrame, id: frame.ID, uuid: frame.UUID,
			name: "minecraft:item_frame", typeName: "minecraft:item_frame",
			dim: frame.Dim, x: frame.X, y: frame.Y, z: frame.Z, frame: frame,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	for _, painting := range s.paintings {
		if painting == nil {
			continue
		}
		entity := commandEntity{
			kind: commandEntityPainting, id: painting.ID, uuid: painting.UUID,
			name: "minecraft:painting", typeName: "minecraft:painting",
			dim: painting.Dim, x: painting.X, y: painting.Y, z: painting.Z, painting: painting,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	if s.dragon != nil && !s.dragon.Dead {
		d := s.dragon
		entity := commandEntity{
			kind: commandEntityDragon, id: d.ID, uuid: d.UUID,
			name: "minecraft:ender_dragon", typeName: "minecraft:ender_dragon",
			dim: d.Dim, x: d.X, y: d.Y, z: d.Z, yaw: d.Yaw, dragon: d,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	for _, crystal := range s.dragonCrystals {
		if crystal == nil || crystal.Dead {
			continue
		}
		entity := commandEntity{
			kind: commandEntityCrystal, id: crystal.ID, uuid: crystal.UUID,
			name: "minecraft:end_crystal", typeName: "minecraft:end_crystal",
			dim: crystal.Dim, x: crystal.X, y: crystal.Y, z: crystal.Z, crystal: crystal,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	for _, display := range s.displays {
		if display == nil {
			continue
		}
		name := displayTypeName(display.Kind)
		entity := commandEntity{
			kind: commandEntityDisplay, id: display.ID, uuid: display.UUID,
			name: name, typeName: name,
			dim: display.Dim, x: display.X, y: display.Y, z: display.Z, display: display,
			displayKind: display.Kind, displayKindKnown: true,
		}
		out = append(out, snapshotCommandEntity(s, entity))
	}
	s.entityMu.Unlock()
	s.attachCommandEntityTags(out)
	return out
}

func (s *Server) attachCommandEntityTags(entities []commandEntity) {
	for i := range entities {
		entities[i].tags = s.entityTagsOf(entities[i].uuid)
	}
}

func snapshotPlayerEntity(player *session) commandEntity {
	x, y, z, yaw, pitch := player.playerPosition()
	return commandEntity{
		kind: commandEntityPlayer, id: player.entityID, uuid: player.uuid,
		name: player.name, typeName: "minecraft:player",
		dim: player.dimensionID(), x: x, y: y, z: z, yaw: yaw, pitch: pitch, player: player,
		server: player.server,
	}
}

// killCommandEntity 对实体目标执行 /kill：玩家走正常死亡流程，
// 生物结算伤害与战利品，掉落物直接移除。
func (s *Server) killCommandEntity(entity commandEntity) bool {
	switch entity.kind {
	case commandEntityPlayer:
		if entity.player == nil || entity.player.isDead() {
			return false
		}
		x, y, z, _, _ := entity.player.playerPosition()
		position := [3]float64{x, y, z}
		return s.damagePlayer(entity.player, 1e6, "an operator", 0, s.mobAttackDamageTypeID, &position)
	case commandEntityMob:
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob || m.Dead {
			s.entityMu.Unlock()
			return false
		}
		if m.Kind == mobMannequin {
			delete(s.mobs, entity.id)
			dim, x, z := m.Dim, m.X, m.Z
			s.entityMu.Unlock()
			s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{entity.id}),
				x, z, s.playerSnapshot())
			return true
		}
		m.HurtCooldown = 0
		wasInvulnerable := m.Invulnerable
		m.Invulnerable = false
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		ok := s.damageMob(m, 1e9, s.mobAttackDamageTypeID, &env)
		m.Invulnerable = wasInvulnerable
		s.entityMu.Unlock()
		if !ok {
			return false
		}
		players := s.playerSnapshot()
		for _, packet := range env.packets {
			s.broadcastToNearby(env.dim, packet, env.x, env.z, players)
		}
		if env.drop {
			s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
		return true
	case commandEntityItem:
		s.entityMu.Lock()
		e := s.items[entity.id]
		if e == nil || e != entity.item {
			s.entityMu.Unlock()
			return false
		}
		delete(s.items, entity.id)
		s.entityMu.Unlock()
		s.broadcastToNearby(entity.dim, protocol.EncodeRemoveEntities([]int32{entity.id}), entity.x, entity.z, s.playerSnapshot())
		return true
	case commandEntityArrow:
		s.entityMu.Lock()
		a := s.arrows[entity.id]
		if a == nil || a != entity.arrow {
			s.entityMu.Unlock()
			return false
		}
		delete(s.arrows, entity.id)
		s.entityMu.Unlock()
		s.broadcastToNearby(entity.dim, protocol.EncodeRemoveEntities([]int32{entity.id}), entity.x, entity.z, s.playerSnapshot())
		return true
	case commandEntityXPOrb:
		s.entityMu.Lock()
		orb := s.xpOrbs[entity.id]
		if orb == nil || orb != entity.xpOrb {
			s.entityMu.Unlock()
			return false
		}
		delete(s.xpOrbs, entity.id)
		s.entityMu.Unlock()
		s.broadcastToNearby(entity.dim, protocol.EncodeRemoveEntities([]int32{entity.id}), entity.x, entity.z, s.playerSnapshot())
		return true
	case commandEntityVehicle:
		s.entityMu.Lock()
		v := s.vehicles[entity.id]
		if v == nil || v != entity.vehicle {
			s.entityMu.Unlock()
			return false
		}
		passenger := v.Passenger
		if passenger != nil {
			passenger.mountedVehicle.Store(0)
			v.Passenger = nil
		}
		itemName := v.ItemName
		storage := append([]item.Stack(nil), v.Storage...)
		dim, x, y, z := v.Dim, v.X, v.Y, v.Z
		delete(s.vehicles, entity.id)
		s.entityMu.Unlock()
		if passenger != nil {
			passenger.setPlayerPosition(x, y+0.7, z, passenger.pitchOrZero(), 0)
			passenger.resyncPosition()
		}
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{entity.id}), x, z, s.playerSnapshot())
		if base, err := item.FromName(itemName, 1); err == nil {
			s.spawnItem(dim, base, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
		for _, stack := range storage {
			if !stack.IsEmpty() {
				s.spawnItem(dim, stack, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
			}
		}
		return true
	case commandEntityTNT:
		s.entityMu.Lock()
		t := s.tnts[entity.id]
		if t == nil || t != entity.tnt {
			s.entityMu.Unlock()
			return false
		}
		delete(s.tnts, entity.id)
		s.entityMu.Unlock()
		s.broadcastToNearby(entity.dim, protocol.EncodeRemoveEntities([]int32{entity.id}), entity.x, entity.z, s.playerSnapshot())
		return true
	case commandEntityFrame:
		s.entityMu.Lock()
		f := s.frames[entity.id]
		if f == nil || f != entity.frame {
			s.entityMu.Unlock()
			return false
		}
		itemID, dim, x, y, z := f.ItemID, f.Dim, f.X, f.Y, f.Z
		delete(s.frames, entity.id)
		s.detachAttachedPassengersLocked(entity.id)
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{entity.id}), x, z, s.playerSnapshot())
		if itemID != 0 {
			if name, ok := registry.ItemName(itemID); ok {
				if stack, err := item.FromName(name, 1); err == nil {
					s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
				}
			}
		}
		return true
	case commandEntityPainting:
		s.entityMu.Lock()
		p := s.paintings[entity.id]
		if p == nil || p != entity.painting {
			s.entityMu.Unlock()
			return false
		}
		delete(s.paintings, entity.id)
		s.removePaintingChunkIndexLocked(p)
		s.detachAttachedPassengersLocked(entity.id)
		s.entityMu.Unlock()
		s.finishPaintingRemoval(p, nil)
		return true
	case commandEntityDragon:
		s.entityMu.Lock()
		d := s.dragon
		if d == nil || d != entity.dragon || d.Dead {
			s.entityMu.Unlock()
			return false
		}
		d.Health = 0
		d.Dead = true
		id, dim, x, z := d.ID, d.Dim, d.X, d.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, protocol.EncodeEntityEvent(id, protocol.EntityEventDeath), x, z, s.playerSnapshot())
		s.broadcastToNearby(dim, protocol.EncodeEntityDestroy([]int32{id}), x, z, s.playerSnapshot())
		return true
	case commandEntityCrystal:
		s.entityMu.Lock()
		c := s.dragonCrystals
		var target *endCrystal
		for _, crystal := range c {
			if crystal != nil && crystal.ID == entity.id && crystal == entity.crystal {
				target = crystal
				break
			}
		}
		s.entityMu.Unlock()
		if target == nil {
			return false
		}
		s.destroyDragonCrystal(target)
		return true
	case commandEntityDisplay:
		s.entityMu.Lock()
		display := s.displays[entity.id]
		if display == nil || display != entity.display {
			s.entityMu.Unlock()
			return false
		}
		delete(s.displays, entity.id)
		s.detachAttachedPassengersLocked(entity.id)
		dim, x, z := display.Dim, display.X, display.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{entity.id}),
			x, z, s.playerSnapshot())
		return true
	}
	return false
}

// teleportCommandEntity 把实体目标传送到指定维度/坐标。
// 非玩家实体跨维度时会从旧维度观察者移除并清除跟踪，下一 tick 由
// tickEntityTracking 在新维度重新下发 Add Entity；末影龙/末地水晶固定在
// 末地、载有玩家的载具不做跨维度直接搬运。
func (s *Server) teleportCommandEntity(entity commandEntity, dim world.Dimension, x, y, z float64, yaw, pitch float32) error {
	if entity.kind == commandEntityPlayer {
		if entity.player == nil {
			return fmt.Errorf("玩家已离线")
		}
		return entity.player.teleportTo(dim, x, y, z, yaw, pitch)
	}
	crossDim := entity.dim != dim
	if crossDim {
		switch entity.kind {
		case commandEntityDragon, commandEntityCrystal:
			return fmt.Errorf("该实体不支持跨维度传送")
		}
	}
	oldDim, oldX, oldZ := entity.dim, entity.x, entity.z
	finish := func(packet []byte) error {
		if crossDim {
			s.untrackEntityEverywhere(entity.id)
			s.broadcastToNearby(oldDim, protocol.EncodeRemoveEntities([]int32{entity.id}),
				oldX, oldZ, s.playerSnapshot())
			return nil
		}
		if packet != nil {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
		return nil
	}
	positionPacket := func() []byte {
		return protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, yaw, pitch, true)
	}
	switch entity.kind {
	case commandEntityMob:
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.Dim = dim
		m.X, m.Y, m.Z = x, y, z
		m.Yaw, m.Pitch = yaw, pitch
		m.PrevX, m.PrevZ = x, z
		m.clearPath()
		m.PathStep = 0
		m.PortalTicks = 0
		s.entityMu.Unlock()
		return finish(positionPacket())
	case commandEntityItem:
		s.entityMu.Lock()
		e := s.items[entity.id]
		if e == nil || e != entity.item {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		e.Dim = dim
		e.X, e.Y, e.Z = x, y, z
		e.VelX, e.VelY, e.VelZ = 0, 0, 0
		e.PortalTicks = 0
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityArrow:
		s.entityMu.Lock()
		a := s.arrows[entity.id]
		if a == nil || a != entity.arrow {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		a.Dim = dim
		a.X, a.Y, a.Z = x, y, z
		a.VelX, a.VelY, a.VelZ = 0, 0, 0
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityXPOrb:
		s.entityMu.Lock()
		orb := s.xpOrbs[entity.id]
		if orb == nil || orb != entity.xpOrb {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		orb.Dim = dim
		orb.X, orb.Y, orb.Z = x, y, z
		orb.VelX, orb.VelY, orb.VelZ = 0, 0, 0
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityVehicle:
		s.entityMu.Lock()
		v := s.vehicles[entity.id]
		if v == nil || v != entity.vehicle {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		if crossDim && v.Passenger != nil {
			s.entityMu.Unlock()
			return fmt.Errorf("载有玩家的载具不支持跨维度传送")
		}
		v.Dim = dim
		v.X, v.Y, v.Z = x, y, z
		v.Yaw, v.Pitch = yaw, pitch
		v.VelX, v.VelY, v.VelZ = 0, 0, 0
		passenger := v.Passenger
		s.entityMu.Unlock()
		if passenger != nil {
			passenger.setPlayerPosition(x, y+0.7, z, yaw, pitch)
			passenger.resyncPosition()
		}
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, yaw, pitch, true))
	case commandEntityTNT:
		s.entityMu.Lock()
		t := s.tnts[entity.id]
		if t == nil || t != entity.tnt {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		t.Dim = dim
		t.X, t.Y, t.Z = x, y, z
		t.VelX, t.VelY, t.VelZ = 0, 0, 0
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityFrame:
		s.entityMu.Lock()
		f := s.frames[entity.id]
		if f == nil || f != entity.frame {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		f.Dim = dim
		f.X, f.Y, f.Z = x, y, z
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityPainting:
		s.entityMu.Lock()
		p := s.paintings[entity.id]
		if p == nil || p != entity.painting {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		p.Dim = dim
		p.X, p.Y, p.Z = x, y, z
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	case commandEntityDisplay:
		s.entityMu.Lock()
		display := s.displays[entity.id]
		if display == nil || display != entity.display {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		display.Dim = dim
		display.X, display.Y, display.Z = x, y, z
		s.entityMu.Unlock()
		return finish(protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true))
	default:
		return fmt.Errorf("不支持的实体类型")
	}
}

// parseSelectorFloatRange 解析浮点范围（例如 -45..45、..90、0..、15），用于 x_rotation / y_rotation。
func parseSelectorFloatRange(raw string) (float64, float64, error) {
	raw = r1101TrimSpaceASCII(raw)
	if raw == "" {
		return 0, 0, fmt.Errorf("范围不能为空")
	}
	if loRaw, hiRaw, ok := strings.Cut(raw, ".."); ok {
		lower := math.Inf(-1)
		upper := math.Inf(1)
		if lo := r1101TrimSpaceASCII(loRaw); lo != "" {
			v, err := strconv.ParseFloat(lo, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, 0, fmt.Errorf("无效下界：%s", loRaw)
			}
			lower = v
		}
		if hi := r1101TrimSpaceASCII(hiRaw); hi != "" {
			v, err := strconv.ParseFloat(hi, 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return 0, 0, fmt.Errorf("无效上界：%s", hiRaw)
			}
			upper = v
		}
		if lower > upper {
			return 0, 0, fmt.Errorf("范围下界大于上界：%s", raw)
		}
		return lower, upper, nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, 0, fmt.Errorf("无效数值：%s", raw)
	}
	return v, v, nil
}

// matchSelectorAngle 判断角度是否在 [lower, upper] 区间内（按 [-180, 180) 归一化）。
func matchSelectorAngle(angle float32, lower, upper float64) bool {
	a := math.Mod(float64(angle)+180, 360)
	if a < 0 {
		a += 360
	}
	a -= 180
	return a >= lower && a <= upper
}

const maxSelectorAdvancementEntries = 64

// parseSelectorAdvancements 解析 advancements={id=true/false,...} 条件。
func parseSelectorAdvancements(raw string) (map[string]bool, error) {
	raw = r1101TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, fmt.Errorf("advancements 必须是花括号对象：%s", raw)
	}
	body := r1101TrimSpaceASCII(raw[1 : len(raw)-1])
	out := make(map[string]bool)
	if body == "" {
		return out, nil
	}
	start := 0
	for start <= len(body) {
		entry, next := r1410NextTopLevel(body, ',', start)
		entry = r1101TrimSpaceASCII(entry)
		if entry != "" {
			if len(out) >= maxSelectorAdvancementEntries {
				return nil, fmt.Errorf("advancements 条件数量超出上限 %d", maxSelectorAdvancementEntries)
			}
			kRaw, vRaw, ok := strings.Cut(entry, "=")
			if !ok {
				return nil, fmt.Errorf("advancements 条目无效：%s", entry)
			}
			id := strings.Trim(r1101TrimSpaceASCII(kRaw), `"'`)
			if strings.IndexByte(id, ':') < 0 {
				id = "minecraft:" + id
			}
			val, err := parseSNBTBool(r1101TrimSpaceASCII(vRaw))
			if err != nil {
				return nil, fmt.Errorf("advancements 值无效：%s", vRaw)
			}
			out[id] = val
		}
		if next < 0 {
			break
		}
		start = next
	}
	return out, nil
}

// matchSelectorAdvancements 校验玩家是否满足 advancements 选择器条件。
func matchSelectorAdvancements(entity commandEntity, filter map[string]bool) bool {
	if len(filter) == 0 {
		return true
	}
	if entity.kind != commandEntityPlayer || entity.player == nil {
		return false
	}
	entity.player.stateMu.Lock()
	defer entity.player.stateMu.Unlock()
	for id, want := range filter {
		done := len(entity.player.advancementProgress[id]) > 0
		if done != want {
			return false
		}
	}
	return true
}

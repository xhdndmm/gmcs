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
)

// commandEntity 是实体目标选择器解析后的只读快照。
// 真正修改实体前仍需按 ID 重新检查/加锁（实体可能已被移除）。
type commandEntity struct {
	kind     commandEntityKind
	id       int32
	uuid     [16]byte
	name     string
	typeName string
	dim      world.Dimension
	x, y, z  float64
	yaw      float32
	pitch    float32

	player *session
	mob    *mob
	item   *itemEntity
}

func (e commandEntity) position() (float64, float64, float64, float32, float32) {
	return e.x, e.y, e.z, e.yaw, e.pitch
}

// resolveCommandEntities 解析 @e（以及 @a/@p/@r/@s）实体目标。
// 当前支持玩家、生物与掉落物；其他实体类型暂不进入 @e 集合。
func (s *Server) resolveCommandEntities(source *session, text string) ([]commandEntity, error) {
	return s.resolveCommandEntitiesFrom(source, commandSourceForSession(source), text)
}

// resolveCommandEntitiesFrom 使用显式命令来源解析实体目标。
func (s *Server) resolveCommandEntitiesFrom(sourceSession *session, source commandSource, text string) ([]commandEntity, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("缺少目标")
	}
	if !strings.HasPrefix(text, "@") {
		target := s.findJoinedPlayer(text)
		if target == nil {
			return nil, fmt.Errorf("玩家不在线：%s", text)
		}
		return []commandEntity{snapshotPlayerEntity(target)}, nil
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
		limit    = -1
		sortMode = "nearest"
		minDist  = 0.0
		maxDist  = math.Inf(1)
		typeName string
		nameOnly string
	)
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
				typeName = strings.ToLower(strings.TrimSpace(value))
			case "name":
				nameOnly = strings.Trim(value, `"'`)
			default:
				return nil, fmt.Errorf("暂不支持目标选择器选项：%s", key)
			}
		}
	}
	entities := s.snapshotCommandEntities()
	filtered := make([]commandEntity, 0, len(entities))
	for _, entity := range entities {
		if entity.dim != source.dim {
			continue
		}
		if typeName != "" && !commandEntityTypeMatches(entity, typeName) {
			continue
		}
		if nameOnly != "" && !strings.EqualFold(entity.name, nameOnly) && !strings.EqualFold(entity.typeName, nameOnly) {
			continue
		}
		sx, sy, sz := source.x, source.y, source.z
		distance := math.Hypot(math.Hypot(entity.x-sx, entity.y-sy), entity.z-sz)
		if distance < minDist || distance > maxDist {
			continue
		}
		filtered = append(filtered, entity)
	}
	entities = filtered
	sx, sy, sz := source.x, source.y, source.z
	distance := func(entity commandEntity) float64 {
		return math.Hypot(math.Hypot(entity.x-sx, entity.y-sy), entity.z-sz)
	}
	switch sortMode {
	case "nearest":
		sort.SliceStable(entities, func(i, j int) bool { return distance(entities[i]) < distance(entities[j]) })
	case "furthest":
		sort.SliceStable(entities, func(i, j int) bool { return distance(entities[i]) > distance(entities[j]) })
	case "random":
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

func commandEntityTypeMatches(entity commandEntity, wanted string) bool {
	wanted = strings.ToLower(strings.TrimSpace(wanted))
	negate := strings.HasPrefix(wanted, "!")
	wanted = strings.TrimPrefix(wanted, "!")
	if wanted == "" {
		return false
	}
	if !strings.Contains(wanted, ":") {
		switch wanted {
		case "player":
			wanted = "minecraft:player"
		case "item":
			wanted = "minecraft:item"
		default:
			wanted = "minecraft:" + wanted
		}
	}
	match := strings.EqualFold(entity.typeName, wanted)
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
		out = append(out, commandEntity{
			kind: commandEntityMob, id: m.ID, uuid: m.UUID,
			name: mobKinds[m.Kind].name, typeName: mobKinds[m.Kind].name,
			dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch, mob: m,
		})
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
			out = append(out, commandEntity{
				kind: commandEntityItem, id: e.ID, uuid: e.UUID,
				name: name, typeName: "minecraft:item",
				dim: e.Dim, x: e.X, y: e.Y, z: e.Z, item: e,
			})
		}
	}
	s.entityMu.Unlock()
	return out
}

func snapshotPlayerEntity(player *session) commandEntity {
	x, y, z, yaw, pitch := player.playerPosition()
	return commandEntity{
		kind: commandEntityPlayer, id: player.entityID, uuid: player.uuid,
		name: player.name, typeName: "minecraft:player",
		dim: player.dimensionID(), x: x, y: y, z: z, yaw: yaw, pitch: pitch, player: player,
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
		m.HurtCooldown = 0
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		ok := s.damageMob(m, 1e9, s.mobAttackDamageTypeID, &env)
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
	}
	return false
}

// teleportCommandEntity 把实体目标传送到指定维度/坐标。
// 非玩家实体只支持同维度传送，避免缺失跨维度实体跟踪。
func (s *Server) teleportCommandEntity(entity commandEntity, dim world.Dimension, x, y, z float64, yaw, pitch float32) error {
	if entity.kind == commandEntityPlayer {
		if entity.player == nil {
			return fmt.Errorf("玩家已离线")
		}
		return entity.player.teleportTo(dim, x, y, z, yaw, pitch)
	}
	if entity.dim != dim {
		return fmt.Errorf("非玩家实体暂不支持跨维度传送")
	}
	switch entity.kind {
	case commandEntityMob:
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		m.X, m.Y, m.Z = x, y, z
		m.Yaw, m.Pitch = yaw, pitch
		m.Path = nil
		m.PathStep = 0
		s.entityMu.Unlock()
		packet := protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, yaw, pitch, true)
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	case commandEntityItem:
		s.entityMu.Lock()
		e := s.items[entity.id]
		if e == nil || e != entity.item {
			s.entityMu.Unlock()
			return fmt.Errorf("实体已不存在")
		}
		e.X, e.Y, e.Z = x, y, z
		e.VelX, e.VelY, e.VelZ = 0, 0, 0
		s.entityMu.Unlock()
		packet := protocol.EncodeEntityPositionSync(entity.id, x, y, z, 0, 0, 0, 0, 0, true)
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	default:
		return fmt.Errorf("不支持的实体类型")
	}
}

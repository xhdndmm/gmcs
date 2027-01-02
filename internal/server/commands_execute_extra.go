//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// execute on <relation>：按当前执行实体解析关系实体，结果与原版一样只替换
// 执行实体（不改变命令来源坐标/维度；这里沿用 as 的 actor 处理）。
func (s *Server) expandExecuteOn(executor *session, contexts []executeContext, relation string) ([]executeContext, error) {
	relation = strings.ToLower(strings.TrimSpace(relation))
	switch relation {
	case "vehicle", "passenger", "passengers", "target", "attacker", "owner", "leasher", "controller", "origin":
	default:
		return nil, fmt.Errorf("未知 execute on 关系：%s（可用：vehicle、passenger、target、attacker、owner、leasher、controller、origin）", relation)
	}
	next := make([]executeContext, 0, len(contexts))
	for _, ctx := range contexts {
		current, ok := s.executeCurrentEntity(ctx, executor)
		if !ok {
			continue
		}
		related := s.executeRelatedEntities(current, relation, ctx.actor, executor)
		for _, entity := range related {
			if len(next) >= maxCommandForkCount {
				return nil, fmt.Errorf("execute on 分支数量超过上限 %d", maxCommandForkCount)
			}
			child := ctx
			if entity.kind == commandEntityPlayer && entity.player != nil {
				child.actor = entity.player
				child.source.actorEntity = nil
			} else {
				entityCopy := entity
				child.source.actorEntity = &entityCopy
			}
			child.source.dim = entity.dim
			next = append(next, child)
		}
	}
	return next, nil
}

func (s *Server) executeCurrentEntity(ctx executeContext, executor *session) (commandEntity, bool) {
	if ctx.source.actorEntity != nil {
		return *ctx.source.actorEntity, true
	}
	if ctx.actor != nil {
		return snapshotPlayerEntity(ctx.actor), true
	}
	if executor != nil {
		return snapshotPlayerEntity(executor), true
	}
	return commandEntity{}, false
}

func (s *Server) executeFindEntityByID(id int32) (commandEntity, bool) {
	if id == 0 {
		return commandEntity{}, false
	}
	for _, entity := range s.snapshotCommandEntities() {
		if entity.id == id {
			return entity, true
		}
	}
	return commandEntity{}, false
}

func (s *Server) executeFindEntityByUUID(uuid [16]byte) (commandEntity, bool) {
	if uuid == [16]byte{} {
		return commandEntity{}, false
	}
	for _, entity := range s.snapshotCommandEntities() {
		if entity.uuid == uuid {
			return entity, true
		}
	}
	return commandEntity{}, false
}

func (s *Server) executeFindPlayerEntity(name string) (commandEntity, bool) {
	if name == "" {
		return commandEntity{}, false
	}
	if player := s.findJoinedPlayer(name); player != nil {
		return snapshotPlayerEntity(player), true
	}
	return commandEntity{}, false
}

// executeRelatedEntities 返回 current 在指定关系下的实体列表；没有关系目标
// 时返回空（原版 fork 会丢弃该分支）。
func (s *Server) executeRelatedEntities(current commandEntity, relation string, fallbacks ...*session) []commandEntity {
	findPlayer := func(name string) (commandEntity, bool) {
		if name == "" {
			return commandEntity{}, false
		}
		if entity, ok := s.executeFindPlayerEntity(name); ok {
			return entity, true
		}
		for _, candidate := range fallbacks {
			if candidate != nil && strings.EqualFold(candidate.name, name) {
				return snapshotPlayerEntity(candidate), true
			}
		}
		return commandEntity{}, false
	}

	switch relation {
	case "vehicle":
		if current.kind == commandEntityPlayer && current.player != nil {
			if id := current.player.mountedVehicle.Load(); id != 0 {
				if entity, ok := s.executeFindEntityByID(id); ok {
					return []commandEntity{entity}
				}
			}
		}
		return nil
	case "passenger", "passengers":
		var result []commandEntity
		switch current.kind {
		case commandEntityVehicle:
			s.entityMu.Lock()
			var passenger *session
			if v := s.vehicles[current.id]; v != nil && v == current.vehicle {
				passenger = v.Passenger
			}
			s.entityMu.Unlock()
			if passenger != nil {
				result = append(result, snapshotPlayerEntity(passenger))
			}
		case commandEntityMob:
			s.entityMu.Lock()
			var passengers [4]*session
			if m := s.mobs[current.id]; m != nil && m == current.mob && !m.Dead {
				passengers = [4]*session{m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4}
			}
			s.entityMu.Unlock()
			for _, passenger := range passengers {
				if passenger != nil {
					result = append(result, snapshotPlayerEntity(passenger))
				}
			}
		}
		return result
	case "controller":
		switch current.kind {
		case commandEntityVehicle:
			s.entityMu.Lock()
			var passenger *session
			if v := s.vehicles[current.id]; v != nil && v == current.vehicle {
				passenger = v.Passenger
			}
			s.entityMu.Unlock()
			if passenger != nil {
				return []commandEntity{snapshotPlayerEntity(passenger)}
			}
		case commandEntityMob:
			s.entityMu.Lock()
			var passenger *session
			if m := s.mobs[current.id]; m != nil && m == current.mob && !m.Dead {
				passenger = m.Passenger
			}
			s.entityMu.Unlock()
			if passenger != nil {
				return []commandEntity{snapshotPlayerEntity(passenger)}
			}
		}
		return nil
	case "target":
		if current.kind == commandEntityMob {
			s.entityMu.Lock()
			var targetName string
			if m := s.mobs[current.id]; m != nil && m == current.mob && !m.Dead {
				targetName = m.TargetName
			}
			s.entityMu.Unlock()
			if entity, ok := findPlayer(targetName); ok {
				return []commandEntity{entity}
			}
		}
		return nil
	case "attacker":
		if current.kind == commandEntityMob {
			s.entityMu.Lock()
			m := s.mobs[current.id]
			var mobID int32
			var playerName string
			if m != nil && !m.Dead && m == current.mob {
				mobID = m.HurtByMobID
				playerName = m.HurtByName
			}
			s.entityMu.Unlock()
			if mobID != 0 {
				if entity, ok := s.executeFindEntityByID(mobID); ok {
					return []commandEntity{entity}
				}
			}
			if entity, ok := findPlayer(playerName); ok {
				return []commandEntity{entity}
			}
		}
		return nil
	case "owner", "origin":
		var ownerName string
		switch current.kind {
		case commandEntityMob:
			s.entityMu.Lock()
			if m := s.mobs[current.id]; m != nil && m == current.mob && !m.Dead && m.Tamed && m.Owner != "" {
				ownerName = m.Owner
			}
			s.entityMu.Unlock()
		case commandEntityArrow:
			s.entityMu.Lock()
			var ownerID int32
			if a := s.arrows[current.id]; a != nil && a == current.arrow {
				ownerID = a.OwnerID
			}
			s.entityMu.Unlock()
			if ownerID != 0 {
				if entity, ok := s.executeFindEntityByID(ownerID); ok {
					if relation == "origin" || entity.kind == commandEntityPlayer {
						return []commandEntity{entity}
					}
				}
			}
		}
		if ownerName != "" {
			if entity, ok := findPlayer(ownerName); ok {
				return []commandEntity{entity}
			}
		}
		return nil
	case "leasher":
		if current.kind == commandEntityMob {
			s.entityMu.Lock()
			var leashHolder [16]byte
			if m := s.mobs[current.id]; m != nil && m == current.mob && !m.Dead {
				leashHolder = m.LeashHolder
			}
			s.entityMu.Unlock()
			if entity, ok := s.executeFindEntityByUUID(leashHolder); ok {
				return []commandEntity{entity}
			}
		}
		return nil
	}
	return nil
}

// executeStoreTarget 是 /execute store 的通用目标：score、entity data 或 bossbar。
type executeStoreTarget struct {
	mode string // result | success
	kind string // score | entity | bossbar

	// score
	holder    string
	objective string

	// block
	blockPos [3]string

	// entity
	entitySelector string
	path           string
	dataType       string
	scale          float64

	// bossbar
	bossbarID    string
	bossbarField string // value | max
}

func clampFloatToInt64(v float64) int64 {
	if v <= float64(math.MinInt64) {
		return math.MinInt64
	}
	if v >= float64(math.MaxInt64) {
		return math.MaxInt64
	}
	return int64(v)
}

func parseExecuteStoreDataValue(value float64, dataType string) (string, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", fmt.Errorf("execute store 数值无效（非有限数）")
	}
	switch strings.ToLower(dataType) {
	case "byte":
		v := max(min(clampFloatToInt64(math.Floor(value)), math.MaxInt8), math.MinInt8)
		return strconv.Itoa(int(v)) + "b", nil
	case "short":
		v := max(min(clampFloatToInt64(math.Floor(value)), math.MaxInt16), math.MinInt16)
		return strconv.Itoa(int(v)) + "s", nil
	case "int":
		v := max(min(clampFloatToInt64(math.Floor(value)), math.MaxInt32), math.MinInt32)
		return strconv.Itoa(int(v)), nil
	case "long":
		v := clampFloatToInt64(math.Floor(value))
		return strconv.FormatInt(v, 10) + "L", nil
	case "float":
		v := float32(value)
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return "", fmt.Errorf("execute store float 数值超出范围")
		}
		return strconv.FormatFloat(float64(v), 'g', -1, 32) + "f", nil
	case "double":
		return strconv.FormatFloat(value, 'g', -1, 64) + "d", nil
	}
	return "", fmt.Errorf("未知 execute store 数据类型：%s（可用：byte、short、int、long、float、double）", dataType)
}

func (s *Server) applyExecuteStore(executor *session, ctx executeContext, store *executeStoreTarget, commandResult commandResult) {
	if store == nil {
		return
	}
	result := executeStoreValue(commandResult, store.mode)
	switch store.kind {
	case "score":
		for _, holder := range s.resolveExecuteStoreScoreHolders(executor, ctx, store.holder, store.objective) {
			s.setExecuteStoreScore(holder, store.objective, result)
		}
	case "bossbar":
		s.customBossMu.Lock()
		bar := s.customBossBars[store.bossbarID]
		if bar != nil {
			value := int32(result)
			if store.bossbarField == "max" {
				if value < 1 {
					value = 1
				}
				bar.max = value
			} else {
				if value < 0 {
					value = 0
				}
				bar.value = value
			}
		}
		s.customBossMu.Unlock()
		s.syncCustomBossBars()
	case "block":
		actor := ctx.actor
		if actor == nil {
			actor = executor
		}
		x, y, z, err := commandBlockPositionFrom(ctx.source, store.blockPos[0], store.blockPos[1], store.blockPos[2])
		if err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			}
			return
		}
		w := s.worldFor(ctx.source.dim)
		if w == nil {
			return
		}
		if !w.ChunkLoaded(x>>4, z>>4) {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
			}
			return
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil || entity.TypeID == 0 {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat("该方块没有可修改的方块实体数据。"))
			}
			return
		}
		value := float64(result)
		if store.mode == "result" {
			value *= store.scale
		}
		nbtValue, err := parseExecuteStoreDataValue(value, store.dataType)
		if err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
			}
			return
		}
		if err := applyBlockEntityField(&entity, store.path, nbtValue, "set"); err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
			}
			return
		}
		if err := w.SetBlockEntity(x, y, z, entity); err != nil && actor != nil {
			actor.tryWrite(protocol.EncodeSystemChat("写入方块实体失败：" + err.Error()))
		}
	case "entity":
		actor := ctx.actor
		if actor == nil {
			actor = executor
		}
		selector := strings.TrimSpace(store.entitySelector)
		var entities []commandEntity
		var err error
		if selector == "@s" {
			if entity, ok := s.executeCurrentEntity(ctx, executor); ok {
				entities = []commandEntity{entity}
			} else {
				err = fmt.Errorf("命令执行者不在目标集合中")
			}
		} else {
			entities, err = s.resolveCommandEntitiesFrom(actor, ctx.source, selector)
		}
		if err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
			}
			return
		}
		if len(entities) != 1 {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat("execute store entity 目标必须是单个实体"))
			}
			return
		}
		value := float64(result)
		if store.mode == "result" {
			value *= store.scale
		}
		nbtValue, err := parseExecuteStoreDataValue(value, store.dataType)
		if err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
			}
			return
		}
		if err := s.setCommandEntityFieldAt(entities[0], store.path, nbtValue, "set", -1); err != nil {
			if actor != nil {
				actor.tryWrite(protocol.EncodeSystemChat(err.Error()))
			}
		}
	}
}

// formatScoreboardEntityUUID 返回原版 Entity.getScoreboardName() 使用的连字符 UUID 字符串。
func formatScoreboardEntityUUID(u [16]byte) string {
	var buf [36]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], u[10:16])
	return string(buf[:])
}

// resolveExecuteStoreScoreHolders 解析 /execute store score 的持有者：
// 支持字面名、通配符 *（当前记分项所有已追踪持有者）与实体选择器（@s/@a/@p/@e 等；
// 玩家使用玩家名，非玩家实体使用规范 UUID 字符串）。
func (s *Server) resolveExecuteStoreScoreHolders(executor *session, ctx executeContext, holderExpr, objective string) []string {
	expr := strings.TrimSpace(holderExpr)
	if expr == "" {
		return nil
	}
	if expr == "*" {
		s.scoreboardMu.Lock()
		entries := s.scores[objective]
		holders := make([]string, 0, len(entries))
		for name := range entries {
			holders = append(holders, name)
		}
		s.scoreboardMu.Unlock()
		return holders
	}
	if !strings.HasPrefix(expr, "@") {
		return []string{expr}
	}
	actor := ctx.actor
	if actor == nil {
		actor = executor
	}
	var entities []commandEntity
	if expr == "@s" {
		if entity, ok := s.executeCurrentEntity(ctx, executor); ok {
			entities = []commandEntity{entity}
		}
	} else {
		resolved, err := s.resolveCommandEntitiesFrom(actor, ctx.source, expr)
		if err == nil {
			entities = resolved
		}
	}
	holders := make([]string, 0, len(entities))
	for _, entity := range entities {
		if entity.kind == commandEntityPlayer {
			if entity.name != "" {
				holders = append(holders, entity.name)
			}
		} else {
			holders = append(holders, formatScoreboardEntityUUID(entity.uuid))
		}
	}
	return holders
}

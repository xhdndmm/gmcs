//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"math"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

const (
	advancementTriggerFallFromHeightName             = "minecraft:fall_from_height"
	advancementTriggerRideEntityInLavaName           = "minecraft:ride_entity_in_lava"
	advancementTriggerAllayDropItemOnBlockName       = "minecraft:allay_drop_item_on_block"
	advancementTriggerAvoidVibrationName             = "minecraft:avoid_vibration"
	advancementTriggerKillMobNearSculkCatalystName   = "minecraft:kill_mob_near_sculk_catalyst"
	advancementTriggerThrownItemPickedUpByPlayerName = "minecraft:thrown_item_picked_up_by_player"
)

// advancementTriggerFallFromHeight 在玩家从高处着陆时求值 minecraft:fall_from_height
// （如 Caves & Cliffs：从世界顶坠落到底部）。
func advancementTriggerFallFromHeight(server *Server, player *session, startX, startY, startZ, endX, endY, endZ float64) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerFallFromHeightName, func(criterion advancementCriterion) bool {
		return advancementDistanceTriggerConditionsMatch(criterion.Conditions, startX, startY, startZ, endX, endY, endZ)
	})
}

// advancementTriggerRideEntityInLava 在玩家骑乘实体穿越熔岩时求值 minecraft:ride_entity_in_lava
// （如 This Boat Has Legs：骑炽足兽在岩浆上移动 50 格）。
func advancementTriggerRideEntityInLava(server *Server, player *session, startX, startY, startZ, endX, endY, endZ float64) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerRideEntityInLavaName, func(criterion advancementCriterion) bool {
		return advancementDistanceTriggerConditionsMatch(criterion.Conditions, startX, startY, startZ, endX, endY, endZ)
	})
}

func advancementDistanceTriggerConditionsMatch(raw json.RawMessage, startX, startY, startZ, endX, endY, endZ float64) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	var cond struct {
		StartPosition *struct {
			Position *struct {
				X json.RawMessage `json:"x"`
				Y json.RawMessage `json:"y"`
				Z json.RawMessage `json:"z"`
			} `json:"position"`
		} `json:"start_position"`
		Distance *struct {
			X          json.RawMessage `json:"x"`
			Y          json.RawMessage `json:"y"`
			Z          json.RawMessage `json:"z"`
			Horizontal json.RawMessage `json:"horizontal"`
			Absolute   json.RawMessage `json:"absolute"`
		} `json:"distance"`
	}
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	if cond.StartPosition != nil && cond.StartPosition.Position != nil {
		pos := cond.StartPosition.Position
		if len(pos.X) > 0 && !advancementPositionAxisMatches(pos.X, startX) {
			return false
		}
		if len(pos.Y) > 0 && !advancementPositionAxisMatches(pos.Y, startY) {
			return false
		}
		if len(pos.Z) > 0 && !advancementPositionAxisMatches(pos.Z, startZ) {
			return false
		}
	}
	if cond.Distance != nil {
		dx := math.Abs(endX - startX)
		dy := math.Abs(startY - endY)
		dz := math.Abs(endZ - startZ)
		if len(cond.Distance.X) > 0 && !advancementPositionAxisMatches(cond.Distance.X, dx) {
			return false
		}
		if len(cond.Distance.Y) > 0 && !advancementPositionAxisMatches(cond.Distance.Y, dy) {
			return false
		}
		if len(cond.Distance.Z) > 0 && !advancementPositionAxisMatches(cond.Distance.Z, dz) {
			return false
		}
		if len(cond.Distance.Horizontal) > 0 && !advancementPositionAxisMatches(cond.Distance.Horizontal, math.Hypot(dx, dz)) {
			return false
		}
		if len(cond.Distance.Absolute) > 0 && !advancementPositionAxisMatches(cond.Distance.Absolute, math.Sqrt(dx*dx+dy*dy+dz*dz)) {
			return false
		}
	}
	return true
}

// advancementTriggerAllayDropItemOnBlock 在悦灵向指定方块（如音符盒）投递物品时求值
// minecraft:allay_drop_item_on_block（如 Birthday Song）。
func advancementTriggerAllayDropItemOnBlock(server *Server, player *session, dim world.Dimension, x, y, z int, state uint16, dropped item.Stack) {
	if server == nil || player == nil {
		return
	}
	blockName, _ := server.blockNameOf(state)
	advancementGrantTriggerMatches(server, player, advancementTriggerAllayDropItemOnBlockName, func(criterion advancementCriterion) bool {
		return advancementAllayDropConditionsMatch(criterion.Conditions, blockName, dropped)
	})
}

func advancementAllayDropConditionsMatch(raw json.RawMessage, blockName string, dropped item.Stack) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if isEmptyAdvancementJSON(trimmed) {
		return true
	}
	var cond struct {
		Location json.RawMessage `json:"location"`
		Block    json.RawMessage `json:"block"`
		Item     json.RawMessage `json:"item"`
	}
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	if len(cond.Location) > 0 {
		if !advancementAllayLocationListMatch(cond.Location, blockName, dropped) {
			return false
		}
	}
	if len(cond.Block) > 0 && !advancementBlockPredicateMatches(cond.Block, blockName) {
		return false
	}
	if len(cond.Item) > 0 && !advancementItemPredicateMatches(cond.Item, dropped) {
		return false
	}
	return true
}

func advancementAllayLocationListMatch(raw json.RawMessage, blockName string, dropped item.Stack) bool {
	trimmed := r1809TrimJSONSpace(raw)
	if len(trimmed) == 0 || (len(trimmed) == 4 && string(trimmed) == "null") {
		return true
	}
	if trimmed[0] != '[' {
		return advancementBlockPredicateMatches(trimmed, blockName)
	}
	var list []struct {
		Condition string          `json:"condition"`
		Predicate json.RawMessage `json:"predicate"`
	}
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return false
	}
	for _, entry := range list {
		switch normalizeAdvancementID(entry.Condition) {
		case "minecraft:location_check":
			var loc struct {
				Block json.RawMessage `json:"block"`
			}
			if err := json.Unmarshal(entry.Predicate, &loc); err != nil {
				return false
			}
			if len(loc.Block) > 0 && !advancementBlockPredicateMatches(loc.Block, blockName) {
				return false
			}
		case "minecraft:match_tool":
			if !advancementItemPredicateMatches(entry.Predicate, dropped) {
				return false
			}
		}
	}
	return true
}

// advancementTriggerAvoidVibration 在玩家潜行经过幽匿感测体/监守者附近避免触发振动时求值
// minecraft:avoid_vibration（如 Sneak 100）。
func advancementTriggerAvoidVibration(server *Server, player *session) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerAvoidVibrationName, func(criterion advancementCriterion) bool {
		return advancementSleptInBedConditionsMatch(criterion.Conditions)
	})
}

// advancementTriggerKillMobNearSculkCatalyst 在幽匿催发体吸收玩家击杀生物的经验时求值
// minecraft:kill_mob_near_sculk_catalyst（如 It Spreads）。
func advancementTriggerKillMobNearSculkCatalyst(server *Server, player *session, victimName string) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerKillMobNearSculkCatalystName, func(criterion advancementCriterion) bool {
		return advancementEntityConditionsMatch(criterion.Conditions, victimName)
	})
}

// advancementTriggerThrownItemPickedUpByPlayer 在玩家拾取由其他实体/玩家投出的物品时求值
// minecraft:thrown_item_picked_up_by_player（如 You've Got a Friend in Me）。
func advancementTriggerThrownItemPickedUpByPlayer(server *Server, player *session, throwerName string, pickedUp item.Stack) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerThrownItemPickedUpByPlayerName, func(criterion advancementCriterion) bool {
		return advancementEntityItemConditionsMatch(criterion.Conditions, throwerName, false, pickedUp)
	})
}

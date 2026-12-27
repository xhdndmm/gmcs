//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"sync/atomic"
)

// 游戏规则（GameRules）的最小可用子集。规则名与 1.21.11 客户端一致；
// 数值/默认值来自原版 GameRules 类（布尔规则默认 true/false，
// fire_spread_radius_around_player 默认 128，-1 表示不限制）。
//
// 这些规则存放在 level.json 的 gamerules 字段中，与 gmcs 的世界时间/天气
// 一样是 gmcs 自定义持久化（不是原版 level.dat）。未列出的原版规则不实现，
// /gamerule 会显式报错，而不是静默忽略。

type gameRuleKind uint8

const (
	gameRuleBool gameRuleKind = iota
	gameRuleInt
)

type gameRuleSpec struct {
	name        string
	kind        gameRuleKind
	defaultBool bool
	defaultInt  int32
	minInt      int32
	maxInt      int32
}

// defaultMaxCommandChainLength 是 maxCommandChainLength 的默认值（原版 65536）。
const defaultMaxCommandChainLength = 65536

// defaultCommandModificationBlockLimit 是 commandModificationBlockLimit 的默认值（原版 32768）。
const defaultCommandModificationBlockLimit = 32768

var gameRuleSpecs = []gameRuleSpec{
	{name: "doWeatherCycle", kind: gameRuleBool, defaultBool: true},
	{name: "doDaylightCycle", kind: gameRuleBool, defaultBool: true},
	{name: "keepInventory", kind: gameRuleBool, defaultBool: false},
	{name: "mobGriefing", kind: gameRuleBool, defaultBool: true},
	{name: "fire_spread_radius_around_player", kind: gameRuleInt, defaultInt: 128, minInt: -1, maxInt: 1 << 20},
	{name: "naturalRegeneration", kind: gameRuleBool, defaultBool: true},
	{name: "doMobSpawning", kind: gameRuleBool, defaultBool: true},
	{name: "showDeathMessages", kind: gameRuleBool, defaultBool: true},
	{name: "doTileDrops", kind: gameRuleBool, defaultBool: true},
	{name: "doMobLoot", kind: gameRuleBool, defaultBool: true},
	{name: "doInsomnia", kind: gameRuleBool, defaultBool: true},
	{name: "doEntityDrops", kind: gameRuleBool, defaultBool: true},
	{name: "maxCommandChainLength", kind: gameRuleInt, defaultInt: defaultMaxCommandChainLength, minInt: 1, maxInt: 1<<31 - 1},
	{name: "commandModificationBlockLimit", kind: gameRuleInt, defaultInt: defaultCommandModificationBlockLimit, minInt: 1, maxInt: 1<<31 - 1},
}

func gameRuleSpecByName(name string) (gameRuleSpec, bool) {
	for _, spec := range gameRuleSpecs {
		if spec.name == name {
			return spec, true
		}
	}
	return gameRuleSpec{}, false
}

type gameRuleState struct {
	doWeatherCycle                atomic.Bool
	doDaylightCycle               atomic.Bool
	keepInventory                 atomic.Bool
	mobGriefing                   atomic.Bool
	naturalRegeneration           atomic.Bool
	doMobSpawning                 atomic.Bool
	showDeathMessages             atomic.Bool
	doTileDrops                   atomic.Bool
	doMobLoot                     atomic.Bool
	doInsomnia                    atomic.Bool
	doEntityDrops                 atomic.Bool
	fireSpreadRadiusAroundPlayer  atomic.Int32
	maxCommandChainLength         atomic.Int32
	commandModificationBlockLimit atomic.Int32
}

func (r *gameRuleState) reset() {
	r.doWeatherCycle.Store(true)
	r.doDaylightCycle.Store(true)
	r.keepInventory.Store(false)
	r.mobGriefing.Store(true)
	r.naturalRegeneration.Store(true)
	r.doMobSpawning.Store(true)
	r.showDeathMessages.Store(true)
	r.doTileDrops.Store(true)
	r.doMobLoot.Store(true)
	r.doInsomnia.Store(true)
	r.doEntityDrops.Store(true)
	r.fireSpreadRadiusAroundPlayer.Store(128)
	r.maxCommandChainLength.Store(defaultMaxCommandChainLength)
	r.commandModificationBlockLimit.Store(defaultCommandModificationBlockLimit)
}

// get 返回规则的字符串值。
func (r *gameRuleState) get(name string) (string, bool) {
	spec, ok := gameRuleSpecByName(name)
	if !ok {
		return "", false
	}
	switch name {
	case "doWeatherCycle":
		return strconv.FormatBool(r.doWeatherCycle.Load()), true
	case "doDaylightCycle":
		return strconv.FormatBool(r.doDaylightCycle.Load()), true
	case "keepInventory":
		return strconv.FormatBool(r.keepInventory.Load()), true
	case "mobGriefing":
		return strconv.FormatBool(r.mobGriefing.Load()), true
	case "naturalRegeneration":
		return strconv.FormatBool(r.naturalRegeneration.Load()), true
	case "doMobSpawning":
		return strconv.FormatBool(r.doMobSpawning.Load()), true
	case "showDeathMessages":
		return strconv.FormatBool(r.showDeathMessages.Load()), true
	case "doTileDrops":
		return strconv.FormatBool(r.doTileDrops.Load()), true
	case "doMobLoot":
		return strconv.FormatBool(r.doMobLoot.Load()), true
	case "doInsomnia":
		return strconv.FormatBool(r.doInsomnia.Load()), true
	case "doEntityDrops":
		return strconv.FormatBool(r.doEntityDrops.Load()), true
	case "fire_spread_radius_around_player":
		return strconv.FormatInt(int64(r.fireSpreadRadiusAroundPlayer.Load()), 10), true
	case "maxCommandChainLength":
		value := r.maxCommandChainLength.Load()
		if value == 0 {
			// 零值 gameRuleState（测试中直接构造的 Server）按默认值持久化，
			// 避免把 0 写进 level.json 后被 load 的最小值校验拒绝。
			value = defaultMaxCommandChainLength
		}
		return strconv.FormatInt(int64(value), 10), true
	case "commandModificationBlockLimit":
		value := r.commandModificationBlockLimit.Load()
		if value == 0 {
			value = defaultCommandModificationBlockLimit
		}
		return strconv.FormatInt(int64(value), 10), true
	default:
		_ = spec
		return "", false
	}
}

// set 设置规则；返回错误时保留旧值。
func (r *gameRuleState) set(name, value string) error {
	spec, ok := gameRuleSpecByName(name)
	if !ok {
		return fmt.Errorf("未知游戏规则 %q", name)
	}
	if spec.kind == gameRuleBool {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("规则 %s 需要 true/false", name)
		}
		switch name {
		case "doWeatherCycle":
			r.doWeatherCycle.Store(parsed)
		case "doDaylightCycle":
			r.doDaylightCycle.Store(parsed)
		case "keepInventory":
			r.keepInventory.Store(parsed)
		case "mobGriefing":
			r.mobGriefing.Store(parsed)
		case "naturalRegeneration":
			r.naturalRegeneration.Store(parsed)
		case "doMobSpawning":
			r.doMobSpawning.Store(parsed)
		case "showDeathMessages":
			r.showDeathMessages.Store(parsed)
		case "doTileDrops":
			r.doTileDrops.Store(parsed)
		case "doMobLoot":
			r.doMobLoot.Store(parsed)
		case "doInsomnia":
			r.doInsomnia.Store(parsed)
		case "doEntityDrops":
			r.doEntityDrops.Store(parsed)
		default:
			return fmt.Errorf("规则 %s 不是布尔规则", name)
		}
		return nil
	}
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil || int32(parsed) < spec.minInt || int32(parsed) > spec.maxInt {
		return fmt.Errorf("规则 %s 需要 %d..%d 的整数", name, spec.minInt, spec.maxInt)
	}
	switch name {
	case "fire_spread_radius_around_player":
		r.fireSpreadRadiusAroundPlayer.Store(int32(parsed))
	case "maxCommandChainLength":
		r.maxCommandChainLength.Store(int32(parsed))
	case "commandModificationBlockLimit":
		r.commandModificationBlockLimit.Store(int32(parsed))
	default:
		return fmt.Errorf("规则 %s 不是整数规则", name)
	}
	return nil
}

// maxCommandChainLengthLimit 返回函数命令链上限。未调用 reset 的零值状态
// （测试中直接构造的 Server）按默认值处理；规则最小值 1 保证持久化值合法。
func (r *gameRuleState) maxCommandChainLengthLimit() int {
	if limit := r.maxCommandChainLength.Load(); limit > 0 {
		return int(limit)
	}
	return defaultMaxCommandChainLength
}

// commandModificationBlockLimitValue 返回 /fill、/clone 等批量方块修改命令的上限。
func (r *gameRuleState) commandModificationBlockLimitValue() int64 {
	if limit := r.commandModificationBlockLimit.Load(); limit > 0 {
		return int64(limit)
	}
	return defaultCommandModificationBlockLimit
}

// raw 返回用于 level.json 的规则值。
func (r *gameRuleState) raw() map[string]json.RawMessage {
	values := make(map[string]json.RawMessage, len(gameRuleSpecs))
	for _, spec := range gameRuleSpecs {
		value, _ := r.get(spec.name)
		if spec.kind == gameRuleBool {
			values[spec.name] = json.RawMessage(value)
		} else {
			values[spec.name] = json.RawMessage(value)
		}
	}
	return values
}

// load 从 level.json 恢复规则；未知规则名报错，避免拼写错误被静默忽略。
func (r *gameRuleState) load(values map[string]json.RawMessage) error {
	for name, raw := range values {
		spec, ok := gameRuleSpecByName(name)
		if !ok {
			return fmt.Errorf("level.json 包含未知游戏规则 %q", name)
		}
		if spec.kind == gameRuleBool {
			var value bool
			if err := json.Unmarshal(raw, &value); err != nil {
				return fmt.Errorf("解析游戏规则 %s：%w", name, err)
			}
			if err := r.set(name, strconv.FormatBool(value)); err != nil {
				return err
			}
			continue
		}
		var value int32
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("解析游戏规则 %s：%w", name, err)
		}
		if err := r.set(name, strconv.FormatInt(int64(value), 10)); err != nil {
			return err
		}
	}
	return nil
}

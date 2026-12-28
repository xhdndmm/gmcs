//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
)

// 游戏规则（GameRules）的 1.21.11 注册表化实现。
// 规范名、默认值与整数上下限对照官方 1.21.11 server.jar（eua.class / bna.class）：
//   - 命令层（/gamerule）使用 minecraft:<snake_case> 注册名，并接受省略 minecraft: 前缀的
//     <snake_case>；旧版 camelCase 名称在 /gamerule 中按原版 1.21.11 语义报错拒绝。
//   - 持久化层（level.json / level.dat）写出规范 minecraft:<snake_case> 键；读取旧存档时
//     按原版 GameRuleRegistryFix（bna.class）自动迁移旧 camelCase 键，并对 3 条语义反转规则
//     （disableRaids → minecraft:raids、disableElytraMovementCheck → minecraft:elytra_movement_check、
//     disablePlayerMovementCheck → minecraft:player_movement_check）执行布尔取反。

type gameRuleKind uint8

const (
	gameRuleBool gameRuleKind = iota
	gameRuleInt
)

type gameRuleSpec struct {
	name         string
	kind         gameRuleKind
	defaultBool  bool
	defaultInt   int32
	minInt       int32
	maxInt       int32
	experimental bool
}

const (
	defaultFireSpreadRadiusAroundPlayer    = 128
	defaultMaxCommandChainLength           = 65536
	defaultCommandModificationBlockLimit   = 32768
	defaultMaxCommandForks                 = 65536
	defaultMaxEntityCramming               = 24
	defaultMaxMinecartSpeed                = 8
	defaultMaxSnowAccumulationHeight       = 1
	defaultPlayersNetherPortalCreativeWait = 0
	defaultPlayersNetherPortalDefaultWait  = 80
	defaultPlayersSleepingPercentage       = 100
	defaultRandomTickSpeed                 = 3
	defaultRespawnRadius                   = 10
)

var gameRuleSpecs = []gameRuleSpec{
	{name: "minecraft:advance_weather", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:advance_time", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:keep_inventory", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:mob_griefing", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:fire_spread_radius_around_player", kind: gameRuleInt, defaultInt: defaultFireSpreadRadiusAroundPlayer, minInt: -1, maxInt: math.MaxInt32},
	{name: "minecraft:natural_health_regeneration", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_mobs", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:show_death_messages", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:block_drops", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:mob_drops", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_phantoms", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:entity_drops", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:max_command_sequence_length", kind: gameRuleInt, defaultInt: defaultMaxCommandChainLength, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:max_block_modifications", kind: gameRuleInt, defaultInt: defaultCommandModificationBlockLimit, minInt: 1, maxInt: math.MaxInt32},
	// 3 条 1.21.11 语义反转规则（原 disable* 改为正向开关，默认 true）。
	{name: "minecraft:raids", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:elytra_movement_check", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:player_movement_check", kind: gameRuleBool, defaultBool: true},
	// 补齐的 1.21.11 规则。
	{name: "minecraft:players_sleeping_percentage", kind: gameRuleInt, defaultInt: defaultPlayersSleepingPercentage, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:random_tick_speed", kind: gameRuleInt, defaultInt: defaultRandomTickSpeed, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:max_snow_accumulation_height", kind: gameRuleInt, defaultInt: defaultMaxSnowAccumulationHeight, minInt: 0, maxInt: 8},
	{name: "minecraft:respawn_radius", kind: gameRuleInt, defaultInt: defaultRespawnRadius, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:immediate_respawn", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:limited_crafting", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:max_entity_cramming", kind: gameRuleInt, defaultInt: defaultMaxEntityCramming, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:max_command_forks", kind: gameRuleInt, defaultInt: defaultMaxCommandForks, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:players_nether_portal_creative_delay", kind: gameRuleInt, defaultInt: defaultPlayersNetherPortalCreativeWait, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:players_nether_portal_default_delay", kind: gameRuleInt, defaultInt: defaultPlayersNetherPortalDefaultWait, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:command_blocks_work", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:show_advancement_messages", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_patrols", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_wandering_traders", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_wardens", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawner_blocks_work", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spread_vines", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:locator_bar", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:fall_damage", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:drowning_damage", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:fire_damage", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:freeze_damage", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:pvp", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:tnt_explodes", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:ender_pearls_vanish_on_death", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:allow_entering_nether_using_portals", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:command_block_output", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:spawn_monsters", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:global_sound_events", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:reduced_debug_info", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:max_minecart_speed", kind: gameRuleInt, defaultInt: defaultMaxMinecartSpeed, minInt: 1, maxInt: 1000, experimental: true},
}

type legacyGameRuleMigration struct {
	canonical string
	invert    bool
}

// legacyGameRuleMigrations 对应原版 1.21.11 GameRuleRegistryFix（bna.class），
// 仅用于持久化迁移（读取旧版 level.json / level.dat），不用于 /gamerule 命令放行。
var legacyGameRuleMigrations = map[string]legacyGameRuleMigration{
	"doWeatherCycle":                   {canonical: "minecraft:advance_weather"},
	"doDaylightCycle":                  {canonical: "minecraft:advance_time"},
	"keepInventory":                    {canonical: "minecraft:keep_inventory"},
	"mobGriefing":                      {canonical: "minecraft:mob_griefing"},
	"naturalRegeneration":              {canonical: "minecraft:natural_health_regeneration"},
	"doMobSpawning":                    {canonical: "minecraft:spawn_mobs"},
	"showDeathMessages":                {canonical: "minecraft:show_death_messages"},
	"doTileDrops":                      {canonical: "minecraft:block_drops"},
	"doMobLoot":                        {canonical: "minecraft:mob_drops"},
	"doInsomnia":                       {canonical: "minecraft:spawn_phantoms"},
	"doEntityDrops":                    {canonical: "minecraft:entity_drops"},
	"maxCommandChainLength":            {canonical: "minecraft:max_command_sequence_length"},
	"commandModificationBlockLimit":    {canonical: "minecraft:max_block_modifications"},
	"disableRaids":                     {canonical: "minecraft:raids", invert: true},
	"disableElytraMovementCheck":       {canonical: "minecraft:elytra_movement_check", invert: true},
	"disablePlayerMovementCheck":       {canonical: "minecraft:player_movement_check", invert: true},
	"playersSleepingPercentage":        {canonical: "minecraft:players_sleeping_percentage"},
	"randomTickSpeed":                  {canonical: "minecraft:random_tick_speed"},
	"snowAccumulationHeight":           {canonical: "minecraft:max_snow_accumulation_height"},
	"spawnRadius":                      {canonical: "minecraft:respawn_radius"},
	"doImmediateRespawn":               {canonical: "minecraft:immediate_respawn"},
	"doLimitedCrafting":                {canonical: "minecraft:limited_crafting"},
	"maxEntityCramming":                {canonical: "minecraft:max_entity_cramming"},
	"maxCommandForkCount":              {canonical: "minecraft:max_command_forks"},
	"playersNetherPortalCreativeDelay": {canonical: "minecraft:players_nether_portal_creative_delay"},
	"playersNetherPortalDefaultDelay":  {canonical: "minecraft:players_nether_portal_default_delay"},
	"commandBlocksEnabled":             {canonical: "minecraft:command_blocks_work"},
	"enableCommandBlocks":              {canonical: "minecraft:command_blocks_work"},
	"announceAdvancements":             {canonical: "minecraft:show_advancement_messages"},
	"doPatrolSpawning":                 {canonical: "minecraft:spawn_patrols"},
	"doTraderSpawning":                 {canonical: "minecraft:spawn_wandering_traders"},
	"doWardenSpawning":                 {canonical: "minecraft:spawn_wardens"},
	"spawnerBlocksEnabled":             {canonical: "minecraft:spawner_blocks_work"},
	"doVinesSpread":                    {canonical: "minecraft:spread_vines"},
	"locatorBar":                       {canonical: "minecraft:locator_bar"},
	"fallDamage":                       {canonical: "minecraft:fall_damage"},
	"drowningDamage":                   {canonical: "minecraft:drowning_damage"},
	"fireDamage":                       {canonical: "minecraft:fire_damage"},
	"freezeDamage":                     {canonical: "minecraft:freeze_damage"},
	"pvp":                              {canonical: "minecraft:pvp"},
	"tntExplodes":                      {canonical: "minecraft:tnt_explodes"},
	"enderPearlsVanishOnDeath":         {canonical: "minecraft:ender_pearls_vanish_on_death"},
	"allowEnteringNetherUsingPortals":  {canonical: "minecraft:allow_entering_nether_using_portals"},
	"commandBlockOutput":               {canonical: "minecraft:command_block_output"},
	"spawnMonsters":                    {canonical: "minecraft:spawn_monsters"},
	"globalSoundEvents":                {canonical: "minecraft:global_sound_events"},
	"reducedDebugInfo":                 {canonical: "minecraft:reduced_debug_info"},
	"minecartMaxSpeed":                 {canonical: "minecraft:max_minecart_speed"},
}

var gameRuleSpecIndex = func() map[string]gameRuleSpec {
	index := make(map[string]gameRuleSpec, len(gameRuleSpecs))
	for _, spec := range gameRuleSpecs {
		index[spec.name] = spec
	}
	return index
}()

// normalizeGameRuleName 把合法的 1.21.11 规则名规整为 minecraft:<snake_case>。
// 不接受旧 camelCase 名称（例如 doDaylightCycle 会返回 ok=false）。
func normalizeGameRuleName(name string) (string, bool) {
	if _, ok := gameRuleSpecIndex[name]; ok {
		return name, true
	}
	if !strings.Contains(name, ":") {
		candidate := "minecraft:" + name
		if _, ok := gameRuleSpecIndex[candidate]; ok {
			return candidate, true
		}
	}
	return "", false
}

func gameRuleSpecByName(name string) (gameRuleSpec, bool) {
	canonical, ok := normalizeGameRuleName(name)
	if !ok {
		return gameRuleSpec{}, false
	}
	return gameRuleSpecIndex[canonical], true
}

// resolvePersistedGameRuleName 解析持久化层（level.json / level.dat）中的规则名，
// 同时支持 1.21.11 注册名与旧版 camelCase 迁移名。
func resolvePersistedGameRuleName(name string) (gameRuleSpec, bool, bool) {
	if spec, ok := gameRuleSpecByName(name); ok {
		return spec, false, true
	}
	if mig, ok := legacyGameRuleMigrations[name]; ok {
		if spec, found := gameRuleSpecIndex[mig.canonical]; found {
			return spec, mig.invert, true
		}
	}
	return gameRuleSpec{}, false, false
}

type gameRuleState struct {
	// 既有 11 条布尔规则字段（保持原字段名，兼容既有测试直接访问）。
	doWeatherCycle      atomic.Bool
	doDaylightCycle     atomic.Bool
	keepInventory       atomic.Bool
	mobGriefing         atomic.Bool
	naturalRegeneration atomic.Bool
	doMobSpawning       atomic.Bool
	showDeathMessages   atomic.Bool
	doTileDrops         atomic.Bool
	doMobLoot           atomic.Bool
	doInsomnia          atomic.Bool
	doEntityDrops       atomic.Bool

	// 既有整数镜像字段（与下方 delta 保持同步，兼容既有测试直接 .Load()）。
	fireSpreadRadiusAroundPlayer  atomic.Int32
	maxCommandChainLength         atomic.Int32
	commandModificationBlockLimit atomic.Int32

	// 新增布尔规则：默认 true 的规则存储 disabled（零值 false 即默认 true），
	// 默认 false 的规则存储 enabled（零值 false 即默认 false），保证零值结构体安全。
	raidsDisabled                      atomic.Bool
	elytraMovementCheckDisabled        atomic.Bool
	playerMovementCheckDisabled        atomic.Bool
	immediateRespawnEnabled            atomic.Bool
	limitedCraftingEnabled             atomic.Bool
	commandBlocksWorkDisabled          atomic.Bool
	showAdvancementMessagesDisabled    atomic.Bool
	spawnPatrolsDisabled               atomic.Bool
	spawnWanderingTradersDisabled      atomic.Bool
	spawnWardensDisabled               atomic.Bool
	spawnerBlocksWorkDisabled          atomic.Bool
	spreadVinesDisabled                atomic.Bool
	locatorBarDisabled                 atomic.Bool
	fallDamageDisabled                 atomic.Bool
	drowningDamageDisabled             atomic.Bool
	fireDamageDisabled                 atomic.Bool
	freezeDamageDisabled               atomic.Bool
	pvpDisabled                        atomic.Bool
	tntExplodesDisabled                atomic.Bool
	enderPearlsVanishOnDeathDisabled   atomic.Bool
	allowEnteringNetherPortalsDisabled atomic.Bool
	commandBlockOutputDisabled         atomic.Bool
	spawnMonstersDisabled              atomic.Bool
	globalSoundEventsDisabled          atomic.Bool
	reducedDebugInfoEnabled            atomic.Bool

	// 所有整数规则存储 value - defaultInt（使用 int64 避免溢出）。
	// 零值 gameRuleState（测试直接构造 &Server{}）自动读出原版默认值，
	// 同时显式设为 0（如 max_command_sequence_length=0、random_tick_speed=0）可精确区分。
	fireSpreadRadiusDelta            atomic.Int64
	maxCommandSequenceLengthDelta    atomic.Int64
	maxBlockModificationsDelta       atomic.Int64
	playersSleepingPercentageDelta   atomic.Int64
	randomTickSpeedDelta             atomic.Int64
	maxSnowAccumulationHeightDelta   atomic.Int64
	respawnRadiusDelta               atomic.Int64
	maxEntityCrammingDelta           atomic.Int64
	maxCommandForksDelta             atomic.Int64
	playersNetherPortalCreativeDelta atomic.Int64
	playersNetherPortalDefaultDelta  atomic.Int64
	maxMinecartSpeedDelta            atomic.Int64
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

	r.fireSpreadRadiusAroundPlayer.Store(defaultFireSpreadRadiusAroundPlayer)
	r.maxCommandChainLength.Store(defaultMaxCommandChainLength)
	r.commandModificationBlockLimit.Store(defaultCommandModificationBlockLimit)

	r.raidsDisabled.Store(false)
	r.elytraMovementCheckDisabled.Store(false)
	r.playerMovementCheckDisabled.Store(false)
	r.immediateRespawnEnabled.Store(false)
	r.limitedCraftingEnabled.Store(false)
	r.commandBlocksWorkDisabled.Store(false)
	r.showAdvancementMessagesDisabled.Store(false)
	r.spawnPatrolsDisabled.Store(false)
	r.spawnWanderingTradersDisabled.Store(false)
	r.spawnWardensDisabled.Store(false)
	r.spawnerBlocksWorkDisabled.Store(false)
	r.spreadVinesDisabled.Store(false)
	r.locatorBarDisabled.Store(false)
	r.fallDamageDisabled.Store(false)
	r.drowningDamageDisabled.Store(false)
	r.fireDamageDisabled.Store(false)
	r.freezeDamageDisabled.Store(false)
	r.pvpDisabled.Store(false)
	r.tntExplodesDisabled.Store(false)
	r.enderPearlsVanishOnDeathDisabled.Store(false)
	r.allowEnteringNetherPortalsDisabled.Store(false)
	r.commandBlockOutputDisabled.Store(false)
	r.spawnMonstersDisabled.Store(false)
	r.globalSoundEventsDisabled.Store(false)
	r.reducedDebugInfoEnabled.Store(false)

	r.fireSpreadRadiusDelta.Store(0)
	r.maxCommandSequenceLengthDelta.Store(0)
	r.maxBlockModificationsDelta.Store(0)
	r.playersSleepingPercentageDelta.Store(0)
	r.randomTickSpeedDelta.Store(0)
	r.maxSnowAccumulationHeightDelta.Store(0)
	r.respawnRadiusDelta.Store(0)
	r.maxEntityCrammingDelta.Store(0)
	r.maxCommandForksDelta.Store(0)
	r.playersNetherPortalCreativeDelta.Store(0)
	r.playersNetherPortalDefaultDelta.Store(0)
	r.maxMinecartSpeedDelta.Store(0)
}

func (r *gameRuleState) loadBool(canonical string) (bool, bool) {
	switch canonical {
	case "minecraft:advance_weather":
		return r.doWeatherCycle.Load(), true
	case "minecraft:advance_time":
		return r.doDaylightCycle.Load(), true
	case "minecraft:keep_inventory":
		return r.keepInventory.Load(), true
	case "minecraft:mob_griefing":
		return r.mobGriefing.Load(), true
	case "minecraft:natural_health_regeneration":
		return r.naturalRegeneration.Load(), true
	case "minecraft:spawn_mobs":
		return r.doMobSpawning.Load(), true
	case "minecraft:show_death_messages":
		return r.showDeathMessages.Load(), true
	case "minecraft:block_drops":
		return r.doTileDrops.Load(), true
	case "minecraft:mob_drops":
		return r.doMobLoot.Load(), true
	case "minecraft:spawn_phantoms":
		return r.doInsomnia.Load(), true
	case "minecraft:entity_drops":
		return r.doEntityDrops.Load(), true
	case "minecraft:raids":
		return !r.raidsDisabled.Load(), true
	case "minecraft:elytra_movement_check":
		return !r.elytraMovementCheckDisabled.Load(), true
	case "minecraft:player_movement_check":
		return !r.playerMovementCheckDisabled.Load(), true
	case "minecraft:immediate_respawn":
		return r.immediateRespawnEnabled.Load(), true
	case "minecraft:limited_crafting":
		return r.limitedCraftingEnabled.Load(), true
	case "minecraft:command_blocks_work":
		return !r.commandBlocksWorkDisabled.Load(), true
	case "minecraft:show_advancement_messages":
		return !r.showAdvancementMessagesDisabled.Load(), true
	case "minecraft:spawn_patrols":
		return !r.spawnPatrolsDisabled.Load(), true
	case "minecraft:spawn_wandering_traders":
		return !r.spawnWanderingTradersDisabled.Load(), true
	case "minecraft:spawn_wardens":
		return !r.spawnWardensDisabled.Load(), true
	case "minecraft:spawner_blocks_work":
		return !r.spawnerBlocksWorkDisabled.Load(), true
	case "minecraft:spread_vines":
		return !r.spreadVinesDisabled.Load(), true
	case "minecraft:locator_bar":
		return !r.locatorBarDisabled.Load(), true
	case "minecraft:fall_damage":
		return !r.fallDamageDisabled.Load(), true
	case "minecraft:drowning_damage":
		return !r.drowningDamageDisabled.Load(), true
	case "minecraft:fire_damage":
		return !r.fireDamageDisabled.Load(), true
	case "minecraft:freeze_damage":
		return !r.freezeDamageDisabled.Load(), true
	case "minecraft:pvp":
		return !r.pvpDisabled.Load(), true
	case "minecraft:tnt_explodes":
		return !r.tntExplodesDisabled.Load(), true
	case "minecraft:ender_pearls_vanish_on_death":
		return !r.enderPearlsVanishOnDeathDisabled.Load(), true
	case "minecraft:allow_entering_nether_using_portals":
		return !r.allowEnteringNetherPortalsDisabled.Load(), true
	case "minecraft:command_block_output":
		return !r.commandBlockOutputDisabled.Load(), true
	case "minecraft:spawn_monsters":
		return !r.spawnMonstersDisabled.Load(), true
	case "minecraft:global_sound_events":
		return !r.globalSoundEventsDisabled.Load(), true
	case "minecraft:reduced_debug_info":
		return r.reducedDebugInfoEnabled.Load(), true
	default:
		return false, false
	}
}

func (r *gameRuleState) storeBool(canonical string, value bool) bool {
	switch canonical {
	case "minecraft:advance_weather":
		r.doWeatherCycle.Store(value)
	case "minecraft:advance_time":
		r.doDaylightCycle.Store(value)
	case "minecraft:keep_inventory":
		r.keepInventory.Store(value)
	case "minecraft:mob_griefing":
		r.mobGriefing.Store(value)
	case "minecraft:natural_health_regeneration":
		r.naturalRegeneration.Store(value)
	case "minecraft:spawn_mobs":
		r.doMobSpawning.Store(value)
	case "minecraft:show_death_messages":
		r.showDeathMessages.Store(value)
	case "minecraft:block_drops":
		r.doTileDrops.Store(value)
	case "minecraft:mob_drops":
		r.doMobLoot.Store(value)
	case "minecraft:spawn_phantoms":
		r.doInsomnia.Store(value)
	case "minecraft:entity_drops":
		r.doEntityDrops.Store(value)
	case "minecraft:raids":
		r.raidsDisabled.Store(!value)
	case "minecraft:elytra_movement_check":
		r.elytraMovementCheckDisabled.Store(!value)
	case "minecraft:player_movement_check":
		r.playerMovementCheckDisabled.Store(!value)
	case "minecraft:immediate_respawn":
		r.immediateRespawnEnabled.Store(value)
	case "minecraft:limited_crafting":
		r.limitedCraftingEnabled.Store(value)
	case "minecraft:command_blocks_work":
		r.commandBlocksWorkDisabled.Store(!value)
	case "minecraft:show_advancement_messages":
		r.showAdvancementMessagesDisabled.Store(!value)
	case "minecraft:spawn_patrols":
		r.spawnPatrolsDisabled.Store(!value)
	case "minecraft:spawn_wandering_traders":
		r.spawnWanderingTradersDisabled.Store(!value)
	case "minecraft:spawn_wardens":
		r.spawnWardensDisabled.Store(!value)
	case "minecraft:spawner_blocks_work":
		r.spawnerBlocksWorkDisabled.Store(!value)
	case "minecraft:spread_vines":
		r.spreadVinesDisabled.Store(!value)
	case "minecraft:locator_bar":
		r.locatorBarDisabled.Store(!value)
	case "minecraft:fall_damage":
		r.fallDamageDisabled.Store(!value)
	case "minecraft:drowning_damage":
		r.drowningDamageDisabled.Store(!value)
	case "minecraft:fire_damage":
		r.fireDamageDisabled.Store(!value)
	case "minecraft:freeze_damage":
		r.freezeDamageDisabled.Store(!value)
	case "minecraft:pvp":
		r.pvpDisabled.Store(!value)
	case "minecraft:tnt_explodes":
		r.tntExplodesDisabled.Store(!value)
	case "minecraft:ender_pearls_vanish_on_death":
		r.enderPearlsVanishOnDeathDisabled.Store(!value)
	case "minecraft:allow_entering_nether_using_portals":
		r.allowEnteringNetherPortalsDisabled.Store(!value)
	case "minecraft:command_block_output":
		r.commandBlockOutputDisabled.Store(!value)
	case "minecraft:spawn_monsters":
		r.spawnMonstersDisabled.Store(!value)
	case "minecraft:global_sound_events":
		r.globalSoundEventsDisabled.Store(!value)
	case "minecraft:reduced_debug_info":
		r.reducedDebugInfoEnabled.Store(value)
	default:
		return false
	}
	return true
}

func (r *gameRuleState) loadInt(canonical string) (int32, bool) {
	switch canonical {
	case "minecraft:fire_spread_radius_around_player":
		return r.fireSpreadRadiusValue(), true
	case "minecraft:max_command_sequence_length":
		return int32(r.maxCommandChainLengthLimit()), true
	case "minecraft:max_block_modifications":
		return int32(r.commandModificationBlockLimitValue()), true
	case "minecraft:players_sleeping_percentage":
		return r.playersSleepingPercentageValue(), true
	case "minecraft:random_tick_speed":
		return r.randomTickSpeedValue(), true
	case "minecraft:max_snow_accumulation_height":
		return r.maxSnowAccumulationHeightValue(), true
	case "minecraft:respawn_radius":
		return r.respawnRadiusValue(), true
	case "minecraft:max_entity_cramming":
		return r.maxEntityCrammingValue(), true
	case "minecraft:max_command_forks":
		return r.maxCommandForksValue(), true
	case "minecraft:players_nether_portal_creative_delay":
		return r.playersNetherPortalCreativeDelayValue(), true
	case "minecraft:players_nether_portal_default_delay":
		return r.playersNetherPortalDefaultDelayValue(), true
	case "minecraft:max_minecart_speed":
		return r.maxMinecartSpeedValue(), true
	default:
		return 0, false
	}
}

func (r *gameRuleState) storeInt(canonical string, value int32) bool {
	switch canonical {
	case "minecraft:fire_spread_radius_around_player":
		r.fireSpreadRadiusDelta.Store(int64(value) - defaultFireSpreadRadiusAroundPlayer)
		r.fireSpreadRadiusAroundPlayer.Store(value)
	case "minecraft:max_command_sequence_length":
		r.maxCommandSequenceLengthDelta.Store(int64(value) - defaultMaxCommandChainLength)
		r.maxCommandChainLength.Store(value)
	case "minecraft:max_block_modifications":
		r.maxBlockModificationsDelta.Store(int64(value) - defaultCommandModificationBlockLimit)
		r.commandModificationBlockLimit.Store(value)
	case "minecraft:players_sleeping_percentage":
		r.playersSleepingPercentageDelta.Store(int64(value) - defaultPlayersSleepingPercentage)
	case "minecraft:random_tick_speed":
		r.randomTickSpeedDelta.Store(int64(value) - defaultRandomTickSpeed)
	case "minecraft:max_snow_accumulation_height":
		r.maxSnowAccumulationHeightDelta.Store(int64(value) - defaultMaxSnowAccumulationHeight)
	case "minecraft:respawn_radius":
		r.respawnRadiusDelta.Store(int64(value) - defaultRespawnRadius)
	case "minecraft:max_entity_cramming":
		r.maxEntityCrammingDelta.Store(int64(value) - defaultMaxEntityCramming)
	case "minecraft:max_command_forks":
		r.maxCommandForksDelta.Store(int64(value) - defaultMaxCommandForks)
	case "minecraft:players_nether_portal_creative_delay":
		r.playersNetherPortalCreativeDelta.Store(int64(value) - defaultPlayersNetherPortalCreativeWait)
	case "minecraft:players_nether_portal_default_delay":
		r.playersNetherPortalDefaultDelta.Store(int64(value) - defaultPlayersNetherPortalDefaultWait)
	case "minecraft:max_minecart_speed":
		r.maxMinecartSpeedDelta.Store(int64(value) - defaultMaxMinecartSpeed)
	default:
		return false
	}
	return true
}

// get 返回规则的字符串值。支持 minecraft:<snake_case> 与省略命名空间的 <snake_case>。
func (r *gameRuleState) get(name string) (string, bool) {
	spec, ok := gameRuleSpecByName(name)
	if !ok {
		return "", false
	}
	if spec.kind == gameRuleBool {
		value, ok := r.loadBool(spec.name)
		if !ok {
			return "", false
		}
		return strconv.FormatBool(value), true
	}
	value, ok := r.loadInt(spec.name)
	if !ok {
		return "", false
	}
	return strconv.FormatInt(int64(value), 10), true
}

// validateIntRuleValue 统一校验整数规则值是否在 [spec.minInt, spec.maxInt] 范围内。
func validateIntRuleValue(spec gameRuleSpec, value string) (int32, error) {
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil || int32(parsed) < spec.minInt || int32(parsed) > spec.maxInt {
		return 0, fmt.Errorf("规则 %s 需要 %d..%d 的整数", spec.name, spec.minInt, spec.maxInt)
	}
	return int32(parsed), nil
}

// set 设置规则；返回错误时保留旧值。仅接受 1.21.11 规范名（含或不含 minecraft: 前缀）。
func (r *gameRuleState) set(name, value string) error {
	spec, ok := gameRuleSpecByName(name)
	if !ok {
		if mig, legacy := legacyGameRuleMigrations[name]; legacy {
			return fmt.Errorf("未知游戏规则 %q（1.21.11 已迁移为 %s）", name, mig.canonical)
		}
		return fmt.Errorf("未知游戏规则 %q", name)
	}
	if spec.kind == gameRuleBool {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("规则 %s 需要 true/false", spec.name)
		}
		if !r.storeBool(spec.name, parsed) {
			return fmt.Errorf("规则 %s 不是布尔规则", spec.name)
		}
		return nil
	}
	parsed, err := validateIntRuleValue(spec, value)
	if err != nil {
		return err
	}
	if !r.storeInt(spec.name, parsed) {
		return fmt.Errorf("规则 %s 不是整数规则", spec.name)
	}
	return nil
}

// 语义辅助读取器（保证零值 gameRuleState 也能读出原版默认值）。

func (r *gameRuleState) fireSpreadRadiusValue() int32 {
	if delta := r.fireSpreadRadiusDelta.Load(); delta != 0 {
		return int32(defaultFireSpreadRadiusAroundPlayer + delta)
	}
	// 兼容直接对 fireSpreadRadiusAroundPlayer.Store(...) 赋值的旧测试。
	if mirror := r.fireSpreadRadiusAroundPlayer.Load(); mirror != 0 {
		return mirror
	}
	return defaultFireSpreadRadiusAroundPlayer
}

// maxCommandChainLengthLimit 返回命令序列长度上限（minecraft:max_command_sequence_length）。
// 下限为 0（0 表示禁止命令序列执行）；未调用 reset 的零值状态返回默认值 65536。
func (r *gameRuleState) maxCommandChainLengthLimit() int {
	return int(defaultMaxCommandChainLength + r.maxCommandSequenceLengthDelta.Load())
}

// commandModificationBlockLimitValue 返回 /fill、/clone 等批量方块修改命令的上限。
func (r *gameRuleState) commandModificationBlockLimitValue() int64 {
	return defaultCommandModificationBlockLimit + r.maxBlockModificationsDelta.Load()
}

func (r *gameRuleState) playersSleepingPercentageValue() int32 {
	return int32(defaultPlayersSleepingPercentage + r.playersSleepingPercentageDelta.Load())
}

func (r *gameRuleState) randomTickSpeedValue() int32 {
	return int32(defaultRandomTickSpeed + r.randomTickSpeedDelta.Load())
}

func (r *gameRuleState) maxSnowAccumulationHeightValue() int32 {
	return int32(defaultMaxSnowAccumulationHeight + r.maxSnowAccumulationHeightDelta.Load())
}

func (r *gameRuleState) respawnRadiusValue() int32 {
	return int32(defaultRespawnRadius + r.respawnRadiusDelta.Load())
}

func (r *gameRuleState) maxEntityCrammingValue() int32 {
	return int32(defaultMaxEntityCramming + r.maxEntityCrammingDelta.Load())
}

func (r *gameRuleState) maxCommandForksValue() int32 {
	return int32(defaultMaxCommandForks + r.maxCommandForksDelta.Load())
}

func (r *gameRuleState) playersNetherPortalCreativeDelayValue() int32 {
	return int32(defaultPlayersNetherPortalCreativeWait + r.playersNetherPortalCreativeDelta.Load())
}

func (r *gameRuleState) playersNetherPortalDefaultDelayValue() int32 {
	return int32(defaultPlayersNetherPortalDefaultWait + r.playersNetherPortalDefaultDelta.Load())
}

func (r *gameRuleState) maxMinecartSpeedValue() int32 {
	return int32(defaultMaxMinecartSpeed + r.maxMinecartSpeedDelta.Load())
}

func (r *gameRuleState) raidsEnabled() bool { return !r.raidsDisabled.Load() }
func (r *gameRuleState) elytraMovementCheckEnabled() bool {
	return !r.elytraMovementCheckDisabled.Load()
}
func (r *gameRuleState) playerMovementCheckEnabled() bool {
	return !r.playerMovementCheckDisabled.Load()
}
func (r *gameRuleState) immediateRespawn() bool         { return r.immediateRespawnEnabled.Load() }
func (r *gameRuleState) limitedCrafting() bool          { return r.limitedCraftingEnabled.Load() }
func (r *gameRuleState) commandBlocksWorkEnabled() bool { return !r.commandBlocksWorkDisabled.Load() }
func (r *gameRuleState) showAdvancementMessagesEnabled() bool {
	return !r.showAdvancementMessagesDisabled.Load()
}
func (r *gameRuleState) spawnPatrolsEnabled() bool { return !r.spawnPatrolsDisabled.Load() }
func (r *gameRuleState) spawnWanderingTradersEnabled() bool {
	return !r.spawnWanderingTradersDisabled.Load()
}
func (r *gameRuleState) spawnWardensEnabled() bool      { return !r.spawnWardensDisabled.Load() }
func (r *gameRuleState) spawnerBlocksWorkEnabled() bool { return !r.spawnerBlocksWorkDisabled.Load() }
func (r *gameRuleState) spreadVinesEnabled() bool       { return !r.spreadVinesDisabled.Load() }
func (r *gameRuleState) locatorBarEnabled() bool        { return !r.locatorBarDisabled.Load() }
func (r *gameRuleState) fallDamageEnabled() bool        { return !r.fallDamageDisabled.Load() }
func (r *gameRuleState) drowningDamageEnabled() bool    { return !r.drowningDamageDisabled.Load() }
func (r *gameRuleState) fireDamageEnabled() bool        { return !r.fireDamageDisabled.Load() }
func (r *gameRuleState) freezeDamageEnabled() bool      { return !r.freezeDamageDisabled.Load() }
func (r *gameRuleState) pvpEnabled() bool               { return !r.pvpDisabled.Load() }
func (r *gameRuleState) tntExplodesEnabled() bool       { return !r.tntExplodesDisabled.Load() }
func (r *gameRuleState) enderPearlsVanishOnDeath() bool {
	return !r.enderPearlsVanishOnDeathDisabled.Load()
}
func (r *gameRuleState) allowEnteringNetherPortals() bool {
	return !r.allowEnteringNetherPortalsDisabled.Load()
}
func (r *gameRuleState) commandBlockOutputEnabled() bool { return !r.commandBlockOutputDisabled.Load() }
func (r *gameRuleState) spawnMonstersEnabled() bool      { return !r.spawnMonstersDisabled.Load() }
func (r *gameRuleState) globalSoundEventsEnabled() bool  { return !r.globalSoundEventsDisabled.Load() }
func (r *gameRuleState) reducedDebugInfo() bool          { return r.reducedDebugInfoEnabled.Load() }

// raw 返回用于 level.json 的规范规则值（键名为 minecraft:<snake_case>）。
func (r *gameRuleState) raw() map[string]json.RawMessage {
	values := make(map[string]json.RawMessage, len(gameRuleSpecs))
	for _, spec := range gameRuleSpecs {
		value, _ := r.get(spec.name)
		values[spec.name] = json.RawMessage(value)
	}
	return values
}

// load 从 level.json / level.dat 恢复规则；支持旧版 camelCase 键迁移（含 3 条语义反转规则），
// 未知规则名报错，避免拼写错误被静默忽略。
func (r *gameRuleState) load(values map[string]json.RawMessage) error {
	for name, raw := range values {
		spec, invert, ok := resolvePersistedGameRuleName(name)
		if !ok {
			return fmt.Errorf("level.json 包含未知游戏规则 %q", name)
		}
		if spec.kind == gameRuleBool {
			var value bool
			if err := json.Unmarshal(raw, &value); err != nil {
				return fmt.Errorf("解析游戏规则 %s：%w", name, err)
			}
			if invert {
				value = !value
			}
			if err := r.set(spec.name, strconv.FormatBool(value)); err != nil {
				return err
			}
			continue
		}
		var value int32
		if err := json.Unmarshal(raw, &value); err != nil {
			return fmt.Errorf("解析游戏规则 %s：%w", name, err)
		}
		if err := r.set(spec.name, strconv.FormatInt(int64(value), 10)); err != nil {
			return err
		}
	}
	return nil
}

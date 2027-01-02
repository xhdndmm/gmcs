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
	{name: "minecraft:max_command_sequence_length", kind: gameRuleInt, defaultInt: defaultMaxCommandChainLength, minInt: 0, maxInt: 1048576},
	{name: "minecraft:max_block_modifications", kind: gameRuleInt, defaultInt: defaultCommandModificationBlockLimit, minInt: 1, maxInt: 1048576},
	// 3 条 1.21.11 语义反转规则（原 disable* 改为正向开关，默认 true）。
	{name: "minecraft:raids", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:elytra_movement_check", kind: gameRuleBool, defaultBool: true},
	{name: "minecraft:player_movement_check", kind: gameRuleBool, defaultBool: true},
	// 补齐的 1.21.11 规则。
	{name: "minecraft:players_sleeping_percentage", kind: gameRuleInt, defaultInt: defaultPlayersSleepingPercentage, minInt: 0, maxInt: math.MaxInt32},
	{name: "minecraft:random_tick_speed", kind: gameRuleInt, defaultInt: defaultRandomTickSpeed, minInt: 0, maxInt: 4096},
	{name: "minecraft:max_snow_accumulation_height", kind: gameRuleInt, defaultInt: defaultMaxSnowAccumulationHeight, minInt: 0, maxInt: 8},
	{name: "minecraft:respawn_radius", kind: gameRuleInt, defaultInt: defaultRespawnRadius, minInt: 0, maxInt: 10000},
	{name: "minecraft:immediate_respawn", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:limited_crafting", kind: gameRuleBool, defaultBool: false},
	{name: "minecraft:max_entity_cramming", kind: gameRuleInt, defaultInt: defaultMaxEntityCramming, minInt: 0, maxInt: 1024},
	{name: "minecraft:max_command_forks", kind: gameRuleInt, defaultInt: defaultMaxCommandForks, minInt: 0, maxInt: 65536},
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

var (
	gameRuleSpecIndex = func() map[string]gameRuleSpec {
		index := make(map[string]gameRuleSpec, len(gameRuleSpecs))
		for _, spec := range gameRuleSpecs {
			index[spec.name] = spec
		}
		return index
	}()
	// gameRuleAllIndex 同时索引规范名与省略 minecraft: 前缀的短名，
	// 避免 normalizeGameRuleName 对短名每次分配 "minecraft:" + name。
	gameRuleAllIndex = func() map[string]gameRuleSpec {
		index := make(map[string]gameRuleSpec, len(gameRuleSpecs)*2)
		for _, spec := range gameRuleSpecs {
			index[spec.name] = spec
			if short, ok := strings.CutPrefix(spec.name, "minecraft:"); ok {
				index[short] = spec
			}
		}
		return index
	}()
	gameRuleRawTrue  = json.RawMessage("true")
	gameRuleRawFalse = json.RawMessage("false")

	// r1606GameRuleEntries indexes both canonical and short rule names to their
	// spec and compact integer accessor ID, eliminating redundant map lookups
	// and string switches in get/set/raw hot paths.
	r1606GameRuleEntries = func() map[string]r1606GameRuleEntry {
		index := make(map[string]r1606GameRuleEntry, len(gameRuleSpecs)*2)
		for _, spec := range gameRuleSpecs {
			entry := r1606GameRuleEntry{spec: spec}
			if spec.kind == gameRuleBool {
				entry.boolID = r1606BoolRuleIDFromCanonical(spec.name)
			} else {
				entry.intID = r1606IntRuleIDFromCanonical(spec.name)
			}
			index[spec.name] = entry
			if short, ok := strings.CutPrefix(spec.name, "minecraft:"); ok {
				index[short] = entry
			}
		}
		return index
	}()
	r1606BoolIDByCanonical = func() map[string]r1606BoolRuleID {
		index := make(map[string]r1606BoolRuleID, len(gameRuleSpecs))
		for _, spec := range gameRuleSpecs {
			if spec.kind == gameRuleBool {
				index[spec.name] = r1606BoolRuleIDFromCanonical(spec.name)
			}
		}
		return index
	}()
	r1606IntIDByCanonical = func() map[string]r1606IntRuleID {
		index := make(map[string]r1606IntRuleID, len(gameRuleSpecs))
		for _, spec := range gameRuleSpecs {
			if spec.kind == gameRuleInt {
				index[spec.name] = r1606IntRuleIDFromCanonical(spec.name)
			}
		}
		return index
	}()
	r1606RawInt0     = json.RawMessage("0")
	r1606RawInt1     = json.RawMessage("1")
	r1606RawInt3     = json.RawMessage("3")
	r1606RawInt8     = json.RawMessage("8")
	r1606RawInt10    = json.RawMessage("10")
	r1606RawInt24    = json.RawMessage("24")
	r1606RawInt80    = json.RawMessage("80")
	r1606RawInt100   = json.RawMessage("100")
	r1606RawInt128   = json.RawMessage("128")
	r1606RawInt32768 = json.RawMessage("32768")
	r1606RawInt65536 = json.RawMessage("65536")
)

type r1606BoolRuleID uint8

const (
	r1606BoolNone r1606BoolRuleID = iota
	r1606BoolAdvanceWeather
	r1606BoolAdvanceTime
	r1606BoolKeepInventory
	r1606BoolMobGriefing
	r1606BoolNaturalHealthRegen
	r1606BoolSpawnMobs
	r1606BoolShowDeathMessages
	r1606BoolBlockDrops
	r1606BoolMobDrops
	r1606BoolSpawnPhantoms
	r1606BoolEntityDrops
	r1606BoolRaids
	r1606BoolElytraMovementCheck
	r1606BoolPlayerMovementCheck
	r1606BoolImmediateRespawn
	r1606BoolLimitedCrafting
	r1606BoolCommandBlocksWork
	r1606BoolShowAdvancementMessages
	r1606BoolSpawnPatrols
	r1606BoolSpawnWanderingTraders
	r1606BoolSpawnWardens
	r1606BoolSpawnerBlocksWork
	r1606BoolSpreadVines
	r1606BoolLocatorBar
	r1606BoolFallDamage
	r1606BoolDrowningDamage
	r1606BoolFireDamage
	r1606BoolFreezeDamage
	r1606BoolPVP
	r1606BoolTNTExplodes
	r1606BoolEnderPearlsVanishOnDeath
	r1606BoolAllowEnteringNetherPortals
	r1606BoolCommandBlockOutput
	r1606BoolSpawnMonsters
	r1606BoolGlobalSoundEvents
	r1606BoolReducedDebugInfo
)

type r1606IntRuleID uint8

const (
	r1606IntNone r1606IntRuleID = iota
	r1606IntFireSpreadRadiusAroundPlayer
	r1606IntMaxCommandSequenceLength
	r1606IntMaxBlockModifications
	r1606IntPlayersSleepingPercentage
	r1606IntRandomTickSpeed
	r1606IntMaxSnowAccumulationHeight
	r1606IntRespawnRadius
	r1606IntMaxEntityCramming
	r1606IntMaxCommandForks
	r1606IntPlayersNetherPortalCreativeDelay
	r1606IntPlayersNetherPortalDefaultDelay
	r1606IntMaxMinecartSpeed
)

type r1606GameRuleEntry struct {
	spec   gameRuleSpec
	boolID r1606BoolRuleID
	intID  r1606IntRuleID
}

func r1606BoolRuleIDFromCanonical(canonical string) r1606BoolRuleID {
	switch canonical {
	case "minecraft:advance_weather":
		return r1606BoolAdvanceWeather
	case "minecraft:advance_time":
		return r1606BoolAdvanceTime
	case "minecraft:keep_inventory":
		return r1606BoolKeepInventory
	case "minecraft:mob_griefing":
		return r1606BoolMobGriefing
	case "minecraft:natural_health_regeneration":
		return r1606BoolNaturalHealthRegen
	case "minecraft:spawn_mobs":
		return r1606BoolSpawnMobs
	case "minecraft:show_death_messages":
		return r1606BoolShowDeathMessages
	case "minecraft:block_drops":
		return r1606BoolBlockDrops
	case "minecraft:mob_drops":
		return r1606BoolMobDrops
	case "minecraft:spawn_phantoms":
		return r1606BoolSpawnPhantoms
	case "minecraft:entity_drops":
		return r1606BoolEntityDrops
	case "minecraft:raids":
		return r1606BoolRaids
	case "minecraft:elytra_movement_check":
		return r1606BoolElytraMovementCheck
	case "minecraft:player_movement_check":
		return r1606BoolPlayerMovementCheck
	case "minecraft:immediate_respawn":
		return r1606BoolImmediateRespawn
	case "minecraft:limited_crafting":
		return r1606BoolLimitedCrafting
	case "minecraft:command_blocks_work":
		return r1606BoolCommandBlocksWork
	case "minecraft:show_advancement_messages":
		return r1606BoolShowAdvancementMessages
	case "minecraft:spawn_patrols":
		return r1606BoolSpawnPatrols
	case "minecraft:spawn_wandering_traders":
		return r1606BoolSpawnWanderingTraders
	case "minecraft:spawn_wardens":
		return r1606BoolSpawnWardens
	case "minecraft:spawner_blocks_work":
		return r1606BoolSpawnerBlocksWork
	case "minecraft:spread_vines":
		return r1606BoolSpreadVines
	case "minecraft:locator_bar":
		return r1606BoolLocatorBar
	case "minecraft:fall_damage":
		return r1606BoolFallDamage
	case "minecraft:drowning_damage":
		return r1606BoolDrowningDamage
	case "minecraft:fire_damage":
		return r1606BoolFireDamage
	case "minecraft:freeze_damage":
		return r1606BoolFreezeDamage
	case "minecraft:pvp":
		return r1606BoolPVP
	case "minecraft:tnt_explodes":
		return r1606BoolTNTExplodes
	case "minecraft:ender_pearls_vanish_on_death":
		return r1606BoolEnderPearlsVanishOnDeath
	case "minecraft:allow_entering_nether_using_portals":
		return r1606BoolAllowEnteringNetherPortals
	case "minecraft:command_block_output":
		return r1606BoolCommandBlockOutput
	case "minecraft:spawn_monsters":
		return r1606BoolSpawnMonsters
	case "minecraft:global_sound_events":
		return r1606BoolGlobalSoundEvents
	case "minecraft:reduced_debug_info":
		return r1606BoolReducedDebugInfo
	default:
		return r1606BoolNone
	}
}

func r1606IntRuleIDFromCanonical(canonical string) r1606IntRuleID {
	switch canonical {
	case "minecraft:fire_spread_radius_around_player":
		return r1606IntFireSpreadRadiusAroundPlayer
	case "minecraft:max_command_sequence_length":
		return r1606IntMaxCommandSequenceLength
	case "minecraft:max_block_modifications":
		return r1606IntMaxBlockModifications
	case "minecraft:players_sleeping_percentage":
		return r1606IntPlayersSleepingPercentage
	case "minecraft:random_tick_speed":
		return r1606IntRandomTickSpeed
	case "minecraft:max_snow_accumulation_height":
		return r1606IntMaxSnowAccumulationHeight
	case "minecraft:respawn_radius":
		return r1606IntRespawnRadius
	case "minecraft:max_entity_cramming":
		return r1606IntMaxEntityCramming
	case "minecraft:max_command_forks":
		return r1606IntMaxCommandForks
	case "minecraft:players_nether_portal_creative_delay":
		return r1606IntPlayersNetherPortalCreativeDelay
	case "minecraft:players_nether_portal_default_delay":
		return r1606IntPlayersNetherPortalDefaultDelay
	case "minecraft:max_minecart_speed":
		return r1606IntMaxMinecartSpeed
	default:
		return r1606IntNone
	}
}

func r1606RawInt(value int32) json.RawMessage {
	switch value {
	case 0:
		return r1606RawInt0
	case 1:
		return r1606RawInt1
	case 3:
		return r1606RawInt3
	case 8:
		return r1606RawInt8
	case 10:
		return r1606RawInt10
	case 24:
		return r1606RawInt24
	case 80:
		return r1606RawInt80
	case 100:
		return r1606RawInt100
	case 128:
		return r1606RawInt128
	case 32768:
		return r1606RawInt32768
	case 65536:
		return r1606RawInt65536
	default:
		return json.RawMessage(strconv.FormatInt(int64(value), 10))
	}
}

// normalizeGameRuleName 把合法的 1.21.11 规则名规整为 minecraft:<snake_case>。
// 不接受旧 camelCase 名称（例如 doDaylightCycle 会返回 ok=false）。
func normalizeGameRuleName(name string) (string, bool) {
	if entry, ok := r1606GameRuleEntries[name]; ok {
		return entry.spec.name, true
	}
	return "", false
}

func gameRuleSpecByName(name string) (gameRuleSpec, bool) {
	entry, ok := r1606GameRuleEntries[name]
	return entry.spec, ok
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

func (r *gameRuleState) r1606LoadBoolByID(id r1606BoolRuleID) (bool, bool) {
	switch id {
	case r1606BoolAdvanceWeather:
		return r.doWeatherCycle.Load(), true
	case r1606BoolAdvanceTime:
		return r.doDaylightCycle.Load(), true
	case r1606BoolKeepInventory:
		return r.keepInventory.Load(), true
	case r1606BoolMobGriefing:
		return r.mobGriefing.Load(), true
	case r1606BoolNaturalHealthRegen:
		return r.naturalRegeneration.Load(), true
	case r1606BoolSpawnMobs:
		return r.doMobSpawning.Load(), true
	case r1606BoolShowDeathMessages:
		return r.showDeathMessages.Load(), true
	case r1606BoolBlockDrops:
		return r.doTileDrops.Load(), true
	case r1606BoolMobDrops:
		return r.doMobLoot.Load(), true
	case r1606BoolSpawnPhantoms:
		return r.doInsomnia.Load(), true
	case r1606BoolEntityDrops:
		return r.doEntityDrops.Load(), true
	case r1606BoolRaids:
		return !r.raidsDisabled.Load(), true
	case r1606BoolElytraMovementCheck:
		return !r.elytraMovementCheckDisabled.Load(), true
	case r1606BoolPlayerMovementCheck:
		return !r.playerMovementCheckDisabled.Load(), true
	case r1606BoolImmediateRespawn:
		return r.immediateRespawnEnabled.Load(), true
	case r1606BoolLimitedCrafting:
		return r.limitedCraftingEnabled.Load(), true
	case r1606BoolCommandBlocksWork:
		return !r.commandBlocksWorkDisabled.Load(), true
	case r1606BoolShowAdvancementMessages:
		return !r.showAdvancementMessagesDisabled.Load(), true
	case r1606BoolSpawnPatrols:
		return !r.spawnPatrolsDisabled.Load(), true
	case r1606BoolSpawnWanderingTraders:
		return !r.spawnWanderingTradersDisabled.Load(), true
	case r1606BoolSpawnWardens:
		return !r.spawnWardensDisabled.Load(), true
	case r1606BoolSpawnerBlocksWork:
		return !r.spawnerBlocksWorkDisabled.Load(), true
	case r1606BoolSpreadVines:
		return !r.spreadVinesDisabled.Load(), true
	case r1606BoolLocatorBar:
		return !r.locatorBarDisabled.Load(), true
	case r1606BoolFallDamage:
		return !r.fallDamageDisabled.Load(), true
	case r1606BoolDrowningDamage:
		return !r.drowningDamageDisabled.Load(), true
	case r1606BoolFireDamage:
		return !r.fireDamageDisabled.Load(), true
	case r1606BoolFreezeDamage:
		return !r.freezeDamageDisabled.Load(), true
	case r1606BoolPVP:
		return !r.pvpDisabled.Load(), true
	case r1606BoolTNTExplodes:
		return !r.tntExplodesDisabled.Load(), true
	case r1606BoolEnderPearlsVanishOnDeath:
		return !r.enderPearlsVanishOnDeathDisabled.Load(), true
	case r1606BoolAllowEnteringNetherPortals:
		return !r.allowEnteringNetherPortalsDisabled.Load(), true
	case r1606BoolCommandBlockOutput:
		return !r.commandBlockOutputDisabled.Load(), true
	case r1606BoolSpawnMonsters:
		return !r.spawnMonstersDisabled.Load(), true
	case r1606BoolGlobalSoundEvents:
		return !r.globalSoundEventsDisabled.Load(), true
	case r1606BoolReducedDebugInfo:
		return r.reducedDebugInfoEnabled.Load(), true
	default:
		return false, false
	}
}

func (r *gameRuleState) r1606StoreBoolByID(id r1606BoolRuleID, value bool) bool {
	switch id {
	case r1606BoolAdvanceWeather:
		r.doWeatherCycle.Store(value)
	case r1606BoolAdvanceTime:
		r.doDaylightCycle.Store(value)
	case r1606BoolKeepInventory:
		r.keepInventory.Store(value)
	case r1606BoolMobGriefing:
		r.mobGriefing.Store(value)
	case r1606BoolNaturalHealthRegen:
		r.naturalRegeneration.Store(value)
	case r1606BoolSpawnMobs:
		r.doMobSpawning.Store(value)
	case r1606BoolShowDeathMessages:
		r.showDeathMessages.Store(value)
	case r1606BoolBlockDrops:
		r.doTileDrops.Store(value)
	case r1606BoolMobDrops:
		r.doMobLoot.Store(value)
	case r1606BoolSpawnPhantoms:
		r.doInsomnia.Store(value)
	case r1606BoolEntityDrops:
		r.doEntityDrops.Store(value)
	case r1606BoolRaids:
		r.raidsDisabled.Store(!value)
	case r1606BoolElytraMovementCheck:
		r.elytraMovementCheckDisabled.Store(!value)
	case r1606BoolPlayerMovementCheck:
		r.playerMovementCheckDisabled.Store(!value)
	case r1606BoolImmediateRespawn:
		r.immediateRespawnEnabled.Store(value)
	case r1606BoolLimitedCrafting:
		r.limitedCraftingEnabled.Store(value)
	case r1606BoolCommandBlocksWork:
		r.commandBlocksWorkDisabled.Store(!value)
	case r1606BoolShowAdvancementMessages:
		r.showAdvancementMessagesDisabled.Store(!value)
	case r1606BoolSpawnPatrols:
		r.spawnPatrolsDisabled.Store(!value)
	case r1606BoolSpawnWanderingTraders:
		r.spawnWanderingTradersDisabled.Store(!value)
	case r1606BoolSpawnWardens:
		r.spawnWardensDisabled.Store(!value)
	case r1606BoolSpawnerBlocksWork:
		r.spawnerBlocksWorkDisabled.Store(!value)
	case r1606BoolSpreadVines:
		r.spreadVinesDisabled.Store(!value)
	case r1606BoolLocatorBar:
		r.locatorBarDisabled.Store(!value)
	case r1606BoolFallDamage:
		r.fallDamageDisabled.Store(!value)
	case r1606BoolDrowningDamage:
		r.drowningDamageDisabled.Store(!value)
	case r1606BoolFireDamage:
		r.fireDamageDisabled.Store(!value)
	case r1606BoolFreezeDamage:
		r.freezeDamageDisabled.Store(!value)
	case r1606BoolPVP:
		r.pvpDisabled.Store(!value)
	case r1606BoolTNTExplodes:
		r.tntExplodesDisabled.Store(!value)
	case r1606BoolEnderPearlsVanishOnDeath:
		r.enderPearlsVanishOnDeathDisabled.Store(!value)
	case r1606BoolAllowEnteringNetherPortals:
		r.allowEnteringNetherPortalsDisabled.Store(!value)
	case r1606BoolCommandBlockOutput:
		r.commandBlockOutputDisabled.Store(!value)
	case r1606BoolSpawnMonsters:
		r.spawnMonstersDisabled.Store(!value)
	case r1606BoolGlobalSoundEvents:
		r.globalSoundEventsDisabled.Store(!value)
	case r1606BoolReducedDebugInfo:
		r.reducedDebugInfoEnabled.Store(value)
	default:
		return false
	}
	return true
}

func (r *gameRuleState) r1606LoadIntByID(id r1606IntRuleID) (int32, bool) {
	switch id {
	case r1606IntFireSpreadRadiusAroundPlayer:
		return r.fireSpreadRadiusValue(), true
	case r1606IntMaxCommandSequenceLength:
		return int32(r.maxCommandChainLengthLimit()), true
	case r1606IntMaxBlockModifications:
		return int32(r.commandModificationBlockLimitValue()), true
	case r1606IntPlayersSleepingPercentage:
		return r.playersSleepingPercentageValue(), true
	case r1606IntRandomTickSpeed:
		return r.randomTickSpeedValue(), true
	case r1606IntMaxSnowAccumulationHeight:
		return r.maxSnowAccumulationHeightValue(), true
	case r1606IntRespawnRadius:
		return r.respawnRadiusValue(), true
	case r1606IntMaxEntityCramming:
		return r.maxEntityCrammingValue(), true
	case r1606IntMaxCommandForks:
		return r.maxCommandForksValue(), true
	case r1606IntPlayersNetherPortalCreativeDelay:
		return r.playersNetherPortalCreativeDelayValue(), true
	case r1606IntPlayersNetherPortalDefaultDelay:
		return r.playersNetherPortalDefaultDelayValue(), true
	case r1606IntMaxMinecartSpeed:
		return r.maxMinecartSpeedValue(), true
	default:
		return 0, false
	}
}

func (r *gameRuleState) r1606StoreIntByID(id r1606IntRuleID, value int32) bool {
	switch id {
	case r1606IntFireSpreadRadiusAroundPlayer:
		r.fireSpreadRadiusDelta.Store(int64(value) - defaultFireSpreadRadiusAroundPlayer)
		r.fireSpreadRadiusAroundPlayer.Store(value)
	case r1606IntMaxCommandSequenceLength:
		r.maxCommandSequenceLengthDelta.Store(int64(value) - defaultMaxCommandChainLength)
		r.maxCommandChainLength.Store(value)
	case r1606IntMaxBlockModifications:
		r.maxBlockModificationsDelta.Store(int64(value) - defaultCommandModificationBlockLimit)
		r.commandModificationBlockLimit.Store(value)
	case r1606IntPlayersSleepingPercentage:
		r.playersSleepingPercentageDelta.Store(int64(value) - defaultPlayersSleepingPercentage)
	case r1606IntRandomTickSpeed:
		r.randomTickSpeedDelta.Store(int64(value) - defaultRandomTickSpeed)
	case r1606IntMaxSnowAccumulationHeight:
		r.maxSnowAccumulationHeightDelta.Store(int64(value) - defaultMaxSnowAccumulationHeight)
	case r1606IntRespawnRadius:
		r.respawnRadiusDelta.Store(int64(value) - defaultRespawnRadius)
	case r1606IntMaxEntityCramming:
		r.maxEntityCrammingDelta.Store(int64(value) - defaultMaxEntityCramming)
	case r1606IntMaxCommandForks:
		r.maxCommandForksDelta.Store(int64(value) - defaultMaxCommandForks)
	case r1606IntPlayersNetherPortalCreativeDelay:
		r.playersNetherPortalCreativeDelta.Store(int64(value) - defaultPlayersNetherPortalCreativeWait)
	case r1606IntPlayersNetherPortalDefaultDelay:
		r.playersNetherPortalDefaultDelta.Store(int64(value) - defaultPlayersNetherPortalDefaultWait)
	case r1606IntMaxMinecartSpeed:
		r.maxMinecartSpeedDelta.Store(int64(value) - defaultMaxMinecartSpeed)
	default:
		return false
	}
	return true
}

func (r *gameRuleState) loadBool(canonical string) (bool, bool) {
	return r.r1606LoadBoolByID(r1606BoolIDByCanonical[canonical])
}

func (r *gameRuleState) storeBool(canonical string, value bool) bool {
	return r.r1606StoreBoolByID(r1606BoolIDByCanonical[canonical], value)
}

func (r *gameRuleState) loadInt(canonical string) (int32, bool) {
	return r.r1606LoadIntByID(r1606IntIDByCanonical[canonical])
}

func (r *gameRuleState) storeInt(canonical string, value int32) bool {
	return r.r1606StoreIntByID(r1606IntIDByCanonical[canonical], value)
}

// get 返回规则的字符串值。支持 minecraft:<snake_case> 与省略命名空间的 <snake_case>。
func (r *gameRuleState) get(name string) (string, bool) {
	entry, ok := r1606GameRuleEntries[name]
	if !ok {
		return "", false
	}
	if entry.spec.kind == gameRuleBool {
		value, ok := r.r1606LoadBoolByID(entry.boolID)
		if !ok {
			return "", false
		}
		if value {
			return "true", true
		}
		return "false", true
	}
	value, ok := r.r1606LoadIntByID(entry.intID)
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
	entry, ok := r1606GameRuleEntries[name]
	if !ok {
		if mig, legacy := legacyGameRuleMigrations[name]; legacy {
			return fmt.Errorf("未知游戏规则 %q（1.21.11 已迁移为 %s）", name, mig.canonical)
		}
		return fmt.Errorf("未知游戏规则 %q", name)
	}
	spec := entry.spec
	if spec.kind == gameRuleBool {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return fmt.Errorf("规则 %s 需要 true/false", spec.name)
		}
		if !r.r1606StoreBoolByID(entry.boolID, parsed) {
			return fmt.Errorf("规则 %s 不是布尔规则", spec.name)
		}
		return nil
	}
	parsed, err := validateIntRuleValue(spec, value)
	if err != nil {
		return err
	}
	if !r.r1606StoreIntByID(entry.intID, parsed) {
		return fmt.Errorf("规则 %s 不是整数规则", spec.name)
	}
	return nil
}

// 语义辅助读取器（保证零值 gameRuleState 也能读出原版默认值）。

func clampGameRuleInt64(val, minVal, maxVal int64) int32 {
	if val < minVal {
		return int32(minVal)
	}
	if val > maxVal {
		return int32(maxVal)
	}
	return int32(val)
}

func (r *gameRuleState) fireSpreadRadiusValue() int32 {
	if delta := r.fireSpreadRadiusDelta.Load(); delta != 0 {
		return clampGameRuleInt64(int64(defaultFireSpreadRadiusAroundPlayer)+delta, -1, math.MaxInt32)
	}
	// 兼容直接对 fireSpreadRadiusAroundPlayer.Store(...) 赋值的旧测试。
	if mirror := r.fireSpreadRadiusAroundPlayer.Load(); mirror != 0 {
		if mirror < -1 {
			return -1
		}
		return mirror
	}
	return defaultFireSpreadRadiusAroundPlayer
}

// maxCommandChainLengthLimit 返回命令序列长度上限（minecraft:max_command_sequence_length）。
// 下限为 0（0 表示禁止命令序列执行）；未调用 reset 的零值状态返回默认值 65536。
func (r *gameRuleState) maxCommandChainLengthLimit() int {
	return int(clampGameRuleInt64(int64(defaultMaxCommandChainLength)+r.maxCommandSequenceLengthDelta.Load(), 0, 1048576))
}

// commandModificationBlockLimitValue 返回 /fill、/clone 等批量方块修改命令的上限。
func (r *gameRuleState) commandModificationBlockLimitValue() int64 {
	return int64(clampGameRuleInt64(int64(defaultCommandModificationBlockLimit)+r.maxBlockModificationsDelta.Load(), 1, 1048576))
}

func (r *gameRuleState) playersSleepingPercentageValue() int32 {
	return clampGameRuleInt64(int64(defaultPlayersSleepingPercentage)+r.playersSleepingPercentageDelta.Load(), 0, math.MaxInt32)
}

func (r *gameRuleState) randomTickSpeedValue() int32 {
	return clampGameRuleInt64(int64(defaultRandomTickSpeed)+r.randomTickSpeedDelta.Load(), 0, 4096)
}

func (r *gameRuleState) maxSnowAccumulationHeightValue() int32 {
	return clampGameRuleInt64(int64(defaultMaxSnowAccumulationHeight)+r.maxSnowAccumulationHeightDelta.Load(), 0, 8)
}

func (r *gameRuleState) respawnRadiusValue() int32 {
	return clampGameRuleInt64(int64(defaultRespawnRadius)+r.respawnRadiusDelta.Load(), 0, 10000)
}

func (r *gameRuleState) maxEntityCrammingValue() int32 {
	return clampGameRuleInt64(int64(defaultMaxEntityCramming)+r.maxEntityCrammingDelta.Load(), 0, 1024)
}

func (r *gameRuleState) maxCommandForksValue() int32 {
	return clampGameRuleInt64(int64(defaultMaxCommandForks)+r.maxCommandForksDelta.Load(), 0, 65536)
}

func (r *gameRuleState) playersNetherPortalCreativeDelayValue() int32 {
	return clampGameRuleInt64(int64(defaultPlayersNetherPortalCreativeWait)+r.playersNetherPortalCreativeDelta.Load(), 0, math.MaxInt32)
}

func (r *gameRuleState) playersNetherPortalDefaultDelayValue() int32 {
	return clampGameRuleInt64(int64(defaultPlayersNetherPortalDefaultWait)+r.playersNetherPortalDefaultDelta.Load(), 0, math.MaxInt32)
}

func (r *gameRuleState) maxMinecartSpeedValue() int32 {
	return clampGameRuleInt64(int64(defaultMaxMinecartSpeed)+r.maxMinecartSpeedDelta.Load(), 1, 1000)
}

func (r *gameRuleState) raidsEnabled() bool { return !r.raidsDisabled.Load() }
func (r *gameRuleState) elytraMovementCheckEnabled() bool {
	return !r.elytraMovementCheckDisabled.Load()
}
func (r *gameRuleState) playerMovementCheckEnabled() bool {
	return !r.playerMovementCheckDisabled.Load()
}
func (r *gameRuleState) commandBlocksWorkEnabled() bool { return !r.commandBlocksWorkDisabled.Load() }
func (r *gameRuleState) spawnPatrolsEnabled() bool      { return !r.spawnPatrolsDisabled.Load() }
func (r *gameRuleState) spawnWanderingTradersEnabled() bool {
	return !r.spawnWanderingTradersDisabled.Load()
}
func (r *gameRuleState) spawnWardensEnabled() bool      { return !r.spawnWardensDisabled.Load() }
func (r *gameRuleState) spawnerBlocksWorkEnabled() bool { return !r.spawnerBlocksWorkDisabled.Load() }
func (r *gameRuleState) spreadVinesEnabled() bool       { return !r.spreadVinesDisabled.Load() }
func (r *gameRuleState) fallDamageEnabled() bool        { return !r.fallDamageDisabled.Load() }
func (r *gameRuleState) drowningDamageEnabled() bool    { return !r.drowningDamageDisabled.Load() }
func (r *gameRuleState) fireDamageEnabled() bool        { return !r.fireDamageDisabled.Load() }
func (r *gameRuleState) freezeDamageEnabled() bool      { return !r.freezeDamageDisabled.Load() }
func (r *gameRuleState) pvpEnabled() bool               { return !r.pvpDisabled.Load() }
func (r *gameRuleState) tntExplodesEnabled() bool       { return !r.tntExplodesDisabled.Load() }
func (r *gameRuleState) allowEnteringNetherPortals() bool {
	return !r.allowEnteringNetherPortalsDisabled.Load()
}
func (r *gameRuleState) spawnMonstersEnabled() bool { return !r.spawnMonstersDisabled.Load() }

// raw 返回用于 level.json 的规范规则值（键名为 minecraft:<snake_case>）。
func (r *gameRuleState) raw() map[string]json.RawMessage {
	values := make(map[string]json.RawMessage, len(gameRuleSpecs))
	for _, spec := range gameRuleSpecs {
		if spec.kind == gameRuleBool {
			if value, ok := r.r1606LoadBoolByID(r1606BoolIDByCanonical[spec.name]); ok {
				if value {
					values[spec.name] = gameRuleRawTrue
				} else {
					values[spec.name] = gameRuleRawFalse
				}
			}
			continue
		}
		if value, ok := r.r1606LoadIntByID(r1606IntIDByCanonical[spec.name]); ok {
			values[spec.name] = r1606RawInt(value)
		}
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

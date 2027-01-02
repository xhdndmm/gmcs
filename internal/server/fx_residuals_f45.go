//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F45 音效/粒子残差：只新增客户端可见的 Sound Effect / Level Particles 广播，
// 不改变已有方块、容器、生物、投射物或传送门状态机。
//
// 这些效果大多是原版客户端的 animateTick/levelEvent 观感（脚步、熔炉/营火
// 环境音、传送门环境音、附魔台符文粒子等）。gmcs 没有逐 tick 的客户端渲染
// 线程，因此由服务端在既有状态变化点补广播；音高/数量按可核对的事件参数
// 近似，缺失注册表条目时静默跳过。方块 SoundType 分组按名称前缀近似，
// 未覆盖的方块回退到 stone，避免为不存在的音效名发送空包。

const (
	// fxFurnaceCrackleIntervalF45 是熔炉环境音的节拍（tick）。原版由客户端
	// 随机播放，这里用固定节拍保证可测试且不随实体数量放大。
	fxFurnaceCrackleIntervalF45 = 80
	// fxPortalAmbientIntervalF45 是传送门环境音的节流节拍（tick）。
	fxPortalAmbientIntervalF45 = 40
	// fxCrossbowLoadingStartF45 是弩开始装填的音效（1.21.11 sound_event）。
	fxCrossbowLoadingStartF45 = "minecraft:item.crossbow.loading_start"
	// fxCrossbowLoadingEndF45 是装填完成的音效（1.21.11 sound_event）。
	fxCrossbowLoadingEndF45 = "minecraft:item.crossbow.loading_end"
)

type r1308FXStaticIDs struct {
	furnaceCrackle       cachedStaticID
	blastFurnaceCrackle  cachedStaticID
	smokerSmoke          cachedStaticID
	splashPotionBreak    cachedStaticID
	shieldBreak          cachedStaticID
	experienceBottle     cachedStaticID
	fireAmbient          cachedStaticID
	campfireCrackle      cachedStaticID
	portalAmbient        cachedStaticID
	respawnAnchorDeplete cachedStaticID
	crossbowLoadStart    cachedStaticID
	crossbowLoadEnd      cachedStaticID

	enchantParticle      cachedStaticID
	splashParticle       cachedStaticID
	portalParticle       cachedStaticID
	itemSlimeParticle    cachedStaticID
	campfireCosySmoke    cachedStaticID
	campfireSignalSmoke  cachedStaticID
	itemSnowballParticle cachedStaticID

	enderChestOpen       cachedStaticID
	enderChestClose      cachedStaticID
	chestOpen            cachedStaticID
	chestClose           cachedStaticID
	barrelOpen           cachedStaticID
	barrelClose          cachedStaticID
	shulkerOpen          cachedStaticID
	shulkerClose         cachedStaticID
	copperChestOpen      cachedStaticID
	copperChestClose     cachedStaticID
	copperWeatheredOpen  cachedStaticID
	copperWeatheredClose cachedStaticID
	copperOxidizedOpen   cachedStaticID
	copperOxidizedClose  cachedStaticID
}

func r1308LookupStaticID(reg, name string) cachedStaticID {
	id, ok := registry.StaticEntryID(reg, name)
	return cachedStaticID{id: id, ok: ok}
}

var r1308FXStaticTable = sync.OnceValue(func() r1308FXStaticIDs {
	return r1308FXStaticIDs{
		furnaceCrackle:       r1308LookupStaticID("minecraft:sound_event", "minecraft:block.furnace.fire_crackle"),
		blastFurnaceCrackle:  r1308LookupStaticID("minecraft:sound_event", "minecraft:block.blastfurnace.fire_crackle"),
		smokerSmoke:          r1308LookupStaticID("minecraft:sound_event", "minecraft:block.smoker.smoke"),
		splashPotionBreak:    r1308LookupStaticID("minecraft:sound_event", "minecraft:entity.splash_potion.break"),
		shieldBreak:          r1308LookupStaticID("minecraft:sound_event", "minecraft:item.shield.break"),
		experienceBottle:     r1308LookupStaticID("minecraft:sound_event", "minecraft:entity.experience_bottle.throw"),
		fireAmbient:          r1308LookupStaticID("minecraft:sound_event", "minecraft:block.fire.ambient"),
		campfireCrackle:      r1308LookupStaticID("minecraft:sound_event", "minecraft:block.campfire.crackle"),
		portalAmbient:        r1308LookupStaticID("minecraft:sound_event", "minecraft:block.portal.ambient"),
		respawnAnchorDeplete: r1308LookupStaticID("minecraft:sound_event", "minecraft:block.respawn_anchor.deplete"),
		crossbowLoadStart:    r1308LookupStaticID("minecraft:sound_event", fxCrossbowLoadingStartF45),
		crossbowLoadEnd:      r1308LookupStaticID("minecraft:sound_event", fxCrossbowLoadingEndF45),

		enchantParticle:      r1308LookupStaticID("minecraft:particle_type", "minecraft:enchant"),
		splashParticle:       r1308LookupStaticID("minecraft:particle_type", "minecraft:splash"),
		portalParticle:       r1308LookupStaticID("minecraft:particle_type", "minecraft:portal"),
		itemSlimeParticle:    r1308LookupStaticID("minecraft:particle_type", "minecraft:item_slime"),
		campfireCosySmoke:    r1308LookupStaticID("minecraft:particle_type", "minecraft:campfire_cosy_smoke"),
		campfireSignalSmoke:  r1308LookupStaticID("minecraft:particle_type", "minecraft:campfire_signal_smoke"),
		itemSnowballParticle: r1308LookupStaticID("minecraft:particle_type", "minecraft:item_snowball"),

		enderChestOpen:       r1308LookupStaticID("minecraft:sound_event", "minecraft:block.ender_chest.open"),
		enderChestClose:      r1308LookupStaticID("minecraft:sound_event", "minecraft:block.ender_chest.close"),
		chestOpen:            r1308LookupStaticID("minecraft:sound_event", "minecraft:block.chest.open"),
		chestClose:           r1308LookupStaticID("minecraft:sound_event", "minecraft:block.chest.close"),
		barrelOpen:           r1308LookupStaticID("minecraft:sound_event", "minecraft:block.barrel.open"),
		barrelClose:          r1308LookupStaticID("minecraft:sound_event", "minecraft:block.barrel.close"),
		shulkerOpen:          r1308LookupStaticID("minecraft:sound_event", "minecraft:block.shulker_box.open"),
		shulkerClose:         r1308LookupStaticID("minecraft:sound_event", "minecraft:block.shulker_box.close"),
		copperChestOpen:      r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest.open"),
		copperChestClose:     r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest.close"),
		copperWeatheredOpen:  r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest_weathered.open"),
		copperWeatheredClose: r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest_weathered.close"),
		copperOxidizedOpen:   r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest_oxidized.open"),
		copperOxidizedClose:  r1308LookupStaticID("minecraft:sound_event", "minecraft:block.copper_chest_oxidized.close"),
	}
})

var (
	r1308SoundIDCache    sync.Map
	r1308ParticleIDCache sync.Map
)

func r1308CachedSoundID(name string) cachedStaticID {
	if v, ok := r1308SoundIDCache.Load(name); ok {
		return v.(cachedStaticID)
	}
	entry := r1308LookupStaticID("minecraft:sound_event", name)
	r1308SoundIDCache.Store(name, entry)
	return entry
}

func r1308CachedParticleID(name string) cachedStaticID {
	if v, ok := r1308ParticleIDCache.Load(name); ok {
		return v.(cachedStaticID)
	}
	entry := r1308LookupStaticID("minecraft:particle_type", name)
	r1308ParticleIDCache.Store(name, entry)
	return entry
}

func (s *Server) r1308BroadcastSoundID(dim world.Dimension, x, y, z float64, sound cachedStaticID, category int32, volume, pitch float32) {
	if !sound.ok {
		return
	}
	packet := protocol.EncodeSoundEffect(sound.id, category, x, y, z, volume, pitch, 0)
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

func (s *Server) r1308BroadcastParticleID(dim world.Dimension, x, y, z float64, distX, distY, distZ, speed float32, count int32, particle cachedStaticID) {
	if !particle.ok {
		return
	}
	packet := protocol.EncodeLevelParticles(x, y, z, distX, distY, distZ, speed, count, particle.id, false)
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

// broadcastSoundF45 在方块/实体中心广播一个无实体来源音效。
func (s *Server) broadcastSoundF45(dim world.Dimension, x, y, z float64, name string, category int32, volume, pitch float32) {
	s.r1308BroadcastSoundID(dim, x, y, z, r1308CachedSoundID(name), category, volume, pitch)
}

// broadcastParticleF45 广播一个无额外参数（ParticleOptions 为空）的粒子簇。
func (s *Server) broadcastParticleF45(dim world.Dimension, x, y, z float64, distX, distY, distZ, speed float32, count int32, name string) {
	s.r1308BroadcastParticleID(dim, x, y, z, distX, distY, distZ, speed, count, r1308CachedParticleID(name))
}

// fxBlockSoundGroupF45 按方块名近似原版 SoundType 分组。原版 SoundType 是
// BlockBehaviour.Properties 的字段，gmcs 的方块状态表不保存该信息，因此这里
// 用注册名归类；只用于音效，不参与任何玩法判定。
func fxBlockSoundGroupF45(name string) string {
	switch {
	case name == "minecraft:snow" || name == "minecraft:snow_block":
		return "snow"
	case strings.Contains(name, "powder_snow"):
		return "powder_snow"
	case strings.Contains(name, "leaves") || strings.Contains(name, "grass") ||
		strings.Contains(name, "moss") || strings.Contains(name, "vine") ||
		strings.Contains(name, "azalea") || strings.Contains(name, "dripleaf") ||
		strings.Contains(name, "roots") || strings.Contains(name, "nylium") ||
		strings.Contains(name, "wart_block") || strings.Contains(name, "shroomlight") ||
		strings.Contains(name, "spore_blossom") || strings.Contains(name, "nether_sprouts") ||
		name == "minecraft:lily_pad" || name == "minecraft:leaf_litter" ||
		name == "minecraft:big_dripleaf" || name == "minecraft:small_dripleaf":
		return "grass"
	case strings.Contains(name, "cherry"):
		return "cherry_wood"
	case strings.Contains(name, "bamboo"):
		return "bamboo_wood"
	case strings.Contains(name, "crimson") || strings.Contains(name, "warped"):
		return "nether_wood"
	case strings.Contains(name, "deepslate"):
		return "deepslate"
	case strings.Contains(name, "copper"):
		return "copper"
	case strings.Contains(name, "amethyst"):
		return "amethyst_block"
	case strings.Contains(name, "sculk"):
		return "sculk"
	case strings.Contains(name, "coral"):
		return "coral_block"
	case strings.Contains(name, "glass"):
		return "glass"
	case strings.Contains(name, "wool") || strings.Contains(name, "carpet"):
		return "wool"
	case strings.Contains(name, "soul_sand"):
		return "soul_sand"
	case strings.Contains(name, "soul_soil"):
		return "soul_soil"
	case strings.Contains(name, "sand"):
		return "sand"
	case strings.Contains(name, "gravel"):
		return "gravel"
	case strings.Contains(name, "slime"):
		return "slime_block"
	case strings.Contains(name, "honey"):
		return "honey_block"
	case strings.Contains(name, "mud"):
		return "mud"
	case strings.Contains(name, "tuff"):
		return "tuff"
	case strings.Contains(name, "calcite"):
		return "calcite"
	case strings.Contains(name, "dripstone"):
		return "dripstone_block"
	case strings.Contains(name, "basalt"):
		return "basalt"
	case strings.Contains(name, "netherrack"):
		return "netherrack"
	case strings.Contains(name, "blackstone"):
		return "gilded_blackstone"
	case strings.Contains(name, "bone_block"):
		return "bone_block"
	case strings.Contains(name, "candle"):
		return "candle"
	case strings.Contains(name, "sponge"):
		return "sponge"
	case strings.Contains(name, "ladder"):
		return "ladder"
	case strings.Contains(name, "lantern"):
		return "lantern"
	case strings.Contains(name, "chain"):
		return "chain"
	case strings.Contains(name, "anvil"):
		return "anvil"
	case strings.Contains(name, "scaffolding"):
		return "scaffolding"
	case strings.Contains(name, "decorated_pot"):
		return "decorated_pot"
	case fxWoodBlockNameF45(name):
		return "wood"
	default:
		return "stone"
	}
}

var fxWoodBlockSuffixesF45 = [...]string{
	"_planks", "_log", "_wood", "_stem", "_hyphae", "_fence", "_fence_gate",
	"_door", "_trapdoor", "_stairs", "_slab", "_sign", "_button",
	"_pressure_plate", "_boat", "_raft", "_mosaic", "_hanging_sign",
}

var (
	fxBlockSoundGroupCacheF45 sync.Map
	fxPlaceSoundNameCacheF45  sync.Map
	fxStepSoundNameCacheF45   sync.Map
)

func cachedBlockSoundGroupF45(name string) string {
	if v, ok := fxBlockSoundGroupCacheF45.Load(name); ok {
		return v.(string)
	}
	group := fxBlockSoundGroupF45(name)
	fxBlockSoundGroupCacheF45.Store(name, group)
	return group
}

func cachedPlaceSoundNameF45(group string) string {
	if v, ok := fxPlaceSoundNameCacheF45.Load(group); ok {
		return v.(string)
	}
	name := "minecraft:block." + group + ".place"
	fxPlaceSoundNameCacheF45.Store(group, name)
	return name
}

func cachedStepSoundNameF45(group string) string {
	if v, ok := fxStepSoundNameCacheF45.Load(group); ok {
		return v.(string)
	}
	name := "minecraft:block." + group + ".step"
	fxStepSoundNameCacheF45.Store(group, name)
	return name
}

// fxWoodBlockNameF45 报告方块名是否属于木质 SoundType 家族。
func fxWoodBlockNameF45(name string) bool {
	for _, suffix := range fxWoodBlockSuffixesF45 {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	switch name {
	case "minecraft:crafting_table", "minecraft:cartography_table", "minecraft:fletching_table",
		"minecraft:smithing_table", "minecraft:loom", "minecraft:barrel", "minecraft:chest",
		"minecraft:trapped_chest", "minecraft:bookshelf", "minecraft:lectern",
		"minecraft:composter", "minecraft:beehive", "minecraft:bee_nest":
		return true
	}
	return false
}

type r1308BlockSoundEntry struct {
	place cachedStaticID
	step  cachedStaticID
}

type r1808BlockSoundTableData struct {
	stateGroup []uint8
	groups     []r1308BlockSoundEntry
}

var r1808BlockSoundTable = sync.OnceValue(func() r1808BlockSoundTableData {
	var maxState uint16
	for _, def := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End > maxState {
			maxState = r.End
		}
	}
	stateGroup := make([]uint8, int(maxState)+1)
	groups := make([]r1308BlockSoundEntry, 1, 48) // index 0 = unknown
	groupIdx := make(map[string]uint8, 48)
	for name, def := range registry.BlockStateIDs {
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		group := cachedBlockSoundGroupF45(name)
		idx, exists := groupIdx[group]
		if !exists {
			if len(groups) >= 255 {
				continue
			}
			idx = uint8(len(groups))
			groupIdx[group] = idx
			groups = append(groups, r1308BlockSoundEntry{
				place: r1308CachedSoundID(cachedPlaceSoundNameF45(group)),
				step:  r1308CachedSoundID(cachedStepSoundNameF45(group)),
			})
		}
		for st := int(r.Start); st <= int(r.End) && st < len(stateGroup); st++ {
			stateGroup[st] = idx
		}
	}
	return r1808BlockSoundTableData{stateGroup: stateGroup, groups: groups}
})

func (s *Server) r1308BlockSoundForState(state uint16) (r1308BlockSoundEntry, bool) {
	t := r1808BlockSoundTable()
	if int(state) < len(t.stateGroup) {
		if idx := t.stateGroup[state]; idx > 0 {
			return t.groups[idx], true
		}
	}
	return r1308BlockSoundEntry{}, false
}

// playBlockPlaceSoundF45 广播方块放置音效（原版 BlockItem.place 的
// SoundType.getPlaceSound，SoundSource.BLOCKS）。音高取 0.8（原版
// SoundType 的默认 pitch 乘 0.8）。
func (s *Server) playBlockPlaceSoundF45(dim world.Dimension, x, y, z int, state uint16) {
	entry, ok := s.r1308BlockSoundForState(state)
	if !ok {
		return
	}
	s.r1308BroadcastSoundID(dim, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
		entry.place, protocol.SoundCategoryBlock, 1, 0.8)
}

// playPlayerFootstepSoundF45 广播玩家脚步（原版 Entity.playStepSound 的
// SoundType.getStepSound，音量 0.15、音高 1.0）。只在既有 notePlayerStep
// 节拍上调用，不新增行走距离状态。
func (s *Server) playPlayerFootstepSoundF45(sess *session, x, y, z float64) {
	if sess == nil {
		return
	}
	w := sess.playerWorld()
	if w == nil {
		return
	}
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	by := int(math.Floor(y - 0.01))
	state := w.BlockAtNoLoad(bx, by, bz)
	if state == world.AirBlock {
		by = int(math.Floor(y - 0.51))
		state = w.BlockAtNoLoad(bx, by, bz)
	}
	if state == world.AirBlock || isWaterState(state) || isLavaState(state) {
		return
	}
	entry, ok := s.r1308BlockSoundForState(state)
	if !ok {
		return
	}
	s.r1308BroadcastSoundID(sess.dimensionID(), x, y, z, entry.step,
		protocol.SoundCategoryPlayer, 0.15, 1)
}

// fxContainerSoundNameF45 返回容器开合音效名。原版 ChestBlock/BarrelBlock/
// ShulkerBoxBlock/EnderChestBlock 使用各自的 BlockSetType；铜箱按氧化等级
// 选择三套音效（打蜡变体复用未打蜡等级）。
func fxContainerSoundNameF45(name string, open bool) (string, bool) {
	switch {
	case name == "minecraft:ender_chest":
		if open {
			return "minecraft:block.ender_chest.open", true
		}
		return "minecraft:block.ender_chest.close", true
	case name == "minecraft:chest" || name == "minecraft:trapped_chest":
		if open {
			return "minecraft:block.chest.open", true
		}
		return "minecraft:block.chest.close", true
	case name == "minecraft:barrel":
		if open {
			return "minecraft:block.barrel.open", true
		}
		return "minecraft:block.barrel.close", true
	case strings.Contains(name, "shulker_box"):
		if open {
			return "minecraft:block.shulker_box.open", true
		}
		return "minecraft:block.shulker_box.close", true
	case strings.Contains(name, "copper_chest"):
		if strings.Contains(name, "oxidized") {
			if open {
				return "minecraft:block.copper_chest_oxidized.open", true
			}
			return "minecraft:block.copper_chest_oxidized.close", true
		}
		if strings.Contains(name, "weathered") {
			if open {
				return "minecraft:block.copper_chest_weathered.open", true
			}
			return "minecraft:block.copper_chest_weathered.close", true
		}
		if open {
			return "minecraft:block.copper_chest.open", true
		}
		return "minecraft:block.copper_chest.close", true
	}
	return "", false
}

func r1308ContainerSoundID(name string, open bool) cachedStaticID {
	t := r1308FXStaticTable()
	switch {
	case name == "minecraft:ender_chest":
		if open {
			return t.enderChestOpen
		}
		return t.enderChestClose
	case name == "minecraft:chest" || name == "minecraft:trapped_chest":
		if open {
			return t.chestOpen
		}
		return t.chestClose
	case name == "minecraft:barrel":
		if open {
			return t.barrelOpen
		}
		return t.barrelClose
	case strings.Contains(name, "shulker_box"):
		if open {
			return t.shulkerOpen
		}
		return t.shulkerClose
	case strings.Contains(name, "copper_chest"):
		if strings.Contains(name, "oxidized") {
			if open {
				return t.copperOxidizedOpen
			}
			return t.copperOxidizedClose
		}
		if strings.Contains(name, "weathered") {
			if open {
				return t.copperWeatheredOpen
			}
			return t.copperWeatheredClose
		}
		if open {
			return t.copperChestOpen
		}
		return t.copperChestClose
	}
	return cachedStaticID{}
}

// playContainerOpenCloseSoundF45 广播容器开合音效（方块中心、SoundSource.BLOCKS，
// 音高 0.9–1.0，与 playBlockOpenSound 的门类音效参数一致）。
func (s *Server) playContainerOpenCloseSoundF45(dim world.Dimension, pos [3]int, name string, open bool) {
	sound := r1308ContainerSoundID(name, open)
	if !sound.ok {
		return
	}
	s.playBlockOpenSound(dim, pos, sound.id)
}

// playFurnaceAmbientSoundF45 按固定节拍广播熔炉/高炉/烟熏炉环境音。
// 原版该音效由客户端 animateTick 播放，服务端广播用于无客户端动画的观感。
func (s *Server) playFurnaceAmbientSoundF45(state *furnaceState) {
	state.mu.Lock()
	lit, dim, pos, kind := state.lit, state.dim, state.pos, state.kind
	state.mu.Unlock()
	if !lit {
		return
	}
	tick := s.gameTicks.Load()
	if (tick+int64(pos[0]*31+pos[2]*17))%fxFurnaceCrackleIntervalF45 != 0 {
		return
	}
	t := r1308FXStaticTable()
	sound := t.furnaceCrackle
	switch kind {
	case registry.CookingBlasting:
		sound = t.blastFurnaceCrackle
	case registry.CookingSmoking:
		sound = t.smokerSmoke
	}
	s.r1308BroadcastSoundID(dim, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5,
		sound, protocol.SoundCategoryBlock, 0.5, 1)
}

// playEnchantingGlyphParticlesF45 在附魔台周围广播符文粒子近似原版
// EnchantmentTableBlock.animateTick 的书架符文。只发无参数 enchant 粒子。
func (s *Server) playEnchantingGlyphParticlesF45(state *enchantingState) {
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	s.r1308BroadcastParticleID(dim, float64(pos[0])+0.5, float64(pos[1])+1.1, float64(pos[2])+0.5,
		0.6, 0.5, 0.6, 0.1, 12, r1308FXStaticTable().enchantParticle)
}

// playPotionBreakSoundF45 广播喷溅/滞留药水碎裂音效（原版
// ThrownPotion.onHit 的 entity.splash_potion.break）。
func (s *Server) playPotionBreakSoundF45(dim world.Dimension, x, y, z float64) {
	pitch := 0.8 + s.fxNextFloat()*0.4
	s.r1308BroadcastSoundID(dim, x, y, z, r1308FXStaticTable().splashPotionBreak,
		protocol.SoundCategoryNeutral, 1, pitch)
}

// playPotionBreakParticlesF45 广播药水碎裂的水花粒子（原版 2002 世界事件
// 的 splash 粒子；gmcs 直接使用 Level Particles，避免依赖客户端事件表）。
func (s *Server) playPotionBreakParticlesF45(dim world.Dimension, x, y, z float64) {
	s.r1308BroadcastParticleID(dim, x, y, z, 0.3, 0.3, 0.3, 0.1, 24, r1308FXStaticTable().splashParticle)
}

// fishingWaterEntryParticleF45 返回钓鱼浮标首次入水时的水花粒子。
func fishingWaterEntryParticleF45(dim world.Dimension, x, y, z float64) (fishingParticle, bool) {
	p := r1308FXStaticTable().splashParticle
	if !p.ok {
		return fishingParticle{}, false
	}
	return fishingParticle{
		dim: dim, x: x, y: y, z: z,
		distX: 0.2, distY: 0.2, distZ: 0.2, speed: 0.1, count: 8, id: p.id,
	}, true
}

// playCrossbowLoadingSoundF45 广播弩的装填阶段音效（SoundSource.PLAYERS）。
func (s *Server) playCrossbowLoadingSoundF45(player *session, soundName string) {
	if player == nil {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	var sound cachedStaticID
	switch soundName {
	case fxCrossbowLoadingStartF45:
		sound = r1308FXStaticTable().crossbowLoadStart
	case fxCrossbowLoadingEndF45:
		sound = r1308FXStaticTable().crossbowLoadEnd
	default:
		sound = r1308CachedSoundID(soundName)
	}
	s.r1308BroadcastSoundID(player.dimensionID(), x, y+player.eyeHeight(), z,
		sound, protocol.SoundCategoryPlayer, 1, 1)
}

// playShieldBreakSoundF45 在盾牌耐久耗尽时广播 item.shield.break。
func (s *Server) playShieldBreakSoundF45(player *session) {
	if player == nil {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	s.r1308BroadcastSoundID(player.dimensionID(), x, y+player.eyeHeight(), z,
		r1308FXStaticTable().shieldBreak, protocol.SoundCategoryPlayer, 1, 1)
}

// endermanTeleportParticlePacketF45 构造末影人传送的 portal 粒子包。原版
// Enderman.teleport 在起点与终点各生成一簇 PORTAL 粒子。
func endermanTeleportParticlePacketF45(x, y, z float64) []byte {
	p := r1308FXStaticTable().portalParticle
	if !p.ok {
		return nil
	}
	return protocol.EncodeLevelParticles(x, y, z, 0.5, 0.5, 0.5, 0.1, 32, p.id, false)
}

// playExperienceBottleBreakSoundF45 广播附魔之瓶碎裂音效（原版
// ThrownExperienceBottle.onHit 使用 entity.experience_bottle.throw）。
func (s *Server) playExperienceBottleBreakSoundF45(bottle experienceBottleBreak) {
	pitch := 0.8 + s.fxNextFloat()*0.4
	s.r1308BroadcastSoundID(bottle.dim, bottle.x, bottle.y, bottle.z,
		r1308FXStaticTable().experienceBottle, protocol.SoundCategoryNeutral, 1, pitch)
}

// playExperienceBottleBreakParticlesF45 广播附魔之瓶碎裂的 item_slime 粒子
// （原版 ThrownExperienceBottle.onHit 的 8 个绿色黏液粒子）。
func (s *Server) playExperienceBottleBreakParticlesF45(bottle experienceBottleBreak) {
	s.r1308BroadcastParticleID(bottle.dim, bottle.x, bottle.y, bottle.z,
		0.2, 0.2, 0.2, 0.1, 8, r1308FXStaticTable().itemSlimeParticle)
}

// playFireAmbientSoundF45 广播火焰环境音（原版 FireBlock.animateTick 的
// block.fire.ambient；音量 0.5、音高 1.0）。
func (s *Server) playFireAmbientSoundF45(dim world.Dimension, pos [3]int) {
	s.r1308BroadcastSoundID(dim, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5,
		r1308FXStaticTable().fireAmbient, protocol.SoundCategoryBlock, 0.5, 1)
}

// playCampfireCrackleSoundF45 广播营火噼啪声（原版 CampfireBlock.animateTick
// 的 block.campfire.crackle）。
func (s *Server) playCampfireCrackleSoundF45(state *campfireState) {
	state.mu.Lock()
	lit, dim, pos := state.lit, state.dim, state.pos
	state.mu.Unlock()
	if !lit {
		return
	}
	s.r1308BroadcastSoundID(dim, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5,
		r1308FXStaticTable().campfireCrackle, protocol.SoundCategoryBlock, 0.5, 1)
}

var r1808CampfireSignalTable = sync.OnceValue(func() []r1808CampfireSignalRange {
	names := [2]string{"minecraft:campfire", "minecraft:soul_campfire"}
	ranges := make([]r1808CampfireSignalRange, 0, 2)
	for _, name := range names {
		def, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok || r.End < r.Start || r.End-r.Start >= 64 {
			continue
		}
		var mask uint64
		for st := r.Start; st <= r.End; st++ {
			if _, props, exists := registry.StateProps(st); exists && props["signal_fire"] == "true" {
				mask |= 1 << (st - r.Start)
			}
		}
		ranges = append(ranges, r1808CampfireSignalRange{start: r.Start, end: r.End, mask: mask})
	}
	return ranges
})

type r1808CampfireSignalRange struct {
	start uint16
	end   uint16
	mask  uint64
}

func r1308IsSignalFireState(st uint16) bool {
	for _, r := range r1808CampfireSignalTable() {
		if st >= r.start && st <= r.end {
			return (r.mask>>(st-r.start))&1 != 0
		}
	}
	return false
}

// playCampfireSmokeParticlesF45 广播营火烟雾粒子。信号火（signal_fire=true）
// 使用 campfire_signal_smoke，否则使用 campfire_cosy_smoke。
func (s *Server) playCampfireSmokeParticlesF45(state *campfireState) {
	state.mu.Lock()
	lit, dim, pos := state.lit, state.dim, state.pos
	state.mu.Unlock()
	if !lit {
		return
	}
	t := r1308FXStaticTable()
	particle := t.campfireCosySmoke
	if w := s.worldFor(dim); w != nil && r1308IsSignalFireState(w.BlockAtNoLoad(pos[0], pos[1], pos[2])) {
		particle = t.campfireSignalSmoke
	}
	s.r1308BroadcastParticleID(dim, float64(pos[0])+0.5, float64(pos[1])+1.0, float64(pos[2])+0.5,
		0.1, 0.5, 0.1, 0.01, 2, particle)
}

// playPortalAmbientSoundF45 按节拍广播下界传送门环境音（原版
// NetherPortalBlock.animateTick 的 block.portal.ambient）。
func (s *Server) playPortalAmbientSoundF45(dim world.Dimension, x, y, z float64) {
	tick := s.gameTicks.Load()
	if (tick+int64(int(math.Floor(x))*31+int(math.Floor(z))*17))%fxPortalAmbientIntervalF45 != 0 {
		return
	}
	s.r1308BroadcastSoundID(dim, x, y+0.5, z, r1308FXStaticTable().portalAmbient,
		protocol.SoundCategoryAmbient, 0.5, 1)
}

// playRespawnAnchorDepleteSoundF45 在消耗最后一点充能时广播重生锚耗尽音效
// （原版 RespawnAnchorBlock 的 block.respawn_anchor.deplete）。
func (s *Server) playRespawnAnchorDepleteSoundF45(dim world.Dimension, pos [3]int) {
	s.r1308BroadcastSoundID(dim, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5,
		r1308FXStaticTable().respawnAnchorDeplete, protocol.SoundCategoryBlock, 1, 1)
}

// snowballHitParticleF45 返回雪球命中时的 item_snowball 粒子（原版
// ThrownSnowball.onHit 的 8 个雪球碎片）。
func snowballHitParticleF45(dim world.Dimension, x, y, z float64) (fishingParticle, bool) {
	p := r1308FXStaticTable().itemSnowballParticle
	if !p.ok {
		return fishingParticle{}, false
	}
	return fishingParticle{
		dim: dim, x: x, y: y, z: z,
		distX: 0.2, distY: 0.2, distZ: 0.2, speed: 0.1, count: 8, id: p.id,
	}, true
}

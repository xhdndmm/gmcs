//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 状态效果（MobEffect）的最小运行时。效果 ID 来自官方静态
// minecraft:mob_effect 注册表；持续时间和等级来自 Potions 类（见
// registry/potion_effects.go）。效果实例按 ID 存在固定数组中，避免每个
// 玩家持有 map；数组由 stateMu 保护。
const mobEffectCount = 40

const (
	// 效果结算周期（tick）：原版 MobEffect 的 applyEffectTick 频率。
	effectRegenerationInterval = 50
	effectPoisonInterval       = 25
	effectWitherInterval       = 40
	// effectHungerExhaustionPerTick 是每 tick、每级饥饿效果增加的疲劳度
	// （原版 HungerMobEffect.applyEffectTick 的 0.005 × (amplifier+1)）。
	effectHungerExhaustionPerTick = 0.005
	// maxEffectAmplifier 与原版 1.21.x 协议 byte/VarInt 上限对齐，防止超大等级溢出。
	maxEffectAmplifier = 255
	// maxInstantEffectShift 限制瞬间治疗/伤害的位移指数，防止 int32 移位溢出回绕为负或 0。
	maxInstantEffectShift = 20
)

func clampEffectAmplifier(amplifier int32) int32 {
	if amplifier < 0 {
		return 0
	}
	if amplifier > maxEffectAmplifier {
		return maxEffectAmplifier
	}
	return amplifier
}

func effectIntervalTicks(base, amplifier int32) int32 {
	amp := clampEffectAmplifier(amplifier)
	if amp >= 31 {
		return 1
	}
	interval := base >> uint(amp)
	if interval < 1 {
		return 1
	}
	return interval
}

type mobEffectInstance struct {
	active    bool
	duration  int32
	amplifier int32
	ambient   bool
	visible   bool
	showIcon  bool
	// nextTick 是下一次周期结算的倒计时（regeneration/poison/wither）。
	nextTick int32
}

// effectSnapshot 是持久化/测试用的效果副本。
type effectSnapshot struct {
	ID        int32
	Duration  int32
	Amplifier int32
	Ambient   bool
	Visible   bool
	ShowIcon  bool
}

// hasEffect 报告玩家是否拥有某效果（等级存在即 true）。
func (s *session) hasEffect(id int32) bool {
	s.stateMu.Lock()
	active := id >= 0 && id < mobEffectCount && s.effects[id].active
	s.stateMu.Unlock()
	return active
}

// effectLevel 返回效果等级（amplifier + 1）；不存在返回 0。
func (s *session) effectLevel(id int32) int32 {
	s.stateMu.Lock()
	level := int32(0)
	if id >= 0 && id < mobEffectCount && s.effects[id].active {
		level = s.effects[id].amplifier + 1
	}
	s.stateMu.Unlock()
	return level
}

// effectPacket 构造 Update Mob Effect 包。
func effectPacket(entityID, effectID int32, effect mobEffectInstance) []byte {
	var flags uint8
	if effect.ambient {
		flags |= protocol.MobEffectFlagAmbient
	}
	if effect.visible {
		flags |= protocol.MobEffectFlagVisible
	}
	if effect.showIcon {
		flags |= protocol.MobEffectFlagShowIcon
	}
	return protocol.EncodeUpdateMobEffect(entityID, effectID, effect.amplifier, effect.duration, flags)
}

// applyEffect 添加/合并一个持续效果，默认显示粒子与图标。
func (s *session) applyEffect(id, duration, amplifier int32, ambient bool) []byte {
	return s.applyEffectWithVisibility(id, duration, amplifier, ambient, true)
}

// applyEffectWithVisibility 与 applyEffect 相同，但可隐藏粒子（/effect ...
// hideParticles=true）。showIcon 保持 true，对应原版 MobEffectInstance 的
// 两个独立 flags。
func (s *session) applyEffectWithVisibility(id, duration, amplifier int32, ambient, visible bool) []byte {
	if id < 0 || id >= mobEffectCount || duration == 0 || duration < -1 {
		return nil
	}
	amplifier = clampEffectAmplifier(amplifier)
	s.stateMu.Lock()
	effect := &s.effects[id]
	if effect.active {
		if amplifier > effect.amplifier {
			effect.amplifier = amplifier
			effect.duration = duration
		} else if amplifier == effect.amplifier && (duration == -1 || effect.duration == -1 && duration > 0) {
			effect.duration = -1
		} else if amplifier == effect.amplifier && duration > effect.duration {
			effect.duration = duration
		}
		// 重新施加时重置周期计时，保证立即开始按新等级结算。
		if id == registry.MobEffectRegeneration {
			effect.nextTick = effectIntervalTicks(effectRegenerationInterval, effect.amplifier)
		} else if id == registry.MobEffectPoison {
			effect.nextTick = effectIntervalTicks(effectPoisonInterval, effect.amplifier)
		} else if id == registry.MobEffectWither {
			effect.nextTick = effectIntervalTicks(effectWitherInterval, effect.amplifier)
		}
		effect.ambient = effect.ambient || ambient
		effect.visible = visible
		effect.showIcon = true
		s.applyAbsorptionLocked(id, amplifier)
		packet := effectPacket(s.entityID, id, *effect)
		s.stateMu.Unlock()
		if id == registry.MobEffectAbsorption && s.server != nil {
			s.server.syncPlayerAbsorption(s)
		}
		return packet
	}
	*effect = mobEffectInstance{active: true, duration: duration, amplifier: amplifier, ambient: ambient, visible: visible, showIcon: true}
	s.applyAbsorptionLocked(id, amplifier)
	switch id {
	case registry.MobEffectRegeneration:
		effect.nextTick = effectIntervalTicks(effectRegenerationInterval, amplifier)
	case registry.MobEffectPoison:
		effect.nextTick = effectIntervalTicks(effectPoisonInterval, amplifier)
	case registry.MobEffectWither:
		effect.nextTick = effectIntervalTicks(effectWitherInterval, amplifier)
	}
	packet := effectPacket(s.entityID, id, *effect)
	s.stateMu.Unlock()
	if id == registry.MobEffectAbsorption && s.server != nil {
		s.server.syncPlayerAbsorption(s)
	}
	return packet
}

// conduitPowerEffects 是潮涌核心下发的效果 ID：潮涌能量本身，加上 gmcs 按
// 独立效果 ID 结算的三项收益。
//
// 原版只下发潮涌能量一个效果，水下呼吸/夜视/挖掘加速由客户端与实体逻辑从
// 该效果派生；gmcs 的水下呼吸（environment.go 的氧气结算）、挖掘加速
// （mining.go 的挖掘速度）与夜视都按各自效果 ID 生效，因此这里同时下发三者
// 才能得到与原版一致的游戏性。已知差异：客户端会多显示三个效果图标。
var conduitPowerEffects = [...]int32{
	registry.MobEffectConduitPower,
	registry.MobEffectWaterBreathing,
	registry.MobEffectNightVision,
	registry.MobEffectHaste,
}

// applyConduitPower 用 duration 刷新潮涌能量及其收益效果（等级均为 I 级），
// 返回需要发送的 Update Mob Effect 包。由潮涌核心的周期结算调用（见
// blocks.go 的 tickConduitAt）。
func (s *session) applyConduitPower(duration int32) [][]byte {
	packets := make([][]byte, 0, len(conduitPowerEffects))
	for _, id := range conduitPowerEffects {
		if packet := s.applyEffect(id, duration, 0, false); packet != nil {
			packets = append(packets, packet)
		}
	}
	return packets
}

// maxHealthLocked 返回当前最大生命值：max_health 属性值（默认 20），
// 生命提升效果在此之上每级 +4。调用方持有 stateMu。
func (s *session) maxHealthLocked() float32 {
	base := float32(s.attributeValueLocked(attrMaxHealth))
	if s.effects[registry.MobEffectHealthBoost].active {
		return base + 4*float32(clampEffectAmplifier(s.effects[registry.MobEffectHealthBoost].amplifier)+1)
	}
	return base
}

// maxHealth 返回当前最大生命值（会加 stateMu）。
func (s *session) maxHealth() float32 {
	s.stateMu.Lock()
	value := s.maxHealthLocked()
	s.stateMu.Unlock()
	return value
}

// clampHealthLocked 在最大生命下降时把当前生命夹到上限，返回是否发生变化。
func (s *session) clampHealthLocked() bool {
	limit := s.maxHealthLocked()
	if s.health > limit {
		s.health = limit
		return true
	}
	return false
}

// applyAbsorptionLocked 在吸收效果生效时补充吸收生命值；调用方持有 stateMu。
// 原版 AbsorptionMobEffect 每级提供 4 点吸收，重复施加会叠加，封顶为
// 20 点（max_absorption 属性的正常上限）。
func (s *session) applyAbsorptionLocked(id, amplifier int32) {
	if id != registry.MobEffectAbsorption {
		return
	}
	amount := float32(4 * (clampEffectAmplifier(amplifier) + 1))
	s.absorption = min(maxPlayerHealth, s.absorption+amount)
}

// absorptionStatus 返回当前吸收生命值（测试/持久化用）。
func (s *session) absorptionStatus() float32 {
	s.stateMu.Lock()
	value := s.absorption
	s.stateMu.Unlock()
	return value
}

// removeEffect 移除一个效果并返回 Remove Mob Effect 包。
func (s *session) removeEffect(id int32) []byte {
	if id < 0 || id >= mobEffectCount {
		return nil
	}
	s.stateMu.Lock()
	effect := &s.effects[id]
	if !effect.active {
		s.stateMu.Unlock()
		return nil
	}
	effect.active = false
	if id == registry.MobEffectAbsorption {
		s.absorption = 0
	}
	if id == registry.MobEffectHealthBoost {
		s.clampHealthLocked()
	}
	s.stateMu.Unlock()
	if id == registry.MobEffectAbsorption && s.server != nil {
		s.server.syncPlayerAbsorption(s)
	}
	return protocol.EncodeRemoveMobEffect(s.entityID, id)
}

// clearEffects 清除全部效果并返回 Remove 包。
func (s *session) clearEffects() [][]byte {
	s.stateMu.Lock()
	packets := make([][]byte, 0, 4)
	for id := range s.effects {
		if !s.effects[id].active {
			continue
		}
		s.effects[id].active = false
		packets = append(packets, protocol.EncodeRemoveMobEffect(s.entityID, int32(id)))
	}
	s.absorption = 0
	s.clampHealthLocked()
	s.stateMu.Unlock()
	if s.server != nil {
		s.server.syncPlayerAbsorption(s)
	}
	return packets
}

// activeEffects 返回当前效果副本（玩家数据持久化用）。
func (s *session) activeEffects() []effectSnapshot {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	result := make([]effectSnapshot, 0, 4)
	for id := range s.effects {
		effect := s.effects[id]
		if effect.active {
			result = append(result, effectSnapshot{
				ID: int32(id), Duration: effect.duration, Amplifier: effect.amplifier,
				Ambient: effect.ambient, Visible: effect.visible, ShowIcon: effect.showIcon,
			})
		}
	}
	return result
}

// applyEffectList 应用药水的效果列表：瞬间治疗/伤害立即结算，其余作为持续效果。
// 返回需要发送的 Update/Remove 包与瞬时生命变化后的最大生命值。
func (s *Server) applyPotionEffects(player *session, effects []registry.PotionEffect) [][]byte {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return nil
	}
	packets := make([][]byte, 0, len(effects))
	for _, effect := range effects {
		amp := clampEffectAmplifier(effect.Amplifier)
		switch effect.ID {
		case registry.MobEffectInstantHealth:
			shift := min(amp, int32(maxInstantEffectShift))
			amount := int32(4) << uint(shift)
			player.healImmediate(float32(amount))
		case registry.MobEffectInstantDamage:
			shift := min(amp, int32(maxInstantEffectShift))
			amount := int32(6) << uint(shift)
			s.damagePlayer(player, float32(amount), "magic", 0, s.magicDamageTypeID, nil)
		case registry.MobEffectSaturation:
			player.addSaturation(float32(amp + 1))
		default:
			if packet := player.applyEffect(effect.ID, effect.Duration, amp, false); packet != nil {
				packets = append(packets, packet)
			}
		}
	}
	if health, food, saturation := player.healthStatus(); health > 0 {
		packets = append(packets, protocol.EncodeUpdateHealth(health, food, saturation))
	}
	advancementTriggerEffectsChanged(s, player)
	return packets
}

func (s *session) healImmediate(amount float32) {
	if amount <= 0 || math.IsNaN(float64(amount)) || math.IsInf(float64(amount), 0) {
		return
	}
	s.stateMu.Lock()
	if s.health > 0 {
		s.health = min(s.maxHealthLocked(), s.health+amount)
	}
	s.stateMu.Unlock()
}

// addSaturation 按原版 SaturationMobEffect 结算一次饱和：
// FoodData.eat(amplifier+1, 1.0F) 恢复同量饥饿值，并按
// foodLevelModifier × 1.0F × 2 恢复饱和度（上限为结算后的饥饿值）。
// level 是效果等级（amplifier+1）。
func (s *session) addSaturation(level float32) {
	if level <= 0 || math.IsNaN(float64(level)) || math.IsInf(float64(level), 0) {
		return
	}
	foodGain := int32(min(float32(maxPlayerFood), level))
	s.stateMu.Lock()
	s.food = min(maxPlayerFood, s.food+foodGain)
	s.saturation = min(float32(s.food), s.saturation+2*level)
	s.stateMu.Unlock()
}

// effectTickResult 是 tickEffects 的结果；伤害在锁外通过 server.damagePlayer
// 结算，避免与 applyDamage 的 stateMu 锁互相递归。
type effectTickResult struct {
	packets           [][]byte
	health            float32
	changed           bool
	absorptionChanged bool
	damage            float32
	damageEffect      int32
}

// tickEffects 推进一个玩家的效果：递减持续时间、结算周期效果并移除到期效果。
// 仅由服务器 Tick goroutine 调用。
func (s *session) tickEffects() effectTickResult {
	result := effectTickResult{}
	s.stateMu.Lock()
	for id := range s.effects {
		if !s.effects[id].active {
			continue
		}
		effect := &s.effects[id]
		if effect.duration > 0 {
			effect.duration--
		}
		if effect.duration == 0 {
			effect.active = false
			if int32(id) == registry.MobEffectAbsorption {
				s.absorption = 0
				result.absorptionChanged = true
			}
			if int32(id) == registry.MobEffectHealthBoost && s.clampHealthLocked() {
				result.changed = true
			}
			result.packets = append(result.packets, protocol.EncodeRemoveMobEffect(s.entityID, int32(id)))
			continue
		}
		switch int32(id) {
		case registry.MobEffectHunger:
			// 原版 HungerMobEffect 每 tick 直接累加疲劳度；疲劳度由下一次
			// 饥饿 Tick 按 FoodData.tick 消耗饱食度/饥饿值。
			s.exhaustion = min(s.exhaustion+
				effectHungerExhaustionPerTick*float32(clampEffectAmplifier(effect.amplifier)+1), maxPlayerExhaustion)
		case registry.MobEffectRegeneration:
			effect.nextTick--
			if effect.nextTick <= 0 {
				effect.nextTick = effectIntervalTicks(effectRegenerationInterval, effect.amplifier)
				if s.health > 0 {
					if maxHealth := s.maxHealthLocked(); s.health < maxHealth {
						s.health = min(maxHealth, s.health+1)
						result.changed = true
					}
				}
			}
		case registry.MobEffectPoison:
			effect.nextTick--
			if effect.nextTick <= 0 {
				effect.nextTick = effectIntervalTicks(effectPoisonInterval, effect.amplifier)
				if s.health > 1 {
					result.damage = 1
					result.damageEffect = registry.MobEffectPoison
				}
			}
		case registry.MobEffectWither:
			effect.nextTick--
			if effect.nextTick <= 0 {
				effect.nextTick = effectIntervalTicks(effectWitherInterval, effect.amplifier)
				if s.health > 0 {
					result.damage = 1
					result.damageEffect = registry.MobEffectWither
				}
			}
		}
	}
	result.health = s.health
	s.stateMu.Unlock()
	return result
}

// tickPlayerEffects 推进全部玩家的状态效果并同步客户端。
func (s *Server) tickPlayerEffects(players []*session) {
	for _, player := range players {
		if !player.isJoined() || player.isDead() {
			continue
		}
		result := player.tickEffects()
		for _, packet := range result.packets {
			player.tryWrite(packet)
		}
		if result.absorptionChanged {
			s.syncPlayerAbsorption(player)
		}
		if result.damage > 0 {
			// 毒/凋零在原版属于魔法/凋零伤害；这里使用对应伤害类型，
			// 并让 applyDamage 的盔甲/附魔/抗性逻辑统一生效。
			damageType := s.magicDamageTypeID
			if result.damageEffect == registry.MobEffectWither {
				damageType = s.witherDamageTypeID
			}
			s.damagePlayer(player, result.damage, "magic", 0, damageType, nil)
			continue
		}
		if result.changed {
			health, food, saturation := player.healthStatus()
			player.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
		}
	}
}

// resistanceMultiplierLocked 与 resistanceMultiplier 相同，调用方必须持有 stateMu。
func (s *session) resistanceMultiplierLocked() float32 {
	if !s.effects[registry.MobEffectResistance].active {
		return 1
	}
	level := clampEffectAmplifier(s.effects[registry.MobEffectResistance].amplifier) + 1
	return max(0, 1-0.2*float32(level))
}

// effectPackets 返回当前全部持续效果的 Update Mob Effect 包（登录/重生同步）。
func (s *session) effectPackets() [][]byte {
	s.stateMu.Lock()
	packets := make([][]byte, 0, 4)
	for id := range s.effects {
		if s.effects[id].active {
			packets = append(packets, effectPacket(s.entityID, int32(id), s.effects[id]))
		}
	}
	s.stateMu.Unlock()
	return packets
}

// buildEffectParticleColors 按 1.21.11 原版 LivingEntity.updateInvisibilityStatus 语义
// 汇总可见状态效果的 entity_effect ARGB 粒子颜色列表与全环境效果标志：
//   - visible == false 的效果不产出粒子；
//   - 普通效果 alpha=0xFF，环境效果（如信标/潮涌核心）alpha=0x26（38/255）；
//   - 仅当存在至少 1 个可见效果且所有可见效果均为 ambient 时，allAmbient 为 true。
func buildEffectParticleColors(effects []effectSnapshot) (colors []int32, allAmbient bool) {
	if len(effects) == 0 {
		return nil, false
	}
	var stack [mobEffectCount]int32
	count := 0
	allAmbient = true
	for _, eff := range effects {
		if !eff.Visible {
			continue
		}
		var rgb uint32
		if eff.ID >= 0 && eff.ID < mobEffectCount {
			rgb = r1606EffectColors[eff.ID]
		} else if c, ok := registry.MobEffectColors[eff.ID]; ok {
			rgb = uint32(c) & 0x00FFFFFF
		} else {
			rgb = 0x385DC6 // 兜底水蓝色
		}
		alpha := uint32(0xFF)
		if eff.Ambient {
			alpha = 0x26
		} else {
			allAmbient = false
		}
		argb := int32((alpha << 24) | rgb)
		if count < len(stack) {
			stack[count] = argb
		} else {
			if colors == nil {
				colors = make([]int32, count, len(effects))
				copy(colors, stack[:count])
			}
			colors = append(colors, argb)
		}
		count++
	}
	if count == 0 {
		return nil, false
	}
	if colors == nil {
		colors = make([]int32, count)
		copy(colors, stack[:count])
	}
	return colors, allAmbient
}

// r1606EffectColors caches ARGB base RGB values from registry.MobEffectColors
// (with the 0x385DC6 fallback) to avoid map lookups when rebuilding particles.
var r1606EffectColors = func() [mobEffectCount]uint32 {
	var table [mobEffectCount]uint32
	for id := range table {
		if rgb, ok := registry.MobEffectColors[int32(id)]; ok {
			table[id] = uint32(rgb) & 0x00FFFFFF
		} else {
			table[id] = 0x385DC6 // 兜底水蓝色
		}
	}
	return table
}()

// buildEffectParticleColorsFromArray 直接从固定效果数组汇总可见粒子颜色，
// 避免经 activeEffects / effectSnapshot 中间切片产生的额外分配。
func buildEffectParticleColorsFromArray(effects *[mobEffectCount]mobEffectInstance) (colors []int32, allAmbient bool) {
	var stack [mobEffectCount]int32
	count := 0
	allAmbient = true
	for id := range effects {
		if !effects[id].active || !effects[id].visible {
			continue
		}
		rgb := r1606EffectColors[id]
		alpha := uint32(0xFF)
		if effects[id].ambient {
			alpha = 0x26
		} else {
			allAmbient = false
		}
		stack[count] = int32((alpha << 24) | rgb)
		count++
	}
	if count == 0 {
		return nil, false
	}
	colors = make([]int32, count)
	copy(colors, stack[:count])
	return colors, allAmbient
}

// effectParticlesMetadataPacket 编码玩家当前可见状态效果的粒子元数据同步包。
func (s *session) effectParticlesMetadataPacket() []byte {
	s.stateMu.Lock()
	colors, ambient := buildEffectParticleColorsFromArray(&s.effects)
	s.stateMu.Unlock()
	return protocol.EncodeEntityMetadataEffectParticles(s.entityID, colors, ambient)
}

// effectParticlesMetadataPacket 编码非玩家生物当前可见状态效果的粒子元数据同步包。
func (m *mob) effectParticlesMetadataPacket() []byte {
	if m == nil {
		return nil
	}
	colors, ambient := buildEffectParticleColorsFromArray(&m.Effects)
	return protocol.EncodeEntityMetadataEffectParticles(m.ID, colors, ambient)
}

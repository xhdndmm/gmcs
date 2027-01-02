//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"encoding/binary"
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 1.21.11 武器与使用行为数据组件 ID（reports/registries.json 的
// minecraft:data_component_type，已与 1.21.11 DataComponents 注册顺序核对）。
const (
	// ComponentUseEffects 是 minecraft:use_effects（使用物品时的移动与振动行为）。
	ComponentUseEffects = 5
	// ComponentMinimumAttackCharge 是 minecraft:minimum_attack_charge（攻击冷却条下限，0..1）。
	ComponentMinimumAttackCharge = 7
	// ComponentDamageType 是 minecraft:damage_type（武器造成的伤害类型）。
	ComponentDamageType = 8
	// ComponentAttackRange 是 minecraft:attack_range（自定义近战/穿刺/动能攻击距离）。
	ComponentAttackRange = 30
	// ComponentPiercingWeapon 是 minecraft:piercing_weapon（沿射线穿透多目标的刺击武器）。
	ComponentPiercingWeapon = 38
	// ComponentKineticWeapon 是 minecraft:kinetic_weapon（基于相对速度的冲锋武器）。
	ComponentKineticWeapon = 39
	// ComponentSwingAnimation 是 minecraft:swing_animation（挥动动画类型与时长）。
	ComponentSwingAnimation = 40
	// ComponentIntangibleProjectile 是 minecraft:intangible_projectile（空 Unit 负载）。
	ComponentIntangibleProjectile = 22
)

// AttackRange 对应 1.21.11 的 minecraft:attack_range 组件。
type AttackRange struct {
	MinRange         float32 // min_reach (0..64)
	MaxRange         float32 // max_reach (0..64)
	MinCreativeRange float32 // min_creative_reach (0..64)
	MaxCreativeRange float32 // max_creative_reach (0..64)
	HitboxMargin     float32 // hitbox_margin (0..1)
	MobFactor        float32 // mob_factor (0..2)
}

// KineticWeaponCondition 对应 KineticWeapon$Condition（max_duration_ticks / min_speed / min_relative_speed）。
type KineticWeaponCondition struct {
	MaxDurationTicks int32
	MinSpeed         float32
	MinRelativeSpeed float32
}

// KineticWeapon 对应 1.21.11 的 minecraft:kinetic_weapon 组件。
type KineticWeapon struct {
	ContactCooldownTicks int32
	DelayTicks           int32
	DismountConditions   *KineticWeaponCondition
	KnockbackConditions  *KineticWeaponCondition
	DamageConditions     *KineticWeaponCondition
	ForwardMovement      float32
	DamageMultiplier     float32
	Sound                string
	HitSound             string
}

// PiercingWeapon 对应 1.21.11 的 minecraft:piercing_weapon 组件。
type PiercingWeapon struct {
	DealsKnockback bool
	Dismounts      bool
	Sound          string
	HitSound       string
}

// SwingAnimationType 对应 1.21.11 SwingAnimationType 枚举（0=none, 1=whack, 2=stab）。
type SwingAnimationType int32

const (
	SwingAnimationNone  SwingAnimationType = 0
	SwingAnimationWhack SwingAnimationType = 1
	SwingAnimationStab  SwingAnimationType = 2
)

// SwingAnimation 对应 1.21.11 的 minecraft:swing_animation 组件。
type SwingAnimation struct {
	Type     SwingAnimationType
	Duration int32
}

// UseEffects 对应 1.21.11 的 minecraft:use_effects 组件。
type UseEffects struct {
	CanSprint          bool
	InteractVibrations bool
	SpeedMultiplier    float32
}

func validFloatRange(v, minVal, maxVal float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0) && v >= minVal && v <= maxVal
}

func appendFloat32BE(dst []byte, v float32) []byte {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], math.Float32bits(v))
	return append(dst, b[:]...)
}

func readFloat32BE(buf []byte, offset int) (float32, int, bool) {
	if offset+4 > len(buf) {
		return 0, offset, false
	}
	v := math.Float32frombits(binary.BigEndian.Uint32(buf[offset : offset+4]))
	if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
		return 0, offset, false
	}
	return v, offset + 4, true
}

func readBoolByte(buf []byte, offset int) (bool, int, bool) {
	if offset >= len(buf) || buf[offset] > 1 {
		return false, offset, false
	}
	return buf[offset] == 1, offset + 1, true
}

func appendOptionalSoundEvent(dst []byte, soundName string) ([]byte, bool) {
	if soundName == "" {
		return append(dst, 0), true
	}
	id, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		return nil, false
	}
	dst = append(dst, 1)
	dst = protocol.AppendVarInt(dst, id+1)
	return dst, true
}

const maxSoundEventNameLen = 256

func readOptionalSoundEvent(buf []byte, offset int) (string, int, bool) {
	present, next, ok := readBoolByte(buf, offset)
	if !ok {
		return "", offset, false
	}
	offset = next
	if !present {
		return "", offset, true
	}
	holder, next, err := readVarInt(buf, offset)
	if err != nil {
		return "", offset, false
	}
	offset = next
	if holder == 0 {
		// 内联 SoundEvent：identifier + optional fixed_range float32
		name, next, strErr := readString(buf, offset)
		if strErr != nil || name == "" || len(name) > maxSoundEventNameLen {
			return "", offset, false
		}
		offset = next
		hasRange, next, ok := readBoolByte(buf, offset)
		if !ok {
			return "", offset, false
		}
		offset = next
		if hasRange {
			fixedRange, next, ok := readFloat32BE(buf, offset)
			if !ok || fixedRange < 0 {
				return "", offset, false
			}
			offset = next
		}
		return name, offset, true
	}
	if holder < 0 {
		return "", offset, false
	}
	name, ok := registry.StaticEntryName("minecraft:sound_event", holder-1)
	if !ok {
		return "", offset, false
	}
	return name, offset, true
}

// AttackRange 解析 minecraft:attack_range 组件；缺失返回 (zero, false, true)，
// 负载损坏或越界返回 (zero, true, false)。
func (s Stack) AttackRange() (AttackRange, bool, bool) {
	payload, present := s.Component(ComponentAttackRange)
	if !present {
		return AttackRange{}, false, true
	}
	if len(payload) != 24 {
		return AttackRange{}, true, false
	}
	var out AttackRange
	var ok bool
	off := 0
	if out.MinRange, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.MinRange, 0, 64) {
		return AttackRange{}, true, false
	}
	if out.MaxRange, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.MaxRange, 0, 64) {
		return AttackRange{}, true, false
	}
	if out.MinCreativeRange, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.MinCreativeRange, 0, 64) {
		return AttackRange{}, true, false
	}
	if out.MaxCreativeRange, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.MaxCreativeRange, 0, 64) {
		return AttackRange{}, true, false
	}
	if out.HitboxMargin, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.HitboxMargin, 0, 1) {
		return AttackRange{}, true, false
	}
	if out.MobFactor, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.MobFactor, 0, 2) {
		return AttackRange{}, true, false
	}
	if out.MinRange > out.MaxRange || out.MinCreativeRange > out.MaxCreativeRange {
		return AttackRange{}, true, false
	}
	return out, true, true
}

// WithAttackRange 写入 minecraft:attack_range 组件；参数非法时原样返回不写入。
func (s Stack) WithAttackRange(ar AttackRange) Stack {
	if !validFloatRange(ar.MinRange, 0, 64) ||
		!validFloatRange(ar.MaxRange, 0, 64) ||
		!validFloatRange(ar.MinCreativeRange, 0, 64) ||
		!validFloatRange(ar.MaxCreativeRange, 0, 64) ||
		!validFloatRange(ar.HitboxMargin, 0, 1) ||
		!validFloatRange(ar.MobFactor, 0, 2) ||
		ar.MinRange > ar.MaxRange ||
		ar.MinCreativeRange > ar.MaxCreativeRange {
		return s
	}
	buf := make([]byte, 24)
	binary.BigEndian.PutUint32(buf[0:4], math.Float32bits(ar.MinRange))
	binary.BigEndian.PutUint32(buf[4:8], math.Float32bits(ar.MaxRange))
	binary.BigEndian.PutUint32(buf[8:12], math.Float32bits(ar.MinCreativeRange))
	binary.BigEndian.PutUint32(buf[12:16], math.Float32bits(ar.MaxCreativeRange))
	binary.BigEndian.PutUint32(buf[16:20], math.Float32bits(ar.HitboxMargin))
	binary.BigEndian.PutUint32(buf[20:24], math.Float32bits(ar.MobFactor))
	return s.WithComponent(ComponentAttackRange, buf)
}

func appendOptionalKineticCondition(dst []byte, c *KineticWeaponCondition) ([]byte, bool) {
	if c == nil {
		return append(dst, 0), true
	}
	if c.MaxDurationTicks < 0 ||
		!validFloatRange(c.MinSpeed, 0, math.MaxFloat32) ||
		!validFloatRange(c.MinRelativeSpeed, 0, math.MaxFloat32) {
		return nil, false
	}
	dst = append(dst, 1)
	dst = protocol.AppendVarInt(dst, c.MaxDurationTicks)
	dst = appendFloat32BE(dst, c.MinSpeed)
	dst = appendFloat32BE(dst, c.MinRelativeSpeed)
	return dst, true
}

func readOptionalKineticCondition(buf []byte, offset int) (*KineticWeaponCondition, int, bool) {
	present, next, ok := readBoolByte(buf, offset)
	if !ok {
		return nil, offset, false
	}
	offset = next
	if !present {
		return nil, offset, true
	}
	maxDur, next, err := readVarInt(buf, offset)
	if err != nil || maxDur < 0 {
		return nil, offset, false
	}
	offset = next
	minSpeed, next, ok := readFloat32BE(buf, offset)
	if !ok || minSpeed < 0 {
		return nil, offset, false
	}
	offset = next
	minRel, next, ok := readFloat32BE(buf, offset)
	if !ok || minRel < 0 {
		return nil, offset, false
	}
	return &KineticWeaponCondition{
		MaxDurationTicks: maxDur,
		MinSpeed:         minSpeed,
		MinRelativeSpeed: minRel,
	}, next, true
}

// KineticWeapon 解析 minecraft:kinetic_weapon 组件。
func (s Stack) KineticWeapon() (KineticWeapon, bool, bool) {
	payload, present := s.Component(ComponentKineticWeapon)
	if !present {
		return KineticWeapon{}, false, true
	}
	var out KineticWeapon
	var err error
	var ok bool
	off := 0
	if out.ContactCooldownTicks, off, err = readVarInt(payload, off); err != nil || out.ContactCooldownTicks < 0 {
		return KineticWeapon{}, true, false
	}
	if out.DelayTicks, off, err = readVarInt(payload, off); err != nil || out.DelayTicks < 0 {
		return KineticWeapon{}, true, false
	}
	if out.DismountConditions, off, ok = readOptionalKineticCondition(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if out.KnockbackConditions, off, ok = readOptionalKineticCondition(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if out.DamageConditions, off, ok = readOptionalKineticCondition(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if out.ForwardMovement, off, ok = readFloat32BE(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if out.DamageMultiplier, off, ok = readFloat32BE(payload, off); !ok || out.DamageMultiplier < 0 {
		return KineticWeapon{}, true, false
	}
	if out.Sound, off, ok = readOptionalSoundEvent(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if out.HitSound, off, ok = readOptionalSoundEvent(payload, off); !ok {
		return KineticWeapon{}, true, false
	}
	if off != len(payload) {
		return KineticWeapon{}, true, false
	}
	return out, true, true
}

// WithKineticWeapon 写入 minecraft:kinetic_weapon 组件；参数非法时原样返回。
func (s Stack) WithKineticWeapon(kw KineticWeapon) Stack {
	if kw.ContactCooldownTicks < 0 || kw.DelayTicks < 0 ||
		math.IsNaN(float64(kw.ForwardMovement)) || math.IsInf(float64(kw.ForwardMovement), 0) ||
		!validFloatRange(kw.DamageMultiplier, 0, math.MaxFloat32) {
		return s
	}
	var ok bool
	buf := make([]byte, 0, 5+5+10+10+10+4+4+6+6)
	buf = protocol.AppendVarInt(buf, kw.ContactCooldownTicks)
	buf = protocol.AppendVarInt(buf, kw.DelayTicks)
	if buf, ok = appendOptionalKineticCondition(buf, kw.DismountConditions); !ok {
		return s
	}
	if buf, ok = appendOptionalKineticCondition(buf, kw.KnockbackConditions); !ok {
		return s
	}
	if buf, ok = appendOptionalKineticCondition(buf, kw.DamageConditions); !ok {
		return s
	}
	buf = appendFloat32BE(buf, kw.ForwardMovement)
	buf = appendFloat32BE(buf, kw.DamageMultiplier)
	if buf, ok = appendOptionalSoundEvent(buf, kw.Sound); !ok {
		return s
	}
	if buf, ok = appendOptionalSoundEvent(buf, kw.HitSound); !ok {
		return s
	}
	return s.WithComponent(ComponentKineticWeapon, buf)
}

// PiercingWeapon 解析 minecraft:piercing_weapon 组件。
func (s Stack) PiercingWeapon() (PiercingWeapon, bool, bool) {
	payload, present := s.Component(ComponentPiercingWeapon)
	if !present {
		return PiercingWeapon{}, false, true
	}
	var out PiercingWeapon
	var ok bool
	off := 0
	if out.DealsKnockback, off, ok = readBoolByte(payload, off); !ok {
		return PiercingWeapon{}, true, false
	}
	if out.Dismounts, off, ok = readBoolByte(payload, off); !ok {
		return PiercingWeapon{}, true, false
	}
	if out.Sound, off, ok = readOptionalSoundEvent(payload, off); !ok {
		return PiercingWeapon{}, true, false
	}
	if out.HitSound, off, ok = readOptionalSoundEvent(payload, off); !ok {
		return PiercingWeapon{}, true, false
	}
	if off != len(payload) {
		return PiercingWeapon{}, true, false
	}
	return out, true, true
}

// WithPiercingWeapon 写入 minecraft:piercing_weapon 组件。
func (s Stack) WithPiercingWeapon(pw PiercingWeapon) Stack {
	capHint := 4
	if pw.Sound != "" {
		capHint += 5
	}
	if pw.HitSound != "" {
		capHint += 5
	}
	buf := make([]byte, 0, capHint)
	if pw.DealsKnockback {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	if pw.Dismounts {
		buf = append(buf, 1)
	} else {
		buf = append(buf, 0)
	}
	var ok bool
	if buf, ok = appendOptionalSoundEvent(buf, pw.Sound); !ok {
		return s
	}
	if buf, ok = appendOptionalSoundEvent(buf, pw.HitSound); !ok {
		return s
	}
	return s.WithComponent(ComponentPiercingWeapon, buf)
}

// DamageType 解析 minecraft:damage_type 组件（EitherHolder<DamageType>）。
func (s Stack) DamageType() (string, bool, bool) {
	payload, present := s.Component(ComponentDamageType)
	if !present {
		return "", false, true
	}
	isHolder, off, ok := readBoolByte(payload, 0)
	if !ok {
		return "", true, false
	}
	if isHolder {
		holder, next, err := readVarInt(payload, off)
		if err != nil || next != len(payload) || holder <= 0 {
			return "", true, false
		}
		names := registry.SyncEntryNames("minecraft:damage_type")
		if int(holder-1) >= len(names) {
			return "", true, false
		}
		return names[holder-1], true, true
	}
	name, next, strErr := readString(payload, off)
	if strErr != nil || next != len(payload) || name == "" {
		return "", true, false
	}
	if _, exists := registry.SyncEntryID("minecraft:damage_type", name); !exists {
		return "", true, false
	}
	return name, true, true
}

// WithDamageType 写入 minecraft:damage_type 组件；空字符串移除组件，未知伤害类型原样返回。
func (s Stack) WithDamageType(damageTypeName string) Stack {
	if damageTypeName == "" {
		return s.WithoutComponent(ComponentDamageType)
	}
	id, ok := registry.SyncEntryID("minecraft:damage_type", damageTypeName)
	if !ok {
		return s
	}
	buf := make([]byte, 0, 1+5)
	buf = append(buf, 1)
	buf = protocol.AppendVarInt(buf, id+1)
	return s.WithComponent(ComponentDamageType, buf)
}

// MinimumAttackCharge 解析 minecraft:minimum_attack_charge 组件（0..1）。
func (s Stack) MinimumAttackCharge() (float32, bool, bool) {
	payload, present := s.Component(ComponentMinimumAttackCharge)
	if !present {
		return 0, false, true
	}
	if len(payload) != 4 {
		return 0, true, false
	}
	v, _, ok := readFloat32BE(payload, 0)
	if !ok || !validFloatRange(v, 0, 1) {
		return 0, true, false
	}
	return v, true, true
}

// WithMinimumAttackCharge 写入 minecraft:minimum_attack_charge 组件（0..1）。
func (s Stack) WithMinimumAttackCharge(charge float32) Stack {
	if !validFloatRange(charge, 0, 1) {
		return s
	}
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, math.Float32bits(charge))
	return s.WithComponent(ComponentMinimumAttackCharge, buf)
}

// SwingAnimation 解析 minecraft:swing_animation 组件。
func (s Stack) SwingAnimation() (SwingAnimation, bool, bool) {
	payload, present := s.Component(ComponentSwingAnimation)
	if !present {
		return SwingAnimation{}, false, true
	}
	kind, off, err := readVarInt(payload, 0)
	if err != nil || kind < int32(SwingAnimationNone) || kind > int32(SwingAnimationStab) {
		return SwingAnimation{}, true, false
	}
	dur, off, err := readVarInt(payload, off)
	if err != nil || dur <= 0 || off != len(payload) {
		return SwingAnimation{}, true, false
	}
	return SwingAnimation{Type: SwingAnimationType(kind), Duration: dur}, true, true
}

// WithSwingAnimation 写入 minecraft:swing_animation 组件。
func (s Stack) WithSwingAnimation(sa SwingAnimation) Stack {
	if sa.Type < SwingAnimationNone || sa.Type > SwingAnimationStab || sa.Duration <= 0 {
		return s
	}
	buf := make([]byte, 0, 1+5)
	buf = protocol.AppendVarInt(buf, int32(sa.Type))
	buf = protocol.AppendVarInt(buf, sa.Duration)
	return s.WithComponent(ComponentSwingAnimation, buf)
}

// UseEffects 解析 minecraft:use_effects 组件。
func (s Stack) UseEffects() (UseEffects, bool, bool) {
	payload, present := s.Component(ComponentUseEffects)
	if !present {
		return UseEffects{}, false, true
	}
	if len(payload) != 6 {
		return UseEffects{}, true, false
	}
	var out UseEffects
	var ok bool
	off := 0
	if out.CanSprint, off, ok = readBoolByte(payload, off); !ok {
		return UseEffects{}, true, false
	}
	if out.InteractVibrations, off, ok = readBoolByte(payload, off); !ok {
		return UseEffects{}, true, false
	}
	if out.SpeedMultiplier, off, ok = readFloat32BE(payload, off); !ok || !validFloatRange(out.SpeedMultiplier, 0, 1) {
		return UseEffects{}, true, false
	}
	return out, true, true
}

// WithUseEffects 写入 minecraft:use_effects 组件。
func (s Stack) WithUseEffects(ue UseEffects) Stack {
	if !validFloatRange(ue.SpeedMultiplier, 0, 1) {
		return s
	}
	buf := make([]byte, 6)
	if ue.CanSprint {
		buf[0] = 1
	}
	if ue.InteractVibrations {
		buf[1] = 1
	}
	binary.BigEndian.PutUint32(buf[2:6], math.Float32bits(ue.SpeedMultiplier))
	return s.WithComponent(ComponentUseEffects, buf)
}

// IntangibleProjectile 报告物品是否携带 minecraft:intangible_projectile 标记。
func (s Stack) IntangibleProjectile() bool {
	_, present := s.Component(ComponentIntangibleProjectile)
	return present
}

// WithIntangibleProjectile 设置或移除 minecraft:intangible_projectile 标记。
func (s Stack) WithIntangibleProjectile(intangible bool) Stack {
	if !intangible {
		return s.WithoutComponent(ComponentIntangibleProjectile)
	}
	return s.WithComponent(ComponentIntangibleProjectile, []byte{})
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// 本文件承载从 mob 主结构体拆出的物种专属按需子状态（Folia 区域化 Tick 前置瘦身）：
// 非对应物种的生物只承担 8 字节 nil 指针开销，避免每只普通生物为所有稀少物种的
// 专属状态分配常驻内存，提升 tickMobs 热循环的缓存命中率。

// mobPhantomState 保存幻翼盘旋与俯冲攻击状态。
type mobPhantomState struct {
	TargetX, TargetY, TargetZ float64
	AnchorX, AnchorY, AnchorZ int32
	Angle, Distance, Height   float32
	Clockwise                 float32
	NextSweepTicks            int32
	AttackPhase               uint8
	Flags                     uint8
}

// mobIllusionerState 保存幻术师镜像/失明施法冷却与施法进度。
type mobIllusionerState struct {
	MirrorCooldown    int
	BlindnessCooldown int
	SpellCastTicks    int
	SpellWarmup       int
	SpellID           uint8
	LastBlindTargetID int32
}

// mobDolphinState 保存海豚引路记忆与海豚恩惠刷新冷却。
type mobDolphinState struct {
	GuideTicks    int
	GuideX        float64
	GuideZ        float64
	GuidePlayer   string
	GraceCooldown int
}

// mobSnifferState 保存嗅探兽的嗅探/挖掘状态机。
type mobSnifferState struct {
	State    snifferState
	Ticks    int
	Cooldown int
}

// mobBeeState 保存蜜蜂授粉、归巢与蜇刺状态。
type mobBeeState struct {
	Nectar     bool
	Stung      bool
	Stay       int
	Cooldown   int
	StingTicks int
	TargetX    float64
	TargetY    float64
	TargetZ    float64
}

// mobRavagerState 保存劫掠兽冲撞、眩晕与咆哮状态。
type mobRavagerState struct {
	ChargeTicks    int
	ChargeCooldown int
	ChargeDirX     float64
	ChargeDirZ     float64
	AttackTick     int
	StunTick       int
	RoarTick       int
}

func (m *mob) phantomState() *mobPhantomState {
	if m == nil {
		return nil
	}
	if m.phantom == nil {
		m.phantom = &mobPhantomState{}
	}
	return m.phantom
}

func (m *mob) illusionerState() *mobIllusionerState {
	if m == nil {
		return nil
	}
	if m.illusioner == nil {
		m.illusioner = &mobIllusionerState{}
	}
	return m.illusioner
}

func (m *mob) dolphinState() *mobDolphinState {
	if m == nil {
		return nil
	}
	if m.dolphin == nil {
		m.dolphin = &mobDolphinState{}
	}
	return m.dolphin
}

func (m *mob) snifferState() *mobSnifferState {
	if m == nil {
		return nil
	}
	if m.sniffer == nil {
		m.sniffer = &mobSnifferState{}
	}
	return m.sniffer
}

func (m *mob) beeState() *mobBeeState {
	if m == nil {
		return nil
	}
	if m.bee == nil {
		m.bee = &mobBeeState{}
	}
	return m.bee
}

func (m *mob) ravagerState() *mobRavagerState {
	if m == nil {
		return nil
	}
	if m.ravager == nil {
		m.ravager = &mobRavagerState{}
	}
	return m.ravager
}

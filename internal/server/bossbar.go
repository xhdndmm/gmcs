//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Boss 血条：Wither 与末影龙共用。
//
// 原版 Wither 在生成时注册 ServerBossEvent（紫色、进度条、名字为
// entity.minecraft.wither），死亡/移除时注销；末影龙在客户端由龙实体
// 自行维护血条，但 1.21.11 的 ServerBossEvent 仍可用于服务端驱动的 Boss。
// 这里统一按玩家维度同步：同一维度的玩家看到当前所有 Wither 血条，
// 离开维度/死亡/被移除后发送 remove。
//
// 数据包布局由 tools/packetoracle 的 oracle 测试覆盖（需 GMCS_ORACLE=1
// 与官方客户端 jar；默认跳过）。

const (
	witherBossColor    = protocol.BossBarColorPurple
	witherBossOverlay  = protocol.BossBarOverlayProgress
	witherBossFlags    = uint8(0)
	witherBossTitleKey = "entity.minecraft.wither"

	dragonBossColor    = protocol.BossBarColorPink
	dragonBossOverlay  = protocol.BossBarOverlayProgress
	dragonBossFlags    = uint8(protocol.BossBarFlagDarkenSky | protocol.BossBarFlagPlayBossMusic)
	dragonBossTitleKey = "entity.minecraft.ender_dragon"
)

// bossBarView 是某一 tick 的 Boss 血条快照（在 entityMu 内读取）。
type bossBarView struct {
	id       int32
	uuid     [16]byte
	dim      world.Dimension
	health   float32
	titleKey string
	// title 是快照时已转换好的标题（自定义条），避免每个玩家重复 string(NBT)。
	title string
	// titleNBT 非空时使用任意网络 NBT 文本组件（/bossbar 自定义标题）；
	// titleKey 用于实体血条的 translate 组件。
	titleNBT []byte
	// players 非 nil 时仅对这些玩家 UUID 显示；nil 表示所有玩家。
	// 快照发布后该 map 只读；命令层更新时必须整体替换，不能原地修改。
	players map[[16]byte]string
	allDims bool
	color   int32
	overlay int32
	flags   uint8
}

// witherPhase 返回 Wither 的阶段：0（>50%）、1（25%–50%）、2（≤25%）。
// 原版在生命值降到一半时获得“Wither 护甲”，四分之一时进入狂暴；gmcs
// 用阶段倍率近似：阶段 1 受到 50% 伤害，阶段 2 受到 25% 伤害，同时缩短
// 发射凋灵头颅的冷却。
func witherPhase(health float32) int {
	if health > 150 {
		return 0
	}
	if health > 75 {
		return 1
	}
	return 2
}

// mobDamageMultiplier 返回生物当前阶段对伤害的倍率（仅 Wither 有阶段）。
func mobDamageMultiplier(m *mob) float32 {
	if m == nil {
		return 1
	}
	multiplier := float32(1)
	if m.Kind == mobWither {
		switch witherPhase(m.Health) {
		case 1:
			multiplier = 0.5
		case 2:
			multiplier = 0.25
		}
	}
	if resistance := m.Effects[registry.MobEffectResistance]; resistance.active {
		// 抗性每级 -20% 伤害，与原版 MobEffect 的通用减伤一致。
		multiplier *= max(0, 1-0.2*float32(max(resistance.amplifier, 0)+1))
	}
	return multiplier
}

// bossBarSnapshot 返回当前所有存活 Wither/末影龙的血条快照。
// 由 tickMobs 在 entityMu 解锁后调用。
func (s *Server) bossBarSnapshot() []bossBarView {
	if s == nil {
		return nil
	}
	s.entityMu.Lock()
	if len(s.mobs) == 0 && s.dragon == nil {
		s.entityMu.Unlock()
		return s.customBossBarSnapshot()
	}
	var bars []bossBarView
	for _, m := range s.mobs {
		if m.Kind != mobWither || m.Dead {
			continue
		}
		bars = append(bars, bossBarView{
			id: m.ID, uuid: m.UUID, dim: m.Dim,
			health:   bossHealthFraction(m.Health, mobKinds[m.Kind].health),
			titleKey: witherBossTitleKey, color: witherBossColor, overlay: witherBossOverlay, flags: witherBossFlags,
		})
	}
	if s.dragon != nil && !s.dragon.Dead {
		bars = append(bars, bossBarView{
			id: s.dragon.ID, uuid: s.dragon.UUID, dim: s.dragon.Dim,
			health:   bossHealthFraction(s.dragon.Health, dragonMaxHealth),
			titleKey: dragonBossTitleKey, color: dragonBossColor, overlay: dragonBossOverlay, flags: dragonBossFlags,
		})
	}
	s.entityMu.Unlock()
	bars = append(bars, s.customBossBarSnapshot()...)
	bars = append(bars, s.raidBossBarViews()...)
	return bars
}

func bossHealthFraction(health, maxHealth float32) float32 {
	if maxHealth <= 0 {
		return 0
	}
	v := health / maxHealth
	if !(v > 0) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// syncBossBars 把当前 Boss 血条同步给在线玩家。
func (s *Server) syncBossBars(players []*session) {
	if s == nil || len(players) == 0 {
		return
	}
	// tick 与 /bossbar 命令都会调用；整个快照+同步必须线性化，否则旧快照
	// 可能在命令发送 Remove 后重新 Add 同一 UUID，或 Add/Remove 顺序颠倒。
	s.bossSyncMu.Lock()
	defer s.bossSyncMu.Unlock()
	bars := s.bossBarSnapshot()
	for _, player := range players {
		if player != nil && player.isJoined() {
			player.syncBossBars(bars)
		}
	}
}

// syncBossBars 同步单个玩家的血条集合：新增/更新/移除。
// bossMu 只保护 bossBars 映射；网络写入在锁外完成。
func (s *session) syncBossBars(bars []bossBarView) {
	if s == nil {
		return
	}
	if len(bars) == 0 {
		s.bossMu.Lock()
		if len(s.bossBars) == 0 {
			s.bossMu.Unlock()
			return
		}
		var removeBuf [4][]byte
		packets := removeBuf[:0]
		if len(s.bossBars) > len(removeBuf) {
			packets = make([][]byte, 0, len(s.bossBars))
		}
		for id, seen := range s.bossBars {
			packets = append(packets, protocol.EncodeBossBarRemove(seen.uuid))
			delete(s.bossBars, id)
		}
		s.bossMu.Unlock()
		for _, packet := range packets {
			s.tryWrite(packet)
		}
		return
	}

	dim := s.dimensionID()
	var stackWant [8]bossBarView
	wantSlice := stackWant[:0]
	var wantMap map[int32]bossBarView
	if len(bars) <= len(stackWant) {
		for _, bar := range bars {
			if !bar.allDims && bar.dim != dim {
				continue
			}
			if bar.players != nil {
				if _, ok := bar.players[s.uuid]; !ok {
					continue
				}
			}
			wantSlice = append(wantSlice, bar)
		}
	} else {
		for _, bar := range bars {
			if !bar.allDims && bar.dim != dim {
				continue
			}
			if bar.players != nil {
				if _, ok := bar.players[s.uuid]; !ok {
					continue
				}
			}
			if wantMap == nil {
				wantMap = make(map[int32]bossBarView, len(bars))
			}
			wantMap[bar.id] = bar
		}
	}

	hasWant := func(id int32) bool {
		if wantMap != nil {
			_, ok := wantMap[id]
			return ok
		}
		for i := range wantSlice {
			if wantSlice[i].id == id {
				return true
			}
		}
		return false
	}

	s.bossMu.Lock()
	if s.bossBars == nil {
		if len(wantSlice) == 0 && len(wantMap) == 0 {
			s.bossMu.Unlock()
			return
		}
		s.bossBars = make(map[int32]bossBarSeen)
	}
	var packetsBuf [4][]byte
	packets := packetsBuf[:0]
	for id, seen := range s.bossBars {
		if !hasWant(id) {
			packets = append(packets, protocol.EncodeBossBarRemove(seen.uuid))
			delete(s.bossBars, id)
		}
	}
	var titleNBTBuf [64]byte
	applyBar := func(bar bossBarView) {
		id := bar.id
		seen, ok := s.bossBars[id]
		title := bossBarTitle(bar)
		if !ok || seen.uuid != bar.uuid {
			if bar.titleNBT != nil {
				packets = append(packets, protocol.EncodeBossBarAdd(
					bar.uuid, bar.titleNBT, bar.health, bar.color, bar.overlay, bar.flags))
			} else {
				packets = append(packets, protocol.EncodeBossBarAddTranslatable(
					bar.uuid, bar.titleKey, bar.health, bar.color, bar.overlay, bar.flags))
			}
			s.bossBars[id] = bossBarSeen{
				uuid: bar.uuid, title: title, color: bar.color, overlay: bar.overlay,
				flags: bar.flags, health: bar.health,
			}
			return
		}
		if seen.title != title {
			if bar.titleNBT != nil {
				packets = append(packets, protocol.EncodeBossBarTitle(bar.uuid, bar.titleNBT))
			} else {
				packets = append(packets, protocol.EncodeBossBarTitle(bar.uuid, protocol.AppendNBTTranslatable(titleNBTBuf[:0], bar.titleKey)))
			}
			seen.title = title
		}
		if seen.color != bar.color || seen.overlay != bar.overlay {
			packets = append(packets, protocol.EncodeBossBarStyle(bar.uuid, bar.color, bar.overlay))
			seen.color, seen.overlay = bar.color, bar.overlay
		}
		if seen.flags != bar.flags {
			packets = append(packets, protocol.EncodeBossBarProperties(bar.uuid, bar.flags))
			seen.flags = bar.flags
		}
		if diff := math.Abs(float64(seen.health - bar.health)); diff > 0.0001 {
			packets = append(packets, protocol.EncodeBossBarHealth(bar.uuid, bar.health))
			seen.health = bar.health
		}
		s.bossBars[id] = seen
	}
	if wantMap != nil {
		for _, bar := range wantMap {
			applyBar(bar)
		}
	} else {
		for i := range wantSlice {
			applyBar(wantSlice[i])
		}
	}
	s.bossMu.Unlock()

	for _, packet := range packets {
		s.tryWrite(packet)
	}
}

// bossBarSeen 记录玩家已收到的 Boss 血条状态，避免每 tick 重复 add。
type bossBarSeen struct {
	uuid    [16]byte
	title   string
	color   int32
	overlay int32
	flags   uint8
	health  float32
}

func bossBarTitle(bar bossBarView) string {
	if bar.title != "" {
		return bar.title
	}
	return bar.titleKey
}

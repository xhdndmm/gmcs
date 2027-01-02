//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 最小袭击系统（原版 Raid 的垂直切片）。
//
// 范围（明确的行为边界，未接入完整村庄经济/村庄英雄判定）：
//   - 带不祥之兆（minecraft:bad_omen）的玩家右键钟时在钟的位置触发袭击，
//     消耗不掉等级；96 格内已有袭击时不再重复触发；
//   - 3 波袭击者（pillager/vindicator/ravager），每波全部死亡后 5 秒进入
//     下一波；最后一波清空为胜利，给附近玩家施加村庄英雄效果；
//   - 48 格内连续 30 秒没有存活玩家（离场或全部死亡）判定失败，剩余袭击者
//     被移除；
//   - 袭击者沿用现有生物 AI/掉落路径，不做袭击者专属增援、劫掠兽破坏方块、
//     唤魔者召唤等原版行为；
//   - 每波的第一名劫掠者是袭击队长（mob.RaidCaptain）；队长死亡时给击杀
//     玩家施加不祥之兆 I（120000 tick），非队长/非玩家击杀不结算；
//   - 进行中的袭击有 Boss 血条（event.minecraft.raid），进度按当前波次存活
//     袭击者数量/该波总数近似；袭击队长头戴不祥旗帜（CustomName="Ominous Banner"），
//     劫掠兽在 mobGriefing 开启时破坏碰撞盒附近的 #minecraft:leaves。
//
// 进行中的袭击随 raids.json 持久化，重启后按生物 UUID 重新绑定存活袭击者。
const (
	// raidSpawnRadius 是袭击者相对钟的水平生成半径（格）。
	raidSpawnRadius = 12.0
	// raidPlayerRadius 是判定“玩家仍在袭击现场”的水平半径（格）。
	raidPlayerRadius = 48.0
	// raidWaveDelayTicks 是两波袭击之间的间隔（5 秒）。
	raidWaveDelayTicks = 100
	// raidFailTicks 是现场无存活玩家的失败宽限（30 秒）。
	raidFailTicks = 600
	// raidDuplicateRadius 是同一维度内拒绝重复触发袭击的距离（格）。
	raidDuplicateRadius = 96.0
	// raidHeroTicks 是胜利后村庄英雄效果的持续时间（40 分钟）。
	raidHeroTicks = 48000
	// raidCaptainBadOmenTicks 是击杀袭击队长后施加的不祥之兆时长（原版
	// Raid 的 120000 tick = 100 分钟）。
	raidCaptainBadOmenTicks = 120000

	r1706RaidPlayerRadiusSq    = raidPlayerRadius * raidPlayerRadius
	r1706RaidDuplicateRadiusSq = raidDuplicateRadius * raidDuplicateRadius
)

// raidWaves 是 3 波袭击者的组成：每波固定名单，保证可测试。
var raidWaves = [][]mobKind{
	{mobPillager, mobPillager, mobVindicator},
	{mobPillager, mobVindicator, mobRavager},
	{mobVindicator, mobPillager, mobPillager, mobRavager},
}

var (
	r1706RaidWaveCaptainIndices = func() [3]int {
		var out [3]int
		for i, kinds := range raidWaves {
			out[i] = raidWaveCaptainIndex(kinds)
		}
		return out
	}()
	r1706RaidWaveOffsets = func() [3][][2]float64 {
		var out [3][][2]float64
		for w, kinds := range raidWaves {
			offsets := make([][2]float64, len(kinds))
			for i := range kinds {
				angle := 2 * math.Pi * float64(i) / float64(len(kinds))
				offsets[i] = [2]float64{
					math.Cos(angle) * raidSpawnRadius,
					math.Sin(angle) * raidSpawnRadius,
				}
			}
			out[w] = offsets
		}
		return out
	}()
)

// raidWaveCaptainIndex 返回波次中第一名劫掠者的下标（-1 表示该波没有
// 劫掠者，此时不生成袭击队长）。
func raidWaveCaptainIndex(kinds []mobKind) int {
	for i, kind := range kinds {
		if kind == mobPillager {
			return i
		}
	}
	return -1
}

// raidState 是一场进行中的袭击；字段由 Server.raidMu 保护。
type raidState struct {
	ID               int32
	UUID             [16]byte
	Dim              world.Dimension
	CenterX, CenterY float64
	CenterZ          float64
	// BadOmenLevel 是触发者的不祥之兆等级（amplifier + 1），用于村庄英雄时长。
	BadOmenLevel int32
	// Wave 是当前波次下标（0 起）。
	Wave int
	// MobIDs 是当前波次生成的袭击者实体 ID。
	MobIDs map[int32]struct{}
	// Spawning 表示正在生成当前波次（此时不能判定“全部死亡”）。
	Spawning bool
	// Delay 是距离下一波生成的剩余 tick。
	Delay int
	// SpawnPending 表示延迟已结束、需要生成 raid.Wave 指定的波次。
	SpawnPending bool
	// EmptyTicks 是现场连续无存活玩家的 tick 数。
	EmptyTicks int
}

// raidEnding 是一场袭击的结算结果（在 raidMu 之外处理消息与实体移除）。
type raidEnding struct {
	raid    *raidState
	victory bool
}

// raidWaveSpawn 是一次待执行的波次生成请求。
type raidWaveSpawn struct {
	raidID int32
	wave   int
}

// tryStartRaidFromBell 检查敲钟的玩家是否带不祥之兆并触发袭击，返回是否
// 触发。调用方必须位于会话读循环（会写玩家的效果数据包）。
func (s *Server) tryStartRaidFromBell(player *session, dim world.Dimension, x, y, z int) bool {
	if s == nil || player == nil || !s.mobsEnabled || !s.rules.raidsEnabled() || !s.envCanStartRaid(dim) {
		return false
	}
	if !player.hasEffect(registry.MobEffectBadOmen) {
		return false
	}
	level := min(max(player.effectLevel(registry.MobEffectBadOmen), 1), 5)
	cx, cz, cy := float64(x)+0.5, float64(z)+0.5, float64(y)
	const maxActiveRaids = 64
	s.raidMu.Lock()
	if len(s.raids) >= maxActiveRaids {
		s.raidMu.Unlock()
		return false
	}
	for _, existing := range s.raids {
		if existing == nil || existing.Dim != dim {
			continue
		}
		dx, dz := existing.CenterX-cx, existing.CenterZ-cz
		if dx*dx+dz*dz <= r1706RaidDuplicateRadiusSq {
			s.raidMu.Unlock()
			return false
		}
	}
	raid := &raidState{
		ID:           s.raidSeq,
		UUID:         newEntityUUID(),
		Dim:          dim,
		CenterX:      cx,
		CenterY:      cy,
		CenterZ:      cz,
		BadOmenLevel: level,
		Spawning:     true,
	}
	s.raidSeq++
	if s.raids == nil {
		s.raids = make(map[int32]*raidState)
	}
	s.raids[raid.ID] = raid
	s.raidMu.Unlock()

	// 原版在触发袭击时清除不祥之兆；这里同步发送效果移除包。
	if packet := player.removeEffect(registry.MobEffectBadOmen); packet != nil {
		player.tryWrite(packet)
	}
	player.awardCustomStat(protocol.CustomStatRaidTrigger, 1)
	s.spawnRaidWave(raid, 0)
	s.broadcastRaidTitle(dim, cx, cz, "Raid started!")
	return true
}

// spawnRaidWave 生成指定波次的袭击者并记录实体 ID。生成在 raidMu 之外
// 完成；记录前通过 Spawning 标记阻止 tick 把空 MobIDs 误判为“全部死亡”。
func (s *Server) spawnRaidWave(raid *raidState, wave int) {
	if s == nil || raid == nil || wave < 0 || wave >= len(raidWaves) {
		return
	}
	kinds := raidWaves[wave]
	captainIndex := r1706RaidWaveCaptainIndices[wave]
	offsets := r1706RaidWaveOffsets[wave]
	w := s.worldFor(raid.Dim)
	var idBuf [4]int32
	ids := idBuf[:0]
	for i, kind := range kinds {
		x := raid.CenterX + offsets[i][0]
		z := raid.CenterZ + offsets[i][1]
		y := raid.CenterY
		if w != nil {
			if ground, ok := w.GroundYLoaded(int(math.Floor(x)), int(math.Floor(z))); ok {
				y = ground
			}
		}
		// 队长标记在生成包发布前通过 configure 写入，避免生成后单独加锁
		// 设置时被同一帧的玩家击杀抢先。原版队长由头部 ominous banner
		// 装备标识客户端的队长渲染（Raider 索引 16 是 DATA_IS_CELEBRATING）。
		var configure func(*mob)
		if i == captainIndex {
			configure = func(m *mob) {
				m.RaidCaptain = true
				if banner, ok := ominousBannerStack(); ok {
					m.Equipment[protocol.EquipmentHead] = banner
				}
			}
		}
		if m := s.addMobSpawnConfigured(raid.Dim, kind, x, y, z, 0, false, configure); m != nil {
			ids = append(ids, m.ID)
		}
	}
	s.raidMu.Lock()
	if current, ok := s.raids[raid.ID]; ok {
		current.Spawning = false
		current.MobIDs = make(map[int32]struct{}, len(ids))
		for _, id := range ids {
			current.MobIDs[id] = struct{}{}
		}
	}
	s.raidMu.Unlock()
}

// raidCaptainKillerLocked 返回击杀袭击队长的在线玩家，供 tickMobs 在解锁
// 后施加不祥之兆。只有玩家伤害会写入 HurtByName；生物击杀（只有
// HurtByMobID）与环境死亡（两个字段都没有）不返回玩家。调用方必须持有
// entityMu。
func raidCaptainKillerLocked(m *mob, players []*session) *session {
	if m == nil || !m.RaidCaptain || m.HurtByName == "" {
		return nil
	}
	for _, player := range players {
		if player != nil && player.name == m.HurtByName && player.isJoined() {
			return player
		}
	}
	return nil
}

// tickRaids 推进全部袭击：波次切换、无玩家失败与清空胜利。巡逻队没有
// 独立的 tick 入口，随袭击系统一起在实体模拟阶段推进（见 patrol.go）。
func (s *Server) tickRaids(players []*session) {
	if s == nil {
		return
	}
	s.tickPatrols(players)
	if !s.mobsEnabled {
		return
	}
	var spawns []raidWaveSpawn
	var endings []raidEnding
	s.raidMu.Lock()
	if len(s.raids) == 0 {
		s.raidMu.Unlock()
		return
	}
	s.entityMu.Lock()
	for id, raid := range s.raids {
		if raid == nil {
			delete(s.raids, id)
			continue
		}
		if raidNearbyPlayers(players, raid) == 0 {
			raid.EmptyTicks++
		} else {
			raid.EmptyTicks = 0
		}
		if raid.EmptyTicks >= raidFailTicks {
			delete(s.raids, id)
			endings = append(endings, raidEnding{raid: raid})
			continue
		}
		if raid.Spawning {
			continue
		}
		if raid.Delay < 0 {
			raid.Delay = 0
		}
		if raid.Delay > 0 {
			raid.Delay--
			if raid.Delay == 0 {
				raid.SpawnPending = true
			}
			continue
		}
		if raid.Wave < 0 {
			raid.Wave = 0
		}
		if raid.SpawnPending {
			raid.SpawnPending = false
			spawns = append(spawns, raidWaveSpawn{raidID: id, wave: raid.Wave})
			continue
		}
		if raidWaveAliveLocked(s, raid) {
			continue
		}
		if raid.Wave >= len(raidWaves)-1 {
			delete(s.raids, id)
			endings = append(endings, raidEnding{raid: raid, victory: true})
			continue
		}
		raid.Wave++
		raid.Delay = raidWaveDelayTicks
	}
	s.entityMu.Unlock()
	s.raidMu.Unlock()

	for _, spawn := range spawns {
		s.raidMu.Lock()
		raid := s.raids[spawn.raidID]
		s.raidMu.Unlock()
		if raid != nil {
			s.spawnRaidWave(raid, spawn.wave)
			s.broadcastRaidTitle(raid.Dim, raid.CenterX, raid.CenterZ,
				"Raid wave "+strconv.Itoa(spawn.wave+1)+"!")
		}
	}
	for _, ending := range endings {
		s.finishRaid(ending)
	}
	if len(endings) > 0 {
		// 胜利/失败时立即移除 Boss 血条，避免等下一帧 tickMobs 的常规同步；
		// 失败时 finishRaid 已移除剩余袭击者。
		s.syncBossBars(players)
	}
}

// raidWaveAliveLocked 报告当前波次是否仍有存活袭击者。调用方必须持有
// entityMu 与 raidMu。
func raidWaveAliveLocked(s *Server, raid *raidState) bool {
	if s == nil || raid == nil {
		return false
	}
	for id := range raid.MobIDs {
		if m := s.mobs[id]; m != nil && !m.Dead {
			return true
		}
	}
	return false
}

// raidNearbyPlayers 统计袭击现场内已加入且存活的玩家数量。
func raidNearbyPlayers(players []*session, raid *raidState) int {
	if raid == nil || !isFiniteFloat64(raid.CenterX) || !isFiniteFloat64(raid.CenterZ) {
		return 0
	}
	count := 0
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != raid.Dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
			continue
		}
		dx, dz := px-raid.CenterX, pz-raid.CenterZ
		distSq := dx*dx + dz*dz
		if !isFiniteFloat64(distSq) || distSq > r1706RaidPlayerRadiusSq {
			continue
		}
		count++
	}
	return count
}

// finishRaid 结算一场袭击：胜利时给附近存活玩家施加村庄英雄，失败时移除
// 剩余袭击者，并向附近玩家发送标题与系统消息。
func (s *Server) finishRaid(ending raidEnding) {
	raid := ending.raid
	if s == nil || raid == nil {
		return
	}
	players := s.playerSnapshot()
	if ending.victory {
		amplifier := min(max(ending.raid.BadOmenLevel-1, 0), 4)
		for _, player := range players {
			if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != raid.Dim {
				continue
			}
			px, _, pz, _, _ := player.playerPosition()
			if !isFiniteFloat64(px) || !isFiniteFloat64(pz) ||
				!isFiniteFloat64(raid.CenterX) || !isFiniteFloat64(raid.CenterZ) {
				continue
			}
			dx, dz := px-raid.CenterX, pz-raid.CenterZ
			distSq := dx*dx + dz*dz
			if !isFiniteFloat64(distSq) || distSq > r1706RaidPlayerRadiusSq {
				continue
			}
			player.awardCustomStat(protocol.CustomStatRaidWin, 1)
			// 每个玩家的效果包携带自己的实体 ID，不能复用同一个包。
			if packet := player.applyEffect(registry.MobEffectHeroOfTheVillage, raidHeroTicks, amplifier, true); packet != nil {
				player.tryWrite(packet)
			}
		}
		s.broadcastRaidTitleTo(raid.Dim, raid.CenterX, raid.CenterZ, "Raid Victory!", players)
		return
	}
	// 失败：移除剩余袭击者（原版袭击失败时袭击者退场）。
	var removals []int32
	s.entityMu.Lock()
	for id := range raid.MobIDs {
		if m := s.mobs[id]; m != nil && !m.Dead {
			m.Dead = true
			delete(s.mobs, id)
			removals = append(removals, id)
		}
	}
	s.entityMu.Unlock()
	if len(removals) > 0 {
		s.broadcastToNearby(raid.Dim, protocol.EncodeRemoveEntities(removals),
			raid.CenterX, raid.CenterZ, players)
	}
	s.broadcastRaidTitleTo(raid.Dim, raid.CenterX, raid.CenterZ, "Raid failed.", players)
}

// broadcastRaidTitle 向袭击中心附近的玩家发送标题与系统消息。
func (s *Server) broadcastRaidTitle(dim world.Dimension, x, z float64, text string) {
	s.broadcastRaidTitleTo(dim, x, z, text, s.playerSnapshot())
}

func (s *Server) broadcastRaidTitleTo(dim world.Dimension, x, z float64, text string, players []*session) {
	s.broadcastToNearby(dim, protocol.EncodeSetTitleText(protocol.AppendNBTString(nil, text)), x, z, players)
	s.broadcastToNearby(dim, protocol.EncodeSystemChat(text), x, z, players)
}

// raidBossBarViews 返回进行中袭击的 Boss 血条快照。血条进度按“当前波次
// 仍存活袭击者数量 / 该波总数”计算；与原版 Raid 的 Boss 血条按袭击者生命
// 汇总不同，这里只统计数量，避免为血条引入逐只生命值缓存。调用方不得持有
// entityMu 或 raidMu；锁顺序与 tickRaids 一致（raidMu → entityMu）。
func (s *Server) raidBossBarViews() []bossBarView {
	if s == nil {
		return nil
	}
	s.raidMu.Lock()
	if len(s.raids) == 0 {
		s.raidMu.Unlock()
		return nil
	}
	s.entityMu.Lock()
	bars := make([]bossBarView, 0, len(s.raids))
	for _, raid := range s.raids {
		if raid == nil {
			continue
		}
		total := 0
		if raid.Wave >= 0 && raid.Wave < len(raidWaves) {
			total = len(raidWaves[raid.Wave])
		}
		alive := 0
		for id := range raid.MobIDs {
			if m := s.mobs[id]; m != nil && !m.Dead {
				alive++
			}
		}
		health := float32(1)
		if total > 0 {
			health = float32(alive) / float32(total)
		}
		if health < 0 {
			health = 0
		} else if health > 1 {
			health = 1
		}
		bars = append(bars, bossBarView{
			id: raid.ID, uuid: raid.UUID, dim: raid.Dim, health: health,
			titleKey: "event.minecraft.raid", color: protocol.BossBarColorRed,
			overlay: protocol.BossBarOverlayProgress,
		})
	}
	s.entityMu.Unlock()
	s.raidMu.Unlock()
	return bars
}

// ominousBannerStack 构造袭击队长头部佩戴的不祥旗帜（1.21.11 物品注册表中
// 没有独立 minecraft:ominous_banner 物品，由 white_banner + Ominous Banner 名称表示）。
func ominousBannerStack() (item.Stack, bool) {
	banner, err := item.FromName("minecraft:white_banner", 1)
	if err != nil {
		return item.Stack{}, false
	}
	banner.CustomName = "Ominous Banner"
	return banner, true
}

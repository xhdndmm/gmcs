//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var (
	silverfishInfestedOnce   sync.Once
	silverfishInfestedMin    uint16
	silverfishInfestedMax    uint16
	silverfishInfestedHost   map[uint16]uint16
	r1806InfestedHostDense   []uint16
	r1806InfestedDenseOffset uint16
)

func initSilverfishInfestedCache() {
	silverfishInfestedOnce.Do(func() {
		m := make(map[uint16]uint16, 16)
		minState := ^uint16(0)
		var maxState uint16
		for name, def := range registry.BlockStateIDs {
			if !isInfestedBlockName(name) {
				continue
			}
			r, ok := registry.BlockStateRangeOf(def)
			if !ok {
				if host, ok := infestedHostState(def, name); ok {
					m[def] = host
					if def < minState {
						minState = def
					}
					if def > maxState {
						maxState = def
					}
				}
				continue
			}
			for state := r.Start; state <= r.End; state++ {
				if host, ok := infestedHostState(state, name); ok {
					m[state] = host
					if state < minState {
						minState = state
					}
					if state > maxState {
						maxState = state
					}
				}
				if state == r.End {
					break
				}
			}
		}
		if len(m) > 0 {
			silverfishInfestedMin = minState
			silverfishInfestedMax = maxState
			silverfishInfestedHost = m
			span := int(maxState-minState) + 1
			if span > 0 && span <= 4096 {
				dense := make([]uint16, span)
				for st, host := range m {
					dense[st-minState] = host + 1
				}
				r1806InfestedDenseOffset = minState
				r1806InfestedHostDense = dense
			}
		}
	})
}

func silverfishInfestedHostOf(state uint16) (uint16, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	initSilverfishInfestedCache()
	if state < silverfishInfestedMin || state > silverfishInfestedMax {
		return 0, false
	}
	if dense := r1806InfestedHostDense; dense != nil {
		v := dense[state-r1806InfestedDenseOffset]
		if v == 0 {
			return 0, false
		}
		return v - 1, true
	}
	host, ok := silverfishInfestedHost[state]
	return host, ok
}

// isInfestedBlockName 报告方块是否为蠹虫藏身的 infested_* 方块。
func isInfestedBlockName(name string) bool {
	return strings.HasPrefix(name, "minecraft:infested_")
}

// silverfishCanHide 在蠹虫附近搜索可藏身的 infested 方块。
// 范围对照原版 Silverfish.SilverfishMergeWithStoneGoal：y ±5、x/z ±10。
func (s *Server) silverfishCanHide(w *world.World, m *mob) bool {
	initSilverfishInfestedCache()
	if len(silverfishInfestedHost) == 0 {
		return false
	}
	minS, maxS := silverfishInfestedMin, silverfishInfestedMax
	dense := r1806InfestedHostDense
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	for dy := -5; dy <= 5; dy++ {
		if _, ok := world.SectionIndex(y + dy); !ok {
			continue
		}
		by := y + dy
		for dx := -10; dx <= 10; dx++ {
			bx := x + dx
			for dz := -10; dz <= 10; dz++ {
				state := w.BlockAtNoLoad(bx, by, z+dz)
				if state == world.AirBlock || state < minS || state > maxS {
					continue
				}
				if dense != nil {
					if dense[state-minS] != 0 {
						return true
					}
					continue
				}
				if _, ok := silverfishInfestedHost[state]; ok {
					return true
				}
			}
		}
	}
	return false
}

// spawnSilverfishFromInfested 在 infested 方块被移除时生成蠹虫。
func (s *Server) spawnSilverfishFromInfested(dim world.Dimension, state uint16, x, y, z int) {
	name, ok := s.blockNameOf(state)
	if !ok || !isInfestedBlockName(name) {
		return
	}
	s.addMob(dim, mobSilverfish, float64(x)+0.5, float64(y), float64(z)+0.5)
}

// 原版 daf$b（SilverfishWakeUpFriendsGoal）的常量（1.21.11）：受击后 h()
// 把倒计时设为 adjustedTickDelay(20)；倒计时归零时以蠹虫所在方块位置为中心
// 扫描 y ±5、x/z ±10（11×21×21）的 infested 方块。
const (
	silverfishWakeDelayTicks = 20
	silverfishWakeRangeY     = 5
	silverfishWakeRangeXZ    = 10
)

// silverfishWakeScanOrder 返回原版扫描顺序 0、1、-1、2、-2…（daf$b.a() 里
// `i = (i <= 0 ? 1 : 0) - i` 的展开），即从蠹虫所在位置向外扩散。
func silverfishWakeScanOrder(limit int) []int {
	order := make([]int, 0, limit*2+1)
	for value := 0; value <= limit && value >= -limit; {
		order = append(order, value)
		if value <= 0 {
			value = 1 - value
		} else {
			value = -value
		}
	}
	return order
}

// silverfishWakeOrderY/XZ 预先展开扫描顺序，避免每次唤醒重新生成。
var (
	silverfishWakeOrderY  = silverfishWakeScanOrder(silverfishWakeRangeY)
	silverfishWakeOrderXZ = silverfishWakeScanOrder(silverfishWakeRangeXZ)
)

// pendingSilverfishWake 是一次唤醒扫描命中的 infested 方块；写方块与生成
// 蠹虫都要重入 entityMu，因此锁内只排队，解锁后由 applySilverfishWake 结算。
type pendingSilverfishWake struct {
	dim     world.Dimension
	x, y, z int
	// current 是被命中的 infested 方块状态，host 是还原后的宿主方块状态。
	current uint16
	host    uint16
	// griefing 记录扫描瞬间的 mobGriefing 规则值（原版 daf$b.a() 在扫描时
	// 读取 GameRules.RULE_MOBGRIEFING）。
	griefing bool
}

// alertSilverfishWakeLocked 对应原版 daf.a(axf, cex, float) 里调用的
// daf$b.h()：受击时在倒计时为 0 的前提下重新计时 20 tick（连续受击不会
// 延后已经开始的唤醒）。调用方必须持有 entityMu。
func (s *Server) alertSilverfishWakeLocked(m *mob) {
	if m == nil || m.Kind != mobSilverfish || m.SilverfishWakeTicks > 0 {
		return
	}
	m.SilverfishWakeTicks = silverfishWakeDelayTicks
}

// tickSilverfishWake 推进蠹虫的唤醒倒计时。原版在 hurtServer 里按“伤害源
// 带 attacking entity 或属于 minecraft:always_triggers_silverfish（1.21.11
// 只有 minecraft:magic）”通知 goal；gmcs 的 tick 钩子只能观察生命值下降
// （与 tickAxolotlPlayDead/tickEndermanTeleport 相同），因此任何伤害都会
// 唤醒——这是与原版的已知差异。命中结果写入 wakes，由调用方在解锁后结算。
// 调用方必须持有 entityMu。
func (s *Server) tickSilverfishWake(w *world.World, m *mob, wakes *[]pendingSilverfishWake) {
	if m == nil || m.Kind != mobSilverfish {
		return
	}
	if m.PrevHealth <= 0 {
		// entities.json 恢复的生物没有伤害基准：首次 tick 只同步，不误判。
		m.PrevHealth = m.Health
		return
	}
	if !m.Dead && m.Health < m.PrevHealth {
		s.alertSilverfishWakeLocked(m)
	}
	m.PrevHealth = m.Health
	if m.Dead || w == nil || m.SilverfishWakeTicks <= 0 {
		return
	}
	m.SilverfishWakeTicks--
	if m.SilverfishWakeTicks == 0 {
		s.silverfishWakeScan(m, w, wakes)
	}
}

// silverfishWakeScan 对应原版 daf$b.a()：按由内向外的顺序扫描
// y ±5、x/z ±10 内的 infested 方块；每命中一个方块后以 50% 概率结束本次
// 扫描（原版 `if (random.nextBoolean()) break`），因此单次唤醒转换的方块数
// 有界（期望 ≈2，上限为体积 11×21×21）。
// 调用方必须持有 entityMu。
func (s *Server) silverfishWakeScan(m *mob, w *world.World, wakes *[]pendingSilverfishWake) {
	initSilverfishInfestedCache()
	if len(silverfishInfestedHost) == 0 {
		return
	}
	minS, maxS := silverfishInfestedMin, silverfishInfestedMax
	dense := r1806InfestedHostDense
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	griefing := s.rules.mobGriefing.Load()
	for _, dy := range silverfishWakeOrderY {
		if _, ok := world.SectionIndex(y + dy); !ok {
			continue
		}
		by := y + dy
		for _, dx := range silverfishWakeOrderXZ {
			bx := x + dx
			for _, dz := range silverfishWakeOrderXZ {
				state := w.BlockAtNoLoad(bx, by, z+dz)
				if state == world.AirBlock || state < minS || state > maxS {
					continue
				}
				var host uint16
				if dense != nil {
					v := dense[state-minS]
					if v == 0 {
						continue
					}
					host = v - 1
				} else {
					var ok bool
					host, ok = silverfishInfestedHost[state]
					if !ok {
						continue
					}
				}
				*wakes = append(*wakes, pendingSilverfishWake{
					dim: m.Dim, x: bx, y: by, z: z + dz,
					current: state, host: host, griefing: griefing,
				})
				if s.nextInt(2) != 0 {
					return
				}
			}
		}
	}
}

// infestedHostState 返回 infested 方块对应的宿主方块状态（原版
// edw.r(state)/hostStateByInfested）：infested_<host> 去掉前缀即宿主名，
// 柱状方块（infested_deepslate）保留 axis 属性。
func infestedHostState(state uint16, name string) (uint16, bool) {
	hostName := "minecraft:" + strings.TrimPrefix(name, "minecraft:infested_")
	if table, ok := registry.PlacementAxis[name]; ok {
		hostTable, ok := registry.PlacementAxis[hostName]
		if ok {
			for i, candidate := range table {
				if candidate == state {
					return hostTable[i], true
				}
			}
		}
	}
	host, ok := registry.BlockStateIDs[hostName]
	return host, ok
}

// applySilverfishWake 在 entityMu 解锁后结算一次唤醒。mobGriefing 为 true 时
// 按原版 destroyBlock(pos, true, silverfish) 移除 infested 方块并生成蠹虫
// （与玩家挖掉 infested 方块共用 removeBlockAndBroadcast）；为 false 时把
// 方块还原成宿主方块（原版 setBlock(hostState, 3)），不生成蠹虫。
func (s *Server) applySilverfishWake(wake pendingSilverfishWake) {
	w := s.worldFor(wake.dim)
	if w == nil {
		return
	}
	if wake.griefing {
		s.removeBlockAndBroadcast(wake.dim, w, wake.x, wake.y, wake.z, wake.current)
		return
	}
	if !w.SetBlock(wake.x, wake.y, wake.z, wake.host) {
		return
	}
	s.broadcastBlockUpdate(wake.dim, wake.x, wake.y, wake.z, int32(wake.host))
}

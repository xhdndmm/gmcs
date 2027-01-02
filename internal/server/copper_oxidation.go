//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type copperStateMeta struct {
	name       string
	family     string
	next       string
	ordinal    int
	oxidizable bool
	valid      bool
}

var copperStateTable = sync.OnceValue(func() map[uint16]copperStateMeta {
	table := make(map[uint16]copperStateMeta, 512)
	for name, def := range registry.BlockStateIDs {
		ordinal, notWaxed := copperOxidationOrdinal(name)
		if !notWaxed {
			continue
		}
		if !strings.Contains(name, "copper") && !strings.Contains(name, "lightning_rod") {
			continue
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		next, oxidizable := copperNextOxidation(name)
		meta := copperStateMeta{
			name:       name,
			family:     copperFamily(name),
			next:       next,
			ordinal:    ordinal,
			oxidizable: oxidizable,
			valid:      true,
		}
		for state := r.Start; ; state++ {
			table[state] = meta
			if state == r.End {
				break
			}
		}
	}
	return table
})

// 铜的随机氧化：1.21.11 WeatheringCopper/ChangeOverTimeBlock。
// 每随机刻以 3/4096 选中登记位置，再按 ChangeOverTimeBlock.changeOverTime
// 的 0.05688889 基础概率和 4 格邻域比例推进一级氧化。
const (
	copperOxidationTickNumerator   = 3
	copperOxidationTickDenominator = 4096
	copperOxidationBaseChance      = 0.05688889
)

// copperOxidationOrdinal 返回 0=未氧化、1=exposed、2=weathered、3=oxidized。
func copperOxidationOrdinal(name string) (int, bool) {
	base := strings.TrimPrefix(name, "minecraft:")
	if strings.HasPrefix(base, "waxed_") {
		return 0, false
	}
	switch {
	case strings.HasPrefix(base, "exposed_"):
		return 1, true
	case strings.HasPrefix(base, "weathered_"):
		return 2, true
	case strings.HasPrefix(base, "oxidized_"):
		return 3, true
	}
	return 0, true
}

// copperFamily 把氧化等级去掉，得到同一方块家族的名字。
func copperFamily(name string) string {
	base := strings.TrimPrefix(name, "minecraft:")
	base = strings.TrimPrefix(base, "waxed_")
	base = strings.TrimPrefix(base, "exposed_")
	base = strings.TrimPrefix(base, "weathered_")
	base = strings.TrimPrefix(base, "oxidized_")
	if base == "copper" {
		return "copper_block"
	}
	return base
}

// copperNextOxidation 返回下一级氧化方块名；不可氧化/已氧化返回 false。
func copperNextOxidation(name string) (string, bool) {
	base := strings.TrimPrefix(name, "minecraft:")
	if strings.HasPrefix(base, "waxed_") {
		return "", false
	}
	var next string
	switch {
	case strings.HasPrefix(base, "oxidized_"):
		return "", false
	case strings.HasPrefix(base, "weathered_"):
		next = "oxidized_" + strings.TrimPrefix(base, "weathered_")
	case strings.HasPrefix(base, "exposed_"):
		next = "weathered_" + strings.TrimPrefix(base, "exposed_")
	case base == "copper_block":
		next = "exposed_copper"
	case base == "chiseled_copper":
		next = "exposed_chiseled_copper"
	case base == "lightning_rod":
		next = "exposed_lightning_rod"
	case strings.HasPrefix(base, "copper_"):
		next = "exposed_" + base
	case strings.HasPrefix(base, "cut_copper"):
		next = "exposed_" + base
	default:
		return "", false
	}
	target := "minecraft:" + next
	if _, ok := registry.BlockStateIDs[target]; !ok {
		return "", false
	}
	return target, true
}

func isOxidizableCopperState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	meta, ok := copperStateTable()[state]
	return ok && meta.oxidizable
}

func (s *Server) registerCopperAt(dim world.Dimension, x, y, z int) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.farmMu.Lock()
	if s.copperBlocks == nil {
		s.copperBlocks = make(map[containerKey]struct{})
	}
	s.copperBlocks[key] = struct{}{}
	s.farmMu.Unlock()
}

func (s *Server) unregisterCopperAt(dim world.Dimension, x, y, z int) {
	if s == nil {
		return
	}
	s.farmMu.Lock()
	delete(s.copperBlocks, containerKey{dim: dim, x: x, y: y, z: z})
	s.farmMu.Unlock()
}

func (s *Server) nextRandomFloat24() float64 {
	return float64(s.nextRandom()&0xFFFFFF) / float64(1<<24)
}

// tickCopperAt 执行一个已登记铜方块的随机刻。
func (s *Server) tickCopperAt(key containerKey) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(key.y); !ok {
		s.unregisterCopperAt(key.dim, key.x, key.y, key.z)
		return
	}
	w := s.worldFor(key.dim)
	if w == nil || !w.ChunkLoaded(key.x, key.z) {
		s.unregisterCopperAt(key.dim, key.x, key.y, key.z)
		return
	}
	state, loaded := w.BlockAtLoaded(key.x, key.y, key.z)
	if !loaded || state == world.AirBlock {
		s.unregisterCopperAt(key.dim, key.x, key.y, key.z)
		return
	}
	meta, ok := copperStateTable()[state]
	if !ok || !meta.oxidizable {
		s.unregisterCopperAt(key.dim, key.x, key.y, key.z)
		return
	}
	// 3/4096 的随机刻选中判定已由 tickCrops 的统一筛选完成（与作物相同；
	// 常量保持一致，避免重复消费随机数改变氧化速率）。
	next, ok := s.copperOxidationTarget(w, key, meta.name)
	if !ok {
		return
	}
	s.applyCopperOxidation(w, key, next)
}

// applyCopperOxidation 应用一次已判定成功的氧化转换，保留方块属性。
func (s *Server) applyCopperOxidation(w *world.World, key containerKey, next string) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(key.y); !ok {
		return false
	}
	state, loaded := w.BlockAtLoaded(key.x, key.y, key.z)
	if !loaded {
		return false
	}
	oldName, props, propOK := registry.StateProps(state)
	if !propOK {
		oldName, _ = s.blockNameOf(state)
	}
	targetState, ok := registry.BlockStateWithProps(next, props)
	if !ok {
		targetState = registry.BlockStateIDs[next]
	}
	if !w.SetBlockLoaded(key.x, key.y, key.z, targetState) {
		return false
	}
	// 铜氧化是同一功能家族的方块状态演化，保留挂起的计划刻（例如避雷针
	// 雷击后的 powered 复位计时），但把类型键从旧方块名迁到新方块名。
	s.migrateScheduledBlockTick(key, oldName, next)
	s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(targetState))
	if !isOxidizableCopperState(targetState) {
		s.unregisterCopperAt(key.dim, key.x, key.y, key.z)
	}
	return true
}

// copperOxidationTarget 计算 ChangeOverTimeBlock 的邻域判定和目标状态。
func (s *Server) copperOxidationTarget(w *world.World, key containerKey, name string) (string, bool) {
	if s == nil || w == nil {
		return "", false
	}
	if _, ok := world.SectionIndex(key.y); !ok {
		return "", false
	}
	if s.nextRandomFloat24() >= copperOxidationBaseChance {
		return "", false
	}
	current, _ := copperOxidationOrdinal(name)
	family := copperFamily(name)
	table := copperStateTable()
	older, same, newer := 0, 0, 0
	for dx := -4; dx <= 4; dx++ {
		for dy := -4; dy <= 4; dy++ {
			if _, ok := world.SectionIndex(key.y + dy); !ok {
				continue
			}
			for dz := -4; dz <= 4; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				other := w.BlockAtNoLoad(key.x+dx, key.y+dy, key.z+dz)
				if other == world.AirBlock {
					continue
				}
				meta, ok := table[other]
				if !ok || meta.family != family {
					continue
				}
				if meta.ordinal < current {
					older++
				} else if meta.ordinal == current {
					same++
				} else {
					newer++
				}
			}
		}
	}
	if older > 0 {
		return "", false
	}
	ratio := float64(newer+1) / float64(newer+same+1)
	chance := ratio * ratio
	if current == 0 {
		chance *= 0.75
	}
	if s.nextRandomFloat24() >= chance {
		return "", false
	}
	return copperNextOxidation(name)
}

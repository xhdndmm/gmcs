//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 炽足兽寒冷/颤抖状态。
//
// 1.21.11 的 Strider.tick 每 tick 用“是否站在/浸在 strider_warm_blocks
// （默认岩浆）或骑乘者也在颤抖”计算 DATA_SUFFOCATING，并通过移动速度属性的
// -0.34 修饰（即 0.66 倍）降低陆地上的速度；客户端据该布尔值播放颤抖动画。
// 本实现按任务要求进一步简化为：只有主世界且脚部/脚下不是岩浆时受寒，
// 下界与岩浆中均恢复正常（原版在下界离开岩浆同样会颤抖，这是已知差异）。
// 状态切换时发送索引 18 的布尔元数据；未切换的 tick 不重复发包。
const (
	// striderColdSpeedMultiplier 对应原版 suffocating 属性的 -34% 移动速度
	// 修饰（1.0 - 0.34 = 0.66）。
	striderColdSpeedMultiplier = 0.66
)

// striderSuffocatingMetadata 返回 Strider.DATA_SUFFOCATING 的 Set Entity Data
// 包（索引 18，Boolean）。
func striderSuffocatingMetadata(id int32, cold bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataStriderSuffocatingIndex, cold)
}

// striderWalkSpeed 返回炽足兽当前的服务端行走速度。寒冷时乘以原版
// -34% 移动速度修饰对应的 0.66 倍率。
func striderWalkSpeed(m *mob) float64 {
	speed := mobKinds[mobStrider].walkSpeed
	if m != nil && m.StriderCold {
		speed *= striderColdSpeedMultiplier
	}
	return speed
}

// tickStriderCold 更新炽足兽的寒冷状态并返回需要广播的元数据包。
// 调用方必须持有 entityMu。返回 ok=false 表示状态未变化。
func (s *Server) tickStriderCold(w *world.World, m *mob) (mobEnvironment, bool) {
	if m == nil || m.Kind != mobStrider || w == nil {
		return mobEnvironment{}, false
	}
	cold := m.Dim == world.DimensionOverworld && !striderInWarmBlock(w, m)
	if cold == m.StriderCold {
		return mobEnvironment{}, false
	}
	m.StriderCold = cold
	return mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{striderSuffocatingMetadata(m.ID, cold)},
	}, true
}

// striderInWarmBlock 报告炽足兽脚部方块或紧邻下方是否为岩浆（原版
// strider_warm_blocks 标签的默认内容）。站在岩浆表面时脚部方块是空气、
// 下方是岩浆，同样视为温暖。
func striderInWarmBlock(w *world.World, m *mob) bool {
	if w == nil || m == nil {
		return false
	}
	x := int(math.Floor(m.X))
	y := int(math.Floor(m.Y))
	z := int(math.Floor(m.Z))
	if state := w.BlockAtNoLoad(x, y, z); state != world.AirBlock && isLavaState(state) {
		return true
	}
	if y > world.WorldMinY {
		if state := w.BlockAtNoLoad(x, y-1, z); state != world.AirBlock && isLavaState(state) {
			return true
		}
	}
	return false
}

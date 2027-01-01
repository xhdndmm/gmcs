//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件是 F42 批次补充的红石细节：元件交互/切换音效、锁定中继器、
// 火把熔断历史清理、红石线强度夹紧、钟的邻居供电，以及活塞对更多
// 实体类型的推动。所有行为只依赖 redstone*.go / piston*.go 内已有的
// 状态与广播路径，避免改动其它子系统。

// playRedstoneSoundAt 在方块位置广播一个方块音效；音效缺失时静默返回。
func (s *Server) playRedstoneSoundAt(dim world.Dimension, pos [3]int, name string, volume, pitch float32) bool {
	if s == nil || !isFiniteFloat32(volume) || !isFiniteFloat32(pitch) {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return false
	}
	x := float64(pos[0]) + 0.5
	y := float64(pos[1]) + 0.5
	z := float64(pos[2]) + 0.5
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock, x, y, z, volume, pitch, 0), dim, x, z, nil)
	return true
}

// redstoneButtonSoundName 返回按钮按下/弹起对应的 BlockSetType 音效名。
// 1.21.11 为不同木质按钮使用各自的 click_on/click_off 事件。
func redstoneButtonSoundName(name string, pressed bool) string {
	group := "wooden_button"
	switch {
	case name == stoneButtonName || name == "minecraft:polished_blackstone_button":
		group = "stone_button"
	case strings.HasPrefix(name, "minecraft:cherry_"):
		group = "cherry_wood_button"
	case strings.HasPrefix(name, "minecraft:bamboo_"):
		group = "bamboo_wood_button"
	case strings.HasPrefix(name, "minecraft:crimson_"), strings.HasPrefix(name, "minecraft:warped_"):
		group = "nether_wood_button"
	}
	suffix := "click_off"
	if pressed {
		suffix = "click_on"
	}
	return "minecraft:block." + group + "." + suffix
}

// playRedstoneComponentSound 在 setRedstoneBlock 成功写回状态后播放元件
// 自身的交互/切换音效。只处理由方块状态差异能明确识别的音效，避免在
// tick 热路径产生无意义查询。
func (s *Server) playRedstoneComponentSound(dim world.Dimension, pos [3]int, oldState, newState uint16) {
	if s == nil || oldState == newState || oldState == world.AirBlock || newState == world.AirBlock {
		return
	}
	oldName, oldProps, oldOK := registry.StateProps(oldState)
	newName, newProps, newOK := registry.StateProps(newState)
	if !oldOK || !newOK {
		return
	}
	switch {
	case newName == leverName:
		if oldName != leverName || oldProps["powered"] == newProps["powered"] {
			return
		}
		pitch := float32(0.5)
		if newProps["powered"] == "true" {
			pitch = 0.6
		}
		s.playRedstoneSoundAt(dim, pos, "minecraft:block.lever.click", 0.3, pitch)
	case isButtonName(newName):
		if oldName != newName || oldProps["powered"] == newProps["powered"] {
			return
		}
		pressed := newProps["powered"] == "true"
		pitch := float32(0.5)
		if pressed {
			pitch = 0.6
		}
		s.playRedstoneSoundAt(dim, pos, redstoneButtonSoundName(newName, pressed), 0.3, pitch)
	case newName == comparatorName:
		if oldName == comparatorName && oldProps["mode"] != newProps["mode"] {
			s.playRedstoneSoundAt(dim, pos, "minecraft:block.comparator.click", 0.3, 0.5)
		}
	case newName == repeaterName:
		// 原版没有独立的 repeater.click 事件；右键改变延迟使用二极管
		// 共用的 comparator.click。
		if oldName == repeaterName && oldProps["delay"] != newProps["delay"] {
			s.playRedstoneSoundAt(dim, pos, "minecraft:block.comparator.click", 0.3, 0.5)
		}
	}
	if isCopperBulbState(newState) && isCopperBulbState(oldState) && oldProps["lit"] != newProps["lit"] {
		sound := "minecraft:block.copper_bulb.turn_off"
		if newProps["lit"] == "true" {
			sound = "minecraft:block.copper_bulb.turn_on"
		}
		s.playRedstoneSoundAt(dim, pos, sound, 1, 1)
	}
}

// playPistonSound 播放活塞伸展/收回音效。
func (s *Server) playPistonSound(dim world.Dimension, pos [3]int, extending bool) {
	name := "minecraft:block.piston.contract"
	pitch := float32(0.7)
	if extending {
		name = "minecraft:block.piston.extend"
		pitch = 0.6
	}
	s.playRedstoneSoundAt(dim, pos, name, 0.5, pitch)
}

// bellBlockStateCount 是 minecraft:bell 的连续状态数：
// attachment(4) × facing(4) × powered(2) = 32。
const bellBlockStateCount = 32

// bellStateRange 返回钟的连续状态区间。blocks.json 中 powered 是最内层
// 属性且枚举顺序为 true/false，默认状态（powered=false）位于区间起点 + 1；
// 布局不符时 fail-closed，不猜测其它顺序。
var bellStateRange = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	def, ok := registry.BlockStateIDs[bellBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.Name != bellBlockName ||
		int(r.End-r.Start)+1 != bellBlockStateCount ||
		def != r.Start+1 {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

// isBellState 报告状态是否属于 minecraft:bell。
func isBellState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	r, ok := bellStateRange()
	return ok && state >= r.Start && state <= r.End
}

// bellStatePoweredOf 返回钟状态的 powered 值（布局见 bellStateRange）。
func bellStatePoweredOf(state uint16) (bool, bool) {
	if state == world.AirBlock {
		return false, false
	}
	r, ok := bellStateRange()
	if !ok || state < r.Start || state > r.End {
		return false, false
	}
	return (state-r.Start)%2 == 0, true
}

// bellStateWithPowered 返回同 attachment/facing、只改 powered 的状态。
func bellStateWithPowered(state uint16, powered bool) (uint16, bool) {
	current, ok := bellStatePoweredOf(state)
	if !ok {
		return 0, false
	}
	if current == powered {
		return state, true
	}
	if powered {
		return state - 1, true
	}
	return state + 1, true
}

// refreshBell 处理钟的邻居供电：供电上升沿敲响并置 powered，断电后清除
// powered（BellBlock.neighborChanged）。钟不在 BlockPropertyStates 中，
// 因此直接按状态区间写回而不能复用 setRedstoneBlock。
func (s *Server) refreshBell(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	powered, ok := bellStatePoweredOf(state)
	if !ok {
		return
	}
	signal := s.bestNeighborSignal(w, pos) > 0
	if signal == powered {
		return
	}
	next, ok := bellStateWithPowered(state, signal)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	if signal {
		s.ringBellAt(dim, pos, next)
	}
	s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
}

// ringBellAt 广播钟的摆动方块事件与敲击音效（不含袭击者发光/村庄袭击，
// 那些由右键 tryUseBell 的玩家路径处理）。
func (s *Server) ringBellAt(dim world.Dimension, pos [3]int, state uint16) {
	if s == nil {
		return
	}
	x := float64(pos[0]) + 0.5
	z := float64(pos[2]) + 0.5
	if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.bell.use"); ok {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
			x, float64(pos[1])+0.5, z, 1, 1, 0), dim, x, z, nil)
	}
	s.broadcastToNearby(dim, protocol.EncodeBlockAction(pos[0], pos[1], pos[2], 1, 0, int32(state)), x, z, s.playerSnapshot())
}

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

const (
	r1807RSNone uint8 = iota
	r1807RSLever
	r1807RSButton
	r1807RSComparator
	r1807RSRepeater
	r1807RSCopperBulb
)

type r1807RedstoneSoundEntry struct {
	kind uint8
	val  uint8
}

type r1807RedstoneSoundTableData struct {
	states           []r1807RedstoneSoundEntry
	leverClickID     int32
	leverClickOK     bool
	compClickID      int32
	compClickOK      bool
	bulbOnID         int32
	bulbOnOK         bool
	bulbOffID        int32
	bulbOffOK        bool
	pistonExtendID   int32
	pistonExtendOK   bool
	pistonContractID int32
	pistonContractOK bool
	bellUseID        int32
	bellUseOK        bool
	btnOnID          [5]int32
	btnOnOK          [5]bool
	btnOffID         [5]int32
	btnOffOK         [5]bool
}

func r1807ButtonGroupIndex(name string) uint8 {
	switch {
	case name == stoneButtonName || name == "minecraft:polished_blackstone_button":
		return 1
	case strings.HasPrefix(name, "minecraft:cherry_"):
		return 2
	case strings.HasPrefix(name, "minecraft:bamboo_"):
		return 3
	case strings.HasPrefix(name, "minecraft:crimson_"), strings.HasPrefix(name, "minecraft:warped_"):
		return 4
	default:
		return 0
	}
}

var r1807RedstoneSoundTable = sync.OnceValue(func() *r1807RedstoneSoundTableData {
	d := &r1807RedstoneSoundTableData{}
	d.leverClickID, d.leverClickOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.lever.click")
	d.compClickID, d.compClickOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.comparator.click")
	d.bulbOnID, d.bulbOnOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.copper_bulb.turn_on")
	d.bulbOffID, d.bulbOffOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.copper_bulb.turn_off")
	d.pistonExtendID, d.pistonExtendOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.piston.extend")
	d.pistonContractID, d.pistonContractOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.piston.contract")
	d.bellUseID, d.bellUseOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:block.bell.use")

	groups := [5]string{
		"wooden_button", "stone_button", "cherry_wood_button", "bamboo_wood_button", "nether_wood_button",
	}
	for i, g := range groups {
		d.btnOnID[i], d.btnOnOK[i] = registry.StaticEntryID("minecraft:sound_event", "minecraft:block."+g+".click_on")
		d.btnOffID[i], d.btnOffOK[i] = registry.StaticEntryID("minecraft:sound_event", "minecraft:block."+g+".click_off")
	}

	maxState := uint16(0)
	for _, base := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End > maxState {
			maxState = r.End
		}
	}
	states := make([]r1807RedstoneSoundEntry, int(maxState)+1)
	for name, base := range registry.BlockStateIDs {
		r, ok := registry.BlockStateRangeOf(base)
		if !ok {
			continue
		}
		var kind uint8
		var btnGroup uint8
		switch {
		case name == leverName:
			kind = r1807RSLever
		case isButtonName(name):
			kind = r1807RSButton
			btnGroup = r1807ButtonGroupIndex(name)
		case name == comparatorName:
			kind = r1807RSComparator
		case name == repeaterName:
			kind = r1807RSRepeater
		case strings.Contains(name, "copper_bulb"):
			kind = r1807RSCopperBulb
		default:
			continue
		}
		for st := r.Start; st <= r.End; st++ {
			_, props, ok := registry.StateProps(st)
			if !ok {
				continue
			}
			var val uint8
			switch kind {
			case r1807RSLever:
				if props["powered"] == "true" {
					val = 1
				}
			case r1807RSButton:
				val = btnGroup << 1
				if props["powered"] == "true" {
					val |= 1
				}
			case r1807RSComparator:
				if props["mode"] == "subtract" {
					val = 1
				}
			case r1807RSRepeater:
				switch props["delay"] {
				case "1":
					val = 1
				case "2":
					val = 2
				case "3":
					val = 3
				case "4":
					val = 4
				}
			case r1807RSCopperBulb:
				if props["lit"] == "true" {
					val = 1
				}
			}
			states[st] = r1807RedstoneSoundEntry{kind: kind, val: val}
		}
	}
	d.states = states
	return d
})

func (s *Server) r1807PlayRedstoneSoundID(dim world.Dimension, pos [3]int, soundID int32, volume, pitch float32) bool {
	if s == nil || !isFiniteFloat32(volume) || !isFiniteFloat32(pitch) {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	x := float64(pos[0]) + 0.5
	y := float64(pos[1]) + 0.5
	z := float64(pos[2]) + 0.5
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock, x, y, z, volume, pitch, 0), dim, x, z, nil)
	return true
}

// playRedstoneComponentSound 在 setRedstoneBlock 成功写回状态后播放元件
// 自身的交互/切换音效。只处理由方块状态差异能明确识别的音效，避免在
// tick 热路径产生无意义查询。
func (s *Server) playRedstoneComponentSound(dim world.Dimension, pos [3]int, oldState, newState uint16) {
	if s == nil || oldState == newState || oldState == world.AirBlock || newState == world.AirBlock {
		return
	}
	t := r1807RedstoneSoundTable()
	if int(oldState) >= len(t.states) || int(newState) >= len(t.states) {
		return
	}
	oldE := t.states[oldState]
	newE := t.states[newState]
	if newE.kind == r1807RSNone || oldE.kind != newE.kind {
		return
	}
	switch newE.kind {
	case r1807RSLever:
		if oldE.val == newE.val || !t.leverClickOK {
			return
		}
		pitch := float32(0.5)
		if newE.val != 0 {
			pitch = 0.6
		}
		s.r1807PlayRedstoneSoundID(dim, pos, t.leverClickID, 0.3, pitch)
	case r1807RSButton:
		oldGroup, newGroup := oldE.val>>1, newE.val>>1
		oldPow, newPow := oldE.val&1, newE.val&1
		if oldGroup != newGroup || oldPow == newPow {
			return
		}
		if newPow != 0 {
			if t.btnOnOK[newGroup] {
				s.r1807PlayRedstoneSoundID(dim, pos, t.btnOnID[newGroup], 0.3, 0.6)
			}
		} else {
			if t.btnOffOK[newGroup] {
				s.r1807PlayRedstoneSoundID(dim, pos, t.btnOffID[newGroup], 0.3, 0.5)
			}
		}
	case r1807RSComparator:
		if oldE.val != newE.val && t.compClickOK {
			s.r1807PlayRedstoneSoundID(dim, pos, t.compClickID, 0.3, 0.5)
		}
	case r1807RSRepeater:
		if oldE.val != newE.val && t.compClickOK {
			s.r1807PlayRedstoneSoundID(dim, pos, t.compClickID, 0.3, 0.5)
		}
	case r1807RSCopperBulb:
		if oldE.val == newE.val {
			return
		}
		if newE.val != 0 {
			if t.bulbOnOK {
				s.r1807PlayRedstoneSoundID(dim, pos, t.bulbOnID, 1, 1)
			}
		} else {
			if t.bulbOffOK {
				s.r1807PlayRedstoneSoundID(dim, pos, t.bulbOffID, 1, 1)
			}
		}
	}
}

// playPistonSound 播放活塞伸展/收回音效。
func (s *Server) playPistonSound(dim world.Dimension, pos [3]int, extending bool) {
	t := r1807RedstoneSoundTable()
	if extending {
		if t.pistonExtendOK {
			s.r1807PlayRedstoneSoundID(dim, pos, t.pistonExtendID, 0.5, 0.6)
		}
		return
	}
	if t.pistonContractOK {
		s.r1807PlayRedstoneSoundID(dim, pos, t.pistonContractID, 0.5, 0.7)
	}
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
	if t := r1807RedstoneSoundTable(); t.bellUseOK {
		s.writeToNearbyPlayers(protocol.EncodeSoundEffect(t.bellUseID, protocol.SoundCategoryBlock,
			x, float64(pos[1])+0.5, z, 1, 1, 0), dim, x, z, nil)
	}
	s.broadcastToNearby(dim, protocol.EncodeBlockAction(pos[0], pos[1], pos[2], 1, 0, int32(state)), x, z, s.playerSnapshot())
}

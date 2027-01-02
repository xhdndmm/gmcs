//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"strings"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 方块放置形态：台阶、半砖、柱状方块（原木/玄武岩/锁链等）、朝向方块
// （箱子/熔炉/木桶/潜影盒等）、活板门、梯子与火把。
//
// 对照 1.21.11 服务端字节码：
//   - StairBlock.getStateForPlacement：facing = 玩家水平朝向，
//     half 由点击面/点击高度决定（state 表由生成器输出，shape=straight）；
//   - SlabBlock.getStateForPlacement：type 同上判定；点击单半砖时变为 double
//     （见 tryMergeSlab）；
//   - RotatedPillarBlock.getStateForPlacement：axis = 点击面的轴；
//   - HorizontalDirectionalBlock：facing = 水平朝向的反方向；
//   - 六向方块（木桶/潜影盒）：facing = 最近视线方向的反方向；
//   - TrapDoorBlock.getStateForPlacement：facing = 水平朝向的反方向，
//     half = 点击面为上时 bottom，否则 top；右键开合见 toggleTrapdoor；
//   - LadderBlock.getStateForPlacement：只能贴在水平面上，
//     facing = 点击面的反方向；
//   - WallOrFloorItem（火把）：点击顶面放地面火把、点击侧面放墙式火把
//     （facing = 点击面的反方向）、点击底面不能放置。
//
// 台阶邻居形状更新见 placement_extra.go（StairsBlock.getStairsShape）。
// 含水由 blocks.go 的通用放置逻辑通过 WaterloggedStateForPlacement 保留；
// 活板门放置时会在 blocks.go 中检查目标位置的红石信号并直接选择打开状态。

// torchWallVariants 是地面火把 → 墙式火把的映射。
var torchWallVariants = map[string]string{
	"minecraft:copper_torch":   copperWallTorchName,
	"minecraft:torch":          "minecraft:wall_torch",
	"minecraft:soul_torch":     "minecraft:soul_wall_torch",
	"minecraft:redstone_torch": "minecraft:redstone_wall_torch",
}

// faceNames 是协议方向索引对应的属性名（0=down … 5=east）。
var faceNames = [6]string{"down", "up", "north", "south", "west", "east"}

// placementHalfIndex 返回台阶/半砖的 half 索引（0=bottom、1=top），
// 与原版 `direction != DOWN && (direction == UP || clickY - posY <= 0.5)` 一致。
func placementHalfIndex(use protocol.UseItemOn) int {
	switch use.Direction {
	case 1: // 点击顶面
		return 0
	case 0: // 点击底面
		return 1
	}
	if use.CursorY > 0.5 {
		return 1
	}
	return 0
}

// horizontalFacingIndex 返回水平朝向在放置表里的索引（0=north…3=east）。
func horizontalFacingIndex(dir string) int {
	switch dir {
	case "north":
		return 0
	case "south":
		return 1
	case "west":
		return 2
	case "east":
		return 3
	}
	return 0
}

// horizontalFacings 是 facing 类属性的取值顺序（原版 Direction 枚举的水平四向）。
var horizontalFacings = [4]string{"north", "south", "west", "east"}

// torchWallVariant 是地面火把 → 墙式火把的零分配查询。
func torchWallVariant(name string) (string, bool) {
	switch name {
	case "minecraft:copper_torch":
		return copperWallTorchName, true
	case "minecraft:torch":
		return "minecraft:wall_torch", true
	case "minecraft:soul_torch":
		return "minecraft:soul_wall_torch", true
	case "minecraft:redstone_torch":
		return "minecraft:redstone_wall_torch", true
	}
	return "", false
}

// horizontalFacingOrdinal 校验并返回水平朝向的枚举序号（north=0、south=1、
// west=2、east=3）；其它取值返回 false。
func horizontalFacingOrdinal(dir string) (int, bool) {
	switch dir {
	case "north":
		return 0, true
	case "south":
		return 1, true
	case "west":
		return 2, true
	case "east":
		return 3, true
	}
	return 0, false
}

// directionIndex 返回六向朝向在放置表里的索引（0=down…5=east）。
func directionIndex(dir string) int {
	switch dir {
	case "down":
		return 0
	case "up":
		return 1
	case "north":
		return 2
	case "south":
		return 3
	case "west":
		return 4
	case "east":
		return 5
	}
	return 0
}

// axisIndexFromFace 返回点击面对应的轴索引（0=x、1=y、2=z）。
func axisIndexFromFace(direction int32) int {
	switch direction {
	case 0, 1:
		return 1 // y
	case 2, 3:
		return 2 // z
	default:
		return 0 // x
	}
}

// nearestLookingDirection 返回玩家视线最近的方向（原版
// getNearestLookingDirection：俯仰角超过 ±45° 时取上下）。
func nearestLookingDirection(yaw, pitch float32) string {
	look := yawToFacing(yaw)
	switch {
	case pitch < -45:
		look = "up"
	case pitch > 45:
		look = "down"
	}
	return look
}

type r2206PlacementKind uint8

const (
	r2206PlacePlain r2206PlacementKind = iota
	r2206PlaceFaceAttached
	r2206PlaceStairs
	r2206PlaceStandingSign
	r2206PlaceSlab
	r2206PlaceTrapdoor
	r2206PlaceFacing
	r2206PlaceAxis
)

var r2206PlacementKindMap = sync.OnceValue(func() map[string]r2206PlacementKind {
	m := make(map[string]r2206PlacementKind,
		len(registry.PlacementFaceAttached)+
			len(registry.PlacementStairs)+
			len(registry.PlacementStandingSigns)+
			len(registry.PlacementSlabs)+
			len(registry.PlacementTrapdoors)+
			len(registry.PlacementFacing)+
			len(registry.PlacementAxis))
	// Populate in reverse priority order so earlier checks in orientPlacement win.
	for name := range registry.PlacementAxis {
		m[name] = r2206PlaceAxis
	}
	for name := range registry.PlacementFacing {
		m[name] = r2206PlaceFacing
	}
	for name := range registry.PlacementTrapdoors {
		m[name] = r2206PlaceTrapdoor
	}
	for name := range registry.PlacementSlabs {
		m[name] = r2206PlaceSlab
	}
	for name := range registry.PlacementStandingSigns {
		m[name] = r2206PlaceStandingSign
	}
	for name := range registry.PlacementStairs {
		m[name] = r2206PlaceStairs
	}
	for name := range registry.PlacementFaceAttached {
		m[name] = r2206PlaceFaceAttached
	}
	return m
})

// orientPlacement 按原版放置规则返回放置状态与放置出的方块名。
// ok=false 表示该点击方式下不能放置（原版 getStateForPlacement 返回 null）。
func orientPlacement(name string, state uint16, yaw, pitch float32, use protocol.UseItemOn) (uint16, string, bool) {
	if use.Direction < 0 || int(use.Direction) >= len(faceNames) {
		return 0, "", false
	}
	// 头颅：贴墙时切换墙式变体并按点击面设置 facing，否则按玩家 yaw 设置 rotation。
	if isHeadBlockName(name) {
		return headPlacementState(name, yaw, use)
	}
	// 火把：按点击面选择地面/墙式变体。
	if wallName, ok := torchWallVariant(name); ok {
		switch {
		case use.Direction == 0: // 底面
			return 0, "", false
		case use.Direction == 1: // 顶面：地面火把（默认状态）
			return state, name, true
		}
		facing := oppositeDir(faceNames[use.Direction])
		if table, ok := registry.PlacementWallTorches[wallName]; ok {
			return table[horizontalFacingIndex(facing)], wallName, true
		}
		// 1.21.11 的铜火把不在生成的 PlacementWallTorches 表中（生成器只
		// 收录与原版放置表一起导出的变体），按状态区间单独构造。
		if wallName == copperWallTorchName {
			state, ok := copperWallTorchStateForFacing(facing)
			if !ok {
				return 0, "", false
			}
			return state, wallName, true
		}
		return 0, "", false
	}
	// 梯子：只能贴在水平点击面上。
	if name == "minecraft:ladder" {
		if use.Direction < 2 {
			return 0, "", false
		}
		table, ok := registry.PlacementLadders[name]
		if !ok {
			return 0, "", false
		}
		facing := oppositeDir(faceNames[use.Direction])
		return table[horizontalFacingIndex(facing)], name, true
	}
	switch r2206PlacementKindMap()[name] {
	case r2206PlaceFaceAttached:
		table := registry.PlacementFaceAttached[name]
		// 拉杆/按钮：按点击面决定附着面（原版 getNearestLookingDirection 的
		// 常见情形等价于“附着在被点击的表面上”）。
		face := 1 // wall
		facing := oppositeDir(faceNames[use.Direction])
		switch use.Direction {
		case 1: // 点击顶面：底部支撑（floor），朝向玩家水平朝向
			face = 0
			facing = yawToFacing(yaw)
		case 0: // 点击底面：顶部支撑（ceiling）
			face = 2
			facing = yawToFacing(yaw)
		}
		return table[face][horizontalFacingIndex(facing)], name, true
	case r2206PlaceStairs:
		table := registry.PlacementStairs[name]
		facing := horizontalFacingIndex(yawToFacing(yaw))
		return table[placementHalfIndex(use)][facing], name, true
	case r2206PlaceStandingSign:
		// 告示牌：贴墙时改用墙式变体（见 placement_extra.go）。
		return signPlacement(name, yaw, use)
	case r2206PlaceSlab:
		table := registry.PlacementSlabs[name]
		return table[placementHalfIndex(use)], name, true
	case r2206PlaceTrapdoor:
		table := registry.PlacementTrapdoors[name]
		half := 1
		if use.Direction == 1 {
			half = 0
		}
		facing := horizontalFacingIndex(oppositeDir(yawToFacing(yaw)))
		return table[half][facing], name, true
	case r2206PlaceFacing:
		table := registry.PlacementFacing[name]
		index := directionIndex(oppositeDir(nearestLookingDirection(yaw, pitch)))
		if table[index] == 0 {
			// 水平四向方块不能使用上下朝向：按水平朝向处理。
			index = directionIndex(oppositeDir(yawToFacing(yaw)))
		}
		return table[index], name, true
	case r2206PlaceAxis:
		table := registry.PlacementAxis[name]
		return table[axisIndexFromFace(use.Direction)], name, true
	default:
		return state, name, true
	}
}

type trapdoorLookupEntry struct {
	name    string
	half    uint8
	facing  uint8
	variant uint8 // 0=closed, 1=open, 2=powered
}

var trapdoorStateCache = sync.OnceValue(func() map[uint16]trapdoorLookupEntry {
	cache := make(map[uint16]trapdoorLookupEntry, len(registry.PlacementTrapdoors)*24)
	for name, table := range registry.PlacementTrapdoors {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[half][facing]] = trapdoorLookupEntry{name: name, half: uint8(half), facing: uint8(facing), variant: 0}
			}
		}
	}
	for name, table := range registry.PlacementTrapdoorsOpen {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[half][facing]] = trapdoorLookupEntry{name: name, half: uint8(half), facing: uint8(facing), variant: 1}
			}
		}
	}
	for name, table := range registry.PlacementTrapdoorsPowered {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				cache[table[half][facing]] = trapdoorLookupEntry{name: name, half: uint8(half), facing: uint8(facing), variant: 2}
			}
		}
	}
	return cache
})

type r1607TrapdoorEntry struct {
	name         string
	openState    uint16
	closedState  uint16
	poweredState uint16
	half         uint8
	facing       uint8
	variant      uint8 // 0=none, 1=closed, 2=open, 3=powered
	isIron       bool
}

var r1607TrapdoorTable = sync.OnceValue(func() []r1607TrapdoorEntry {
	var tmp [65536]r1607TrapdoorEntry
	maxID := 0
	for name, table := range registry.PlacementTrapdoors {
		openTbl, hasOpen := registry.PlacementTrapdoorsOpen[name]
		powTbl, hasPow := registry.PlacementTrapdoorsPowered[name]
		isIron := name == "minecraft:iron_trapdoor"
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				id := int(table[half][facing])
				if id == 0 {
					continue
				}
				entry := r1607TrapdoorEntry{
					name: name, half: uint8(half), facing: uint8(facing), variant: 1, isIron: isIron,
					closedState: table[half][facing],
				}
				if hasOpen {
					entry.openState = openTbl[half][facing]
				}
				if hasPow {
					entry.poweredState = powTbl[half][facing]
				}
				tmp[id] = entry
				if id > maxID {
					maxID = id
				}
			}
		}
	}
	for name, table := range registry.PlacementTrapdoorsOpen {
		closedTbl, hasClosed := registry.PlacementTrapdoors[name]
		powTbl, hasPow := registry.PlacementTrapdoorsPowered[name]
		isIron := name == "minecraft:iron_trapdoor"
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				id := int(table[half][facing])
				if id == 0 {
					continue
				}
				entry := r1607TrapdoorEntry{
					name: name, half: uint8(half), facing: uint8(facing), variant: 2, isIron: isIron,
					openState: table[half][facing],
				}
				if hasClosed {
					entry.closedState = closedTbl[half][facing]
				}
				if hasPow {
					entry.poweredState = powTbl[half][facing]
				}
				tmp[id] = entry
				if id > maxID {
					maxID = id
				}
			}
		}
	}
	for name, table := range registry.PlacementTrapdoorsPowered {
		isIron := name == "minecraft:iron_trapdoor"
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				id := int(table[half][facing])
				if id == 0 {
					continue
				}
				tmp[id] = r1607TrapdoorEntry{
					name: name, half: uint8(half), facing: uint8(facing), variant: 3, isIron: isIron,
					poweredState: table[half][facing],
				}
				if id > maxID {
					maxID = id
				}
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]r1607TrapdoorEntry, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

func r1607LookupTrapdoor(state uint16) (r1607TrapdoorEntry, bool) {
	tbl := r1607TrapdoorTable()
	if int(state) >= len(tbl) {
		return r1607TrapdoorEntry{}, false
	}
	e := tbl[state]
	return e, e.variant != 0
}

// poweredTrapdoorState 把关闭活板门状态映射为 open=true、powered=true 的
// 放置状态。原版 TrapDoorBlock.getStateForPlacement 在目标位置有红石信号
// 时直接使用该状态；half 与 facing 由普通放置规则决定。
func poweredTrapdoorState(name string, closed uint16) (uint16, bool) {
	if closed == world.AirBlock {
		return 0, false
	}
	entry, ok := r1607LookupTrapdoor(closed)
	if !ok || entry.name != name || entry.variant != 1 || entry.poweredState == 0 {
		return 0, false
	}
	return entry.poweredState, true
}

type r1607SlabDoubleEntry struct {
	name   string
	double uint16
}

var r1607SlabDoubleTable = sync.OnceValue(func() []r1607SlabDoubleEntry {
	var tmp [65536]r1607SlabDoubleEntry
	maxID := 0
	for name, table := range registry.PlacementSlabs {
		doubleState := table[2]
		for i := 0; i < 2; i++ {
			id := int(table[i])
			if id == 0 {
				continue
			}
			tmp[id] = r1607SlabDoubleEntry{name: name, double: doubleState}
			if id > maxID {
				maxID = id
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]r1607SlabDoubleEntry, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

// tryMergeSlab 处理“点击单半砖时叠成双半砖”（原版 SlabBlock.canBeReplaced：
// 单半砖可被替换，放置位置即被点击的半砖）。返回 true 表示已处理。
func (s *Server) tryMergeSlab(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16, itemName string) bool {
	if s == nil || player == nil || w == nil || player.isDead() {
		return false
	}
	mode := player.gameModeID()
	if mode == uint8(config.GameModeAdventure) || mode == uint8(config.GameModeSpectator) {
		return false
	}
	if s.spawnProtected(player, use.X, use.Z) || !s.insideBorder(float64(use.X)+0.5, float64(use.Z)+0.5) {
		return false
	}
	tbl := r1607SlabDoubleTable()
	if int(current) >= len(tbl) {
		return false
	}
	entry := tbl[current]
	if entry.double == 0 || entry.name != itemName {
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, entry.double) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(entry.double))
	s.updateRedstoneAround(dim, use.X, use.Y, use.Z)
	s.updateFluidsAround(dim, use.X, use.Y, use.Z)
	s.consumeHeldItem(player)
	return true
}

// toggleTrapdoor 处理右键开合活板门（原版 TrapDoorBlock.useWithoutItem：
// 切换 open，保留 facing/half/powered）。返回 true 表示已处理。
func (s *Server) toggleTrapdoor(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if current == world.AirBlock {
		return false
	}
	if s.spawnProtected(player, use.X, use.Z) {
		return false
	}
	entry, ok := r1607LookupTrapdoor(current)
	if !ok || entry.variant > 2 || entry.isIron {
		return false
	}
	var next uint16
	var opening bool
	if entry.variant == 1 {
		if entry.openState == 0 {
			return false
		}
		next, opening = entry.openState, true
	} else {
		if entry.closedState == 0 {
			return false
		}
		next, opening = entry.closedState, false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
	// 开合音效（原版 TrapDoorBlock.useWithoutItem 的 playSound）。
	s.playTrapdoorSound(player.dimensionID(), [3]int{use.X, use.Y, use.Z}, entry.name, opening)
	return true
}

// —— 门（占上下两格） ——
//
// 对照 1.21.11 DoorBlock.getStateForPlacement：facing = 玩家水平朝向，
// hinge 由 DoorBlock.getHinge 决定（邻居坚固面/相邻门 + 点击位置回退），
// open/powered = 位置（含上方一格）是否有红石信号。

type doorLookupEntry struct {
	name    string
	half    uint8
	facing  uint8
	hinge   uint8
	variant uint8 // 0=closed, 1=open, 2=powered
}

var doorStateCache = sync.OnceValue(func() map[uint16]doorLookupEntry {
	cache := make(map[uint16]doorLookupEntry, len(registry.PlacementDoors)*48)
	for name, table := range registry.PlacementDoors {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					cache[table[half][facing][hinge]] = doorLookupEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 0,
					}
				}
			}
		}
	}
	for name, table := range registry.PlacementDoorsOpen {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					cache[table[half][facing][hinge]] = doorLookupEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 1,
					}
				}
			}
		}
	}
	for name, table := range registry.PlacementDoorsPowered {
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					cache[table[half][facing][hinge]] = doorLookupEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge), variant: 2,
					}
				}
			}
		}
	}
	return cache
})

type r1607DoorEntry struct {
	name       string
	toggleNext uint16
	toggleSib  uint16
	half       uint8
	facing     uint8
	hinge      uint8
	variant    uint8 // 0=none, 1=closed, 2=open, 3=powered
	isIron     bool
}

var r1607DoorTable = sync.OnceValue(func() []r1607DoorEntry {
	var tmp [65536]r1607DoorEntry
	maxID := 0
	for name, table := range registry.PlacementDoors {
		openTbl, hasOpen := registry.PlacementDoorsOpen[name]
		isIron := isIronDoorName(name)
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					id := int(table[half][facing][hinge])
					if id == 0 {
						continue
					}
					entry := r1607DoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge),
						variant: 1, isIron: isIron,
					}
					if hasOpen {
						entry.toggleNext = openTbl[half][facing][hinge]
						entry.toggleSib = openTbl[1-half][facing][hinge]
					}
					tmp[id] = entry
					if id > maxID {
						maxID = id
					}
				}
			}
		}
	}
	for name, table := range registry.PlacementDoorsOpen {
		closedTbl, hasClosed := registry.PlacementDoors[name]
		isIron := isIronDoorName(name)
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					id := int(table[half][facing][hinge])
					if id == 0 {
						continue
					}
					entry := r1607DoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge),
						variant: 2, isIron: isIron,
					}
					if hasClosed {
						entry.toggleNext = closedTbl[half][facing][hinge]
						entry.toggleSib = closedTbl[1-half][facing][hinge]
					}
					tmp[id] = entry
					if id > maxID {
						maxID = id
					}
				}
			}
		}
	}
	for name, table := range registry.PlacementDoorsPowered {
		isIron := isIronDoorName(name)
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				for hinge := 0; hinge < 2; hinge++ {
					id := int(table[half][facing][hinge])
					if id == 0 {
						continue
					}
					tmp[id] = r1607DoorEntry{
						name: name, half: uint8(half), facing: uint8(facing), hinge: uint8(hinge),
						variant: 3, isIron: isIron,
					}
					if id > maxID {
						maxID = id
					}
				}
			}
		}
	}
	if maxID == 0 {
		return nil
	}
	out := make([]r1607DoorEntry, maxID+1)
	copy(out, tmp[:maxID+1])
	return out
})

func r1607LookupDoor(state uint16) (r1607DoorEntry, bool) {
	tbl := r1607DoorTable()
	if int(state) >= len(tbl) {
		return r1607DoorEntry{}, false
	}
	e := tbl[state]
	return e, e.variant != 0
}

func r1607OffsetDirNoMap(pos [3]int, dir string) [3]int {
	switch dir {
	case "north":
		return [3]int{pos[0], pos[1], pos[2] - 1}
	case "south":
		return [3]int{pos[0], pos[1], pos[2] + 1}
	case "west":
		return [3]int{pos[0] - 1, pos[1], pos[2]}
	case "east":
		return [3]int{pos[0] + 1, pos[1], pos[2]}
	case "up":
		return [3]int{pos[0], pos[1] + 1, pos[2]}
	case "down":
		return [3]int{pos[0], pos[1] - 1, pos[2]}
	default:
		return pos
	}
}

// doorLowerAt 报告该位置是否为门的下半格（原版 DoorBlock.getHinge 中的
// `state.getBlock() instanceof DoorBlock && HALF == LOWER`）。
func (s *Server) doorLowerAt(w *world.World, pos [3]int) bool {
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	if state == world.AirBlock {
		return false
	}
	entry, ok := r1607LookupDoor(state)
	return ok && entry.variant <= 2 && entry.half == 0
}

// doorHingeIndex 返回门的铰链索引（0=left、1=right），移植原版
// DoorBlock.getHinge(BlockPlaceContext)：
//
//  1. 以点击面为基准，逆时针侧（含上方一格）每个“面坚固”邻居计 −1，
//     顺时针侧（含上方一格）计 +1，得到 i；
//  2. 逆时针侧是门的下半格且顺时针侧不是，或 i > 0 → right；
//  3. 顺时针侧是门的下半格且逆时针侧不是，或 i < 0 → left；
//  4. 否则按点击位置相对门坐标的水平偏移回退（点击顶面/底面时恒为 left）。
func (s *Server) doorHingeIndex(w *world.World, use protocol.UseItemOn, x, y, z int) int {
	if s == nil || w == nil || use.Direction < 0 || int(use.Direction) >= len(faceNames) {
		return 0
	}
	return s.doorHingeForFacing(w, use, faceNames[use.Direction], x, y, z)
}

func (s *Server) doorHingeForFacing(w *world.World, use protocol.UseItemOn, face string, x, y, z int) int {
	ccw := counterClockwiseDir(face)
	cw := clockwiseDir(face)
	base := [3]int{x, y, z}
	above := [3]int{x, y + 1, z}
	ccwPos := r1607OffsetDirNoMap(base, ccw)
	ccwAbove := r1607OffsetDirNoMap(above, ccw)
	cwPos := r1607OffsetDirNoMap(base, cw)
	cwAbove := r1607OffsetDirNoMap(above, cw)

	i := 0
	if s.faceSturdy(w.BlockAtNoLoad(ccwPos[0], ccwPos[1], ccwPos[2]), face) {
		i--
	}
	if s.faceSturdy(w.BlockAtNoLoad(ccwAbove[0], ccwAbove[1], ccwAbove[2]), face) {
		i--
	}
	if s.faceSturdy(w.BlockAtNoLoad(cwPos[0], cwPos[1], cwPos[2]), face) {
		i++
	}
	if s.faceSturdy(w.BlockAtNoLoad(cwAbove[0], cwAbove[1], cwAbove[2]), face) {
		i++
	}
	ccwDoorLower := s.doorLowerAt(w, ccwPos)
	cwDoorLower := s.doorLowerAt(w, cwPos)
	if (ccwDoorLower && !cwDoorLower) || i > 0 {
		return 1 // right
	}
	if (cwDoorLower && !ccwDoorLower) || i < 0 {
		return 0 // left
	}
	return doorHingeFallback(use, face)
}

// doorHingeFallback 是原版 getHinge 尾部的点击位置回退：按点击面与点击位置
// 相对门坐标的水平偏移判定，点击顶面/底面（stepX=stepZ=0）时恒为 left。
func doorHingeFallback(use protocol.UseItemOn, face string) int {
	stepX, stepZ := 0, 0
	switch face {
	case "east":
		stepX = 1
	case "west":
		stepX = -1
	case "south":
		stepZ = 1
	case "north":
		stepZ = -1
	}
	dx := float64(use.CursorX)
	dz := float64(use.CursorZ)
	if (stepX < 0 && dz < 0.5) || (stepX > 0 && dz > 0.5) ||
		(stepZ < 0 && dx > 0.5) || (stepZ > 0 && dx < 0.5) {
		return 1 // right
	}
	return 0 // left
}

// doorHalfOf 返回门状态所处的半格（0=lower、1=upper）。
func doorHalfOf(name string, state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	entry, ok := r1607LookupDoor(state)
	if !ok || entry.name != name || entry.variant > 2 {
		return 0, false
	}
	return int(entry.half), true
}

// isIronDoorName 报告方块名是否为铁门（只能用红石开合）。
func isIronDoorName(name string) bool {
	return strings.Contains(name, "iron_door")
}

// placeDoor 放置门（上下两格）；返回 false 表示空间不足或无法放置。
func (s *Server) placeDoor(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, name string) bool {
	if s == nil || player == nil || w == nil || use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	mode := player.gameModeID()
	if player.isDead() || mode == uint8(config.GameModeAdventure) || mode == uint8(config.GameModeSpectator) {
		return false
	}
	table, ok := registry.PlacementDoors[name]
	if !ok {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if s.spawnProtected(player, x, z) || !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	if !replaceableForPlacement(w.BlockAtNoLoad(x, y, z)) || !replaceableForPlacement(w.BlockAtNoLoad(x, y+1, z)) {
		return false
	}
	_, _, _, yaw, _ := player.playerPosition()
	facing := yawToFacing(yaw)
	facingIndex := horizontalFacingIndex(facing)
	hingeFace := faceNames[use.Direction]
	if use.Direction < 2 {
		hingeFace = facing
	}
	hinge := s.doorHingeForFacing(w, use, hingeFace, x, y, z)
	lower := table[0][facingIndex][hinge]
	upper := table[1][facingIndex][hinge]
	// 原版 getStateForPlacement：位置本身或上方一格有邻居信号时，
	// 门以 open=true、powered=true 放置（铁门因此能直接被红石打开）。
	if s.bestNeighborSignal(w, [3]int{x, y, z}) > 0 ||
		s.bestNeighborSignal(w, [3]int{x, y + 1, z}) > 0 {
		if powered, ok := registry.PlacementDoorsPowered[name]; ok {
			lower = powered[0][facingIndex][hinge]
			upper = powered[1][facingIndex][hinge]
		}
	}
	prevLower := w.BlockAtNoLoad(x, y, z)
	if !w.SetBlockLoaded(x, y, z, lower) {
		return false
	}
	if !w.SetBlockLoaded(x, y+1, z, upper) {
		w.SetBlockLoaded(x, y, z, prevLower)
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(lower))
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(upper))
	s.updateRedstoneAround(dim, x, y, z)
	s.updateRedstoneAround(dim, x, y+1, z)
	s.updateFluidsAround(dim, x, y, z)
	s.updateFluidsAround(dim, x, y+1, z)
	s.consumeHeldItem(player)
	return true
}

// doorIsOpenState 报告门状态是否为打开状态。
func doorIsOpenState(name string, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	entry, ok := r1607LookupDoor(state)
	return ok && entry.name == name && entry.variant == 2
}

// setDoorOpen 直接设置门的开合状态（上下两格）。opening 为 true 时打开；
// 返回是否成功。供玩家右键与村民 AI 共用。
func (s *Server) setDoorOpen(w *world.World, dim world.Dimension, pos [3]int, current uint16, opening bool) bool {
	if current == world.AirBlock {
		return false
	}
	entry, ok := r1607LookupDoor(current)
	if !ok || entry.variant > 2 || entry.isIron {
		return false
	}
	if (entry.variant == 1) != opening {
		return false
	}
	if entry.toggleNext == 0 {
		return false
	}
	next, sibling := entry.toggleNext, entry.toggleSib
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	siblingY := pos[1] + 1
	if entry.half == 1 {
		siblingY = pos[1] - 1
	}
	if siblingState := w.BlockAtNoLoad(pos[0], siblingY, pos[2]); siblingState != world.AirBlock {
		if siblingEntry, exists := r1607LookupDoor(siblingState); exists && siblingEntry.name == entry.name {
			if w.SetBlockLoaded(pos[0], siblingY, pos[2], sibling) {
				s.broadcastBlockUpdate(dim, pos[0], siblingY, pos[2], int32(sibling))
			}
		}
	}
	return true
}

// mobOpensDoors 报告该生物是否会主动打开木门/木栅栏门。
// 原版依据：村民与流浪商人用 OpenDoorGoal，卫道士与猪灵用 DoorInteractGoal
// 且 Mob#canOpenDoors 为 true；其他生物（含僵尸，它靠 BreakDoorGoal 破门）
// 不会开门。
func mobOpensDoors(kind mobKind) bool {
	switch kind {
	case mobVillager, mobWanderingTrader, mobVindicator, mobPiglin:
		return true
	}
	return false
}

// toggleDoor 处理右键开合门（原版 DoorBlock.useWithoutItem：切换 open，
// 通过邻居更新把同样的 open 值同步到另一半；铁门只能由红石打开）。
func (s *Server) toggleDoor(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if current == world.AirBlock {
		return false
	}
	if s.spawnProtected(player, use.X, use.Z) {
		return false
	}
	entry, ok := r1607LookupDoor(current)
	if !ok || entry.variant > 2 || entry.isIron || entry.toggleNext == 0 {
		return false
	}
	next, sibling := entry.toggleNext, entry.toggleSib
	opening := entry.variant == 1
	dim := player.dimensionID()
	if w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	}
	// 另一半（半格索引相反的 y 方向）。
	siblingY := use.Y + 1
	if entry.half == 1 {
		siblingY = use.Y - 1
	}
	if siblingState := w.BlockAtNoLoad(use.X, siblingY, use.Z); siblingState != world.AirBlock {
		if siblingEntry, exists := r1607LookupDoor(siblingState); exists && siblingEntry.name == entry.name {
			if w.SetBlockLoaded(use.X, siblingY, use.Z, sibling) {
				s.broadcastBlockUpdate(dim, use.X, siblingY, use.Z, int32(sibling))
			}
		}
	}
	// 开合音效以门的下半格为中心（原版 DoorBlock.setOpen 用当前格，
	// 客户端表现为同一位置；gmcs 统一取下半格便于两半一致）。
	baseY := use.Y
	if entry.half == 1 {
		baseY = use.Y - 1
	}
	s.playDoorSound(dim, [3]int{use.X, baseY, use.Z}, entry.name, opening)
	return true
}

// removeDoorPair 在门的一格被移除后移除另一格（不掉落，掉落由被破坏格的
// 战利品表结算：只有下半格掉落门）。
func (s *Server) removeDoorPair(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if s == nil || w == nil || state == world.AirBlock {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	entry, ok := r1607LookupDoor(state)
	if !ok || entry.variant > 2 {
		return
	}
	siblingY := y + 1
	if entry.half == 1 {
		siblingY = y - 1
	}
	if _, ok := world.SectionIndex(siblingY); !ok {
		return
	}
	other := w.BlockAtNoLoad(x, siblingY, z)
	if other == world.AirBlock {
		return
	}
	otherEntry, ok := r1607LookupDoor(other)
	if !ok || otherEntry.variant > 2 || otherEntry.name != entry.name || otherEntry.half == entry.half {
		return
	}
	if w.SetBlockLoaded(x, siblingY, z, world.AirBlock) {
		s.broadcastBlockUpdate(dim, x, siblingY, z, int32(world.AirBlock))
	}
}

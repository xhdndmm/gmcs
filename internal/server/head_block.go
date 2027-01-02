//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type r1808HeadRange struct {
	start  uint16
	end    uint16
	isWall bool
	ok     bool
}

type r1808HeadTableData struct {
	ranges             []r1808HeadRange
	skullBlockEntityID cachedStaticID
}

var r1808HeadBlockTable = sync.OnceValue(func() r1808HeadTableData {
	ranges := make([]r1808HeadRange, 0, len(headStandingToWall)+len(headWallToStanding))
	for standing, wall := range headStandingToWall {
		if def, ok := registry.BlockStateIDs[standing]; ok {
			if r, ok := registry.BlockStateRangeOf(def); ok && r.End-r.Start == 31 {
				ranges = append(ranges, r1808HeadRange{start: r.Start, end: r.End, isWall: false, ok: true})
			}
		}
		if def, ok := registry.BlockStateIDs[wall]; ok {
			if r, ok := registry.BlockStateRangeOf(def); ok && r.End-r.Start == 7 {
				ranges = append(ranges, r1808HeadRange{start: r.Start, end: r.End, isWall: true, ok: true})
			}
		}
	}
	id, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:skull")
	return r1808HeadTableData{
		ranges:             ranges,
		skullBlockEntityID: cachedStaticID{id: id, ok: ok},
	}
})

func r1808LookupHeadState(state uint16) (r1808HeadRange, bool) {
	for _, r := range r1808HeadBlockTable().ranges {
		if state >= r.start && state <= r.end {
			return r, true
		}
	}
	return r1808HeadRange{}, false
}

// playerHeadBlockNames 返回玩家头方块名（地面/墙面）。
func isPlayerHeadBlockName(name string) bool {
	return name == "minecraft:player_head" || name == "minecraft:player_wall_head"
}

// headStandingToWall 是全部 1.21.11 头颅物品/立式方块到墙式方块的映射。
var headStandingToWall = map[string]string{
	"minecraft:skeleton_skull":        "minecraft:skeleton_wall_skull",
	"minecraft:wither_skeleton_skull": "minecraft:wither_skeleton_wall_skull",
	"minecraft:zombie_head":           "minecraft:zombie_wall_head",
	"minecraft:player_head":           "minecraft:player_wall_head",
	"minecraft:creeper_head":          "minecraft:creeper_wall_head",
	"minecraft:dragon_head":           "minecraft:dragon_wall_head",
	"minecraft:piglin_head":           "minecraft:piglin_wall_head",
}

var headWallToStanding = func() map[string]string {
	out := make(map[string]string, len(headStandingToWall))
	for standing, wall := range headStandingToWall {
		out[wall] = standing
	}
	return out
}()

// isHeadBlockName 报告是否为地面或墙面头颅方块。
func isHeadBlockName(name string) bool {
	if _, ok := headStandingToWall[name]; ok {
		return true
	}
	_, ok := headWallToStanding[name]
	return ok
}

// headBlockState 按原版 1.21.11 状态表构造头颅状态。
//
// 状态区间（32 个立式 / 8 个墙式）由 rotation/facing 与 powered 两个属性
// 组成；BooleanProperty 的取值顺序为 true,false，default 状态均为 powered=false。
// 立式：offset = rotation + (powered?0:16)；墙式：offset = facing*2 + (powered?0:1)。
func headBlockState(name string, rotation int, facing string, powered bool) (uint16, bool) {
	defaultState, ok := registry.BlockStateIDs[name]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok {
		return 0, false
	}
	if _, wall := headWallToStanding[name]; wall {
		if r.End-r.Start != 7 {
			return 0, false
		}
		facingIndex, ok := horizontalFacingOrdinal(facing)
		if !ok {
			return 0, false
		}
		offset := uint16(facingIndex * 2)
		if !powered {
			offset++
		}
		return r.Start + offset, true
	}
	if r.End-r.Start != 31 || rotation < 0 || rotation > 15 {
		return 0, false
	}
	offset := uint16(rotation)
	if !powered {
		offset += 16
	}
	return r.Start + offset, true
}

// headPlacementState 对应 SkullBlock/WallSkullBlock.getStateForPlacement：
// 点击水平面时改用墙式变体（facing=点击面），否则使用立式变体
// （rotation=floor((180+yaw)*16/360+0.5)&15）。
func headPlacementState(name string, yaw float32, use protocol.UseItemOn) (uint16, string, bool) {
	if wallName, ok := headWallToStanding[name]; ok {
		name = wallName
	}
	standing, ok := headStandingToWall[name]
	if !ok {
		return 0, "", false
	}
	if use.Direction < 0 || int(use.Direction) >= len(faceNames) {
		return 0, "", false
	}
	if use.Direction >= 2 {
		facing := faceNames[use.Direction]
		state, ok := headBlockState(standing, 0, facing, false)
		if !ok {
			return 0, "", false
		}
		return state, standing, true
	}
	if !isFiniteFloat32(yaw) {
		yaw = 0
	}
	rotation := int(math.Floor(float64((180.0+yaw)*16.0/360.0+0.5))) & 15
	state, ok := headBlockState(name, rotation, "north", false)
	if !ok {
		return 0, "", false
	}
	return state, name, true
}

// isHeadBlockState 报告方块状态是否为任意地面或墙面头颅（含玩家与非玩家头颅）。
func isHeadBlockState(state uint16) bool {
	_, ok := r1808LookupHeadState(state)
	return ok
}

// headStatePowered 返回 powered=true 的头颅状态。
func headStatePowered(state uint16) (uint16, bool) {
	return headStateWithPowered(state, true)
}

// headStateWithPowered 返回保持 rotation/facing 不变、仅将 powered 设为指定值的头颅状态。
func headStateWithPowered(state uint16, powered bool) (uint16, bool) {
	r, ok := r1808LookupHeadState(state)
	if !ok {
		return 0, false
	}
	if r.isWall {
		base := (state - r.start) &^ 1
		if !powered {
			base |= 1
		}
		return r.start + base, true
	}
	rot := (state - r.start) & 15
	if !powered {
		rot += 16
	}
	return r.start + rot, true
}

// headStateIsPowered 返回头颅状态当前的 powered 属性值。
func headStateIsPowered(state uint16) (bool, bool) {
	r, ok := r1808LookupHeadState(state)
	if !ok {
		return false, false
	}
	if r.isWall {
		return (state-r.start)%2 == 0, true
	}
	return (state - r.start) < 16, true
}

// wallHeadFacingOf 返回墙式头颅状态的 facing。
func wallHeadFacingOf(state uint16) (string, bool) {
	r, ok := r1808LookupHeadState(state)
	if !ok || !r.isWall {
		return "", false
	}
	index := int((state - r.start) / 2)
	if index < 0 || index >= len(horizontalFacings) {
		return "", false
	}
	return horizontalFacings[index], true
}

const (
	maxHeadProfileNameLen          = 16
	maxHeadProfileProperties       = 16
	maxHeadProfilePropertyNameLen  = 64
	maxHeadProfilePropertyValueLen = 4096
	maxHeadProfilePropertySigLen   = 2048
)

// worldProfileFromStack 把物品 minecraft:profile 组件转换为方块实体资料。
func worldProfileFromStack(stack item.Stack) (name string, uuid [16]byte, properties []world.BlockEntityProfileProperty, ok bool) {
	profile, present, valid := stack.PlayerProfile()
	if !present || !valid || (profile.Name == "" && profile.UUID == ([16]byte{}) && len(profile.Properties) == 0) {
		return "", uuid, nil, false
	}
	if len(profile.Name) > maxHeadProfileNameLen || len(profile.Properties) > maxHeadProfileProperties {
		return "", uuid, nil, false
	}
	if len(profile.Properties) > 0 {
		for _, property := range profile.Properties {
			if len(property.Name) > maxHeadProfilePropertyNameLen ||
				len(property.Value) > maxHeadProfilePropertyValueLen ||
				len(property.Signature) > maxHeadProfilePropertySigLen {
				return "", uuid, nil, false
			}
		}
		properties = make([]world.BlockEntityProfileProperty, len(profile.Properties))
		for i, property := range profile.Properties {
			properties[i] = world.BlockEntityProfileProperty{
				Name: property.Name, Value: property.Value, Signature: property.Signature,
			}
		}
	}
	return profile.Name, profile.UUID, properties, true
}

// attachBlockEntityPlayerProfile 给玩家头掉落物附加方块实体保存的 profile。
func attachBlockEntityPlayerProfile(stack item.Stack, entity world.BlockEntity) item.Stack {
	if entity.ProfileName == "" && entity.ProfileUUID == ([16]byte{}) && len(entity.ProfileProperties) == 0 {
		return stack
	}
	if len(entity.ProfileName) > maxHeadProfileNameLen || len(entity.ProfileProperties) > maxHeadProfileProperties {
		return stack
	}
	var properties []item.ProfileProperty
	if len(entity.ProfileProperties) > 0 {
		for _, property := range entity.ProfileProperties {
			if len(property.Name) > maxHeadProfilePropertyNameLen ||
				len(property.Value) > maxHeadProfilePropertyValueLen ||
				len(property.Signature) > maxHeadProfilePropertySigLen {
				return stack
			}
		}
		properties = make([]item.ProfileProperty, len(entity.ProfileProperties))
		for i, property := range entity.ProfileProperties {
			properties[i] = item.ProfileProperty{
				Name: property.Name, Value: property.Value, Signature: property.Signature,
			}
		}
	}
	return stack.WithPlayerProfile(item.PlayerProfile{
		Name: entity.ProfileName, UUID: entity.ProfileUUID, Properties: properties,
	})
}

// placePlayerHeadBlockEntity 在玩家头方块放置后写入 profile 方块实体。
func (s *Server) placePlayerHeadBlockEntity(w *world.World, x, y, z int, stack item.Stack) {
	if s == nil || w == nil {
		return
	}
	if _, valid := world.SectionIndex(y); !valid {
		return
	}
	name, uuid, properties, ok := worldProfileFromStack(stack)
	if !ok {
		return
	}
	typeID := r1808HeadBlockTable().skullBlockEntityID
	if !typeID.ok {
		return
	}
	_ = w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: typeID.id, ProfileName: name, ProfileUUID: uuid, ProfileProperties: properties,
	})
}

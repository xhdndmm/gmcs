//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// playerHeadBlockNames 返回玩家头方块名（地面/墙面）。
func isPlayerHeadBlockName(name string) bool {
	return name == "minecraft:player_head" || name == "minecraft:player_wall_head"
}

// worldProfileFromStack 把物品 minecraft:profile 组件转换为方块实体资料。
func worldProfileFromStack(stack item.Stack) (name string, uuid [16]byte, properties []world.BlockEntityProfileProperty, ok bool) {
	profile, present, valid := stack.PlayerProfile()
	if !present || !valid || (profile.Name == "" && profile.UUID == ([16]byte{}) && len(profile.Properties) == 0) {
		return "", uuid, nil, false
	}
	properties = make([]world.BlockEntityProfileProperty, 0, len(profile.Properties))
	for _, property := range profile.Properties {
		properties = append(properties, world.BlockEntityProfileProperty{
			Name: property.Name, Value: property.Value, Signature: property.Signature,
		})
	}
	return profile.Name, profile.UUID, properties, true
}

// attachBlockEntityPlayerProfile 给玩家头掉落物附加方块实体保存的 profile。
func attachBlockEntityPlayerProfile(stack item.Stack, entity world.BlockEntity) item.Stack {
	if entity.ProfileName == "" && entity.ProfileUUID == ([16]byte{}) && len(entity.ProfileProperties) == 0 {
		return stack
	}
	properties := make([]item.ProfileProperty, 0, len(entity.ProfileProperties))
	for _, property := range entity.ProfileProperties {
		properties = append(properties, item.ProfileProperty{
			Name: property.Name, Value: property.Value, Signature: property.Signature,
		})
	}
	return stack.WithPlayerProfile(item.PlayerProfile{
		Name: entity.ProfileName, UUID: entity.ProfileUUID, Properties: properties,
	})
}

// placePlayerHeadBlockEntity 在玩家头方块放置后写入 profile 方块实体。
func (s *Server) placePlayerHeadBlockEntity(w *world.World, x, y, z int, stack item.Stack) {
	name, uuid, properties, ok := worldProfileFromStack(stack)
	if !ok {
		return
	}
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:skull")
	if !ok {
		return
	}
	_ = w.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: typeID, ProfileName: name, ProfileUUID: uuid, ProfileProperties: properties,
	})
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// setCommandExtraEntityField 处理 /data merge|modify|remove entity 中
// 与实体类型相关的更多原版 NBT 字段（Motion/Age/PickupDelay/fuse/
// Fire/PortalCooldown/TicksFrozen，以及物品实体与物品展示框的 Item、
// 展示框的 Rotation）。返回值 handled=false 表示交给通用字段路径处理。
// 与原版一致，这些字段只接受 set；未知/不适用字段明确报错而不是静默忽略。
func (s *Server) setCommandExtraEntityField(entity commandEntity, key, value, action string) (bool, error) {
	switch key {
	case "fire", "fireticks":
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 Fire 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("Fire 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < -1 || parsed > 32767 {
			return true, fmt.Errorf("Fire 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		m.FireTicks = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "portalcooldown":
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 PortalCooldown 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("PortalCooldown 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return true, fmt.Errorf("PortalCooldown 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		m.PortalCooldown = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "ticksfrozen":
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 TicksFrozen 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("TicksFrozen 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > mobFreezeTicksRequired {
			return true, fmt.Errorf("TicksFrozen 无效：%s", value)
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		m.TicksFrozen = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "motion":
		values, err := parseCommandFloatList(value, 3)
		if err != nil {
			return true, fmt.Errorf("Motion 无效：%w", err)
		}
		if action != "set" {
			return true, fmt.Errorf("Motion 只支持 set 操作")
		}
		s.entityMu.Lock()
		switch entity.kind {
		case commandEntityItem:
			e := s.items[entity.id]
			if e == nil || e != entity.item {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = values[0], values[1], values[2]
		case commandEntityArrow:
			e := s.arrows[entity.id]
			if e == nil || e != entity.arrow {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = values[0], values[1], values[2]
		case commandEntityXPOrb:
			e := s.xpOrbs[entity.id]
			if e == nil || e != entity.xpOrb {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = values[0], values[1], values[2]
		case commandEntityTNT:
			e := s.tnts[entity.id]
			if e == nil || e != entity.tnt {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = values[0], values[1], values[2]
		case commandEntityVehicle:
			e := s.vehicles[entity.id]
			if e == nil || e != entity.vehicle {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = values[0], values[1], values[2]
		default:
			s.entityMu.Unlock()
			return true, fmt.Errorf("该实体没有 Motion 字段")
		}
		s.entityMu.Unlock()
		return true, nil
	case "age":
		if action != "set" {
			return true, fmt.Errorf("Age 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > 32767 {
			return true, fmt.Errorf("Age 无效：%s", value)
		}
		s.entityMu.Lock()
		switch entity.kind {
		case commandEntityItem:
			e := s.items[entity.id]
			if e == nil || e != entity.item {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.AgeTicks = int(parsed)
		case commandEntityArrow:
			e := s.arrows[entity.id]
			if e == nil || e != entity.arrow {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.AgeTicks = int(parsed)
		case commandEntityXPOrb:
			e := s.xpOrbs[entity.id]
			if e == nil || e != entity.xpOrb {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.AgeTicks = int(parsed)
		default:
			s.entityMu.Unlock()
			return true, fmt.Errorf("该实体没有 Age 字段")
		}
		s.entityMu.Unlock()
		return true, nil
	case "pickupdelay":
		if entity.kind != commandEntityItem || entity.item == nil {
			return true, fmt.Errorf("该实体没有 PickupDelay 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("PickupDelay 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > 32767 {
			return true, fmt.Errorf("PickupDelay 无效：%s", value)
		}
		s.entityMu.Lock()
		e := s.items[entity.id]
		if e == nil || e != entity.item {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		e.PickupDelayTicks = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "fuse":
		if entity.kind != commandEntityTNT || entity.tnt == nil {
			return true, fmt.Errorf("该实体没有 fuse 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("fuse 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > 32767 {
			return true, fmt.Errorf("fuse 无效：%s", value)
		}
		s.entityMu.Lock()
		e := s.tnts[entity.id]
		if e == nil || e != entity.tnt {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		e.Fuse = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "rotation":
		if entity.kind != commandEntityFrame || entity.frame == nil {
			return false, nil
		}
		if action != "set" {
			return true, fmt.Errorf("Rotation 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > 7 {
			return true, fmt.Errorf("Rotation 无效（有效范围 0–7）：%s", value)
		}
		s.entityMu.Lock()
		frame := s.frames[entity.id]
		if frame == nil || frame != entity.frame {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		frame.Rotation = int(parsed)
		packet := protocol.EncodeEntityMetadataVarInt(frame.ID,
			protocol.EntityMetadataItemFrameRotationIndex, parsed)
		dim, x, z := frame.Dim, frame.X, frame.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return true, nil
	case "item":
		if entity.kind != commandEntityItem && entity.kind != commandEntityFrame {
			return false, nil // 显示实体等其它类型由各自字段处理器处理
		}
		return s.setCommandExtraEntityItem(entity, value, action)
	}
	return false, nil
}

// setCommandExtraEntityItem 处理物品实体与物品展示框的 Item 字段。
func (s *Server) setCommandExtraEntityItem(entity commandEntity, value, action string) (bool, error) {
	if action != "set" {
		return true, fmt.Errorf("Item 只支持 set 操作")
	}
	switch entity.kind {
	case commandEntityItem:
		stack, err := parseMobEquipmentStack(value)
		if err != nil {
			return true, fmt.Errorf("Item 无效：%w", err)
		}
		if stack.IsEmpty() {
			return true, fmt.Errorf("物品实体的 Item 不能为空")
		}
		s.entityMu.Lock()
		e := s.items[entity.id]
		if e == nil || e != entity.item {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		e.Stack = stack
		packet := protocol.EncodeEntityMetadataItem(e.ID, stack.AppendSlot(nil))
		dim, x, z := e.Dim, e.X, e.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return true, nil
	case commandEntityFrame:
		stack, err := parseMobEquipmentStack(value)
		if err != nil {
			return true, fmt.Errorf("Item 无效：%w", err)
		}
		s.entityMu.Lock()
		frame := s.frames[entity.id]
		if frame == nil || frame != entity.frame {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		if stack.IsEmpty() {
			frame.ItemID = 0
		} else {
			frame.ItemID = stack.ItemID
		}
		itemStack := item.Stack{ItemID: frame.ItemID, Count: 1}
		if frame.ItemID == 0 {
			itemStack = item.Empty()
		}
		packet := protocol.EncodeEntityMetadataItemAt(frame.ID,
			protocol.EntityMetadataItemFrameItemIndex, itemStack.AppendSlot(nil))
		dim, x, z := frame.Dim, frame.X, frame.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return true, nil
	default:
		return true, fmt.Errorf("该实体没有 Item 字段")
	}
}

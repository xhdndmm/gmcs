//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

const (
	maxCommandPassengerDepth     = 8
	maxCommandPassengersPerLevel = 16
	maxCommandPassengersTotal    = 64
)

// validateCommandPassengersList 递归校验 Passengers 列表的嵌套深度、
// 单层元素上限与整棵乘客树的总实体数上限。
func validateCommandPassengersList(raw string, depth int, remaining *int) error {
	if depth >= maxCommandPassengerDepth {
		return fmt.Errorf("Passengers 嵌套过深")
	}
	raw = strings.TrimSpace(raw)
	if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return fmt.Errorf("Passengers 必须是列表")
	}
	body := strings.TrimSpace(raw[1 : len(raw)-1])
	if body == "" {
		return nil
	}
	parts := splitTopLevel(body, ',')
	if len(parts) > maxCommandPassengersPerLevel {
		return fmt.Errorf("Passengers 单层数量过多：%d（上限 %d）", len(parts), maxCommandPassengersPerLevel)
	}
	for _, part := range parts {
		if *remaining <= 0 {
			return fmt.Errorf("Passengers 总实体数超过上限（%d）", maxCommandPassengersTotal)
		}
		*remaining--
		compound := strings.TrimSpace(part)
		if len(compound) < 2 || compound[0] != '{' || compound[len(compound)-1] != '}' {
			return fmt.Errorf("Passengers 元素必须是复合值")
		}
		fields, err := parseSimpleSNBT(compound)
		if err != nil {
			return fmt.Errorf("Passengers 解析失败：%w", err)
		}
		if nested := snbtFieldValue(fields, "Passengers"); nested != "" {
			if err := validateCommandPassengersList(nested, depth+1, remaining); err != nil {
				return err
			}
		}
	}
	return nil
}

// setCommandExtraEntityField 处理 /data merge|modify|remove entity 中
// 与实体类型相关的更多原版 NBT 字段（Motion/Age/PickupDelay/fuse/
// Fire/PortalCooldown/TicksFrozen，以及物品实体与物品展示框的 Item、
// 展示框的 Rotation）。返回值 handled=false 表示交给通用字段路径处理。
// 与原版一致，这些字段只接受 set；未知/不适用字段明确报错而不是静默忽略。
func (s *Server) setCommandExtraEntityField(entity commandEntity, key, value, action string) (bool, error) {
	switch key {
	case "fire", "fireticks":
		if action != "set" {
			return true, fmt.Errorf("Fire 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < -1 || parsed > 32767 {
			return true, fmt.Errorf("Fire 无效：%s", value)
		}
		if entity.kind == commandEntityPlayer && entity.player != nil {
			entity.player.fireTicks.Store(parsed)
			return true, nil
		}
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 Fire 字段")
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
	case "air":
		if action != "set" {
			return true, fmt.Errorf("Air 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < -32768 || parsed > 32767 {
			return true, fmt.Errorf("Air 无效：%s", value)
		}
		if entity.kind == commandEntityPlayer && entity.player != nil {
			entity.player.air.Store(parsed)
			return true, nil
		}
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 Air 字段")
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		m.AirTicks = int(parsed)
		s.entityMu.Unlock()
		return true, nil
	case "portalcooldown":
		if action != "set" {
			return true, fmt.Errorf("PortalCooldown 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 {
			return true, fmt.Errorf("PortalCooldown 无效：%s", value)
		}
		if entity.kind == commandEntityPlayer && entity.player != nil {
			entity.player.portalCooldown.Store(parsed)
			return true, nil
		}
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 PortalCooldown 字段")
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
		if action != "set" {
			return true, fmt.Errorf("TicksFrozen 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < 0 || parsed > mobFreezeTicksRequired {
			return true, fmt.Errorf("TicksFrozen 无效：%s", value)
		}
		if entity.kind == commandEntityPlayer && entity.player != nil {
			entity.player.ticksFrozen.Store(parsed)
			return true, nil
		}
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 TicksFrozen 字段")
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
		vx, vy, vz := storedVelocity(values[0]), storedVelocity(values[1]), storedVelocity(values[2])
		s.entityMu.Lock()
		switch entity.kind {
		case commandEntityMob:
			m := s.mobs[entity.id]
			if m == nil || m != entity.mob {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			m.MotionX, m.MotionY, m.MotionZ = vx, vy, vz
		case commandEntityItem:
			e := s.items[entity.id]
			if e == nil || e != entity.item {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = vx, vy, vz
		case commandEntityArrow:
			e := s.arrows[entity.id]
			if e == nil || e != entity.arrow {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = vx, vy, vz
		case commandEntityXPOrb:
			e := s.xpOrbs[entity.id]
			if e == nil || e != entity.xpOrb {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = vx, vy, vz
		case commandEntityTNT:
			e := s.tnts[entity.id]
			if e == nil || e != entity.tnt {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = vx, vy, vz
		case commandEntityVehicle:
			e := s.vehicles[entity.id]
			if e == nil || e != entity.vehicle {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			e.VelX, e.VelY, e.VelZ = vx, vy, vz
		default:
			s.entityMu.Unlock()
			return true, fmt.Errorf("该实体没有 Motion 字段")
		}
		s.entityMu.Unlock()
		return true, nil
	case "uuid":
		if action != "set" {
			return true, fmt.Errorf("UUID 只支持 set 操作")
		}
		uuid, err := parseSNBTUUID(value)
		if err != nil {
			return true, fmt.Errorf("UUID 无效：%w", err)
		}
		s.entityMu.Lock()
		switch entity.kind {
		case commandEntityMob:
			m := s.mobs[entity.id]
			if m == nil || m != entity.mob {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			old := m.UUID
			m.UUID = uuid
			// Tags 在 NBT 中可能先于/后于 UUID 处理；迁移旧 UUID 下的标签，
			// 保证最终实体仍持有同一组 Tags。
			if old != uuid {
				if tags := s.entityTagsOf(old); len(tags) > 0 {
					s.setEntityTags(old, nil)
					s.setEntityTags(uuid, tags)
				}
			}
		case commandEntityDisplay:
			d := s.displays[entity.id]
			if d == nil || d != entity.display {
				s.entityMu.Unlock()
				return true, fmt.Errorf("实体已不存在")
			}
			d.UUID = uuid
		default:
			s.entityMu.Unlock()
			return true, fmt.Errorf("该实体没有 UUID 字段")
		}
		s.entityMu.Unlock()
		return true, nil
	case "passengers":
		if action != "set" {
			return true, fmt.Errorf("Passengers 只支持 set 操作")
		}
		switch entity.kind {
		case commandEntityMob:
			if entity.mob == nil {
				return true, fmt.Errorf("该实体没有 Passengers 字段")
			}
		case commandEntityFrame, commandEntityPainting, commandEntityCrystal, commandEntityDisplay:
		default:
			return true, fmt.Errorf("该实体没有 Passengers 字段")
		}
		if entity.nbtDepth >= maxCommandPassengerDepth {
			return true, fmt.Errorf("Passengers 嵌套过深")
		}
		raw := strings.TrimSpace(value)
		if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
			return true, fmt.Errorf("Passengers 必须是列表")
		}
		body := strings.TrimSpace(raw[1 : len(raw)-1])
		if body == "" {
			return true, nil
		}
		remaining := maxCommandPassengersTotal
		if err := validateCommandPassengersList(raw, entity.nbtDepth, &remaining); err != nil {
			return true, err
		}
		parts := splitTopLevel(body, ',')
		var spawned []*mob
		cleanupSpawned := func() {
			for _, child := range spawned {
				s.removeSummonedMob(child)
			}
			spawned = nil
		}
		for _, part := range parts {
			compound := strings.TrimSpace(part)
			if len(compound) < 2 || compound[0] != '{' || compound[len(compound)-1] != '}' {
				cleanupSpawned()
				return true, fmt.Errorf("Passengers 元素必须是复合值")
			}
			fields, err := parseSimpleSNBT(compound)
			if err != nil {
				cleanupSpawned()
				return true, fmt.Errorf("Passengers 解析失败：%w", err)
			}
			typeName := qualifyEntityName(strings.Trim(strings.TrimSpace(snbtFieldValue(fields, "id")), `"'`))
			var kind mobKind
			found := false
			for i := mobKind(0); i < mobKindCount; i++ {
				if mobKinds[i].name == typeName {
					kind, found = i, true
					break
				}
			}
			if !found {
				cleanupSpawned()
				return true, fmt.Errorf("Passengers 不支持的实体类型：%s", typeName)
			}
			child := s.addMob(entity.dim, kind, entity.x, entity.y, entity.z)
			if child == nil {
				cleanupSpawned()
				return true, fmt.Errorf("Passengers 生成实体失败：%s", typeName)
			}
			if err := s.applySummonNBTDepth(commandEntity{
				kind: commandEntityMob, id: child.ID, uuid: child.UUID,
				name: typeName, typeName: typeName,
				dim: child.Dim, x: child.X, y: child.Y, z: child.Z, mob: child,
				nbtDepth: entity.nbtDepth + 1,
			}, compound, entity.nbtDepth+1); err != nil {
				s.removeSummonedMob(child)
				cleanupSpawned()
				return true, err
			}
			spawned = append(spawned, child)
		}
		s.entityMu.Lock()
		var parentID int32
		var dim world.Dimension
		var px, pz float64
		ids := make([]int32, 0, len(spawned))
		switch entity.kind {
		case commandEntityMob:
			parent := s.mobs[entity.id]
			if parent == nil || parent != entity.mob {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("实体已不存在")
			}
			if len(parent.MobPassengers)+len(spawned) > maxCommandPassengersTotal {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("Passengers 总实体数超过上限（%d）", maxCommandPassengersTotal)
			}
			for _, child := range spawned {
				child.PassengerParentID = parent.ID
			}
			parent.MobPassengers = append(parent.MobPassengers, spawned...)
			ids = append(ids, mobPassengerIDs(parent)...)
			parentID, dim, px, pz = parent.ID, parent.Dim, parent.X, parent.Z
		case commandEntityFrame:
			f := s.frames[entity.id]
			if f == nil || f != entity.frame {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("实体已不存在")
			}
			parentID, dim, px, pz = f.ID, f.Dim, f.X, f.Z
		case commandEntityPainting:
			p := s.paintings[entity.id]
			if p == nil || p != entity.painting {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("实体已不存在")
			}
			px, _, pz = paintingCenter(p)
			parentID, dim = p.ID, p.Dim
		case commandEntityCrystal:
			found := false
			for _, crystal := range s.dragonCrystals {
				if crystal != nil && crystal.ID == entity.id && crystal == entity.crystal {
					parentID, dim, px, pz = crystal.ID, crystal.Dim, crystal.X, crystal.Z
					found = true
					break
				}
			}
			if !found {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("实体已不存在")
			}
		case commandEntityDisplay:
			d := s.displays[entity.id]
			if d == nil || d != entity.display {
				s.entityMu.Unlock()
				cleanupSpawned()
				return true, fmt.Errorf("实体已不存在")
			}
			parentID, dim, px, pz = d.ID, d.Dim, d.X, d.Z
		}
		if s.entityPassengers == nil {
			s.entityPassengers = make(map[int32][]*mob)
		}
		if entity.kind != commandEntityMob && len(s.entityPassengers[parentID])+len(spawned) > maxCommandPassengersTotal {
			s.entityMu.Unlock()
			cleanupSpawned()
			return true, fmt.Errorf("Passengers 总实体数超过上限（%d）", maxCommandPassengersTotal)
		}
		for _, child := range spawned {
			child.PassengerParentID = parentID
		}
		if entity.kind != commandEntityMob {
			s.entityPassengers[parentID] = append(s.entityPassengers[parentID], spawned...)
			ids = ids[:0]
			for _, child := range s.entityPassengers[parentID] {
				if child != nil {
					ids = append(ids, child.ID)
				}
			}
		}
		packet := protocol.EncodeSetPassengers(parentID, ids)
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, px, pz, s.playerSnapshot())
		return true, nil
	case "armoritems", "handitems":
		if action != "set" && action != "merge" {
			return true, fmt.Errorf("%s 只支持 set/merge 操作", key)
		}
		if entity.kind != commandEntityMob || entity.mob == nil {
			return true, fmt.Errorf("该实体没有 %s 字段", key)
		}
		raw := strings.TrimSpace(value)
		if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
			return true, fmt.Errorf("%s 必须是列表", key)
		}
		body := strings.TrimSpace(raw[1 : len(raw)-1])
		var parts []string
		if body != "" {
			parts = splitTopLevel(body, ',')
		}
		var slotBuf [4]int
		var slots []int
		if key == "armoritems" {
			slotBuf = [4]int{2, 3, 4, 5} // feet, legs, chest, head
			slots = slotBuf[:4]
		} else {
			slotBuf[0], slotBuf[1] = 0, 1 // mainhand, offhand
			slots = slotBuf[:2]
		}
		if len(parts) > len(slots) {
			return true, fmt.Errorf("%s 元素过多：%d", key, len(parts))
		}
		var updates [4]item.Stack
		var hasUpdate [4]bool
		for i := 0; i < len(slots); i++ {
			if i >= len(parts) {
				if action == "set" {
					updates[i] = item.Empty()
					hasUpdate[i] = true
				}
				continue
			}
			stack, err := parseMobEquipmentStack(strings.TrimSpace(parts[i]))
			if err != nil {
				return true, err
			}
			updates[i] = stack
			hasUpdate[i] = true
		}
		s.entityMu.Lock()
		m := s.mobs[entity.id]
		if m == nil || m != entity.mob {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		if action == "set" {
			for slot := range m.Equipment {
				m.Equipment[slot] = item.Empty()
			}
		}
		for i, slot := range slots {
			if hasUpdate[i] {
				m.Equipment[slot] = updates[i]
			}
		}
		packet := mobEquipmentSyncPacket(m)
		dim, x, z := m.Dim, m.X, m.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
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
	case "value":
		if entity.kind != commandEntityXPOrb || entity.xpOrb == nil {
			return true, fmt.Errorf("该实体没有 Value 字段")
		}
		if action != "set" {
			return true, fmt.Errorf("Value 只支持 set 操作")
		}
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed <= 0 {
			return true, fmt.Errorf("Value 无效：%s", value)
		}
		s.entityMu.Lock()
		orb := s.xpOrbs[entity.id]
		if orb == nil || orb != entity.xpOrb {
			s.entityMu.Unlock()
			return true, fmt.Errorf("实体已不存在")
		}
		orb.Value = parsed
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

// attachedParentPositionLocked 返回非生物父实体当前中心位置；调用方必须
// 持有 entityMu。
func (s *Server) attachedParentPositionLocked(parentID int32) (world.Dimension, float64, float64, float64, bool) {
	if f := s.frames[parentID]; f != nil {
		return f.Dim, f.X, f.Y, f.Z, true
	}
	if p := s.paintings[parentID]; p != nil {
		x, y, z := paintingCenter(p)
		return p.Dim, x, y, z, true
	}
	for _, crystal := range s.dragonCrystals {
		if crystal != nil && crystal.ID == parentID {
			return crystal.Dim, crystal.X, crystal.Y, crystal.Z, true
		}
	}
	if d := s.displays[parentID]; d != nil {
		return d.Dim, d.X, d.Y, d.Z, true
	}
	return 0, 0, 0, 0, false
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
		setFrameItem(frame, stack)
		packet := protocol.EncodeEntityMetadataItemAt(frame.ID,
			protocol.EntityMetadataItemFrameItemIndex, frameItemStack(frame).AppendSlot(nil))
		dim, x, z := frame.Dim, frame.X, frame.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return true, nil
	default:
		return true, fmt.Errorf("该实体没有 Item 字段")
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"strconv"
	"strings"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// frameEntity 是生成阶段产生的物品展示框。展示框是固定装饰实体，
// 不参与生物 AI/寻路；位置、内容物、旋转与发光标记随 entities.json 持久化。
type frameEntity struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	// ItemID 保留为兼容字段，始终与 Item.ItemID 同步；Item 保存完整物品
	// 堆栈（含数量归一为 1 与数据组件），供协议元数据、/data 与持久化使用。
	ItemID    int32
	Item      item.Stack
	Facing    string
	Direction byte
	// Glow 表示发光物品展示框；实体类型与掉落物都不同于普通展示框。
	Glow bool
	// Rotation 是展示框内物品旋转（0–7，原版 ItemFrame rotation）。
	Rotation int
}

// frameDirectionByte 把结构朝向名转成 HangingEntity 元数据方向。
func frameDirectionByte(facing string) byte {
	switch facing {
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
	default:
		return 3
	}
}

// frameItemStack 返回展示框内物品的完整堆栈；兼容只设置了 ItemID 的旧
// 构造路径与测试，新路径优先使用 frame.Item 里的组件数据。
func frameItemStack(frame *frameEntity) item.Stack {
	if frame == nil {
		return item.Empty()
	}
	if !frame.Item.IsEmpty() {
		stack := frame.Item
		if stack.Count <= 0 {
			stack.Count = 1
		}
		return stack
	}
	if frame.ItemID != 0 {
		return item.Stack{ItemID: frame.ItemID, Count: 1}
	}
	return item.Empty()
}

// setFrameItem 把物品堆栈写入展示框并同步 ItemID；展示框内容数量固定为 1。
func setFrameItem(frame *frameEntity, stack item.Stack) {
	if frame == nil {
		return
	}
	if stack.IsEmpty() {
		frame.Item = item.Empty()
		frame.ItemID = 0
		return
	}
	stack.Count = 1
	frame.Item = stack
	frame.ItemID = stack.ItemID
}

// framePackets 构造物品展示框 AddEntity、朝向、物品和旋转元数据。
// 包序即下发序，索引分别是 8（HangingEntity 朝向）、9（ItemFrame 物品）、
// 10（ItemFrame 旋转），与 1.21.11 的继承层次一致。
func (s *Server) framePackets(frame *frameEntity) [][]byte {
	if frame == nil || s.itemFrameTypeID == 0 {
		return nil
	}
	entityType := s.itemFrameTypeID
	if frame.Glow && s.glowItemFrameTypeID != 0 {
		entityType = s.glowItemFrameTypeID
	}
	var slotBuf [64]byte
	itemData := frameItemStack(frame).AppendSlot(slotBuf[:0])
	return [][]byte{
		protocol.EncodeAddEntity(frame.ID, frame.UUID, entityType,
			frame.X, frame.Y, frame.Z, 0, 0, 0, 0, 0),
		protocol.EncodeEntityMetadataDirection(frame.ID, protocol.EntityMetadataHangingDirectionIndex, int32(frame.Direction)),
		protocol.EncodeEntityMetadataItemAt(frame.ID, protocol.EntityMetadataItemFrameItemIndex, itemData),
		protocol.EncodeEntityMetadataVarInt(frame.ID, protocol.EntityMetadataItemFrameRotationIndex, int32(frame.Rotation)),
	}
}

// tickGeneratedEntities 把各维度生成器产生的实体交给服务器实体系统。
// 这是区块生成器与服务器实体生命周期的桥；同一批实体只会被取走一次。
func (s *Server) tickGeneratedEntities() {
	if s == nil {
		return
	}
	if cache := s.worldsCache.Load(); cache != nil {
		for _, gameWorld := range cache {
			if gameWorld == nil {
				continue
			}
			for _, entity := range gameWorld.TakeGeneratedEntities() {
				s.processGeneratedEntity(entity)
			}
		}
		return
	}
	var worldBuf [4]*world.World
	worlds := worldBuf[:0]
	s.worldMu.RLock()
	if len(s.worlds) > len(worldBuf) {
		worlds = make([]*world.World, 0, len(s.worlds))
	}
	for _, gameWorld := range s.worlds {
		if gameWorld != nil {
			worlds = append(worlds, gameWorld)
		}
	}
	s.worldMu.RUnlock()
	for _, gameWorld := range worlds {
		for _, entity := range gameWorld.TakeGeneratedEntities() {
			s.processGeneratedEntity(entity)
		}
	}
}

func (s *Server) processGeneratedEntity(entity world.PendingEntity) {
	switch entity.Type {
	case "minecraft:item_frame", "minecraft:glow_item_frame":
		s.spawnGeneratedFrame(entity)
	case "minecraft:shulker":
		if !s.rules.doMobSpawning.Load() {
			return
		}
		if _, ok := s.mobTypeIDs[mobShulker]; ok {
			m := s.addMob(entity.Dim, mobShulker, entity.X, entity.Y, entity.Z)
			s.applyGeneratedEntityNBT(m, mobShulker, entity)
		}
	case "minecraft:elder_guardian":
		if !s.rules.doMobSpawning.Load() {
			return
		}
		m := s.addMob(entity.Dim, mobElderGuardian, entity.X, entity.Y, entity.Z)
		s.applyGeneratedEntityNBT(m, mobElderGuardian, entity)
	case "minecraft:evoker":
		if !s.rules.doMobSpawning.Load() {
			return
		}
		s.spawnPersistentStructureMob(entity, mobEvoker)
	case "minecraft:vindicator":
		if !s.rules.doMobSpawning.Load() {
			return
		}
		s.spawnPersistentStructureMob(entity, mobVindicator)
	case "minecraft:allay":
		if !s.rules.doMobSpawning.Load() {
			return
		}
		s.spawnPersistentStructureMob(entity, mobAllay)
	default:
		if !s.rules.doMobSpawning.Load() {
			return
		}
		// 其余模板实体（村民/动物/盔甲架等）统一走 /summon 路径，
		// 完整应用模板 NBT。
		if strings.TrimSpace(entity.NBT) != "" {
			argument := entity.Type + " " +
				strconv.FormatFloat(entity.X, 'f', -1, 64) + " " +
				strconv.FormatFloat(entity.Y, 'f', -1, 64) + " " +
				strconv.FormatFloat(entity.Z, 'f', -1, 64) + " " + entity.NBT
			silent := &session{server: s, writer: io.Discard, system: true}
			s.handleSummonCommand(silent, commandSource{dim: entity.Dim}, argument)
		}
	}
}

func (s *Server) spawnPersistentStructureMob(entity world.PendingEntity, kind mobKind) {
	m := s.addMobSpawnConfigured(entity.Dim, kind, entity.X, entity.Y, entity.Z, 0, false, func(m *mob) {
		m.PersistenceRequired = true
	})
	s.applyGeneratedEntityNBT(m, kind, entity)
}

func (s *Server) applyGeneratedEntityNBT(m *mob, kind mobKind, entity world.PendingEntity) {
	if m == nil || strings.TrimSpace(entity.NBT) == "" {
		return
	}
	if err := s.applySummonNBT(commandEntity{
		kind: commandEntityMob, id: m.ID, uuid: m.UUID,
		name: mobKinds[kind].name, typeName: mobKinds[kind].name,
		dim: m.Dim, x: m.X, y: m.Y, z: m.Z, mob: m,
	}, entity.NBT); err != nil {
		return
	}
	// 模板 NBT 可能没有 PersistenceRequired，结构生物保持持久化。
	s.entityMu.Lock()
	if current := s.mobs[m.ID]; current == m {
		m.PersistenceRequired = true
	}
	s.entityMu.Unlock()
}

func (s *Server) spawnGeneratedFrame(entity world.PendingEntity) {
	if s.itemFrameTypeID == 0 {
		return
	}
	itemName := entity.Item
	var parsedItem item.Stack
	facing := entity.Facing
	rotation := 0
	glow := entity.Type == "minecraft:glow_item_frame"
	if strings.TrimSpace(entity.NBT) != "" {
		if values, err := parseSimpleSNBT(entity.NBT); err == nil {
			if raw, ok := values["Item"]; ok {
				if stack, err := parseMobEquipmentStack(raw); err == nil && !stack.IsEmpty() {
					parsedItem = stack
					if itemName == "" {
						if name, ok := registry.ItemName(stack.ItemID); ok {
							itemName = name
						}
					}
				} else if itemName == "" {
					if fields, err := parseSimpleSNBT(raw); err == nil {
						itemName = strings.Trim(fields["id"], "\"'")
					}
				}
			}
			if raw, ok := values["Rotation"]; ok {
				if parsed, err := strconv.ParseInt(strings.TrimRight(strings.TrimSpace(raw), "bBsSlL"), 10, 32); err == nil {
					rotation = int(parsed)
				}
			}
			if facing == "" {
				if raw, ok := values["facing"]; ok {
					facing = strings.Trim(raw, "\"'")
				} else if raw, ok := values["Facing"]; ok {
					if parsed, err := strconv.Atoi(strings.TrimRight(strings.TrimSpace(raw), "bBsSlL")); err == nil {
						switch parsed {
						case 0:
							facing = "down"
						case 1:
							facing = "up"
						case 2:
							facing = "north"
						case 3:
							facing = "south"
						case 4:
							facing = "west"
						case 5:
							facing = "east"
						}
					}
				}
			}
		}
	}
	if parsedItem.IsEmpty() {
		if itemName == "" {
			return
		}
		itemID, err := registry.ItemID(itemName)
		if err != nil {
			return
		}
		parsedItem = item.Stack{ItemID: itemID, Count: 1}
	}
	frame := &frameEntity{
		ID:        s.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       entity.Dim,
		X:         entity.X,
		Y:         entity.Y,
		Z:         entity.Z,
		Facing:    facing,
		Direction: frameDirectionByte(facing),
		Rotation:  rotation,
		Glow:      glow,
	}
	setFrameItem(frame, parsedItem)
	packets := s.framePackets(frame)
	s.entityMu.Lock()
	if s.frames == nil {
		s.frames = make(map[int32]*frameEntity)
	}
	s.frames[frame.ID] = frame
	targets := s.markTrackedNearbyLocked(frame.Dim, frame.X, frame.Z, nil, frame.ID)
	s.entityMu.Unlock()
	for _, player := range targets {
		for _, packet := range packets {
			player.tryWrite(packet)
		}
	}
}

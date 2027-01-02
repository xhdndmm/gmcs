//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"math"
	"sync"
	"sync/atomic"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// HumanoidArm 的线上枚举值（0=左、1=右）。客户端 Client Information 的
// main_hand 与玩家实体元数据索引 15 使用同一个原版 HumanoidArm 枚举：
// 前者是 ServerboundClientInformationPacket.mainHand，后者是
// EntityDataSerializers.HUMANOID_ARM（类型 38）。索引、序列化器类型与
// 0=左、1=右 的线上映射见 internal/protocol/entity.go，并已由
// TestEncodeEntityMetadataHumanoidArm 校验。
const (
	humanoidArmLeft  int32 = 0
	humanoidArmRight int32 = 1
)

// playerMainHandArm 把 Client Information 的主手映射为玩家主手元数据值。
// 0/1 之外的值回退右手：原版玩家实体的默认主手是 HumanoidArm.RIGHT，
// 不应把非法枚举值透传给其他客户端。
func playerMainHandArm(info protocol.ClientInformation) int32 {
	if info.MainHand == humanoidArmLeft {
		return humanoidArmLeft
	}
	return humanoidArmRight
}

// mainHandArm 返回会话当前主手元数据值（线程安全，读取 clientInfo）。
func (s *session) mainHandArm() int32 {
	s.stateMu.Lock()
	arm := playerMainHandArm(s.clientInfo)
	s.stateMu.Unlock()
	return arm
}

// playerBaseMetadataPackets 编码玩家进入世界时下发给自身的基础元数据：
// 主手 HumanoidArm（索引 15、类型 38）、吸收生命值与分数。
func (s *session) playerBaseMetadataPackets() [][]byte {
	absorption := s.absorptionStatus()
	s.absorptionSent.Store(math.Float32bits(absorption))
	return [][]byte{
		protocol.EncodeEntityMetadataHumanoidArm(s.entityID, protocol.EntityMetadataPlayerMainHandIndex, s.mainHandArm()),
		protocol.EncodeEntityMetadataFloat(s.entityID, protocol.EntityMetadataPlayerAbsorptionIndex, absorption),
		protocol.EncodeEntityMetadataVarInt(s.entityID, protocol.EntityMetadataPlayerScoreIndex, 0),
	}
}

// syncPlayerAbsorption 在吸收生命值变化时同步玩家自身与同维度附近观察者
// 的 Metadata（索引 9、Float）。原版 LivingEntity.setAbsorptionAmount 会
// 立即触发 SynchedEntityData 同步；只在登录初始包下发会让吸收护盾在受到
// 伤害/获得吸收效果/效果到期后客户端显示错误。
func (s *Server) syncPlayerAbsorption(player *session) {
	if s == nil || player == nil || !player.isJoined() {
		return
	}
	value := player.absorptionStatus()
	bits := math.Float32bits(value)
	if player.absorptionSent.Swap(bits) == bits {
		return
	}
	packet := protocol.EncodeEntityMetadataFloat(
		player.entityID, protocol.EntityMetadataPlayerAbsorptionIndex, value)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}

// broadcastMainHand 把玩家主手元数据广播给同维度附近玩家。与皮肤层广播
// 一样不发给玩家自己：本地客户端已经知道自己的主手设置。arm 由调用方
// 传入，避免广播前再次读取时 Client Information 已变化导致包乱序。
func (s *session) broadcastMainHand(arm int32) {
	if s.server == nil || !s.isJoined() || !s.server.playerEntitiesEnabled {
		return
	}
	x, _, z, _, _ := s.playerPosition()
	s.server.writeToNearbyPlayers(
		protocol.EncodeEntityMetadataHumanoidArm(s.entityID, protocol.EntityMetadataPlayerMainHandIndex, arm),
		s.dimensionID(), x, z, s)
}

// 肩乘鹦鹉状态。
//
// 对照 1.21.11：ServerPlayer 用 shoulderEntityLeft/Right 两个 CompoundTag
// 保存肩上的鹦鹉；客户端只接收 Player.DATA_SHOULDER_PARROT_LEFT/RIGHT
// 的 Parrot.Variant 序号（OPTIONAL_INT 元数据），鹦鹉实体本身在肩乘期间
// 被 discard，不再作为世界实体存在。下肩时 ServerPlayer 按保存的数据新建
// 实体并放在玩家位置上方 0.7 格。
//
// gmcs 的 session 没有肩部字段，因此用按玩家 UUID 索引的 side table 保存
// 被移除鹦鹉的服务端可观察状态。clearVehiclePassenger 在死亡/断线路径调用
// dismountShoulderParrots，把鹦鹉放回世界并删除条目；同 UUID 快速重连时
// 旧会话的 unregisterPlayer 会跳过载具清理，新会话可直接继承肩部状态。
type shoulderParrotSnapshot struct {
	uuid              [16]byte
	health            float32
	yaw, pitch        float32
	sitting           bool
	customName        string
	customNameVisible bool
	equipment         [protocol.EquipmentSlotCount]item.Stack
}

type shoulderParrotSlots struct {
	left  *shoulderParrotSnapshot
	right *shoulderParrotSnapshot
}

// shoulderParrotResyncTicks 是肩部元数据的周期重发间隔（1 秒）。gmcs 的
// 玩家实体首次下发路径不包含 Player 的完整元数据，周期重发保证新进入
// 视野/维度的观察者最终收到肩乘状态。
const shoulderParrotResyncTicks = 20

// shoulderParrotVariantRedBlue 是 gmcs 当前唯一使用的鹦鹉变体（原版默认
// Parrot.Variant.RED_BLUE，序号 0）。gmcs 尚未建模鹦鹉变体，肩部元数据
// 仍必须发送该默认值，客户端才会渲染鹦鹉。
const shoulderParrotVariantRedBlue uint8 = 0

var playerShoulderParrots = struct {
	sync.Mutex
	players map[[16]byte]*shoulderParrotSlots
	count   atomic.Int64
}{players: make(map[[16]byte]*shoulderParrotSlots)}

// storeShoulderParrot 把鹦鹉快照放进左肩（优先）或右肩；两个肩都满时
// 返回 false。调用方已经持有 entityMu 时不能再等待其他实体锁；本函数
// 只拿肩部 side table 锁，因此与 dismountShoulderParrots 的加锁顺序
// （先 entityMu 后 side table）不会形成环。
func storeShoulderParrot(player *session, snapshot shoulderParrotSnapshot) bool {
	if player == nil {
		return false
	}
	playerShoulderParrots.Lock()
	defer playerShoulderParrots.Unlock()
	slots := playerShoulderParrots.players[player.uuid]
	if slots == nil {
		slots = &shoulderParrotSlots{}
		playerShoulderParrots.players[player.uuid] = slots
		playerShoulderParrots.count.Add(1)
	}
	if slots.left == nil {
		slots.left = &snapshot
		return true
	}
	if slots.right == nil {
		slots.right = &snapshot
		return true
	}
	return false
}

// takeShoulderParrots 取出并清空玩家的两个肩槽。返回的指针在取出后
// 只由调用方持有。
func takeShoulderParrots(player *session) (left, right *shoulderParrotSnapshot) {
	if player == nil || playerShoulderParrots.count.Load() == 0 {
		return nil, nil
	}
	playerShoulderParrots.Lock()
	if slots := playerShoulderParrots.players[player.uuid]; slots != nil {
		left, right = slots.left, slots.right
		delete(playerShoulderParrots.players, player.uuid)
		playerShoulderParrots.count.Store(int64(len(playerShoulderParrots.players)))
	}
	playerShoulderParrots.Unlock()
	return left, right
}

// shoulderParrotVariants 返回左右肩是否有鹦鹉（当前变体固定为默认值）。
func shoulderParrotVariants(player *session) (left, right uint8, hasLeft, hasRight bool) {
	if player == nil || playerShoulderParrots.count.Load() == 0 {
		return 0, 0, false, false
	}
	playerShoulderParrots.Lock()
	if slots := playerShoulderParrots.players[player.uuid]; slots != nil {
		hasLeft, hasRight = slots.left != nil, slots.right != nil
	}
	playerShoulderParrots.Unlock()
	if hasLeft {
		left = shoulderParrotVariantRedBlue
	}
	if hasRight {
		right = shoulderParrotVariantRedBlue
	}
	return left, right, hasLeft, hasRight
}

// shoulderMetadataPackets 编码玩家左右肩的 OptionalInt 元数据。缺席写 0，
// 存在写变体序号 + 1（见 protocol.EncodeEntityMetadataOptionalInt）。
func shoulderMetadataPackets(id int32, slots *shoulderParrotSlots) [2][]byte {
	var left, right uint8
	var hasLeft, hasRight bool
	if slots != nil {
		hasLeft, hasRight = slots.left != nil, slots.right != nil
	}
	if hasLeft {
		left = shoulderParrotVariantRedBlue
	}
	if hasRight {
		right = shoulderParrotVariantRedBlue
	}
	return [2][]byte{
		shoulderParrotMetadataPacket(id, protocol.EntityMetadataPlayerShoulderParrotLeftIndex, left, hasLeft),
		shoulderParrotMetadataPacket(id, protocol.EntityMetadataPlayerShoulderParrotRightIndex, right, hasRight),
	}
}

func shoulderParrotMetadataPacket(id int32, index uint8, variant uint8, present bool) []byte {
	if !present {
		return protocol.EncodeEntityMetadataOptionalInt(id, index, nil)
	}
	value := int32(variant)
	return protocol.EncodeEntityMetadataOptionalInt(id, index, &value)
}

// broadcastShoulderParrots 把左右肩状态同步给玩家自己与同维度附近玩家。
// 肩乘不使用 Set Passengers；客户端只根据玩家元数据渲染肩上的鹦鹉。
// 整个“读取当前肩槽 + 发送”区间持有 side table 锁：否则并发下肩清空
// 状态后，一个已经读到旧状态的周期同步可能把过期“有鹦鹉”包重发给客户端。
func (s *Server) broadcastShoulderParrots(player *session) {
	if s == nil || player == nil || !player.isJoined() || !s.playerEntitiesEnabled {
		return
	}
	playerShoulderParrots.Lock()
	packets := shoulderMetadataPackets(player.entityID, playerShoulderParrots.players[player.uuid])
	x, _, z, _, _ := player.playerPosition()
	dim := player.dimensionID()
	for _, packet := range packets {
		player.tryWrite(packet)
		s.writeToNearbyPlayers(packet, dim, x, z, player)
	}
	playerShoulderParrots.Unlock()
}

// dismountShoulderParrots 把左右肩的鹦鹉放回世界（玩家当前位置上方 0.7 格，
// 原版 respawnEntityOnShoulder）并清空肩槽。没有肩乘鹦鹉时返回 false。
func (s *Server) dismountShoulderParrots(player *session) bool {
	if s == nil || player == nil {
		return false
	}
	left, right := takeShoulderParrots(player)
	if left == nil && right == nil {
		return false
	}
	// 先清客户端肩部元数据，再生成世界实体，避免客户端同时显示两份鹦鹉。
	s.broadcastShoulderParrots(player)
	s.respawnShoulderParrot(player, left)
	s.respawnShoulderParrot(player, right)
	return true
}

// respawnShoulderParrot 在玩家位置上方 0.7 格重建一只被肩乘移除的鹦鹉。
// 原版把 Owner 设为当前玩家并保留存档中的生命、朝向、坐下与自定义名。
func (s *Server) respawnShoulderParrot(player *session, snapshot *shoulderParrotSnapshot) {
	if snapshot == nil {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	s.addMobSpawnConfigured(player.dimensionID(), mobParrot, x, y+0.7, z, 0, false, func(m *mob) {
		m.UUID = snapshot.uuid
		m.Health = snapshot.health
		m.Yaw, m.Pitch = snapshot.yaw, snapshot.pitch
		m.Tamed = true
		m.Owner = player.name
		m.Sitting = snapshot.sitting
		m.CustomName = snapshot.customName
		m.CustomNameVisible = snapshot.customNameVisible
		m.Equipment = snapshot.equipment
		// 原版 ShoulderRidingEntity.RIDE_COOLDOWN = 100 tick，避免刚下肩立即重新落肩。
		m.ParrotShoulderCooldown = parrotShoulderDismountCooldown
	})
}

// tickPlayerShoulders 推进肩乘鹦鹉的每 tick 状态：
//   - 原版 ServerPlayer.handleShoulderEntities 在落水、细雪、飞行、睡眠、
//     下落（fallDistance > 0.5）时把鹦鹉放回世界。gmcs 用 airborne 近似
//     下落/飞行（从空中开始的移动或创造飞行都会置位），另外按本批功能
//     要求在潜行与受伤时下肩。
//   - 每 20 tick 重发一次玩家肩部元数据，补偿新进入视野的观察者（gmcs
//     的玩家实体首次下发路径不经过 playerBaseMetadataPackets）。
func (s *Server) tickPlayerShoulders(players []*session) {
	if s == nil || len(players) == 0 || playerShoulderParrots.count.Load() == 0 {
		return
	}
	worldAge := s.worldAge.Load()
	resync := worldAge%shoulderParrotResyncTicks == 0
	ambient := worldAge%shoulderParrotAmbientTicks == 0
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		_, _, hasLeft, hasRight := shoulderParrotVariants(player)
		if !hasLeft && !hasRight {
			continue
		}
		if player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
			player.vehicleInput.Load()&uint32(protocol.PlayerInputShift) != 0 ||
			player.isSleeping() || player.elytraGliding.Load() || player.airborne.Load() ||
			playerInWaterOrPowderSnow(player) {
			s.dismountShoulderParrots(player)
			continue
		}
		if resync {
			s.broadcastShoulderParrots(player)
		}
		// 肩部环境音：每 80 tick 在玩家位置广播一次鹦鹉环境音。
		if ambient {
			s.broadcastShoulderParrotAmbient(player)
		}
	}
}

const shoulderParrotAmbientTicks = 80

type pendingShoulderMount struct {
	mobID int32
	owner *session
}

func hasFreeShoulderSlot(player *session) bool {
	if player == nil {
		return false
	}
	if playerShoulderParrots.count.Load() == 0 {
		return true
	}
	playerShoulderParrots.Lock()
	slots := playerShoulderParrots.players[player.uuid]
	free := slots == nil || slots.left == nil || slots.right == nil
	playerShoulderParrots.Unlock()
	return free
}

func ownerCanAcceptShoulderParrot(player *session) bool {
	if player == nil || !player.isJoined() || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.sneaking || player.mountedVehicle.Load() != 0 ||
		player.airborne.Load() || player.isSleeping() ||
		playerInWaterOrPowderSnow(player) {
		return false
	}
	return hasFreeShoulderSlot(player)
}

// mountParrotOnShoulder 由 LandOnOwnersShoulderGoal 在 entityMu 外调用，把
// 贴近主人的已驯服鹦鹉自然落肩并同步玩家肩部元数据。
func (s *Server) mountParrotOnShoulder(player *session, mobID int32) bool {
	if !ownerCanAcceptShoulderParrot(player) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[mobID]
	if m == nil || m.Dead || m.Kind != mobParrot || !m.Tamed || m.Sitting ||
		m.Owner != player.name || m.Dim != player.dimensionID() ||
		m.Passenger != nil || m.LeashHolder != ([16]byte{}) ||
		math.Hypot(px-m.X, pz-m.Z) > 2.5 || math.Abs(py-m.Y) > 2.5 {
		s.entityMu.Unlock()
		return false
	}
	snapshot := shoulderParrotSnapshot{
		uuid:              m.UUID,
		health:            m.Health,
		yaw:               m.Yaw,
		pitch:             m.Pitch,
		sitting:           false,
		customName:        m.CustomName,
		customNameVisible: m.CustomNameVisible,
		equipment:         m.Equipment,
	}
	if !storeShoulderParrot(player, snapshot) {
		s.entityMu.Unlock()
		return false
	}
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	delete(s.mobs, id)
	s.entityMu.Unlock()

	s.untrackEntityEverywhere(id)
	remove := protocol.EncodeRemoveEntities([]int32{id})
	player.tryWrite(remove)
	s.writeToNearbyPlayers(remove, dim, x, z, player)
	s.broadcastShoulderParrots(player)
	return true
}

func (s *Server) broadcastShoulderParrotAmbient(player *session) {
	if s == nil || player == nil {
		return
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.parrot.ambient")
	if !ok {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryNeutral, x, y+1.6, z, 0.7, 1.0, 0)
	player.tryWrite(packet)
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}

// playerInWaterOrPowderSnow 对应原版 ServerPlayer.handleShoulderEntities 的
// isInWater()/isInPowderSnow 条件。
func playerInWaterOrPowderSnow(player *session) bool {
	w := player.playerWorld()
	if w == nil {
		return false
	}
	x, y, z, _, _ := player.playerPosition()
	box := playerBox(x, y, z)
	return boxInWater(w, box) || environmentInBox(w, box).powderSnow
}

// shoulderParrotRecord 是玩家肩乘鹦鹉的持久化结构。
type shoulderParrotRecord struct {
	UUID              string       `json:"uuid,omitempty"`
	Health            float32      `json:"health,omitempty"`
	Yaw               float32      `json:"yaw,omitempty"`
	Pitch             float32      `json:"pitch,omitempty"`
	Sitting           bool         `json:"sitting,omitempty"`
	CustomName        string       `json:"custom_name,omitempty"`
	CustomNameVisible bool         `json:"custom_name_visible,omitempty"`
	Equipment         []playerItem `json:"equipment,omitempty"`
}

func encodeShoulderParrotRecord(snap *shoulderParrotSnapshot) *shoulderParrotRecord {
	if snap == nil {
		return nil
	}
	rec := &shoulderParrotRecord{
		UUID:              uuidString(snap.uuid),
		Health:            snap.health,
		Yaw:               snap.yaw,
		Pitch:             snap.pitch,
		Sitting:           snap.sitting,
		CustomName:        snap.customName,
		CustomNameVisible: snap.customNameVisible,
	}
	for slot, stack := range snap.equipment {
		if stack.IsEmpty() {
			continue
		}
		if encoded := storedMobHeldItem(stack); encoded != nil {
			if rec.Equipment == nil {
				rec.Equipment = make([]playerItem, 0, len(snap.equipment)-slot)
			}
			encoded.Slot = slot
			rec.Equipment = append(rec.Equipment, *encoded)
		}
	}
	return rec
}

func decodeShoulderParrotRecord(rec *shoulderParrotRecord) *shoulderParrotSnapshot {
	if rec == nil {
		return nil
	}
	snap := &shoulderParrotSnapshot{
		health:            rec.Health,
		yaw:               rec.Yaw,
		pitch:             rec.Pitch,
		sitting:           rec.Sitting,
		customName:        rec.CustomName,
		customNameVisible: rec.CustomNameVisible,
	}
	if len(rec.UUID) == 32 {
		var src [32]byte
		copy(src[:], rec.UUID)
		if n, err := hex.Decode(snap.uuid[:], src[:]); err != nil || n != 16 {
			snap.uuid = [16]byte{}
		}
	} else if raw, err := hex.DecodeString(rec.UUID); err == nil && len(raw) == 16 {
		copy(snap.uuid[:], raw)
	}
	if math.IsNaN(float64(snap.health)) || math.IsInf(float64(snap.health), 0) || snap.health <= 0 {
		snap.health = 6
	}
	if math.IsNaN(float64(snap.yaw)) || math.IsInf(float64(snap.yaw), 0) {
		snap.yaw = 0
	}
	if math.IsNaN(float64(snap.pitch)) || math.IsInf(float64(snap.pitch), 0) {
		snap.pitch = 0
	}
	for i := range rec.Equipment {
		entry := &rec.Equipment[i]
		if entry.Slot < 0 || entry.Slot >= protocol.EquipmentSlotCount {
			continue
		}
		if stack := loadMobHeldItem(entry); !stack.IsEmpty() {
			snap.equipment[entry.Slot] = stack
		}
	}
	return snap
}

// snapshotShoulderParrots 导出玩家当前左右肩的持久化记录。
func snapshotShoulderParrots(uuid [16]byte) (left, right *shoulderParrotRecord) {
	if playerShoulderParrots.count.Load() == 0 {
		return nil, nil
	}
	playerShoulderParrots.Lock()
	defer playerShoulderParrots.Unlock()
	slots := playerShoulderParrots.players[uuid]
	if slots == nil {
		return nil, nil
	}
	return encodeShoulderParrotRecord(slots.left), encodeShoulderParrotRecord(slots.right)
}

// restoreShoulderParrots 从玩家存档恢复左右肩鹦鹉快照。
func restoreShoulderParrots(uuid [16]byte, left, right *shoulderParrotRecord) {
	l := decodeShoulderParrotRecord(left)
	r := decodeShoulderParrotRecord(right)
	playerShoulderParrots.Lock()
	defer playerShoulderParrots.Unlock()
	if l == nil && r == nil {
		delete(playerShoulderParrots.players, uuid)
		playerShoulderParrots.count.Store(int64(len(playerShoulderParrots.players)))
		return
	}
	playerShoulderParrots.players[uuid] = &shoulderParrotSlots{left: l, right: r}
	playerShoulderParrots.count.Store(int64(len(playerShoulderParrots.players)))
}

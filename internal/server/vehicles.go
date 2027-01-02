//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 简单载具（船/矿车）与骑乘。
//
// 这里实现的是服务端可验证的载具生命周期：物品放置、Add Entity、
// Set Passengers、Move Vehicle/Paddle Boat、下马、基础浮力/重力、
// 受击耐久、双人船座位、坡道/平轨/弯轨衔接，以及载具运动状态持久化。
// 载具不会替代玩家的客户端移动，而是把玩家座位固定在服务端载具位置。
type vehicleKind uint8

const (
	vehicleBoat vehicleKind = iota
	vehicleMinecart
)

const (
	vehicleSeatHeight = 0.1
	vehicleGravity    = 0.04
	vehicleDrag       = 0.98
)

type vehicleUpdate struct {
	id         int32
	dim        world.Dimension
	x, y, z    float64
	velX       float64
	velY       float64
	velZ       float64
	yaw, pitch float32
	onGround   bool
	seatX      float64
	seatY      float64
	seatZ      float64
	player     *session
}

type vehicle struct {
	ID               int32
	UUID             [16]byte
	TypeID           int32
	Kind             vehicleKind
	ItemName         string
	Dim              world.Dimension
	X, Y, Z          float64
	Yaw, Pitch       float32
	VelX, VelY, VelZ float64
	OnGround         bool
	// 熔炉矿车燃料与剩余推力（原版 MinecartFurnace）。
	Fuel        int
	PushX       float64
	PushZ       float64
	Passenger   *session
	Passenger2  *session
	PaddleLeft  bool
	PaddleRight bool
	// Damage 是载具累计受击伤害（原版 VehicleEntity.DATA_ID_DAMAGE：
	// 每次攻击增加伤害值 ×10，超过 40 点摧毁）。
	Damage float32
	// Storage 是箱子船/箱子矿车的 27 格库存（其他载具为 nil）。
	Storage []item.Stack
	// TransferCooldown 是漏斗矿车的剩余传送冷却（原版 MOVE_ITEM_SPEED = 8 tick）。
	TransferCooldown int
	// DeltaRotation 是船转向角速度（每 tick 衰减 0.9，原版 AbstractBoat.deltaRotation）。
	DeltaRotation float32
	// OutOfControlTicks 记录船完全浸没水下的连续 tick，满 60 tick 弹出乘客。
	OutOfControlTicks int
	// CommandCooldown 是命令方块矿车在通电激活铁轨上的触发冷却（原版 4 tick）。
	CommandCooldown int
}

// vehicleHasStorage 判断载具是否带 27 格容器。
func vehicleHasStorage(itemName string) bool {
	name := strings.TrimPrefix(itemName, "minecraft:")
	return name == "chest_minecart" || strings.HasSuffix(name, "_chest_boat") ||
		strings.HasSuffix(name, "_chest_raft")
}

// f26VehicleSecondSeatZ 是普通船第二乘客的本地 Z 偏移。反编译 1.21.11
// AbstractBoat.getPassengerAttachmentPoint：两名乘客时第一名本地 Z=0.2、
// 第二名本地 Z=-0.6，玩家再 +0.2，因此玩家座位分别为 +0.4/-0.4。
// gmcs 第一座位沿用历史实现中的船中心座位，第二座位取 -0.4。
const f26VehicleSecondSeatZ = -0.4

// f26VehicleDestroyDamage 是 VehicleEntity.hurtServer 的 40 点摧毁阈值。
const f26VehicleDestroyDamage float32 = 40

// f26VehicleMaxPassengers 返回载具座位数：普通船/木筏 2（反编译
// AbstractBoat.getMaxPassengers），箱子船/箱子筏 1（AbstractChestBoat.
// getMaxPassengers），矿车 1（Entity.canAddPassenger 的单乘客默认）。
func f26VehicleMaxPassengers(v *vehicle) int {
	if v == nil {
		return 0
	}
	if v.Kind == vehicleBoat && !vehicleHasStorage(v.ItemName) {
		return 2
	}
	return 1
}

// f26VehiclePassengers 返回按座位顺序排列的乘客快照。
func f26VehiclePassengers(v *vehicle) [2]*session {
	if v == nil {
		return [2]*session{}
	}
	return [2]*session{v.Passenger, v.Passenger2}
}

// f26VehicleAddPassenger 把玩家放入第一个空座并返回座位下标；失败返回 -1。
// 调用方必须持有 entityMu。
func f26VehicleAddPassenger(v *vehicle, player *session) int {
	if v == nil || player == nil {
		return -1
	}
	if v.Passenger == player || v.Passenger2 == player {
		return -1
	}
	if v.Passenger == nil {
		v.Passenger = player
		return 0
	}
	if v.Passenger2 == nil && f26VehicleMaxPassengers(v) >= 2 {
		v.Passenger2 = player
		return 1
	}
	return -1
}

// f26VehicleRemovePassenger 移除玩家；原版乘客列表移除后顺序前移，
// 因此后座玩家成为新的主乘客。调用方必须持有 entityMu。
func f26VehicleRemovePassenger(v *vehicle, player *session) bool {
	if v == nil || player == nil {
		return false
	}
	if v.Passenger == player {
		v.Passenger = v.Passenger2
		v.Passenger2 = nil
		return true
	}
	if v.Passenger2 == player {
		v.Passenger2 = nil
		return true
	}
	return false
}

// f26VehiclePassengerIDs 返回 Set Passengers 的乘客顺序。
func f26VehiclePassengerIDs(v *vehicle) []int32 {
	if v == nil || (v.Passenger == nil && v.Passenger2 == nil) {
		return nil
	}
	ids := make([]int32, 0, 2)
	for _, passenger := range f26VehiclePassengers(v) {
		if passenger != nil {
			ids = append(ids, passenger.entityID)
		}
	}
	return ids
}

// f26VehicleSeatPosition 返回第 seat 个乘客的世界坐标；调用方必须持有
// entityMu 或独占访问载具。
func f26VehicleSeatPosition(v *vehicle, seat int) (x, y, z float64) {
	if v == nil {
		return 0, 0, 0
	}
	x, y, z = v.X, v.Y+vehicleSeatHeight, v.Z
	if seat == 1 {
		angle := float64(v.Yaw) * math.Pi / 180
		x -= f26VehicleSecondSeatZ * math.Sin(angle)
		z += f26VehicleSecondSeatZ * math.Cos(angle)
	}
	return x, y, z
}

// f26VehicleHitDamage 计算一次玩家近战对载具的伤害：与 Player.attack 一样
// 按攻击蓄力缩放基础攻击力（载具不是生物，不结算锋利等生物附魔加成）。
func f26VehicleHitDamage(player *session) float32 {
	if player == nil {
		return 0
	}
	player.refreshEquipmentSnapshot()
	held := player.inventory.Get(player.selectedHotbarSlot())
	charge := player.attackStrengthScale(held)
	player.resetAttackCharge()
	return playerMeleeDamage(player) * (0.2 + charge*charge*0.8)
}

// vehicleTransferSlots 返回漏斗可搬运的载具槽位数；普通船/矿车返回 0。
// 箱子船/箱子矿车使用 27 格，漏斗矿车使用 5 格。
func vehicleTransferSlots(itemName string) int {
	name := strings.TrimPrefix(itemName, "minecraft:")
	if name == "hopper_minecart" {
		return hopperSlots
	}
	if vehicleHasStorage(name) {
		return 27
	}
	return 0
}

func vehicleSpec(itemName string) (vehicleKind, bool) {
	name := strings.TrimPrefix(itemName, "minecraft:")
	switch {
	case strings.HasSuffix(name, "_boat"), strings.HasSuffix(name, "_chest_boat"),
		strings.HasSuffix(name, "_raft"), strings.HasSuffix(name, "_chest_raft"):
		return vehicleBoat, true
	case name == "minecart" || strings.HasSuffix(name, "_minecart"):
		return vehicleMinecart, true
	default:
		return 0, false
	}
}

func vehicleEntityName(itemName string) string {
	return strings.TrimPrefix(itemName, "minecraft:")
}

func (s *Server) vehicleTypeID(name string) (int32, bool) {
	s.vehicleTypeMu.Lock()
	defer s.vehicleTypeMu.Unlock()
	if s.vehicleTypeIDs == nil {
		s.vehicleTypeIDs = make(map[string]int32)
	}
	if id, ok := s.vehicleTypeIDs[name]; ok {
		return id, id != 0
	}
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:"+name)
	if !ok {
		s.vehicleTypeIDs[name] = 0
		return 0, false
	}
	s.vehicleTypeIDs[name] = id
	return id, true
}

func vehicleBox(v *vehicle) world.Box {
	// 原版实体尺寸：船 1.375×0.5625，矿车 0.98×0.7。
	width, height := 1.0, 0.6
	if v != nil {
		switch v.Kind {
		case vehicleBoat:
			width, height = 1.375, 0.5625
		case vehicleMinecart:
			width, height = 0.98, 0.7
		}
	}
	half := width / 2
	return world.Box{MinX: v.X - half, MinY: v.Y, MinZ: v.Z - half, MaxX: v.X + half, MaxY: v.Y + height, MaxZ: v.Z + half}
}

// f26VehicleBoxesOverlap 报告两个轴对齐碰撞盒是否相交（相触不算）。
func f26VehicleBoxesOverlap(a, b world.Box) bool {
	return a.MinX < b.MaxX && a.MaxX > b.MinX &&
		a.MinY < b.MaxY && a.MaxY > b.MinY &&
		a.MinZ < b.MaxZ && a.MaxZ > b.MinZ
}

// f26VehiclePushOffset 返回原版 Entity.push 的水平位移：以两个实体中心
// 差的较大分量开方归一化，单次最多推 0.05 格；中心重合时不推。
func f26VehiclePushOffset(fromX, fromZ, toX, toZ float64) (dx, dz float64) {
	dx, dz = toX-fromX, toZ-fromZ
	distance := math.Max(math.Abs(dx), math.Abs(dz))
	if distance < 0.01 {
		return 0, 0
	}
	distance = math.Sqrt(distance)
	dx, dz = dx/distance, dz/distance
	scale := 1 / distance
	if scale > 1 {
		scale = 1
	}
	return dx * scale * 0.05, dz * scale * 0.05
}

// boatForwardInput 返回乘客划桨输入的前进分量：bit0 前进、bit1 后退；
// 没有乘客或未按键时为 0。
func boatForwardInput(v *vehicle) float64 {
	if v.Passenger == nil {
		return 0
	}
	input := v.Passenger.vehicleInput.Load()
	forward := float64(0)
	if input&1 != 0 {
		forward++
	}
	if input&2 != 0 {
		forward--
	}
	return forward
}

func (s *Server) vehicleAddPacket(v *vehicle) []byte {
	return protocol.EncodeAddEntity(v.ID, v.UUID, v.TypeID, v.X, v.Y, v.Z, v.VelX, v.VelY, v.VelZ, v.Yaw, v.Pitch)
}

// paddlePackets 返回船左右桨状态变化的元数据包（索引 11/12 是
// VehicleEntity 字段之后的 AbstractBoat.DATA_ID_PADDLE_LEFT/RIGHT）。
func paddlePackets(id int32, left, right bool) [][]byte {
	return [][]byte{
		protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataBoatPaddleLeftIndex, left),
		protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataBoatPaddleRightIndex, right),
	}
}

// broadcastPaddles 向附近玩家同步船桨动画状态（位置快照在 entityMu 内取得）。
func (s *Server) broadcastPaddles(dim world.Dimension, id int32, x, z float64, left, right bool) {
	for _, packet := range paddlePackets(id, left, right) {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
}

// spawnVehicleEntity 创建载具实体并广播 Add Entity；同一位置已有载具或
// 注册表缺少实体类型时返回 nil。owner 非 nil 时也会直接收到生成包
// （玩家自身不在附近跟踪结果里）。玩家放置与发射器共用该路径。
func (s *Server) spawnVehicleEntity(dim world.Dimension, name string, kind vehicleKind, x, y, z float64, yaw float32, owner *session) *vehicle {
	if s == nil || !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) || !finiteFloat(float64(yaw)) {
		return nil
	}
	typeID, ok := s.vehicleTypeID(vehicleEntityName(name))
	if !ok {
		return nil
	}
	v := &vehicle{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), TypeID: typeID,
		Kind: kind, ItemName: name, Dim: dim, X: x, Y: y, Z: z, Yaw: yaw,
	}
	if slots := vehicleTransferSlots(name); slots > 0 {
		v.Storage = make([]item.Stack, slots)
	}
	// 入表前构造生成包；入表后载具物理可能并发修改坐标。
	add := s.vehicleAddPacket(v)
	s.entityMu.Lock()
	// 同一位置已有载具时不再叠加（原版实体放置会先检查碰撞体积）。
	for _, other := range s.vehicles {
		if other.Dim == dim && math.Hypot(other.X-x, other.Z-z) < 0.75 && math.Abs(other.Y-y) < 0.75 {
			s.entityMu.Unlock()
			return nil
		}
	}
	if s.vehicles == nil {
		s.vehicles = make(map[int32]*vehicle)
	}
	s.vehicles[v.ID] = v
	targets := s.markTrackedNearbyLocked(dim, x, z, owner, v.ID)
	s.entityMu.Unlock()
	for _, target := range targets {
		target.tryWrite(add)
	}
	if owner != nil {
		owner.tryWrite(add)
	}
	return v
}

// tryPlaceVehicleItem 处理船/矿车物品右键。成功时消耗物品并返回 true。
func (s *Server) tryPlaceVehicleItem(player *session, w *world.World, dim world.Dimension, name string, use protocol.UseItemOn) bool {
	if s == nil || player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) || player.dimensionID() != dim {
		return false
	}
	kind, ok := vehicleSpec(name)
	if !ok {
		return false
	}
	clicked := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	clickedName, _ := s.blockNameOf(clicked)
	x, y, z := float64(use.X)+0.5, float64(use.Y)+0.1, float64(use.Z)+0.5
	switch kind {
	case vehicleBoat:
		if !isWaterState(clicked) {
			// 允许对着水面旁边的方块放置，但目标格必须是水。
			if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
				return false
			}
			offset := blockFaceOffsets[use.Direction]
			if !isWaterState(w.BlockAtNoLoad(use.X+offset[0], use.Y+offset[1], use.Z+offset[2])) {
				return false
			}
			x, y, z = float64(use.X+offset[0])+0.5, float64(use.Y+offset[1])+0.1, float64(use.Z+offset[2])+0.5
		}
	case vehicleMinecart:
		if !strings.Contains(clickedName, "rail") {
			return false
		}
		y = float64(use.Y) + 0.0625
	}
	itemName := name
	if !strings.Contains(itemName, ":") {
		itemName = "minecraft:" + itemName
	}
	expectedID, _ := registry.ItemID(itemName)
	slot := player.selectedHotbarSlot()
	if !s.consumeItemMatching(player, slot, expectedID) {
		return false
	}
	if s.spawnVehicleEntity(dim, name, kind, x, y, z, 0, player) == nil {
		if player.gameModeID() != uint8(config.GameModeCreative) && expectedID != 0 {
			s.givePlayerItem(player, item.Stack{ItemID: expectedID, Count: 1})
		}
		return false
	}
	return true
}

// tryOpenVehicleContainer 打开箱子船/箱子矿车库存。其他载具返回 false，
// 由骑乘逻辑处理。
func (s *Server) tryOpenVehicleContainer(player *session, vehicleID int32) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.connContainer() != nil || player.getOpenCraft() != nil {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	v := s.vehicles[vehicleID]
	if v == nil || len(v.Storage) == 0 || v.Dim != player.dimensionID() ||
		math.Hypot(px-v.X, pz-v.Z) > playerEntityInteractionRange(player) || math.Abs(py-v.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	title := "Chest Boat"
	if strings.Contains(v.ItemName, "chest_minecart") {
		title = "Chest Minecart"
	}
	dim := v.Dim
	storage := append([]item.Stack(nil), v.Storage...)
	s.entityMu.Unlock()

	def := &containerDef{Slots: len(storage), Title: title}
	if menu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:generic_9x3"); ok {
		def.MenuType = menu
	}
	container := s.registerEntityViewer(dim, vehicleID, def, storage, nil, v, player)
	if container.def == nil || container.def.MenuType == 0 {
		container.mu.Lock()
		delete(container.viewers, player)
		container.mu.Unlock()
		return false
	}
	player.setConnContainer(container)
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, container.def.MenuType, container.def.Title)); err != nil {
		container.mu.Lock()
		delete(container.viewers, player)
		container.mu.Unlock()
		player.setConnContainer(nil)
		return true
	}
	s.sendContainerContent(player, container)
	return true
}

// tryChestedMobInteraction 处理箱子驴/骡/羊驼的箱子交互：潜行右键已装备
// 箱子时打开骑乘容器窗口；未潜行时手持箱子可装备箱子。非潜行右键由
// tryPigInteraction 走骑乘路径。
// 对照 1.21.11 AbstractChestedHorse.mobInteract / AbstractHorse.mobInteract：
// 潜行(tamed + isSecondaryUseActive)时 openCustomInventoryScreen；否则食物
// 优先，再处理箱子物品并最终 doPlayerRide。此处按需求只对已装备箱子的
// 驴/骡/羊驼打开窗口。
func (s *Server) tryChestedMobInteraction(player *session, targetID int32, hand int32) bool {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if hand == 1 {
		handSlot = item.SlotOffhand
	}
	held := player.inventory.Get(handSlot)
	px, py, pz, _, _ := player.playerPosition()

	s.entityMu.Lock()
	m := s.mobs[targetID]
	if m == nil || m.Dead || !mobHasChestKind(m.Kind) || m.Baby || !m.Tamed ||
		m.Dim != player.dimensionID() ||
		math.Hypot(px-m.X, pz-m.Z) > playerEntityInteractionRange(player) || math.Abs(py-m.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	if player.sneaking {
		if !m.Chest {
			s.entityMu.Unlock()
			return false
		}
		id := m.ID
		s.entityMu.Unlock()
		return s.openChestedMobContainer(player, id)
	}
	if m.Chest || !isItem(held, "minecraft:chest") {
		s.entityMu.Unlock()
		return false
	}
	s.entityMu.Unlock()

	// 原版 ItemStack.consume：先原子消耗箱子再挂载，并发失败时返还。
	if !s.consumeItemMatching(player, handSlot, held.ItemID) {
		return false
	}
	s.entityMu.Lock()
	m = s.mobs[targetID]
	if m == nil || m.Dead || !mobHasChestKind(m.Kind) || m.Baby || !m.Tamed || m.Chest ||
		m.Dim != player.dimensionID() {
		s.entityMu.Unlock()
		if player.gameModeID() != uint8(config.GameModeCreative) {
			refund := held
			refund.Count = 1
			s.givePlayerItem(player, refund)
		}
		return false
	}
	m.Chest = true
	m.Storage = make([]item.Stack, mobChestStorageSlots(m))
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	s.entityMu.Unlock()

	s.broadcastToNearby(dim, protocol.EncodeEntityMetadataBool(
		id, protocol.EntityMetadataChestedHorseChestIndex, true), x, z, s.playerSnapshot())
	return true
}

// openChestedMobContainer 打开箱子驴/骡/羊驼的 HorseInventoryMenu。
// 菜单槽位为 [鞍, body 装备, 3 × columns 库存, 36 玩家物品栏]；
// 1.21.11 使用 Mount Screen Open（0x28）而不是通用 Open Screen。
func (s *Server) openChestedMobContainer(player *session, mobID int32) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.connContainer() != nil || player.getOpenCraft() != nil {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[mobID]
	if m == nil || m.Dead || !mobHasChestKind(m.Kind) || !m.Tamed || m.Baby || !m.Chest ||
		m.Dim != player.dimensionID() ||
		math.Hypot(px-m.X, pz-m.Z) > playerEntityInteractionRange(player) || math.Abs(py-m.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	columns := mobChestColumns(m)
	if columns <= 0 {
		s.entityMu.Unlock()
		return false
	}
	storageSlots := columns * 3
	storage := make([]item.Stack, storageSlots)
	copy(storage, m.Storage)
	body := m.Equipment[protocol.EquipmentBody]
	saddle := item.Empty()
	if m.Saddle {
		if stack, err := item.FromName("minecraft:saddle", 1); err == nil {
			saddle = stack
		}
	}
	dim := m.Dim
	s.entityMu.Unlock()

	// HorseInventoryMenu：2 个装备槽 + 库存 + 玩家物品栏。
	slots := make([]item.Stack, 0, 2+storageSlots)
	slots = append(slots, saddle, body)
	slots = append(slots, storage...)
	def := &containerDef{Slots: storageSlots}
	container := s.registerEntityViewer(dim, mobID, def, slots, m, nil, player)
	player.setConnContainer(container)
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeMountScreenOpen(
		player.windowID, int32(columns), mobID)); err != nil {
		container.mu.Lock()
		delete(container.viewers, player)
		container.mu.Unlock()
		player.setConnContainer(nil)
		return true
	}
	s.sendContainerContent(player, container)
	return true
}

// tryFuelFurnaceMinecart 处理给熔炉矿车添加燃料。原版使用
// minecraft:furnace_minecart_fuel 标签，每件 +3600 tick，上限 32000；
// 推力方向为“从玩家指向矿车”的水平单位向量。
func (s *Server) tryFuelFurnaceMinecart(player *session, vehicleID int32, hand int32) bool {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	slot := player.selectedHotbarSlot()
	if hand == 1 {
		slot = item.SlotOffhand
	}
	held := player.inventory.Get(slot)
	if held.IsEmpty() || !registry.ItemInTag("minecraft:furnace_minecart_fuel", held.ItemID) {
		return false
	}
	px, py, pz, yaw, _ := player.playerPosition()
	s.entityMu.Lock()
	v := s.vehicles[vehicleID]
	if v == nil || v.ItemName != "minecraft:furnace_minecart" || v.Dim != player.dimensionID() ||
		math.Hypot(px-v.X, pz-v.Z) > playerEntityInteractionRange(player) || math.Abs(py-v.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	if v.Fuel+furnaceMinecartFuelTicks > furnaceMinecartMaxFuel {
		s.entityMu.Unlock()
		return false
	}
	s.entityMu.Unlock()
	if !s.consumeItemMatching(player, slot, held.ItemID) {
		return false
	}
	s.entityMu.Lock()
	v = s.vehicles[vehicleID]
	if v == nil || v.ItemName != "minecraft:furnace_minecart" || v.Dim != player.dimensionID() ||
		v.Fuel+furnaceMinecartFuelTicks > furnaceMinecartMaxFuel {
		s.entityMu.Unlock()
		if player.gameModeID() != uint8(config.GameModeCreative) {
			refund := held
			refund.Count = 1
			s.givePlayerItem(player, refund)
		}
		return false
	}
	v.Fuel += furnaceMinecartFuelTicks
	dx, dz := v.X-px, v.Z-pz
	if math.Hypot(dx, dz) < 1e-4 {
		angle := float64(yaw) * math.Pi / 180
		dx, dz = -math.Sin(angle), math.Cos(angle)
	}
	if length := math.Hypot(dx, dz); length > 1e-4 {
		v.PushX, v.PushZ = dx/length, dz/length
	}
	s.entityMu.Unlock()
	return true
}

// tryMountVehicle 处理右键载具；成功返回 true。普通船允许两名玩家
// （AbstractBoat.getMaxPassengers=2），箱子船与矿车只有一名乘客。
func (s *Server) tryMountVehicle(player *session, vehicleID int32) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.mountedVehicle.Load() != 0 {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	v := s.vehicles[vehicleID]
	if v == nil || v.Dim != player.dimensionID() ||
		math.Hypot(px-v.X, pz-v.Z) > playerEntityInteractionRange(player) || math.Abs(py-v.Y) > 3 {
		s.entityMu.Unlock()
		return false
	}
	seat := f26VehicleAddPassenger(v, player)
	if seat < 0 {
		s.entityMu.Unlock()
		return false
	}
	player.mountedVehicle.Store(v.ID)
	player.vehicleInput.Store(0)
	id, dim, bx, bz, yaw := v.ID, v.Dim, v.X, v.Z, v.Yaw
	x, y, z := f26VehicleSeatPosition(v, seat)
	ids := f26VehiclePassengerIDs(v)
	s.entityMu.Unlock()
	player.setPlayerPosition(x, y, z, yaw, player.pitchOrZero())
	packet := protocol.EncodeSetPassengers(id, ids)
	player.tryWrite(packet)
	s.broadcastToNearby(dim, packet, bx, bz, s.playerSnapshot())
	return true
}

func (s *session) pitchOrZero() float32 {
	_, _, _, _, pitch := s.playerPosition()
	return pitch
}

// dismountMob 让玩家离开可骑乘生物；不是该生物的乘客时返回 false。
// 乘客列表移除后顺序随之前移，所有仍在座上的乘客都要重新定位到新座位；
// 主骑手离开时后座成为新的主骑手（原版乘客列表顺序）。
func (s *Server) dismountMob(player *session, id int32) bool {
	s.entityMu.Lock()
	m := s.mobs[id]
	if m == nil || !m.removePassenger(player) {
		s.entityMu.Unlock()
		return false
	}
	dim, x, y, z, yaw := m.Dim, m.X, m.Y, m.Z, m.Yaw
	var seats [mobMaxPassengerSlots]*session
	var seatPos [mobMaxPassengerSlots][3]float64
	for i, passenger := range mobPassengerSlots(m) {
		if passenger == nil {
			continue
		}
		seats[i] = passenger
		seatPos[i][0], seatPos[i][1], seatPos[i][2] = mobSeatPosition(m, i)
	}
	ids := mobPassengerIDs(m)
	dismountY := y + 0.7
	if m.Kind == mobHappyGhast {
		// 原版 HappyGhast.getDismountLocationForPassenger 返回包围盒顶面。
		dismountY = y + f24GhastSeatHeight
	}
	s.entityMu.Unlock()

	player.setPlayerPosition(x, dismountY, z, yaw, 0)
	player.resyncPosition()
	for i, passenger := range seats {
		if passenger != nil {
			passenger.setPlayerPosition(seatPos[i][0], seatPos[i][1], seatPos[i][2], yaw, 0)
		}
	}
	packet := protocol.EncodeSetPassengers(id, ids)
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return true
}

// clearMobPassenger 在玩家死亡/断线时清理可骑乘生物的座位；乘客列表
// 移除后同样把后续乘客前移并重新定位。
func (s *Server) clearMobPassenger(player *session, id int32) bool {
	s.entityMu.Lock()
	m := s.mobs[id]
	if m == nil || !m.removePassenger(player) {
		s.entityMu.Unlock()
		return false
	}
	dim, x, z, yaw := m.Dim, m.X, m.Z, m.Yaw
	var seats [mobMaxPassengerSlots]*session
	var seatPos [mobMaxPassengerSlots][3]float64
	for i, passenger := range mobPassengerSlots(m) {
		if passenger == nil {
			continue
		}
		seats[i] = passenger
		seatPos[i][0], seatPos[i][1], seatPos[i][2] = mobSeatPosition(m, i)
	}
	ids := mobPassengerIDs(m)
	s.entityMu.Unlock()
	for i, passenger := range seats {
		if passenger != nil {
			passenger.setPlayerPosition(seatPos[i][0], seatPos[i][1], seatPos[i][2], yaw, 0)
		}
	}
	packet := protocol.EncodeSetPassengers(id, ids)
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return true
}

// clearVehiclePassenger 在玩家死亡/断开时清理座位，但不向已断开的客户端
// 发送回拉包；载具本身保留，其他乘客与旁观玩家会收到更新后的
// Set Passengers。肩乘鹦鹉同样在死亡/断线时放回世界（原版
// ServerPlayer.die 与退出存档都会处理肩部实体），因此这里一并清理。
func (s *Server) clearVehiclePassenger(player *session) {
	s.dismountShoulderParrots(player)
	id := player.mountedVehicle.Swap(0)
	if id == 0 {
		return
	}
	player.vehicleInput.Store(0)
	if s.clearMobPassenger(player, id) {
		return
	}
	s.entityMu.Lock()
	v := s.vehicles[id]
	var dim world.Dimension
	var x, z float64
	var yaw, pitch float32
	var remaining [2]*session
	var seatPos [2][3]float64
	var ids []int32
	wasDriver, removed := false, false
	if v != nil {
		dim, x, z, yaw, pitch = v.Dim, v.X, v.Z, v.Yaw, v.Pitch
		wasDriver = v.Passenger == player
		removed = f26VehicleRemovePassenger(v, player)
		if removed {
			for i, passenger := range f26VehiclePassengers(v) {
				if passenger == nil {
					continue
				}
				remaining[i] = passenger
				seatPos[i][0], seatPos[i][1], seatPos[i][2] = f26VehicleSeatPosition(v, i)
			}
			ids = f26VehiclePassengerIDs(v)
			if wasDriver {
				v.PaddleLeft, v.PaddleRight = false, false
			}
		}
	}
	s.entityMu.Unlock()
	if v == nil || !removed {
		return
	}
	if wasDriver {
		s.broadcastPaddles(dim, id, x, z, false, false)
	}
	for i, passenger := range remaining {
		if passenger != nil {
			passenger.setPlayerPosition(seatPos[i][0], seatPos[i][1], seatPos[i][2], yaw, pitch)
		}
	}
	packet := protocol.EncodeSetPassengers(id, ids)
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
}

// dismountVehicle 让玩家离开载具并同步 Set Passengers；主乘客离开后后座
// 乘客前移并重新定位（原版乘客列表顺序）。
func (s *Server) dismountVehicle(player *session) {
	id := player.mountedVehicle.Swap(0)
	player.resetMovementState()
	if id == 0 {
		return
	}
	player.vehicleInput.Store(0)
	if s.dismountMob(player, id) {
		return
	}
	s.entityMu.Lock()
	v := s.vehicles[id]
	var dim world.Dimension
	var x, y, z float64
	var yaw float32
	var remaining [2]*session
	var seatPos [2][3]float64
	var ids []int32
	wasDriver, removed := false, false
	if v != nil {
		dim, x, y, z, yaw = v.Dim, v.X, v.Y, v.Z, v.Yaw
		wasDriver = v.Passenger == player
		removed = f26VehicleRemovePassenger(v, player)
		if removed {
			for i, passenger := range f26VehiclePassengers(v) {
				if passenger == nil {
					continue
				}
				remaining[i] = passenger
				seatPos[i][0], seatPos[i][1], seatPos[i][2] = f26VehicleSeatPosition(v, i)
			}
			ids = f26VehiclePassengerIDs(v)
			if wasDriver {
				v.PaddleLeft, v.PaddleRight = false, false
			}
		}
	}
	s.entityMu.Unlock()
	if v == nil || !removed {
		return
	}
	if wasDriver {
		s.broadcastPaddles(dim, id, x, z, false, false)
	}
	player.setPlayerPosition(x, y+0.7, z, yaw, 0)
	player.resyncPosition()
	for i, passenger := range remaining {
		if passenger != nil {
			passenger.setPlayerPosition(seatPos[i][0], seatPos[i][1], seatPos[i][2], yaw, 0)
		}
	}
	packet := protocol.EncodeSetPassengers(id, ids)
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
}

// damageVehiclesInExplosion 结算爆炸对船/矿车的伤害：按距离衰减累加
// VehicleEntity.DATA_ID_DAMAGE，超过 40 点时摧毁并下船、广播 Set Passengers
// 清空与 Remove Entities，最后按战利品规则掉落载具与库存。
func (s *Server) damageVehiclesInExplosion(dim world.Dimension, x, y, z float64, radius, power float32) {
	type destroyedVehicle struct {
		id        int32
		x, y, z   float64
		itemName  string
		storage   []item.Stack
		passenger [2]*session
	}
	var destroyed []destroyedVehicle
	damageRadius := float64(radius)
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(damageRadius) || !finiteFloat(float64(power)) ||
		damageRadius <= 0 || power <= 0 {
		return
	}
	s.entityMu.Lock()
	for id, v := range s.vehicles {
		if v == nil || v.Dim != dim {
			continue
		}
		distance := math.Hypot(math.Hypot(v.X-x, v.Y+0.5-y), v.Z-z)
		if distance >= damageRadius {
			continue
		}
		v.Damage += float32(1-distance/damageRadius) * power * f26VehicleDestroyDamage
		if v.Damage < f26VehicleDestroyDamage {
			continue
		}
		passengers := f26VehiclePassengers(v)
		for _, passenger := range passengers {
			if passenger != nil {
				passenger.mountedVehicle.Store(0)
				passenger.vehicleInput.Store(0)
			}
		}
		v.Passenger, v.Passenger2 = nil, nil
		destroyed = append(destroyed, destroyedVehicle{
			id: id, x: v.X, y: v.Y, z: v.Z, itemName: v.ItemName,
			storage: append([]item.Stack(nil), v.Storage...), passenger: passengers,
		})
		delete(s.vehicles, id)
	}
	s.entityMu.Unlock()
	for _, gone := range destroyed {
		s.closeEntityContainer(dim, gone.id)
		hadPassenger := false
		for _, passenger := range gone.passenger {
			if passenger == nil {
				continue
			}
			hadPassenger = true
			passenger.setPlayerPosition(gone.x, gone.y+0.7, gone.z, passenger.pitchOrZero(), 0)
			passenger.resetMovementState()
			passenger.resyncPosition()
		}
		if hadPassenger {
			s.broadcastToNearby(dim, protocol.EncodeSetPassengers(gone.id, nil), gone.x, gone.z, s.playerSnapshot())
		}
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities([]int32{gone.id}), gone.x, gone.z, s.playerSnapshot())
		if s.rules.doEntityDrops.Load() {
			if base, err := item.FromName(gone.itemName, 1); err == nil {
				s.spawnItem(dim, base, gone.x, gone.y+0.5, gone.z, 0, 0.1, 0, itemPickupDelayPlayer)
			}
			for _, stack := range gone.storage {
				if stack.IsEmpty() {
					continue
				}
				s.spawnItem(dim, stack, gone.x, gone.y+0.5, gone.z, 0, 0.1, 0, itemPickupDelayPlayer)
			}
		}
	}
}

// tryAttackVehicle 处理攻击载具：按原版 VehicleEntity.hurtServer 累加
// 伤害（每次攻击 ×10，超过 40 点摧毁）；创造模式攻击直接移除且不掉落。
// 返回 true 表示目标确实是载具（后续不再按生物/玩家处理）。
func (s *Server) tryAttackVehicle(player *session, targetID int32) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	v := s.vehicles[targetID]
	if v == nil || v.Dim != player.dimensionID() ||
		!attackInReach(player, px, py, pz, v.X, v.Y, v.Z) {
		s.entityMu.Unlock()
		return false
	}
	// 只有确认目标是载具后才消耗攻击蓄力；否则 handleAttack 继续走生物/
	// 玩家路径时会看到已被清零的蓄力，导致所有近战伤害被削弱。
	hitDamage := f26VehicleHitDamage(player)
	v.Damage += hitDamage * 10
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	if !creative && v.Damage <= f26VehicleDestroyDamage {
		s.entityMu.Unlock()
		return true
	}
	passengers := f26VehiclePassengers(v)
	for _, passenger := range passengers {
		if passenger != nil {
			passenger.mountedVehicle.Store(0)
			passenger.vehicleInput.Store(0)
		}
	}
	v.Passenger, v.Passenger2 = nil, nil
	dim, x, y, z := v.Dim, v.X, v.Y, v.Z
	itemName := v.ItemName
	storage := append([]item.Stack(nil), v.Storage...)
	delete(s.vehicles, targetID)
	s.entityMu.Unlock()

	// 载具被移除后必须先解除乘客关系，再广播 Remove Entities；否则客户端
	// 会继续把玩家渲染在已删除的载具上。
	s.closeEntityContainer(dim, targetID)
	hadPassenger := false
	for _, passenger := range passengers {
		if passenger == nil {
			continue
		}
		hadPassenger = true
		passenger.setPlayerPosition(x, y+0.7, z, passenger.pitchOrZero(), 0)
		passenger.resetMovementState()
		passenger.resyncPosition()
	}
	if hadPassenger {
		s.broadcastToNearby(dim, protocol.EncodeSetPassengers(targetID, nil), x, z, s.playerSnapshot())
	}
	remove := protocol.EncodeRemoveEntities([]int32{targetID})
	s.broadcastToNearby(dim, remove, x, z, s.playerSnapshot())
	// 创造模式攻击使用 Entity.discard 语义：移除实体但不掉落载具与库存。
	if !creative && s.rules.doEntityDrops.Load() {
		base, err := item.FromName(itemName, 1)
		if err == nil {
			s.spawnItem(dim, base, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
		for _, stack := range storage {
			if stack.IsEmpty() {
				continue
			}
			s.spawnItem(dim, stack, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
	}
	return true
}

const maxJumpingMountRise = 5.5

// rideableMobMaxRise 返回可骑乘生物允许的腾空上升上限与飞行豁免标记。
func rideableMobMaxRise(kind mobKind) (maxRise float64, canFly bool) {
	switch kind {
	case mobHappyGhast:
		return 0, true
	case mobHorse, mobDonkey, mobMule, mobSkeletonHorse, mobZombieHorse, mobCamel:
		return maxJumpingMountRise, false
	default:
		return maxJumpRise, false
	}
}

// acceptVehicleRise 校验非飞行载具/坐骑的悬空上升与悬停，防止借载具绕过防飞行校验。
// 仅由驾驶者会话读循环调用。
func (s *session) acceptVehicleRise(w *world.World, prevX, prevY, x, y, z, maxRise float64, canFly bool) bool {
	if canFly {
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	if feetInWater(w, x, y, z) || feetInWater(w, prevX, prevY, z) || feetInBubbleColumn(w, x, y, z) {
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	if supportedAt(w, x, y, z) {
		s.airRise = 0
		s.airHoverTicks = 0
		return true
	}
	deltaY := y - prevY
	if math.Abs(deltaY) <= hoverVerticalEpsilon {
		s.airHoverTicks++
		if s.airHoverTicks > hoverMaxTicks {
			return false
		}
	} else if deltaY < -hoverVerticalEpsilon {
		s.airHoverTicks = 0
	}
	if deltaY > 0 {
		s.airRise += deltaY
		if s.airRise > maxRise {
			return false
		}
	}
	return true
}

// handleMoveVehicle 处理客户端载具位置包：服务端接受座位载具的位置并由
// 骑手同步给附近玩家；玩家实体位置跟随载具。
func (s *Server) handleMoveVehicle(player *session, move protocol.MoveVehicle) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	id := player.mountedVehicle.Load()
	if id == 0 || !finitePose(move.X, move.Y, move.Z, move.Yaw, move.Pitch) || !validPlayerY(move.Y) {
		return
	}
	if !s.insideBorder(move.X, move.Z) {
		player.resyncPosition()
		return
	}
	now := time.Now()
	w := player.playerWorld()
	if w == nil {
		return
	}
	s.entityMu.Lock()
	v := s.vehicles[id]
	if v == nil {
		// 猪/马/骆驼等可骑乘生物：客户端同样用 Move Vehicle 包控制。
		m := s.mobs[id]
		if m == nil || m.Passenger != player || !isRideableMob(m.Kind) ||
			m.Dim != player.dimensionID() {
			s.entityMu.Unlock()
			return
		}
		if m.Kind == mobHappyGhast {
			// 只有成年且 body 槽装备挽具的快乐恶魂接受骑手的 Move Vehicle；
			// 未装挽具/幼年个体的残留座位不能驱动飞行。
			if !f24GhastRideable(m) {
				s.entityMu.Unlock()
				return
			}
		} else if mobRequiresSaddle(m.Kind) && !m.Saddle {
			s.entityMu.Unlock()
			return
		}
		maxRise, canFly := rideableMobMaxRise(m.Kind)
		if !player.vehicleMoveWithinLimit(move.X, move.Y, move.Z, m.X, m.Y, m.Z, now) ||
			!positionClearHeight(w, move.X, move.Y, move.Z, 0.9) ||
			!player.acceptVehicleRise(w, m.X, m.Y, move.X, move.Y, move.Z, maxRise, canFly) {
			s.entityMu.Unlock()
			player.resyncPosition()
			return
		}
		m.X, m.Y, m.Z, m.Yaw, m.Pitch = move.X, move.Y, move.Z, move.Yaw, move.Pitch
		dim, x, z := m.Dim, m.X, m.Z
		var riders [mobMaxPassengerSlots]*session
		var seatPos [mobMaxPassengerSlots][3]float64
		for i, passenger := range mobPassengerSlots(m) {
			if passenger == nil {
				continue
			}
			riders[i] = passenger
			seatPos[i][0], seatPos[i][1], seatPos[i][2] = mobSeatPosition(m, i)
		}
		s.entityMu.Unlock()
		// 仅更新当前驾驶者会话的 lastMoveTime，避免跨 goroutine 写入其他乘客字段造成数据竞争。
		player.lastMoveTime = now
		for i, rider := range riders {
			if rider != nil {
				rider.setPlayerPosition(seatPos[i][0], seatPos[i][1], seatPos[i][2], move.Yaw, move.Pitch)
			}
		}
		s.broadcastToNearby(dim, protocol.EncodeMoveVehicle(move.X, move.Y, move.Z, move.Yaw, move.Pitch), x, z, s.playerSnapshot())
		return
	}
	if v.Passenger != player || v.Dim != player.dimensionID() {
		s.entityMu.Unlock()
		return
	}
	// 基本防作弊：按实际经过时间折算速度上限（不强制下限 1 tick），并校验碰撞与防飞行。
	collisionHeight := 0.7
	if v.Kind == vehicleBoat {
		collisionHeight = 0.56
	}
	if !player.vehicleMoveWithinLimit(move.X, move.Y, move.Z, v.X, v.Y, v.Z, now) ||
		!positionClearHeight(w, move.X, move.Y, move.Z, collisionHeight) ||
		!player.acceptVehicleRise(w, v.X, v.Y, move.X, move.Y, move.Z, maxJumpRise, false) {
		s.entityMu.Unlock()
		player.resyncPosition()
		return
	}
	v.X, v.Y, v.Z, v.Yaw, v.Pitch = move.X, move.Y, move.Z, move.Yaw, move.Pitch
	v.OnGround = move.OnGround
	dim, x, z := v.Dim, v.X, v.Z
	var riders [2]*session
	var seats [2][3]float64
	for seat, passenger := range f26VehiclePassengers(v) {
		if passenger == nil {
			continue
		}
		riders[seat] = passenger
		seats[seat][0], seats[seat][1], seats[seat][2] = f26VehicleSeatPosition(v, seat)
	}
	s.entityMu.Unlock()
	// 仅更新当前驾驶者会话的 lastMoveTime，避免跨 goroutine 写入其他乘客字段造成数据竞争。
	player.lastMoveTime = now
	for seat, rider := range riders {
		if rider == nil {
			continue
		}
		rider.setPlayerPosition(seats[seat][0], seats[seat][1], seats[seat][2], move.Yaw, move.Pitch)
	}
	s.broadcastToNearby(dim, protocol.EncodeMoveVehicle(move.X, move.Y, move.Z, move.Yaw, move.Pitch), x, z, s.playerSnapshot())
}

func (s *session) vehicleMoveWithinLimit(x, y, z, prevX, prevY, prevZ float64, now time.Time) bool {
	dx, dy, dz := x-prevX, y-prevY, z-prevZ
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance > maxMoveDistance {
		return false
	}
	if distance <= 1e-6 {
		return true
	}
	elapsedTicks := 1.0
	if !s.lastMoveTime.IsZero() {
		elapsedTicks = now.Sub(s.lastMoveTime).Seconds() * 20
		if elapsedTicks < 0 {
			elapsedTicks = 0
		} else if elapsedTicks > moveTicksReset {
			elapsedTicks = 1
		}
	}
	var allowed float64
	if elapsedTicks < 1 {
		allowed = moveSpeedPerTick * elapsedTicks
	} else {
		allowed = moveSpeedPerTick * math.Sqrt(elapsedTicks)
	}
	return distance <= allowed
}

// handlePaddleBoat 记录划桨输入；实际推进由 tickVehicles 的简化物理执行。
// 1.21.11 ServerboundPaddleBoatPacket 不带 entity ID，船由玩家当前骑乘的
// 载具定位（mountedVehicle）。
func (s *Server) handlePaddleBoat(player *session, left, right bool) {
	entityID := player.mountedVehicle.Load()
	if entityID == 0 {
		return
	}
	s.entityMu.Lock()
	v := s.vehicles[entityID]
	if v == nil || v.Passenger != player || v.Kind != vehicleBoat {
		s.entityMu.Unlock()
		return
	}
	changed := v.PaddleLeft != left || v.PaddleRight != right
	v.PaddleLeft, v.PaddleRight = left, right
	if left && !right {
		v.Yaw -= 4
	} else if right && !left {
		v.Yaw += 4
	}
	dim, x, z := v.Dim, v.X, v.Z
	s.entityMu.Unlock()
	if changed {
		// 船桨动画是实体元数据，客户端据此摆动手臂/桨。
		s.broadcastPaddles(dim, entityID, x, z, left, right)
	}
}

// railInfo 是矿车下方铁轨的方向/动力信息。
type railInfo struct {
	baseY   int
	shape   string
	name    string
	powered bool
}

func (s *Server) minecartRailAt(w *world.World, v *vehicle) (railInfo, bool) {
	x, z := int(math.Floor(v.X)), int(math.Floor(v.Z))
	baseY := int(math.Floor(v.Y))
	// 矿车在坡道顶端跨入下一格时，目标平轨位于脚部方块的上方一格；
	// 从高处平轨进入下坡时，坡道铁轨位于下方一格。仅在 OnGround 时
	// 向上下各探测一格，避免下落中的矿车被半空铁轨“吸住”。
	levels := [3]int{baseY, baseY + 1, baseY - 1}
	count := 1
	if v.OnGround {
		count = len(levels)
	}
	railTable := r1704RailTable()
	for i := 0; i < count; i++ {
		y := levels[i]
		state := w.BlockAtNoLoad(x, y, z)
		if state == world.AirBlock {
			continue
		}
		e := railTable[state]
		if !e.valid {
			continue
		}
		shape := ""
		if int(e.shape) < len(r1704RailShapeNames) {
			shape = r1704RailShapeNames[e.shape]
		}
		return railInfo{
			baseY:   y,
			shape:   shape,
			name:    e.name,
			powered: e.powered,
		}, true
	}
	return railInfo{}, false
}

// railAxis 表示矿车轨道的运动轴。
type railAxis uint8

const (
	railAxisX railAxis = iota
	railAxisZ
)

const (
	minecartMaxSpeed         = 0.8
	minecartMaxRiderSpeed    = 0.4
	furnaceMinecartFuelTicks = 3600
	furnaceMinecartMaxFuel   = 32000
	minecartMinRollSpeed     = 0.02
	minecartRailHeight       = 0.0625
	maxBoatSpeed             = 0.4
	mountedMobSeatHeight     = 0.6
)

// 船在不同支撑面上的水平摩擦与速度上限。水沿用既有的 0.9/0.4；
// 陆地按原版默认方块摩擦 0.6；冰面按原版方块 slipperiness
// （冰/浮冰 0.98、蓝冰 0.989），冰面上的划桨速度上限也更高。
const (
	minecartSlopeAccel      = 0.0078125 // 1/128，原版 AbstractMinecart 坡道重力加速度
	minecartPoweredBoost    = 0.06      // 通电动力铁轨速度增量
	minecartPoweredLaunch   = 0.02      // 通电动力铁轨靠墙静止起步速度
	minecartUnpoweredBrake  = 0.5       // 未通电动力铁轨制动倍率
	minecartUnpoweredStop   = 0.03      // 未通电动力铁轨直接刹停阈值
	minecartRailDragEmpty   = 0.96      // 空矿车铁轨阻力
	minecartRailDragRidden  = 0.997     // 载人矿车铁轨阻力
	minecartStopThreshold   = 1e-4      // 静止归零阈值
	minecartCommandCooldown = 4         // 命令方块矿车激活冷却 tick

	boatPaddleAcceleration   = 0.04
	boatWaterFriction        = 0.9
	boatLandFriction         = 0.6
	boatIceFriction          = 0.98
	boatBlueIceFriction      = 0.989
	maxBoatIceSpeed          = 0.6
	maxBoatBlueIceSpeed      = 0.8
	boatUnderwaterSink       = 0.007
	boatUnderwaterEjectTicks = 60
	boatDeltaRotationAccel   = 1.0
	boatDeltaRotationDecay   = 0.9
	// 船在气泡柱内逐 tick 加速并限制垂直速度（与实体气泡柱常量一致），
	// 实际位移经过逐轴 ClipMove，撞到方块/船底时清零速度。
	boatBubbleAccel = 0.05
	boatBubbleCap   = 0.4
)

// mountedMobSeatHeightFor 返回不同可骑乘生物的乘客座位高度；快乐恶魂的
// 挽具座位明显高于猪/马。
// 注意：骆驼/羊驼的返回值是历史近似值（既有测试依赖）；新的乘客座位
// 定位使用 mobSeatPosition 中的 1.21.11 附着点常量。
func mountedMobSeatHeightFor(kind mobKind) float64 {
	switch kind {
	case mobHappyGhast:
		// EntityType.happy_ghast 的四个乘客附着点都在 y=4.0
		// （反编译 cgu 的 .a(new ftm[]{...}) 注册）。
		return f24GhastSeatHeight
	case mobHorse, mobSkeletonHorse, mobZombieHorse, mobDonkey, mobMule:
		return 1.1
	case mobCamel, mobCamelHusk:
		return 1.7
	case mobLlama, mobTraderLlama:
		return 1.3
	case mobStrider:
		return 1.2
	case mobNautilus:
		// EntityType.NAUTILUS 的乘客附着高度为 1.1375（反编译 cgu 的
		// sized(0.875, 0.95).passengerAttachments(1.1375)）。
		return 1.1375
	case mobZombieNautilus:
		return f23ZNautilusSeatHeight
	default:
		return mountedMobSeatHeight
	}
}

// 1.21.11 骆驼/羊驼乘客座位（反编译 cty.java / cus.java、cgu.java 校验）：
//   - Camel.getAgeScale() 幼年比例为 0.45；EntityType 尺寸 1.7 × 2.375。
//   - Camel.getPassengerAttachmentPoint：Y = height - 0.375 × scale
//     （成年 2.0），第一乘客 Z = 0.5 × scale，第二乘客 Z = -0.7 × scale
//     （玩家不是 Animal，不加 +0.2）。
//   - Llama.getPassengerAttachmentPoint 使用 EntityType 的默认附着点
//     (0, 1.37, -0.3) 并按年龄缩放；羊驼只有 1 个乘客位（CanAddPassenger
//     继承 Entity 的“无乘客”限制）。
const (
	camelBabyScale       = 0.45
	camelSeatHeight      = 2.0
	camelFirstSeatZ      = 0.5
	camelSecondSeatZ     = -0.7
	llamaPassengerHeight = 1.37
	llamaPassengerZ      = -0.3
	// f23ZNautilusSeatHeight 是 ZombieNautilus 的乘客附着点高度
	// （1.21.11 EntityType.zombie_nautilus 的 1.1375）。
	f23ZNautilusSeatHeight = 1.1375
	// f24GhastSeatHeight/f24GhastBabyScale 来自反编译 cgu 的
	// EntityType.happy_ghast 注册：尺寸 4.0×4.0，四个乘客附着点
	// (0,4,1.7)/(-1.7,4,0)/(0,4,-1.7)/(1.7,4,0)；HappyGhast.getAgeScale
	// 幼年返回 0.2375（成年 1.0）。
	f24GhastSeatHeight = 4.0
	f24GhastBabyScale  = 0.2375
	// mobMaxPassengerSlots 是服务端 mob 的固定乘客槽数量（快乐恶魂是
	// 1.21.11 唯一超过 2 名乘客的生物）。
	mobMaxPassengerSlots = 4
	// f24GhastMaxPassengers 是 HappyGhast.canAddPassenger 的上限 4。
	f24GhastMaxPassengers = mobMaxPassengerSlots
)

// mobSeatScale 返回座位随年龄缩放的系数（反编译 LivingEntity.
// getPassengerRidingPosition 传入 getScale × getAgeScale；gmcs 只实现年龄缩放）。
// 默认幼年比例为 0.5；Camel 覆盖 getAgeScale 为 0.45，CamelHusk 继承同一
// 覆盖值。
func mobSeatScale(m *mob) float64 {
	if m != nil && m.Baby {
		switch m.Kind {
		case mobCamel, mobCamelHusk:
			return camelBabyScale
		case mobHappyGhast:
			return f24GhastBabyScale
		}
		return 0.5
	}
	return 1
}

// mobSeatLocalOffset 返回第 index 个乘客的本地 (dx, dy, dz) 座位偏移。
func mobSeatLocalOffset(m *mob, index int) (dx, dy, dz float64) {
	if m == nil {
		return 0, 0, 0
	}
	scale := mobSeatScale(m)
	switch m.Kind {
	case mobCamel, mobCamelHusk:
		if index == 0 {
			return 0, camelSeatHeight * scale, camelFirstSeatZ * scale
		}
		return 0, camelSeatHeight * scale, camelSecondSeatZ * scale
	case mobLlama, mobTraderLlama:
		return 0, llamaPassengerHeight * scale, llamaPassengerZ * scale
	case mobHappyGhast:
		// 反编译 cgu 的 EntityType.happy_ghast 乘客附着点（本地坐标）：
		// 0=(0,4,1.7)、1=(-1.7,4,0)、2=(0,4,-1.7)、3=(1.7,4,0)。
		switch index {
		case 0:
			return 0, f24GhastSeatHeight * scale, 1.7 * scale
		case 1:
			return -1.7 * scale, f24GhastSeatHeight * scale, 0
		case 2:
			return 0, f24GhastSeatHeight * scale, -1.7 * scale
		case 3:
			return 1.7 * scale, f24GhastSeatHeight * scale, 0
		default:
			return 0, f24GhastSeatHeight * scale, 0
		}
	case mobZombieNautilus:
		// EntityType.zombie_nautilus 的乘客附着点 Y 为 1.1375（0.875×0.95
		// 碰撞箱，见反编译 cgu.java 的 bY 注册）。
		return 0, f23ZNautilusSeatHeight * scale, 0
	default:
		return 0, mountedMobSeatHeightFor(m.Kind) * scale, 0
	}
}

// mobSeatPosition 返回第 index 个乘客的世界坐标。原版 Vec3.yRot(-yaw)
// 把本地 +Z 旋转到 (-sin(yaw), cos(yaw))，本地 +X 旋转到
// (cos(yaw), sin(yaw))。
func mobSeatPosition(m *mob, index int) (x, y, z float64) {
	if m == nil {
		return 0, 0, 0
	}
	dx, dy, dz := mobSeatLocalOffset(m, index)
	angle := float64(m.Yaw) * math.Pi / 180
	sin, cos := math.Sin(angle), math.Cos(angle)
	return m.X + dx*cos - dz*sin, m.Y + dy, m.Z + dx*sin + dz*cos
}

// f24GhastHarnessed 报告快乐恶魂的 body 槽是否装备了挽具。原版
// HappyGhast.isWearingBodyArmor（LivingEntity 的 BODY 槽非空）是骑乘控制的
// 前提；1.21.11 的挽具不是 SADDLE 槽物品。
func f24GhastHarnessed(m *mob) bool {
	return m != nil && m.Kind == mobHappyGhast &&
		!m.Equipment[protocol.EquipmentBody].IsEmpty()
}

// f24GhastRideable 报告快乐恶魂当前是否可被玩家控制：成年且已装备挽具。
// 幼年 Ghastling 不能装备挽具，也不能被骑乘（HappyGhast.mobInteract 的
// isBaby 分支直接交给 Animal.mobInteract）。
func f24GhastRideable(m *mob) bool {
	return m != nil && m.Kind == mobHappyGhast && !m.Baby && f24GhastHarnessed(m)
}

// mobMaxPassengers 返回原版可容纳的乘客数量：Camel/CamelHusk 为 2
// （Camel.mobInteract 的 passengers.size() < 2 限制），HappyGhast 为 4
// （HappyGhast.canAddPassenger 的 passengers.size() < 4），其余可骑乘
// 生物单乘客。
func mobMaxPassengers(kind mobKind) int {
	switch kind {
	case mobCamel, mobCamelHusk:
		return 2
	case mobHappyGhast:
		return f24GhastMaxPassengers
	}
	return 1
}

// mobRequiresSaddle 报告控制该生物是否要求鞍。羊驼/商队羊驼没有鞍槽，
// 驯服后可直接骑乘（反编译 Llama 继承 AbstractHorse 的骑乘路径）；
// AbstractNautilus.doPlayerRide 同样不检查鞍，驯服后空手右键即可骑乘。
func mobRequiresSaddle(kind mobKind) bool {
	return kind != mobLlama && kind != mobTraderLlama && kind != mobZombieNautilus
}

// mobPassengerSlots 返回四个座位槽的快照；调用方必须持有 entityMu 或
// 独占访问 mob。
func mobPassengerSlots(m *mob) [mobMaxPassengerSlots]*session {
	if m == nil {
		return [mobMaxPassengerSlots]*session{}
	}
	return [mobMaxPassengerSlots]*session{m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4}
}

// setMobPassengerSlots 写回四个座位槽；调用方必须持有 entityMu。
func setMobPassengerSlots(m *mob, slots [mobMaxPassengerSlots]*session) {
	m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4 =
		slots[0], slots[1], slots[2], slots[3]
}

// passengerCount 返回主/后座乘客总数；调用方必须持有 entityMu。
func (m *mob) passengerCount() int {
	count := 0
	for _, passenger := range mobPassengerSlots(m) {
		if passenger != nil {
			count++
		}
	}
	return count
}

// addPassenger 把玩家放入第一个空座；满座或已在本生物上时返回 false。
// 调用方必须持有 entityMu。
func (m *mob) addPassenger(player *session) bool {
	if player == nil {
		return false
	}
	slots := mobPassengerSlots(m)
	for _, passenger := range slots {
		if passenger == player {
			return false
		}
	}
	for i := 0; i < mobMaxPassengers(m.Kind) && i < len(slots); i++ {
		if slots[i] == nil {
			slots[i] = player
			setMobPassengerSlots(m, slots)
			return true
		}
	}
	return false
}

// removePassenger 移除玩家；原版乘客列表移除后顺序随之前移，因此被移除
// 座位之后的乘客都要前移一格。调用方必须持有 entityMu。
func (m *mob) removePassenger(player *session) bool {
	slots := mobPassengerSlots(m)
	for i, passenger := range slots {
		if passenger != player {
			continue
		}
		copy(slots[i:], slots[i+1:])
		slots[len(slots)-1] = nil
		setMobPassengerSlots(m, slots)
		return true
	}
	return false
}

// mobPassengerIDs 返回 Set Passengers 的乘客顺序；调用方必须持有 entityMu
// 或独占访问 mob。
func mobPassengerIDs(m *mob) []int32 {
	if m == nil {
		return nil
	}
	if m.Passenger == nil && m.Passenger2 == nil && m.Passenger3 == nil && m.Passenger4 == nil && len(m.MobPassengers) == 0 {
		return nil
	}
	ids := make([]int32, 0, mobMaxPassengerSlots)
	for _, passenger := range mobPassengerSlots(m) {
		if passenger != nil {
			ids = append(ids, passenger.entityID)
		}
	}
	for _, passenger := range m.MobPassengers {
		if passenger != nil {
			ids = append(ids, passenger.ID)
		}
	}
	return ids
}

// mobHasChestKind 报告该生物是否能装备箱子（1.21.11 ChestedHorse 家族：
// 驴/骡/羊驼/商队羊驼）。马、骆驼等没有箱子库存。
func mobHasChestKind(kind mobKind) bool {
	switch kind {
	case mobDonkey, mobMule, mobLlama, mobTraderLlama:
		return true
	default:
		return false
	}
}

// mobChestColumns 返回骑乘容器的库存列数：驴/骡 5 列；羊驼 3 × strength
// 格即 strength 列（AbstractChestedHorse.getInventoryColumns，Llama 覆盖
// 为 strength）。没有箱子返回 0。
func mobChestColumns(m *mob) int {
	if m == nil || !m.Chest || !mobHasChestKind(m.Kind) {
		return 0
	}
	switch m.Kind {
	case mobDonkey, mobMule:
		return 5
	case mobLlama, mobTraderLlama:
		strength := m.LlamaStrength
		if strength < 1 || strength > 5 {
			strength = 1
		}
		return strength
	default:
		return 0
	}
}

// mobChestStorageSlots 返回箱子库存格数（列数 × 3）。
func mobChestStorageSlots(m *mob) int {
	return mobChestColumns(m) * 3
}

// mobChestSaddleAllowed 报告骑乘容器 UI 是否允许把鞍放入鞍槽；羊驼没有
// 鞍槽（容器里第一格仍存在但不可装备鞍）。
func mobChestSaddleAllowed(kind mobKind) bool {
	return kind == mobDonkey || kind == mobMule
}

// mobChestBodyAllowed 报告骑乘容器 body 槽可放入的物品。驴/骡不能穿马铠，
// 只有羊驼/商队羊驼能放入地毯（1.21.11 HorseInventoryMenu 的 body 槽
// mayPlace 使用马的 isEquippable(BODY)）。
func mobChestBodyAllowed(kind mobKind, stack item.Stack) bool {
	switch kind {
	case mobLlama, mobTraderLlama:
		return stack.IsEmpty() || mobBodyEquipmentAllowed(kind, stack)
	default:
		return stack.IsEmpty()
	}
}

// 1.21.11 Camel 冲刺常量（反编译 Camel.java 核对）：
// DASH_COOLDOWN_TICKS=55、DASH_MINIMUM_DURATION_TICKS=5、
// DASH_HORIZONTAL_MOMENTUM=22.2222、DASH_VERTICAL_MOMENTUM=1.4285，
// movement_speed 属性为 0.09、jump_strength 属性为 0.42。
const (
	camelDashCooldownTicks        = 55
	camelDashMinimumDurationTicks = 5
	camelDashHorizontalMomentum   = 22.2222
	camelDashVerticalMomentum     = 1.4285
	camelBaseMovementSpeed        = 0.09
	camelBaseJumpStrength         = 0.42
	camelJumpBoostPerLevel        = 0.1
)

// 1.21.11 AbstractNautilus 冲刺常量（反编译 cwn.java 核对）：
// DASH_COOLDOWN_TICKS=40、DASH_MINIMUM_DURATION_TICKS=5、
// DASH_MOMENTUM_IN_WATER=1.2、DASH_MOMENTUM_ON_LAND=0.5，movement_speed
// 属性为 1.0；冲量 = look × (水中?1.2:0.5) × scale × movement_speed ×
// blockSpeedFactor。
const (
	nautilusDashCooldownTicks        = 40
	nautilusDashMinimumDurationTicks = 5
	nautilusDashMomentumInWater      = 1.2
	nautilusDashMomentumOnLand       = 0.5
	nautilusMovementSpeed            = 1.0
)

// 1.21.11 AbstractHorse 跳跃常量（反编译 cup.java / chv.java 核对）：
// handleStartJump 调用 v(20) 使 DATA_ID_FLAGS bit5 保持 20 tick；
// 竖直初速度对应 LivingEntity.getJumpPower：jump_strength × scale ×
// blockJumpFactor + jump_boost（跳跃提升每级 +0.1）。AbstractHorse 未覆盖
// PlayerRideableJumping.getJumpCooldown（默认 0），所以马没有原版冷却。
const horseStandingTicks = 20

// Serverbound Player Command（0x29）的 START_RIDING_JUMP 动作。
// 包体为 VarInt 实体 ID、VarInt 动作序号、VarInt 跳跃力度（0–100）；
// 动作序号按 1.21.11 Action 枚举顺序：STOP_SLEEPING=0、START_SPRINTING=1、
// STOP_SPRINTING=2、START_RIDING_JUMP=3。
const (
	playServerboundPacketIDPlayerCommand = 0x29
	playerCommandActionStartRidingJump   = 3
)

// parseServerboundPlayerCommand 解析 Serverbound Player Command 包。
func parseServerboundPlayerCommand(packet []byte) (entityID, action, data int32, err error) {
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != playServerboundPacketIDPlayerCommand {
		return 0, 0, 0, fmt.Errorf("invalid player command packet")
	}
	if entityID, offset, err = decodePlayerCommandVarInt(packet, offset); err != nil {
		return 0, 0, 0, err
	}
	if action, offset, err = decodePlayerCommandVarInt(packet, offset); err != nil {
		return 0, 0, 0, err
	}
	if data, offset, err = decodePlayerCommandVarInt(packet, offset); err != nil {
		return 0, 0, 0, err
	}
	if offset != len(packet) {
		return 0, 0, 0, fmt.Errorf("player command packet has %d trailing bytes", len(packet)-offset)
	}
	return entityID, action, data, nil
}

func decodePlayerCommandVarInt(packet []byte, offset int) (int32, int, error) {
	if offset > len(packet) {
		return 0, 0, fmt.Errorf("player command packet truncated")
	}
	value, used, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, 0, err
	}
	return value, offset + used, nil
}

// handlePlayerCommand 处理 Serverbound Player Command。当前接入骑乘跳跃
// （骆驼冲刺与 AbstractHorse 跳跃）；其他动作（开始/停止疾跑等）由
// Player Input 路径处理或保持忽略。
func (s *Server) handlePlayerCommand(player *session, entityID, action, data int32) {
	if action != playerCommandActionStartRidingJump {
		return
	}
	s.handleStartRidingJump(player, entityID, data)
}

// handleStartRidingJump 处理骑乘跳跃释放：原版 ServerGamePacketListenerImpl
// 对 START_RIDING_JUMP 先校验 PlayerRideableJumping.canJump 与 data > 0，再调用
// handleStartJump。包内实体 ID 是骑手自身（LocalPlayer.sendRidingJump），
// 原版服务端改用受控载具，因此这里忽略该字段。
//
// 骆驼：客户端在蓄力释放后发送该包，服务端进入冲刺（DASH 元数据 + 冲刺音效），
// 并保留原有的鞍/冷却/着地校验。
// 马/驴/骡/骷髅马/僵尸马：原版 AbstractHorse.handleStartJump 播放对应跳跃
// 音效并调用 setStanding(20)（DATA_ID_FLAGS bit5）；原版没有跳跃冷却
// （chv.getJumpCooldown 默认 0），这里同样不额外加冷却。服务端额外按
// LivingEntity.getJumpPower 推进竖直速度，水平位置仍以客户端 Move Vehicle 为准。
func (s *Server) handleStartRidingJump(player *session, _ int32, rawScale int32) {
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) || rawScale <= 0 {
		return
	}
	id := player.mountedVehicle.Load()
	if id == 0 {
		return
	}
	w := s.worldFor(player.dimensionID())

	s.entityMu.Lock()
	m := s.mobs[id]
	if m == nil || m.Passenger != player || m.Dead || !m.Saddle ||
		m.Dim != player.dimensionID() {
		s.entityMu.Unlock()
		return
	}
	switch {
	case m.Kind == mobCamel || m.Kind == mobCamelHusk:
		if m.CamelDashCooldown > 0 || !camelOnGround(w, m) {
			s.entityMu.Unlock()
			return
		}
		scale := camelJumpPendingScale(rawScale)
		blockSpeed, blockJump := camelBlockFactors(w, m)
		yaw := float64(m.Yaw) * math.Pi / 180
		cosPitch := math.Cos(float64(m.Pitch) * math.Pi / 180)
		lookX, lookZ := -math.Sin(yaw)*cosPitch, math.Cos(yaw)*cosPitch
		if length := math.Hypot(lookX, lookZ); length > 1e-7 {
			lookX, lookZ = lookX/length, lookZ/length
		} else {
			lookX, lookZ = 0, 0
		}
		horizontalSpeed := camelDashHorizontalMomentum * scale * camelBaseMovementSpeed * blockSpeed
		m.CamelDashVelX = lookX * horizontalSpeed
		m.CamelDashVelZ = lookZ * horizontalSpeed
		m.CamelDashVelY = camelDashVerticalMomentum * scale * camelJumpPower(m) * blockJump
		m.CamelDashCooldown = camelDashCooldownTicks
		m.CamelDashing = true
		kind, dim, x, y, z := m.Kind, m.Dim, m.X, m.Y, m.Z
		s.entityMu.Unlock()

		// Entity.playSound(getDashingSound()) 使用 volume/pitch 1.0、NEUTRAL 音效类别；
		// CamelHusk 覆盖 getDashingSound 为 entity.camel_husk.dash。
		if packet := s.camelDashSoundPacket(camelDashSoundName(kind, false), x, y, z); packet != nil {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
		s.broadcastToNearby(dim, camelDashMetadata(id, true), x, z, s.playerSnapshot())
		return
	case isHorseJumpMob(m.Kind):
		scale := camelJumpPendingScale(rawScale)
		_, blockJump := camelBlockFactors(w, m)
		m.HorseJumping = true
		m.HorseJumpVelY = horseJumpStrength(m)*scale*blockJump + horseJumpBoostPower(m)
		m.HorseStanding = true
		m.HorseStandingTicks = horseStandingTicks
		kind, dim, x, y, z := m.Kind, m.Dim, m.X, m.Y, m.Z
		s.entityMu.Unlock()

		// AbstractHorse.playJumpSound：对应子类的 entity.<horse>.jump，
		// volume 0.4、pitch 1.0、NEUTRAL 类别。
		if packet := s.horseJumpSoundPacket(kind, w, x, y, z); packet != nil {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
		s.broadcastToNearby(dim, horseStandingMetadata(id, true), x, z, s.playerSnapshot())
		return
	case m.Kind == mobNautilus:
		if !m.Tamed || m.NautilusDashCooldown > 0 {
			s.entityMu.Unlock()
			return
		}
		scale := camelJumpPendingScale(rawScale)
		speedFactor, _ := camelBlockFactors(w, m)
		momentum := nautilusDashMomentumOnLand
		if s.waterBodyAt(w, m.X, m.Y, m.Z) {
			momentum = nautilusDashMomentumInWater
		}
		impulse := momentum * scale * nautilusMovementSpeed * speedFactor
		yaw := float64(m.Yaw) * math.Pi / 180
		pitch := float64(m.Pitch) * math.Pi / 180
		cosPitch := math.Cos(pitch)
		m.NautilusDashVelX = -math.Sin(yaw) * cosPitch * impulse
		m.NautilusDashVelY = -math.Sin(pitch) * impulse
		m.NautilusDashVelZ = math.Cos(yaw) * cosPitch * impulse
		m.NautilusDashCooldown = nautilusDashCooldownTicks
		m.NautilusDashing = true
		dim, x, y, z := m.Dim, m.X, m.Y, m.Z
		sound := s.nautilusDashSound(w, m, false)
		s.entityMu.Unlock()

		// AbstractNautilus.handleStartJump：播放 getDashSound 并置 DASH。
		if packet := s.camelDashSoundPacket(sound, x, y, z); packet != nil {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
		s.broadcastToNearby(dim, nautilusDashMetadata(id, true), x, z, s.playerSnapshot())
		return
	default:
		s.entityMu.Unlock()
		return
	}
}

// camelJumpPendingScale 对应 PlayerRideableJumping.getPlayerJumpPendingScale：
// 客户端上报 0–100 的蓄力值，>=90 视为满蓄力；骆驼与 AbstractHorse 共用。
func camelJumpPendingScale(raw int32) float64 {
	if raw >= 90 {
		return 1
	}
	return 0.4 + 0.4*float64(raw)/90
}

// camelJumpPower 对应 LivingEntity.getJumpPower：基础 jump_strength 0.42，
// 跳跃提升每级额外 +0.1。
func camelJumpPower(m *mob) float64 {
	return camelBaseJumpStrength + camelJumpBoostPerLevel*float64(mobJumpBoostLevel(m))
}

// horseJumpBoostPower 对应 LivingEntity.getJumpBoostPower：跳跃提升每级
// 额外 +0.1，不参与蓄力 scale 与方块跳跃因子乘法。
func horseJumpBoostPower(m *mob) float64 {
	return camelJumpBoostPerLevel * float64(mobJumpBoostLevel(m))
}

// horseJumpStrength 返回马的 jump_strength；手动构造或 entities.json 读档
// （该属性未持久化）后未经 addMob 初始化的马回退到 AbstractHorse 基础属性
// （Donkey/Mule 0.5，其余 0.7）。
func horseJumpStrength(m *mob) float64 {
	if m != nil && m.HorseJumpStrength > 0 {
		return m.HorseJumpStrength
	}
	if m != nil && (m.Kind == mobDonkey || m.Kind == mobMule) {
		return 0.5
	}
	return 0.7
}

// horseJumpSoundPacket 编码 AbstractHorse.handleStartJump 的跳跃音效包：
// volume 0.4、pitch 1.0、NEUTRAL 类别。子类分别使用 horse/donkey/mule
// 跳跃音效；骷髅马在水下使用 jump_water（反编译 cuv.hE）。
func (s *Server) horseJumpSoundPacket(kind mobKind, w *world.World, x, y, z float64) []byte {
	name := "minecraft:entity.horse.jump"
	switch kind {
	case mobDonkey:
		name = "minecraft:entity.donkey.jump"
	case mobMule:
		name = "minecraft:entity.mule.jump"
	case mobSkeletonHorse:
		if w != nil && mobBoxHasWater(w, mobBox(x, y, z)) {
			name = "minecraft:entity.skeleton_horse.jump_water"
		}
	}
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return nil
	}
	return protocol.EncodeSoundEffect(id, protocol.SoundCategoryNeutral, x, y, z, 0.4, 1, int64(s.nextRandom()))
}

// tickHorseJump 推进马的竖直跳跃：初速度已在 handleStartRidingJump 按
// jump_strength × scale × blockJumpFactor + jump_boost 写入；之后按原版
// LivingEntity.travel 的重力 0.08、竖直阻力 0.98 逐 tick 推进并做碰撞。
// 水平位置不在这里推进，保持客户端的 Move Vehicle 权威。
// 返回 true 表示位置改变（调用方需要同步骑手座位）。调用方必须持有 entityMu。
func (s *Server) tickHorseJump(m *mob, w *world.World) bool {
	if m == nil || !m.HorseJumping || w == nil {
		return false
	}
	if camelOnGround(w, m) && m.HorseJumpVelY <= 0 {
		m.HorseJumping = false
		m.HorseJumpVelY = 0
		return false
	}
	m.HorseJumpVelY = (m.HorseJumpVelY - 0.08) * 0.98
	dy := w.ClipMove(mobBox(m.X, m.Y, m.Z), 1, m.HorseJumpVelY)
	m.Y += dy
	if dy != m.HorseJumpVelY {
		// 撞到地面/方块：当前 tick 的竖直速度已抵消；下一 tick 若已着地
		// 会在函数开头结束跳跃，撞到天花板则继续受重力下落。
		m.HorseJumpVelY = 0
	}
	return math.Abs(dy) > 1e-9
}

// camelBlockFactors 返回原版 Entity.getBlockSpeedFactor / getBlockJumpFactor
// 的子集：灵魂沙与蜂蜜块速度因子 0.4，蜂蜜块跳跃因子 0.5，其余为 1.0。
func camelBlockFactors(w *world.World, m *mob) (speedFactor, jumpFactor float64) {
	if w == nil || m == nil {
		return 1, 1
	}
	state := w.BlockAtNoLoad(int(math.Floor(m.X)), int(math.Floor(m.Y))-1, int(math.Floor(m.Z)))
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 1, 1
	}
	switch name {
	case "minecraft:soul_sand":
		return 0.4, 1
	case "minecraft:honey_block":
		return 0.4, 0.5
	default:
		return 1, 1
	}
}

// camelOnGround 判定骆驼脚底是否贴着支撑面（原版 onGround 的服务器端近似）。
func camelOnGround(w *world.World, m *mob) bool {
	if w == nil || m == nil {
		return false
	}
	top, _, ok := w.SurfaceBelow(mobBox(m.X, m.Y, m.Z), 0.1)
	return ok && m.Y <= top+1e-6
}

// camelDashSoundName 返回 Camel/CamelHusk 的冲刺或冷却完成音效名。
// 反编译 CamelHusk 覆盖 getDashingSound/getDashReadySound，分别返回
// minecraft:entity.camel_husk.dash 与 minecraft:entity.camel_husk.dash_ready。
func camelDashSoundName(kind mobKind, ready bool) string {
	prefix := "minecraft:entity.camel"
	if kind == mobCamelHusk {
		prefix = "minecraft:entity.camel_husk"
	}
	if ready {
		return prefix + ".dash_ready"
	}
	return prefix + ".dash"
}

// camelDashSoundPacket 编码骆驼冲刺音效包。
func (s *Server) camelDashSoundPacket(name string, x, y, z float64) []byte {
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return nil
	}
	return protocol.EncodeSoundEffect(id, protocol.SoundCategoryNeutral, x, y, z, 1, 1, int64(s.nextRandom()))
}

// camelRiderUpdate 是一次服务端推进（骆驼冲刺或马跳跃）后需要同步给
// 骑手的座位位置。在 entityMu 解锁后应用，避免持实体锁获取玩家 stateMu。
type camelRiderUpdate struct {
	player  *session
	dim     world.Dimension
	x, y, z float64
	yaw     float32
	pitch   float32
}

// queueCamelPacket 追加一个解锁后广播的骆驼事件；packets 为 nil 时忽略（测试可直接调用 tick）。
func queueCamelPacket(packets *[]pendingPacket, dim world.Dimension, packet []byte, x, z float64) {
	if packets == nil || packet == nil {
		return
	}
	*packets = append(*packets, pendingPacket{dim: dim, packet: packet, x: x, z: z})
}

// nautilusDashSound 返回鹦鹉螺冲刺/冷却结束音效名。AbstractNautilus 的
// getDashSound/getDashReadySound 按 isUnderWater 选择水中/陆地变体；gmcs
// 用 body 是否在水中近似（鹦鹉螺的碰撞箱高度与水面阈值一致）。
func (s *Server) nautilusDashSound(w *world.World, m *mob, ready bool) string {
	inWater := m != nil && s.waterBodyAt(w, m.X, m.Y, m.Z)
	switch {
	case ready && inWater:
		return "minecraft:entity.nautilus.dash_ready"
	case ready:
		return "minecraft:entity.nautilus.dash_ready_land"
	case inWater:
		return "minecraft:entity.nautilus.dash"
	default:
		return "minecraft:entity.nautilus.dash_land"
	}
}

// tickNautilusDash 推进鹦鹉螺冲刺冷却、DASH 状态与服务器端冲刺物理。
// 调用方必须持有 entityMu；packets 收集需要在解锁后广播的元数据/音效包。
// 返回值表示本 tick 鹦鹉螺位置是否改变。
func (s *Server) tickNautilusDash(m *mob, w *world.World, packets *[]pendingPacket) bool {
	if m == nil || m.Kind != mobNautilus {
		return false
	}
	if m.NautilusDashCooldown == 0 && !m.NautilusDashing {
		return false
	}
	// 原版 tick 顺序：DASH 至少保持 DASH_MINIMUM_DURATION_TICKS 后自动清除，
	// 再递减冷却，冷却归零时播放 dash_ready。
	if m.NautilusDashing && m.NautilusDashCooldown < nautilusDashCooldownTicks-nautilusDashMinimumDurationTicks {
		m.NautilusDashing = false
		m.NautilusDashVelX, m.NautilusDashVelY, m.NautilusDashVelZ = 0, 0, 0
		queueCamelPacket(packets, m.Dim, nautilusDashMetadata(m.ID, false), m.X, m.Z)
	}
	if m.NautilusDashCooldown > 0 {
		m.NautilusDashCooldown--
		if m.NautilusDashCooldown == 0 {
			queueCamelPacket(packets, m.Dim,
				s.camelDashSoundPacket(s.nautilusDashSound(w, m, true), m.X, m.Y, m.Z), m.X, m.Z)
		}
	}
	if !m.NautilusDashing || m.Passenger == nil || w == nil {
		return false
	}

	// 水中沿用原版 travelInWater 的 0.9 阻力；陆地按地面/空中摩擦与重力推进。
	if s.waterBodyAt(w, m.X, m.Y, m.Z) {
		m.NautilusDashVelX *= 0.9
		m.NautilusDashVelY *= 0.9
		m.NautilusDashVelZ *= 0.9
	} else {
		friction := 0.91
		if camelOnGround(w, m) {
			friction = 0.6 * 0.91
		}
		m.NautilusDashVelX *= friction
		m.NautilusDashVelZ *= friction
		m.NautilusDashVelY = (m.NautilusDashVelY - 0.08) * 0.98
	}

	box := mobBox(m.X, m.Y, m.Z)
	dy := w.ClipMove(box, 1, m.NautilusDashVelY)
	m.Y += dy
	if dy != m.NautilusDashVelY {
		m.NautilusDashVelY = 0
	}
	dx := w.ClipMove(mobBox(m.X, m.Y, m.Z), 0, m.NautilusDashVelX)
	m.X += dx
	if dx != m.NautilusDashVelX {
		m.NautilusDashVelX = 0
	}
	dz := w.ClipMove(mobBox(m.X, m.Y, m.Z), 2, m.NautilusDashVelZ)
	m.Z += dz
	if dz != m.NautilusDashVelZ {
		m.NautilusDashVelZ = 0
	}
	return math.Abs(dx)+math.Abs(dy)+math.Abs(dz) > 1e-9
}

// tickCamelDash 推进骆驼/骆驼尸壳冲刺冷却、DASH 状态与服务器端冲刺物理。
// 调用方必须持有 entityMu。packets 收集需要在解锁后广播的元数据/音效包。
// 返回值表示本 tick 骆驼位置是否改变。
func (s *Server) tickCamelDash(m *mob, w *world.World, packets *[]pendingPacket) bool {
	if m == nil || (m.Kind != mobCamel && m.Kind != mobCamelHusk) {
		return false
	}
	if m.CamelDashCooldown == 0 && !m.CamelDashing {
		return false
	}
	// 原版 tick 顺序：先按 dashCooldown < 50（即至少持续 5 tick）且着地/
	// 接触液体结束冲刺，再递减冷却，冷却归零时播放 dash_ready。
	if m.CamelDashing && m.CamelDashCooldown < camelDashCooldownTicks-camelDashMinimumDurationTicks {
		inLiquid := w != nil && mobBoxHasWater(w, mobBox(m.X, m.Y, m.Z))
		if camelOnGround(w, m) || inLiquid {
			m.CamelDashing = false
			queueCamelPacket(packets, m.Dim, camelDashMetadata(m.ID, false), m.X, m.Z)
		}
	}
	if m.CamelDashCooldown > 0 {
		m.CamelDashCooldown--
		if m.CamelDashCooldown == 0 {
			queueCamelPacket(packets, m.Dim,
				s.camelDashSoundPacket(camelDashSoundName(m.Kind, true), m.X, m.Y, m.Z), m.X, m.Z)
		}
	}
	if !m.CamelDashing || m.Passenger == nil || w == nil {
		return false
	}

	// 原版 travel：地面水平摩擦 0.6×0.91，空中 0.91；重力 0.08、竖直
	// 阻尼 0.98。冲量已在 handleStartRidingJump 写入。
	onGround := camelOnGround(w, m)
	friction := 0.91
	if onGround {
		friction = 0.6 * 0.91
	}
	m.CamelDashVelX *= friction
	m.CamelDashVelZ *= friction
	m.CamelDashVelY = (m.CamelDashVelY - 0.08) * 0.98

	box := mobBox(m.X, m.Y, m.Z)
	dy := w.ClipMove(box, 1, m.CamelDashVelY)
	m.Y += dy
	if dy != m.CamelDashVelY {
		m.CamelDashVelY = 0
	}
	dx := w.ClipMove(mobBox(m.X, m.Y, m.Z), 0, m.CamelDashVelX)
	m.X += dx
	if dx != m.CamelDashVelX {
		m.CamelDashVelX = 0
	}
	dz := w.ClipMove(mobBox(m.X, m.Y, m.Z), 2, m.CamelDashVelZ)
	m.Z += dz
	if dz != m.CamelDashVelZ {
		m.CamelDashVelZ = 0
	}
	return math.Abs(dx)+math.Abs(dy)+math.Abs(dz) > 1e-9
}

// railShapeAxes 解析直轨/坡道的运动轴与坡道朝向。
// resolved 为 true 时，dir 是该坡道“向上”的方向（+1/-1 沿 axis）。
func railShapeAxes(shape string) (axis railAxis, dir float64, ascending, ok bool) {
	switch shape {
	case "north_south":
		return railAxisZ, 0, false, true
	case "east_west":
		return railAxisX, 0, false, true
	case "ascending_north":
		return railAxisZ, -1, true, true
	case "ascending_south":
		return railAxisZ, 1, true, true
	case "ascending_east":
		return railAxisX, 1, true, true
	case "ascending_west":
		return railAxisX, -1, true, true
	default:
		return 0, 0, false, false
	}
}

// railCurveAxes 解析弯轨两个出口的方向。返回的 z/x 分别是该弯轨连接
// 的南/北、东/西方向（+1/-1）；不是弯轨时 ok=false。
func railCurveAxes(shape string) (zSign, xSign float64, ok bool) {
	switch shape {
	case "south_east":
		return 1, 1, true
	case "south_west":
		return 1, -1, true
	case "north_east":
		return -1, 1, true
	case "north_west":
		return -1, -1, true
	default:
		return 0, 0, false
	}
}

// applyRailVelocity 把矿车速度约束到当前轨道形状。
// 直轨/坡道：垂直轴吸附到方块中心，坡道按沿轴位置线性抬升 Y（原版
// RailState 的坡道 Y 插值）。弯轨：按四分之一圆弧插值位置与切线速度，
// 方向由进入边决定（原版 RailState.getPos / getSlopeCheck 的曲线语义）。
// 弯轨的位移在本函数内完成；调用方对直轨/坡道才需要再按速度推进位置。
func applyRailVelocity(v *vehicle, rail railInfo) {
	v.Y = float64(rail.baseY) + minecartRailHeight
	speed := math.Hypot(v.VelX, v.VelZ)
	if zSign, xSign, ok := railCurveAxes(rail.shape); ok {
		if speed < minecartStopThreshold {
			v.VelX, v.VelZ = 0, 0
			v.Pitch = 0
			return
		}
		if moveMinecartAlongCurve(v, rail, speed) {
			v.Yaw = float32(math.Atan2(-v.VelX, v.VelZ) * 180 / math.Pi)
			v.Pitch = 0
			return
		}
		// 不在圆弧上的异常进入（例如测试/编辑位置后直接落在弯轨内部）：
		// 保持旧的轴向转向兜底，并把本 tick 位移一并结算。
		if math.Abs(v.VelX) > math.Abs(v.VelZ) {
			v.X = math.Floor(v.X) + 0.5
			v.VelZ = zSign * speed
			v.VelX = 0
			v.Z += v.VelZ
		} else {
			v.Z = math.Floor(v.Z) + 0.5
			v.VelX = xSign * speed
			v.VelZ = 0
			v.X += v.VelX
		}
		v.Yaw = float32(math.Atan2(-v.VelX, v.VelZ) * 180 / math.Pi)
		v.Pitch = 0
		return
	}
	axis, dir, ascending, ok := railShapeAxes(rail.shape)
	if !ok {
		return
	}
	if axis == railAxisX {
		v.Z = math.Floor(v.Z) + 0.5
		v.VelZ = 0
		if math.Abs(v.VelX) < minecartStopThreshold {
			v.VelX = 0
		}
		if ascending {
			fraction := v.X - math.Floor(v.X)
			if dir < 0 {
				fraction = 1 - fraction
			}
			v.Y = float64(rail.baseY) + minecartRailHeight + fraction
			if v.VelX*dir > 0 {
				v.Pitch = -45
			} else if v.VelX*dir < 0 {
				v.Pitch = 45
			} else {
				v.Pitch = 0
			}
		} else {
			v.Pitch = 0
		}
		if v.VelX != 0 {
			v.Yaw = float32(math.Atan2(-v.VelX, v.VelZ) * 180 / math.Pi)
		}
	} else {
		v.X = math.Floor(v.X) + 0.5
		v.VelX = 0
		if math.Abs(v.VelZ) < minecartStopThreshold {
			v.VelZ = 0
		}
		if ascending {
			fraction := v.Z - math.Floor(v.Z)
			if dir < 0 {
				fraction = 1 - fraction
			}
			v.Y = float64(rail.baseY) + minecartRailHeight + fraction
			if v.VelZ*dir > 0 {
				v.Pitch = -45
			} else if v.VelZ*dir < 0 {
				v.Pitch = 45
			} else {
				v.Pitch = 0
			}
		} else {
			v.Pitch = 0
		}
		if v.VelZ != 0 {
			v.Yaw = float32(math.Atan2(-v.VelX, v.VelZ) * 180 / math.Pi)
		}
	}
}

// minecartContainerDrag 返回容器矿车的满载阻力系数（原版 AbstractMinecartContainer.applyNaturalSlowdown）：
// 满度越高（红石比较器信号 0..15），阻力越低（0.98 - (15-signal)*0.001，范围 0.965..0.98）。
func minecartContainerDrag(v *vehicle) float64 {
	if len(v.Storage) == 0 {
		return minecartRailDragEmpty
	}
	filled := 0.0
	for _, stack := range v.Storage {
		if stack.IsEmpty() {
			continue
		}
		maxCount := stack.MaxStack()
		if maxCount <= 0 {
			maxCount = 64
		}
		filled += float64(stack.Count) / float64(maxCount)
	}
	prop := filled / float64(len(v.Storage))
	signal := int(math.Floor(prop * 14))
	if filled > 0 {
		signal++
	}
	if signal > 15 {
		signal = 15
	}
	return 0.98 - float64(15-signal)*0.001
}

// minecartRailSolidAt 判断铁轨同层坐标是否为可阻挡/推离矿车的实心方块。
func minecartRailSolidAt(w *world.World, x, y, z int) bool {
	state := w.BlockAtNoLoad(x, y, z)
	if state == 0 || isRailState(state) {
		return false
	}
	return registry.BlockStateBlocksMotion(state)
}

// boatTurnInput 返回船的转向输入（-1 左转，+1 右转，0 不转）：综合 PaddleLeft/Right 与按键位。
func boatTurnInput(v *vehicle) float32 {
	turn := float32(0)
	if v.PaddleLeft {
		turn -= 1
	}
	if v.PaddleRight {
		turn += 1
	}
	if turn == 0 && v.Passenger != nil {
		input := v.Passenger.vehicleInput.Load()
		if input&4 != 0 {
			turn -= 1
		}
		if input&8 != 0 {
			turn += 1
		}
	}
	return turn
}

// boatWaterSurfaceOffset 返回船浮在水面时的相对 Y 目标偏移。
func boatWaterSurfaceOffset(waterState uint16) float64 {
	if waterState == world.WaterBlock {
		return 8.0/9.0 - 0.1
	}
	_, props, ok := registry.StateProps(waterState)
	if !ok {
		return 0.78
	}
	level := 0
	if raw, exists := props["level"]; exists && len(raw) == 1 && raw[0] >= '0' && raw[0] <= '7' {
		level = int(raw[0] - '0')
	}
	// 水源 level=0 高度约 8/9，船底略微吃水 0.1 格。
	return float64(8-level)/9.0 - 0.1
}

// moveMinecartAlongCurve 沿弯轨四分之一圆弧推进矿车 speed 格，并写入
// 切线方向速度。原版 RailState 把弯轨视为半径 0.5 的圆弧，连接相邻两边
// 的中点（如 south_east 连接 +Z 边中点与 +X 边中点）。本函数按当前相对
// 圆弧圆心的极角投影到圆弧，再沿速度切向推进；越过圆弧端点后的剩余位移
// 沿出口切线继续，因此能平滑跨入下一格轨道而不是在方块中心突然直角转向。
func moveMinecartAlongCurve(v *vehicle, rail railInfo, speed float64) bool {
	zSign, xSign, ok := railCurveAxes(rail.shape)
	if !ok || speed <= 0 {
		return false
	}
	bx, bz := math.Floor(v.X), math.Floor(v.Z)
	cornerX, cornerZ := bx, bz
	if xSign > 0 {
		cornerX = bx + 1
	}
	if zSign > 0 {
		cornerZ = bz + 1
	}
	// 圆弧从 Z 侧边中点角 thetaZ 扫到 X 侧边中点；扫掠方向由符号乘积决定。
	thetaZ := 0.0
	if xSign > 0 {
		thetaZ = math.Pi
	}
	diff := math.Pi / 2
	if xSign*zSign < 0 {
		diff = -math.Pi / 2
	}
	thetaEnd := thetaZ + diff
	lo, hi := thetaZ, thetaEnd
	if lo > hi {
		lo, hi = hi, lo
	}
	// 只有位于圆弧附近（半径 0.5 格）的矿车才走精确圆弧插值；
	// 偏离圆弧的异常位置退回调用方的轴向转向兜底。
	dx0, dz0 := v.X-cornerX, v.Z-cornerZ
	if math.Abs(math.Hypot(dx0, dz0)-0.5) > 0.05 {
		return false
	}
	// 把当前位置极角规范化到最近的圆弧等价角度（±2π），再夹到圆弧范围。
	theta := math.Atan2(dz0, dx0)
	bestTheta, bestDist := theta, math.Inf(1)
	for k := -2; k <= 2; k++ {
		cand := theta + 2*math.Pi*float64(k)
		clamped := cand
		if clamped < lo {
			clamped = lo
		}
		if clamped > hi {
			clamped = hi
		}
		if d := math.Abs(cand - clamped); d < bestDist {
			bestDist = d
			bestTheta = clamped
		}
	}
	dirSign := 0.0
	tanIncX := -math.Sin(bestTheta) * math.Copysign(1, diff)
	tanIncZ := math.Cos(bestTheta) * math.Copysign(1, diff)
	if math.Hypot(v.VelX, v.VelZ) > 1e-12 {
		if v.VelX*tanIncX+v.VelZ*tanIncZ < 0 {
			dirSign = -1
		} else {
			dirSign = 1
		}
	} else {
		dirSign = 1
	}
	// dθ/ds = ±1/r = ±2；正负由扫掠方向与行进方向共同决定。
	newTheta := bestTheta + dirSign*2*math.Copysign(1, diff)*speed
	excess := 0.0
	if newTheta < lo {
		excess = (lo - newTheta) * 0.5
		newTheta = lo
	} else if newTheta > hi {
		excess = (newTheta - hi) * 0.5
		newTheta = hi
	}
	px := cornerX + 0.5*math.Cos(newTheta)
	pz := cornerZ + 0.5*math.Sin(newTheta)
	tx := dirSign * math.Copysign(1, diff) * -math.Sin(newTheta)
	tz := dirSign * math.Copysign(1, diff) * math.Cos(newTheta)
	if excess > 0 {
		px += tx * excess
		pz += tz * excess
	}
	v.X, v.Y, v.Z = px, float64(rail.baseY)+minecartRailHeight, pz
	v.VelX, v.VelY, v.VelZ = tx*speed, 0, tz*speed
	return true
}

// tickVehicles 推进载具基础物理并同步骑手/附近玩家。
// 原版矿车铁轨、船桨动画和箱子库存需要独立的实体/轨道系统；这里的物理
// 只保证浮力、重力、碰撞、轨道轴约束和座位同步。
type r1406VehicleSync struct {
	id         int32
	dim        world.Dimension
	x, y, z    float64
	vx, vy, vz float64
	yaw, pitch float32
	onGround   bool
}

const (
	r2104BoatFlagIce uint8 = iota + 1
	r2104BoatFlagBlueIce
)

var r2104BoatIceFlags = sync.OnceValue(func() *[65536]uint8 {
	table := new([65536]uint8)
	for name, base := range registry.BlockStateIDs {
		if !strings.Contains(name, "ice") {
			continue
		}
		flag := r2104BoatFlagIce
		if name == "minecraft:blue_ice" {
			flag = r2104BoatFlagBlueIce
		}
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End >= r.Start && r.End != 0 {
			for id := int(r.Start); id <= int(r.End); id++ {
				table[id] = flag
			}
			continue
		}
		table[base] = flag
	}
	return table
})

var (
	r1406VehicleListPool = sync.Pool{New: func() any {
		s := make([]*vehicle, 0, 16)
		return &s
	}}
	r1406VehicleSyncPool = sync.Pool{New: func() any {
		s := make([]r1406VehicleSync, 0, 16)
		return &s
	}}
)

func (s *Server) r1406JoinedPlayers(players []*session) []*session {
	if players == nil {
		return s.playerSnapshot()
	}
	if allJoinedSessions(players) {
		return players
	}
	filtered := make([]*session, 0, len(players))
	for _, p := range players {
		if p != nil && p.isJoined() {
			filtered = append(filtered, p)
		}
	}
	return filtered
}

func (s *Server) tickVehicles(players []*session) {
	s.entityMu.Lock()
	if len(s.vehicles) == 0 {
		s.entityMu.Unlock()
		return
	}
	updates := s.tickScratch.vehicleUpdates[:0]
	var activatorEjects []*session
	type tntPrime struct {
		dim     world.Dimension
		x, y, z float64
	}
	type destroyedVehicle struct {
		dim       world.Dimension
		id        int32
		x, y, z   float64
		passenger *session
	}
	type pushedPlayer struct {
		player *session
		dx, dz float64
	}
	var tntPrimes []tntPrime
	var hopperCarts []hopperMinecartTransfer
	var destroyed []destroyedVehicle
	var detectorRails []detectorRailPress
	mobPushesPtr := r1406VehicleSyncPool.Get().(*[]r1406VehicleSync)
	mobPushes := (*mobPushesPtr)[:0]
	var playerPushes []pushedPlayer
	unmannedSyncsPtr := r1406VehicleSyncPool.Get().(*[]r1406VehicleSync)
	unmannedSyncs := (*unmannedSyncsPtr)[:0]
	var vehicleListPtr *[]*vehicle
	var vehicleList []*vehicle
	if len(s.vehicles) > 1 {
		vehicleListPtr = r1406VehicleListPool.Get().(*[]*vehicle)
		vehicleList = (*vehicleListPtr)[:0]
		for _, vv := range s.vehicles {
			if vv != nil {
				vehicleList = append(vehicleList, vv)
			}
		}
	}
	gameTick := s.gameTicks.Load()
	iceFlags := r2104BoatIceFlags()
	bubbleRanges := r1704BubbleRanges()
	defer func() {
		s.tickScratch.vehicleUpdates = updates
		*mobPushesPtr = mobPushes
		r1406VehicleSyncPool.Put(mobPushesPtr)
		*unmannedSyncsPtr = unmannedSyncs
		r1406VehicleSyncPool.Put(unmannedSyncsPtr)
		if vehicleListPtr != nil {
			clear(vehicleList)
			*vehicleListPtr = vehicleList[:0]
			r1406VehicleListPool.Put(vehicleListPtr)
		}
	}()
	var (
		lastDim    world.Dimension
		lastW      *world.World
		hasLastDim bool
	)
	for _, v := range s.vehicles {
		var w *world.World
		if hasLastDim && v.Dim == lastDim {
			w = lastW
		} else {
			w = s.worldFor(v.Dim)
			lastDim = v.Dim
			lastW = w
			hasLastDim = true
		}
		if w == nil {
			continue
		}
		prevX, prevY, prevZ := v.X, v.Y, v.Z
		prevYaw, prevPitch := v.Yaw, v.Pitch
		bx, by, bz := int(math.Floor(v.X)), int(math.Floor(v.Y)), int(math.Floor(v.Z))
		boatOnFluid := false
		var (
			railChecked bool
			onRail      bool
			railBX      int
			railBZ      int
			lastRail    railInfo
		)
		if v.Kind == vehicleBoat {
			waterState := w.BlockAtNoLoad(bx, by, bz)
			inWater := isWaterState(waterState)
			belowState := w.BlockAtNoLoad(bx, by-1, bz)
			iceFlag := uint8(0)
			if belowState != world.AirBlock {
				iceFlag = iceFlags[belowState]
			}
			onIce := iceFlag != 0
			var inBubble, bubbleUp bool
			if int(math.Floor(v.Y+bubbleColumnFeetOffset)) != by ||
				(waterState != world.AirBlock && r1704IsBubbleColumnState(bubbleRanges, waterState)) {
				inBubble, bubbleUp = bubbleColumnAt(w, v.X, v.Y, v.Z)
			}
			if inWater || inBubble || onIce {
				boatOnFluid = true
				boatFriction, boatSpeedCap := boatWaterFriction, maxBoatSpeed
				if onIce {
					boatFriction, boatSpeedCap = boatIceFriction, maxBoatIceSpeed
					if iceFlag == r2104BoatFlagBlueIce {
						boatFriction, boatSpeedCap = boatBlueIceFriction, maxBoatBlueIceSpeed
					}
				}
				if turn := boatTurnInput(v); turn != 0 {
					v.DeltaRotation += turn * boatDeltaRotationAccel
				}
				if v.DeltaRotation != 0 {
					v.Yaw += v.DeltaRotation
					v.DeltaRotation *= boatDeltaRotationDecay
					if math.Abs(float64(v.DeltaRotation)) < 1e-3 {
						v.DeltaRotation = 0
					}
				}
				if inBubble {
					v.OutOfControlTicks = 0
					// 气泡柱：灵魂沙向上、岩浆块向下；垂直位移逐轴裁剪并保持有界。
					if bubbleUp {
						v.VelY = math.Min(boatBubbleCap, v.VelY+boatBubbleAccel)
					} else {
						v.VelY = math.Max(-boatBubbleCap, v.VelY-boatBubbleAccel)
					}
				} else if isWaterState(w.BlockAtNoLoad(bx, int(math.Floor(v.Y+0.6)), bz)) {
					// 完全浸没水下：下沉并累计失控计时，满 60 tick 弹出乘客。
					v.VelY = math.Max(-boatBubbleCap, v.VelY-boatUnderwaterSink)
					v.OutOfControlTicks++
					if v.OutOfControlTicks >= boatUnderwaterEjectTicks {
						for _, passenger := range f26VehiclePassengers(v) {
							if passenger != nil {
								activatorEjects = append(activatorEjects, passenger)
							}
						}
					}
				} else if inWater {
					v.OutOfControlTicks = 0
					// 浮力 + 轻微水面波浪：拉向当前水体表面高度并逐轴裁剪。
					surfaceY := float64(by) + boatWaterSurfaceOffset(waterState)
					wave := math.Sin(float64(gameTick)*0.1+v.X*0.5+v.Z*0.5) * 0.003
					targetY := surfaceY + wave
					deltaY := (targetY - v.Y) * 0.25
					if deltaY > 0.12 {
						deltaY = 0.12
					} else if deltaY < -0.1 {
						deltaY = -0.1
					}
					v.VelY = deltaY
				} else {
					v.OutOfControlTicks = 0
					v.VelY = 0
				}
				vBox := vehicleBox(v)
				// 水流推动（原版 updateInWaterStateAndDoFluidPushing）：即使无玩家
				// 划桨，船也会随流动水漂移。
				if fx, _, fz := s.itemWaterFlowPush(w, vBox, v.VelX, v.VelZ); fx != 0 || fz != 0 {
					v.VelX += fx
					v.VelZ += fz
				}
				// Player Input：bit0 前进、bit1 后退；划桨方向同时用于转向。
				forward := boatForwardInput(v)
				angle := float64(v.Yaw) * math.Pi / 180
				v.VelX += math.Sin(angle) * forward * boatPaddleAcceleration
				v.VelZ += math.Cos(angle) * forward * boatPaddleAcceleration
				if v.VelX == 0 && v.VelZ == 0 && v.Passenger != nil {
					v.VelX = (float64(s.nextRandom()%3) - 1) * 0.001
				}
				if speedSq := v.VelX*v.VelX + v.VelZ*v.VelZ; speedSq > boatSpeedCap*boatSpeedCap {
					scale := boatSpeedCap / math.Sqrt(speedSq)
					v.VelX *= scale
					v.VelZ *= scale
				}
				if v.VelY != 0 {
					dy := w.ClipMove(vBox, 1, v.VelY)
					v.Y += dy
					vBox.MinY += dy
					vBox.MaxY += dy
					if dy != v.VelY {
						v.VelY = 0
					}
				}
				// 水/冰面均做逐轴碰撞，避免船穿过岸边方块。
				dx := w.ClipMove(vBox, 0, v.VelX)
				v.X += dx
				vBox.MinX += dx
				vBox.MaxX += dx
				if dx != v.VelX {
					v.VelX = 0
				}
				dz := w.ClipMove(vBox, 2, v.VelZ)
				v.Z += dz
				if dz != v.VelZ {
					v.VelZ = 0
				}
				v.VelX *= boatFriction
				v.VelZ *= boatFriction
				v.OnGround = !inWater || onIce
			}
		}
		if boatOnFluid {
			// handled above
		} else if v.Kind == vehicleMinecart {
			if v.Fuel > 0 {
				v.Fuel--
				if v.Fuel == 0 {
					v.PushX, v.PushZ = 0, 0
				} else if pushSq, speedSq := v.PushX*v.PushX+v.PushZ*v.PushZ, v.VelX*v.VelX+v.VelZ*v.VelZ; pushSq > 1e-14 && speedSq > 1e-6 {
					// 原版 calculateNewPushAlong：把推力投影到当前速度方向。
					speed := math.Sqrt(speedSq)
					pushLen := math.Sqrt(pushSq)
					v.PushX, v.PushZ = v.VelX/speed*pushLen, v.VelZ/speed*pushLen
				}
				v.VelX = v.VelX*0.8 + v.PushX
				v.VelZ = v.VelZ*0.8 + v.PushZ
			}
			railChecked = true
			if rail, ok := s.minecartRailAt(w, v); ok {
				onRail = true
				railBX, railBZ = bx, bz
				lastRail = rail
				v.Y = float64(rail.baseY) + minecartRailHeight
				v.VelY = 0
				v.OnGround = true
				axis, dir, ascending, hasAxis := railShapeAxes(rail.shape)
				// 坡道重力（1/128 格/tick²）：上坡减速、下坡加速。
				if hasAxis && ascending {
					if axis == railAxisX {
						v.VelX -= dir * minecartSlopeAccel
					} else {
						v.VelZ -= dir * minecartSlopeAccel
					}
				}
				if rail.name == "minecraft:powered_rail" {
					speed := math.Sqrt(v.VelX*v.VelX + v.VelZ*v.VelZ)
					if rail.powered {
						if speed > 0.01 {
							v.VelX += (v.VelX / speed) * minecartPoweredBoost
							v.VelZ += (v.VelZ / speed) * minecartPoweredBoost
						} else if hasAxis {
							// 静止在通电动力铁轨上且一端紧贴实心方块时，向反方向起步。
							rbx, rbz := int(math.Floor(v.X)), int(math.Floor(v.Z))
							if axis == railAxisX {
								neg := minecartRailSolidAt(w, rbx-1, rail.baseY, rbz)
								pos := minecartRailSolidAt(w, rbx+1, rail.baseY, rbz)
								if neg && !pos {
									v.VelX = minecartPoweredLaunch
								} else if pos && !neg {
									v.VelX = -minecartPoweredLaunch
								}
							} else {
								neg := minecartRailSolidAt(w, rbx, rail.baseY, rbz-1)
								pos := minecartRailSolidAt(w, rbx, rail.baseY, rbz+1)
								if neg && !pos {
									v.VelZ = minecartPoweredLaunch
								} else if pos && !neg {
									v.VelZ = -minecartPoweredLaunch
								}
							}
						}
					} else {
						// 未通电动力铁轨：原版制动（<0.03 直接刹停，否则速度减半）。
						if speed < minecartUnpoweredStop {
							v.VelX, v.VelZ = 0, 0
						} else {
							v.VelX *= minecartUnpoweredBrake
							v.VelZ *= minecartUnpoweredBrake
						}
					}
				} else {
					drag := minecartRailDragEmpty
					if v.Passenger != nil {
						drag = minecartRailDragRidden
					} else if len(v.Storage) > 0 {
						drag = minecartContainerDrag(v)
					}
					v.VelX *= drag
					v.VelZ *= drag
				}
				if v.Passenger != nil {
					if speedSq := v.VelX*v.VelX + v.VelZ*v.VelZ; speedSq > minecartMaxRiderSpeed*minecartMaxRiderSpeed {
						scale := minecartMaxRiderSpeed / math.Sqrt(speedSq)
						v.VelX *= scale
						v.VelZ *= scale
					}
				} else if maxSpeed := float64(s.rules.maxMinecartSpeedValue()) / 10.0; maxSpeed > 0 {
					if speedSq := v.VelX*v.VelX + v.VelZ*v.VelZ; speedSq > maxSpeed*maxSpeed {
						scale := maxSpeed / math.Sqrt(speedSq)
						v.VelX *= scale
						v.VelZ *= scale
					}
				}
				_, _, curve := railCurveAxes(rail.shape)
				applyRailVelocity(v, rail)
				if rail.name == "minecraft:detector_rail" {
					detectorRails = append(detectorRails, detectorRailPress{
						dim: v.Dim,
						pos: [3]int{int(math.Floor(v.X)), rail.baseY, int(math.Floor(v.Z))},
					})
				}
				if v.ItemName == "minecraft:tnt_minecart" && rail.name == "minecraft:activator_rail" && rail.powered {
					var passenger *session
					if v.Passenger != nil {
						passenger = v.Passenger
						passenger.mountedVehicle.Store(0)
						passenger.vehicleInput.Store(0)
						v.Passenger = nil
					}
					destroyed = append(destroyed, destroyedVehicle{
						dim: v.Dim, id: v.ID, x: v.X, y: v.Y, z: v.Z, passenger: passenger,
					})
					// 点燃后矿车实体移除，改为一只引信 80 tick 的 TNT 实体，
					// 由 tickTnts 推进并沿既有爆炸路径结算。
					tntPrimes = append(tntPrimes, tntPrime{dim: v.Dim, x: v.X, y: v.Y, z: v.Z})
					delete(s.vehicles, v.ID)
					continue
				}
				if v.ItemName == "minecraft:command_block_minecart" {
					if v.CommandCooldown > 0 {
						v.CommandCooldown--
					}
					if rail.name == "minecraft:activator_rail" && rail.powered && v.CommandCooldown == 0 {
						v.CommandCooldown = minecartCommandCooldown
					}
				}
				// 漏斗矿车在铁轨上按 8 tick 冷却搬运：向下方容器推出，再从上方
				// 容器/掉落物吸入。通电激活铁轨按原版禁用漏斗矿车（与 TNT
				// 矿车在通电激活铁轨上点燃的条件相反）。
				if v.ItemName == "minecraft:hopper_minecart" {
					disabled := rail.name == "minecraft:activator_rail" && rail.powered
					if !disabled {
						if v.TransferCooldown > 0 {
							v.TransferCooldown--
						}
						if v.TransferCooldown <= 0 && len(v.Storage) == hopperSlots {
							v.TransferCooldown = 0
							cart := hopperMinecartTransfer{
								id:       v.ID,
								dim:      v.Dim,
								pos:      [3]int{int(math.Floor(v.X)), rail.baseY, int(math.Floor(v.Z))},
								gameTick: gameTick,
							}
							copy(cart.slots[:], v.Storage)
							hopperCarts = append(hopperCarts, cart)
						}
					}
				}
				if !curve {
					if ascending {
						v.X += v.VelX
						v.Z += v.VelZ
					} else {
						if v.VelX != 0 {
							dx := w.ClipMove(vehicleBox(v), 0, v.VelX)
							v.X += dx
							if math.Abs(dx-v.VelX) > 1e-6 {
								v.VelX = 0
							}
						}
						if v.VelZ != 0 {
							dz := w.ClipMove(vehicleBox(v), 2, v.VelZ)
							v.Z += dz
							if math.Abs(dz-v.VelZ) > 1e-6 {
								v.VelZ = 0
							}
						}
					}
				}
			} else {
				// 脱轨后按实体重力落地；水平方向同样必须逐轴裁剪，
				// 否则脱轨矿车会直接穿过墙体。
				v.Pitch = 0
				v.VelY -= vehicleGravity
				vBox := vehicleBox(v)
				dx := w.ClipMove(vBox, 0, v.VelX)
				v.X += dx
				vBox.MinX += dx
				vBox.MaxX += dx
				if dx != v.VelX {
					v.VelX = 0
				}
				dz := w.ClipMove(vBox, 2, v.VelZ)
				v.Z += dz
				vBox.MinZ += dz
				vBox.MaxZ += dz
				if dz != v.VelZ {
					v.VelZ = 0
				}
				dy := w.ClipMove(vBox, 1, v.VelY)
				v.Y += dy
				if dy != v.VelY {
					v.VelY = 0
					v.OnGround = true
				} else {
					v.OnGround = false
				}
				v.VelX *= vehicleDrag
				v.VelZ *= vehicleDrag
			}
		} else {
			// 陆地船：船底方块摩擦远高于水面（原版默认 0.6），乘客划桨
			// 仍可推动船，但推进与滑行都明显更慢；腾空时保留原有空气阻尼。
			v.OutOfControlTicks = 0
			friction := vehicleDrag
			if v.Kind == vehicleBoat {
				if turn := boatTurnInput(v); turn != 0 {
					v.DeltaRotation += turn * boatDeltaRotationAccel
				}
				if v.DeltaRotation != 0 {
					v.Yaw += v.DeltaRotation
					v.DeltaRotation *= boatDeltaRotationDecay
					if math.Abs(float64(v.DeltaRotation)) < 1e-3 {
						v.DeltaRotation = 0
					}
				}
				if v.OnGround {
					friction = boatLandFriction
					forward := boatForwardInput(v)
					angle := float64(v.Yaw) * math.Pi / 180
					v.VelX += math.Sin(angle) * forward * boatPaddleAcceleration
					v.VelZ += math.Cos(angle) * forward * boatPaddleAcceleration
				}
			}
			v.VelY -= vehicleGravity
			v.VelX *= friction
			v.VelZ *= friction
			vBox := vehicleBox(v)
			dx := w.ClipMove(vBox, 0, v.VelX)
			v.X += dx
			vBox.MinX += dx
			vBox.MaxX += dx
			if dx != v.VelX {
				v.VelX = 0
			}
			dz := w.ClipMove(vBox, 2, v.VelZ)
			v.Z += dz
			vBox.MinZ += dz
			vBox.MaxZ += dz
			if dz != v.VelZ {
				v.VelZ = 0
			}
			dy := w.ClipMove(vBox, 1, v.VelY)
			v.Y += dy
			if dy != v.VelY {
				v.VelY = 0
				v.OnGround = true
			} else {
				v.OnGround = false
			}
		}
		if moving := math.Abs(v.VelX)+math.Abs(v.VelZ) > 1e-4; moving {
			box := vehicleBox(v)
			for _, m := range s.mobs {
				if m == nil || m.Dead || m.Dim != v.Dim {
					continue
				}
				if m.X+0.3 <= box.MinX || m.X-0.3 >= box.MaxX ||
					m.Z+0.3 <= box.MinZ || m.Z-0.3 >= box.MaxZ ||
					m.Y+1.95 <= box.MinY || m.Y >= box.MaxY {
					continue
				}
				dx, dz := f26VehiclePushOffset(v.X, v.Z, m.X, m.Z)
				if dx == 0 && dz == 0 {
					continue
				}
				mBox := mobBox(m.X, m.Y, m.Z)
				if d := w.ClipMove(mBox, 0, dx); d != 0 {
					m.X += d
					mBox.MinX += d
					mBox.MaxX += d
				}
				if d := w.ClipMove(mBox, 2, dz); d != 0 {
					m.Z += d
				}
				mobPushes = append(mobPushes, r1406VehicleSync{
					id: m.ID, dim: v.Dim,
					x: m.X, y: m.Y, z: m.Z,
					yaw: m.Yaw, pitch: m.Pitch, onGround: true,
				})
			}
			for _, p := range players {
				if p == nil || p == v.Passenger || p == v.Passenger2 || p.isDead() ||
					p.mountedVehicle.Load() != 0 || p.dimensionID() != v.Dim ||
					p.gameModeID() == uint8(config.GameModeSpectator) {
					continue
				}
				px, py, pz, _, _ := p.playerPosition()
				if !f26VehicleBoxesOverlap(box, playerBox(px, py, pz)) {
					continue
				}
				dx, dz := f26VehiclePushOffset(v.X, v.Z, px, pz)
				if dx == 0 && dz == 0 {
					continue
				}
				playerPushes = append(playerPushes, pushedPlayer{player: p, dx: dx, dz: dz})
			}
		}
		if v.Kind == vehicleMinecart && v.Passenger != nil {
			if railChecked && int(math.Floor(v.X)) == railBX && int(math.Floor(v.Z)) == railBZ && (!onRail || int(math.Floor(v.Y)) == lastRail.baseY) {
				if onRail && lastRail.name == "minecraft:activator_rail" && lastRail.powered {
					activatorEjects = append(activatorEjects, v.Passenger)
				}
			} else if rail, ok := s.minecartRailAt(w, v); ok && rail.name == "minecraft:activator_rail" && rail.powered {
				activatorEjects = append(activatorEjects, v.Passenger)
			}
		}
		// 载具间碰撞与动量传递（按 ID 顺序每对只结算一次，保证确定性）。
		if len(vehicleList) > 1 {
			box := vehicleBox(v)
			for _, other := range vehicleList {
				if other.ID <= v.ID || other.Dim != v.Dim {
					continue
				}
				if math.Abs(other.X-v.X) > 2.5 || math.Abs(other.Z-v.Z) > 2.5 || math.Abs(other.Y-v.Y) > 2.5 {
					continue
				}
				if !f26VehicleBoxesOverlap(box, vehicleBox(other)) {
					continue
				}
				dx, dz := f26VehiclePushOffset(v.X, v.Z, other.X, other.Z)
				if dx == 0 && dz == 0 {
					continue
				}
				v.VelX -= dx
				v.VelZ -= dz
				other.VelX += dx
				other.VelZ += dz
			}
		}
		hasPassenger := false
		for seat, passenger := range f26VehiclePassengers(v) {
			if passenger != nil {
				hasPassenger = true
				seatX, seatY, seatZ := f26VehicleSeatPosition(v, seat)
				updates = append(updates, vehicleUpdate{
					id:       v.ID,
					dim:      v.Dim,
					x:        v.X,
					y:        v.Y,
					z:        v.Z,
					velX:     v.VelX,
					velY:     v.VelY,
					velZ:     v.VelZ,
					yaw:      v.Yaw,
					pitch:    v.Pitch,
					onGround: v.OnGround,
					seatX:    seatX,
					seatY:    seatY,
					seatZ:    seatZ,
					player:   passenger,
				})
			}
		}
		if !hasPassenger {
			moved := math.Abs(v.X-prevX) > 1e-6 || math.Abs(v.Y-prevY) > 1e-6 || math.Abs(v.Z-prevZ) > 1e-6 ||
				math.Abs(float64(v.Yaw-prevYaw)) > 1e-3 || math.Abs(float64(v.Pitch-prevPitch)) > 1e-3
			if moved {
				unmannedSyncs = append(unmannedSyncs, r1406VehicleSync{
					id: v.ID, dim: v.Dim,
					x: v.X, y: v.Y, z: v.Z,
					vx: v.VelX, vy: v.VelY, vz: v.VelZ,
					yaw: v.Yaw, pitch: v.Pitch, onGround: v.OnGround,
				})
			}
		}
	}
	s.entityMu.Unlock()
	var buf *[]byte
	if len(mobPushes) > 0 || len(updates) > 0 || len(unmannedSyncs) > 0 {
		buf = packetBufferPool.Get().(*[]byte)
		defer packetBufferPool.Put(buf)
	}
	if len(mobPushes) > 0 {
		broadcastPlayers := s.r1406JoinedPlayers(players)
		for _, push := range mobPushes {
			packet := protocol.AppendEntityPositionSync((*buf)[:0], push.id, push.x, push.y, push.z, 0, 0, 0, push.yaw, push.pitch, push.onGround)
			*buf = packet
			s.broadcastToNearby(push.dim, packet, push.x, push.z, broadcastPlayers)
		}
	}
	for _, push := range playerPushes {
		push.player.tryWrite(protocol.EncodeEntityVelocity(push.player.entityID, push.dx, 0, push.dz))
	}
	s.tickHopperMinecartTransfers(hopperCarts)
	for _, press := range detectorRails {
		if w := s.worldFor(press.dim); w != nil {
			s.updateDetectorRail(w, press)
		}
	}
	if len(destroyed) > 0 {
		broadcastPlayers := s.r1406JoinedPlayers(players)
		for _, gone := range destroyed {
			s.closeEntityContainer(gone.dim, gone.id)
			if gone.passenger != nil {
				gone.passenger.setPlayerPosition(gone.x, gone.y+0.7, gone.z, gone.passenger.pitchOrZero(), 0)
				gone.passenger.resetMovementState()
				gone.passenger.resyncPosition()
				s.broadcastToNearby(gone.dim, protocol.EncodeSetPassengers(gone.id, nil), gone.x, gone.z, broadcastPlayers)
			}
			var idBuf [1]int32
			idBuf[0] = gone.id
			s.broadcastToNearby(gone.dim, protocol.EncodeRemoveEntities(idBuf[:]), gone.x, gone.z, broadcastPlayers)
		}
	}
	for _, prime := range tntPrimes {
		if s.tntsEnabled {
			s.spawnPrimedTnt(prime.dim, prime.x, prime.y, prime.z, false)
		} else {
			// 注册表缺少 TNT 实体类型时退化为立即爆炸，保持原有行为。
			s.explode(prime.dim, prime.x, prime.y, prime.z, tntExplosionRadius, tntExplosionPower, "TNT Minecart", false)
		}
	}
	for _, player := range activatorEjects {
		s.dismountVehicle(player)
	}
	for _, u := range updates {
		u.player.setPlayerPosition(u.seatX, u.seatY, u.seatZ, u.yaw, u.pitch)
		packet := protocol.AppendEntityPositionSync((*buf)[:0], u.id, u.x, u.y, u.z, u.velX, u.velY, u.velZ, u.yaw, u.pitch, u.onGround)
		*buf = packet
		s.broadcastToNearby(u.dim, packet, u.x, u.z, players)
	}
	for _, syncPkt := range unmannedSyncs {
		packet := protocol.AppendEntityPositionSync((*buf)[:0], syncPkt.id, syncPkt.x, syncPkt.y, syncPkt.z, syncPkt.vx, syncPkt.vy, syncPkt.vz, syncPkt.yaw, syncPkt.pitch, syncPkt.onGround)
		*buf = packet
		s.broadcastToNearby(syncPkt.dim, packet, syncPkt.x, syncPkt.z, players)
	}
}

// mountedMobFloatsInWater 报告 1.21.11 被玩家骑乘时在水中是否保持浮力不下沉：
// 马/驴/骡/骆驼/僵尸马/骆驼尸壳在水中不下沉；骷髅马仍保持水下下沉。
func mountedMobFloatsInWater(kind mobKind) bool {
	switch kind {
	case mobHorse, mobDonkey, mobMule, mobCamel, mobZombieHorse, mobCamelHusk:
		return true
	default:
		return false
	}
}

// tickMountedMobWaterBuoyancy 在坐骑浸入水中时应用 1.21.11 浮力/下沉规则。
// 调用方必须持有 entityMu。
func tickMountedMobWaterBuoyancy(w *world.World, m *mob) bool {
	if w == nil || m == nil || m.Passenger == nil || !mobBoxHasWater(w, mobBox(m.X, m.Y, m.Z)) {
		return false
	}
	if mountedMobFloatsInWater(m.Kind) {
		if m.HorseJumpVelY < 0 {
			m.HorseJumpVelY = 0
		}
		dy := w.ClipMove(mobBox(m.X, m.Y, m.Z), 1, 0.04)
		m.Y += dy
		return math.Abs(dy) > 1e-9
	}
	if m.Kind == mobSkeletonHorse {
		dy := w.ClipMove(mobBox(m.X, m.Y, m.Z), 1, -0.04)
		m.Y += dy
		return math.Abs(dy) > 1e-9
	}
	return false
}

func allJoinedSessions(players []*session) bool {
	for _, p := range players {
		if p == nil || !p.isJoined() {
			return false
		}
	}
	return true
}

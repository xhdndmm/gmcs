//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"math"
)

// 1.21.11 Play 阶段实体与伤害相关的 clientbound 包 ID。
const (
	// PlayPacketIDAddEntity 是 Add Entity（生成实体）。
	PlayPacketIDAddEntity = 0x01
	// PlayPacketIDAnimate 是 Animate（挥手等动画）。
	PlayPacketIDAnimate = 0x02
	// PlayPacketIDDamageEvent 是 Damage Event。
	PlayPacketIDDamageEvent = 0x19
	// PlayPacketIDEntityEvent 是 Entity Event（死亡动画等状态）。
	PlayPacketIDEntityEvent = 0x22
	// PlayPacketIDEntityPositionSync 是 Entity Position Sync（绝对坐标 + 速度）。
	PlayPacketIDEntityPositionSync = 0x23
	// PlayPacketIDHurtAnimation 是 Hurt Animation（受伤闪红）。
	PlayPacketIDHurtAnimation = 0x29
	// PlayPacketIDInitializeWorldBorder 是 Initialize World Border（初始化世界边界）。
	PlayPacketIDInitializeWorldBorder = 0x2A
	// PlayPacketIDEntityDestroy 是 Remove Entities（移除实体）。
	PlayPacketIDEntityDestroy = 0x4B
	// PlayPacketIDRespawn 是 Respawn（重生）。
	PlayPacketIDRespawn = 0x50
	// PlayPacketIDEntityHeadRotation 是 Rotate Head（头部朝向）。
	PlayPacketIDEntityHeadRotation = 0x51
	// PlayPacketIDEntityMetadata 是 Set Entity Data（实体元数据）。
	PlayPacketIDEntityMetadata = 0x61
	// PlayPacketIDUpdateHealth 是 Set Health（生命/饥饿/饱食度）。
	PlayPacketIDUpdateHealth = 0x66
	// PlayPacketIDEntitySoundEffect 是 Entity Sound Effect。
	PlayPacketIDEntitySoundEffect = 0x72
	// PlayPacketIDSoundEffect 是 Sound Effect（按坐标播放）。
	PlayPacketIDSoundEffect = 0x73
)

// Play 阶段实体交互相关的 serverbound 包 ID。
const (
	// PlayServerboundPacketIDInteract 是 Interact（攻击/交互实体；旧名 Use Entity）。
	PlayServerboundPacketIDInteract = 0x19
)

// 实体事件（Entity Event 包）中常用的状态码。
const (
	// EntityEventDeath 是生物死亡动画。
	EntityEventDeath = 3
	// EntityEventLove 是动物求偶的爱心粒子事件。
	// EntityEventVillagerHappy 是村民开心/职业变更的绿色粒子事件（1.21.11 Villager byte 14）。
	EntityEventVillagerHappy = 14
	EntityEventLove          = 18
	// EntityEventGoatRamStart 是山羊进入低头冲撞（Ram）动画的事件：1.21.11
	// Goat.handleEntityEvent 收到 58 后开始播放低头动画。
	EntityEventGoatRamStart = 58
	// EntityEventGoatRamEnd 是山羊结束冲撞动画的事件（Goat 收到 59 后恢复
	// 平时姿态）。
	EntityEventGoatRamEnd = 59
	// EntityEventArmadilloPeek 是犰狳在 scared 状态下的窥视动画事件
	// （1.21.11 Armadillo.handleEntityEvent 的 byte 64）。
	EntityEventArmadilloPeek = 64
	// EntityEventCreakingSway 是绑定心脏的鸣骇者受击摇晃动画事件（1.21.11 Creaking.handleEntityEvent 的 byte 66）。
	EntityEventCreakingSway = 66
)

// Interact 动作（Interact 包的第二个 varint）。
const (
	InteractActionInteract   = 0
	InteractActionAttack     = 1
	InteractActionInteractAt = 2
)

// 声音类别（soundSource）。
const (
	SoundCategoryMaster  = 0
	SoundCategoryMusic   = 1
	SoundCategoryRecord  = 2
	SoundCategoryWeather = 3
	SoundCategoryBlock   = 4
	SoundCategoryHostile = 5
	SoundCategoryNeutral = 6
	SoundCategoryPlayer  = 7
	SoundCategoryAmbient = 8
	SoundCategoryVoice   = 9
	SoundCategoryUI      = 10
)

// LpVec3（低精度向量）常量，与 1.21.2+ 的官方实现一致。
const (
	lpVec3MinValue     = 3.051944088384301e-5
	lpVec3MaxValue     = 1.7179869183e10
	lpVec3QuantizedMax = 32766.0
)

// appendLpVec3 追加低精度向量（1.21.2+：全零为单字节 0x00，否则
// 6 字节打包值，尺度 >3 时追加一个 VarInt）。
// 字段布局参考 node-minecraft-protocol 的 lpVec3 实现。
// writeLpVec3 writes a 1.21.2+ low-precision vector into buf and returns its byte length.
func writeLpVec3(buf *[11]byte, x, y, z float64) int {
	x, y, z = sanitizeLpVec3(x), sanitizeLpVec3(y), sanitizeLpVec3(z)
	maxValue := x
	if maxValue < 0 {
		maxValue = -maxValue
	}
	if ay := y; ay < 0 {
		if -ay > maxValue {
			maxValue = -ay
		}
	} else if ay > maxValue {
		maxValue = ay
	}
	if az := z; az < 0 {
		if -az > maxValue {
			maxValue = -az
		}
	} else if az > maxValue {
		maxValue = az
	}
	if maxValue < lpVec3MinValue {
		buf[0] = 0x00
		return 1
	}
	scale := math.Ceil(maxValue)
	var markers uint64
	if scale > 3 {
		markers = uint64(int64(scale))%4 | 4
	} else {
		markers = uint64(int64(scale))
	}
	invScale := 1.0 / scale
	packed := markers +
		packLpVec3(x*invScale)*0x8 +
		packLpVec3(y*invScale)*0x40000 +
		packLpVec3(z*invScale)*0x200000000
	p32 := uint32(packed >> 16)
	buf[0] = byte(packed)
	buf[1] = byte(packed >> 8)
	buf[2] = byte(p32 >> 24)
	buf[3] = byte(p32 >> 16)
	buf[4] = byte(p32 >> 8)
	buf[5] = byte(p32)
	if scale > 3 {
		v := AppendVarInt(buf[:6], int32(math.Floor(scale/4)))
		return len(v)
	}
	return 6
}

func appendLpVec3(dst []byte, x, y, z float64) []byte {
	var buf [11]byte
	n := writeLpVec3(&buf, x, y, z)
	return append(dst, buf[:n]...)
}

func packLpVec3(value float64) uint64 {
	return uint64(math.Round((value*0.5 + 0.5) * lpVec3QuantizedMax))
}

func sanitizeLpVec3(value float64) float64 {
	if value != value { // NaN check without calling math.IsNaN
		return 0
	}
	if value < -lpVec3MaxValue {
		return -lpVec3MaxValue
	}
	if value > lpVec3MaxValue {
		return lpVec3MaxValue
	}
	return value
}

// angleByte 把角度（度）转换为 1/256 圈的字节角度。
func angleByte(degrees float32) byte {
	if !isFinite32(degrees) {
		return 0
	}
	return byte(int8(math.Round(float64(degrees) * 256 / 360)))
}

// EncodeAddEntity 编码 Add Entity 包（1.21.9+：位置后跟低精度速度向量）。
// velocity 为方块/tick。对象数据为 0（大多数实体类型不使用该字段）。
func EncodeAddEntity(id int32, uuid [16]byte, typeID int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32) []byte {
	return EncodeAddEntityWithData(id, uuid, typeID, x, y, z,
		velocityX, velocityY, velocityZ, yaw, pitch, 0)
}

// AppendAddEntity 把 Add Entity 包追加到 dst（调用方可传池化/栈上缓冲实现零分配）。
func AppendAddEntity(dst []byte, id int32, uuid [16]byte, typeID int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32) []byte {
	return AppendAddEntityWithData(dst, id, uuid, typeID, x, y, z,
		velocityX, velocityY, velocityZ, yaw, pitch, 0)
}

func putVarIntAt(dst []byte, pos int, value int32) int {
	encoded := uint32(value)
	if encoded <= 0x7f {
		dst[pos] = byte(encoded)
		return pos + 1
	}
	for encoded > 0x7f {
		dst[pos] = byte(encoded&0x7f) | 0x80
		pos++
		encoded >>= 7
	}
	dst[pos] = byte(encoded & 0x7f)
	return pos + 1
}

// EncodeAddEntityWithData 编码带对象数据（object data，VarInt）的 Add Entity 包。
// 对象数据的语义由实体类型决定：落方块（FallingBlockEntity）用方块状态 ID。
func EncodeAddEntityWithData(id int32, uuid [16]byte, typeID int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32, objectData int32) []byte {
	var velBuf [11]byte
	velLen := writeLpVec3(&velBuf, velocityX, velocityY, velocityZ)
	size := 1 + varIntLen(id) + 16 + varIntLen(typeID) + 24 + velLen + 3 + varIntLen(objectData)
	packet := make([]byte, size)
	pos := 0
	packet[pos] = PlayPacketIDAddEntity
	pos++
	pos = putVarIntAt(packet, pos, id)
	copy(packet[pos:], uuid[:])
	pos += 16
	pos = putVarIntAt(packet, pos, typeID)
	binary.BigEndian.PutUint64(packet[pos:], math.Float64bits(x))
	binary.BigEndian.PutUint64(packet[pos+8:], math.Float64bits(y))
	binary.BigEndian.PutUint64(packet[pos+16:], math.Float64bits(z))
	pos += 24
	copy(packet[pos:], velBuf[:velLen])
	pos += velLen
	yb := angleByte(yaw)
	packet[pos] = angleByte(pitch)
	packet[pos+1] = yb
	packet[pos+2] = yb
	pos += 3
	putVarIntAt(packet, pos, objectData)
	return packet
}

// AppendAddEntityWithData 把带对象数据的 Add Entity 包追加到 dst。
func AppendAddEntityWithData(dst []byte, id int32, uuid [16]byte, typeID int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32, objectData int32) []byte {
	var velBuf [11]byte
	velLen := writeLpVec3(&velBuf, velocityX, velocityY, velocityZ)
	packet := AppendVarInt(dst, int32(PlayPacketIDAddEntity))
	packet = AppendVarInt(packet, id)
	packet = append(packet, uuid[:]...)
	packet = AppendVarInt(packet, typeID)
	var coords [24]byte
	binary.BigEndian.PutUint64(coords[0:], math.Float64bits(x))
	binary.BigEndian.PutUint64(coords[8:], math.Float64bits(y))
	binary.BigEndian.PutUint64(coords[16:], math.Float64bits(z))
	packet = append(packet, coords[:]...)
	packet = append(packet, velBuf[:velLen]...)
	yb := angleByte(yaw)
	packet = append(packet, angleByte(pitch), yb, yb) // head yaw
	return AppendVarInt(packet, objectData)
}

// EntityPositionSyncMaxSize 是 Entity Position Sync 包的编码上限
// （包 ID 2 + 实体 ID 5 + 6×float64 48 + 2×float32 8 + bool 1）。
const EntityPositionSyncMaxSize = 63

// EncodeEntityPositionSync 编码 Entity Position Sync 包：
// 绝对坐标、速度（方块/tick）、视角与是否着地。
func EncodeEntityPositionSync(id int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32, onGround bool) []byte {
	return AppendEntityPositionSync(make([]byte, 0, EntityPositionSyncMaxSize),
		id, x, y, z, velocityX, velocityY, velocityZ, yaw, pitch, onGround)
}

// AppendEntityPositionSync 把 Entity Position Sync 包追加到 dst
// （调用方可传池化/栈上缓冲，实现移动广播零堆分配）。
func AppendEntityPositionSync(dst []byte, id int32, x, y, z, velocityX, velocityY, velocityZ float64, yaw, pitch float32, onGround bool) []byte {
	var buf [EntityPositionSyncMaxSize]byte
	buf[0] = PlayPacketIDEntityPositionSync
	pos := putVarIntAt(buf[:], 1, id)
	binary.BigEndian.PutUint64(buf[pos:], math.Float64bits(x))
	binary.BigEndian.PutUint64(buf[pos+8:], math.Float64bits(y))
	binary.BigEndian.PutUint64(buf[pos+16:], math.Float64bits(z))
	binary.BigEndian.PutUint64(buf[pos+24:], math.Float64bits(velocityX))
	binary.BigEndian.PutUint64(buf[pos+32:], math.Float64bits(velocityY))
	binary.BigEndian.PutUint64(buf[pos+40:], math.Float64bits(velocityZ))
	binary.BigEndian.PutUint32(buf[pos+48:], math.Float32bits(yaw))
	binary.BigEndian.PutUint32(buf[pos+52:], math.Float32bits(pitch))
	if onGround {
		buf[pos+56] = 1
	}
	return append(dst, buf[:pos+57]...)
}

// EncodeEntityDestroy 编码 Remove Entities 包。
func EncodeEntityDestroy(ids []int32) []byte {
	size := 1 + varIntLen(int32(len(ids)))
	for _, id := range ids {
		if uint32(id) <= 0x7f {
			size++
		} else {
			size += varIntLen(id)
		}
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDEntityDestroy
	pos := putVarIntAt(packet, 1, int32(len(ids)))
	for _, id := range ids {
		pos = putVarIntAt(packet, pos, id)
	}
	return packet
}

// EntityMetadataSharedFlagsIndex 是 Entity.DATA_SHARED_FLAGS_ID 的元数据
// 索引（0，Byte）：bit0 着火、bit1 潜行、bit3 疾跑、bit5 隐身、bit6 发光。
const EntityMetadataSharedFlagsIndex = 0

// EntityMetadataDragonPhaseIndex 是原版 EnderDragon.DATA_PHASE 的实体元数据索引。
const EntityMetadataDragonPhaseIndex = 16

// EntityMetadataLivingFlagsIndex 是 LivingEntity.DATA_LIVING_ENTITY_FLAGS 的
// 元数据索引（8，Byte）：bit0 主手使用中、bit1 副手使用中。
const EntityMetadataLivingFlagsIndex = 8

// EntityMetadataSleepingPosIndex 是 LivingEntity.DATA_SLEEPING_POS_ID 的
// 实体元数据索引（Optional<BlockPos>，类型 11）。
const EntityMetadataSleepingPosIndex = 14

// EntityMetadataItemStackIndex 是物品实体（minecraft:item）Item 字段的
// 元数据索引（基类实体占用 0–7；见 wiki 的实体元数据表）。
// 只适用于 minecraft:item：物品展示框的 Item 字段在 HangingEntity 的
// DATA_DIRECTION（8）之后，索引为 EntityMetadataItemFrameItemIndex。
const EntityMetadataItemStackIndex = 8

// EntityMetadataXPValueIndex 是经验球（minecraft:experience_orb）Data Value
// 字段的元数据索引（基类实体占用 0–7，经验球只定义这一个字段，因此也是 8）。
const EntityMetadataXPValueIndex = 8

// EncodeEntityMetadataItem 编码 Set Entity Data 包，设置物品实体的
// Item 字段（槽位数据由 item.Stack.AppendSlot 编码；元数据类型 7 = item_stack）。
func EncodeEntityMetadataItem(id int32, slotData []byte) []byte {
	return EncodeEntityMetadataItemAt(id, EntityMetadataItemStackIndex, slotData)
}

// EncodeEntityMetadataItemAt 编码指定索引的 item_stack 元数据。
// 展示实体（item_display）使用索引 23。
func EncodeEntityMetadataItemAt(id int32, index uint8, slotData []byte) []byte {
	size := 4 + varIntLen(id) + len(slotData)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, 7) // 元数据类型：item_stack
	packet = append(packet, slotData...)
	return append(packet, 0xFF) // 元数据数组结束标记
}

// EntityMetadataSkinPartsIndex 是玩家（Avatar 基类）Displayed Skin Parts 字段的
// 元数据索引（0–7 基类、8–14 生物、15 主手、16 皮肤层；见 wiki 实体元数据表）。
const EntityMetadataSkinPartsIndex = 16

// EncodeEntityMetadataByte 编码 Set Entity Data 包，设置单个字节元数据字段
// （元数据类型 0 = byte）。
func EncodeEntityMetadataByte(id int32, index uint8, value byte) []byte {
	if id >= 0 && id < 128 {
		return []byte{PlayPacketIDEntityMetadata, byte(id), index, 0, value, 0xFF}
	}
	packet := make([]byte, 0, 5+varIntLen(id))
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	return append(packet, index, 0, value, 0xFF) // 元数据数组结束标记
}

// EntityMetadataBoatPaddleLeftIndex / Right 是船的两个划桨布尔字段。
// 1.21.11 AbstractBoat 继承 VehicleEntity，0–7 是 Entity 基类字段，之后依次是
// 8=DATA_ID_HURT（VarInt）、9=DATA_ID_HURTDIR（VarInt）、10=DATA_ID_DAMAGE
// （Float）、11=DATA_ID_PADDLE_LEFT（Boolean）、12=DATA_ID_PADDLE_RIGHT
// （Boolean）、13=DATA_ID_BUBBLE_TIME（VarInt）。用 8/9 发送 Boolean 会让
// 客户端按 VarInt 解码布尔字段，直接报网络协议错误并断开连接。
const (
	EntityMetadataBoatPaddleLeftIndex  = 11
	EntityMetadataBoatPaddleRightIndex = 12
)

// EntityMetadataPoseIndex 是 Entity Pose 字段（索引 6，POSE 枚举；
// 0=standing、1=fall_flying、2=sleeping 等，对应 1.21.11 Pose 枚举序号）。
const EntityMetadataPoseIndex = 6

// EntityMetadataTamableFlagsIndex 是 TamableAnimal 的 flags 元数据索引
// （1=sitting，4=tamed）；猫/狼/鹦鹉等驯服状态使用。
const EntityMetadataTamableFlagsIndex = 17

// EntityMetadataOcelotTrustingIndex 是 1.21.11 Ocelot.DATA_TRUSTING 的
// 元数据索引（17，类型 Boolean）。豹猫直接继承 Animal（不是
// TamableAnimal），索引 17 是布尔值；把它按 TamableAnimal 的 Byte flags
// 发送会让客户端解码 set_entity_data 失败并断开连接。
const EntityMetadataOcelotTrustingIndex = 17

// EntityMetadataPlayerMainHandIndex 是玩家主手字段（索引 15）。
// 1.21.11 的 HumanoidArm 是枚举序列化器（类型 38），不是 byte。
const EntityMetadataPlayerMainHandIndex = 15

// EntityMetadataHumanoidArmType 是 EntityDataSerializers.HUMANOID_ARM 的协议 ID。
const EntityMetadataHumanoidArmType = 38

// EncodeEntityMetadataHumanoidArm 编码玩家主手枚举元数据（0=左，1=右）。
func EncodeEntityMetadataHumanoidArm(id int32, index uint8, arm int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataHumanoidArmType, arm)
}

// EntityMetadataPoseType 是 EntityDataSerializers.POSE 的协议 ID。
const EntityMetadataPoseType = 20

// EncodeEntityMetadataPose 编码 Pose 枚举元数据；payload 使用枚举序号。
func EncodeEntityMetadataPose(id int32, index uint8, pose int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataPoseType, pose)
}

// EntityMetadataDirectionType 是 EntityDataSerializers.DIRECTION 的协议 ID。
const EntityMetadataDirectionType = 12

// EncodeEntityMetadataDirection 编码 Direction 枚举元数据。
func EncodeEntityMetadataDirection(id int32, index uint8, direction int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataDirectionType, direction)
}

// EntityMetadataPaintingVariantType 是 1.21.11 painting_variant registry
// holder 序列化器的协议 ID。
const EntityMetadataPaintingVariantType = 30

// EncodeEntityMetadataPaintingVariant 编码 painting_variant registry holder；
// 注册表 holder 的线上值是同步注册表索引 + 1（0 表示直接值）。
func EncodeEntityMetadataPaintingVariant(id int32, index uint8, variant int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataPaintingVariantType, variant+1)
}

// EntityMetadataFrogVariantIndex 是 1.21.11 Frog.DATA_VARIANT_ID 的索引：
// Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16，Frog 的第一个
// 字段为 17（官方 server-1.21.11.jar 的 Frog.defineSynchedData 与
// SynchedEntityData 的父类访问器计数核对）。
const EntityMetadataFrogVariantIndex = 17

// EntityMetadataFrogVariantType 是 EntityDataSerializers.FROG_VARIANT
// （Holder<FrogVariant>）的协议 ID；官方 EntityDataSerializers.<clinit>
// 的注册顺序为 25。
const EntityMetadataFrogVariantType = 25

// EncodeEntityMetadataFrogVariant 编码 Frog DATA_VARIANT_ID 的
// Holder<FrogVariant> 负载。官方 EntityDataSerializers.FROG_VARIANT 使用
// ByteBufCodecs.holderRegistry，线上值是同步注册表 ID（0 起始，无 +1）。
func EncodeEntityMetadataFrogVariant(id int32, index uint8, registryID int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataFrogVariantType, registryID)
}

// EntityMetadataProfileType 是 1.21.11 ResolvableProfile 的协议 ID。
const EntityMetadataProfileType = 37

// EncodeEntityMetadataProfile 编码 ResolvableProfile 元数据负载。
func EncodeEntityMetadataProfile(id int32, index uint8, profile []byte) []byte {
	size := 3 + varIntLen(id) + varIntLen(EntityMetadataProfileType) + len(profile)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index)
	packet = AppendVarInt(packet, EntityMetadataProfileType)
	packet = append(packet, profile...)
	return append(packet, 0xFF)
}

// AppendString 追加一个带 VarInt 长度的协议字符串。
func AppendString(dst []byte, value string) []byte {
	dst = AppendVarInt(dst, int32(len(value)))
	return append(dst, value...)
}

func encodeEntityMetadataVarIntType(id int32, index uint8, dataType, value int32) []byte {
	if id >= 0 && id < 128 && dataType >= 0 && dataType < 128 && value >= 0 && value < 128 {
		return []byte{PlayPacketIDEntityMetadata, byte(id), index, byte(dataType), byte(value), 0xFF}
	}
	size := 3 + varIntLen(id) + varIntLen(dataType) + varIntLen(value)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index)
	packet = AppendVarInt(packet, dataType)
	packet = AppendVarInt(packet, value)
	return append(packet, 0xFF)
}

// EntityMetadataHealthIndex 是 LivingEntity 的生命值字段（索引 9，Float）。
// 玩家死亡时向观察者同步 0 以便客户端播放倒地状态。
const EntityMetadataHealthIndex = 9

// EntityMetadataArrowCountIndex 是 LivingEntity.DATA_ARROW_COUNT_ID
// （索引 12，VarInt）：插在实体身上的箭数量。
const EntityMetadataArrowCountIndex = 12

// EntityMetadataSpellCastingIndex 是 SpellcasterIllager.DATA_SPELL_CASTING_ID
// （索引 17，Byte）。1.21.11 中 IllagerSpell 枚举序号：NONE=0、DISAPPEAR=4、
// BLINDNESS=5；Evoker 的 SUMMON_VEX/FANGS/WOLOLO 分别为 1/2/3。客户端的
// 施法手臂姿态与粒子颜色由该字段驱动，服务端必须在开始/结束施法时同步。
const EntityMetadataSpellCastingIndex = 17

// EntityMetadataSalmonVariantIndex 是 Salmon.DATA_TYPE（索引 17，Int/VarInt）：
// 0=small、1=medium（默认）、2=large；客户端据此缩放鲑鱼模型尺寸。
const EntityMetadataSalmonVariantIndex = 17

// EntityMetadataArrowEffectColorIndex 是药水箭（Arrow）ID_EFFECT_COLOR 的
// 元数据索引（11，INT）：药水颜色的 ARGB 值，-1 表示无粒子效果。AbstractArrow
// 家族（箭/光灵箭/三叉戟）的索引 8 是 DATA_ID_FLAGS（Byte），不是 item_stack；
// 向索引 8 发送 item_stack 会让真实客户端报网络协议错误断线（issue 52/57 同类）。
const EntityMetadataArrowEffectColorIndex = 11

// EntityMetadataArrowInGroundIndex 是 AbstractArrow.IN_GROUND 的元数据索引
// （10，Boolean）：箭矢/三叉戟命中方块后插在地上时为 true。原版插地的箭矢
// 停止移动、可被玩家走进拾取，1200 tick 后静默消失（不生成掉落物）。
const EntityMetadataArrowInGroundIndex = 10

// ThrownTrident 的附魔同步字段（官方客户端 jar 反射导出）：Entity 0–7、
// AbstractArrow 的 ID_FLAGS(8, Byte)/PIERCE_LEVEL(9, Byte)/IN_GROUND(10,
// Boolean) 之后，ID_LOYALTY 是 11（Byte），ID_FOIL 是 12（Boolean）。
// 原版三叉戟物品不通过元数据同步（客户端用默认三叉戟模型渲染）。
const (
	// EntityMetadataTridentLoyaltyIndex 是 ThrownTrident.ID_LOYALTY（Byte）。
	EntityMetadataTridentLoyaltyIndex = 11
	// EntityMetadataTridentFoilIndex 是 ThrownTrident.ID_FOIL（Boolean）。
	EntityMetadataTridentFoilIndex = 12
)

// EntityMetadataPlayerAbsorptionIndex 是玩家吸收生命值字段（索引 17，float）。
const EntityMetadataPlayerAbsorptionIndex = 17

// EntityMetadataPlayerScoreIndex 是玩家分数字段（索引 18，VarInt）。
const EntityMetadataPlayerScoreIndex = 18

// 玩家肩乘鹦鹉字段（1.21.11 Player.DATA_SHOULDER_PARROT_LEFT/RIGHT）。
// 索引 19/20：Entity 0–7、LivingEntity 8–14、Avatar 主手 15/皮肤层 16、
// Player 吸收 17/分数 18 之后依次注册。字段类型是
// EntityDataSerializers.OPTIONAL_UNSIGNED_INT（协议 ID 19），负载为鹦鹉
// Parrot.Variant 的序号；缺席表示该肩没有鹦鹉。
const (
	EntityMetadataPlayerShoulderParrotLeftIndex  = 19
	EntityMetadataPlayerShoulderParrotRightIndex = 20
)

// EntityMetadataOptionalIntType 是 EntityDataSerializers.OPTIONAL_UNSIGNED_INT
// 的协议 ID（1.21.11 EntityDataSerializers.<clinit> 的注册顺序 19）。
const EntityMetadataOptionalIntType = 19

// EncodeEntityMetadataOptionalInt 编码 OptionalInt 元数据：缺席写 0，
// 存在写 value+1（与官方 OptionalInt 序列化器一致）。
func EncodeEntityMetadataOptionalInt(id int32, index uint8, value *int32) []byte {
	v := int32(0)
	if value != nil {
		v = *value + 1
	}
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataOptionalIntType, v)
}

// EntityMetadataLivingHealthIndex 是 LivingEntity health 字段（索引 9，
// float）。原版客户端用该值计算狼尾巴角度等表现；gmcs 只对狼发送该字段，
// 让原版客户端的 Wolf.getTailAngle() 能随伤害/治疗更新。
const EntityMetadataLivingHealthIndex = 9

// EntityMetadataStriderSuffocatingIndex 是 1.21.11 Strider.DATA_SUFFOCATING
// 的索引：Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16、Animal 无
// 字段；Strider 先注册 DATA_BOOST_TIME（17），再注册 DATA_SUFFOCATING（18）。
// 布尔值为 true 时客户端播放颤抖动画，原版同时对移动速度应用 -34% 修饰。
const EntityMetadataStriderSuffocatingIndex = 18

// EntityMetadataSlimeSizeIndex 是史莱姆/岩浆怪 Size 字段（索引 16，VarInt）。
const EntityMetadataSlimeSizeIndex = 16

// 1.21.11 猪鞍不再使用实体元数据：官方客户端 jar 的 Pig.defineSynchedData
// 只注册 DATA_BOOST_TIME(17, INT) 与 DATA_VARIANT_ID(18, Holder<PigVariant>)，
// 鞍存放在 EquipmentSlot.SADDLE（协议槽 7），由 Set Equipment 包同步。
// 索引 17 发送 VarInt 会写进客户端的胡萝卜钓竿加速计时而不是鞍。

// EncodeEntityMetadataVarInt 编码 Set Entity Data 包，设置单个 VarInt 元数据
// 字段（元数据类型 1 = varint）；用于玩家的氧气值（索引 1）。
func EncodeEntityMetadataVarInt(id int32, index uint8, value int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, 1, value)
}

// EncodeEntityMetadataFloat 编码 Set Entity Data 包，设置单个 float 元数据
// 字段（元数据类型 3 = float）。
func EncodeEntityMetadataFloat(id int32, index uint8, value float32) []byte {
	packet := make([]byte, 0, 8+varIntLen(id))
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, 3) // 元数据类型：float
	packet = AppendFloat32(packet, value)
	return append(packet, 0xFF)
}

// EncodeEntityMetadataBlockState 编码 Set Entity Data 包，设置方块状态
// 元数据字段（元数据类型 14 = block_state；负载为 VarInt 状态 ID）。
func EncodeEntityMetadataBlockState(id int32, index uint8, state int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, 14, state)
}

// EntityMetadataOptionalBlockStateType 是 EntityDataSerializers.OPTIONAL_BLOCK_STATE
// 的协议 ID（1.21.11 aly.<clinit> 按注册顺序为 15）。
const EntityMetadataOptionalBlockStateType = 15

// EntityMetadataEndermanCarriedBlockIndex 是 1.21.11 Enderman.DATA_CARRY_STATE
// 的元数据索引：Entity 0–7、LivingEntity 8–14、Mob 15 之后，Enderman 第一个
// 访问器为 16（server-1.21.11.jar 的 czs.cw）。
const EntityMetadataEndermanCarriedBlockIndex = 16

// EncodeEntityMetadataOptionalBlockState 编码 Optional<BlockState> 元数据。
// 缺席（空气）写 0；存在时写方块状态全局 ID（官方序列化器不做 +1）。
func EncodeEntityMetadataOptionalBlockState(id int32, index uint8, state int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, EntityMetadataOptionalBlockStateType, state)
}

// EntityMetadataEndCrystalBeamTargetIndex 是末地水晶 BeamTarget 字段
// （EndCrystal 基类 Entity 的 0–7 之后第一个字段，索引 8）。
const EntityMetadataEndCrystalBeamTargetIndex = 8

// EntityMetadataEndCrystalShowBottomIndex 是末地水晶 ShowBottom 字段
// 的元数据索引（原版 EndCrystal.DATA_SHOW_BOTTOM，类型 Boolean）。
const EntityMetadataEndCrystalShowBottomIndex = 9

// EncodeEntityMetadataOptionalBlockPos 编码 Optional<BlockPos> 元数据
// （类型 11：boolean present + optional packed BlockPos long）。
func EncodeEntityMetadataOptionalBlockPos(id int32, index uint8, pos *[3]int) []byte {
	size := 5 + varIntLen(id)
	if pos != nil {
		size += 8
	}
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, 11) // 元数据类型：optional_block_pos
	if pos == nil {
		return append(packet, 0, 0xFF)
	}
	packet = append(packet, 1)
	packed := int64(uint64(uint64(pos[0])&0x3FFFFFF)<<38 |
		uint64(uint64(pos[2])&0x3FFFFFF)<<12 |
		uint64(uint64(pos[1])&0xFFF))
	packet = AppendInt64(packet, packed)
	return append(packet, 0xFF)
}

// EncodeEntityMetadataSkinParts 编码 Set Entity Data 包，设置玩家的皮肤层
// 显示掩码（与 Client Information 的 Displayed Skin Parts 一致）。
func EncodeEntityMetadataSkinParts(id int32, parts uint8) []byte {
	return EncodeEntityMetadataByte(id, EntityMetadataSkinPartsIndex, parts)
}

// EncodeEntityEvent 编码 Entity Event 包（entityId 为 int32）。
func EncodeEntityEvent(id int32, status uint8) []byte {
	u := uint32(id)
	return []byte{PlayPacketIDEntityEvent, byte(u >> 24), byte(u >> 16), byte(u >> 8), byte(u), status}
}

// EncodeHurtAnimation 编码 Hurt Animation 包（受伤闪红与音效）。
func EncodeHurtAnimation(id int32, yaw float32) []byte {
	packet := make([]byte, 5+varIntLen(id))
	packet[0] = PlayPacketIDHurtAnimation
	pos := putVarIntAt(packet, 1, id)
	binary.BigEndian.PutUint32(packet[pos:], math.Float32bits(yaw))
	return packet
}

// EncodeAnimate 编码 Animate 包（实体挥手动画；玩家攻击时广播）。
func EncodeAnimate(id int32, animation uint8) []byte {
	if id >= 0 && id < 128 {
		return []byte{PlayPacketIDAnimate, byte(id), animation}
	}
	packet := make([]byte, 2+varIntLen(id))
	packet[0] = PlayPacketIDAnimate
	pos := putVarIntAt(packet, 1, id)
	packet[pos] = animation
	return packet
}

// EncodeDamageEvent 编码 Damage Event 包。
// sourceCauseID 与 sourceDirectID 为进攻者实体 ID（-1 表示无），
// 编码时 +1（与协议中 0 表示无进攻者的约定一致）。
func EncodeDamageEvent(victimID int32, damageTypeID, sourceCauseID, sourceDirectID int32, position *[3]float64) []byte {
	size := 2 + varIntLen(victimID) + varIntLen(damageTypeID) + varIntLen(sourceCauseID+1) + varIntLen(sourceDirectID+1)
	if position != nil {
		size += 24
	}
	packet := make([]byte, size)
	packet[0] = PlayPacketIDDamageEvent
	pos := putVarIntAt(packet, 1, victimID)
	pos = putVarIntAt(packet, pos, damageTypeID)
	pos = putVarIntAt(packet, pos, sourceCauseID+1)
	pos = putVarIntAt(packet, pos, sourceDirectID+1)
	if position == nil {
		return packet
	}
	packet[pos] = 1
	pos++
	binary.BigEndian.PutUint64(packet[pos:], math.Float64bits(position[0]))
	binary.BigEndian.PutUint64(packet[pos+8:], math.Float64bits(position[1]))
	binary.BigEndian.PutUint64(packet[pos+16:], math.Float64bits(position[2]))
	return packet
}

// EncodeUpdateHealth 编码 Set Health 包。
func EncodeUpdateHealth(health float32, food int32, saturation float32) []byte {
	packet := make([]byte, 9+varIntLen(food))
	packet[0] = PlayPacketIDUpdateHealth
	binary.BigEndian.PutUint32(packet[1:], math.Float32bits(health))
	pos := putVarIntAt(packet, 5, food)
	binary.BigEndian.PutUint32(packet[pos:], math.Float32bits(saturation))
	return packet
}

// EncodeRespawn 编码 Respawn 包（世界状态 + 保留元数据标志）。
// 调用方应在之后重发区块与位置。
func EncodeRespawn(spawn SpawnInfo, copyMetadata uint8) []byte {
	capHint := 2 + r2101SpawnInfoSize(spawn)
	packet := make([]byte, 0, capHint)
	packet = append(packet, PlayPacketIDRespawn)
	packet = appendSpawnInfo(packet, spawn)
	return append(packet, copyMetadata)
}

// EncodeEntitySoundEffect 编码 Entity Sound Effect 包。
// soundID 是静态注册表 minecraft:sound_event 中的内置 ID；
// 协议中的 Holder 编码为 ID+1（0 表示内联数据）。
func EncodeEntitySoundEffect(soundID, category, entityID int32, volume, pitch float32, seed int64) []byte {
	size := 17 + varIntLen(soundID+1) + varIntLen(category) + varIntLen(entityID)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDEntitySoundEffect
	pos := putVarIntAt(packet, 1, soundID+1)
	pos = putVarIntAt(packet, pos, category)
	pos = putVarIntAt(packet, pos, entityID)
	binary.BigEndian.PutUint32(packet[pos:], math.Float32bits(volume))
	binary.BigEndian.PutUint32(packet[pos+4:], math.Float32bits(pitch))
	binary.BigEndian.PutUint64(packet[pos+8:], uint64(seed))
	return packet
}

func clampSoundCoord(value float64) int32 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	scaled := math.Round(value * 8)
	if scaled > math.MaxInt32 {
		return math.MaxInt32
	}
	if scaled < math.MinInt32 {
		return math.MinInt32
	}
	return int32(scaled)
}

// EncodeSoundEffect 编码 Sound Effect 包（以坐标为中心播放，坐标精度 1/8 方块）。
// soundID 使用与 EncodeEntitySoundEffect 相同的 Holder 编码（ID+1）。
func EncodeSoundEffect(soundID, category int32, x, y, z float64, volume, pitch float32, seed int64) []byte {
	size := 29 + varIntLen(soundID+1) + varIntLen(category)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDSoundEffect
	pos := putVarIntAt(packet, 1, soundID+1)
	pos = putVarIntAt(packet, pos, category)
	binary.BigEndian.PutUint32(packet[pos:], uint32(clampSoundCoord(x)))
	binary.BigEndian.PutUint32(packet[pos+4:], uint32(clampSoundCoord(y)))
	binary.BigEndian.PutUint32(packet[pos+8:], uint32(clampSoundCoord(z)))
	binary.BigEndian.PutUint32(packet[pos+12:], math.Float32bits(volume))
	binary.BigEndian.PutUint32(packet[pos+16:], math.Float32bits(pitch))
	binary.BigEndian.PutUint64(packet[pos+20:], uint64(seed))
	return packet
}

// InteractDetails 是 Interact（serverbound）包的完整字段。
type InteractDetails struct {
	TargetID int32
	Action   int32
	// TargetX/Y/Z 只在 Action == InteractActionInteractAt 时有效。
	TargetX, TargetY, TargetZ float32
	// Hand 是交互手（0 主手、1 副手），攻击动作时无效。
	Hand int32
	// Sneaking 是客户端上报的潜行状态。
	Sneaking bool
}

// ParseInteract 解析 Interact（serverbound）包的实体 ID 与动作。
// action 为 InteractActionAttack 时表示攻击。
func ParseInteract(packet []byte) (targetID int32, action int32, err error) {
	details, err := ParseInteractDetails(packet)
	if err != nil {
		return 0, 0, err
	}
	return details.TargetID, details.Action, nil
}

// ParseInteractDetails 解析 Interact 包的完整字段（含交互位置、手与潜行状态）。
// 攻击包不含手字段；交互/交互于位置的动作按客户端实际发送的布局解析。
func ParseInteractDetails(packet []byte) (InteractDetails, error) {
	var details InteractDetails
	if len(packet) == 0 {
		return details, fmt.Errorf("invalid interact packet")
	}
	var packetID int32
	var offset int
	var err error
	if packet[0] < 0x80 {
		packetID, offset = int32(packet[0]), 1
	} else {
		packetID, offset, err = DecodeVarInt(packet)
		if err != nil {
			return details, fmt.Errorf("invalid interact packet")
		}
	}
	if packetID != PlayServerboundPacketIDInteract {
		return details, fmt.Errorf("invalid interact packet")
	}
	if offset < len(packet) && packet[offset] < 0x80 {
		details.TargetID, offset = int32(packet[offset]), offset+1
	} else {
		details.TargetID, offset, err = decodeVarIntAt(packet, offset)
		if err != nil {
			return details, err
		}
	}
	if offset < len(packet) && packet[offset] < 0x80 {
		details.Action, offset = int32(packet[offset]), offset+1
	} else {
		details.Action, offset, err = decodeVarIntAt(packet, offset)
		if err != nil {
			return details, err
		}
	}
	switch details.Action {
	case InteractActionAttack:
		return details, nil
	case InteractActionInteractAt:
		if len(packet)-offset < 12 {
			return details, fmt.Errorf("interact packet truncated")
		}
		details.TargetX = math.Float32frombits(binary.BigEndian.Uint32(packet[offset:]))
		details.TargetY = math.Float32frombits(binary.BigEndian.Uint32(packet[offset+4:]))
		details.TargetZ = math.Float32frombits(binary.BigEndian.Uint32(packet[offset+8:]))
		if !isFinite32(details.TargetX) || !isFinite32(details.TargetY) || !isFinite32(details.TargetZ) {
			return details, fmt.Errorf("interact target position contains non-finite value")
		}
		offset += 12
		fallthrough
	case InteractActionInteract:
		if offset < len(packet) && packet[offset] < 0x80 {
			details.Hand, offset = int32(packet[offset]), offset+1
		} else {
			if details.Hand, offset, err = decodeVarIntAt(packet, offset); err != nil {
				return details, err
			}
		}
		if details.Hand != 0 && details.Hand != 1 {
			return details, fmt.Errorf("invalid interact hand %d", details.Hand)
		}
		if offset < len(packet) {
			switch packet[offset] {
			case 0:
			case 1:
				details.Sneaking = true
			default:
				return details, fmt.Errorf("invalid sneaking flag %d", packet[offset])
			}
		}
		return details, nil
	default:
		return details, fmt.Errorf("unknown interact action %d", details.Action)
	}
}

// EntityHeadRotationMaxSize 是 Rotate Head 包的编码上限（包 ID 2 + 实体 ID 5）。
const EntityHeadRotationMaxSize = 7

// AppendEntityHeadRotation 把 Rotate Head 包追加到 dst。
func AppendEntityHeadRotation(dst []byte, id int32, yaw float32) []byte {
	packet := AppendVarInt(dst, int32(PlayPacketIDEntityHeadRotation))
	packet = AppendVarInt(packet, id)
	return append(packet, angleByte(yaw))
}

// EncodeEntityHeadRotation 编码 Rotate Head 包（头部朝向，1/256 圈字节角度）。
func EncodeEntityHeadRotation(id int32, yaw float32) []byte {
	if id >= 0 && id < 128 {
		return []byte{PlayPacketIDEntityHeadRotation, byte(id), angleByte(yaw)}
	}
	packet := make([]byte, 0, 2+varIntLen(id))
	packet = append(packet, PlayPacketIDEntityHeadRotation)
	packet = AppendVarInt(packet, id)
	return append(packet, angleByte(yaw))
}

// EncodeInitializeWorldBorder 编码 Initialize World Border 包（正方形边界）。
// portalBoundary 是传送门生效距离（未使用时传 29999984）。
func EncodeInitializeWorldBorder(x, z, oldDiameter, newDiameter float64, speed, portalBoundary, warningBlocks, warningTime int32) []byte {
	size := 33 + varIntLen(speed) + varIntLen(portalBoundary) + varIntLen(warningBlocks) + varIntLen(warningTime)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDInitializeWorldBorder)
	packet = AppendFloat64(packet, x)
	packet = AppendFloat64(packet, z)
	packet = AppendFloat64(packet, oldDiameter)
	packet = AppendFloat64(packet, newDiameter)
	packet = AppendVarInt(packet, speed)
	packet = AppendVarInt(packet, portalBoundary)
	packet = AppendVarInt(packet, warningBlocks)
	return AppendVarInt(packet, warningTime)
}

// EntityMetadataAgeableBabyIndex 是 AgeableMob（以及僵尸等）Baby 布尔字段的
// 元数据索引（0–7 基类、8–15 生物、16 类型特有）。例外：1.21.11 的 Piglin
// 直接继承 AbstractPiglin（不是 AgeableMob 子类），索引 16 是
// AbstractPiglin.DATA_IMMUNE_TO_ZOMBIFICATION（Boolean），baby 在 17，
// 见 EntityMetadataPiglinBabyIndex。
const EntityMetadataAgeableBabyIndex = 16

// EntityMetadataPiglinBabyIndex 是 1.21.11 Piglin.DATA_BABY_ID 的元数据索引
// （17，Boolean）：AbstractPiglin 占用 16（DATA_IMMUNE_TO_ZOMBIFICATION），
// Piglin 的第一个自有字段为 17（官方客户端 jar 反射导出）。
const EntityMetadataPiglinBabyIndex = 17

// Panda 的 SynchedEntityData 访问器按字段声明顺序分配索引（1.21.11
// Panda.cx/cz/cA/cB/cC/cD）：Entity 0–7、LivingEntity 8–14、Mob 15、
// AgeableMob 16 之后，cx 17、cz 18、cA 19、cB 20、cC 21、cD 22。

// EntityMetadataPandaMainGeneIndex 是 Panda 主基因（Byte，0 normal、1 lazy、
// 2 worried、3 playful、4 brown、5 weak、6 aggressive）的元数据索引（cB）。
const EntityMetadataPandaMainGeneIndex = 20

// EntityMetadataPandaHiddenGeneIndex 是 Panda 隐藏基因（Byte，取值同主基因）
// 的元数据索引（cC）；客户端用主基因 + 隐藏基因计算实际变体。
const EntityMetadataPandaHiddenGeneIndex = 21

// EntityMetadataPandaFlagsIndex 是 Panda 的 Byte 标志（bit2 打喷嚏、
// bit4 翻滚、bit8 坐下、bit16 仰卧）的元数据索引（cD）。
const EntityMetadataPandaFlagsIndex = 22

// EntityMetadataPandaSneezeTimeIndex 是 Panda 打喷嚏计时（VarInt，cz）的
// 元数据索引；客户端熊猫模型用该值驱动喷嚏动画。
const EntityMetadataPandaSneezeTimeIndex = 18

// EntityMetadataPandaEatCounterIndex 是 Panda 进食计数（VarInt，cA）的元数据
// 索引；0 表示没有进食，>0 表示正在进食且每 tick 递增。客户端用该值驱动
// 进食动画，服务端在计数归零时消耗主手物品。
const EntityMetadataPandaEatCounterIndex = 19

// EntityMetadataCreeperPoweredIndex 是苦力怕 Powered 布尔字段的元数据索引。
const EntityMetadataCreeperPoweredIndex = 17

// EntityMetadataPufferfishPuffStateIndex 是 1.21.11 Pufferfish.DATA_PUFF_STATE
// 的元数据索引（VarInt，0 未膨胀、1 半膨胀、2 全膨胀）。
const EntityMetadataPufferfishPuffStateIndex = 17

// EntityMetadataShulkerPeekIndex 是 1.21.11 Shulker.DATA_PEEK_ID 的元数据索引
// （Byte，0–100，表示开壳进度）。
const EntityMetadataShulkerPeekIndex = 17

// EntityMetadataAllayDancingIndex 是 Allay DATA_DANCING 布尔字段的元数据索引
// （1.21.11 Allay.cB，BOOLEAN serializer 类型 8；Entity 0–7、LivingEntity 8–14、
// Mob 15 之后为 16）。
const EntityMetadataAllayDancingIndex = 16

// EntityMetadataAllayCanDuplicateIndex 是 Allay DATA_CAN_DUPLICATE 布尔字段
// 的元数据索引（1.21.11 Allay.cC，BOOLEAN serializer 类型 8）：未在复制
// 冷却中时为 true，客户端据此渲染可复制状态。
const EntityMetadataAllayCanDuplicateIndex = 17

// EntityMetadataAxolotlVariantIndex 是 1.21.11 Axolotl.DATA_VARIANT_ID：
// 索引 17，VarInt 枚举序号（0 lucy、1 wild、2 gold、3 cyan、4 blue）。
const EntityMetadataAxolotlVariantIndex = 17

// EntityMetadataMooshroomVariantIndex 是 1.21.11 MushroomCow.DATA_TYPE_ID：
// 索引 17，VarInt 枚举序号（0 red、1 brown）。
const EntityMetadataMooshroomVariantIndex = 17

// EntityMetadataAxolotlPlayingDeadIndex 是 1.21.11 Axolotl.DATA_PLAYING_DEAD
// 的元数据索引。Axolotl.defineSynchedData 在 Entity 0–7、LivingEntity 8–14、
// Mob 15、AgeableMob 16 之后依次注册 DATA_VARIANT(17)、DATA_PLAYING_DEAD(18)、
// FROM_BUCKET(19)；字段类型为 BOOLEAN（序列化器 8）。
const EntityMetadataAxolotlPlayingDeadIndex = 18

// EntityMetadataFrogTongueTargetIndex 是 1.21.11 Frog.DATA_TONGUE_TARGET_ID
// 的元数据索引：Frog 在 AgeableMob 的 16 之后先注册 DATA_VARIANT_ID(17)，
// 再注册 DATA_TONGUE_TARGET_ID(18)。类型是 OPTIONAL_UNSIGNED_INT（序列化器
// 19），负载为实体 ID + 1，0 表示没有舌头目标。
const EntityMetadataFrogTongueTargetIndex = 18

// EntityMetadataArmadilloStateIndex 是 1.21.11 Armadillo.DATA_STATE 的
// 元数据索引：Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16，
// Armadillo 的第一个字段为 17（server-1.21.11.jar 的 cto.defineSynchedData
// 与父类访问器计数核对）。
const EntityMetadataArmadilloStateIndex = 17

// EntityMetadataArmadilloStateType 是 EntityDataSerializers.ARMADILLO_STATE
// 的协议 ID；server-1.21.11.jar 的 aly.<clinit> 注册顺序为 32（0-based）。
const EntityMetadataArmadilloStateType = 32

// EncodeEntityMetadataArmadilloState 编码 Armadillo DATA_STATE 枚举元数据；
// 负载为枚举序号（0 idle、1 rolling、2 scared、3 unrolling），VarInt 编码。
func EncodeEntityMetadataArmadilloState(id int32, state int32) []byte {
	return encodeEntityMetadataVarIntType(id, EntityMetadataArmadilloStateIndex, EntityMetadataArmadilloStateType, state)
}

// EntityMetadataCopperGolemWeatherStateIndex 是 1.21.11
// CopperGolem.DATA_WEATHER_STATE 的元数据索引：Entity 0–7、LivingEntity
// 8–14、Mob 15 之后，CopperGolem 的第一个访问器为 16（server-1.21.11.jar
// 的 cwc.<clinit> 与 cgk/chl/chn 的访问器计数核对）。
const EntityMetadataCopperGolemWeatherStateIndex = 16

// EntityMetadataWeatheringCopperStateType 是
// EntityDataSerializers.WEATHERING_COPPER_STATE 的协议 ID；
// server-1.21.11.jar 的 aly.<clinit> 注册顺序为 34（0-based）。负载为
// WeatheringCopper.WeatherState 序号（0 unaffected … 3 oxidized）的 VarInt。
const EntityMetadataWeatheringCopperStateType = 34

// EncodeEntityMetadataWeatheringCopperState 编码铜傀儡 DATA_WEATHER_STATE。
func EncodeEntityMetadataWeatheringCopperState(id int32, state int32) []byte {
	return encodeEntityMetadataVarIntType(id, EntityMetadataCopperGolemWeatherStateIndex,
		EntityMetadataWeatheringCopperStateType, state)
}

// EntityMetadataVillagerDataIndex 是 1.21.11 Villager.DATA_VILLAGER_DATA 的
// 元数据索引：Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16、
// AbstractVillager 的 DATA_UNHAPPY_COUNTER 17，Villager 的第一个字段为 18
// （server-1.21.11.jar 的 dcx.cC 与父类访问器计数核对）。
const EntityMetadataVillagerDataIndex = 18

// EntityMetadataVillagerDataType 是 EntityDataSerializers.VILLAGER_DATA 的
// 协议 ID；server-1.21.11.jar 的 aly.<clinit> 注册顺序为 18（0-based）。
const EntityMetadataVillagerDataType = 18

// EncodeEntityMetadataVillagerData 编码 VillagerData 元数据。type 与 profession
// 都是 Holder 序列化器（VillagerData.STREAM_CODEC 使用 holderRegistry）：线上值
// 为注册表 ID（0 起始，无 +1）。level 是 VarInt
// （原版 VillagerData 构造函数钳制为至少 1）。
func EncodeEntityMetadataVillagerData(id int32, index uint8, villagerTypeID, professionID, level int32) []byte {
	if id >= 0 && id < 128 && villagerTypeID >= 0 && villagerTypeID < 128 &&
		professionID >= 0 && professionID < 128 && level >= 0 && level < 128 {
		return []byte{
			PlayPacketIDEntityMetadata,
			byte(id),
			index,
			EntityMetadataVillagerDataType,
			byte(villagerTypeID),
			byte(professionID),
			byte(level),
			0xFF,
		}
	}
	size := 4 + varIntLen(id) + varIntLen(villagerTypeID) + varIntLen(professionID) + varIntLen(level)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, EntityMetadataVillagerDataType)
	packet = AppendVarInt(packet, villagerTypeID)
	packet = AppendVarInt(packet, professionID)
	packet = AppendVarInt(packet, level)
	return append(packet, 0xFF) // 元数据数组结束标记
}

// EntityMetadataBatFlagsIndex 是 1.21.11 Bat.DATA_IDLE 的 Byte 元数据索引：
// Entity 0–7、LivingEntity 8–14、Mob 15 之后，Bat 的第一个字段为 16
// （server-1.21.11.jar 的 cte.defineSynchedData 与父类访问器计数核对）。
const EntityMetadataBatFlagsIndex = 16

// EntityMetadataBatFlagResting 是 Bat.DATA_IDLE 的 bit0（反编译 cte 的
// DATA_IDLE_RESTING=1）；置位表示蝙蝠倒挂休息。
const EntityMetadataBatFlagResting = 1

// EntityMetadataAbstractHorseFlagsIndex 是 1.21.11 AbstractHorse.DATA_ID_FLAGS
// 的 Byte 元数据索引：Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16
// 之后，AbstractHorse 的第一个字段为 17（cup.defineSynchedData）。
const EntityMetadataAbstractHorseFlagsIndex = 17

// EntityMetadataChestedHorseChestIndex 是 1.21.11
// AbstractChestedHorse.DATA_ID_CHEST 的 Boolean 元数据索引：
// AbstractHorse 的第一个字段占 17，AbstractChestedHorse 紧接着定义为 18
// （cuo.defineSynchedData -> ama.a(cuo.class, aly.k)）。箱子驴/骡/羊驼
// 装备箱子后客户端据此渲染箱子；Llama 的 strength/variant 分别为 19/20。
const EntityMetadataChestedHorseChestIndex = 18

// EntityMetadataAbstractHorseFlagStanding 是 AbstractHorse.DATA_ID_FLAGS 的
// bit5（0x20）：handleStartJump 调用 setStanding(20) 后客户端播放跳跃抬身。
const EntityMetadataAbstractHorseFlagStanding = 0x20

// EncodeEntityMetadataBool 编码 Set Entity Data 包，设置单个布尔元数据字段
// （元数据类型 8 = boolean，负载 1 字节）。
func EncodeEntityMetadataBool(id int32, index uint8, value bool) []byte {
	v := byte(0)
	if value {
		v = 1
	}
	if id >= 0 && id < 128 {
		return []byte{PlayPacketIDEntityMetadata, byte(id), index, 8, v, 0xFF}
	}
	packet := make([]byte, 0, 5+varIntLen(id))
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	return append(packet, index, 8, v, 0xFF)
}

// EntityMetadataHangingDirectionIndex / EntityMetadataPaintingVariantIndex
// 是 HangingEntity/Painting 的朝向（DIRECTION=12）与画变体
// （painting_variant holder=30）字段。
const (
	EntityMetadataHangingDirectionIndex = 8
	EntityMetadataPaintingVariantIndex  = 9
)

// EntityMetadataItemFrameItemIndex / EntityMetadataItemFrameRotationIndex 是
// ItemFrame 在 HangingEntity.DATA_DIRECTION（8）之后的两个字段：
// DATA_ITEM（item_stack，索引 9）与 DATA_ROTATION（0–7，VarInt，索引 10）。
const (
	EntityMetadataItemFrameItemIndex     = 9
	EntityMetadataItemFrameRotationIndex = 10
)

// EntityMetadataCustomNameIndex / EntityMetadataCustomNameVisibleIndex 是
// 所有实体基类的自定义名称字段（组件可选值与可见布尔）。
const (
	EntityMetadataCustomNameIndex        = 2
	EntityMetadataCustomNameVisibleIndex = 3
)

// EntityMetadataOptionalComponentType 是 EntityDataSerializers.OPTIONAL_COMPONENT
// 的协议 ID。
const EntityMetadataOptionalComponentType = 6

// EntityMetadataComponentType 是 EntityDataSerializers.COMPONENT 的协议 ID。
const EntityMetadataComponentType = 5

// EncodeEntityMetadataComponent 编码一个必选文本组件元数据。
func EncodeEntityMetadataComponent(id int32, index uint8, componentNBT []byte) []byte {
	size := 4 + varIntLen(id) + len(componentNBT)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, EntityMetadataComponentType)
	packet = append(packet, componentNBT...)
	return append(packet, 0xFF)
}

// EncodeEntityMetadataOptionalText 编码 Optional<Component> 元数据；
// componentNBT 为空表示 absent（清除自定义名称）。
func EncodeEntityMetadataOptionalText(id int32, index uint8, componentNBT []byte) []byte {
	size := 5 + varIntLen(id) + len(componentNBT)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	packet = append(packet, index, EntityMetadataOptionalComponentType)
	if len(componentNBT) == 0 {
		return append(packet, 0, 0xFF)
	}
	packet = append(packet, 1)
	packet = append(packet, componentNBT...)
	return append(packet, 0xFF)
}

// PlayPacketIDSetEntityLink 是 Set Entity Link（客户端 0x62）包 ID。
const PlayPacketIDSetEntityLink = 0x62

// EncodeSetEntityLink 编码实体牵引链接；destID=0 表示解除。
func EncodeSetEntityLink(sourceID, destID int32) []byte {
	packet := make([]byte, 0, 9)
	packet = append(packet, PlayPacketIDSetEntityLink)
	// 1.21.11 ClientboundSetEntityLinkPacket 的 sourceId/destId 是定长 int32
	// （官方 write/readInt），不是 VarInt。
	packet = AppendInt32(packet, sourceID)
	return AppendInt32(packet, destID)
}

// 1.21.11 生物变体元数据索引与序列化器 ID（由官方客户端 jar 的
// EntityDataDump 反射导出，见 internal/server/entity_metadata_audit_test.go）。
// 变体 Holder 元数据使用 holderRegistry 序列化器，线上值为注册表索引本身。
const (
	EntityMetadataCowVariantIndex       = 17
	EntityMetadataCowVariantType        = 22
	EntityMetadataChickenVariantIndex   = 17
	EntityMetadataChickenVariantType    = 27
	EntityMetadataPigVariantIndex       = 18
	EntityMetadataPigVariantType        = 26
	EntityMetadataCatVariantIndex       = 19
	EntityMetadataCatVariantType        = 21
	EntityMetadataWolfVariantIndex      = 22
	EntityMetadataWolfVariantType       = 23
	EntityMetadataWolfSoundVariantIndex = 23
	EntityMetadataWolfSoundVariantType  = 24
	EntityMetadataRabbitVariantIndex    = 17
	EntityMetadataParrotVariantIndex    = 19
)

// EncodeEntityMetadataRegistryHolder 编码注册表 Holder 元数据（变体等）；
// registryID 是同步注册表索引。官方变体序列化器使用 holderRegistry，
// 线上写入 registryID 本身（无 +1）。
func EncodeEntityMetadataRegistryHolder(id int32, index uint8, dataType, registryID int32) []byte {
	return encodeEntityMetadataVarIntType(id, index, dataType, registryID)
}

// 1.21.11 LivingEntity 状态效果粒子元数据索引与序列化器常量。
const (
	EntityMetadataLivingEffectParticlesIndex = 10 // LivingEntity.DATA_EFFECT_PARTICLES (PARTICLES)
	EntityMetadataLivingEffectAmbienceIndex  = 11 // LivingEntity.DATA_EFFECT_AMBIENCE_ID (BOOLEAN)
	EntityMetadataParticlesType              = 17 // EntityDataSerializers.PARTICLES
	ParticleEntityEffect                     = 21 // minecraft:entity_effect
)

// EncodeEntityMetadataEffectParticles 编码 Set Entity Data 包，同步 LivingEntity 的
// DATA_EFFECT_PARTICLES（索引 10，ColorParticleOption 列表）与 DATA_EFFECT_AMBIENCE_ID（索引 11）。
// 每个 color 为 32 位 ARGB（普通效果 alpha=0xFF，环境效果 alpha=0x26）。
func EncodeEntityMetadataEffectParticles(id int32, colors []int32, ambient bool) []byte {
	size := 8 + varIntLen(id) + varIntLen(int32(len(colors))) + len(colors)*5
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityMetadata)
	packet = AppendVarInt(packet, id)
	// 索引 10: PARTICLES (type=17) -> VarInt(count) + [VarInt(21) + int32(argb)]...
	packet = append(packet, EntityMetadataLivingEffectParticlesIndex, EntityMetadataParticlesType)
	packet = AppendVarInt(packet, int32(len(colors)))
	for _, argb := range colors {
		packet = append(packet, ParticleEntityEffect)
		packet = AppendInt32(packet, argb)
	}
	// 索引 11: BOOLEAN (type=8)
	v := byte(0)
	if ambient {
		v = 1
	}
	return append(packet, EntityMetadataLivingEffectAmbienceIndex, 8, v, 0xFF)
}

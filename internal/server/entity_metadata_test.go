//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// f35MetaEntry 是单个实体元数据条目（索引与实体 ID 由调用方过滤）。
type f35MetaEntry struct {
	dataType int32
	payload  []byte
}

// f35MetaEntries 从包列表中提取指定实体、指定索引的元数据条目。
// 本批编码器（byte / varint / pose / HumanoidArm）每个 Set Entity Data 只
// 携带一个条目，因此只解析首个条目；终止符 0xFF 不计入负载。
func f35MetaEntries(t *testing.T, packets [][]byte, entityID int32, index uint8) []f35MetaEntry {
	t.Helper()
	var entries []f35MetaEntry
	for _, packet := range packets {
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
			continue
		}
		id, used, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil || id != entityID {
			continue
		}
		offset += used
		if offset >= len(packet) || packet[offset] != index {
			continue
		}
		offset++
		dataType, used, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			continue
		}
		offset += used
		payload := packet[offset:]
		if len(payload) > 0 && payload[len(payload)-1] == 0xFF {
			payload = payload[:len(payload)-1]
		}
		entries = append(entries, f35MetaEntry{dataType: dataType, payload: payload})
	}
	return entries
}

// f35MetaLastByte 返回最后一个 byte（序列化器 0）元数据值。
func f35MetaLastByte(entries []f35MetaEntry) (byte, bool) {
	value, found := byte(0), false
	for _, entry := range entries {
		if entry.dataType == 0 && len(entry.payload) == 1 {
			value, found = entry.payload[0], true
		}
	}
	return value, found
}

// f35MetaLastVarInt 返回最后一个 VarInt 负载的元数据值。原版不同字段可能
// 使用专用序列化器（Pose=20、HumanoidArm=38）或通用 VarInt=1，这里都接受。
func f35MetaLastVarInt(t *testing.T, entries []f35MetaEntry) (int32, bool) {
	t.Helper()
	value, found := int32(0), false
	for _, entry := range entries {
		if entry.dataType != 1 &&
			entry.dataType != protocol.EntityMetadataPoseType &&
			entry.dataType != protocol.EntityMetadataHumanoidArmType {
			continue
		}
		decoded, _, err := protocol.DecodeVarInt(entry.payload)
		if err != nil {
			t.Fatalf("解析 VarInt 元数据失败：%v", err)
		}
		value, found = decoded, true
	}
	return value, found
}

// f35MetaTwoSessions 构造离线服务器与两名相邻玩家：subject 是被观察者，
// observer 接收 Add Entity 与其后的动态元数据广播。
func f35MetaTwoSessions(t *testing.T) (instance *Server, subject, observer *session, subjectBuffer, observerBuffer *bytes.Buffer) {
	t.Helper()
	instance = newHopperTestServer(t)
	subjectBuffer = &bytes.Buffer{}
	observerBuffer = &bytes.Buffer{}
	subject = newOfflineTestSession(t, instance, "F35MetaSubject", 41, subjectBuffer)
	observer = newOfflineTestSession(t, instance, "F35MetaObserver", 42, observerBuffer)
	// newHopperTestServer 不建立 players 索引；广播/跟踪快照依赖它。
	if instance.players == nil {
		instance.players = make(map[[16]byte]*session)
	}
	instance.players[subject.uuid] = subject
	instance.players[observer.uuid] = observer
	subject.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	observer.setPlayerPosition(2.5, 100, 0.5, 0, 0)
	return instance, subject, observer, subjectBuffer, observerBuffer
}

// TestF35MetaPlayerAddPoseMetadata 验证新观察者收到的玩家实体动态元数据
// 包含当前 Pose（原版 Entity.DATA_POSE 索引 6、POSE 序列化器 20），
// 避免迟到跟踪的玩家一直按站立姿态渲染潜行/游泳/爬行玩家。
func TestF35MetaPlayerAddPoseMetadata(t *testing.T) {
	instance, subject, _, _, observerBuffer := f35MetaTwoSessions(t)
	subject.poseState.Store(uint32(playerPoseSneaking + 1))

	instance.sendPlayerEntityAdd(subject, subject.dimensionID(), 0.5, 0.5)

	entries := f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataPoseIndex)
	got, ok := f35MetaLastVarInt(t, entries)
	if !ok {
		t.Fatal("观察者没有收到 Pose 元数据")
	}
	if got != int32(playerPoseSneaking) {
		t.Fatalf("Pose = %d, want %d", got, playerPoseSneaking)
	}
}

// TestF35MetaPlayerInputMetadataSyncsPoseAndFlags 验证 Player Input 改变
// 潜行/疾跑后立即同步姿态与完整共享 flags（不等下一次移动包），并且
// 疾跑结束、潜行解除后共享 flags 归零。
func TestF35MetaPlayerInputMetadataSyncsPoseAndFlags(t *testing.T) {
	instance, subject, _, _, observerBuffer := f35MetaTwoSessions(t)
	subject.sneaking = true
	subject.setSprinting(true)

	instance.syncPlayerInputMetadata(subject)

	poseEntries := f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataPoseIndex)
	pose, ok := f35MetaLastVarInt(t, poseEntries)
	if !ok || pose != int32(playerPoseSneaking) {
		t.Fatalf("潜行 Pose = %d (found=%v), want %d", pose, ok, playerPoseSneaking)
	}
	flagEntries := f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok := f35MetaLastByte(flagEntries)
	if want := entitySharedFlagSneaking | entitySharedFlagSprinting; !ok || flags != want {
		t.Fatalf("潜行+疾跑共享 flags = %#x (found=%v), want %#x", flags, ok, want)
	}

	subject.sneaking = false
	subject.setSprinting(false)
	instance.syncPlayerInputMetadata(subject)

	flagEntries = f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok = f35MetaLastByte(flagEntries)
	if !ok || flags != 0 {
		t.Fatalf("解除潜行/疾跑后共享 flags = %#x (found=%v), want 0", flags, ok)
	}
}

// TestF35MetaPlayerSharedFlagsMask 验证玩家共享 flags 的位映射：
// 着火 0x01、潜行 0x02、疾跑 0x08、隐身 0x20（原版 Entity.setSharedFlag）。
func TestF35MetaPlayerSharedFlagsMask(t *testing.T) {
	player := &session{}
	if got := player.playerSharedFlags(); got != 0 {
		t.Fatalf("初始共享 flags = %#x, want 0", got)
	}
	player.fireTicks.Store(20)
	if got := player.playerSharedFlags(); got != entitySharedFlagOnFire {
		t.Fatalf("着火共享 flags = %#x, want %#x", got, entitySharedFlagOnFire)
	}
	player.sneaking = true
	player.setSprinting(true)
	player.applyEffect(registry.MobEffectInvisibility, 200, 0, false)
	want := entitySharedFlagOnFire | entitySharedFlagSneaking |
		entitySharedFlagSprinting | entitySharedFlagInvisible
	if got := player.playerSharedFlags(); got != want {
		t.Fatalf("完整共享 flags = %#x, want %#x", got, want)
	}
	player.clearEffects()
	player.fireTicks.Store(0)
	if got := player.playerSharedFlags(); got != entitySharedFlagSneaking|entitySharedFlagSprinting {
		t.Fatalf("清除效果后共享 flags = %#x", got)
	}
}

// TestF35MetaEnvironmentFirePreservesSneakingFlag 验证环境 Tick 的着火同步
// 发送完整掩码：着火 + 潜行时是 0x03；火灭后只剩潜行 0x02，不会发送
// 只含着火位、覆盖客户端潜行状态的旧包。
func TestF35MetaEnvironmentFirePreservesSneakingFlag(t *testing.T) {
	instance, subject, _, subjectBuffer, _ := f35MetaTwoSessions(t)
	subject.sneaking = true
	subject.fireTicks.Store(20)
	subject.syncEnvironmentMetadata(instance, []*session{subject}, 0.5, 0.5)

	entries := f35MetaEntries(t, writtenPackets(t, subjectBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok := f35MetaLastByte(entries)
	if want := entitySharedFlagOnFire | entitySharedFlagSneaking; !ok || flags != want {
		t.Fatalf("着火+潜行 flags = %#x (found=%v), want %#x", flags, ok, want)
	}

	subject.fireTicks.Store(0)
	subject.syncEnvironmentMetadata(instance, []*session{subject}, 0.5, 0.5)

	entries = f35MetaEntries(t, writtenPackets(t, subjectBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok = f35MetaLastByte(entries)
	if !ok || flags != entitySharedFlagSneaking {
		t.Fatalf("火灭后 flags = %#x (found=%v), want %#x", flags, ok, entitySharedFlagSneaking)
	}
}

// TestF35MetaLivingFlagsEatingAndShield 验证进食/饮用与盾牌格挡都置
// LivingEntity.USING_ITEM 位（索引 8，主手 0x01 / 副手 0x02），结束或
// 切换物品后清除；本人与附近玩家都要收到 updated 值。
func TestF35MetaLivingFlagsEatingAndShield(t *testing.T) {
	instance, subject, _, subjectBuffer, observerBuffer := f35MetaTwoSessions(t)

	milk := item.Stack{ItemID: mustItemID(t, "minecraft:milk_bucket"), Count: 1}
	subject.inventory.Set(subject.selectedHotbarSlot(), milk)
	instance.handleUseItem(subject, 0)
	if !subject.isEating() {
		t.Fatal("主手牛奶没有进入饮用状态")
	}
	if got := subject.livingFlags(); got != livingFlagUsingItemMainHand {
		t.Fatalf("进食 living flags = %#x, want %#x", got, livingFlagUsingItemMainHand)
	}
	for label, buffer := range map[string]*bytes.Buffer{"自己": subjectBuffer, "附近玩家": observerBuffer} {
		value, ok := lastLivingFlagsPacket(t, writtenPackets(t, buffer.Bytes()), subject.entityID)
		if !ok || value != livingFlagUsingItemMainHand {
			t.Fatalf("%s进食 living flags = %#x (found=%v), want %#x", label, value, ok, livingFlagUsingItemMainHand)
		}
	}
	subject.cancelEating()
	if got := subject.livingFlags(); got != 0 {
		t.Fatalf("取消进食后 living flags = %#x, want 0", got)
	}

	subject.inventory.Set(item.SlotOffhand, item.Stack{ItemID: mustItemID(t, "minecraft:shield"), Count: 1})
	instance.handleUseItem(subject, 1)
	if got := subject.livingFlags(); got != livingFlagUsingItemOffhand {
		t.Fatalf("副手盾牌格挡 living flags = %#x, want %#x", got, livingFlagUsingItemOffhand)
	}
	value, ok := lastLivingFlagsPacket(t, writtenPackets(t, observerBuffer.Bytes()), subject.entityID)
	if !ok || value != livingFlagUsingItemOffhand {
		t.Fatalf("附近玩家收到盾牌 living flags = %#x (found=%v), want %#x", value, ok, livingFlagUsingItemOffhand)
	}
	subject.cancelUseItem()
	if got := subject.livingFlags(); got != 0 {
		t.Fatalf("取消格挡后 living flags = %#x, want 0", got)
	}
}

// TestF35MetaPlayerAddLivingFlags 验证迟到跟踪的观察者会收到玩家当前
// living flags（副手进食 → 0x02），从而看到正在进行的物品使用动作。
func TestF35MetaPlayerAddLivingFlags(t *testing.T) {
	instance, subject, _, _, observerBuffer := f35MetaTwoSessions(t)
	subject.beginEating(item.SlotOffhand, mustItemID(t, "minecraft:apple"))

	instance.sendPlayerEntityAdd(subject, subject.dimensionID(), 0.5, 0.5)

	entries := f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataLivingFlagsIndex)
	flags, ok := f35MetaLastByte(entries)
	if !ok || flags != livingFlagUsingItemOffhand {
		t.Fatalf("观察者收到 living flags = %#x (found=%v), want %#x", flags, ok, livingFlagUsingItemOffhand)
	}
}

// TestF35MetaPlayerAddMainHandMetadata 验证观察者收到的玩家动态元数据包含
// 主手 HumanoidArm（索引 15、序列化器 38）：左撇子玩家不再显示为右手。
func TestF35MetaPlayerAddMainHandMetadata(t *testing.T) {
	instance, subject, _, _, observerBuffer := f35MetaTwoSessions(t)
	subject.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmLeft})

	instance.sendPlayerEntityAdd(subject, subject.dimensionID(), 0.5, 0.5)

	entries := f35MetaEntries(t, writtenPackets(t, observerBuffer.Bytes()),
		subject.entityID, protocol.EntityMetadataPlayerMainHandIndex)
	if len(entries) == 0 {
		t.Fatal("观察者没有收到主手元数据")
	}
	// 主手使用 HUMANOID_ARM 枚举序列化器（38），负载为 VarInt 枚举值。
	if entries[0].dataType != protocol.EntityMetadataHumanoidArmType {
		t.Fatalf("主手元数据类型 = %d, want %d", entries[0].dataType, protocol.EntityMetadataHumanoidArmType)
	}
	arm, _, err := protocol.DecodeVarInt(entries[0].payload)
	if err != nil || arm != humanoidArmLeft {
		t.Fatalf("主手元数据值 = %d (err=%v), want %d", arm, err, humanoidArmLeft)
	}
}

// TestF35MetaPlayerTrackingAddDynamicMetadata 验证实体跟踪的迟到加入
// 路径（玩家进入 64 格范围）与 sendPlayerEntityAdd 使用同一份动态元数据：
// Pose、共享 flags、living flags 与主手都要随 Add Entity 补发。
func TestF35MetaPlayerTrackingAddDynamicMetadata(t *testing.T) {
	instance, subject, observer, _, observerBuffer := f35MetaTwoSessions(t)
	subject.sneaking = true
	subject.poseState.Store(uint32(playerPoseSneaking + 1))
	subject.beginEating(item.SlotOffhand, mustItemID(t, "minecraft:apple"))
	subject.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmLeft})

	instance.tickEntityTracking([]*session{subject, observer})

	packets := writtenPackets(t, observerBuffer.Bytes())
	poseEntries := f35MetaEntries(t, packets, subject.entityID, protocol.EntityMetadataPoseIndex)
	if pose, ok := f35MetaLastVarInt(t, poseEntries); !ok || pose != int32(playerPoseSneaking) {
		t.Fatalf("迟到跟踪 Pose = %d (found=%v), want %d", pose, ok, playerPoseSneaking)
	}
	flagEntries := f35MetaEntries(t, packets, subject.entityID, protocol.EntityMetadataSharedFlagsIndex)
	if flags, ok := f35MetaLastByte(flagEntries); !ok || flags != entitySharedFlagSneaking {
		t.Fatalf("迟到跟踪共享 flags = %#x (found=%v), want %#x", flags, ok, entitySharedFlagSneaking)
	}
	livingEntries := f35MetaEntries(t, packets, subject.entityID, protocol.EntityMetadataLivingFlagsIndex)
	if flags, ok := f35MetaLastByte(livingEntries); !ok || flags != livingFlagUsingItemOffhand {
		t.Fatalf("迟到跟踪 living flags = %#x (found=%v), want %#x", flags, ok, livingFlagUsingItemOffhand)
	}
	mainHandEntries := f35MetaEntries(t, packets, subject.entityID, protocol.EntityMetadataPlayerMainHandIndex)
	if len(mainHandEntries) == 0 {
		t.Fatal("迟到跟踪没有主手元数据")
	}
	arm, _, err := protocol.DecodeVarInt(mainHandEntries[0].payload)
	if err != nil || arm != humanoidArmLeft {
		t.Fatalf("迟到跟踪主手 = %d (err=%v), want %d", arm, err, humanoidArmLeft)
	}
	skinEntries := f35MetaEntries(t, packets, subject.entityID, protocol.EntityMetadataSkinPartsIndex)
	if len(skinEntries) == 0 {
		t.Fatal("迟到跟踪没有皮肤层元数据")
	}
}

// TestF35MetaMobInvisibilitySharedFlags 验证非玩家实体的隐身共享 flags
// 由 Invisibility 效果推导：施加时发送 0x20，效果到期时发送清除后的掩码。
// gmcs 用同步时重新计算代替原版 Entity.setInvisible 的逐效果回调（近似）。
func TestF35MetaMobInvisibilitySharedFlags(t *testing.T) {
	instance := newHopperTestServer(t)
	m := &mob{ID: 9, Kind: mobZombie}
	if got := mobSharedFlags(m); got != 0 {
		t.Fatalf("初始生物共享 flags = %#x, want 0", got)
	}

	env := mobEnvironment{}
	instance.applyPotionEffectsToMobLocked(m, []registry.PotionEffect{
		{ID: registry.MobEffectInvisibility, Duration: 100, Amplifier: 0},
	}, &env)
	if !m.Effects[registry.MobEffectInvisibility].active {
		t.Fatal("隐身效果未施加")
	}
	entries := f35MetaEntries(t, env.packets, m.ID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok := f35MetaLastByte(entries)
	if !ok || flags&entitySharedFlagInvisible == 0 {
		t.Fatalf("施加隐身效果后共享 flags = %#x (found=%v), want bit %#x", flags, ok, entitySharedFlagInvisible)
	}

	m.Effects[registry.MobEffectInvisibility] = mobEffectInstance{active: true, duration: 1}
	expired, _ := instance.tickMobEffects(m)
	entries = f35MetaEntries(t, expired.packets, m.ID, protocol.EntityMetadataSharedFlagsIndex)
	flags, ok = f35MetaLastByte(entries)
	if !ok || flags&entitySharedFlagInvisible != 0 {
		t.Fatalf("隐身效果到期后共享 flags = %#x (found=%v), want 隐身位清除", flags, ok)
	}
}

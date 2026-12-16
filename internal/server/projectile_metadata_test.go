//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// 投射物元数据的原版一致性回归测试（issue 52/57 同类问题的防线）。
//
// 1.21.11 各投射物实体类型的元数据索引 8 语义不同（官方客户端 jar 反射
// 导出，2026-12-15 审计）：
//   - ThrowableItemProjectile 家族与烟花火箭：8 = DATA_ITEM_STACK(item_stack)；
//   - AbstractArrow 家族（箭/光灵箭/三叉戟）：8 = AbstractArrow.ID_FLAGS(Byte)。
//
// 历史实现把 item_stack 统一发到索引 8，玩家投掷三叉戟/射出光灵箭、
// 溺尸掷出三叉戟时，客户端解码 Set Entity Data 后按 Byte 解释 item_stack
// 载荷，报网络协议错误并断开连接。

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// projectileMetadataServer 构造带投射物类型 ID 的最小 Server；
// arrowMetadataPackets 只读取这些字段与 registry。
func projectileMetadataServer(t *testing.T) *Server {
	t.Helper()
	lookup := func(entityType string) int32 {
		t.Helper()
		id, ok := registry.StaticEntryID("minecraft:entity_type", entityType)
		if !ok {
			t.Fatalf("registry 缺少实体类型 %s", entityType)
		}
		return id
	}
	return &Server{
		arrowTypeID:           lookup("minecraft:arrow"),
		spectralArrowTypeID:   lookup("minecraft:spectral_arrow"),
		tridentTypeID:         lookup("minecraft:trident"),
		splashPotionTypeID:    lookup("minecraft:splash_potion"),
		lingeringPotionTypeID: lookup("minecraft:lingering_potion"),
		snowballTypeID:        lookup("minecraft:snowball"),
		eggTypeID:             lookup("minecraft:egg"),
		enderPearlTypeID:      lookup("minecraft:ender_pearl"),
		fireworkRocketTypeID:  lookup("minecraft:firework_rocket"),
	}
}

func projectileItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("registry 缺少物品 %s: %v", name, err)
	}
	return id
}

func lookupEntityType(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.StaticEntryID("minecraft:entity_type", name)
	if !ok {
		t.Fatalf("registry 缺少实体类型 %s", name)
	}
	return id
}

// arrowMetadataEntries 提取投射物元数据包的（索引，序列化器）对。
func arrowMetadataEntries(t *testing.T, packets [][]byte) map[uint8]int32 {
	t.Helper()
	entries := make(map[uint8]int32)
	for _, packet := range packets {
		index := packetField(t, packet, 3)
		serializer := packetField(t, packet, 4)
		entries[uint8(index)] = serializer
	}
	return entries
}

// TestArrowFamilyNeverSendsItemStackMetadata 验证 AbstractArrow 家族
// （箭/光灵箭/三叉戟）不会收到 item_stack 元数据：索引 8 是 ID_FLAGS(Byte)，
// 类型不匹配会让真实客户端断线。
func TestArrowFamilyNeverSendsItemStackMetadata(t *testing.T) {
	s := projectileMetadataServer(t)
	cases := []struct {
		name string
		a    arrowEntity
	}{
		{"spectral_arrow", arrowEntity{ID: 1, TypeID: s.spectralArrowTypeID, Spectral: true,
			ItemID: projectileItemID(t, "minecraft:spectral_arrow")}},
		{"trident", arrowEntity{ID: 2, TypeID: s.tridentTypeID,
			ItemID: projectileItemID(t, "minecraft:trident")}},
		{"plain_arrow", arrowEntity{ID: 3, TypeID: s.arrowTypeID,
			ItemID: projectileItemID(t, "minecraft:arrow")}},
		{"untyped_arrow", arrowEntity{ID: 4,
			ItemID: projectileItemID(t, "minecraft:tipped_arrow")}},
	}
	for _, c := range cases {
		entries := arrowMetadataEntries(t, s.arrowMetadataPackets(&c.a))
		if ser, ok := entries[8]; ok {
			t.Errorf("%s：向索引 8 发送了序列化器 %d 的元数据（原版为 ID_FLAGS=0 Byte）", c.name, ser)
		}
	}
}

// TestThrowableItemMetadataStackAt8 验证 ThrowableItemProjectile 家族与烟花
// 火箭的物品元数据仍然发送到索引 8（原版 DATA_ITEM_STACK，序列化器 7）。
func TestThrowableItemMetadataStackAt8(t *testing.T) {
	s := projectileMetadataServer(t)
	cases := []struct {
		name string
		a    arrowEntity
	}{
		{"splash_potion", arrowEntity{ID: 10, TypeID: s.splashPotionTypeID,
			ItemID: projectileItemID(t, "minecraft:splash_potion"), PotionID: 1}},
		{"lingering_potion", arrowEntity{ID: 11, TypeID: s.lingeringPotionTypeID,
			ItemID: projectileItemID(t, "minecraft:lingering_potion")}},
		{"snowball", arrowEntity{ID: 12, TypeID: s.snowballTypeID,
			ItemID: projectileItemID(t, "minecraft:snowball")}},
		{"egg", arrowEntity{ID: 13, TypeID: s.eggTypeID,
			ItemID: projectileItemID(t, "minecraft:egg")}},
		{"ender_pearl", arrowEntity{ID: 14, TypeID: s.enderPearlTypeID,
			ItemID: projectileItemID(t, "minecraft:ender_pearl")}},
	}
	for _, c := range cases {
		entries := arrowMetadataEntries(t, s.arrowMetadataPackets(&c.a))
		if ser, ok := entries[8]; !ok {
			t.Errorf("%s：缺少索引 8 的 item_stack 元数据", c.name)
		} else if ser != 7 {
			t.Errorf("%s：索引 8 序列化器 = %d，want 7（ITEM_STACK）", c.name, ser)
		}
	}
	// 钓鱼浮标与龙息火球没有物品，不应发送任何元数据。
	for _, a := range []*arrowEntity{
		{ID: 20, TypeID: lookupEntityType(t, "minecraft:fishing_bobber")},
		{ID: 21, TypeID: s.eggTypeID}, // ItemID = 0
	} {
		if packets := s.arrowMetadataPackets(a); len(packets) != 0 {
			t.Errorf("实体 %d 不应发送元数据，得到 %d 个包", a.ID, len(packets))
		}
	}
}

// TestTippedArrowEffectColorMetadata 验证药水箭的药水颜色元数据：
// Arrow.ID_EFFECT_COLOR（索引 11，INT 序列化器）＝ PotionContents.getColor()
// 的线上值；普通箭与光灵箭不发送（默认 -1）。
func TestTippedArrowEffectColorMetadata(t *testing.T) {
	s := projectileMetadataServer(t)
	slownessColor := registry.PotionColor(registry.PotionSlowness)
	tipped := arrowEntity{ID: 30, PotionID: registry.PotionSlowness + 1}
	entries := arrowMetadataEntries(t, s.arrowMetadataPackets(&tipped))
	ser, ok := entries[protocol.EntityMetadataArrowEffectColorIndex]
	if !ok {
		t.Fatal("药水箭缺少 ID_EFFECT_COLOR（索引 11）元数据")
	}
	if ser != 1 {
		t.Errorf("ID_EFFECT_COLOR 序列化器 = %d，want 1（INT）", ser)
	}
	// 解包包体 VarInt 序列核对颜色值：包 ID + 实体 ID + 索引 + 序列化器之后。
	color := packetField(t, arrowColorPacket(t, s.arrowMetadataPackets(&tipped)), 5)
	if color != slownessColor {
		t.Errorf("药水颜色 = %d，want %d（minecraft:slowness）", color, slownessColor)
	}
	// 普通箭/光灵箭不发颜色。
	plain := arrowEntity{ID: 31, TypeID: s.arrowTypeID}
	if entries := arrowMetadataEntries(t, s.arrowMetadataPackets(&plain)); len(entries) != 0 {
		t.Errorf("普通箭不应发送元数据，得到 %v", entries)
	}
	spectral := arrowEntity{ID: 32, TypeID: s.spectralArrowTypeID, Spectral: true}
	if entries := arrowMetadataEntries(t, s.arrowMetadataPackets(&spectral)); len(entries) != 0 {
		t.Errorf("光灵箭不应发送元数据，得到 %v", entries)
	}
}

// arrowColorPacket 返回药水箭元数据包列表中的 Set Entity Data 包。
func arrowColorPacket(t *testing.T, packets [][]byte) []byte {
	t.Helper()
	for _, packet := range packets {
		if packetField(t, packet, 1) == protocol.PlayPacketIDEntityMetadata {
			return packet
		}
	}
	t.Fatal("没有 Set Entity Data 包")
	return nil
}

// TestTridentEnchantmentMetadata 验证三叉戟附魔元数据的索引与类型：
// ID_LOYALTY(11, Byte)、ID_FOIL(12, Boolean)，且默认值不发包。
func TestTridentEnchantmentMetadata(t *testing.T) {
	loyalty2 := tridentEnchantmentMetadata(31, 2, false)
	if len(loyalty2) != 1 {
		t.Fatalf("loyalty=2 foil=false 应只有 1 个包，得到 %d", len(loyalty2))
	}
	if index := packetField(t, loyalty2[0], 3); index != protocol.EntityMetadataTridentLoyaltyIndex {
		t.Errorf("loyalty 索引 = %d，want 11", index)
	}
	if ser := packetField(t, loyalty2[0], 4); ser != 0 {
		t.Errorf("loyalty 序列化器 = %d，want 0（BYTE）", ser)
	}
	if value := packetField(t, loyalty2[0], 5); value != 2 {
		t.Errorf("loyalty 值 = %d，want 2", value)
	}

	foil := tridentEnchantmentMetadata(32, 0, true)
	if len(foil) != 1 {
		t.Fatalf("loyalty=0 foil=true 应只有 1 个包，得到 %d", len(foil))
	}
	if index := packetField(t, foil[0], 3); index != protocol.EntityMetadataTridentFoilIndex {
		t.Errorf("foil 索引 = %d，want 12", index)
	}
	if ser := packetField(t, foil[0], 4); ser != 8 {
		t.Errorf("foil 序列化器 = %d，want 8（BOOLEAN）", ser)
	}

	if packets := tridentEnchantmentMetadata(33, 0, false); len(packets) != 0 {
		t.Errorf("未附魔三叉戟不应发送元数据，得到 %d 个包", len(packets))
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"net"
	"strings"
	"testing"
	"time"

	"gmcs/internal/protocol"
)

// attributePacketTestConn 是只用于属性同步测试的 net.Conn 桩：会话写路径
// 只需要 SetWriteDeadline，实际数据写入 writer（bytes.Buffer）。
type attributePacketTestConn struct{}

func (attributePacketTestConn) Read([]byte) (int, error)         { return 0, net.ErrClosed }
func (attributePacketTestConn) Write(p []byte) (int, error)      { return len(p), nil }
func (attributePacketTestConn) Close() error                     { return nil }
func (attributePacketTestConn) LocalAddr() net.Addr              { return nil }
func (attributePacketTestConn) RemoteAddr() net.Addr             { return nil }
func (attributePacketTestConn) SetDeadline(time.Time) error      { return nil }
func (attributePacketTestConn) SetReadDeadline(time.Time) error  { return nil }
func (attributePacketTestConn) SetWriteDeadline(time.Time) error { return nil }

// newAttributePacketTestPlayer 创建一名带可捕获写缓冲的会话；entityID 固定，
// 便于断言 Update Attributes 的目标实体。
func newAttributePacketTestPlayer(name string, entityID int32) (*session, *bytes.Buffer) {
	buffer := &bytes.Buffer{}
	player := &session{
		conn:     attributePacketTestConn{},
		writer:   buffer,
		name:     name,
		uuid:     [16]byte{byte(entityID)},
		entityID: entityID,
	}
	return player, buffer
}

// attributePacketCursor 逐字段解码测试收到的数据包。
type attributePacketCursor struct {
	t      *testing.T
	data   []byte
	offset int
}

func (c *attributePacketCursor) remaining() int { return len(c.data) - c.offset }

func (c *attributePacketCursor) varInt() int32 {
	c.t.Helper()
	value, size, err := protocol.DecodeVarInt(c.data[c.offset:])
	if err != nil {
		c.t.Fatalf("VarInt 解码失败（偏移 %d）：%v", c.offset, err)
	}
	c.offset += size
	return value
}

func (c *attributePacketCursor) float32() float32 {
	c.t.Helper()
	value, next, err := protocol.DecodeFloat32(c.data, c.offset)
	if err != nil {
		c.t.Fatalf("float32 解码失败（偏移 %d）：%v", c.offset, err)
	}
	c.offset = next
	return value
}

func (c *attributePacketCursor) float64() float64 {
	c.t.Helper()
	value, next, err := protocol.DecodeFloat64(c.data, c.offset)
	if err != nil {
		c.t.Fatalf("float64 解码失败（偏移 %d）：%v", c.offset, err)
	}
	c.offset = next
	return value
}

// identifier 解码一个 Identifier（VarInt 长度前缀 + UTF-8）。1.21 起
// AttributeModifier 的 ID 是资源位置字符串，不再是 16 字节 UUID。
func (c *attributePacketCursor) identifier() string {
	c.t.Helper()
	length, size, err := protocol.DecodeVarInt(c.data[c.offset:])
	if err != nil {
		c.t.Fatalf("Identifier 长度前缀解码失败（偏移 %d）：%v", c.offset, err)
	}
	c.offset += size
	if length < 0 || c.remaining() < int(length) {
		c.t.Fatalf("Identifier 需要 %d 字节，剩余 %d", length, c.remaining())
	}
	value := string(c.data[c.offset : c.offset+int(length)])
	c.offset += int(length)
	return value
}

func (c *attributePacketCursor) end() {
	c.t.Helper()
	if c.remaining() != 0 {
		c.t.Fatalf("包尾多出 %d 字节：% x", c.remaining(), c.data[c.offset:])
	}
}

// readAttributeTestPackets 读取缓冲中的全部完整数据包。
func readAttributeTestPackets(t *testing.T, buffer *bytes.Buffer) [][]byte {
	t.Helper()
	reader := bytes.NewReader(buffer.Bytes())
	var packets [][]byte
	for reader.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(reader, compressionThreshold)
		if err != nil {
			t.Fatalf("读取数据包失败：%v", err)
		}
		packets = append(packets, packet)
	}
	return packets
}

// decodeAttributeUpdatePacket 解码 Update Attributes 包。
func decodeAttributeUpdatePacket(t *testing.T, packet []byte) (int32, []protocol.AttributeSnapshot) {
	t.Helper()
	c := &attributePacketCursor{t: t, data: packet}
	if id := c.varInt(); id != protocol.PlayPacketIDUpdateAttributes {
		t.Fatalf("包 ID = %#x, want %#x", id, protocol.PlayPacketIDUpdateAttributes)
	}
	entityID := c.varInt()
	count := int(c.varInt())
	attributes := make([]protocol.AttributeSnapshot, 0, count)
	for i := 0; i < count; i++ {
		attribute := protocol.AttributeSnapshot{AttributeID: c.varInt(), Base: c.float64()}
		modifierCount := int(c.varInt())
		for j := 0; j < modifierCount; j++ {
			attribute.Modifiers = append(attribute.Modifiers, protocol.AttributeModifierSnapshot{
				ID:        c.identifier(),
				Amount:    c.float64(),
				Operation: c.varInt(),
			})
		}
		attributes = append(attributes, attribute)
	}
	c.end()
	return entityID, attributes
}

// decodeHealthPacket 解码 Set Health 包。
func decodeHealthPacket(t *testing.T, packet []byte) (float32, int32, float32) {
	t.Helper()
	c := &attributePacketCursor{t: t, data: packet}
	if id := c.varInt(); id != protocol.PlayPacketIDUpdateHealth {
		t.Fatalf("包 ID = %#x, want %#x", id, protocol.PlayPacketIDUpdateHealth)
	}
	health := c.float32()
	food := c.varInt()
	saturation := c.float32()
	c.end()
	return health, food, saturation
}

// TestAttributeCommandMaxHealthBaseSetSendsUpdateAttributes 验证
// /attribute <目标> max_health base set 不再被拒绝，并把 Update Attributes
// 发给被修改的玩家：注册表 ID 19、基础值等于新上限。
func TestAttributeCommandMaxHealthBaseSetSendsUpdateAttributes(t *testing.T) {
	instance, admin, adminBuffer := newAttributeCommandTestServer(t)
	target, targetBuffer := newAttributePacketTestPlayer("Target", 123)
	target.server = instance
	target.setPlayerPosition(1, 64, 0, 0, 0)
	target.markJoined()
	instance.players[target.uuid] = target

	instance.handleCommand(admin, "/attribute Target max_health base set 30")
	if output := sessionOutputText(t, adminBuffer.Bytes()); !strings.Contains(output, "已将") || !strings.Contains(output, "30") {
		t.Fatalf("base set 输出 = %q", output)
	}
	if got := target.attributeBase(attrMaxHealth); got != 30 {
		t.Fatalf("max_health 基础值 = %v, want 30", got)
	}
	if got := target.maxHealth(); got != 30 {
		t.Fatalf("服务端最大生命 = %v, want 30", got)
	}

	packets := readAttributeTestPackets(t, targetBuffer)
	if len(packets) != 1 {
		t.Fatalf("目标玩家收到 %d 个包，want 1", len(packets))
	}
	entityID, attributes := decodeAttributeUpdatePacket(t, packets[0])
	if entityID != target.entityID {
		t.Fatalf("Update Attributes 实体 ID = %d, want %d", entityID, target.entityID)
	}
	if len(attributes) != 1 {
		t.Fatalf("属性条目数 = %d, want 1", len(attributes))
	}
	if attributes[0].AttributeID != protocol.AttributeRegistryMaxHealth {
		t.Fatalf("属性注册表 ID = %d, want %d", attributes[0].AttributeID, protocol.AttributeRegistryMaxHealth)
	}
	if attributes[0].Base != 30 {
		t.Fatalf("下发的基础值 = %v, want 30", attributes[0].Base)
	}
	if len(attributes[0].Modifiers) != 0 {
		t.Fatalf("修饰符数量 = %d, want 0", len(attributes[0].Modifiers))
	}
}

// TestAttributeMaxHealthLowerBaseClampsAndSendsHealth 验证降低 max_health
// 时先下发 Update Attributes，再下发夹低后的 Set Health。
func TestAttributeMaxHealthLowerBaseClampsAndSendsHealth(t *testing.T) {
	player, buffer := newAttributePacketTestPlayer("Clamped", 42)
	player.health = 20
	player.food = 18
	player.saturation = 3

	player.setAttributeBase(attrMaxHealth, 10)
	if got := player.attributeValue(attrMaxHealth); got != 10 {
		t.Fatalf("max_health = %v, want 10", got)
	}

	packets := readAttributeTestPackets(t, buffer)
	if len(packets) != 2 {
		t.Fatalf("收到 %d 个包，want 2", len(packets))
	}
	_, attributes := decodeAttributeUpdatePacket(t, packets[0])
	if len(attributes) != 1 || attributes[0].AttributeID != protocol.AttributeRegistryMaxHealth || attributes[0].Base != 10 {
		t.Fatalf("Update Attributes = %+v, want max_health 基础值 10", attributes)
	}
	health, food, saturation := decodeHealthPacket(t, packets[1])
	if health != 10 || food != 18 || saturation != 3 {
		t.Fatalf("Set Health = (%v, %d, %v), want (10, 18, 3)", health, food, saturation)
	}
	if got := player.health; got != 10 {
		t.Fatalf("服务端当前生命 = %v, want 10", got)
	}
}

// TestAttributeMaxHealthModifierAddRemoveSendsUpdateAttributes 验证
// max_health 修饰符的新增与移除都会同步完整修饰符列表。
func TestAttributeMaxHealthModifierAddRemoveSendsUpdateAttributes(t *testing.T) {
	player, buffer := newAttributePacketTestPlayer("Modified", 7)
	// 内部修饰符 ID 是 /attribute 命令规范化后的 UUID 字符串；下发时映射成
	// 稳定的 Identifier（gmcs: + 32 位小写 hex）。
	const modifierID = "123e4567-e89b-12d3-a456-426614174010"
	const wantID = "gmcs:123e4567e89b12d3a456426614174010"

	if err := player.addAttributeModifier(attrMaxHealth, attributeModifier{
		ID: modifierID, Name: "Boost", Amount: 4, Operation: attributeAdd,
	}); err != nil {
		t.Fatal(err)
	}
	if got := player.maxHealth(); got != 24 {
		t.Fatalf("添加修饰符后最大生命 = %v, want 24", got)
	}
	packets := readAttributeTestPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("modifier add 收到 %d 个包，want 1", len(packets))
	}
	_, attributes := decodeAttributeUpdatePacket(t, packets[0])
	if len(attributes) != 1 || attributes[0].Base != 20 || len(attributes[0].Modifiers) != 1 {
		t.Fatalf("modifier add 的 Update Attributes = %+v", attributes)
	}
	if attributes[0].Modifiers[0].ID != wantID {
		t.Fatalf("修饰符 Identifier = %q, want %q", attributes[0].Modifiers[0].ID, wantID)
	}
	if attributes[0].Modifiers[0].Amount != 4 || attributes[0].Modifiers[0].Operation != protocol.AttributeOperationAddValue {
		t.Fatalf("修饰符 = %+v, want amount 4 / operation add_value", attributes[0].Modifiers[0])
	}

	buffer.Reset()
	if !player.removeAttributeModifier(attrMaxHealth, modifierID) {
		t.Fatal("未找到刚添加的 max_health 修饰符")
	}
	if got := player.maxHealth(); got != 20 {
		t.Fatalf("移除修饰符后最大生命 = %v, want 20", got)
	}
	packets = readAttributeTestPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("modifier remove 收到 %d 个包，want 1", len(packets))
	}
	_, attributes = decodeAttributeUpdatePacket(t, packets[0])
	if len(attributes) != 1 || attributes[0].Base != 20 || len(attributes[0].Modifiers) != 0 {
		t.Fatalf("modifier remove 的 Update Attributes = %+v, want 无修饰符", attributes)
	}
}

// TestAttributeNonMaxChangesSendUpdateAttributes 验证非 max_health 属性
// 仍然可修改，并使用对应的原版注册表 ID 同步。
func TestAttributeNonMaxChangesSendUpdateAttributes(t *testing.T) {
	player, buffer := newAttributePacketTestPlayer("Speedy", 9)

	player.setAttributeBase(attrMovementSpeed, 0.2)
	if got := player.attributeValue(attrMovementSpeed); math.Abs(got-0.2) > 1e-9 {
		t.Fatalf("movement_speed = %v, want 0.2", got)
	}
	packets := readAttributeTestPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("movement_speed 修改收到 %d 个包，want 1", len(packets))
	}
	_, attributes := decodeAttributeUpdatePacket(t, packets[0])
	if len(attributes) != 1 || attributes[0].AttributeID != protocol.AttributeRegistryMovementSpeed || attributes[0].Base != 0.2 {
		t.Fatalf("movement_speed 的 Update Attributes = %+v", attributes)
	}

	buffer.Reset()
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID: "123e4567-e89b-12d3-a456-426614174020", Name: "Sharp", Amount: 0.5, Operation: attributeMultiplyBase,
	}); err != nil {
		t.Fatal(err)
	}
	packets = readAttributeTestPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("attack_damage modifier 收到 %d 个包，want 1", len(packets))
	}
	_, attributes = decodeAttributeUpdatePacket(t, packets[0])
	if len(attributes) != 1 || attributes[0].AttributeID != protocol.AttributeRegistryAttackDamage || attributes[0].Base != 1 {
		t.Fatalf("attack_damage 的 Update Attributes = %+v, want 基础值 1", attributes)
	}
	if len(attributes[0].Modifiers) != 1 || attributes[0].Modifiers[0].Operation != protocol.AttributeOperationAddMultipliedBase {
		t.Fatalf("attack_damage 修饰符 = %+v, want multiply_base", attributes[0].Modifiers)
	}
}

// TestAttributeModifierProtocolID 校验内部修饰符 ID 到协议 Identifier 的稳定
// 映射：1.21+ 的 AttributeModifier.STREAM_CODEC 发送 ResourceLocation，
// 因此内部 UUID / 裸名称必须映射成合法 namespace:path，而非法字符串被跳过。
func TestAttributeModifierProtocolID(t *testing.T) {
	for _, tc := range []struct {
		modifierID string
		want       string
		ok         bool
	}{
		{modifierID: "123e4567-e89b-12d3-a456-426614174010", want: "gmcs:123e4567e89b12d3a456426614174010", ok: true},
		{modifierID: "123E4567E89B12D3A456426614174010", want: "gmcs:123e4567e89b12d3a456426614174010", ok: true},
		{modifierID: "test:attack_damage", want: "test:attack_damage", ok: true},
		{modifierID: "gmcs:equipment/head/armor", want: "gmcs:equipment/head/armor", ok: true},
		{modifierID: "boost", want: "gmcs:boost", ok: true},
		{modifierID: "Boost", ok: false},
		{modifierID: "bad id", ok: false},
		{modifierID: "test:", ok: false},
		{modifierID: "", ok: false},
	} {
		got, ok := attributeModifierProtocolID(tc.modifierID)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("attributeModifierProtocolID(%q) = (%q, %v), want (%q, %v)",
				tc.modifierID, got, ok, tc.want, tc.ok)
		}
	}
}

// TestAttributeCommandModifierAddSyncsIdentifier 验证 /attribute modifier add
// 添加的修饰符经 Update Attributes 下发时使用 Identifier（而不是 16 字节
// UUID），且内部仍按命令输入的 UUID 区分修饰符（remove 能匹配同一 UUID 的
// 无连字符大写写法）。
func TestAttributeCommandModifierAddSyncsIdentifier(t *testing.T) {
	instance, admin, adminBuffer := newAttributeCommandTestServer(t)
	target, buffer := newAttributePacketTestPlayer("Target", 55)
	target.server = instance
	target.setPlayerPosition(1, 64, 0, 0, 0)
	target.markJoined()
	instance.players[target.uuid] = target

	const modifierID = "123e4567-e89b-12d3-a456-426614174010"
	const wantIdentifier = "gmcs:123e4567e89b12d3a456426614174010"
	adminBuffer.Reset()
	instance.handleCommand(admin, "/attribute Target attack_damage modifier add "+modifierID+" Sharp 2 add_value")
	if output := sessionOutputText(t, adminBuffer.Bytes()); !strings.Contains(output, "添加修饰符 Sharp") {
		t.Fatalf("modifier add 输出 = %q", output)
	}

	packets := readAttributeTestPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("modifier add 收到 %d 个包，want 1", len(packets))
	}
	entityID, attributes := decodeAttributeUpdatePacket(t, packets[0])
	if entityID != target.entityID {
		t.Fatalf("Update Attributes 实体 ID = %d, want %d", entityID, target.entityID)
	}
	if len(attributes) != 1 || attributes[0].AttributeID != protocol.AttributeRegistryAttackDamage || attributes[0].Base != 1 {
		t.Fatalf("modifier add 的 Update Attributes = %+v, want attack_damage 基础值 1", attributes)
	}
	if len(attributes[0].Modifiers) != 1 {
		t.Fatalf("修饰符数量 = %d, want 1", len(attributes[0].Modifiers))
	}
	modifier := attributes[0].Modifiers[0]
	if modifier.ID != wantIdentifier {
		t.Fatalf("修饰符 Identifier = %q, want %q", modifier.ID, wantIdentifier)
	}
	if modifier.Amount != 2 || modifier.Operation != protocol.AttributeOperationAddValue {
		t.Fatalf("修饰符 = %+v, want amount 2 / operation add_value", modifier)
	}

	// 内部运行时身份不变：remove 接受无连字符大写 UUID，移除的是同一条修饰符。
	undashed := strings.ToUpper(strings.ReplaceAll(modifierID, "-", ""))
	if output := runAttributeCommand(t, instance, admin, adminBuffer,
		"/attribute Target attack_damage modifier remove "+undashed); !strings.Contains(output, "已移除") {
		t.Fatalf("modifier remove 输出 = %q", output)
	}
	if _, ok := target.attributeModifierValue(attrAttackDamage, modifierID); ok {
		t.Fatal("modifier remove 没有按内部 UUID 移除修饰符")
	}
}

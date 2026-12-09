//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 山羊角使用：右键播放 instrument 对应的音效事件并施加 140 tick 冷却，
// 山羊角不消耗。instrument 组件负载取自官方 1.21.11 服务端实测：
// VarInt 1（引用）+ VarInt（instrument 同步注册表 ID + 1）。
//
// 客户端音效未验证：这里只断言服务器发出的音效 ID、冷却包与物品状态。

// goatHornInstrumentSyncID 返回 instrument 同步注册表条目 ID（0 起）。
func goatHornInstrumentSyncID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.SyncEntryID("minecraft:instrument", name)
	if !ok {
		t.Fatalf("instrument %s 不在同步注册表", name)
	}
	return id
}

// goatHornComponent 构造 minecraft:instrument 组件负载（引用形式）。
func goatHornComponent(t *testing.T, instrument string) []byte {
	t.Helper()
	payload := protocol.AppendVarInt(nil, 1) // 1 = 引用（非内联值）
	return protocol.AppendVarInt(payload, goatHornInstrumentSyncID(t, instrument)+1)
}

// goatHornStack 构造带指定 instrument 组件的山羊角堆栈。
func goatHornStack(t *testing.T, instrument string) item.Stack {
	t.Helper()
	stack, err := item.FromName("minecraft:goat_horn", 1)
	if err != nil {
		t.Fatal(err)
	}
	return stack.WithComponent(instrumentComponentID, goatHornComponent(t, instrument))
}

// decodeCooldownPacket 解析 Set Cooldown 包（冷却组 + tick）。
func decodeCooldownPacket(t *testing.T, payload []byte) (string, int32) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatal(err)
	}
	length, n, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += n
	if length < 0 || offset+int(length) > len(payload) {
		t.Fatalf("冷却组长度 %d 越界", length)
	}
	group := string(payload[offset : offset+int(length)])
	offset += int(length)
	ticks, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	return group, ticks
}

// readGoatHornUse 读取一次山羊角使用应产生的音效包与冷却包。
// 两个包在同一次处理中发出，顺序不作约定，因此读到两者为止。
func readGoatHornUse(t *testing.T, conn net.Conn) (sound int32, group string, ticks int32) {
	t.Helper()
	sound = -1
	for sound < 0 || group == "" {
		id, payload := readCompressedPacket(t, conn)
		switch id {
		case protocol.PlayPacketIDSoundEffect:
			sound = decodeSoundEffectID(t, payload)
		case protocol.PlayPacketIDCooldown:
			group, ticks = decodeCooldownPacket(t, payload)
		}
	}
	return sound, group, ticks
}

// expectNoGoatHornPackets 断言在 wait 内没有音效/冷却包到达。
// 其它数据包（区块、Keep Alive 等）被忽略；读超时即视为没有目标包。
func expectNoGoatHornPackets(t *testing.T, conn net.Conn, wait time.Duration) {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout)) }()
	for {
		packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
		if err != nil {
			return
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析包 ID：%v", err)
		}
		switch id {
		case protocol.PlayPacketIDSoundEffect:
			t.Fatalf("冷却/无关物品不应发出音效，收到音效 ID %d", decodeSoundEffectID(t, packet))
		case protocol.PlayPacketIDCooldown:
			group, ticks := decodeCooldownPacket(t, packet)
			t.Fatalf("不应发出冷却包，收到 group=%q ticks=%d", group, ticks)
		case 0x2B: // Keep Alive
			replyKeepAlive(t, conn, packet)
		}
	}
}

// TestGoatHornPlaysInstrumentSound 验证右键山羊角播放对应 instrument 的音效事件、
// 施加 140 tick 冷却，并且不消耗山羊角。
func TestGoatHornPlaysInstrumentSound(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Horner")
	player := findSession(t, instance, "Horner")

	player.inventory.Set(0, goatHornStack(t, "minecraft:dream_goat_horn"))
	wantSound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.goat_horn.sound.7")
	if !ok {
		t.Fatal("注册表缺少 minecraft:item.goat_horn.sound.7")
	}

	sendUseItem(t, conn)
	sound, group, ticks := readGoatHornUse(t, conn)
	if sound != wantSound {
		t.Fatalf("音效 ID = %d, want %d（dream_goat_horn → item.goat_horn.sound.7）", sound, wantSound)
	}
	if group != goatHornCooldownGroup || ticks != goatHornCooldownTicks {
		t.Fatalf("冷却包 = (%q, %d), want (%q, %d)", group, ticks, goatHornCooldownGroup, goatHornCooldownTicks)
	}
	if got := player.goatHornCooldown.Load(); got != goatHornCooldownTicks {
		t.Fatalf("服务端冷却 = %d, want %d", got, goatHornCooldownTicks)
	}
	stack := player.inventory.Get(0)
	if stack.IsEmpty() || stack.Count != 1 {
		t.Fatalf("山羊角被消耗了：%+v", stack)
	}
	if _, present := stack.Component(instrumentComponentID); !present {
		t.Fatal("instrument 组件丢失")
	}
}

// TestGoatHornCooldownBlocksSecondUse 验证冷却期间不能再吹：
// 不发音效、不发新冷却包，物品也不消耗。
func TestGoatHornCooldownBlocksSecondUse(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HornCooling")
	player := findSession(t, instance, "HornCooling")

	player.inventory.Set(0, goatHornStack(t, "minecraft:sing_goat_horn"))
	sendUseItem(t, conn)
	readGoatHornUse(t, conn)

	sendUseItem(t, conn)
	expectNoGoatHornPackets(t, conn, 300*time.Millisecond)
	if got := player.goatHornCooldown.Load(); got != goatHornCooldownTicks {
		t.Fatalf("冷却期间剩余冷却 = %d, want %d", got, goatHornCooldownTicks)
	}
	if stack := player.inventory.Get(0); stack.IsEmpty() || stack.Count != 1 {
		t.Fatalf("冷却期间山羊角状态异常：%+v", stack)
	}
}

// TestGoatHornCooldownExpires 验证 140 tick 后冷却结束并恢复使用。
func TestGoatHornCooldownExpires(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HornRepeat")
	player := findSession(t, instance, "HornRepeat")

	player.inventory.Set(0, goatHornStack(t, "minecraft:call_goat_horn"))
	wantSound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.goat_horn.sound.5")
	if !ok {
		t.Fatal("注册表缺少 minecraft:item.goat_horn.sound.5")
	}
	sendUseItem(t, conn)
	if sound, _, _ := readGoatHornUse(t, conn); sound != wantSound {
		t.Fatalf("首次音效 ID = %d, want %d", sound, wantSound)
	}

	// 冷却由 Tick 线程递减（与末影珍珠同一路径），测试显式驱动。
	for range goatHornCooldownTicks {
		instance.tickPortals([]*session{player})
	}
	if got := player.goatHornCooldown.Load(); got != 0 {
		t.Fatalf("冷却结束后剩余 = %d, want 0", got)
	}

	sendUseItem(t, conn)
	sound, _, ticks := readGoatHornUse(t, conn)
	if sound != wantSound {
		t.Fatalf("恢复后音效 ID = %d, want %d", sound, wantSound)
	}
	if ticks != goatHornCooldownTicks {
		t.Fatalf("恢复后冷却 tick = %d, want %d", ticks, goatHornCooldownTicks)
	}
}

// TestGoatHornWithoutComponentUsesDefaultInstrument 验证未携带 instrument 组件的
// 山羊角按物品定义的默认 instrument（ponder_goat_horn → sound.0）播放。
func TestGoatHornWithoutComponentUsesDefaultInstrument(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HornDefault")
	player := findSession(t, instance, "HornDefault")

	stack, err := item.FromName("minecraft:goat_horn", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, stack)
	wantSound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.goat_horn.sound.0")
	if !ok {
		t.Fatal("注册表缺少 minecraft:item.goat_horn.sound.0")
	}
	sendUseItem(t, conn)
	if sound, _, _ := readGoatHornUse(t, conn); sound != wantSound {
		t.Fatalf("默认 instrument 音效 ID = %d, want %d", sound, wantSound)
	}
}

// TestGoatHornCreativeSlotRoundTrip 验证带 instrument 组件的山羊角能从创造模式
// 槽位进入物品栏，且重新编码的槽位负载与官方 1.21.11 实测字节一致。
func TestGoatHornCreativeSlotRoundTrip(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "HornCreative")
	player := findSession(t, instance, "HornCreative")
	player.setGameMode(uint8(config.GameModeCreative))

	// 官方实测：count 1、item 1352、添加 1 个组件（instrument 59 = [1, 3]）、移除 0。
	vanilla := []byte{0x01, 0xc8, 0x0a, 0x01, 0x00, byte(instrumentComponentID), 0x01, 0x03}
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36) // 菜单槽位 36 = 快捷栏 0
	packet = append(packet, vanilla...)
	slot, err := protocol.ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatalf("带 instrument 组件的创造槽位被拒绝：%v", err)
	}
	components := make([]item.RawComponent, 0, len(slot.Components))
	for _, component := range slot.Components {
		components = append(components, item.RawComponent{ID: component.ID, Data: component.Data})
	}
	instance.handleSetCreativeSlot(player, slot.Slot, slot.ItemID, slot.Count, slot.PotionID, components)

	stack := player.inventory.Get(0)
	if stack.IsEmpty() || stack.ItemID != slot.ItemID {
		t.Fatalf("快捷栏槽位未被写入：%+v", stack)
	}
	if _, present := stack.Component(instrumentComponentID); !present {
		t.Fatal("instrument 组件在写入时丢失")
	}
	got := stack.AppendSlot(nil)
	if len(got) != len(vanilla) {
		t.Fatalf("槽位往返 = % x, want % x", got, vanilla)
	}
	for i := range vanilla {
		if got[i] != vanilla[i] {
			t.Fatalf("槽位往返 = % x, want % x", got, vanilla)
		}
	}
}

// TestNonGoatHornUnaffected 验证非山羊角物品不会触发音效/冷却，
// 且山羊角冷却不影响其它物品的冷却字段。
func TestNonGoatHornUnaffected(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "HornOther")
	player := findSession(t, instance, "HornOther")

	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, stick)
	sendUseItem(t, conn)
	expectNoGoatHornPackets(t, conn, 300*time.Millisecond)
	if got := player.goatHornCooldown.Load(); got != 0 {
		t.Fatalf("木棍不应设置山羊角冷却，得到 %d", got)
	}

	// 山羊角冷却期间，末影珍珠冷却字段保持独立。
	player.inventory.Set(0, goatHornStack(t, "minecraft:yearn_goat_horn"))
	sendUseItem(t, conn)
	readGoatHornUse(t, conn)
	if got := player.enderPearlCooldown.Load(); got != 0 {
		t.Fatalf("山羊角不应影响末影珍珠冷却，得到 %d", got)
	}
	if got := player.goatHornCooldown.Load(); got != goatHornCooldownTicks {
		t.Fatalf("山羊角冷却 = %d, want %d", got, goatHornCooldownTicks)
	}
}

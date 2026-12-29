//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestWorldBorderCommand 验证 /worldborder set/add/center/get 的运行时状态。
func TestWorldBorderCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"BorderOp"}
	instance, conn := joinServer(t, cfg, "BorderOp")
	defer conn.Close()
	processBarrier(t, conn)

	sendChatCommand(t, conn, "/worldborder set 100")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 100.00")
	if !instance.insideBorder(50, 50) || instance.insideBorder(50.01, 0) {
		t.Fatal("size 100 border bounds incorrect")
	}
	sendChatCommand(t, conn, "/worldborder center 1000 0")
	expectSystemChat(t, conn, "世界边界中心已设置为 (1000.00, 0.00)")
	if !instance.insideBorder(1050, 0) || instance.insideBorder(1050.01, 0) {
		t.Fatal("centered border bounds incorrect")
	}
	sendChatCommand(t, conn, "/worldborder add 20")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 120.00")
	sendChatCommand(t, conn, "/worldborder get")
	expectSystemChat(t, conn, "世界边界：中心 (1000.00, 0.00)，尺寸 120.00")
	sendChatCommand(t, conn, "/worldborder damage amount 1")
	expectSystemChat(t, conn, "世界边界伤害参数已更新")
	if amount, buffer := instance.worldBorderDamageConfig(); amount != 1 || buffer != 5 {
		t.Fatalf("border damage = %v/%v, want 1/5", amount, buffer)
	}
	sendChatCommand(t, conn, "/worldborder damage buffer 0")
	expectSystemChat(t, conn, "世界边界伤害参数已更新")
	if amount, buffer := instance.worldBorderDamageConfig(); amount != 1 || buffer != 0 {
		t.Fatalf("border damage = %v/%v, want 1/0", amount, buffer)
	}
	sendChatCommand(t, conn, "/worldborder warning distance 10")
	expectSystemChat(t, conn, "世界边界警告参数已更新")
	instance.borderMu.RLock()
	warnDistance := instance.borderWarningBlocks
	instance.borderMu.RUnlock()
	if warnDistance != 10 {
		t.Fatalf("border warning distance = %d, want 10", warnDistance)
	}
}

// TestWorldBorderDamage 验证越过伤害缓冲区后每秒结算边界伤害。
func TestWorldBorderDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BorderDamage")
	defer conn.Close()
	player := findSession(t, instance, "BorderDamage")
	instance.setWorldBorder(0, 0, 10)
	instance.setWorldBorderSettings(1, 0, 5, 15)
	instance.worldAge.Store(20)
	before, _, _ := player.healthStatus()
	player.tickWorldBorderDamage(instance, 20, 0)
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("world border damage health = %v -> %v, want damage", before, after)
	}
}

// TestWorldBorderTimedShrink 验证定时收缩在指定 tick 内线性改变服务端边界。
func TestWorldBorderTimedShrink(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.setWorldBorder(0, 0, 100)
	packet := instance.setWorldBorderTimed(0, 0, 20, 20)
	if len(packet) == 0 {
		t.Fatal("timed world border packet is empty")
	}
	for i := 0; i < 10; i++ {
		instance.tickWorldBorder()
	}
	_, _, half := instance.worldBorderSnapshot()
	if half <= 10 || half >= 50 {
		t.Fatalf("mid-shrink half = %v, want between 10 and 50", half)
	}
	for i := 0; i < 10; i++ {
		instance.tickWorldBorder()
	}
	_, _, half = instance.worldBorderSnapshot()
	if half != 10 {
		t.Fatalf("final half = %v, want 10", half)
	}
}

// f37BorderFields 是 Initialize World Border 包中本批断言需要的字段。
type f37BorderFields struct {
	id                                int32
	x, z, oldSize, newSize            float64
	speed, warningBlocks, warningTime int32
}

// f37BorderDecode 解析 Initialize World Border 包；portalBoundary 固定为
// 29999984，本批不重复断言。
func f37BorderDecode(t *testing.T, packet []byte) f37BorderFields {
	t.Helper()
	var fields f37BorderFields
	var offset int
	var err error
	if fields.id, offset, err = protocol.DecodeVarInt(packet); err != nil {
		t.Fatalf("解码边界包 ID: %v", err)
	}
	if fields.x, offset, err = protocol.DecodeFloat64(packet, offset); err != nil {
		t.Fatalf("解码边界包 X: %v", err)
	}
	if fields.z, offset, err = protocol.DecodeFloat64(packet, offset); err != nil {
		t.Fatalf("解码边界包 Z: %v", err)
	}
	if fields.oldSize, offset, err = protocol.DecodeFloat64(packet, offset); err != nil {
		t.Fatalf("解码边界包旧尺寸: %v", err)
	}
	if fields.newSize, offset, err = protocol.DecodeFloat64(packet, offset); err != nil {
		t.Fatalf("解码边界包新尺寸: %v", err)
	}
	var n int
	if fields.speed, n, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("解码边界包 lerp 时长: %v", err)
	}
	offset += n
	if _, n, err = protocol.DecodeVarInt(packet[offset:]); err != nil { // 传送门边界
		t.Fatalf("解码边界包传送门边界: %v", err)
	}
	offset += n
	if fields.warningBlocks, n, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("解码边界包警告距离: %v", err)
	}
	offset += n
	if fields.warningTime, _, err = protocol.DecodeVarInt(packet[offset:]); err != nil {
		t.Fatalf("解码边界包警告时间: %v", err)
	}
	return fields
}

// TestF37BorderDamageZeroAndScaling 验证边界伤害：伤害系数为 0 时关闭伤害，
// 否则按 ceil((越界距离 - 缓冲区) × 系数) 结算。
func TestF37BorderDamageZeroAndScaling(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F37BorderDamage")
	defer conn.Close()
	player := findSession(t, instance, "F37BorderDamage")
	processBarrier(t, conn)

	instance.setWorldBorder(0, 0, 10)
	instance.worldAge.Store(20)

	// amount=0：即使远在边界外也不应受伤。
	instance.setWorldBorderSettings(0, 0, 5, 15)
	clearHurtCooldown(player)
	before, _, _ := player.healthStatus()
	player.tickWorldBorderDamage(instance, 20, 0)
	if after, _, _ := player.healthStatus(); after != before {
		t.Fatalf("伤害系数为 0 时生命 = %v -> %v，want 不变", before, after)
	}

	// 距离 15、半边长 5、缓冲区 5、系数 0.2：ceil((15-5)×0.2)=2。
	if damage := worldBorderDamageFor(15, 5, 0.2); damage != 2 {
		t.Fatalf("边界伤害公式 = %v，want 2", damage)
	}
	instance.setWorldBorderSettings(0.2, 5, 5, 15)
	clearHurtCooldown(player)
	player.tickWorldBorderDamage(instance, 20, 0)
	if after, _, _ := player.healthStatus(); after >= before {
		t.Fatalf("边界伤害后生命 = %v -> %v，want 受伤", before, after)
	}
}

// TestF37BorderShrinkLerpDuration 验证定时收缩包携带的是剩余 lerp tick 数
// （原版 ClientboundInitializeBorderPacket 的 lerpTime），并验证收缩中途
// 重新同步仍沿用同一目标与剩余时长。
func TestF37BorderShrinkLerpDuration(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.setWorldBorder(0, 0, 100)
	packet := instance.setWorldBorderTimed(0, 0, 20, 20)
	fields := f37BorderDecode(t, packet)
	if fields.id != 0x2A || fields.oldSize != 100 || fields.newSize != 20 || fields.speed != 20 {
		t.Fatalf("初始收缩包 = %+v，want old=100 new=20 lerp=20", fields)
	}

	for i := 0; i < 5; i++ {
		instance.tickWorldBorder()
	}
	centerX, centerZ, half := instance.worldBorderSnapshot()
	if centerX != 0 || centerZ != 0 || half != 40 {
		t.Fatalf("收缩 5 tick 后边界 = (%v,%v,%v)，want (0,0,40)", centerX, centerZ, half)
	}
	fields = f37BorderDecode(t, instance.worldBorderPacket(centerX, centerZ, half*2))
	if fields.oldSize != 80 || fields.newSize != 20 || fields.speed != 15 {
		t.Fatalf("中途同步包 = %+v，want old=80 new=20 lerp=15", fields)
	}

	for i := 0; i < 15; i++ {
		instance.tickWorldBorder()
	}
	_, _, half = instance.worldBorderSnapshot()
	instance.borderMu.RLock()
	target, ticksLeft := instance.borderTargetHalf, instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if half != 10 || target != 0 || ticksLeft != 0 {
		t.Fatalf("收缩结束边界 half=%v target=%v ticks=%d，want 10/0/0", half, target, ticksLeft)
	}
}

// TestF37BorderCommandsPreserveShrink 验证 /worldborder center、warning、
// damage 不会打断正在进行的收缩，同时 0 秒 set 会立即生效。
func TestF37BorderCommandsPreserveShrink(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"F37BorderOp"}
	instance, conn := joinServer(t, cfg, "F37BorderOp")
	defer conn.Close()
	processBarrier(t, conn)

	sendChatCommand(t, conn, "/worldborder set 100 10s")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 100.00")
	instance.borderMu.RLock()
	target, ticksLeft := instance.borderTargetHalf, instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if target != 50 || ticksLeft != 200 {
		t.Fatalf("开始收缩后 target=%v ticks=%d，want 50/200", target, ticksLeft)
	}

	sendChatCommand(t, conn, "/worldborder center 20 30")
	expectSystemChat(t, conn, "世界边界中心已设置为 (20.00, 30.00)")
	centerX, centerZ, half := instance.worldBorderSnapshot()
	instance.borderMu.RLock()
	target, ticksLeft = instance.borderTargetHalf, instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if centerX != 20 || centerZ != 30 || target != 50 || ticksLeft != 200 {
		t.Fatalf("center 后 center=(%v,%v) half=%v target=%v ticks=%d，want (20,30) 50/50/200",
			centerX, centerZ, half, target, ticksLeft)
	}

	sendChatCommand(t, conn, "/worldborder warning distance 7")
	expectSystemChat(t, conn, "世界边界警告参数已更新")
	sendChatCommand(t, conn, "/worldborder damage amount 0.5")
	expectSystemChat(t, conn, "世界边界伤害参数已更新")
	instance.borderMu.RLock()
	target, ticksLeft = instance.borderTargetHalf, instance.borderTicksLeft
	instance.borderMu.RUnlock()
	warnBlocks, warnTime := instance.worldBorderWarningConfig()
	amount, buffer := instance.worldBorderDamageConfig()
	if target != 50 || ticksLeft != 200 {
		t.Fatalf("warning/damage 后 target=%v ticks=%d，want 保留 50/200", target, ticksLeft)
	}
	if warnBlocks != 7 || warnTime != 15 || amount != 0.5 || buffer != 5 {
		t.Fatalf("参数 = warn(%d,%d) damage(%v,%v)，want (7,15)/(0.5,5)",
			warnBlocks, warnTime, amount, buffer)
	}

	sendChatCommand(t, conn, "/worldborder set 40 0")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 40.00")
	_, _, half = instance.worldBorderSnapshot()
	instance.borderMu.RLock()
	target, ticksLeft = instance.borderTargetHalf, instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if half != 20 || target != 0 || ticksLeft != 0 {
		t.Fatalf("0 秒 set 后 half=%v target=%v ticks=%d，want 20/0/0", half, target, ticksLeft)
	}

	sendChatCommand(t, conn, "/worldborder add -15")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 25.00")
	if _, _, half = instance.worldBorderSnapshot(); half != 12.5 {
		t.Fatalf("add -15 后 half=%v，want 12.5", half)
	}
}

// TestF37BorderPlayerPositionClamp 验证边界夹取：中心/尺寸变化会把越界
// 玩家拉回最近的边界点，/tp 的坐标同样经过夹取。
func TestF37BorderPlayerPositionClamp(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"F37BorderClamp"}
	instance, conn := joinServer(t, cfg, "F37BorderClamp")
	defer conn.Close()
	player := findSession(t, instance, "F37BorderClamp")
	processBarrier(t, conn)

	if x, z := clampToWorldBorderBox(100, -100, 10, 20, 20); x != 30 || z != 0 {
		t.Fatalf("夹取 (100,-100) = (%v,%v)，want (30,0)", x, z)
	}
	if x, z := clampToWorldBorderBox(10, 20, 10, 20, 20); x != 10 || z != 20 {
		t.Fatalf("边界内坐标被改写为 (%v,%v)", x, z)
	}

	x, y, z, yaw, pitch := player.playerPosition()
	player.setPlayerPosition(100, y, -100, yaw, pitch)
	instance.setWorldBorder(0, 0, 20)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	x, _, z, _, _ = player.playerPosition()
	if x != 10 || z != -10 {
		t.Fatalf("边界变化后玩家位置 = (%v,%v)，want (10,-10)", x, z)
	}
	if x, z := instance.clampToWorldBorder(100, -100); x != 10 || z != -10 {
		t.Fatalf("当前边界夹取 (100,-100) = (%v,%v)，want (10,-10)", x, z)
	}

	sendChatCommand(t, conn, "/tp 100 100 -100")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	x, y, z, _, _ = player.playerPosition()
	if x != 10 || y != 100 || z != -10 {
		t.Fatalf("/tp 夹取后位置 = (%v,%v,%v)，want (10,100,-10)", x, y, z)
	}
}

// TestF37BorderBroadcastAllJoined 验证边界同步包广播给全部已加入玩家、
// 跳过未加入会话，并携带当前警告参数与剩余收缩动画。
func TestF37BorderBroadcastAllJoined(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.setWorldBorder(0, 0, 100)
	instance.setWorldBorderTimed(0, 0, 20, 20)
	for i := 0; i < 5; i++ {
		instance.tickWorldBorder()
	}
	instance.setWorldBorderSettings(0.5, 2, 9, 30)

	var first, second, skipped bytes.Buffer
	one := &session{server: instance, writer: &first, name: "F37BorderOne", uuid: [16]byte{1}}
	one.joined.Store(true)
	two := &session{server: instance, writer: &second, name: "F37BorderTwo", uuid: [16]byte{2}}
	two.joined.Store(true)
	notJoined := &session{server: instance, writer: &skipped, name: "F37BorderHidden", uuid: [16]byte{3}}
	players := []*session{one, two, notJoined}
	instance.playersSnap.Store(&players)

	instance.broadcastWorldBorderState(one)

	for name, buffer := range map[string]*bytes.Buffer{"first": &first, "second": &second} {
		packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("%s 读取边界广播包: %v", name, err)
		}
		fields := f37BorderDecode(t, packet)
		if fields.id != 0x2A || fields.oldSize != 80 || fields.newSize != 20 || fields.speed != 15 {
			t.Fatalf("%s 边界广播包 = %+v，want old=80 new=20 lerp=15", name, fields)
		}
		if fields.warningBlocks != 9 || fields.warningTime != 30 {
			t.Fatalf("%s 警告参数 = (%d,%d)，want (9,30)", name, fields.warningBlocks, fields.warningTime)
		}
	}
	if skipped.Len() != 0 {
		t.Fatalf("未加入会话收到 %d 字节边界包", skipped.Len())
	}
}

// TestWorldBorderTimeUnitsDefaultTickAndSuffixes 验证 1.21.11 /worldborder
// set|add 的时间参数默认单位为 tick，并支持 t/s/d 后缀及非法输入拒绝。
func TestWorldBorderTimeUnitsDefaultTickAndSuffixes(t *testing.T) {
	cases := []struct {
		raw  string
		want int
		ok   bool
	}{
		{"0", 0, true},
		{"0s", 0, true},
		{"200", 200, true},
		{"50t", 50, true},
		{"10s", 200, true},
		{"0.5s", 10, true},
		{"1d", 24000, true},
		{"-1", 0, false},
		{"-5s", 0, false},
		{"10m", 0, false},
		{"s", 0, false},
		{"", 0, false},
		{"NaN", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseWorldBorderTimeTicks(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseWorldBorderTimeTicks(%q) = (%d, %v), want (%d, %v)", tc.raw, got, ok, tc.want, tc.ok)
		}
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"BorderTickOp"}
	instance, conn := joinServer(t, cfg, "BorderTickOp")
	defer conn.Close()
	processBarrier(t, conn)

	// 无后缀默认 tick：set 100 200 -> 200 tick。
	sendChatCommand(t, conn, "/worldborder set 100 200")
	expectSystemChat(t, conn, "世界边界尺寸已设置为 100.00")
	instance.borderMu.RLock()
	ticksLeft := instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if ticksLeft != 200 {
		t.Fatalf("set 100 200 ticksLeft = %d, want 200", ticksLeft)
	}

	// d 后缀：add 20 1d -> 24000 tick。
	sendChatCommand(t, conn, "/worldborder add 20 1d")
	expectSystemChat(t, conn, "世界边界尺寸已设置为")
	instance.borderMu.RLock()
	ticksLeft = instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if ticksLeft != 24000 {
		t.Fatalf("add 20 1d ticksLeft = %d, want 24000", ticksLeft)
	}

	// 非法后缀拒绝且不改变进行中的时长。
	sendChatCommand(t, conn, "/worldborder set 50 10m")
	expectSystemChat(t, conn, "时间无效。")
	instance.borderMu.RLock()
	ticksLeft = instance.borderTicksLeft
	instance.borderMu.RUnlock()
	if ticksLeft != 24000 {
		t.Fatalf("非法时间后缀不应改动 ticksLeft=%d", ticksLeft)
	}
}

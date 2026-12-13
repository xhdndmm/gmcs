//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package main

import (
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/protocol"
)

func TestMovementStateStraightForward(t *testing.T) {
	m := newMovementState(false, 0, 0, 1)
	m.setPosition(10, 64, -5, false)
	dx, dz := m.step(time.Now(), 0.2)
	if dx != 0.2 || dz != 0 {
		t.Fatalf("直线移动 step=(%v,%v), want (0.2,0)", dx, dz)
	}
}

func TestMovementStateRandomStaysWithinRadius(t *testing.T) {
	const radius = 8.0
	m := newMovementState(true, radius, 0, 42)
	m.setPosition(0, 64, 0, false)
	base := time.Unix(0, 0)
	for i := 0; i < 20000; i++ {
		now := base.Add(time.Duration(i) * time.Millisecond)
		dx, dz := m.step(now, 0.2)
		m.x += dx
		m.z += dz
		if dist := math.Hypot(m.x, m.z); dist > radius+1e-9 {
			t.Fatalf("第 %d 步越界：dist=%v radius=%v", i, dist, radius)
		}
	}
}

func TestMovementStateCorrectedPositionTurnsImmediately(t *testing.T) {
	m := newMovementState(true, 64, time.Second, 1)
	m.setPosition(0, 64, 0, false)
	m.nextTurn = time.Now().Add(time.Hour)
	m.setPosition(3, 64, 4, true)
	if !m.nextTurn.IsZero() {
		t.Fatal("服务器回拉后应立即重新选择方向")
	}
}

func TestEncodeUnsignedChatParses(t *testing.T) {
	packet := encodeUnsignedChat("hello", time.Unix(123, 0))
	message, err := protocol.ParseSignedChatMessage(packet)
	if err != nil {
		t.Fatal(err)
	}
	if message.Message != "hello" || message.Timestamp != 123000 {
		t.Fatalf("解析结果 = %+v", message)
	}
}

func TestParseAddEntityAndPosition(t *testing.T) {
	packet := protocol.EncodeAddEntity(7, [16]byte{1}, 42, 1, 2, 3, 0, 0, 0, 0, 0)
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	id, x, y, z, typeID, ok := parseAddEntity(packet, offset)
	if !ok || id != 7 || x != 1 || y != 2 || z != 3 || typeID != 42 {
		t.Fatalf("parseAddEntity = (%d,%v,%v,%v,%d,%v)", id, x, y, z, typeID, ok)
	}

	sync := protocol.EncodeEntityPositionSync(7, 4, 5, 6, 0, 0, 0, 0, 0, true)
	_, offset, err = protocol.DecodeVarInt(sync)
	if err != nil {
		t.Fatal(err)
	}
	id, x, y, z, ok = parseEntityPosition(sync, offset)
	if !ok || id != 7 || x != 4 || y != 5 || z != 6 {
		t.Fatalf("parseEntityPosition = (%d,%v,%v,%v,%v)", id, x, y, z, ok)
	}
}

func TestParseRemoveEntities(t *testing.T) {
	packet := protocol.EncodeEntityDestroy([]int32{1, 2, 3})
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	ids := parseRemoveEntities(packet, offset)
	if len(ids) != 3 || ids[0] != 1 || ids[2] != 3 {
		t.Fatalf("ids = %v", ids)
	}
}

func TestMovementStateJumpArc(t *testing.T) {
	m := newMovementState(false, 0, 0, 1)
	m.setPosition(0, 64, 0, false)
	m.startJump()
	peak := m.y
	for i := 0; i < 40; i++ {
		m.advanceVertical()
		if m.y > peak {
			peak = m.y
		}
		if !m.jumping && m.onGround {
			break
		}
	}
	if peak <= 64.5 {
		t.Fatalf("跳跃峰值过低：%v", peak)
	}
	if m.y != 64 || !m.onGround {
		t.Fatalf("跳跃未落地：y=%v onGround=%v", m.y, m.onGround)
	}
}

func TestNearestEntity(t *testing.T) {
	r := &clientRuntime{entities: map[int32]trackedEntity{
		1: {x: 10, y: 0, z: 0},
		2: {x: 1, y: 0, z: 0},
	}}
	id, ok := r.nearestEntity(0, 0, 0, 4)
	if !ok || id != 2 {
		t.Fatalf("nearest = %d, ok=%v", id, ok)
	}
	if _, ok := r.nearestEntity(0, 0, 0, 0.5); ok {
		t.Fatal("超出距离仍返回实体")
	}
}

func TestHeadingYawMatchesVanillaConvention(t *testing.T) {
	cases := []struct {
		dx, dz float64
		want   float32
	}{
		{1, 0, -90},   // +X 朝东
		{0, 1, 0},     // +Z 朝南
		{-1, 0, 90},   // -X 朝西
		{0, -1, -180}, // -Z 朝北（归一化到 [-180,180)）
	}
	for _, c := range cases {
		m := newMovementState(false, 0, 0, 1)
		m.dirX, m.dirZ = c.dx, c.dz
		if got := m.headingYaw(); got != c.want {
			t.Fatalf("headingYaw(%v,%v) = %v, want %v", c.dx, c.dz, got, c.want)
		}
	}
}

func TestWrapYawRange(t *testing.T) {
	cases := map[float32]float32{
		0: 0, 179: 179, 180: -180, 181: -179, 360: 0, -180: -180,
		-181: 179, 540: -180, -540: -180, 725: 5,
	}
	for in, want := range cases {
		if got := wrapYaw(in); got != want {
			t.Fatalf("wrapYaw(%v) = %v, want %v", in, got, want)
		}
	}
}

// TestSeedDirectionSpreadsPlayers 验证按序号分布的出发方向确实互不相同：
// 每个玩家的初始行进方向两两至少相差 15°，而不是全部挤在 +X。
func TestSeedDirectionSpreadsPlayers(t *testing.T) {
	const players = 8
	angles := make([]float64, 0, players)
	for i := 0; i < players; i++ {
		m := newMovementState(true, 64, 2*time.Second, 1+int64(i)*7919)
		m.seedDirection(2 * math.Pi * float64(i) / float64(players))
		if dist := math.Hypot(m.dirX, m.dirZ); math.Abs(dist-1) > 1e-9 {
			t.Fatalf("第 %d 个玩家方向不是单位向量：%v", i, dist)
		}
		angles = append(angles, math.Atan2(m.dirZ, m.dirX)*180/math.Pi)
	}
	for i := 0; i < len(angles); i++ {
		for j := i + 1; j < len(angles); j++ {
			diff := math.Abs(angles[i] - angles[j])
			if diff > 180 {
				diff = 360 - diff
			}
			if diff < 15 {
				t.Fatalf("玩家 %d 与 %d 的出发方向过于接近：%.1f°", i, j, diff)
			}
		}
	}
}

// TestStepAlignsLookWithHeading 验证随机漫游时视线跟着行进方向走。
func TestStepAlignsLookWithHeading(t *testing.T) {
	m := newMovementState(true, 0, time.Hour, 7)
	m.setPosition(0, 64, 0, false)
	m.dirX, m.dirZ = 0, 1 // 朝 +Z：原版 yaw 0
	m.nextTurn = time.Now().Add(time.Hour)
	m.step(time.Now(), 0.2)
	if m.yaw != 0 {
		t.Fatalf("行进方向 +Z 时 yaw = %v, want 0", m.yaw)
	}
	m.dirX, m.dirZ = -1, 0 // 朝 -X：原版 yaw 90
	m.step(time.Now(), 0.2)
	if m.yaw != 90 {
		t.Fatalf("行进方向 -X 时 yaw = %v, want 90", m.yaw)
	}
}

// readPipePacket 从 pipe 读取一个未压缩包（threshold 足够大）。
func readPipePacket(t *testing.T, conn net.Conn) []byte {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(conn, 1024)
	if err != nil {
		t.Fatalf("读取数据包失败：%v", err)
	}
	return packet
}

// TestMaybeMoveSendsPositionRotation 验证首次移动发送 Position and Rotation，
// 且朝向与 +X 行进方向一致（yaw -90）。
func TestMaybeMoveSendsPositionRotation(t *testing.T) {
	m := newMovementState(false, 0, 0, 1)
	m.setPosition(0, 64, 0, false)
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- m.maybeMove(client, 1024, 50*time.Millisecond, 0.2) }()
	packet := readPipePacket(t, server)
	if err := <-done; err != nil {
		t.Fatalf("maybeMove 失败：%v", err)
	}
	if id, _, err := protocol.DecodeVarInt(packet); err != nil ||
		id != protocol.PlayServerboundPacketIDPlayerPositionRotation {
		t.Fatalf("包 ID = %#x (err=%v), want Position and Rotation", id, err)
	}
	x, _, z, yaw, _, onGround, err := protocol.ParsePlayerPositionRotation(packet)
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if math.Abs(x-0.2) > 1e-9 || math.Abs(z) > 1e-9 {
		t.Fatalf("位置 = (%v,%v), want (0.2,0)", x, z)
	}
	if yaw != -90 {
		t.Fatalf("yaw = %v, want -90", yaw)
	}
	if !onGround {
		t.Fatal("着地状态下未上报 onGround")
	}
}

// TestMaybeMoveCatchesUpTicks 验证读循环被拖慢时按真实时间补算 tick，
// 而不是每轮只前进一个 tick（否则实际速度会低于 -speed）。
func TestMaybeMoveCatchesUpTicks(t *testing.T) {
	m := newMovementState(false, 0, 0, 1)
	m.setPosition(0, 64, 0, false)
	m.lastMove = time.Now().Add(-150 * time.Millisecond) // 落后 3 个 tick
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	done := make(chan error, 1)
	go func() { done <- m.maybeMove(client, 1024, 50*time.Millisecond, 0.2) }()
	packet := readPipePacket(t, server)
	if err := <-done; err != nil {
		t.Fatalf("maybeMove 失败：%v", err)
	}
	x, _, _, _, _, _, err := protocol.ParsePlayerPositionRotation(packet)
	if err != nil {
		t.Fatalf("解析失败：%v", err)
	}
	if math.Abs(x-0.6) > 1e-6 {
		t.Fatalf("补算后 x = %v, want ≈0.6", x)
	}
}

// TestMaybeMoveSkipsWhenDead 验证死亡期间不发送移动包。
func TestMaybeMoveSkipsWhenDead(t *testing.T) {
	m := newMovementState(true, 0, 0, 1)
	m.setPosition(0, 64, 0, false)
	sim := &clientRuntime{dead: true}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	if err := sim.stepMovement(client, 1024, clientConfig{moveInterval: 50 * time.Millisecond, speed: 4}, m); err != nil {
		t.Fatalf("stepMovement 失败：%v", err)
	}
	// 死亡时不应写入任何数据：写端立刻可读性检查通过超时判断。
	if err := server.SetReadDeadline(time.Now().Add(20 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	if _, err := server.Read(buf); err == nil {
		t.Fatal("死亡期间仍发送了移动包")
	}
}

// TestResetAfterRespawnPausesMovement 验证重生后等服务器同步位置再移动。
func TestResetAfterRespawnPausesMovement(t *testing.T) {
	m := newMovementState(true, 16, time.Second, 3)
	m.setPosition(4, 64, 5, false)
	m.resetAfterRespawn()
	if m.havePos {
		t.Fatal("重生后仍保留旧位置")
	}
	if err := m.maybeMove(nil, 1024, 50*time.Millisecond, 0.2); err != nil {
		t.Fatalf("未同步位置时 maybeMove 应直接返回：%v", err)
	}
}

// TestInputFlagsFollowState 验证输入位标志：移动置前进位，疾跑/潜行互斥，
// 跳跃期间额外置起跳位。
func TestInputFlagsFollowState(t *testing.T) {
	move := newMovementState(true, 0, 0, 1)
	cfg := clientConfig{moveInterval: 50 * time.Millisecond, sprint: true}
	if got := inputFlags(cfg, move); got != playerInputForward|protocol.PlayerInputSprint {
		t.Fatalf("疾跑输入 = %#x", got)
	}
	cfg.sneak = true
	cfg.sprint = false
	if got := inputFlags(cfg, move); got != playerInputForward|protocol.PlayerInputShift {
		t.Fatalf("潜行输入 = %#x", got)
	}
	move.jumping = true
	if got := inputFlags(cfg, move); got != playerInputForward|protocol.PlayerInputShift|protocol.PlayerInputJump {
		t.Fatalf("跳跃输入 = %#x", got)
	}
	if got := inputFlags(clientConfig{}, nil); got != 0 {
		t.Fatalf("静止输入 = %#x", got)
	}
}

// TestNearestEntityAcceptsIDZero 验证实体 ID 0 不被当成“未找到”。
func TestNearestEntityAcceptsIDZero(t *testing.T) {
	r := &clientRuntime{entities: map[int32]trackedEntity{
		0: {x: 0.5, y: 0, z: 0},
	}}
	id, ok := r.nearestEntity(0, 0, 0, 4)
	if !ok || id != 0 {
		t.Fatalf("nearest = %d, ok=%v", id, ok)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"errors"
	"net"
	"runtime"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// loginStallTimeout / configurationStallTimeout 是登录/配置阶段超时测试
// 使用的缩短后的单次读超时。生产默认值（loginTimeout /
// configurationTimeout）是 30 秒，真实等待 30 秒会让这些测试失去可运行性。
const (
	loginStallTimeout         = 200 * time.Millisecond
	configurationStallTimeout = 500 * time.Millisecond
)

// shortenStageTimeouts 把登录/配置阶段的单次读超时缩短，并在测试结束时
// 恢复。它注册的 Cleanup 必须早于服务器启动（Cleanup 为 LIFO），这样恢复
// 发生在服务器（及其所有会话 goroutine）完全停止之后，避免测试 goroutine
// 与残留会话 goroutine 竞争这两个包级变量。
func shortenStageTimeouts(t *testing.T, login, configuration time.Duration) {
	t.Helper()
	previousLogin, previousConfiguration := loginTimeout, configurationTimeout
	loginTimeout, configurationTimeout = login, configuration
	t.Cleanup(func() {
		loginTimeout, configurationTimeout = previousLogin, previousConfiguration
	})
}

// startStageTimeoutServer 启动一台测试服务器并返回实例与监听地址；不预先
// 加入任何玩家，便于测试直接构造停滞在登录/配置阶段的连接。
// 与 joinServerObserved 使用相同的测试设置（手动 Tick、关闭天气/自动保存）。
func startStageTimeoutServer(t *testing.T) (*Server, string) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ViewDistance = 2
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.keepAliveInterval = time.Hour
	instance.tickInterval = 0
	instance.chunkUnloadInterval = time.Hour
	instance.chunkUnloadGrace = 0
	instance.dimensionIdleGrace = time.Hour
	instance.playerAutosaveInterval = time.Hour
	instance.weatherEnabled = false
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	t.Cleanup(func() { _ = instance.closeWorlds() })
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-serveResult:
			if err != nil {
				t.Errorf("Serve() after cancellation: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Error("Serve() did not stop after context cancellation")
		}
	})
	return instance, listener.Addr().String()
}

// dialHandshaken 建立 TCP 连接并发送握手包（next state = 2，登录），
// 之后的阶段数据完全由调用方决定。
func dialHandshaken(t *testing.T, instance *Server, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, instance.config.ProtocolVersion)
	handshake = appendTestString(handshake, "localhost")
	handshake = append(handshake, 0x63, 0xDD)
	handshake = protocol.AppendVarInt(handshake, 2)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}
	return conn
}

// expectServerClosed 断言服务端在 wait 内主动关闭了连接：客户端读返回
// EOF 或连接重置错误，且不是客户端自身读超时。返回关闭耗时。
func expectServerClosed(t *testing.T, conn net.Conn, wait time.Duration, what string) time.Duration {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(wait)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var buf [1]byte
	_, err := conn.Read(buf[:])
	elapsed := time.Since(start)
	if err == nil {
		t.Fatalf("%s：服务端仍向停滞连接发送数据", what)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatalf("%s：服务端在 %v 内没有关闭连接（客户端读超时: %v）", what, wait, err)
	}
	return elapsed
}

// stableGoroutineCount 等到 goroutine 数稳定（连续两次采样相同）后返回。
// Serve 的后台循环在 startStageTimeoutServer 返回后才启动，直接取样会把
// 它们计入“多出来的 goroutine”，让基线失去意义。
func stableGoroutineCount() int {
	deadline := time.Now().Add(5 * time.Second)
	previous := runtime.NumGoroutine()
	for time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
		current := runtime.NumGoroutine()
		if current == previous {
			return current
		}
		previous = current
	}
	return previous
}

// waitGoroutinesSettle 等待 goroutine 数回落到基线附近。阈值刻意放宽：
// 测试服务器仍可能保持少量后台 goroutine（区块/世界相关），这里只验证
// 停滞连接不会永久残留会话 goroutine，不做精确断言以免 flaky。
func waitGoroutinesSettle(t *testing.T, baseline int, what string) int {
	t.Helper()
	const tolerance = 8
	deadline := time.Now().Add(10 * time.Second)
	current := runtime.NumGoroutine()
	for current > baseline+tolerance && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		current = runtime.NumGoroutine()
	}
	if current > baseline+tolerance {
		t.Fatalf("%s：goroutine 未回落到基线附近（基线 %d，当前 %d，阈值 +%d）",
			what, baseline, current, tolerance)
	}
	return current
}

// TestLoginTimeoutClosesStalledConnection 是登录阶段 30 秒超时的真实连接
// 测试：握手完成后既不发送 Login Start，也不发送完整帧，服务端必须按
// 单次读超时关闭连接，不 panic，且会话 goroutine 退出。
func TestLoginTimeoutClosesStalledConnection(t *testing.T) {
	shortenStageTimeouts(t, loginStallTimeout, loginStallTimeout)
	instance, addr := startStageTimeoutServer(t)
	baseline := stableGoroutineCount()

	cases := []struct {
		name string
		send func(t *testing.T, conn net.Conn)
	}{
		{
			// 握手成功后完全不发送：服务端阻塞在 Login Start 的帧长度读取上。
			name: "silent",
			send: func(*testing.T, net.Conn) {},
		},
		{
			// 半个登录包：声明 16 字节帧长度但只发送 3 字节负载，
			// 服务端阻塞在 io.ReadFull 上而不是收到一个可解析的包。
			name: "partial frame",
			send: func(t *testing.T, conn net.Conn) {
				t.Helper()
				frame := protocol.AppendVarInt(nil, 16)
				frame = append(frame, 0x00, 0x00, 0x00)
				if _, err := conn.Write(frame); err != nil {
					t.Fatal(err)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := dialHandshaken(t, instance, addr)
			tc.send(t, conn)
			peak := runtime.NumGoroutine()
			elapsed := expectServerClosed(t, conn, 10*loginStallTimeout, "登录阶段停滞连接")
			if elapsed < loginStallTimeout/2 {
				t.Fatalf("连接在 %v 就被关闭，短于缩短后的登录读超时 %v", elapsed, loginStallTimeout)
			}
			settled := waitGoroutinesSettle(t, baseline, "登录阶段停滞连接")
			t.Logf("%s：登录读超时 %v，关闭耗时 %v，goroutine 基线 %d 峰值 %d 回落后 %d",
				tc.name, loginStallTimeout, elapsed, baseline, peak, settled)
		})
	}
}

// TestConfigurationTimeoutClosesPartialFrame 是配置阶段 30 秒超时的真实连接
// 测试：完成登录并进入配置阶段后，发送一个“声明长度大于实际数据”的帧并
// 停止写入，服务端必须在单次读超时后关闭连接（配置阶段的绝对截止时间
// 60 秒远大于缩短后的 200 毫秒，因此这里验证的是空闲读超时路径）。
func TestConfigurationTimeoutClosesPartialFrame(t *testing.T) {
	shortenStageTimeouts(t, 5*time.Second, configurationStallTimeout)
	instance, addr := startStageTimeoutServer(t)
	baseline := stableGoroutineCount()

	conn := dialHandshaken(t, instance, addr)
	loginStart := protocol.AppendVarInt(nil, 0)
	loginStart = appendTestString(loginStart, "StalledConfig")
	uuid := protocol.OfflineUUID("StalledConfig")
	loginStart = append(loginStart, uuid[:]...)
	if err := protocol.WritePacket(conn, loginStart); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// Set Compression
	setCompression, err := protocol.ReadPacket(conn)
	if err != nil {
		t.Fatal(err)
	}
	if id, _, err := protocol.DecodeVarInt(setCompression); err != nil || id != 3 {
		t.Fatalf("expected set compression, got %#x (err=%v)", id, err)
	}
	// Login Success
	if id, _ := readCompressedPacket(t, conn); id != 2 {
		t.Fatalf("expected login success, got %#x", id)
	}
	// Login Acknowledged → 进入配置阶段
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 3), compressionThreshold); err != nil {
		t.Fatal(err)
	}
	// 配置阶段初始包：Brand → Feature Flags → Known Packs
	for _, want := range []int32{0x01, 0x0C, 0x0E} {
		if id, _ := readCompressedPacket(t, conn); id != want {
			t.Fatalf("expected configuration packet %#x, got %#x", want, id)
		}
	}

	// 声明 64 字节的帧只发送 4 字节：服务端阻塞在剩余字节的读取上。
	partial := protocol.AppendVarInt(nil, 64)
	partial = append(partial, 0x00, 0x00, 0x00, 0x00)
	if _, err := conn.Write(partial); err != nil {
		t.Fatal(err)
	}
	peak := runtime.NumGoroutine()
	elapsed := expectServerClosed(t, conn, 10*configurationStallTimeout, "配置阶段半包连接")
	if elapsed < configurationStallTimeout/2 {
		t.Fatalf("连接在 %v 就被关闭，短于缩短后的配置读超时 %v", elapsed, configurationStallTimeout)
	}
	// 上界用于区分阶段：若连接停在登录阶段，关闭耗时会接近 5 秒的登录
	// 读超时而不是 500 毫秒的配置读超时。
	if elapsed > 5*configurationStallTimeout {
		t.Fatalf("关闭耗时 %v 明显超过配置读超时 %v，停滞可能发生在登录阶段",
			elapsed, configurationStallTimeout)
	}
	settled := waitGoroutinesSettle(t, baseline, "配置阶段半包连接")
	t.Logf("配置读超时 %v，关闭耗时 %v，goroutine 基线 %d 峰值 %d 回落后 %d",
		configurationStallTimeout, elapsed, baseline, peak, settled)

	// 停滞连接不得占用在线玩家表。
	if instance.findJoinedPlayer("StalledConfig") != nil {
		t.Fatal("停滞在配置阶段的连接被登记为在线玩家")
	}
}

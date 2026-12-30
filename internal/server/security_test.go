//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestConfigurationStageDeadlineIsAbsolute(t *testing.T) {
	s := &session{configurationDeadline: time.Now().Add(-time.Millisecond)}
	if _, err := s.readConfigurationPacket(); err == nil {
		t.Fatal("expected expired configuration stage to fail")
	}
}

func TestPlayerRecordSanitizerRejectsNonFiniteValues(t *testing.T) {
	absorption := float32(math.NaN())
	record := playerRecord{
		X: math.NaN(), Y: math.Inf(1), Z: math.Inf(-1),
		Yaw: float32(math.NaN()), Pitch: float32(math.Inf(1)),
		Health:     float32(math.NaN()),
		Saturation: float32(math.Inf(-1)),
		Exhaustion: float32(math.NaN()),
		Absorption: &absorption,
	}
	sanitizePlayerRecord(&record)
	for name, value := range map[string]float64{
		"x": record.X, "y": record.Y, "z": record.Z,
		"yaw": float64(record.Yaw), "pitch": float64(record.Pitch),
		"health": float64(record.Health), "saturation": float64(record.Saturation),
		"exhaustion": float64(record.Exhaustion),
	} {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			t.Fatalf("%s仍是非有限值: %v", name, value)
		}
	}
	if record.Absorption != nil {
		t.Fatal("非有限 absorption 应被清除")
	}
}

func TestSessionOutputQueueDoesNotBlockOnSlowClient(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer clientConn.Close()
	s := &session{
		conn:     serverConn,
		writer:   serverConn,
		buffered: bufio.NewWriterSize(serverConn, sessionWriteBufferSize),
		done:     make(chan struct{}),
	}
	// 小超时让 writer 的阻塞写尽快结束，测试本身不依赖 5 秒生产超时。
	serverConn.SetWriteDeadline(time.Now().Add(200 * time.Millisecond))
	if !s.startOutput() {
		t.Fatal("startOutput failed")
	}
	frame := make([]byte, 1024)
	start := time.Now()
	for i := 0; i < sessionOutputQueueSize*2; i++ {
		_ = s.writeFrame(frame)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("入队被慢客户端阻塞: %v", elapsed)
	}
	s.stopOutput()
}

func TestSwingBudgetLimitsBroadcastAmplification(t *testing.T) {
	var budget packetBudget
	now := time.Now()
	accepted := 0
	for i := 0; i < 2000; i++ {
		if budget.allow(now, swingRate, swingBurst) {
			accepted++
		}
	}
	if accepted > int(swingBurst) {
		t.Fatalf("同一瞬间接受了 %d 个 SwingArm，超过突发额度 %d", accepted, int(swingBurst))
	}
}

func TestDuplicateLoginReplacesOldSession(t *testing.T) {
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
	instance.playerAutosaveInterval = time.Hour
	instance.chunkUnloadInterval = time.Hour
	instance.dimensionIdleGrace = time.Hour
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-serveResult:
		case <-time.After(5 * time.Second):
			t.Error("Serve() did not stop")
		}
	})
	addr := listener.Addr().String()
	first := joinAt(t, cfg, addr, "DupUser")
	second := joinAt(t, cfg, addr, "DupUser")

	// 旧连接最终必须被关闭（可能先收到 duplicate_login 断连包）。
	if err := first.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := protocol.ReadPacketWithCompression(first, compressionThreshold); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("旧会话在同 UUID 重连后仍然存活")
		}
	}
	if instance.findJoinedPlayer("DupUser") == nil {
		t.Fatal("新会话未保留在在线玩家表")
	}
	// 新会话仍能正常处理命令，说明旧会话退出没有把它移除。
	command := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommand)
	command = appendTestString(command, "/list")
	if err := protocol.WritePacketWithCompression(second, command, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectSystemChat(t, second, "DupUser")
}

func TestPreAuthPerIPLimitAndRelease(t *testing.T) {
	s := &Server{}
	leases := make([]*preAuthLease, 0, maxPreAuthPerIP)
	for i := 0; i < maxPreAuthPerIP; i++ {
		lease := s.acquirePreAuth("203.0.113.7")
		if lease == nil {
			t.Fatalf("第 %d 个预认证连接被错误拒绝", i+1)
		}
		leases = append(leases, lease)
	}
	if lease := s.acquirePreAuth("203.0.113.7"); lease != nil {
		t.Fatal("超过每 IP 预认证上限后仍被接受")
	}
	if lease := s.acquirePreAuth("203.0.113.8"); lease == nil {
		t.Fatal("其他 IP 不应受该 IP 配额影响")
	} else {
		lease.release()
	}
	for _, lease := range leases {
		lease.release()
	}
	if lease := s.acquirePreAuth("203.0.113.7"); lease == nil {
		t.Fatal("释放配额后应能重新连接")
	} else {
		lease.release()
	}
}

func TestOldSessionCannotOverwriteNewPlayerSave(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	var uuid [16]byte
	oldSession := &session{server: &Server{config: cfg}, uuid: uuid, name: "Old"}
	newSession := &session{server: &Server{config: cfg}, uuid: uuid, name: "New"}
	srv := &Server{config: cfg, players: make(map[[16]byte]*session)}
	srv.players[uuid] = newSession
	// 旧会话的退出保存必须被忽略；不应因零值物品栏/状态 panic，也不应写文件。
	srv.savePlayerData(oldSession)
	if _, ok := srv.playerDataSnapshot(uuid); ok {
		t.Fatal("旧会话覆盖了新会话的玩家存档")
	}
}

func TestSwingArmBroadcastIsRateLimited(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ViewDistance = 2
	cfg.SpawnMonsters = false
	instance, sender := joinServer(t, cfg, "Swinger")
	_ = instance
	observer := joinAt(t, cfg, sender.RemoteAddr().String(), "Observer")

	swing := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSwingArm)
	swing = protocol.AppendVarInt(swing, 0) // main hand
	for i := 0; i < 2000; i++ {
		if err := protocol.WritePacketWithCompression(sender, swing, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}
	if err := observer.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	animate := 0
	for {
		packet, err := protocol.ReadPacketWithCompression(observer, compressionThreshold)
		if err != nil {
			break
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			break
		}
		if id == protocol.PlayPacketIDAnimate {
			animate++
		}
	}
	if animate == 0 || animate >= 2000 {
		t.Fatalf("SwingArm 广播数量异常: animate=%d", animate)
	}
}

func TestSecurityCommandBlockLevel2BlocksOp(t *testing.T) {
	srv := newTestHeadlessServer(t, 202611)
	exec := &session{server: srv, name: "@", system: true, systemLevel: 2}
	opSpec, ok := commandByName("op")
	if !ok {
		t.Fatal("op command spec not found")
	}
	stopSpec, ok := commandByName("stop")
	if !ok {
		t.Fatal("stop command spec not found")
	}
	saySpec, ok := commandByName("say")
	if !ok {
		t.Fatal("say command spec not found")
	}
	if srv.canUseCommand(exec, opSpec) {
		t.Fatal("command block executor (level 2) must not be allowed to run /op")
	}
	if srv.canUseCommand(exec, stopSpec) {
		t.Fatal("command block executor (level 2) must not be allowed to run /stop")
	}
	if !srv.canUseCommand(exec, saySpec) {
		t.Fatal("command block executor (level 2) should be allowed to run /say")
	}
}

func TestSecurityMSMPBatchLimitAndAsyncNotify(t *testing.T) {
	srv := newTestHeadlessServer(t, 202612)
	items := make([]string, msmpMaxBatchSize+1)
	for i := range items {
		items[i] = fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"minecraft:server/status"}`, i+1)
	}
	payload := "[" + strings.Join(items, ",") + "]"
	respBytes := srv.dispatchMSMPPayload([]byte(payload))
	var resp msmpResponse
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("unmarshal batch error: %v (%s)", err, string(respBytes))
	}
	if resp.Error == nil || resp.Error.Code != msmpErrInvalidReq {
		t.Fatalf("expected invalid request error for oversized batch, got %+v", resp.Error)
	}

	// 慢速客户端通知队列满时非阻塞丢弃，不会阻塞调用方。
	c := newMSMPClient(nil)
	defer c.stopNotify()
	for i := 0; i < msmpNotifyQueueSize; i++ {
		if !c.enqueueNotification([]byte("msg")) {
			t.Fatalf("enqueue %d should succeed", i)
		}
	}
	if c.enqueueNotification([]byte("overflow")) {
		t.Fatal("enqueue beyond queue capacity should drop non-blockingly")
	}
}

func TestSecurityMgmtAuthRateLimit(t *testing.T) {
	srv := newTestHeadlessServer(t, 202613)
	srv.config.WebAdminSecret = "super-secret"
	h := srv.webAdminHandler()

	// 连续超过默认 10 次失败后触发 429
	got429 := false
	for i := 0; i < 15; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
		req.RemoteAddr = "198.51.100.25:4321"
		req.Header.Set("Authorization", "Bearer wrong-secret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			got429 = true
			break
		}
	}
	if !got429 {
		t.Fatal("expected 429 Too Many Requests after repeated WebAdmin auth failures")
	}

	// 其他 IP 不受影响
	okReq := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	okReq.RemoteAddr = "198.51.100.99:4321"
	okReq.Header.Set("Authorization", "Bearer super-secret")
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("unrelated IP should still succeed, got %d", okRec.Code)
	}
}

func TestSecurityWebAdminConfigDifficultyAndStop(t *testing.T) {
	srv := newTestHeadlessServer(t, 202614)
	srv.config.WebAdminSecret = "web-secret"
	h := srv.webAdminHandler()

	// 非法 difficulty 返回 400
	badReq := httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewBufferString(`{"motd":"hi","max_players":10,"difficulty":"insane","idle_hibernate_seconds":0}`))
	badReq.RemoteAddr = "127.0.0.1:5000"
	badReq.Header.Set("Authorization", "Bearer web-secret")
	badRec := httptest.NewRecorder()
	h.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid difficulty, got %d", badRec.Code)
	}

	// 合法 difficulty 返回 200
	goodReq := httptest.NewRequest(http.MethodPost, "/api/config", bytes.NewBufferString(`{"motd":"hi","max_players":10,"difficulty":"hard","idle_hibernate_seconds":0}`))
	goodReq.RemoteAddr = "127.0.0.1:5000"
	goodReq.Header.Set("Authorization", "Bearer web-secret")
	goodRec := httptest.NewRecorder()
	h.ServeHTTP(goodRec, goodReq)
	if goodRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid difficulty, got %d: %s", goodRec.Code, goodRec.Body.String())
	}

	// /api/action command=stop 应触发 stopCh 关闭
	stopReq := httptest.NewRequest(http.MethodPost, "/api/action", bytes.NewBufferString(`{"action":"command","command":"stop"}`))
	stopReq.RemoteAddr = "127.0.0.1:5000"
	stopReq.Header.Set("Authorization", "Bearer web-secret")
	stopRec := httptest.NewRecorder()
	h.ServeHTTP(stopRec, stopReq)
	if stopRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for stop command, got %d", stopRec.Code)
	}
	select {
	case <-srv.stopCh:
	default:
		t.Fatal("expected stop command via WebAdmin /api/action to close stopCh")
	}
}

func TestSecurityChatKeySignatureFailClosedWhenEnforced(t *testing.T) {
	cfg := config.Default()
	cfg.OnlineMode = true
	cfg.EnforceSecureProfile = true
	s := &Server{config: cfg}
	if err := s.verifyChatKeySignature([16]byte{1}, time.Now().Add(time.Hour).UnixMilli(), []byte{1}, []byte{2}); err == nil {
		t.Fatal("expected verifyChatKeySignature to fail closed when online+enforce_secure_profile and keys are missing")
	}
}

func TestSecurityWebAdminNoPlayerInnerHTML(t *testing.T) {
	data, err := webAdminFS.ReadFile("webadmin/index.html")
	if err != nil {
		t.Fatalf("read webadmin/index.html: %v", err)
	}
	content := string(data)
	if strings.Contains(content, "playerBody').innerHTML") || strings.Contains(content, `playerBody").innerHTML`) {
		t.Fatal("webadmin/index.html must not assign playerBody.innerHTML")
	}
	if !strings.Contains(content, "tdName.textContent") {
		t.Fatal("webadmin/index.html should render player names via textContent")
	}
}

func TestSecurityQueryChallengeStatelessNoClearDoS(t *testing.T) {
	store := newQueryChallengeStore()
	now := time.Unix(1_700_000_010, 0)
	legitHost := "203.0.113.5"
	token := store.issue(legitHost, now)

	// 洪泛 10,000 个伪造源 IP 后，合法客户端的 token 依然有效
	for i := 0; i < 10000; i++ {
		_ = store.issue(fmt.Sprintf("198.51.%d.%d", i/256, i%256), now)
	}
	if !store.verify(legitHost, token, now) {
		t.Fatal("legitimate query challenge token must remain valid after spoofed IP flood")
	}
	// 跨入下一个 30s 窗口仍在宽限期内（上一窗口），再下一个窗口过期
	if !store.verify(legitHost, token, now.Add(queryChallengeTTL)) {
		t.Fatal("token should remain valid across adjacent 30s bucket boundary")
	}
	if store.verify(legitHost, token, now.Add(2*queryChallengeTTL+time.Second)) {
		t.Fatal("token should expire after two 30s windows")
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestSignedCommandArgumentSignatureVerification 验证带签名命令（0x07）的参数签名校验：
// 合法签名推进消息链、篡改/错误密钥/未知参数名/缺失签名/倒退时间戳/过期公钥/损坏链均被明确拒绝，
// 且离线无会话模式下保持无签名兼容。
func TestSignedCommandArgumentSignatureVerification(t *testing.T) {
	key, chatSession := testChatSession(t)
	otherKey, _ := testChatSession(t)
	serviceKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	sender := [16]byte{0x21, 0x22, 0x23}
	chatSession.KeySignature = signMojangPlayerKey(t, serviceKey, sender, chatSession.ExpireTime, chatSession.PublicKey)
	now := time.Now().UnixMilli()

	newSession := func(enforceSecure bool) *session {
		srv := &Server{config: config.Default(), chatServicesKeys: []*rsa.PublicKey{&serviceKey.PublicKey}}
		srv.config.OnlineMode = enforceSecure
		srv.config.EnforceSecureProfile = enforceSecure
		return &session{uuid: sender, name: "CmdSigner", server: srv}
	}

	// 1. 合法签名：say / me / msg / teammsg 依次校验并推进链序号。
	s := newSession(true)
	if res := s.acceptChatSession(chatSession); res != chatSessionAccepted {
		t.Fatalf("acceptChatSession = %v", res)
	}
	cases := []struct {
		cmd     string
		argName string
		argText string
	}{
		{"say hello everyone", "message", "hello everyone"},
		{"me waves politely", "action", "waves politely"},
		{"msg Bob secret note", "message", "secret note"},
		{"teammsg rally point", "message", "rally point"},
	}
	for i, tc := range cases {
		ts := now + int64(i)
		salt := int64(100 + i)
		sig := signChatPayload(t, key, sender, chatSession.SessionUUID, int32(i), salt, ts, tc.argText, nil)
		cmd := protocol.SignedChatCommand{
			Command:   tc.cmd,
			Timestamp: ts,
			Salt:      salt,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{
				{Name: tc.argName, Signature: sig},
			},
			LastSeenChecksum: 1,
		}
		if reason := s.verifySignedChatCommand(cmd, nil); reason != "" {
			t.Fatalf("合法签名命令 %q 被拒绝: %q", tc.cmd, reason)
		}
	}
	if s.chatChain.nextIndex != int32(len(cases)) {
		t.Fatalf("消息链序号 = %d, want %d", s.chatChain.nextIndex, len(cases))
	}

	// 无可签名参数的命令（如 list）带 0 个参数签名也合法且不推进链序号。
	if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
		Command:          "list",
		Timestamp:        now + 10,
		LastSeenChecksum: 1,
	}, nil); reason != "" {
		t.Fatalf("无消息参数命令 /list 被拒绝: %q", reason)
	}
	if s.chatChain.nextIndex != int32(len(cases)) {
		t.Fatalf("/list 不应推进链序号: got %d", s.chatChain.nextIndex)
	}

	// 2. 篡改参数文本：签名不匹配 -> invalid_signature 且链损坏。
	t.Run("tampered_argument", func(t *testing.T) {
		s := newSession(true)
		s.acceptChatSession(chatSession)
		sig := signChatPayload(t, key, sender, chatSession.SessionUUID, 0, 7, now, "original", nil)
		cmd := protocol.SignedChatCommand{
			Command:            "say tampered",
			Timestamp:          now,
			Salt:               7,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: sig}},
		}
		if reason := s.verifySignedChatCommand(cmd, nil); reason != "chat.disabled.invalid_signature" {
			t.Fatalf("篡改参数原因 = %q, want chat.disabled.invalid_signature", reason)
		}
		if !s.chatChain.broken {
			t.Fatal("签名失败后消息链应标记为损坏")
		}
		// 链损坏后即使签名合法也必须拒绝。
		goodSig := signChatPayload(t, key, sender, chatSession.SessionUUID, 0, 8, now+1, "ok", nil)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say ok",
			Timestamp:          now + 1,
			Salt:               8,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: goodSig}},
		}, nil); reason != "chat.disabled.chain_broken" {
			t.Fatalf("链损坏后原因 = %q, want chat.disabled.chain_broken", reason)
		}
	})

	// 3. 错误密钥签名。
	t.Run("wrong_key", func(t *testing.T) {
		s := newSession(true)
		s.acceptChatSession(chatSession)
		sig := signChatPayload(t, otherKey, sender, chatSession.SessionUUID, 0, 9, now, "hello", nil)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say hello",
			Timestamp:          now,
			Salt:               9,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: sig}},
		}, nil); reason != "chat.disabled.invalid_signature" {
			t.Fatalf("错误密钥原因 = %q, want chat.disabled.invalid_signature", reason)
		}
	})

	// 4. 未知参数名与重复参数名均拒绝。
	t.Run("unknown_and_duplicate_arg", func(t *testing.T) {
		s := newSession(true)
		s.acceptChatSession(chatSession)
		sig := signChatPayload(t, key, sender, chatSession.SessionUUID, 0, 10, now, "hello", nil)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say hello",
			Timestamp:          now,
			Salt:               10,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "bogus", Signature: sig}},
		}, nil); reason != "chat.disabled.invalid_signature" {
			t.Fatalf("未知参数名原因 = %q, want chat.disabled.invalid_signature", reason)
		}

		s2 := newSession(true)
		s2.acceptChatSession(chatSession)
		sig2 := signChatPayload(t, key, sender, chatSession.SessionUUID, 1, 10, now, "hello", nil)
		if reason := s2.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:   "say hello",
			Timestamp: now,
			Salt:      10,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{
				{Name: "message", Signature: sig},
				{Name: "message", Signature: sig2},
			},
		}, nil); reason != "chat.disabled.invalid_signature" {
			t.Fatalf("重复参数名原因 = %q, want chat.disabled.invalid_signature", reason)
		}
	})

	// 5. 已建立会话但省略必需参数签名。
	t.Run("missing_required_signature", func(t *testing.T) {
		s := newSession(false)
		s.acceptChatSession(chatSession)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:   "say unsigned",
			Timestamp: now,
		}, nil); reason != "chat.disabled.missingProfileKey" {
			t.Fatalf("缺失参数签名原因 = %q, want chat.disabled.missingProfileKey", reason)
		}
	})

	// 6. 时间戳倒退与公钥过期。
	t.Run("out_of_order_and_expired", func(t *testing.T) {
		s := newSession(true)
		s.acceptChatSession(chatSession)
		sig0 := signChatPayload(t, key, sender, chatSession.SessionUUID, 0, 1, now, "first", nil)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say first",
			Timestamp:          now,
			Salt:               1,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: sig0}},
		}, nil); reason != "" {
			t.Fatalf("首条命令失败: %q", reason)
		}
		sig1 := signChatPayload(t, key, sender, chatSession.SessionUUID, 1, 2, now-1000, "second", nil)
		if reason := s.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say second",
			Timestamp:          now - 1000,
			Salt:               2,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: sig1}},
		}, nil); reason != "chat.disabled.out_of_order_chat" {
			t.Fatalf("倒退时间戳原因 = %q, want chat.disabled.out_of_order_chat", reason)
		}

		sExp := newSession(true)
		expired := chatSession
		expired.ExpireTime = time.Now().Add(-time.Minute).UnixMilli()
		expired.KeySignature = signMojangPlayerKey(t, serviceKey, sender, expired.ExpireTime, expired.PublicKey)
		sExp.acceptChatSession(expired)
		if reason := sExp.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:            "say late",
			Timestamp:          now,
			Salt:               1,
			ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "message", Signature: sig0}},
		}, nil); reason != "chat.disabled.expiredProfileKey" {
			t.Fatalf("过期公钥原因 = %q, want chat.disabled.expiredProfileKey", reason)
		}
	})

	// 7. 离线/无会话模式兼容：未启用 enforce-secure-profile 时放行，启用时拒绝。
	t.Run("offline_compatibility", func(t *testing.T) {
		offline := newSession(false)
		if reason := offline.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:   "say offline hello",
			Timestamp: now,
		}, nil); reason != "" {
			t.Fatalf("离线兼容模式不应拒绝无签名命令: %q", reason)
		}
		enforced := newSession(true)
		if reason := enforced.verifySignedChatCommand(protocol.SignedChatCommand{
			Command:   "say enforced",
			Timestamp: now,
		}, nil); reason != "chat.disabled.missingProfileKey" {
			t.Fatalf("开启安全档案但无会话原因 = %q, want chat.disabled.missingProfileKey", reason)
		}
	})
}

// TestSignedCommandDefaultMojangKeyAutoFetchPath 验证通过默认自动拉取路径
// （refreshChatServicesKeys 从 /publickeys 拉取 Mojang 服务公钥）加载公钥后，
// 端到端会话公钥校验与带签名命令（0x07）参数签名校验的完整链路。
func TestSignedCommandDefaultMojangKeyAutoFetchPath(t *testing.T) {
	serviceKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	serviceDER, err := x509.MarshalPKIXPublicKey(&serviceKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	publicKeysServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"playerCertificateKeys": []map[string]string{
				{"publicKey": base64.StdEncoding.EncodeToString(serviceDER)},
			},
		})
	}))
	defer publicKeysServer.Close()

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, "MojangCmdUser")
	defer conn.Close()

	// 走默认自动拉取方法 refreshChatServicesKeys 加载 Mojang 公钥。
	instance.chatServicesKeyMu.Lock()
	instance.chatPublicKeysURL = publicKeysServer.URL
	instance.chatPublicKeysClient = publicKeysServer.Client()
	instance.chatServicesKeyMu.Unlock()
	instance.refreshChatServicesKeys()

	instance.chatServicesKeyMu.RLock()
	loaded := len(instance.chatServicesKeys)
	instance.chatServicesKeyMu.RUnlock()
	if loaded != 1 {
		t.Fatalf("refreshChatServicesKeys 加载公钥数量 = %d, want 1", loaded)
	}

	player := findSession(t, instance, "MojangCmdUser")

	playerKey, chatSession := testChatSession(t)
	chatSession.SessionUUID = [16]byte{0x91, 0x92, 0x93, 0x94}
	chatSession.ExpireTime = time.Now().Add(time.Hour).UnixMilli()
	chatSession.KeySignature = signMojangPlayerKey(t, serviceKey, player.uuid, chatSession.ExpireTime, chatSession.PublicKey)
	sendChatSessionUpdate(t, conn, chatSession)
	matrixSync(t, conn)

	// 合法签名命令：/me waves（无需 OP，且触发系统消息广播）。
	ts := time.Now().UnixMilli()
	salt := int64(0x12345)
	sig := signChatPayload(t, playerKey, player.uuid, chatSession.SessionUUID, 0, salt, ts, "waves", nil)
	packet, err := protocol.MarshalSignedChatCommand(protocol.SignedChatCommand{
		Command:            "me waves",
		Timestamp:          ts,
		Salt:               salt,
		ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "action", Signature: sig}},
		LastSeenChecksum:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	matrixSync(t, conn)
	if player.chatChain == nil || player.chatChain.nextIndex != 1 {
		t.Fatalf("合法带签名命令未推进消息链: %+v", player.chatChain)
	}

	// 伪造参数签名命令：必须按 chat.disabled.invalid_signature 断开连接。
	otherKey, _ := testChatSession(t)
	badSig := signChatPayload(t, otherKey, player.uuid, chatSession.SessionUUID, 1, salt+1, ts+1, "forged", nil)
	badPacket, err := protocol.MarshalSignedChatCommand(protocol.SignedChatCommand{
		Command:            "me forged",
		Timestamp:          ts + 1,
		Salt:               salt + 1,
		ArgumentSignatures: []protocol.SignedChatCommandArgument{{Name: "action", Signature: badSig}},
		LastSeenChecksum:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := protocol.WritePacketWithCompression(conn, badPacket, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	if got := expectKickComponent(t, conn); got != "chat.disabled.invalid_signature" {
		t.Fatalf("伪造命令参数签名断开原因 = %q, want chat.disabled.invalid_signature", got)
	}
}

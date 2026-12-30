//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func buildVelocityPluginResponse(messageID int32, successful bool, data []byte) []byte {
	pkt := protocol.AppendVarInt(nil, protocol.LoginServerboundPacketIDCustomQueryAnswer)
	pkt = protocol.AppendVarInt(pkt, messageID)
	if !successful {
		return append(pkt, 0x00)
	}
	pkt = append(pkt, 0x01)
	return append(pkt, data...)
}

func buildLoginStartPacket(name string, uuid [16]byte) []byte {
	pkt := protocol.AppendVarInt(nil, protocol.LoginPacketIDStart)
	pkt = protocol.AppendVarInt(pkt, int32(len(name)))
	pkt = append(pkt, name...)
	return append(pkt, uuid[:]...)
}

func TestVelocityModernForwardingLoginFlow(t *testing.T) {
	const secret = "test-velocity-forwarding-secret"
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.VelocityForwardingEnabled = true
	cfg.VelocityForwardingSecret = secret
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid velocity config failed validation: %v", err)
	}

	srv := &Server{
		config:          cfg,
		permissionIndex: buildPermissionIndex(cfg),
	}
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()

	sess := newSession(srv, serverConn, supportedProtocolVersion)
	sess.protocolVersion = supportedProtocolVersion

	wantUUID := [16]byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80, 0x90, 0xA0, 0xB0, 0xC0, 0xD0, 0xE0, 0xF0, 0x01}
	wantProps := []protocol.GameProfileProperty{
		{Name: "textures", Value: "eyJ0ZXh0dXJlcyI6e319", Signed: true, Signature: "sig-xyz"},
	}

	done := make(chan bool, 1)
	go func() {
		done <- sess.runLogin()
	}()

	// 1. Client sends LoginStart
	if err := protocol.WritePacket(clientConn, buildLoginStartPacket("ProxyPlayer", [16]byte{})); err != nil {
		t.Fatalf("write login start: %v", err)
	}
	// 2. Server sends LoginPluginRequest (0x04) on velocity:player_info
	reqPkt, err := protocol.ReadPacket(clientConn)
	if err != nil {
		t.Fatalf("read login plugin request: %v", err)
	}
	pktID, off, err := protocol.DecodeVarInt(reqPkt)
	if err != nil || pktID != protocol.LoginPacketIDCustomQuery {
		t.Fatalf("expected LoginPluginRequest (0x04), got id=%d err=%v", pktID, err)
	}
	msgID, _, err := protocol.DecodeVarInt(reqPkt[off:])
	if err != nil {
		t.Fatalf("decode message id: %v", err)
	}

	// 3. Proxy replies with signed VelocityPlayerInfo
	payload := protocol.MarshalVelocityPlayerInfo(protocol.VelocityPlayerInfo{
		Version:    4,
		Address:    "198.51.100.77",
		UUID:       wantUUID,
		Name:       "RealAlex",
		Properties: wantProps,
	}, secret)
	if err := protocol.WritePacket(clientConn, buildVelocityPluginResponse(msgID, true, payload)); err != nil {
		t.Fatalf("write plugin response: %v", err)
	}

	// 4. Server sends SetCompression (0x03) then compressed LoginSuccess (0x02)
	compPkt, err := protocol.ReadPacket(clientConn)
	if err != nil {
		t.Fatalf("read set compression: %v", err)
	}
	compID, _, _ := protocol.DecodeVarInt(compPkt)
	if compID != protocol.LoginPacketIDSetCompression {
		t.Fatalf("expected SetCompression, got %d", compID)
	}
	successPkt, err := protocol.ReadPacketWithCompression(clientConn, compressionThreshold)
	if err != nil {
		t.Fatalf("read login success: %v", err)
	}
	successID, _, _ := protocol.DecodeVarInt(successPkt)
	if successID != protocol.LoginPacketIDSuccess {
		t.Fatalf("expected LoginSuccess, got %d", successID)
	}

	// 5. Client sends LoginAcknowledged (0x03)
	ack := protocol.AppendVarInt(nil, protocol.LoginServerboundPacketIDAcknowledged)
	if err := protocol.WritePacketWithCompression(clientConn, ack, compressionThreshold); err != nil {
		t.Fatalf("write login ack: %v", err)
	}

	if ok := <-done; !ok {
		t.Fatal("expected runLogin to succeed with valid Velocity forwarding")
	}
	if sess.name != "RealAlex" || sess.uuid != wantUUID || sess.forwardedIP != "198.51.100.77" {
		t.Fatalf("forwarded identity mismatch: name=%q uuid=%x ip=%q", sess.name, sess.uuid, sess.forwardedIP)
	}
	if len(sess.profileProperties) != 1 || sess.profileProperties[0] != wantProps[0] {
		t.Fatalf("forwarded properties mismatch: %+v", sess.profileProperties)
	}
}

func TestVelocityModernForwardingRejectsBadSignatureAndBannedIP(t *testing.T) {
	const secret = "real-secret"
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.VelocityForwardingEnabled = true
	cfg.VelocityForwardingSecret = secret

	t.Run("bad_hmac_rejected", func(t *testing.T) {
		srv := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		sess := newSession(srv, serverConn, supportedProtocolVersion)
		sess.protocolVersion = supportedProtocolVersion

		done := make(chan bool, 1)
		go func() { done <- sess.runLogin() }()

		_ = protocol.WritePacket(clientConn, buildLoginStartPacket("Steve", [16]byte{}))
		reqPkt, err := protocol.ReadPacket(clientConn)
		if err != nil {
			t.Fatalf("read request: %v", err)
		}
		_, off, _ := protocol.DecodeVarInt(reqPkt)
		msgID, _, _ := protocol.DecodeVarInt(reqPkt[off:])

		badPayload := protocol.MarshalVelocityPlayerInfo(protocol.VelocityPlayerInfo{
			Version: 1, Address: "203.0.113.5", Name: "Steve",
		}, "wrong-secret")
		_ = protocol.WritePacket(clientConn, buildVelocityPluginResponse(msgID, true, badPayload))

		discPkt, err := protocol.ReadPacket(clientConn)
		if err != nil {
			t.Fatalf("expected disconnect packet: %v", err)
		}
		discID, _, _ := protocol.DecodeVarInt(discPkt)
		if discID != protocol.LoginPacketIDDisconnect {
			t.Fatalf("expected LoginDisconnect (0x00), got %d", discID)
		}
		if ok := <-done; ok {
			t.Fatal("expected runLogin to fail on bad HMAC")
		}
	})

	t.Run("forwarded_ip_ban_enforced", func(t *testing.T) {
		srv := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
		srv.bannedIPs = map[string]string{"198.51.100.99": "proxy ban test"}
		serverConn, clientConn := net.Pipe()
		defer serverConn.Close()
		defer clientConn.Close()

		sess := newSession(srv, serverConn, supportedProtocolVersion)
		sess.protocolVersion = supportedProtocolVersion

		done := make(chan bool, 1)
		go func() { done <- sess.runLogin() }()

		_ = protocol.WritePacket(clientConn, buildLoginStartPacket("BannedUser", [16]byte{}))
		reqPkt, _ := protocol.ReadPacket(clientConn)
		_, off, _ := protocol.DecodeVarInt(reqPkt)
		msgID, _, _ := protocol.DecodeVarInt(reqPkt[off:])

		payload := protocol.MarshalVelocityPlayerInfo(protocol.VelocityPlayerInfo{
			Version: 1, Address: "198.51.100.99", Name: "BannedUser",
		}, secret)
		_ = protocol.WritePacket(clientConn, buildVelocityPluginResponse(msgID, true, payload))

		discPkt, err := protocol.ReadPacket(clientConn)
		if err != nil {
			t.Fatalf("expected disconnect packet for banned forwarded IP: %v", err)
		}
		discID, _, _ := protocol.DecodeVarInt(discPkt)
		if discID != protocol.LoginPacketIDDisconnect {
			t.Fatalf("expected LoginDisconnect (0x00), got %d", discID)
		}
		if ok := <-done; ok {
			t.Fatal("expected runLogin to fail on banned forwarded IP")
		}
	})
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestR18VerifySessionRejectsUsernameMismatch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := "DifferentPlayer"
		if r.URL.Query().Get("username") == "caseuser" {
			name = "CaseUser"
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":   "0123456789abcdef0123456789abcdef",
			"name": name,
		})
	}))
	defer srv.Close()

	s := &Server{
		config:     config.Config{SessionServerURL: srv.URL},
		httpClient: srv.Client(),
	}

	if _, err := s.verifySession("RequestedUser", "deadbeef"); err == nil {
		t.Fatal("expected verifySession to reject mismatched username")
	}

	profile, err := s.verifySession("caseuser", "deadbeef")
	if err != nil {
		t.Fatalf("expected case-insensitive username match to succeed: %v", err)
	}
	if profile.Name != "CaseUser" {
		t.Fatalf("expected canonical name CaseUser, got %q", profile.Name)
	}
}

func TestR18RCONClosesUnauthenticatedUnknownPacket(t *testing.T) {
	s := &Server{
		config: config.Config{
			RCONEnabled:  true,
			RCONPassword: "secret",
		},
	}
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.handleRCONConn(ctx, serverConn)
	}()

	if err := writeRCONPacket(clientConn, rconPacket{ID: 7, Type: 99, Payload: "probe"}); err != nil {
		t.Fatalf("writeRCONPacket: %v", err)
	}
	_ = clientConn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if pkt, err := readRCONPacket(clientConn); err == nil {
		t.Fatalf("expected disconnect on unauthenticated unknown packet, got %+v", pkt)
	}

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("handleRCONConn did not exit after unauthenticated unknown packet")
	}
}

func TestR18SessionOutputSpillByteCap(t *testing.T) {
	out := &sessionOutput{
		session:  &session{name: "tester"},
		messages: make(chan outboundMessage, 1),
	}
	// Fill main queue so subsequent messages enter spill buffer.
	if err := out.enqueueMessage(outboundMessage{frame: []byte{1}}); err != nil {
		t.Fatalf("unexpected error filling main queue: %v", err)
	}

	chunk := make([]byte, 8*1024*1024)
	for i := 0; i < 4; i++ {
		if err := out.enqueueMessage(outboundMessage{frame: chunk}); err != nil {
			t.Fatalf("unexpected error enqueueing chunk %d: %v", i, err)
		}
	}
	if out.spillBytes != 4*len(chunk) {
		t.Fatalf("expected spillBytes=%d, got %d", 4*len(chunk), out.spillBytes)
	}

	// Next chunk exceeds sessionOutputOverflowMaxBytes (32 MiB) and must fail.
	if err := out.enqueueMessage(outboundMessage{frame: []byte{2}}); err == nil {
		t.Fatal("expected enqueueMessage to fail when spillBytes exceeds limit")
	}

	// Reset closed flag to verify appendSpill decrements spillBytes accurately.
	out.closed.Store(false)
	drained := out.appendSpill(nil, 2)
	if len(drained) != 2 {
		t.Fatalf("expected 2 drained messages, got %d", len(drained))
	}
	if out.spillBytes != 2*len(chunk) {
		t.Fatalf("expected spillBytes=%d after drain, got %d", 2*len(chunk), out.spillBytes)
	}
	out.drainAndReleaseRemaining()
	if out.spillBytes != 0 {
		t.Fatalf("expected spillBytes=0 after drainAndReleaseRemaining, got %d", out.spillBytes)
	}
}

func TestR18MSMPOriginSchemeValidation(t *testing.T) {
	reqHTTP := &http.Request{Host: "localhost:25575", Header: http.Header{"Origin": []string{"http://localhost:25575"}}}
	if !isAllowedMSMPOrigin(reqHTTP) {
		t.Fatal("expected matching http origin to be allowed")
	}
	reqHTTPS := &http.Request{Host: "localhost:25575", Header: http.Header{"Origin": []string{"https://localhost:25575"}}}
	if !isAllowedMSMPOrigin(reqHTTPS) {
		t.Fatal("expected matching https origin to be allowed")
	}
	reqJS := &http.Request{Host: "localhost:25575", Header: http.Header{"Origin": []string{"javascript://localhost:25575"}}}
	if isAllowedMSMPOrigin(reqJS) {
		t.Fatal("expected non-http(s) origin scheme to be rejected")
	}
	reqFTP := &http.Request{Host: "localhost:25575", Header: http.Header{"Origin": []string{"ftp://localhost:25575"}}}
	if isAllowedMSMPOrigin(reqFTP) {
		t.Fatal("expected ftp origin scheme to be rejected")
	}
}

func TestR18MSMPWebSocketFrameValidation(t *testing.T) {
	// Unmasked frame rejected when requireMask=true.
	unmasked := []byte{0x81, 0x02, 'h', 'i'}
	if _, _, err := readWSFrameChecked(bufio.NewReader(bytes.NewReader(unmasked)), true); err == nil {
		t.Fatal("expected unmasked client frame to be rejected")
	}
	// Unmasked frame still accepted for server-to-client reads via readWSFrame.
	op, payload, err := readWSFrame(bufio.NewReader(bytes.NewReader(unmasked)))
	if err != nil || op != 0x1 || string(payload) != "hi" {
		t.Fatalf("unexpected readWSFrame result: op=%d payload=%q err=%v", op, payload, err)
	}
	// Non-zero RSV bits rejected.
	rsv := []byte{0x91, 0x80, 0, 0, 0, 0}
	if _, _, err := readWSFrameChecked(bufio.NewReader(bytes.NewReader(rsv)), true); err == nil {
		t.Fatal("expected frame with RSV bits set to be rejected")
	}
	// Fragmented control frame (ping with FIN=0) rejected.
	fragPing := []byte{0x09, 0x80, 0, 0, 0, 0}
	if _, _, err := readWSFrameChecked(bufio.NewReader(bytes.NewReader(fragPing)), true); err == nil {
		t.Fatal("expected fragmented control frame to be rejected")
	}
	// Valid masked client frame accepted.
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	masked := []byte{0x81, 0x82, mask[0], mask[1], mask[2], mask[3], 'h' ^ mask[0], 'i' ^ mask[1]}
	op, payload, err = readWSFrameChecked(bufio.NewReader(bytes.NewReader(masked)), true)
	if err != nil || op != 0x1 || string(payload) != "hi" {
		t.Fatalf("expected valid masked frame to succeed, got op=%d payload=%q err=%v", op, payload, err)
	}
}

func TestR18MSMPSystemMessageMaxBytes(t *testing.T) {
	s := &Server{}
	tooLong := strings.Repeat("a", msmpMaxSystemMessageBytes+1)
	params, err := json.Marshal(map[string]any{"message": tooLong})
	if err != nil {
		t.Fatalf("marshal params: %v", err)
	}
	if _, rpcErr := s.msmpSystemMessage(params); rpcErr == nil || rpcErr.Code != msmpErrInvalidParams {
		t.Fatalf("expected invalid params error for oversized system message, got %+v", rpcErr)
	}
}

func TestR18DeadPlayerBlockedFromF40Actions(t *testing.T) {
	s := &Server{}
	sess := &session{
		server:   s,
		windowID: 5,
	}
	sess.dead.Store(true)
	sess.gameMode.Store(uint32(config.GameModeCreative))
	sess.pose.Store(&playerPose{})

	// These handlers must return early without touching nil world/server state when dead.
	sess.handleSetSlotState(0, 5, false)
	sess.handlePickItemFromBlock(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromBlock))
	sess.handlePickItemFromEntity(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromEntity))
}

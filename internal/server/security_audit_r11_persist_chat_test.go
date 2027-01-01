package server

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestR11SaveBackupAndAtomicFileGuards(t *testing.T) {
	if _, err := readRegularFileBounded("", 10); err == nil {
		t.Fatal("expected readRegularFileBounded to reject empty path")
	}
	dir := t.TempDir()
	validPath := filepath.Join(dir, "data.json")
	if err := writeAtomicFile(validPath, []byte(`{"ok":true}`), 0o600); err != nil {
		t.Fatalf("writeAtomicFile valid failed: %v", err)
	}
	if _, err := readRegularFileBounded(validPath, -1); err == nil {
		t.Fatal("expected readRegularFileBounded to reject negative maxBytes")
	}
	if err := writeAtomicFileWithBackup("", []byte("{}"), 0o600); err == nil {
		t.Fatal("expected writeAtomicFileWithBackup to reject empty path")
	}
	if _, err := loadJSONWithBackup("", &struct{}{}); err == nil {
		t.Fatal("expected loadJSONWithBackup to reject empty path")
	}
	if _, err := loadJSONWithBackup(validPath, nil); err == nil {
		t.Fatal("expected loadJSONWithBackup to reject nil target")
	}

	for _, badPath := range []string{"", ".", "..", dir + string(os.PathSeparator), "a\x00b"} {
		if err := writeAtomicFile(badPath, []byte("x"), 0o600); err == nil {
			t.Fatalf("expected writeAtomicFile to reject invalid path %q", badPath)
		}
	}
	if err := writeAtomicFile(dir, []byte("x"), 0o600); err == nil {
		t.Fatal("expected writeAtomicFile to reject directory destination")
	}

	if runtime.GOOS != "windows" {
		linkPath := filepath.Join(dir, "link.json")
		if err := os.Symlink(validPath, linkPath); err != nil {
			t.Fatal(err)
		}
		if err := writeAtomicFile(linkPath, []byte("{}"), 0o600); err == nil {
			t.Fatal("expected writeAtomicFile to reject symlink destination")
		}

		// Verify loadJSONWithBackup preserves backup file permission (0o600) on restore.
		secretPath := filepath.Join(dir, "ops.json")
		if err := os.WriteFile(secretPath, []byte("{broken"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(secretPath+saveBackupSuffix, []byte(`{"v":1}`), 0o600); err != nil {
			t.Fatal(err)
		}
		var out map[string]int
		used, err := loadJSONWithBackup(secretPath, &out)
		if err != nil || !used || out["v"] != 1 {
			t.Fatalf("loadJSONWithBackup restore failed: used=%v out=%v err=%v", used, out, err)
		}
		info, err := os.Stat(secretPath)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm&0o077 != 0 {
			t.Fatalf("restored file perm %o too permissive (expected 0600)", perm)
		}
	}
}

func TestR11StrictJSONSizeAndNilGuards(t *testing.T) {
	if err := UnmarshalStrictJSON([]byte(`{}`), nil); err == nil {
		t.Fatal("expected UnmarshalStrictJSON to reject nil dst")
	}
	oversized := make([]byte, maxStrictJSONBytes+2)
	oversized[0] = '"'
	for i := 1; i < len(oversized)-1; i++ {
		oversized[i] = 'a'
	}
	oversized[len(oversized)-1] = '"'
	if err := ValidateStrictJSON(oversized); err == nil {
		t.Fatal("expected ValidateStrictJSON to reject oversized input")
	}
}

func TestR11ChatTitleTeamMsgGuards(t *testing.T) {
	var srv *Server
	srv.executeMeCommand(nil, "hi")
	srv.executeMsgCommand(nil, "Bob", "hi")
	srv.handleTitleCommand(nil, commandSource{}, "")
	srv.handleTeamMsgCommand(nil, "hi")

	instance := &Server{
		commandStateManager: commandStateManager{teams: make(map[string]*scoreboardTeam)},
		players:             make(map[[16]byte]*session),
	}
	team := newScoreboardTeam("red")
	team.display = "Red\r\n"
	team.members["Alice"] = struct{}{}
	instance.teams["red"] = team
	instance.teams["nilteam"] = nil

	var aliceBuf bytes.Buffer
	alice := &session{server: instance, name: "Alice", writer: &aliceBuf}
	// Unjoined player should be ignored without writing.
	instance.executeMeCommand(alice, "wave")
	instance.handleTeamMsgCommand(alice, "hello")
	if aliceBuf.Len() != 0 {
		t.Fatalf("expected unjoined player to receive nothing, got %q", aliceBuf.Bytes())
	}

	alice.joined.Store(true)
	instance.players[[16]byte{1}] = alice

	// Control characters stripped and oversized message rejected.
	instance.handleTeamMsgCommand(alice, "hi\r\n\x00there")
	if !bytes.Contains(aliceBuf.Bytes(), []byte("Red Alice: hithere")) {
		t.Fatalf("expected sanitized teammsg, got %q", aliceBuf.Bytes())
	}
	aliceBuf.Reset()

	instance.executeMeCommand(alice, strings.Repeat("a", maxChatCommandLength+1))
	if !bytes.Contains(aliceBuf.Bytes(), []byte("消息过长")) {
		t.Fatalf("expected /me length error, got %q", aliceBuf.Bytes())
	}
	aliceBuf.Reset()

	instance.handleTitleCommand(alice, commandSource{}, "Alice title \""+strings.Repeat("a", maxTitleTextLength+1)+"\"")
	if !bytes.Contains(aliceBuf.Bytes(), []byte("过长")) {
		t.Fatalf("expected /title length error, got %q", aliceBuf.Bytes())
	}
	aliceBuf.Reset()

	instance.handleTitleCommand(alice, commandSource{}, "Alice title \"bad\ntext\"")
	if !bytes.Contains(aliceBuf.Bytes(), []byte("控制字符")) {
		t.Fatalf("expected /title control char error, got %q", aliceBuf.Bytes())
	}
}

func TestR11VillagerGossipPersistBounds(t *testing.T) {
	// Reject empty/oversized target IDs and enforce distinct target cap.
	records := make([]mobGossipRecord, 0, maxVillagerGossipTargets+50)
	records = append(records,
		mobGossipRecord{Target: "", Type: "trading", Value: 10},
		mobGossipRecord{Target: strings.Repeat("x", maxVillagerGossipTargetID+1), Type: "trading", Value: 10},
	)
	for i := 0; i < maxVillagerGossipTargets+40; i++ {
		records = append(records, mobGossipRecord{
			Target: string(rune('a'+(i%26))) + "-" + strings.Repeat("0", 3) + string(rune(i/26+'A')) + string(rune((i%10)+'0')),
			Type:   "trading",
			Value:  999,
		})
	}
	g := loadVillagerGossips(records)
	if len(g.entries) > maxVillagerGossipTargets {
		t.Fatalf("expected <= %d gossip targets, got %d", maxVillagerGossipTargets, len(g.entries))
	}
	stored := storedVillagerGossips(&g)
	if len(stored) > maxVillagerGossipRecords {
		t.Fatalf("expected <= %d stored gossip records, got %d", maxVillagerGossipRecords, len(stored))
	}
	for _, rec := range stored {
		if rec.Target == "" || len(rec.Target) > maxVillagerGossipTargetID {
			t.Fatalf("invalid stored target %q", rec.Target)
		}
		if typ, ok := gossipTypeByID(rec.Type); !ok || rec.Value > gossipTypes[typ].max {
			t.Fatalf("unclamped or invalid gossip record: %+v", rec)
		}
	}
}

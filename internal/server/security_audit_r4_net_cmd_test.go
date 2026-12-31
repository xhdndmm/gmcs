//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestSecurityR4FlushContainerNilDefNoPanic(t *testing.T) {
	s := &Server{}
	c := &containerState{dim: world.DimensionOverworld, pos: [3]int{0, 64, 0}}
	s.flushContainer(c)
}

func TestSecurityR4MSMPControlFrameAndBatchValidation(t *testing.T) {
	// Oversized WebSocket control frame (ping, length=126) must be rejected per RFC 6455.
	var buf bytes.Buffer
	buf.WriteByte(0x89) // FIN + Ping (opcode 0x09)
	buf.WriteByte(126)  // extended 16-bit length
	var ext [2]byte
	binary.BigEndian.PutUint16(ext[:], 126)
	buf.Write(ext[:])
	buf.Write(make([]byte, 126))
	if _, _, err := readWSFrame(bufio.NewReader(&buf)); err == nil {
		t.Fatalf("expected error for oversized WebSocket control frame")
	}

	// validMSMPOperatorName checks.
	for _, bad := range []string{"", "a:b", "evil\nname", "evil\rname", "ctrl\x00char", strings.Repeat("x", 65)} {
		if validMSMPOperatorName(bad) {
			t.Fatalf("expected invalid operator name for %q", bad)
		}
	}
	if !validMSMPOperatorName("Steve_123") {
		t.Fatalf("expected valid operator name")
	}

	s := &Server{config: config.Config{}}
	// Batch size cap on msmpAddAllowlist, msmpAddBans, msmpAddIPBans, msmpSetOperators, msmpAddOperators.
	manyPlayers := make([]msmpPlayerDTO, maxMSMPBatchEntries+1)
	manyBans := make([]msmpBanDTO, maxMSMPBatchEntries+1)
	manyIPBans := make([]msmpIPBanDTO, maxMSMPBatchEntries+1)
	manyOps := make([]msmpOperatorDTO, maxMSMPBatchEntries+1)
	for i := range manyPlayers {
		name := fmt.Sprintf("p%d", i)
		manyPlayers[i] = msmpPlayerDTO{Name: name}
		manyBans[i] = msmpBanDTO{Player: msmpPlayerDTO{Name: name}}
		manyIPBans[i] = msmpIPBanDTO{IP: "127.0.0.1"}
		manyOps[i] = msmpOperatorDTO{Player: msmpPlayerDTO{Name: name}, PermissionLevel: 4}
	}
	rawPlayers, _ := json.Marshal(manyPlayers)
	rawBans, _ := json.Marshal(manyBans)
	rawIPBans, _ := json.Marshal(manyIPBans)
	rawOps, _ := json.Marshal(manyOps)

	if _, rpcErr := s.msmpAddAllowlist(rawPlayers); rpcErr == nil {
		t.Fatalf("expected batch error from msmpAddAllowlist")
	}
	if _, rpcErr := s.msmpAddBans(rawBans); rpcErr == nil {
		t.Fatalf("expected batch error from msmpAddBans")
	}
	if _, rpcErr := s.msmpAddIPBans(rawIPBans); rpcErr == nil {
		t.Fatalf("expected batch error from msmpAddIPBans")
	}
	if _, rpcErr := s.msmpSetOperators(rawOps); rpcErr == nil {
		t.Fatalf("expected batch error from msmpSetOperators")
	}
	if _, rpcErr := s.msmpAddOperators(rawOps); rpcErr == nil {
		t.Fatalf("expected batch error from msmpAddOperators")
	}

	// Operator name injection rejected.
	badOpRaw, _ := json.Marshal([]msmpOperatorDTO{{Player: msmpPlayerDTO{Name: "alice:4"}, PermissionLevel: 2}})
	if _, rpcErr := s.msmpSetOperators(badOpRaw); rpcErr == nil {
		t.Fatalf("expected invalid operator name error from msmpSetOperators")
	}
	if _, rpcErr := s.msmpAddOperators(badOpRaw); rpcErr == nil {
		t.Fatalf("expected invalid operator name error from msmpAddOperators")
	}
}

func TestSecurityR4MapsHardeningAndIDOverflow(t *testing.T) {
	// Cap banners and frames at maxVanillaMapDecorations.
	many := make([]any, maxVanillaMapDecorations+50)
	for i := range many {
		many[i] = mcnbt.Compound{"Pos": []int32{int32(i), 64, 0}, "Rotation": int32(0), "EntityId": int32(i)}
	}
	if got := len(parseVanillaMapBanners(many)); got != maxVanillaMapDecorations {
		t.Fatalf("banners = %d, want %d", got, maxVanillaMapDecorations)
	}
	if got := len(parseVanillaMapFrames(many)); got != maxVanillaMapDecorations {
		t.Fatalf("frames = %d, want %d", got, maxVanillaMapDecorations)
	}

	// nextMapID must not wrap past math.MaxInt32.
	s := &Server{maps: make(map[int32]*mapState), nextMapID: math.MaxInt32}
	st := s.createMap(world.DimensionOverworld, 0, 0)
	if st == nil || st.ID != math.MaxInt32 {
		t.Fatalf("expected map at MaxInt32, got %+v", st)
	}
	if s.nextMapID != math.MaxInt32 {
		t.Fatalf("nextMapID wrapped to %d", s.nextMapID)
	}

	// loadMapsFromVanillaData must skip symlinks.
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "outside.dat")
	raw, err := mcnbt.Encode(mcnbt.Compound{
		"data": mcnbt.Compound{"scale": int8(0), "xCenter": int32(0), "zCenter": int32(0)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dataDir, "map_1.dat")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	s2 := &Server{config: config.Config{WorldDir: dir}}
	if err := s2.loadMapsFromVanillaData(); err != nil {
		t.Fatal(err)
	}
	if len(s2.maps) != 0 {
		t.Fatalf("expected symlinked map_1.dat to be skipped, loaded %d maps", len(s2.maps))
	}
}

func TestSecurityR4TellrawShadowColorNaNInf(t *testing.T) {
	if _, err := parseShadowColorARGB(math.NaN()); err == nil {
		t.Fatalf("expected error for NaN shadow_color")
	}
	if _, err := parseShadowColorARGB(math.Inf(1)); err == nil {
		t.Fatalf("expected error for +Inf shadow_color")
	}
	if _, err := parseShadowColorARGB([]any{math.NaN(), 0.0, 0.0, 1.0}); err == nil {
		t.Fatalf("expected error for NaN in shadow_color array")
	}
	if _, err := parseShadowColorARGB([]any{0.0, math.Inf(-1), 0.0, 1.0}); err == nil {
		t.Fatalf("expected error for Inf in shadow_color array")
	}
}

func TestSecurityR4ExperienceOverflowClamp(t *testing.T) {
	sess := &session{experience: math.MaxInt32 - 5}
	_, _, total := sess.addExperience(1000)
	if total != math.MaxInt32 {
		t.Fatalf("addExperience overflow: got %d, want %d", total, int32(math.MaxInt32))
	}
	sess.experience = 10
	_, _, total = sess.addExperience(-1000)
	if total != 0 {
		t.Fatalf("addExperience underflow: got %d, want 0", total)
	}
	_, level, total := sess.giveExperienceLevels(math.MaxInt32)
	if level < 0 || total < 0 || int64(level) > maxSafeExperienceLevel {
		t.Fatalf("giveExperienceLevels overflow: level=%d total=%d", level, total)
	}
}

func TestSecurityR4ContainerDeadAndBundleGuards(t *testing.T) {
	s := &Server{}
	p := &session{}
	p.dead.Store(true)
	// Dead player clicks and place-recipe calls must return cleanly without panic.
	s.handleContainerClick(p, protocol.ContainerClick{WindowID: protocol.PlayerInventoryWindowID})
	s.handlePlaceRecipe(p, protocol.PlayerInventoryWindowID, 0, false)

	// clickBundleContainer must reject inserting into a stacked bundle (Count != 1).
	bundle, err := item.FromName("minecraft:bundle", 2)
	if err == nil {
		stone, stoneErr := item.FromName("minecraft:stone", 1)
		if stoneErr == nil {
			working := []item.Stack{bundle}
			cursor, handled := s.clickBundleContainer(p, working, stone, protocol.ContainerClick{
				Mode:        protocol.ClickModePickup,
				MouseButton: 1,
				Slot:        0,
			})
			if handled {
				t.Fatalf("expected stacked bundle insert to be rejected")
			}
			if cursor.Count != 1 {
				t.Fatalf("expected cursor unchanged, got count %d", cursor.Count)
			}
		}
	}
}

func TestSecurityR4AdvancementsAndSelectorBounds(t *testing.T) {
	// Criteria cap in parseAdvancement.
	criteria := make(map[string]any, maxAdvancementCriteria+1)
	for i := 0; i <= maxAdvancementCriteria; i++ {
		criteria[fmt.Sprintf("c%d", i)] = map[string]any{"trigger": "minecraft:impossible"}
	}
	rawAdv, err := json.Marshal(map[string]any{"criteria": criteria})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseAdvancement("test:too_many", rawAdv); err == nil {
		t.Fatalf("expected error for advancement exceeding maxAdvancementCriteria")
	}

	// Non-finite display X/Y rejected.
	nan := float32(math.NaN())
	if _, err := parseAdvancementDisplay(&advancementDisplayJSON{
		Title:       json.RawMessage(`"t"`),
		Description: json.RawMessage(`"d"`),
		Icon:        &advancementIconJSON{Item: "minecraft:stone"},
		X:           &nan,
	}); err == nil {
		t.Fatalf("expected error for NaN display.x")
	}

	// Symlink skipped in readAdvancementNamespace.
	dir := t.TempDir()
	advDir := filepath.Join(dir, "datapacks", "p", "data", "ns", "advancement")
	if err := os.MkdirAll(advDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(dir, "outside.json")
	if err := os.WriteFile(outside, []byte(`{"criteria":{"c":{"trigger":"minecraft:impossible"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(advDir, "link.json")); err == nil {
		loaded, readErr := readAdvancementDatapack(dir)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if len(loaded) != 0 {
			t.Fatalf("expected symlinked advancement to be skipped, got %d", len(loaded))
		}
	}

	// NaN/Inf rejected in parseSelectorFloatRange.
	for _, bad := range []string{"NaN", "Inf", "-Inf", "NaN..10", "0..Inf"} {
		if _, _, err := parseSelectorFloatRange(bad); err == nil {
			t.Fatalf("expected error for parseSelectorFloatRange(%q)", bad)
		}
	}

	// Cap entries in parseSelectorAdvancements.
	var sb strings.Builder
	sb.WriteByte('{')
	for i := 0; i <= maxSelectorAdvancementEntries; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		fmt.Fprintf(&sb, "test:a%d=true", i)
	}
	sb.WriteByte('}')
	if _, err := parseSelectorAdvancements(sb.String()); err == nil {
		t.Fatalf("expected error for advancements selector exceeding maxSelectorAdvancementEntries")
	}
}

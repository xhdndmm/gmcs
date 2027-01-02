//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"gmcs/internal/world"
)

func TestSecurityR3CmdRedstoneFetchProfileValidationAndRedirect(t *testing.T) {
	var targetHits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Steve"}`))
	}))
	defer target.Close()

	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/secret", http.StatusFound)
	}))
	defer redirector.Close()

	instance, player, buffer := newExecuteTestServer(t)
	instance.profileAPIURL = redirector.URL
	instance.httpClient = redirector.Client()

	for _, invalid := range []string{"../admin", "bad-name", "a/b", "bad!name"} {
		buffer.Reset()
		instance.handleCommand(player, "/fetchprofile "+invalid)
		if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "无效的玩家名或 UUID") {
			t.Fatalf("expected invalid username rejection for %q, got %q", invalid, out)
		}
	}

	buffer.Reset()
	instance.handleCommand(player, "/fetchprofile Steve")
	if hits := targetHits.Load(); hits != 0 {
		t.Fatalf("expected redirect not to be followed, got %d hits", hits)
	}
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "302") {
		t.Fatalf("expected redirect status code error, got %q", out)
	}

	if _, err := instance.fetchProfileLookup("file:///etc/passwd", "/x"); err == nil {
		t.Fatalf("expected non-http(s) scheme to be rejected")
	}
}

func TestSecurityR3CmdRedstonePlaceResourceName(t *testing.T) {
	valid := []string{
		"minecraft:village/plains/houses",
		"minecraft:ancient_city",
		"custom:test/room_1",
	}
	for _, name := range valid {
		if !isSafePlaceResourceName(name) {
			t.Fatalf("expected valid resource name %q to be accepted", name)
		}
	}
	invalid := []string{
		"",
		"minecraft:../secret",
		`minecraft:a\b`,
		"minecraft:bad\nname",
		"minecraft:has space",
		"minecraft:" + strings.Repeat("a", placeMaxResourceNameBytes),
	}
	for _, name := range invalid {
		if isSafePlaceResourceName(name) {
			t.Fatalf("expected invalid resource name %q to be rejected", name)
		}
	}
}

func TestSecurityR3CmdRedstoneDataNestedAndCustomLimits(t *testing.T) {
	// Deep nesting guard for mutateSNBTValue and removeSNBTValue.
	deepPath := strings.Repeat("a.", maxCommandDataLookupDepth+2) + "b"
	deepCompound := strings.Repeat("{a:", maxCommandDataLookupDepth+2) + "{b:1}" + strings.Repeat("}", maxCommandDataLookupDepth+2)
	if _, err := mutateSNBTValue(deepCompound, -1, deepPath, "2", "set", 0); err == nil {
		t.Fatalf("expected mutateSNBTValue to reject excessive nesting depth")
	}
	if _, _, err := removeSNBTValue(deepCompound, -1, deepPath); err == nil {
		t.Fatalf("expected removeSNBTValue to reject excessive nesting depth")
	}

	// List element cap in applySNBTLeafAction.
	elems := make([]string, maxCommandDataListElements)
	for i := range elems {
		elems[i] = "1"
	}
	fullList := "[" + strings.Join(elems, ",") + "]"
	if _, err := mutateSNBTValue(fullList, -1, "", "2", "append", 0); err == nil {
		t.Fatalf("expected append past maxCommandDataListElements to fail")
	}

	// Value byte cap in applySNBTLeafAction.
	oversized := `"` + strings.Repeat("x", maxCommandDataValueBytes+1) + `"`
	if _, err := mutateSNBTValue("{}", -1, "", oversized, "set", 0); err == nil {
		t.Fatalf("expected oversized value to fail")
	}

	// Custom entity field key/value/count limits.
	instance, _, _ := newExecuteTestServer(t)
	var id [16]byte
	id[15] = 7
	ent := commandEntity{uuid: id}
	if err := instance.setCustomEntityField(ent, strings.Repeat("k", maxCustomEntityFieldKeyLen+1), "1"); err == nil {
		t.Fatalf("expected oversized custom field key to fail")
	}
	if err := instance.setCustomEntityField(ent, "big", strings.Repeat("v", maxCustomEntityFieldBytes+1)); err == nil {
		t.Fatalf("expected oversized custom field value to fail")
	}
	for i := 0; i < maxCustomEntityFieldsPerEntity; i++ {
		if err := instance.setCustomEntityField(ent, fmt.Sprintf("f%d", i), "1"); err != nil {
			t.Fatalf("unexpected error setting field %d: %v", i, err)
		}
	}
	if err := instance.setCustomEntityField(ent, "overflow", "1"); err == nil {
		t.Fatalf("expected custom field count cap to reject extra field")
	}

	// parseCommandContainerItems cap.
	itemEntries := make([]string, maxCommandContainerSlots+1)
	for i := range itemEntries {
		itemEntries[i] = fmt.Sprintf(`{Slot:%db,id:"minecraft:stone",count:1}`, i%27)
	}
	if _, err := parseCommandContainerItems("[" + strings.Join(itemEntries, ",") + "]"); err == nil {
		t.Fatalf("expected parseCommandContainerItems to reject > maxCommandContainerSlots entries")
	}
}

func TestSecurityR3CmdRedstoneFillBiomeOverflowAndChunkCap(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/fillbiome -2147483648 0 0 2147483647 0 0 minecraft:plains")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "超出上限") {
		t.Fatalf("expected overflow coordinates to be rejected, got %q", out)
	}

	buffer.Reset()
	// 1x5000 blocks: area 5000 is below fillMaxVolume (32768), but spans > 256 chunks.
	instance.handleCommand(player, "/fillbiome 0 0 0 4999 0 0 minecraft:plains")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "区块数超出上限") {
		t.Fatalf("expected chunk count cap to reject wide strip, got %q", out)
	}
}

func TestSecurityR3CmdRedstoneBansPreserveUUIDAndLimits(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	tmpDir := t.TempDir()
	instance.config.WorldDir = tmpDir

	var banUUID [16]byte
	banUUID[0] = 0x11
	banUUID[15] = 0x22
	uuidStr := vanillaPlayerDatUUIDString(banUUID)

	instance.banMu.Lock()
	if instance.bannedUUIDs == nil {
		instance.bannedUUIDs = make(map[[16]byte]string)
	}
	instance.bannedUUIDs[banUUID] = "initial uuid ban"
	instance.banMu.Unlock()

	if err := instance.saveBanList(); err != nil {
		t.Fatalf("saveBanList failed: %v", err)
	}
	data, err := os.ReadFile(instance.bannedPlayersPath())
	if err != nil {
		t.Fatalf("reading ban list failed: %v", err)
	}
	if !strings.Contains(string(data), uuidStr) {
		t.Fatalf("expected saved ban list to preserve UUID %s, got %s", uuidStr, string(data))
	}

	// Reject overly long ban target name.
	buffer.Reset()
	instance.handleCommand(player, "/ban "+strings.Repeat("a", 65)+" reason")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "玩家名过长") {
		t.Fatalf("expected long ban name rejection, got %q", out)
	}

	// Truncate overly long ban reason.
	longReason := strings.Repeat("r", 300)
	instance.handleCommand(player, "/ban TestBanUser "+longReason)
	instance.banMu.Lock()
	savedReason := instance.bannedPlayers["testbanuser"]
	instance.banMu.Unlock()
	if len(savedReason) != 256 {
		t.Fatalf("expected ban reason to be truncated to 256 bytes, got %d", len(savedReason))
	}

	// Pardon by UUID removes from bannedUUIDs.
	instance.handleCommand(player, "/pardon "+uuidStr)
	instance.banMu.Lock()
	_, stillBanned := instance.bannedUUIDs[banUUID]
	instance.banMu.Unlock()
	if stillBanned {
		t.Fatalf("expected /pardon %s to remove UUID ban", uuidStr)
	}
}

func TestSecurityR3CmdRedstoneCommandLengthAndEntryLimits(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)

	// Whitelist length limit.
	instance.handleCommand(player, "/whitelist add "+strings.Repeat("w", 65))
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "过长") {
		t.Fatalf("expected whitelist length rejection, got %q", out)
	}

	// Team display/prefix/suffix limits.
	instance.handleCommand(player, "/team add sec_team")
	buffer.Reset()
	instance.handleCommand(player, "/team modify sec_team prefix "+strings.Repeat("p", maxTeamAffixLength+1))
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "过长") {
		t.Fatalf("expected team prefix length rejection, got %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, "/team modify sec_team suffix "+strings.Repeat("s", maxTeamAffixLength+1))
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "过长") {
		t.Fatalf("expected team suffix length rejection, got %q", out)
	}

	// Scoreboard objective display name limit.
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard objectives add sec_obj dummy "+strings.Repeat("d", maxScoreboardDisplayLen+1))
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "过长") {
		t.Fatalf("expected scoreboard display name rejection, got %q", out)
	}

	// Scoreboard operation entry cap.
	instance.handleCommand(player, "/scoreboard objectives add sec_dst dummy")
	instance.handleCommand(player, "/scoreboard objectives add sec_src dummy")
	instance.scoreboardMu.Lock()
	if instance.scores == nil {
		instance.scores = make(map[string]map[string]int32)
	}
	instance.scores["sec_dst"] = make(map[string]int32, maxScoreboardEntriesPerObjective)
	for i := 0; i < maxScoreboardEntriesPerObjective; i++ {
		instance.scores["sec_dst"][fmt.Sprintf("e%d", i)] = int32(i)
	}
	instance.scores["sec_src"] = map[string]int32{"src_holder": 42}
	instance.scoreboardMu.Unlock()
	instance.applyScoreboardOperation(player, commandSource{dim: world.DimensionOverworld}, "new_target", "sec_dst", "=", "src_holder", "sec_src")
	instance.scoreboardMu.Lock()
	dstLen := len(instance.scores["sec_dst"])
	instance.scoreboardMu.Unlock()
	if dstLen != maxScoreboardEntriesPerObjective {
		t.Fatalf("expected scoreboard operation to respect entry cap %d, got %d", maxScoreboardEntriesPerObjective, dstLen)
	}

	// Bossbar title limit.
	buffer.Reset()
	instance.handleCommand(player, `/bossbar add sec:bar "`+strings.Repeat("b", maxBossBarTitleBytes+1)+`"`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "过长") {
		t.Fatalf("expected bossbar title length rejection, got %q", out)
	}

	// Transfer control char rejection.
	buffer.Reset()
	instance.handleTransferCommand(player, "example.com\x00evil 25565")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "控制字符") {
		t.Fatalf("expected transfer control character rejection, got %q", out)
	}
}

func TestSecurityR3CmdRedstoneRedstoneQueueCap(t *testing.T) {
	instance, _, _ := newExecuteTestServer(t)
	instance.redstoneUpdateMu.Lock()
	instance.redstoneUpdateActive = true
	instance.redstoneUpdateQueued = make(map[containerKey]struct{}, maxRedstoneUpdateIterations)
	instance.redstoneUpdateQueue = make([]containerKey, maxRedstoneUpdateIterations)
	for i := 0; i < maxRedstoneUpdateIterations; i++ {
		k := containerKey{dim: world.DimensionOverworld, x: i, y: 64, z: 0}
		instance.redstoneUpdateQueue[i] = k
		instance.redstoneUpdateQueued[k] = struct{}{}
	}
	instance.redstoneUpdateMu.Unlock()

	instance.updateRedstoneAround(world.DimensionOverworld, maxRedstoneUpdateIterations+10, 64, 0)

	instance.redstoneUpdateMu.Lock()
	qLen := len(instance.redstoneUpdateQueue)
	instance.redstoneUpdateMu.Unlock()
	if qLen != maxRedstoneUpdateIterations {
		t.Fatalf("expected redstoneUpdateQueue capped at %d, got %d", maxRedstoneUpdateIterations, qLen)
	}
}

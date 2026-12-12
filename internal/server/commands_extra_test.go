//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// testItemID 返回注册表中的物品 ID（测试辅助）。
func testItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("registry.ItemID(%q): %v", name, err)
	}
	return id
}

// TestNewCommandsOffline 以离线方式验证新增命令的参数校验与状态副作用
// （不依赖世界与网络的命令：/seed、/xp、/give、/clear、/time、/save-all）。
func TestNewCommandsOffline(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Ops = []string{"Tester"}
	cfg.WorldSeed = 987654321
	instance := &Server{config: cfg}
	instance.players = make(map[[16]byte]*session)

	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Tester"}
	instance.players[player.uuid] = player

	run := func(command string) string {
		buffer.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, buffer.Bytes())
	}

	// /seed 输出配置中的世界种子。
	if output := run("/seed"); !strings.Contains(output, "987654321") {
		t.Fatalf("seed output unexpected: %q", output)
	}

	// /xp add：经验值增加并下发经验条包。
	if output := run("/xp add 120"); output == "" {
		t.Fatal("/xp add should send an experience packet")
	}
	if _, _, total := player.experienceStatus(); total != 120 {
		t.Fatalf("experience total = %d, want 120", total)
	}
	if output := run("/xp add abc"); !strings.Contains(output, "数量无效") {
		t.Fatalf("invalid xp amount: %q", output)
	}

	// /give：把物品放入物品栏并同步槽位。
	if output := run("/give stone 5"); output == "" {
		t.Fatal("/give should send an inventory packet")
	}
	stoneID := testItemID(t, "minecraft:stone")
	hasStone := false
	for slot := 0; slot < 36; slot++ {
		stack := player.inventory.Get(slot)
		if stack.ItemID == stoneID && stack.Count == 5 {
			hasStone = true
		}
	}
	if !hasStone {
		t.Fatal("stone×5 not found in inventory after /give")
	}
	if output := run("/give stone 0"); !strings.Contains(output, "数量无效") {
		t.Fatalf("zero count should be rejected: %q", output)
	}
	if output := run("/give not_an_item"); !strings.Contains(output, "未知物品") {
		t.Fatalf("unknown item should be rejected: %q", output)
	}
	// 原版顺序 /give <物品> <目标>（此处目标在离线测试中未注册，只校验
	// 物品解析成功后进入了目标解析分支）。
	if output := run("/give Tester minecraft:diamond 2"); !strings.Contains(output, "不在线") {
		t.Fatalf("unknown target should be rejected: %q", output)
	}

	// /clear：清空物品栏。
	if output := run("/clear"); !strings.Contains(output, "物品栏已清空") {
		t.Fatalf("clear output unexpected: %q", output)
	}
	for slot := 0; slot < 36; slot++ {
		if !player.inventory.Get(slot).IsEmpty() {
			t.Fatalf("slot %d not empty after /clear", slot)
		}
	}

	// /time set night 与 /time add：世界时间状态与查询输出。
	run("/time set night")
	if dayTime := instance.worldAge.Load() % worldDayLength; dayTime != 13000 {
		t.Fatalf("dayTime after /time set night = %d, want 13000", dayTime)
	}
	run("/time add 500")
	if dayTime := instance.worldAge.Load() % worldDayLength; dayTime != 13500 {
		t.Fatalf("dayTime after /time add 500 = %d, want 13500", dayTime)
	}
	if output := run("/time query"); !strings.Contains(output, "13500") {
		t.Fatalf("time query output unexpected: %q", output)
	}
	if output := run("/time set notanumber"); !strings.Contains(output, "时间值无效") {
		t.Fatalf("invalid time value should be rejected: %q", output)
	}

	// /save-all 在没有已加载世界时也成功。
	if output := run("/save-all"); !strings.Contains(output, "已保存全部世界") {
		t.Fatalf("save-all output unexpected: %q", output)
	}

	// /kill 对离线会话（无世界）输出用法外的安全行为：目标是自己且未死亡时执行。
	// 这里只验证命令解析不 panic；完整死亡流程由网络测试覆盖。
	if output := run("/kill Guest"); !strings.Contains(output, "玩家不在线") {
		t.Fatalf("kill unknown player output unexpected: %q", output)
	}
}

// TestNewCommandsNetwork 通过网络验证新增命令的完整行为：
// /tp 坐标、/give、/time set、/xp add、/clear、/kill、/save-all。
func TestNewCommandsNetwork(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Cmdr"}
	instance, conn := joinServer(t, cfg, "Cmdr")
	player := findSession(t, instance, "Cmdr")

	// /tp <x> <y> <z>：传送并下发同步位置包。
	sendChatCommand(t, conn, "/tp 10.5 70 30.5")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	px, py, pz, _, _ := player.playerPosition()
	if px != 10.5 || py != 70 || pz != 30.5 {
		t.Fatalf("position after /tp = (%v,%v,%v), want (10.5,70,30.5)", px, py, pz)
	}
	if got := player.dimensionID(); got != world.DimensionOverworld {
		t.Fatalf("dimension after /tp = %v, want overworld", got)
	}

	// /tp 相对坐标：以上一次位置为基准。
	sendChatCommand(t, conn, "/tp ~2 ~3 ~-1")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	px, py, pz, _, _ = player.playerPosition()
	if px != 12.5 || py != 73 || pz != 29.5 {
		t.Fatalf("relative /tp position = (%v,%v,%v), want (12.5,73,29.5)", px, py, pz)
	}

	// /tp @s ~1 ~ ~：验证目标选择器与相对坐标组合。
	sendChatCommand(t, conn, "/tp @s ~1 ~ ~")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSynchronizePlayerPos)
	px, py, pz, _, _ = player.playerPosition()
	if px != 13.5 || py != 73 || pz != 29.5 {
		t.Fatalf("selector /tp position = (%v,%v,%v), want (13.5,73,29.5)", px, py, pz)
	}

	// /give minecraft:diamond 3。
	runGive := func(item string) {
		sendChatCommand(t, conn, "/give "+item)
		expectPlayPacket(t, conn, protocol.PlayPacketIDSetPlayerInventory)
	}
	runGive("minecraft:diamond 3 @s")
	diamondID := testItemID(t, "minecraft:diamond")
	found := false
	for slot := 0; slot < 36; slot++ {
		stack := player.inventory.Get(slot)
		if stack.ItemID == diamondID && stack.Count == 3 {
			found = true
		}
	}
	if !found {
		t.Fatal("diamond×3 not found in inventory after /give")
	}

	// /time set noon：广播时间包，dayTime 归 6000。
	sendChatCommand(t, conn, "/time set noon")
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateTime)
	if dayTime := instance.worldAge.Load() % worldDayLength; dayTime != 6000 {
		t.Fatalf("dayTime after /time set noon = %d, want 6000", dayTime)
	}

	// /xp add 30：下发经验条包并累计经验。
	sendChatCommand(t, conn, "/xp add 30 @s")
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetExperience)
	if _, _, total := player.experienceStatus(); total < 30 {
		t.Fatalf("experience total = %d, want >= 30", total)
	}

	// /clear：清空物品栏（包括初始的石头）。
	sendChatCommand(t, conn, "/clear @s")
	expectSystemChat(t, conn, "物品栏已清空")
	for slot := 0; slot < 36; slot++ {
		if !player.inventory.Get(slot).IsEmpty() {
			t.Fatalf("slot %d not empty after /clear", slot)
		}
	}

	// /save-all：保存全部已加载世界。
	sendChatCommand(t, conn, "/save-all")
	expectSystemChat(t, conn, "已保存全部世界")

	// /kill：目标（自己）进入死亡状态，生命值归零。
	sendChatCommand(t, conn, "/kill")
	expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	if !player.isDead() {
		t.Fatal("player should be dead after /kill")
	}
	if health, _, _ := player.healthStatus(); health != 0 {
		t.Fatalf("health after /kill = %v, want 0", health)
	}
}

// TestTeleportTargetCommand 验证 /tp <玩家> <x> <y> <z> 传送其他玩家。
func TestTeleportTargetCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, "Admin")
	defer conn.Close()
	addr := conn.RemoteAddr().String()
	targetConn := joinAt(t, cfg, addr, "Target")
	defer targetConn.Close()
	go func() { _, _ = io.Copy(io.Discard, targetConn) }()
	target := findSession(t, instance, "Target")

	sendChatCommand(t, conn, "/tp Target 5 70 5")
	waitFor(t, func() bool {
		x, y, z, _, _ := target.playerPosition()
		return x == 5 && y == 70 && z == 5
	}, "目标玩家未被传送到坐标")

	sendChatCommand(t, conn, "/tp Target Admin")
	ax, ay, az, _, _ := findSession(t, instance, "Admin").playerPosition()
	waitFor(t, func() bool {
		x, y, z, _, _ := target.playerPosition()
		return x == ax && y == ay && z == az
	}, "目标玩家未被传送到另一玩家")
}

// TestSaveAllPersistsPlayerData 验证 /save-all 不只保存区块，也会保存
// players.json（原版 save-all 会保存所有已加载数据）。
func TestSaveAllPersistsPlayerData(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Saver"}
	instance, conn := joinServer(t, cfg, "Saver")
	defer conn.Close()
	player := findSession(t, instance, "Saver")
	player.setPlayerPosition(12.5, 71, -4.5, 90, 10)
	instance.handleCommand(player, "/save-all")
	record := readSavedPlayer(t, cfg.WorldDir, player.uuid)
	if record.X != 12.5 || record.Y != 71 || record.Z != -4.5 {
		t.Fatalf("saved position = (%v,%v,%v), want (12.5,71,-4.5)", record.X, record.Y, record.Z)
	}
}

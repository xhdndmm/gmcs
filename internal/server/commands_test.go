//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"compress/zlib"
	"io"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// sessionOutputText 解码会话写到 buffer 的全部数据包为文本。
// 超过压缩阈值的包为 zlib 压缩（[数据长度][zlib 流]），其余为明文。
func sessionOutputText(t *testing.T, data []byte) string {
	t.Helper()
	var text strings.Builder
	for len(data) > 0 {
		frameLen, n, err := protocol.DecodeVarInt(data)
		if err != nil || frameLen < 0 || int(frameLen) > len(data)-n {
			t.Fatalf("bad frame: len=%d err=%v", frameLen, err)
		}
		body := data[n : n+int(frameLen)]
		data = data[n+int(frameLen):]
		// 帧负载：未压缩为 varint(0) + 原包；压缩为 varint(原长度) + zlib 流。
		declared, n2, err := protocol.DecodeVarInt(body)
		if err != nil {
			t.Fatalf("bad data length: %v", err)
		}
		if declared == 0 {
			text.Write(body[n2:])
			continue
		}
		reader, err := zlib.NewReader(bytes.NewReader(body[n2:]))
		if err != nil {
			t.Fatalf("zlib reader: %v", err)
		}
		raw, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatalf("zlib read: %v", err)
		}
		text.Write(raw)
	}
	return text.String()
}

// TestHandleCommand 以离线方式覆盖命令分派（不经过网络）。
func TestHandleCommand(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Tester"}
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

	if output := run("/help"); !strings.Contains(output, "可用命令") || !strings.Contains(output, "/spawn") {
		t.Fatalf("help output unexpected: %q", output)
	}
	if output := run("/list"); !strings.Contains(output, "Tester") {
		t.Fatalf("list output unexpected: %q", output)
	}
	// 命令名大小写不敏感。
	if output := run("/LIST"); !strings.Contains(output, "Tester") {
		t.Fatalf("uppercase list output unexpected: %q", output)
	}
	if output := run("/say hello world"); !strings.Contains(output, "[Server] hello world") {
		t.Fatalf("say output unexpected: %q", output)
	}
	if output := run(`/say "hello world"`); !strings.Contains(output, "[Server] hello world") || strings.Contains(output, `\"hello`) {
		t.Fatalf("quoted say output unexpected: %q", output)
	}
	if output := run("/say"); !strings.Contains(output, "用法") {
		t.Fatalf("say without argument should show usage: %q", output)
	}
	if output := run("/doesnotexist"); !strings.Contains(output, "未知命令") {
		t.Fatalf("unknown command output unexpected: %q", output)
	}
	if output := run("/spawn"); output == "" {
		t.Fatal("spawn should send a teleport packet")
	}
	if player.teleportID.Load() != 1 {
		t.Fatalf("teleportID = %d, want 1", player.teleportID.Load())
	}
	if output := run("/"); output != "" {
		t.Fatalf("bare slash should be ignored, got %q", output)
	}

	// 非管理员不能使用管理命令。
	guest := &session{server: instance, writer: &buffer, name: "Guest"}
	buffer.Reset()
	instance.handleCommand(guest, "/gamemode creative")
	if !strings.Contains(sessionOutputText(t, buffer.Bytes()), "你没有权限") {
		t.Fatalf("guest /gamemode should be denied: %q", buffer.Bytes())
	}
	buffer.Reset()
	instance.handleCommand(guest, "/say hi")
	if !strings.Contains(sessionOutputText(t, buffer.Bytes()), "你没有权限") {
		t.Fatalf("guest /say should be denied: %q", buffer.Bytes())
	}
}

// TestCommandSuggestions 验证补全候选、替换区间与权限过滤（离线）。
func TestCommandSuggestions(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Op"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	op := &session{name: "Op"}
	guest := &session{name: "Guest"}

	// 管理员补全命令名：替换整段文本，候选带斜杠。
	matches, start, length := instance.commandSuggestions(op, "/ga")
	if len(matches) != 2 || matches[0] != "/gamemode" || matches[1] != "/gamerule" || start != 0 || length != 3 {
		t.Fatalf("op /ga = %v [%d,%d)", matches, start, length)
	}
	// 非管理员看不到 /gamemode。
	if matches, _, _ = instance.commandSuggestions(guest, "/ga"); len(matches) != 0 {
		t.Fatalf("non-op /ga = %v, want no matches", matches)
	}
	// 非管理员可以看到公共命令。
	if matches, _, _ = instance.commandSuggestions(guest, "/h"); len(matches) != 1 || matches[0] != "/help" {
		t.Fatalf("non-op /h = %v", matches)
	}
	// 参数补全：/gamemode 的模式名。
	matches, start, length = instance.commandSuggestions(op, "/gamemode c")
	if len(matches) != 1 || matches[0] != "creative" || start != 10 || length != 1 {
		t.Fatalf("gamemode c = %v [%d,%d)", matches, start, length)
	}
	matches, start, length = instance.commandSuggestions(op, "/gamemode ")
	if len(matches) != 4 || start != 10 || length != 0 {
		t.Fatalf("gamemode all = %v [%d,%d)", matches, start, length)
	}
	// 非管理员没有参数补全；聊天文本按玩家名补全（无在线玩家时为空）。
	if matches, _, _ = instance.commandSuggestions(guest, "/gamemode c"); len(matches) != 0 {
		t.Fatalf("non-op gamemode arg = %v", matches)
	}
	if matches, _, _ = instance.commandSuggestions(op, "hello"); len(matches) != 0 {
		t.Fatalf("chat text = %v, want no matches", matches)
	}
	// 聊天补全：提及玩家名（非命令文本）补全在线玩家。
	instance.players = make(map[[16]byte]*session)
	instance.players[[16]byte{1}] = &session{name: "Alice"}
	if matches, start, length = instance.commandSuggestions(op, "hi Al"); len(matches) != 1 ||
		matches[0] != "Alice" || start != 3 || length != 2 {
		t.Fatalf("chat mention = %v [%d,%d), want [Alice] [3,5)", matches, start, length)
	}
	// 参数补全：/kick 的在线玩家名（需要等级 3）。
	if matches, _, _ = instance.commandSuggestions(op, "/kick Al"); len(matches) != 1 || matches[0] != "Alice" {
		t.Fatalf("kick Al = %v", matches)
	}
	level2 := &session{name: "Level2"}
	cfg.Ops = []string{"Level2:2"}
	instance = &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	instance.players = make(map[[16]byte]*session)
	instance.players[[16]byte{1}] = &session{name: "Alice"}
	if matches, _, _ = instance.commandSuggestions(level2, "/kick Al"); len(matches) != 0 {
		t.Fatalf("level 2 kick arg = %v", matches)
	}
}

// TestNodePermissions 验证细粒度权限节点：
//   - 拥有节点即可使用对应命令（无需管理员等级）；
//   - 前缀通配 gmcs.command.* 覆盖全部命令，* 覆盖一切；
//   - "*" 玩家条目对所有玩家生效；
//   - 无节点且无等级时命令被拒绝，且不出现在命令树中。
func TestNodePermissions(t *testing.T) {
	cfg := config.Default()
	cfg.Permissions = map[string]config.StringList{
		"Alice": {"gmcs.command.gamemode"}, // 仅授予 /gamemode
		"Bob":   {"gmcs.command.*"},        // 全部命令
		"*":     {"gmcs.command.spawn"},    // 所有玩家
	}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	instance.players = make(map[[16]byte]*session)

	names := func(player *session) string {
		list := make([]string, 0, 6)
		for _, command := range instance.serverCommands(player) {
			list = append(list, command.Name)
		}
		return strings.Join(list, ",")
	}
	if got := names(&session{name: "Alice"}); got != "help,list,spawn,me,msg,tell,w,teammsg,tm,gamemode,version" {
		t.Fatalf("Alice commands = %q", got)
	}
	if got := names(&session{name: "Bob"}); got != "help,list,spawn,spawnpoint,setworldspawn,playsound,stopsound,seed,say,tellraw,title,bossbar,particle,me,msg,tell,w,teammsg,tm,gamemode,setblock,fill,clone,summon,effect,enchant,tp,give,item,loot,time,weather,difficulty,worldborder,gamerule,xp,experience,clear,recipe,fetchprofile,kick,kill,damage,ride,tick,random,spreadplayers,forceload,ban-ip,pardon-ip,dimension,execute,function,schedule,advancement,attribute,data,locate,tag,scoreboard,team,whitelist,save-all,reload,stop,save-off,save-on,ban,pardon,banlist,op,deop,version,fillbiome,place,transfer,stopwatch,waypoint,datapack" {
		t.Fatalf("Bob commands = %q", got)
	}
	if got := names(&session{name: "Guest"}); got != "help,list,spawn,me,msg,tell,w,teammsg,tm,version" {
		t.Fatalf("Guest commands = %q", got)
	}
	if got := names(&session{name: "alice"}); got != "help,list,spawn,me,msg,tell,w,teammsg,tm,gamemode,version" {
		t.Fatalf("alice commands = %q", got)
	}

	// 执行路径同样按节点放行。
	var buffer bytes.Buffer
	alice := &session{server: instance, writer: &buffer, name: "Alice"}
	instance.players[alice.uuid] = alice
	instance.handleCommand(alice, "/gamemode creative")
	if output := sessionOutputText(t, buffer.Bytes()); strings.Contains(output, "没有权限") {
		t.Fatalf("Alice should be allowed via node: %q", output)
	}
	if alice.gameModeID() != uint8(config.GameModeCreative) {
		t.Fatalf("Alice game mode = %d, want creative", alice.gameModeID())
	}
	buffer.Reset()
	instance.handleCommand(alice, "/say hi")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "没有权限") {
		t.Fatalf("Alice should be denied for /say: %q", output)
	}
}

// TestOpLevels 验证 ops 名单的权限等级解析与命令树过滤（离线）。
func TestOpLevels(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Alice", "Bob:2", "Carol:3", "Dave:9", "Eve:0", "  Frank : 1 "}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}

	cases := []struct {
		name string
		want int
	}{
		{"Alice", 4}, // 无等级后缀：与原版 /op 一致（4）。
		{"alice", 4}, // 大小写不敏感。
		{"Bob", 2},
		{"Carol", 3},
		{"Dave", 4},  // 超出 4：截断为 4。
		{"Eve", 1},   // 低于 1：截断为 1。
		{"Frank", 1}, // 允许空白。
		{"Guest", 0},
	}
	for _, c := range cases {
		if got := instance.opLevel(c.name); got != c.want {
			t.Fatalf("opLevel(%q) = %d, want %d", c.name, got, c.want)
		}
	}

	commandNames := func(name string) []string {
		player := &session{name: name}
		names := make([]string, 0, 6)
		for _, command := range instance.serverCommands(player) {
			names = append(names, command.Name)
		}
		return names
	}
	join := strings.Join
	if got := join(commandNames("Guest"), ","); got != "help,list,spawn,me,msg,tell,w,teammsg,tm,version" {
		t.Fatalf("level 0 commands = %q", got)
	}
	if got := join(commandNames("Frank"), ","); got != "help,list,spawn,me,msg,tell,w,teammsg,tm,version" {
		t.Fatalf("level 1 commands = %q", got)
	}
	if got := join(commandNames("Bob"), ","); got != "help,list,spawn,spawnpoint,setworldspawn,playsound,stopsound,seed,say,tellraw,title,bossbar,particle,me,msg,tell,w,teammsg,tm,gamemode,setblock,fill,clone,summon,effect,enchant,tp,give,item,loot,time,weather,difficulty,worldborder,gamerule,xp,experience,clear,recipe,fetchprofile,damage,ride,random,spreadplayers,forceload,execute,function,schedule,advancement,attribute,data,locate,tag,scoreboard,team,reload,version,fillbiome,place,stopwatch,waypoint,datapack" {
		t.Fatalf("level 2 commands = %q", got)
	}
	if got := join(commandNames("Carol"), ","); got != "help,list,spawn,spawnpoint,setworldspawn,playsound,stopsound,seed,say,tellraw,title,bossbar,particle,me,msg,tell,w,teammsg,tm,gamemode,setblock,fill,clone,summon,effect,enchant,tp,give,item,loot,time,weather,difficulty,worldborder,gamerule,xp,experience,clear,recipe,fetchprofile,kick,kill,damage,ride,tick,random,spreadplayers,forceload,ban-ip,pardon-ip,dimension,execute,function,schedule,advancement,attribute,data,locate,tag,scoreboard,team,whitelist,save-all,reload,ban,pardon,banlist,op,deop,version,fillbiome,place,transfer,stopwatch,waypoint,datapack" {
		t.Fatalf("level 3 commands = %q", got)
	}
}

// TestKickPlayer 验证 /kick：权限校验、断开提示与其他玩家收到的广播（经网络）。
func TestKickPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Admin"}
	instance, adminConn := joinServer(t, cfg, "Admin")
	addr := adminConn.RemoteAddr().String()
	guestConn := joinAt(t, cfg, addr, "Guest")

	// 无权限的玩家不能用 /kick。
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommand)
	packet = appendTestString(packet, "/kick Admin")
	if err := protocol.WritePacketWithCompression(guestConn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectSystemChat(t, guestConn, "需要权限等级 3")
	if instance.findJoinedPlayer("Guest") == nil {
		t.Fatal("Guest 不应被踢出")
	}

	// 管理员踢出 Guest：Guest 收到断开提示，Admin 收到广播。
	packet = protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommand)
	packet = appendTestString(packet, "/kick Guest")
	if err := protocol.WritePacketWithCompression(adminConn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectSystemChat(t, adminConn, "was kicked by Admin")
	expectPlayPacket(t, guestConn, protocol.PlayPacketIDDisconnect)

	// 踢出后 Guest 会话应被注销。
	deadline := time.Now().Add(5 * time.Second)
	for instance.findJoinedPlayer("Guest") != nil {
		if time.Now().After(deadline) {
			t.Fatal("Guest 未被踢出")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestTabCompleteNetwork 验证完整的补全请求/响应流程（经网络）。
func TestTabCompleteNetwork(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	_, conn := joinServer(t, cfg, "Admin")

	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDTabComplete)
	packet = protocol.AppendVarInt(packet, 42)
	packet = appendTestString(packet, "/ga")
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	response := expectPlayPacket(t, conn, protocol.PlayPacketIDTabComplete)
	if !bytes.Contains(response, []byte("/gamemode")) {
		t.Fatalf("response missing /gamemode: %x", response)
	}
	_, offset, err := protocol.DecodeVarInt(response)
	if err != nil {
		t.Fatal(err)
	}
	transactionID, _, err := protocol.DecodeVarInt(response[offset:])
	if err != nil || transactionID != 42 {
		t.Fatalf("transactionId = %d (err=%v), want 42", transactionID, err)
	}
}

// TestParseDurationTicks 验证 /weather 时长的 t/s/d 后缀与裸数字语义。
func TestParseDurationTicks(t *testing.T) {
	cases := []struct {
		text string
		want int32
	}{
		{"30", 600},    // 裸数字 = 秒
		{"30s", 600},   // 秒
		{"600t", 600},  // tick
		{"1d", 480000}, // 天
		{"2D", 960000}, // 大小写不敏感
		{"100000000d", 19680000},
	}
	for _, tc := range cases {
		got, err := parseDurationTicks(tc.text)
		if err != nil {
			t.Fatalf("%q 解析失败：%v", tc.text, err)
		}
		if got != tc.want {
			t.Fatalf("%q = %d, want %d", tc.text, got, tc.want)
		}
	}
	for _, text := range []string{"", "0", "-5s", "1x", "s", "abc"} {
		if _, err := parseDurationTicks(text); err == nil {
			t.Fatalf("%q 应当解析失败", text)
		}
	}
}

// TestParseTimeTicks 验证 /time 参数的单位后缀与负号。
func TestParseTimeTicks(t *testing.T) {
	cases := []struct {
		text string
		want int64
	}{
		{"1200", 1200},
		{"600t", 600},
		{"2s", 40},
		{"1d", 480000},
		{"-1d", -480000},
		{"+20t", 20},
	}
	for _, tc := range cases {
		got, err := parseTimeTicks(tc.text)
		if err != nil || got != tc.want {
			t.Fatalf("%q = %d err=%v, want %d", tc.text, got, err, tc.want)
		}
	}
	for _, text := range []string{"", "-", "1x", "s"} {
		if _, err := parseTimeTicks(text); err == nil {
			t.Fatalf("%q 应当解析失败", text)
		}
	}
}

// TestGamemodeTarget 验证 /gamemode <模式> <玩家> 修改目标玩家模式。
func TestGamemodeTarget(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var adminBuffer, targetBuffer bytes.Buffer
	admin := &session{server: instance, writer: &adminBuffer, name: "Admin"}
	target := &session{server: instance, writer: &targetBuffer, name: "Tester"}
	target.joined.Store(true)
	instance.players[admin.uuid] = admin
	instance.players[target.uuid] = target
	instance.handleCommand(admin, "/gamemode creative Tester")
	if target.gameModeID() != uint8(config.GameModeCreative) {
		t.Fatalf("目标玩家模式 = %d, want creative", target.gameModeID())
	}
	if admin.gameModeID() == uint8(config.GameModeCreative) {
		t.Fatal("执行者自身的模式不应改变")
	}
	instance.handleCommand(admin, "/gamemode survival Nobody")
	if target.gameModeID() != uint8(config.GameModeCreative) {
		t.Fatal("目标不存在时不应改变任何玩家")
	}
}

// TestGiveTarget 验证 /give <物品> <数量> <玩家> 把物品放入目标玩家背包。
func TestGiveTarget(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var adminBuffer, targetBuffer bytes.Buffer
	admin := &session{server: instance, writer: &adminBuffer, name: "Admin"}
	target := &session{server: instance, writer: &targetBuffer, name: "Tester"}
	target.joined.Store(true)
	instance.players[admin.uuid] = admin
	instance.players[target.uuid] = target

	instance.handleCommand(admin, "/give minecraft:stone 2 Tester")
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	total := int32(0)
	for slot := 0; slot < item.InventorySlots; slot++ {
		stack := target.inventory.Get(slot)
		if stack.ItemID == stone {
			total += stack.Count
		}
	}
	if total != 2 {
		t.Fatalf("目标玩家石头数量 = %d, want 2", total)
	}
	if admin.inventory.Get(item.SlotHotbarStart).ItemID == stone {
		t.Fatal("执行者不应获得物品")
	}
}

// TestXPTargetAndSet 验证 /xp add|set|query 的目标玩家参数。
func TestXPTargetAndSet(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var adminBuffer, targetBuffer bytes.Buffer
	admin := &session{server: instance, writer: &adminBuffer, name: "Admin"}
	target := &session{server: instance, writer: &targetBuffer, name: "Tester"}
	target.joined.Store(true)
	instance.players[admin.uuid] = admin
	instance.players[target.uuid] = target

	instance.handleCommand(admin, "/xp add 10 Tester")
	if _, _, total := target.experienceStatus(); total != 10 {
		t.Fatalf("add 后目标总经验 = %d, want 10", total)
	}
	instance.handleCommand(admin, "/xp set 120 Tester")
	if _, level, total := target.experienceStatus(); total != 120 || level != 8 {
		t.Fatalf("set 后目标经验 = level %d total %d, want level 8 total 120", level, total)
	}
	adminBuffer.Reset()
	instance.handleCommand(admin, "/xp query Tester")
	if text := sessionOutputText(t, adminBuffer.Bytes()); !strings.Contains(text, "Tester") || !strings.Contains(text, "120") {
		t.Fatalf("query 输出 = %q", text)
	}
}

// TestTimeQueryVariants 验证 /time query daytime/gametime/day。
func TestTimeQueryVariants(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Tester"}
	instance := &Server{config: cfg}
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Tester"}
	instance.worldAge.Store(3*worldDayLength + 6000)
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"/time query daytime", "6000 tick"},
		{"/time query gametime", "78000 tick"},
		{"/time query day", "世界天数：3"},
	} {
		buffer.Reset()
		instance.handleCommand(player, tc.command)
		if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, tc.want) {
			t.Fatalf("%s 输出 = %q, want contains %q", tc.command, text, tc.want)
		}
	}
}

// TestExperienceAlias 验证 /experience 等同于 /xp。
func TestExperienceAlias(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Admin"}
	instance.handleCommand(player, "/experience add 10")
	if _, _, total := player.experienceStatus(); total != 10 {
		t.Fatalf("/experience add 后经验 = %d, want 10", total)
	}
}

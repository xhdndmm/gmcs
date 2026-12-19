//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestCommandPermissionContract 逐条检查命令表：
//   - 命令名不重复；
//   - canUseCommand 与 /help、命令树过滤一致；
//   - 2/3/4 级命令的拒绝消息包含所需等级与权限节点；
//   - 权限节点持有者即使等级不足也能使用对应命令。
func TestCommandPermissionContract(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Admin"}
	cfg.Permissions = map[string]config.StringList{
		"Alice": {"gmcs.command.gamemode"},
	}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	guest := &session{name: "Guest"}
	admin := &session{name: "Admin"}
	alice := &session{name: "Alice"}

	seen := make(map[string]bool, len(commands))
	for _, command := range commands {
		if command.Name == "" {
			t.Fatal("命令表包含空命令名")
		}
		if seen[command.Name] {
			t.Fatalf("命令表中 %q 重复", command.Name)
		}
		seen[command.Name] = true

		if !instance.canUseCommand(admin, command) {
			t.Fatalf("4 级管理员无法使用命令 %q", command.Name)
		}
		expectedGuest := command.Level == 0
		if got := instance.canUseCommand(guest, command); got != expectedGuest {
			t.Fatalf("Guest 使用 %q = %v, want %v (level=%d node=%q)",
				command.Name, got, expectedGuest, command.Level, command.Node)
		}
		expectedAlice := command.Level == 0 || command.Node == "gmcs.command.gamemode"
		if got := instance.canUseCommand(alice, command); got != expectedAlice {
			t.Fatalf("Alice 使用 %q = %v, want %v", command.Name, got, expectedAlice)
		}

		if !expectedGuest {
			message := permissionDeniedMessage(command)
			if !strings.Contains(message, "没有权限") ||
				!strings.Contains(message, fmt.Sprintf("权限等级 %d", command.Level)) {
				t.Fatalf("%q 拒绝消息 = %q", command.Name, message)
			}
			if command.Node != "" && !strings.Contains(message, command.Node) {
				t.Fatalf("%q 拒绝消息缺少节点 %q：%q", command.Name, command.Node, message)
			}
		}
	}

	// 命令树过滤必须与 canUseCommand 一致（覆盖 Guest/Admin/Alice）。
	for name, player := range map[string]*session{"Guest": guest, "Admin": admin, "Alice": alice} {
		listed := make(map[string]bool)
		for _, def := range instance.serverCommands(player) {
			listed[def.Name] = true
		}
		for _, command := range commands {
			if listed[command.Name] != instance.canUseCommand(player, command) {
				t.Fatalf("%s 命令树中 %q 的存在性 = %v，与 canUseCommand 不一致",
					name, command.Name, listed[command.Name])
			}
		}
	}
}

// TestCommandErrorMessages 验证常见错误输入都返回明确的中文提示，而不是静默
// 成功、panic 或空输出。覆盖 /execute、/data、/scoreboard、/team、
// /gamemode、/difficulty、/worldborder。
func TestCommandErrorMessages(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0x5A}
	player.markJoined()
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	if instance.players == nil {
		instance.players = make(map[[16]byte]*session)
	}
	instance.players[player.uuid] = player
	cases := []struct {
		command string
		want    string
	}{
		{"/execute", "用法：/execute"},
		{"/execute nonsense", "不支持的 execute 子命令"},
		{"/execute align xyzx", "align"},
		{"/execute store result score Builder missing run say hi", "未知记分项"},
		{"/data get entity @s Nope.Deep.Path", "路径不存在"},
		{"/data modify entity @s Health set not-a-number", "生命值无效"},
		{"/data get entity @e[type=zombie]", "没有匹配的目标"},
		{"/scoreboard objectives remove missing", "未知记分项"},
		{"/scoreboard objectives modify missing rendertype weird", "未知记分项"},
		{"/team modify missing color red", "未知队伍"},
		{"/gamemode flying", "未知游戏模式"},
		{"/difficulty impossible", "未知难度"},
		{"/worldborder set not-a-number", "尺寸无效"},
		{"/worldborder center 1 bad", "中心坐标无效"},
	}
	for _, tc := range cases {
		buffer.Reset()
		instance.handleCommand(player, tc.command)
		output := sessionOutputText(t, buffer.Bytes())
		if !strings.Contains(output, tc.want) {
			t.Fatalf("%q 输出 = %q, want contains %q", tc.command, output, tc.want)
		}
	}
}

// TestCommandPermissionDenialNoSideEffect 验证权限不足时命令不会修改世界状态，
// 且返回的拒绝消息与命令表声明的等级/节点一致。
func TestCommandPermissionDenialNoSideEffect(t *testing.T) {
	instance, _, _ := newExecuteTestServer(t)
	cfg := instance.config
	cfg.Ops = nil
	instance.config = cfg
	instance.permissionIndex = buildPermissionIndex(cfg)
	player := &session{name: "Guest"}
	var buffer strings.Builder
	setSessionWriter(player, &buffer)
	player.server = instance

	instance.handleCommand(player, "/setblock 0 100 0 minecraft:diamond_block")
	if got := instance.testWorld().BlockAt(0, 100, 0); got != world.AirBlock {
		t.Fatalf("无权限 /setblock 仍修改了方块：state=%d", got)
	}
	command, _ := commandByName("setblock")
	if output := buffer.String(); !strings.Contains(output, command.Node) {
		t.Fatalf("拒绝消息未包含声明节点 %q：%q", command.Node, output)
	}
}

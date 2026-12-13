//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
)

// F38 命令残差：/time、/weather、/gamemode、/difficulty、/seed 的
// 参数边界、权限过滤与补全候选。

// f38CmdServer 构造不依赖世界与网络的命令测试服务器。
// 世界种子取负数，顺带覆盖 /seed 的有符号输出。
func f38CmdServer(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Ops = []string{"F38Op"}
	cfg.WorldSeed = -1234567890123
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg), players: make(map[[16]byte]*session)}
	instance.difficulty.Store(uint32(config.DifficultyEasy))
	buffer := &bytes.Buffer{}
	player := &session{server: instance, writer: buffer, name: "F38Op"}
	instance.players[player.uuid] = player
	return instance, player, buffer
}

// TestF38CmdTimeOverflowAndCompletionBoundary 验证 /time 的时长乘法在
// 溢出前被拒绝，世界时间不会因 int64 回绕而被倒推；合法时长仍然生效，
// set/query 后跟空格时仍能补全子参数。
func TestF38CmdTimeOverflowAndCompletionBoundary(t *testing.T) {
	instance, player, buffer := f38CmdServer(t)
	instance.worldAge.Store(3*worldDayLength + 6000)
	before := instance.worldAge.Load()

	for _, command := range []string{
		"/time add 9223372036854775807d",
		"/time add 9223372036854775807s",
		"/time add 9223372036854775807t",
		"/time set 9223372036854775807d",
		"/time add --1d",
	} {
		buffer.Reset()
		instance.handleCommand(player, command)
		if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "时间值无效") {
			t.Fatalf("%s 输出 = %q, want 时间值无效", command, text)
		}
		if got := instance.worldAge.Load(); got != before {
			t.Fatalf("%s 后 worldAge = %d, want %d", command, got, before)
		}
	}

	buffer.Reset()
	instance.handleCommand(player, "/time add 2s")
	if got, want := instance.worldAge.Load(), before+40; got != want {
		t.Fatalf("合法 /time add 2s 后 worldAge = %d, want %d", got, want)
	}

	for _, tc := range []struct {
		text string
		want string
	}{
		{"/time set ", "day"},
		{"/time query ", "daytime"},
	} {
		matches, _, _ := instance.commandSuggestions(player, tc.text)
		if !f38CmdContains(matches, tc.want) {
			t.Fatalf("%q 补全 = %v, want %q", tc.text, matches, tc.want)
		}
	}
}

// TestF38CmdWeatherUnknownTypeBeforeDuration 验证未知天气类型优先于时长
// 解析报错，且失败路径不改变天气状态。
func TestF38CmdWeatherUnknownTypeBeforeDuration(t *testing.T) {
	instance, player, buffer := f38CmdServer(t)
	instance.setWeatherParameters(0, 6000, true, false)
	before := instance.weatherSnapshot()

	for _, command := range []string{"/weather snow abc", "/weather snow -1"} {
		buffer.Reset()
		instance.handleCommand(player, command)
		text := sessionOutputText(t, buffer.Bytes())
		if !strings.Contains(text, "未知天气类型：snow") {
			t.Fatalf("%s 输出 = %q, want 未知天气类型", command, text)
		}
		if strings.Contains(text, "时长无效") {
			t.Fatalf("%s 不应先报时长错误：%q", command, text)
		}
	}
	if got := instance.weatherSnapshot(); got != before {
		t.Fatalf("未知天气类型改变天气状态：got %+v, want %+v", got, before)
	}
}

// TestF38CmdGamemodeTargetCompletesPlayersOnly 验证 /gamemode 的目标补全
// 只包含玩家名与玩家选择器（不含 @e），并且 @e 在执行时被拒绝。
func TestF38CmdGamemodeTargetCompletesPlayersOnly(t *testing.T) {
	instance, player, buffer := f38CmdServer(t)
	instance.players[[16]byte{1}] = &session{server: instance, name: "Alice"}

	matches, _, _ := instance.commandSuggestions(player, "/gamemode creative @")
	if strings.Join(matches, ",") != "@a,@p,@r,@s" {
		t.Fatalf("/gamemode creative @ 补全 = %v, want @a,@p,@r,@s", matches)
	}
	matches, _, _ = instance.commandSuggestions(player, "/gamemode creative ")
	if !f38CmdContains(matches, "Alice") || f38CmdContains(matches, "@e") {
		t.Fatalf("/gamemode creative 补全 = %v, want Alice 且不含 @e", matches)
	}

	buffer.Reset()
	instance.handleCommand(player, "/gamemode creative @e")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "只支持玩家目标") {
		t.Fatalf("/gamemode creative @e 输出 = %q", text)
	}
	if got := player.gameModeID(); got != uint8(config.GameModeSurvival) {
		t.Fatalf("/gamemode creative @e 后模式 = %d, want survival", got)
	}
}

// TestF38CmdDifficultyExecutableAndArgumentBoundary 验证 /difficulty 无参数
// 查询在命令树中标记为可执行，且多余参数按用法拒绝而不是当成难度名。
func TestF38CmdDifficultyExecutableAndArgumentBoundary(t *testing.T) {
	instance, player, buffer := f38CmdServer(t)

	found := false
	for _, def := range instance.serverCommands(player) {
		if def.Name != "difficulty" {
			continue
		}
		found = true
		if !def.Executable {
			t.Fatal("/difficulty 无参数查询未标记为 executable")
		}
		if def.ArgName != "difficulty" {
			t.Fatalf("/difficulty ArgName = %q, want difficulty", def.ArgName)
		}
	}
	if !found {
		t.Fatal("命令树缺少 /difficulty")
	}

	buffer.Reset()
	instance.handleCommand(player, "/difficulty hard extra")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "用法：/difficulty") {
		t.Fatalf("/difficulty hard extra 输出 = %q, want 用法", text)
	}
	if got := instance.difficultyID(); got != uint8(config.DifficultyEasy) {
		t.Fatalf("多余参数改变了难度：%d, want easy", got)
	}

	buffer.Reset()
	instance.handleCommand(player, "/difficulty")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "当前难度：easy") {
		t.Fatalf("/difficulty 查询输出 = %q", text)
	}
}

// TestF38CmdSeedRejectsExtraArguments 验证 /seed 拒绝多余参数，
// 游戏内与控制台都不再静默输出种子。
func TestF38CmdSeedRejectsExtraArguments(t *testing.T) {
	instance, player, buffer := f38CmdServer(t)

	for _, command := range []string{"/seed extra", `/seed ""`} {
		buffer.Reset()
		instance.handleCommand(player, command)
		text := sessionOutputText(t, buffer.Bytes())
		if !strings.Contains(text, "用法：/seed") || strings.Contains(text, "-1234567890123") {
			t.Fatalf("%s 输出 = %q, want 用法且不含种子", command, text)
		}
	}

	buffer.Reset()
	instance.handleCommand(player, "/seed")
	if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "-1234567890123") {
		t.Fatalf("/seed 输出 = %q, want 负数种子", text)
	}

	for _, command := range []string{"seed extra", `seed ""`} {
		if output, stop := instance.ExecuteConsoleCommand(command); stop || !strings.Contains(output, "用法：seed") {
			t.Fatalf("控制台 %s = %q stop=%v, want 用法", command, output, stop)
		}
	}
	if output, stop := instance.ExecuteConsoleCommand("seed"); stop || !strings.Contains(output, "-1234567890123") {
		t.Fatalf("控制台 seed = %q stop=%v, want 种子", output, stop)
	}
}

// TestF38CmdPermissionBoundary 锁定五个命令的等级 2 权限过滤：
// 非管理员不能执行，也看不到参数补全候选。
func TestF38CmdPermissionBoundary(t *testing.T) {
	instance, _, buffer := f38CmdServer(t)
	guest := &session{server: instance, writer: buffer, name: "F38Guest"}
	beforeAge := instance.worldAge.Load()

	for _, command := range []string{
		"/time set day",
		"/weather clear",
		"/gamemode creative",
		"/difficulty hard",
		"/seed",
	} {
		buffer.Reset()
		instance.handleCommand(guest, command)
		if text := sessionOutputText(t, buffer.Bytes()); !strings.Contains(text, "你没有权限使用该命令") {
			t.Fatalf("%s 输出 = %q, want 权限拒绝", command, text)
		}
	}
	if got := instance.worldAge.Load(); got != beforeAge {
		t.Fatalf("无权限 /time set 改变了 worldAge：%d, want %d", got, beforeAge)
	}
	if got := instance.difficultyID(); got != uint8(config.DifficultyEasy) {
		t.Fatalf("无权限 /difficulty 改变了难度：%d, want easy", got)
	}

	for _, text := range []string{"/time ", "/weather ", "/gamemode ", "/difficulty ", "/seed "} {
		if matches, _, _ := instance.commandSuggestions(guest, text); len(matches) != 0 {
			t.Fatalf("%q 对无权限玩家补全 = %v, want 空", text, matches)
		}
	}
}

// f38CmdContains 报告候选列表中是否包含指定字符串。
func f38CmdContains(matches []string, want string) bool {
	for _, match := range matches {
		if match == want {
			return true
		}
	}
	return false
}

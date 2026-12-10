//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"
)

// advancementCommandJSON 是 /advancement 测试用的两条件进度（AND）。
const advancementCommandJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"}
  },
  "requirements": ["a", "b"]
}`

// newAdvancementCommandTest 构造带测试进度数据的最小服务器与管理员会话；
// 进度文件位于 minecraft 命名空间，用于验证缺省命名空间补全。
func newAdvancementCommandTest(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	server := newAdvancementTestServer(t)
	server.config.Ops = []string{"Admin"}
	server.players = make(map[[16]byte]*session)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"pack/data/minecraft/advancement/command.json": advancementCommandJSON,
	})
	var buffer bytes.Buffer
	player := &session{server: server, writer: &buffer, name: "Admin"}
	player.uuid = [16]byte{1}
	player.joined.Store(true)
	server.players[player.uuid] = player
	return server, player, &buffer
}

// addAdvancementCommandTarget 注册一个在线目标会话（独立发送缓冲）。
func addAdvancementCommandTarget(t *testing.T, server *Server, name string, id byte) *session {
	t.Helper()
	target := &session{server: server, writer: &bytes.Buffer{}, name: name}
	target.uuid = [16]byte{id}
	target.joined.Store(true)
	server.players[target.uuid] = target
	return target
}

// runAdvancementCommand 执行命令并返回会话收到的全部 System Chat 文本。
func runAdvancementCommand(t *testing.T, server *Server, player *session, buffer *bytes.Buffer, command string) string {
	t.Helper()
	buffer.Reset()
	server.handleCommand(player, command)
	return sessionOutputText(t, buffer.Bytes())
}

// advancementCriteria 返回玩家在某进度上已完成条件的快照。
func advancementCriteria(player *session, advancementID string) map[string]bool {
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	criteria := make(map[string]bool, len(player.advancementProgress[advancementID]))
	for name, done := range player.advancementProgress[advancementID] {
		criteria[name] = done
	}
	return criteria
}

// TestAdvancementCommandGrantAll 验证 /advancement grant 授予全部条件，
// 且进度 ID 缺省补 minecraft: 命名空间。
func TestAdvancementCommandGrantAll(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)
	output := runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin command")
	if !strings.Contains(output, "已授予 Admin 进度 minecraft:command") {
		t.Fatalf("grant 反馈 = %q", output)
	}
	if !server.advancementCompleted(admin, "minecraft:command") {
		t.Fatal("grant 后进度应完成")
	}
	criteria := advancementCriteria(admin, "minecraft:command")
	if len(criteria) != 2 || !criteria["a"] || !criteria["b"] {
		t.Fatalf("grant 后条件 = %v, want a 与 b", criteria)
	}
}

// TestAdvancementCommandGrantOnly 验证 only 只授予一个条件且不误判完成。
func TestAdvancementCommandGrantOnly(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)
	output := runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:command only a")
	if !strings.Contains(output, "条件 a") {
		t.Fatalf("grant only 反馈 = %q", output)
	}
	if server.advancementCompleted(admin, "minecraft:command") {
		t.Fatal("只授予 a 时进度不应完成")
	}
	criteria := advancementCriteria(admin, "minecraft:command")
	if len(criteria) != 1 || !criteria["a"] {
		t.Fatalf("grant only 后条件 = %v, want 只有 a", criteria)
	}

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:command only b")
	if !server.advancementCompleted(admin, "minecraft:command") {
		t.Fatal("a 与 b 都授予后进度应完成")
	}
}

// TestAdvancementCommandRevoke 验证 revoke 清除全部条件、only 只清除一个条件。
func TestAdvancementCommandRevoke(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)
	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:command")

	output := runAdvancementCommand(t, server, admin, buffer,
		"/advancement revoke Admin minecraft:command")
	if !strings.Contains(output, "已撤销 Admin 的进度 minecraft:command") {
		t.Fatalf("revoke 反馈 = %q", output)
	}
	if server.advancementCompleted(admin, "minecraft:command") {
		t.Fatal("revoke 后进度不应完成")
	}
	if criteria := advancementCriteria(admin, "minecraft:command"); len(criteria) != 0 {
		t.Fatalf("revoke 后条件 = %v, want 空", criteria)
	}

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:command")
	output = runAdvancementCommand(t, server, admin, buffer,
		"/advancement revoke Admin minecraft:command only a")
	if !strings.Contains(output, "条件 a") {
		t.Fatalf("revoke only 反馈 = %q", output)
	}
	if server.advancementCompleted(admin, "minecraft:command") {
		t.Fatal("只撤销 a 时进度不应完成")
	}
	criteria := advancementCriteria(admin, "minecraft:command")
	if len(criteria) != 1 || !criteria["b"] {
		t.Fatalf("revoke only 后条件 = %v, want 只有 b", criteria)
	}
}

// TestAdvancementCommandUnknown 验证未知进度/未知条件只报错且不修改进度。
func TestAdvancementCommandUnknown(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)

	output := runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:missing")
	if !strings.Contains(output, "未知进度") {
		t.Fatalf("未知进度反馈 = %q", output)
	}
	if len(advancementCriteria(admin, "minecraft:missing")) != 0 {
		t.Fatal("未知进度不应产生进度记录")
	}

	output = runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Admin minecraft:command only missing")
	if !strings.Contains(output, "未知进度条件") {
		t.Fatalf("未知条件反馈 = %q", output)
	}
	if criteria := advancementCriteria(admin, "minecraft:command"); len(criteria) != 0 {
		t.Fatalf("未知条件不应修改进度，条件 = %v", criteria)
	}

	output = runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant Nobody minecraft:command")
	if !strings.Contains(output, "玩家不在线") {
		t.Fatalf("未知目标反馈 = %q", output)
	}
}

// TestAdvancementCommandTargetSelector 验证 @a 选择器把操作应用到全部在线目标。
func TestAdvancementCommandTargetSelector(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)
	tester := addAdvancementCommandTarget(t, server, "Tester", 2)
	other := addAdvancementCommandTarget(t, server, "Other", 3)

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement grant @a minecraft:command")
	for _, player := range []*session{admin, tester, other} {
		if !server.advancementCompleted(player, "minecraft:command") {
			t.Fatalf("@a grant 后 %s 的进度应完成", player.name)
		}
	}

	runAdvancementCommand(t, server, admin, buffer,
		"/advancement revoke @a minecraft:command only a")
	for _, player := range []*session{admin, tester, other} {
		if server.advancementCompleted(player, "minecraft:command") {
			t.Fatalf("@a revoke only 后 %s 的进度不应完成", player.name)
		}
		criteria := advancementCriteria(player, "minecraft:command")
		if len(criteria) != 1 || !criteria["b"] {
			t.Fatalf("@a revoke only 后 %s 的条件 = %v, want 只有 b", player.name, criteria)
		}
	}
}

// TestAdvancementCommandUsage 验证参数个数、操作名与 only 关键字错误。
func TestAdvancementCommandUsage(t *testing.T) {
	server, admin, buffer := newAdvancementCommandTest(t)
	cases := []struct {
		command string
		want    string
	}{
		{"/advancement", "用法"},
		{"/advancement grant", "用法"},
		{"/advancement grant Admin", "用法"},
		{"/advancement grant Admin minecraft:command only", "用法"},
		{"/advancement grant Admin minecraft:command only a extra", "用法"},
		{"/advancement grant Admin minecraft:command notonly a", "用法"},
		{"/advancement nope Admin minecraft:command", "未知操作"},
	}
	for _, tc := range cases {
		output := runAdvancementCommand(t, server, admin, buffer, tc.command)
		if !strings.Contains(output, tc.want) {
			t.Fatalf("%s 反馈 = %q, want contains %q", tc.command, output, tc.want)
		}
	}
	if criteria := advancementCriteria(admin, "minecraft:command"); len(criteria) != 0 {
		t.Fatalf("用法错误不应修改进度，条件 = %v", criteria)
	}
}

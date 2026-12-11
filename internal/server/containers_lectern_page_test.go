//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 讲台页码同步与翻页测试（对照 LecternMenu：数据槽 0 = 当前页码，
// 按钮 1 = 上一页、2 = 下一页）：
//   - 打开窗口时下发页码 0；
//   - 下一页/上一页更新页码并同步窗口状态与方块实体；
//   - 页码未变化（已在边界、跳转到当前页、重复同步）时不重发页码包；
//   - 无效按钮编号被忽略；越界跳转按 clamp 落在最后一页，绝不下发越界页码；
//   - 非讲台窗口或错误窗口编号的按钮包被忽略。
//
// 客户端视觉未验证：这里只断言服务端下发的数据包与服务端状态。

// lecternPageTestPages 是测试用成书的页数。
const lecternPageTestPages = 3

// lecternPageSetup 是一个已打开 3 页成书的讲台窗口。
type lecternPageSetup struct {
	instance *Server
	conn     net.Conn
	player   *session
	windowID int32
	pos      [3]int
}

// newLecternPageSetup 加入服务器、放置讲台、把 3 页成书放上讲台并打开窗口。
// 返回时已消费 Open Screen 与初始 Set Content 包，页码包尚未读取。
func newLecternPageSetup(t *testing.T, name string) *lecternPageSetup {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, name)
	x, y, z := placeMenuBlock(t, instance, "minecraft:lectern")
	player := activeSession(t, instance, name)
	player.inventory.Set(player.selectedHotbarSlot(), testWrittenBook(t, lecternPageTestPages, 0))

	sendUseItemOn(t, conn, x, y, z, 1)
	waitFor(t, func() bool { return player.getLectern() != nil }, "讲台窗口应打开")
	windowID, menuType := openScreen(t, conn)
	wantMenu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:lectern")
	if !ok || menuType != wantMenu {
		t.Fatalf("讲台菜单类型 = %d, want %d", menuType, wantMenu)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	return &lecternPageSetup{
		instance: instance,
		conn:     conn,
		player:   player,
		windowID: windowID,
		pos:      [3]int{x, y, z},
	}
}

// readPage 读取下一个页码包，校验窗口编号与数据槽编号后返回页码值。
func (s *lecternPageSetup) readPage(t *testing.T) int16 {
	t.Helper()
	packet := decodeWindowPropertyPacket(t, expectPlayPacket(t, s.conn, protocol.PlayPacketIDSetContainerProperty))
	if packet.windowID != s.windowID || packet.index != lecternDataPage {
		t.Fatalf("页码包 = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d)",
			packet.windowID, packet.index, packet.value, s.windowID, lecternDataPage)
	}
	return packet.value
}

// expectNoPagePacket 断言静默窗口内没有页码包（允许其它数据包通过）。
func (s *lecternPageSetup) expectNoPagePacket(t *testing.T, reason string) {
	t.Helper()
	ids := collectPlayPacketIDs(s.conn)
	if got := countPlayPacketID(ids, protocol.PlayPacketIDSetContainerProperty); got != 0 {
		t.Fatalf("%s：仍下发了 %d 个窗口属性包", reason, got)
	}
}

// waitPage 等待窗口页码与方块实体页码都变为 want。
func (s *lecternPageSetup) waitPage(t *testing.T, want int32) {
	t.Helper()
	waitFor(t, func() bool {
		state := s.player.getLectern()
		if state == nil {
			return false
		}
		page, pages := state.pageInfo()
		if page != want || pages != lecternPageTestPages {
			return false
		}
		entity, err := s.instance.testWorld().BlockEntityAt(s.pos[0], s.pos[1], s.pos[2])
		return err == nil && entity.LecternPage == want
	}, "讲台窗口与方块实体的页码未同步到期望值")
}

// TestLecternOpenSendsPageZero 验证打开讲台窗口时下发数据槽 0 的页码 0，
// 且打开流程只下发一次页码。
func TestLecternOpenSendsPageZero(t *testing.T) {
	s := newLecternPageSetup(t, "LecternPageOpen")
	if got := s.readPage(t); got != 0 {
		t.Fatalf("打开时页码 = %d, want 0", got)
	}
	s.waitPage(t, 0)
	s.expectNoPagePacket(t, "打开讲台后不应重复下发页码")
}

// TestLecternNextAndPreviousSyncPage 验证下一页/上一页按钮更新页码并同步到
// 客户端与方块实体。
func TestLecternNextAndPreviousSyncPage(t *testing.T) {
	s := newLecternPageSetup(t, "LecternPageTurn")
	if got := s.readPage(t); got != 0 {
		t.Fatalf("打开时页码 = %d, want 0", got)
	}
	for _, step := range []struct {
		button int32
		want   int16
	}{
		{lecternButtonNext, 1},
		{lecternButtonNext, 2},
		{lecternButtonPrev, 1},
		{lecternButtonPrev, 0},
	} {
		sendContainerButtonClick(t, s.conn, s.windowID, step.button)
		if got := s.readPage(t); got != step.want {
			t.Fatalf("按钮 %d 后页码 = %d, want %d", step.button, got, step.want)
		}
		s.waitPage(t, int32(step.want))
	}
	s.expectNoPagePacket(t, "翻页结束后不应有额外页码")
}

// TestLecternUnchangedPageSendsNoPagePacket 验证页码未变化时不下发页码包：
// 第 0 页再点上一页、跳转到当前页、重复同步内容都不重发；随后的有效翻页
// 仍必须正常下发（证明前面的无效操作没有留下迟到的页码包）。
func TestLecternUnchangedPageSendsNoPagePacket(t *testing.T) {
	s := newLecternPageSetup(t, "LecternPageSame")
	if got := s.readPage(t); got != 0 {
		t.Fatalf("打开时页码 = %d, want 0", got)
	}

	// 第 0 页点“上一页”：clamp 后页码不变。
	sendContainerButtonClick(t, s.conn, s.windowID, lecternButtonPrev)
	s.expectNoPagePacket(t, "第 0 页再点上一页")

	// 跳转到当前页（100 + 0）同样不改变页码。
	sendContainerButtonClick(t, s.conn, s.windowID, lecternPageJumpStart)
	s.expectNoPagePacket(t, "跳转到当前页")

	// 直接重复同步内容：页码未变化时只重发槽位内容，不重发页码。
	s.instance.sendLecternContent(s.player)
	s.expectNoPagePacket(t, "页码未变化时重复同步内容")

	sendContainerButtonClick(t, s.conn, s.windowID, lecternButtonNext)
	if got := s.readPage(t); got != 1 {
		t.Fatalf("下一页后页码 = %d, want 1", got)
	}
	s.waitPage(t, 1)
}

// TestLecternInvalidButtonIgnored 验证无效按钮编号不改变页码、不下发页码包；
// 越界跳转按 clamp 落在最后一页，且已在最后一页时不再下发。
func TestLecternInvalidButtonIgnored(t *testing.T) {
	s := newLecternPageSetup(t, "LecternBad")
	if got := s.readPage(t); got != 0 {
		t.Fatalf("打开时页码 = %d, want 0", got)
	}

	// 0、4..99 与负数都不是翻页按钮。它们与随后的有效“下一页”按顺序处理，
	// 因此若任一无效编号下发了页码包，读到的第一个页码包就不是 1。
	for _, buttonID := range []int32{0, 4, 50, 99, -1} {
		sendContainerButtonClick(t, s.conn, s.windowID, buttonID)
	}
	sendContainerButtonClick(t, s.conn, s.windowID, lecternButtonNext)
	if got := s.readPage(t); got != 1 {
		t.Fatalf("无效按钮之后的有效下一页页码 = %d, want 1", got)
	}
	s.waitPage(t, 1)

	// 越界跳转（100 + 9）：clamp 到最后一页，绝不下发越界页码。
	sendContainerButtonClick(t, s.conn, s.windowID, lecternPageJumpStart+9)
	if got := s.readPage(t); got != lecternPageTestPages-1 {
		t.Fatalf("越界跳转后页码 = %d, want %d", got, lecternPageTestPages-1)
	}
	s.waitPage(t, lecternPageTestPages-1)

	// 已在最后一页时再次越界跳转：页码未变化，不下发。
	sendContainerButtonClick(t, s.conn, s.windowID, lecternPageJumpStart+9)
	s.expectNoPagePacket(t, "越界跳转 clamp 到当前页")
}

// TestLecternPageButtonIgnoredForOtherWindows 验证错误窗口编号与非讲台窗口的
// 按钮包都不会改变讲台页码或下发页码包。
func TestLecternPageButtonIgnoredForOtherWindows(t *testing.T) {
	s := newLecternPageSetup(t, "LecternOther")
	if got := s.readPage(t); got != 0 {
		t.Fatalf("打开时页码 = %d, want 0", got)
	}

	// 错误窗口编号：跳转到页 2 的包必须被忽略；紧随其后的同窗口跳转到页 1
	// 应作为第一个页码包到达。
	sendContainerButtonClick(t, s.conn, s.windowID+7, lecternPageJumpStart+2)
	sendContainerButtonClick(t, s.conn, s.windowID, lecternPageJumpStart+1)
	if got := s.readPage(t); got != 1 {
		t.Fatalf("错误窗口编号之后的页码 = %d, want 1", got)
	}
	s.waitPage(t, 1)

	// 非讲台窗口：打开箱子后讲台窗口状态关闭，按钮包不产生页码包。
	cx, cy, cz := s.pos[0]+2, s.pos[1], s.pos[2]
	placeChest(t, s.instance, cx, cy, cz)
	sendUseItemOn(t, s.conn, cx, cy, cz, 1)
	chestWindow, _ := openScreen(t, s.conn)
	expectPlayPacket(t, s.conn, protocol.PlayPacketIDContainerSetContent)
	if s.player.getLectern() != nil {
		t.Fatal("打开箱子后不应保留讲台窗口状态")
	}
	sendContainerButtonClick(t, s.conn, chestWindow, lecternButtonNext)
	sendContainerButtonClick(t, s.conn, chestWindow, lecternPageJumpStart+3)
	s.expectNoPagePacket(t, "非讲台窗口的页码按钮")

	// 重新打开讲台：服务端会分配新的窗口编号；页码应保持之前的页 1
	// （关闭时写回方块实体）。
	sendUseItemOn(t, s.conn, s.pos[0], s.pos[1], s.pos[2], 1)
	reopenedWindow, _ := openScreen(t, s.conn)
	s.windowID = reopenedWindow
	expectPlayPacket(t, s.conn, protocol.PlayPacketIDContainerSetContent)
	reopened := s.readPage(t)
	if reopened != 1 {
		t.Fatalf("重新打开讲台后页码 = %d, want 1", reopened)
	}
}

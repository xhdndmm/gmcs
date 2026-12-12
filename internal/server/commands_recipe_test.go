//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// expectRecipePacketAndChat 读取数据包直到同时收到指定包与包含 chatSubstring
// 的 System Chat，返回该包的载荷（不含压缩帧）。用于 /recipe：数据包与反馈
// 文本由同一发送队列按顺序到达，但无法保证谁先谁后。
func expectRecipePacketAndChat(t *testing.T, conn net.Conn, want int32, chatSubstring string) []byte {
	t.Helper()
	deadline := time.Now().Add(playPacketTimeout)
	var payload []byte
	seenChat := false
	for payload == nil || !seenChat {
		if time.Now().After(deadline) {
			t.Fatalf("未收到数据包 %#x 或含 %q 的反馈", want, chatSubstring)
		}
		id, data := readCompressedPacket(t, conn)
		if id == 0x2B {
			replyKeepAlive(t, conn, data)
			continue
		}
		if id == want && payload == nil {
			payload = data
			continue
		}
		if id == protocol.PlayPacketIDSystemChat && bytes.Contains(data, []byte(chatSubstring)) {
			seenChat = true
		}
	}
	return payload
}

// parseRecipeBookAddDisplayIDs 解析 Recipe Book Add 的条目显示编号。
func parseRecipeBookAddDisplayIDs(t *testing.T, payload []byte) (int32, []int32) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Recipe Book Add 包 ID：%v", err)
	}
	count, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析 Recipe Book Add 条目数：%v", err)
	}
	offset += size
	ids := make([]int32, 0, count)
	if count == 0 {
		return count, ids
	}
	// 只需要首条显示编号；其余字段（显示内容/分类/原料/标志）不再解析。
	displayID, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析首条显示编号：%v", err)
	}
	return count, append(ids, displayID)
}

// parseRecipeBookRemoveIDs 解析 Recipe Book Remove 的显示编号列表。
func parseRecipeBookRemoveIDs(t *testing.T, payload []byte) []int32 {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Recipe Book Remove 包 ID：%v", err)
	}
	count, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析 Recipe Book Remove 数量：%v", err)
	}
	offset += size
	ids := make([]int32, 0, count)
	for i := int32(0); i < count; i++ {
		displayID, size, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析第 %d 个显示编号：%v", i, err)
		}
		offset += size
		ids = append(ids, displayID)
	}
	return ids
}

// TestRecipeGiveTakeCommand 验证 /recipe give|take 向执行者下发单条
// Recipe Book Add / Recipe Book Remove，反馈文本与配方名规范化
// （无命名空间按 minecraft 解析）。
func TestRecipeGiveTakeCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Chef"}
	instance, conn := joinServer(t, cfg, "Chef")
	processBarrier(t, conn)

	book := instance.recipeBook
	if book == nil {
		t.Fatal("配方书未构建")
	}
	recipeName, displayIDs := book.lookupRecipe("minecraft:oak_planks")
	if len(displayIDs) == 0 {
		t.Fatal("配方表中缺少 minecraft:oak_planks")
	}
	if recipeName != "minecraft:oak_planks" {
		t.Fatalf("规范化配方名 = %q, want minecraft:oak_planks", recipeName)
	}

	sendCommandLine(t, conn, "/recipe give @s minecraft:oak_planks")
	add := expectRecipePacketAndChat(t, conn, protocol.PlayPacketIDRecipeBookAdd, "已为 Chef 解锁配方 minecraft:oak_planks")
	count, addIDs := parseRecipeBookAddDisplayIDs(t, add)
	if count != 1 {
		t.Fatalf("give 下发条目数 = %d, want 1", count)
	}
	if addIDs[0] != displayIDs[0] {
		t.Fatalf("give 显示编号 = %d, want %d", addIDs[0], displayIDs[0])
	}

	// 省略命名空间：按 minecraft 解析，并可取回同一配方。
	sendCommandLine(t, conn, "/recipe take @s oak_planks")
	remove := expectRecipePacketAndChat(t, conn, protocol.PlayPacketIDRecipeBookRemove, "已为 Chef 移除配方 minecraft:oak_planks")
	removeIDs := parseRecipeBookRemoveIDs(t, remove)
	if len(removeIDs) != 1 || removeIDs[0] != displayIDs[0] {
		t.Fatalf("take 显示编号 = %v, want [%d]", removeIDs, displayIDs[0])
	}
}

// TestRecipeGiveSelectorTargets 验证选择器目标：/recipe give @a 向全部在线
// 玩家下发配方，反馈显示各自玩家名。
func TestRecipeGiveSelectorTargets(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2 // joinServerObserved 同样强制 2，第二个连接需一致
	cfg.Ops = []string{"Chef"}
	instance, chefConn := joinServer(t, cfg, "Chef")
	guestConn := joinAt(t, cfg, chefConn.RemoteAddr().String(), "Guest")
	processBarrier(t, chefConn)
	processBarrier(t, guestConn)

	_, displayIDs := instance.recipeBook.lookupRecipe("minecraft:oak_planks")
	if len(displayIDs) == 0 {
		t.Fatal("配方表中缺少 minecraft:oak_planks")
	}

	sendCommandLine(t, chefConn, "/recipe give @a minecraft:oak_planks")
	add := expectRecipePacketAndChat(t, chefConn, protocol.PlayPacketIDRecipeBookAdd, "已为 Chef 解锁配方")
	if count, addIDs := parseRecipeBookAddDisplayIDs(t, add); count != 1 || addIDs[0] != displayIDs[0] {
		t.Fatalf("执行者收到条目数 = %d, 编号 = %v, want 1/%d", count, addIDs, displayIDs[0])
	}
	guestAdd := expectPlayPacket(t, guestConn, protocol.PlayPacketIDRecipeBookAdd)
	if count, addIDs := parseRecipeBookAddDisplayIDs(t, guestAdd); count != 1 || addIDs[0] != displayIDs[0] {
		t.Fatalf("Guest 收到条目数 = %d, 编号 = %v, want 1/%d", count, addIDs, displayIDs[0])
	}
}

// TestRecipeCommandErrors 验证用法、未知操作、未知配方与目标解析错误。
func TestRecipeCommandErrors(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Chef"}
	_, conn := joinServer(t, cfg, "Chef")
	processBarrier(t, conn)

	cases := []struct {
		command string
		want    string
	}{
		{"/recipe", "用法：/recipe give|take <目标> <配方>"},
		{"/recipe give @s", "用法：/recipe give|take <目标> <配方>"},
		{"/recipe dance @s minecraft:oak_planks", "未知操作：dance"},
		{"/recipe give @s minecraft:no_such_recipe", "未知配方：minecraft:no_such_recipe"},
		{"/recipe give Nobody minecraft:oak_planks", "玩家不在线：Nobody"},
		{"/recipe give @e minecraft:oak_planks", "只支持玩家目标"},
	}
	for _, c := range cases {
		sendCommandLine(t, conn, c.command)
		expectSystemChat(t, conn, c.want)
	}
}

// TestRecipeGiveTakePersistsAcrossReconnect 验证 /recipe give|take 的解锁
// 状态写入 players.json，并在重连后恢复：give → 保存 → 重连（状态恢复）
// → take → 保存（记录变为加锁）。
func TestRecipeGiveTakePersistsAcrossReconnect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Chef"}
	instance, conn := joinServer(t, cfg, "Chef")
	processBarrier(t, conn)
	player := findSession(t, instance, "Chef")
	uuid := player.uuid

	_, displayIDs := instance.recipeBook.lookupRecipe("minecraft:oak_planks")
	if len(displayIDs) == 0 {
		t.Fatal("配方表中缺少 minecraft:oak_planks")
	}
	sendCommandLine(t, conn, "/recipe give @s minecraft:oak_planks")
	expectRecipePacketAndChat(t, conn, protocol.PlayPacketIDRecipeBookAdd, "已为 Chef 解锁配方 minecraft:oak_planks")
	if got := player.recipeOverrideSnapshot()["minecraft:oak_planks"]; !got {
		t.Fatal("give 后会话配方覆盖应为解锁")
	}
	instance.savePlayerData(player)
	saved := readSavedPlayer(t, cfg.WorldDir, uuid)
	if len(saved.Recipes) != 1 || saved.Recipes[0].Name != "minecraft:oak_planks" || !saved.Recipes[0].Unlocked {
		t.Fatalf("players.json 配方记录 = %+v, want oak_planks unlocked", saved.Recipes)
	}

	// 断开并以同一 UUID 重连：记录应用回新会话。
	addr := conn.RemoteAddr().String()
	_ = conn.Close()
	reconnected := joinAt(t, cfg, addr, "Chef")
	processBarrier(t, reconnected)
	restored := findSession(t, instance, "Chef")
	if got := restored.recipeOverrideSnapshot()["minecraft:oak_planks"]; !got {
		t.Fatal("重连后未恢复 give 的配方解锁状态")
	}

	sendCommandLine(t, reconnected, "/recipe take @s minecraft:oak_planks")
	expectRecipePacketAndChat(t, reconnected, protocol.PlayPacketIDRecipeBookRemove, "已为 Chef 移除配方 minecraft:oak_planks")
	if got, ok := restored.recipeOverrideSnapshot()["minecraft:oak_planks"]; !ok || got {
		t.Fatal("take 后会话配方覆盖应为加锁")
	}
	instance.savePlayerData(restored)
	saved = readSavedPlayer(t, cfg.WorldDir, uuid)
	if len(saved.Recipes) != 1 || saved.Recipes[0].Name != "minecraft:oak_planks" || saved.Recipes[0].Unlocked {
		t.Fatalf("players.json 配方记录 = %+v, want oak_planks locked", saved.Recipes)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
)

// 进度 rewards.recipes 测试：进度新完成时按注册名下发 Recipe Book Add，
// 多配方逐个解锁，未知配方静默忽略，无配方奖励时保持 no-op。

// advancementRecipeRewardTestServer 构造带配方书的最小服务器。
func advancementRecipeRewardTestServer(t *testing.T) *Server {
	t.Helper()
	server := newAdvancementTestServer(t)
	server.buildRecipeBook()
	if server.recipeBook == nil {
		t.Fatal("配方书未构建")
	}
	return server
}

// advancementRecipeRewardTestSession 构造把写出数据包收集到 buffer 的会话。
// conn 为 nil 时 tryWrite 的写超时设置返回错误但被忽略，写入本身使用 writer。
func advancementRecipeRewardTestSession() (*session, *bytes.Buffer) {
	buffer := &bytes.Buffer{}
	return &session{writer: buffer}, buffer
}

// advancementRecipeBookAddPackets 按帧读取 buffer 中的全部数据包，返回
// Recipe Book Add 的完整包数据（含包 ID）。
func advancementRecipeBookAddPackets(t *testing.T, buffer *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for buffer.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("读取奖励数据包失败: %v", err)
		}
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析奖励数据包 ID 失败: %v", err)
		}
		if packetID == protocol.PlayPacketIDRecipeBookAdd {
			packets = append(packets, packet)
		}
	}
	return packets
}

// expectedAdvancementRecipeBookAdd 构造按注册名解锁配方的期望数据包，
// 内容与 /recipe give 的解锁路径一致。
func expectedAdvancementRecipeBookAdd(t *testing.T, server *Server, recipeName string) []byte {
	t.Helper()
	book := server.recipeBook
	name, displayIDs := book.lookupRecipe(recipeName)
	if name == "" {
		t.Fatalf("测试配方 %s 未注册", recipeName)
	}
	entries := make([]protocol.RecipeBookAddItem, 0, len(displayIDs))
	for _, displayID := range displayIDs {
		entries = append(entries, book.addItems[displayID])
	}
	return protocol.EncodeRecipeBookAdd(entries, false)
}

// TestAdvancementRecipeRewardUnlocksRecipe 验证新完成进度按 rewards.recipes
// 下发对应配方的 Recipe Book Add。
func TestAdvancementRecipeRewardUnlocksRecipe(t *testing.T) {
	server := advancementRecipeRewardTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"recipe/data/test/advancement/recipe_reward.json": `{
  "criteria": {
    "kill": {
      "trigger": "minecraft:player_killed_entity",
      "conditions": {"entity": {"type": "minecraft:zombie"}}
    }
  },
  "rewards": {"recipes": ["minecraft:oak_planks"]}
}`,
	})
	player, buffer := advancementRecipeRewardTestSession()
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if !server.advancementCompleted(player, "test:recipe_reward") {
		t.Fatal("击杀后进度应完成")
	}
	packets := advancementRecipeBookAddPackets(t, buffer)
	want := expectedAdvancementRecipeBookAdd(t, server, "minecraft:oak_planks")
	if len(packets) != 1 {
		t.Fatalf("Recipe Book Add 包数 = %d, want 1", len(packets))
	}
	if !bytes.Equal(packets[0], want) {
		t.Fatalf("配方解锁包内容不匹配\n got: %x\nwant: %x", packets[0], want)
	}
}

// TestAdvancementRecipeRewardUnlocksMultipleRecipes 验证 rewards.recipes 的
// 多个配方各自下发解锁包，顺序与数据包声明一致。
func TestAdvancementRecipeRewardUnlocksMultipleRecipes(t *testing.T) {
	server := advancementRecipeRewardTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"recipe/data/test/advancement/multi_recipe_reward.json": `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"recipes": ["minecraft:oak_planks", "minecraft:stick"]}
}`,
	})
	player, buffer := advancementRecipeRewardTestSession()
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if !server.advancementCompleted(player, "test:multi_recipe_reward") {
		t.Fatal("击杀后进度应完成")
	}
	packets := advancementRecipeBookAddPackets(t, buffer)
	wants := [][]byte{
		expectedAdvancementRecipeBookAdd(t, server, "minecraft:oak_planks"),
		expectedAdvancementRecipeBookAdd(t, server, "minecraft:stick"),
	}
	if len(packets) != len(wants) {
		t.Fatalf("Recipe Book Add 包数 = %d, want %d", len(packets), len(wants))
	}
	for i, want := range wants {
		if !bytes.Equal(packets[i], want) {
			t.Fatalf("第 %d 个配方解锁包内容不匹配\n got: %x\nwant: %x", i, packets[i], want)
		}
	}
}

// TestAdvancementRecipeRewardIgnoresUnknownRecipe 验证未注册的配方名被静默
// 忽略：不影响同一进度中已注册配方的解锁，也不会 panic。
func TestAdvancementRecipeRewardIgnoresUnknownRecipe(t *testing.T) {
	server := advancementRecipeRewardTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"recipe/data/test/advancement/unknown_recipe_reward.json": `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"recipes": ["test:not_a_recipe", "minecraft:oak_planks"]}
}`,
	})
	player, buffer := advancementRecipeRewardTestSession()
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if !server.advancementCompleted(player, "test:unknown_recipe_reward") {
		t.Fatal("击杀后进度应完成")
	}
	packets := advancementRecipeBookAddPackets(t, buffer)
	want := expectedAdvancementRecipeBookAdd(t, server, "minecraft:oak_planks")
	if len(packets) != 1 {
		t.Fatalf("Recipe Book Add 包数 = %d, want 1（未知配方应被忽略）", len(packets))
	}
	if !bytes.Equal(packets[0], want) {
		t.Fatalf("已知配方解锁包内容不匹配\n got: %x\nwant: %x", packets[0], want)
	}
}

// TestAdvancementRecipeRewardWithoutRecipesIsNoop 验证没有 recipes 奖励的
// 进度完成时不下发任何 Recipe Book Add。
func TestAdvancementRecipeRewardWithoutRecipesIsNoop(t *testing.T) {
	server := advancementRecipeRewardTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"recipe/data/test/advancement/no_recipe_reward.json": `{
  "criteria": {
    "kill": {"trigger": "minecraft:player_killed_entity"}
  },
  "rewards": {"experience": 3}
}`,
	})
	player, buffer := advancementRecipeRewardTestSession()
	advancementTriggerKillEntity(server, player, "minecraft:zombie")
	if !server.advancementCompleted(player, "test:no_recipe_reward") {
		t.Fatal("击杀后进度应完成")
	}
	if packets := advancementRecipeBookAddPackets(t, buffer); len(packets) != 0 {
		t.Fatalf("无 recipes 奖励时不应发送 Recipe Book Add，got %d 个", len(packets))
	}
}

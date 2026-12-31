//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDatapackCreateAndListCommand(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "dp")

	if _, ok := commandByName("datapack"); !ok {
		t.Fatal("datapack 命令未注册")
	}

	// 1. 创建新数据包（支持引号名称）。
	res := instance.executeCommandWithResult(player, player, commandSourceForSession(player), `/datapack create my_pack "My Custom Pack"`)
	if !res.success {
		t.Fatalf("datapack create 应成功，got %+v", res)
	}

	packDir := filepath.Join(instance.config.WorldDir, "datapacks", "my_pack")
	metaPath := filepath.Join(packDir, "pack.mcmeta")
	dataDir := filepath.Join(packDir, "data")
	if info, err := os.Stat(dataDir); err != nil || !info.IsDir() {
		t.Fatalf("datapack data 目录未创建：err=%v", err)
	}
	rawMeta, err := os.ReadFile(metaPath)
	if err != nil {
		t.Fatalf("读取 pack.mcmeta 失败：%v", err)
	}
	meta, err := ValidateDataPackMeta(rawMeta)
	if err != nil {
		t.Fatalf("生成的 pack.mcmeta 未通过 1.21.11 校验：%v", err)
	}
	if !meta.IsCompatibleDataPack() || meta.Description != "My Custom Pack" {
		t.Fatalf("pack.mcmeta 元数据不符：%+v", meta)
	}

	// 2. 重复创建同名数据包应失败。
	if dup := instance.executeCommandWithResult(player, player, commandSourceForSession(player), `/datapack create my_pack "Again"`); dup.success {
		t.Fatalf("重复创建同名数据包应失败")
	}

	// 3. 路径穿越 ID 应被拒绝。
	if bad := instance.executeCommandWithResult(player, player, commandSourceForSession(player), `/datapack create ../escape "Bad"`); bad.success {
		t.Fatalf("非法路径穿越 ID 应被拒绝")
	}

	// 4. JSON 文本组件名称支持。
	if resJSON := instance.executeCommandWithResult(player, player, commandSourceForSession(player), `/datapack create json_pack {"text":"JSON Pack"}`); !resJSON.success {
		t.Fatalf("JSON 名称创建数据包应成功")
	}
	rawJSONMeta, err := os.ReadFile(filepath.Join(instance.config.WorldDir, "datapacks", "json_pack", "pack.mcmeta"))
	if err != nil {
		t.Fatalf("读取 json_pack/pack.mcmeta 失败：%v", err)
	}
	metaJSON, err := ValidateDataPackMeta(rawJSONMeta)
	if err != nil || metaJSON.Description != "JSON Pack" {
		t.Fatalf("json_pack 元数据 = %+v, err=%v", metaJSON, err)
	}

	// 5. /datapack list enabled 统计 vanilla + 2 个新建数据包 = 3。
	instance.handleCommand(player, "/execute store result score Builder dp run datapack list enabled")
	if got := instance.scoreboardScore("Builder", "dp"); got != 3 {
		t.Fatalf("datapack list enabled = %d, want 3", got)
	}
}

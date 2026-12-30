//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"archive/zip"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

func TestDatapackCustomRecipesAndEnableDisableLifecycle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	defer srv.closeWorlds()

	// 1. 文件夹数据包：自定义有序配方（2 个泥土横排 -> 4 个钻石，命名空间 mycraft:dirt_to_diamond）
	folderRecipeDir := filepath.Join(cfg.WorldDir, "datapacks", "custom_pack", "data", "mycraft", "recipe")
	if err := os.MkdirAll(folderRecipeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	shapedJSON := `{
  "type": "minecraft:crafting_shaped",
  "pattern": ["DD"],
  "key": {"D": "minecraft:dirt"},
  "result": {"id": "minecraft:diamond", "count": 4}
}`
	if err := os.WriteFile(filepath.Join(folderRecipeDir, "dirt_to_diamond.json"), []byte(shapedJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. .zip 数据包：自定义无序配方（#minecraft:planks + 鹅卵石 -> 2 个金锭）
	zipPath := filepath.Join(cfg.WorldDir, "datapacks", "zip_pack.zip")
	zf, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(zf)
	wEntry, err := zw.Create("data/zipcraft/recipe/plank_cobble_gold.json")
	if err != nil {
		t.Fatal(err)
	}
	shapelessJSON := `{
  "type": "minecraft:crafting_shapeless",
  "ingredients": ["#minecraft:planks", "minecraft:cobblestone"],
  "result": {"id": "minecraft:gold_ingot", "count": 2}
}`
	if _, err := wEntry.Write([]byte(shapelessJSON)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zf.Close(); err != nil {
		t.Fatal(err)
	}

	// 重载数据包并验证两个自定义配方均进入合成匹配与配方书。
	if err := srv.reloadAllDatapacks(); err != nil {
		t.Fatalf("reloadAllDatapacks failed: %v", err)
	}

	dirtID, _ := registry.ItemID("minecraft:dirt")
	diamondID, _ := registry.ItemID("minecraft:diamond")
	oakPlanksID, _ := registry.ItemID("minecraft:oak_planks")
	cobbleID, _ := registry.ItemID("minecraft:cobblestone")
	goldID, _ := registry.ItemID("minecraft:gold_ingot")

	res, ok := srv.matchCustomCrafting([]int32{dirtID, dirtID, 0, 0}, 2, 2)
	if !ok || res.ItemID != diamondID || res.Count != 4 {
		t.Fatalf("shaped custom craft = (%+v, %v), want diamond x4", res, ok)
	}
	res2, ok := srv.matchCustomCrafting([]int32{oakPlanksID, cobbleID, 0, 0}, 2, 2)
	if !ok || res2.ItemID != goldID || res2.Count != 2 {
		t.Fatalf("shapeless zip custom craft = (%+v, %v), want gold_ingot x2", res2, ok)
	}
	if _, ids := srv.recipeBook.lookupRecipe("mycraft:dirt_to_diamond"); len(ids) == 0 {
		t.Fatalf("recipeBook missing mycraft:dirt_to_diamond")
	}
	if _, ids := srv.recipeBook.lookupRecipe("zipcraft:plank_cobble_gold"); len(ids) == 0 {
		t.Fatalf("recipeBook missing zipcraft:plank_cobble_gold")
	}

	// 3. 验证 /datapack disable 不能禁用 vanilla。
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	go func() { _, _ = io.Copy(io.Discard, c2) }()
	op := newSession(srv, c1, supportedProtocolVersion)
	op.name = "Admin"
	if r := srv.handleDatapackCommand(op, "disable vanilla"); r.success {
		t.Fatalf("disabling vanilla should fail")
	}

	// 4. 禁用 file/custom_pack，验证自定义有序配方失效且出现在 available 列表。
	if r := srv.handleDatapackCommand(op, "disable file/custom_pack"); !r.success {
		t.Fatalf("disable file/custom_pack failed")
	}
	if _, ok := srv.matchCustomCrafting([]int32{dirtID, dirtID, 0, 0}, 2, 2); ok {
		t.Fatalf("disabled pack recipe should no longer match")
	}
	if _, ids := srv.recipeBook.lookupRecipe("mycraft:dirt_to_diamond"); len(ids) != 0 {
		t.Fatalf("disabled pack recipe should be removed from recipeBook")
	}
	enabled, available := srv.listDatapacks()
	if len(available) != 1 || available[0] != "file/custom_pack" {
		t.Fatalf("available = %v, want [file/custom_pack]", available)
	}
	if len(enabled) != 2 { // vanilla + file/zip_pack.zip
		t.Fatalf("enabled = %v, want 2 entries", enabled)
	}

	// 5. 持久化校验：重新 loadDatapackState 后 custom_pack 仍处于禁用状态。
	if err := srv.loadDatapackState(); err != nil {
		t.Fatalf("loadDatapackState failed: %v", err)
	}
	if !srv.isDatapackDisabled("custom_pack") {
		t.Fatalf("disabled state should persist across reload")
	}

	// 6. 重新启用 file/custom_pack，验证配方恢复。
	if r := srv.handleDatapackCommand(op, "enable file/custom_pack"); !r.success {
		t.Fatalf("enable file/custom_pack failed")
	}
	if res, ok := srv.matchCustomCrafting([]int32{dirtID, dirtID, 0, 0}, 2, 2); !ok || res.ItemID != diamondID {
		t.Fatalf("re-enabled pack recipe should match again, got (%+v, %v)", res, ok)
	}
	if _, ids := srv.recipeBook.lookupRecipe("mycraft:dirt_to_diamond"); len(ids) == 0 {
		t.Fatalf("re-enabled pack recipe should reappear in recipeBook")
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/registry"
)

func TestZipDatapackLoadsAdvancementsFunctionsAndLootTables(t *testing.T) {
	s := newHopperTestServer(t)
	datapacksDir := filepath.Join(s.config.WorldDir, "datapacks")
	if err := os.MkdirAll(datapacksDir, 0o755); err != nil {
		t.Fatalf("mkdir datapacks: %v", err)
	}
	zipPath := filepath.Join(datapacksDir, "bundle.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zw := zip.NewWriter(f)
	entries := map[string]string{
		"pack.mcmeta": `{"pack":{"pack_format":94,"description":"zip test"}}`,
		"data/zipdemo/advancement/hello.json": `{
			"criteria": {"ping": {"trigger": "minecraft:impossible"}},
			"display": {"title": {"text": "Hello Zip"}, "description": {"text": "From zip"}, "icon": {"id": "minecraft:diamond"}}
		}`,
		"data/zipdemo/function/greet.mcfunction":        "# comment\nsay hello from zip\n",
		"data/zipdemo/tags/function/startup.json":       `{"values": ["zipdemo:greet"]}`,
		"data/zipdemo/loot_table/chests/zip_chest.json": `{"type":"minecraft:chest","pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:emerald"}]}]}`,
	}
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("file close: %v", err)
	}

	// 1. 进度扫描。
	if err := s.loadAdvancementDatapack(s.config.WorldDir); err != nil {
		t.Fatalf("loadAdvancementDatapack: %v", err)
	}
	if _, ok := s.advancementByID("zipdemo:hello"); !ok {
		t.Fatal("zip advancement zipdemo:hello not loaded")
	}

	// 2. 函数与函数标签扫描。
	if err := s.loadFunctionDatapack(s.config.WorldDir); err != nil {
		t.Fatalf("loadFunctionDatapack: %v", err)
	}
	s.functionMu.Lock()
	fnLines := s.functions["zipdemo:greet"]
	tagTargets := s.functionTags["zipdemo:startup"]
	s.functionMu.Unlock()
	if len(fnLines) != 1 || fnLines[0] != "say hello from zip" {
		t.Fatalf("zip function zipdemo:greet = %v, want [say hello from zip]", fnLines)
	}
	if len(tagTargets) != 1 || tagTargets[0] != "say hello from zip" {
		t.Fatalf("zip function tag zipdemo:startup = %v, want [say hello from zip]", tagTargets)
	}

	// 3. 战利品表扫描。
	if err := s.loadLootTableDatapack(s.config.WorldDir); err != nil {
		t.Fatalf("loadLootTableDatapack: %v", err)
	}
	table, ok := s.lootTableByID("zipdemo:chests/zip_chest")
	if !ok {
		t.Fatal("zip loot table zipdemo:chests/zip_chest not loaded")
	}
	stacks := rollLootTable(s, table, lootRollContext{})
	emeraldID, _ := registry.ItemID("minecraft:emerald")
	if len(stacks) != 1 || stacks[0].ItemID != emeraldID {
		t.Fatalf("zip loot roll = %+v, want 1 emerald", stacks)
	}
}

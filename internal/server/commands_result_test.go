//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestExecuteStoreResultUsesRealCommandValues(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "res")

	player.stateMu.Lock()
	player.health = 15.5
	player.stateMu.Unlock()
	instance.handleCommand(player, "/execute store result score Builder res run data get entity @s Health")
	if got := instance.scoreboardScore("Builder", "res"); got != 15 {
		t.Fatalf("data get Health result = %d, want 15", got)
	}
	instance.handleCommand(player, "/execute store result score Builder res run data get entity @s Health 2")
	if got := instance.scoreboardScore("Builder", "res"); got != 31 {
		t.Fatalf("data get Health scale 2 result = %d, want 31", got)
	}

	if id, err := registry.ItemID("minecraft:stone"); err == nil {
		player.inventory.Set(0, item.Stack{ItemID: id, Count: 5})
		instance.handleCommand(player, "/execute store result score Builder res run clear Builder minecraft:stone")
		if got := instance.scoreboardScore("Builder", "res"); got != 5 {
			t.Fatalf("clear result = %d, want 5", got)
		}
	}

	// if entity 结果 = 匹配实体数量。
	instance.addMob(world.DimensionOverworld, mobZombie, 1, 100, 1)
	instance.addMob(world.DimensionOverworld, mobZombie, 2, 100, 2)
	instance.handleCommand(player, "/execute store result score Builder res if entity @e[type=minecraft:zombie]")
	if got := instance.scoreboardScore("Builder", "res"); got != 2 {
		t.Fatalf("if entity result = %d, want 2", got)
	}

	// function 结果 = 已执行命令行数。
	funcDir := filepath.Join(instance.config.WorldDir, "datapacks", "testpack", "data", "test", "function")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(funcDir, "two.mcfunction"),
		[]byte("say one\nsay two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/reload")
	instance.handleCommand(player, "/execute store result score Builder res run function test:two")
	if got := instance.scoreboardScore("Builder", "res"); got != 2 {
		t.Fatalf("function result = %d, want 2", got)
	}
}

func TestExecuteStoreSuccessReflectsCommandFailure(t *testing.T) {
	instance, player, _ := f41CmdJoinedServer(t)
	addExecuteStoreObjective(t, instance, player, "res")
	instance.handleCommand(player, "/execute store success score Builder res run data get entity @s NoSuchPath")
	if got := instance.scoreboardScore("Builder", "res"); got != 0 {
		t.Fatalf("failed data get success = %d, want 0", got)
	}
	instance.handleCommand(player, "/execute store success score Builder res run clear Builder minecraft:stone")
	if got := instance.scoreboardScore("Builder", "res"); got != 0 {
		t.Fatalf("clear with no items success = %d, want 0", got)
	}
}

func TestExecutePredicateExtendedConditions(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	predDir := filepath.Join(instance.config.WorldDir, "datapacks", "testpack", "data", "test", "predicate")
	if err := os.MkdirAll(predDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writePred := func(name, body string) {
		if err := os.WriteFile(filepath.Join(predDir, name+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writePred("value_ok", `{"condition":"minecraft:value_check","value":7,"range":{"min":5,"max":10}}`)
	writePred("value_bad", `{"condition":"minecraft:value_check","value":11,"range":{"min":5,"max":10}}`)
	writePred("time_ok", `{"condition":"minecraft:time_check","value":{"min":1000,"max":2000},"period":24000}`)
	writePred("weather_rain", `{"condition":"minecraft:weather_check","raining":true}`)
	writePred("scores_ok", `{"condition":"minecraft:entity_scores","entity":"this","scores":{"points":{"min":5,"max":10}}}`)
	writePred("nbt_ok", `{"condition":"minecraft:has_nbt","path":"Health","nbt":"15.5f"}`)
	writePred("nbt_missing", `{"condition":"minecraft:has_nbt","path":"NoSuchTag"}`)
	writePred("props_nbt", `{"condition":"minecraft:entity_properties","entity":"this","predicate":{"nbt":"{Health:15.5f}"}}`)

	instance.worldAge.Store(1500)
	addExecuteStoreObjective(t, instance, player, "res")
	addExecuteStoreObjective(t, instance, player, "points")
	instance.handleCommand(player, "/scoreboard players set Builder points 7")
	player.stateMu.Lock()
	player.health = 15.5
	player.stateMu.Unlock()
	instance.setWeatherParameters(0, 1200, true, false)

	cases := []struct {
		pred  string
		match bool
	}{
		{"test:value_ok", true},
		{"test:value_bad", false},
		{"test:time_ok", true},
		{"test:weather_rain", true},
		{"test:scores_ok", true},
		{"test:nbt_ok", true},
		{"test:nbt_missing", false},
		{"test:props_nbt", true},
	}
	for _, tc := range cases {
		buffer.Reset()
		instance.handleCommand(player, "/execute store success score Builder res if predicate "+tc.pred)
		want := int32(0)
		if tc.match {
			want = 1
		}
		if got := instance.scoreboardScore("Builder", "res"); got != want {
			t.Fatalf("predicate %s = %d, want %d (output %q)", tc.pred, got, want, buffer.String())
		}
	}

	// time_check 超出范围。
	instance.worldAge.Store(3000)
	instance.handleCommand(player, "/execute store success score Builder res if predicate test:time_ok")
	if got := instance.scoreboardScore("Builder", "res"); got != 0 {
		t.Fatalf("time_check out of range = %d, want 0", got)
	}
	// weather_check 雨停。
	instance.setWeatherParameters(0, 1200, false, false)
	instance.handleCommand(player, "/execute store success score Builder res if predicate test:weather_rain")
	if got := instance.scoreboardScore("Builder", "res"); got != 0 {
		t.Fatalf("weather_check clear = %d, want 0", got)
	}
	if strings.Contains(buffer.String(), "error") {
		t.Fatalf("unexpected error output: %q", buffer.String())
	}
}

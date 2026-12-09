//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
)

// TestSummonCommand 验证 /summon 生成已支持的生物并支持坐标。
func TestSummonCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Admin"}
	instance.handleCommand(player, "/summon minecraft:zombie 0 70 0")
	instance.entityMu.Lock()
	found := false
	for _, m := range instance.mobs {
		if m.Kind == mobZombie && m.X == 0.5 && m.Y == 70 && m.Z == 0.5 {
			found = true
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("summon 未生成指定坐标的僵尸")
	}
	buffer.Reset()
	instance.handleCommand(player, "/summon minecraft:not_a_mob")
	if text := sessionOutputText(t, buffer.Bytes()); text == "" {
		t.Fatal("未知实体应有错误输出")
	}
}

func TestSummonNBTAppliesToDisplayAndMannequin(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "Admin"}

	instance.handleCommand(player,
		`/summon mannequin 0 70 0 {CustomName:"Test Dummy, One",hidden_layers:0b,main_hand:left,pose:5b,immovable:1b}`)
	instance.entityMu.Lock()
	var mannequin *mob
	for _, candidate := range instance.mobs {
		if candidate.Kind == mobMannequin {
			mannequin = candidate
			break
		}
	}
	instance.entityMu.Unlock()
	if mannequin == nil || mannequin.CustomName != "Test Dummy, One" ||
		mannequin.MannequinHiddenLayers != 0 || mannequin.MannequinMainHand != 0 ||
		mannequin.MannequinPose != 5 || !mannequin.MannequinImmovable {
		t.Fatalf("summoned mannequin = %+v", mannequin)
	}

	instance.handleCommand(player,
		`/summon text_display 1 70 0 {text:'{"text":"Hello"}',line_width:123b,see_through:1b}`)
	instance.entityMu.Lock()
	var display *displayEntity
	for _, candidate := range instance.displays {
		if candidate.Kind == displayText {
			display = candidate
			break
		}
	}
	instance.entityMu.Unlock()
	if display == nil || display.TextJSON != `{"text":"Hello"}` ||
		display.TextLineWidth != 123 || display.TextSeeThrough != 1 {
		t.Fatalf("summoned display = %+v", display)
	}

	instance.handleCommand(player,
		`/execute run summon text_display 2 70 0 {text:'{"text":"Via Execute"}'}`)
	instance.entityMu.Lock()
	foundExecute := false
	for _, candidate := range instance.displays {
		if candidate.TextJSON == `{"text":"Via Execute"}` {
			foundExecute = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !foundExecute {
		t.Fatal("execute run summon did not preserve NBT quoting")
	}
}

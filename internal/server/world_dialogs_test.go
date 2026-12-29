//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
)

func TestDialogsBuiltinsFormControlsAndQuickActions(t *testing.T) {
	worldDir := t.TempDir()
	dialogDir := filepath.Join(worldDir, "datapacks", "ui_pack", "data", "custom", "dialog")
	tagDir := filepath.Join(worldDir, "datapacks", "ui_pack", "data", "minecraft", "tags", "dialog")
	if err := os.MkdirAll(dialogDir, 0o755); err != nil {
		t.Fatalf("mkdir dialogDir: %v", err)
	}
	if err := os.MkdirAll(tagDir, 0o755); err != nil {
		t.Fatalf("mkdir tagDir: %v", err)
	}

	// 自定义 multi_action 对话框，覆盖全部 4 种表单控件：boolean / number_range / single_option / text
	customJSON := `{
		"type": "minecraft:multi_action",
		"title": "Server Preferences",
		"after_action": "close",
		"inputs": [
			{"type": "minecraft:boolean", "key": "pvp", "label": "PvP", "initial": true, "on_true": "enabled", "on_false": "disabled"},
			{"type": "minecraft:number_range", "key": "radius", "label": "Radius", "start": 10, "end": 100, "step": 10, "initial": 50},
			{"type": "minecraft:single_option", "key": "mode", "label": "Mode", "options": [
				{"id": "survival", "initial": true},
				{"id": "adventure"}
			]},
			{"type": "minecraft:text", "key": "nick", "label": "Nickname", "initial": "Steve", "max_length": 12}
		],
		"actions": [
			{"label": "Apply", "action": {"type": "minecraft:dynamic/run_command", "template": "/say $(nick) $(mode) $(radius) $(pvp)"}}
		]
	}`
	if err := os.WriteFile(filepath.Join(dialogDir, "prefs.json"), []byte(customJSON), 0o644); err != nil {
		t.Fatalf("write prefs.json: %v", err)
	}
	quickTag := `{"replace": false, "values": ["custom:prefs", "minecraft:server_links"]}`
	if err := os.WriteFile(filepath.Join(tagDir, "quick_actions.json"), []byte(quickTag), 0o644); err != nil {
		t.Fatalf("write quick_actions.json: %v", err)
	}

	s := &Server{config: config.Config{WorldDir: worldDir}}

	// 1. 内置对话框：server_links / custom_options / quick_actions
	for _, id := range []string{"minecraft:server_links", "minecraft:custom_options", "minecraft:quick_actions"} {
		if _, ok := s.dialogByID(id); !ok {
			t.Fatalf("missing built-in dialog %s", id)
		}
	}

	// 2. 暂停菜单快捷操作标签 #minecraft:quick_actions
	qa := s.quickActionDialogs()
	if len(qa) != 2 || qa[0] != "custom:prefs" || qa[1] != "minecraft:server_links" {
		t.Fatalf("quickActionDialogs() = %v, want [custom:prefs minecraft:server_links]", qa)
	}

	// 3. 表单控件提交校验与模板宏展开
	def, ok := s.dialogByID("custom:prefs")
	if !ok {
		t.Fatal("missing custom:prefs dialog")
	}
	resolved, err := validateDialogSubmission(def, map[string]any{
		"pvp":    false,
		"radius": 70.0,
		"mode":   "adventure",
		"nick":   "Alex",
	})
	if err != nil {
		t.Fatalf("validateDialogSubmission valid failed: %v", err)
	}
	cmd := expandDialogTemplate(def.Actions[0].Action.Template, resolved)
	if cmd != "/say Alex adventure 70 disabled" {
		t.Fatalf("expanded command = %q, want %q", cmd, "/say Alex adventure 70 disabled")
	}

	// 越界/非法值必须拒绝
	if _, err := validateDialogSubmission(def, map[string]any{"radius": 150.0}); err == nil {
		t.Fatal("expected out-of-range number_range to fail")
	}
	if _, err := validateDialogSubmission(def, map[string]any{"radius": 15.0}); err == nil {
		t.Fatal("expected misaligned step number_range to fail")
	}
	if _, err := validateDialogSubmission(def, map[string]any{"mode": "creative"}); err == nil {
		t.Fatal("expected unknown single_option to fail")
	}
	if _, err := validateDialogSubmission(def, map[string]any{"nick": "TooLongNickname12345"}); err == nil {
		t.Fatal("expected text exceeding max_length to fail")
	}

	// 内联 NBT 编码以匿名 Compound (0x0a) 开始并以 TAG_End (0x00) 结束
	nbt := encodeDialogInlineNBT(def)
	if len(nbt) < 2 || nbt[0] != 0x0a || nbt[len(nbt)-1] != 0x00 {
		t.Fatalf("invalid inline dialog NBT: %x", nbt)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
)

// writeAdvancementFiles 在 <root>/datapacks 下写入测试数据包文件
// （key 为相对 datapacks 的路径）。
func writeAdvancementFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, "datapacks", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// newAdvancementTestServer 构造带临时世界目录的最小服务器；进度注册表
// 在首次查询时惰性加载。
func newAdvancementTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	return &Server{config: cfg}
}

// decodeAdvancementText 解析原始 JSON 文本组件中的 text 字段。
func decodeAdvancementText(t *testing.T, raw json.RawMessage) string {
	t.Helper()
	var text struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal(raw, &text); err != nil {
		t.Fatalf("解析文本组件 %s: %v", raw, err)
	}
	return text.Text
}

const advancementRootJSON = `{
  "display": {
    "title": {"text": "根进度"},
    "description": {"text": "根描述"},
    "icon": {"item": "minecraft:apple", "count": 2},
    "background": "minecraft:textures/block/stone.png",
    "show_toast": false,
    "announce_to_chat": false,
    "hidden": true
  },
  "criteria": {
    "root_done": {"trigger": "minecraft:tick", "conditions": {"code": 7}}
  },
  "rewards": {
    "experience": 25,
    "recipes": ["test:recipe"],
    "loot": ["test:loot"],
    "function": "test:function"
  }
}`

const advancementChildJSON = `{
  "parent": "test:root",
  "display": {
    "title": {"text": "子进度"},
    "description": {"text": "子描述"},
    "icon": {"item": "minecraft:stone"},
    "frame": "goal"
  },
  "criteria": {
    "a": {"trigger": "minecraft:inventory_changed"},
    "b": {"trigger": "minecraft:consume_item", "conditions": {"item": {"items": "minecraft:apple"}}}
  },
  "requirements": ["b", "a"]
}`

// TestLoadAdvancementDatapack 验证父/子进度、展示信息、条件、requirements
// 与 rewards 的解析，以及 show_toast/announce_to_chat/frame/count 的默认值。
func TestLoadAdvancementDatapack(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"alpha/data/test/advancement/root.json":        advancementRootJSON,
		"alpha/data/test/advancement/story/child.json": advancementChildJSON,
	})

	root, ok := server.advancementByID("test:root")
	if !ok {
		t.Fatal("test:root 未加载")
	}
	if root.Parent != "" {
		t.Fatalf("root parent = %q, want empty", root.Parent)
	}
	display := root.Display
	if display == nil {
		t.Fatal("root display = nil")
	}
	if display.Icon.Item != "minecraft:apple" || display.Icon.Count != 2 {
		t.Fatalf("root icon = %+v, want apple x2", display.Icon)
	}
	if display.Frame != advancementFrameTask {
		t.Fatalf("root frame = %q, want %q", display.Frame, advancementFrameTask)
	}
	if display.Background != "minecraft:textures/block/stone.png" {
		t.Fatalf("root background = %q", display.Background)
	}
	if display.ShowToast || display.AnnounceToChat || !display.Hidden {
		t.Fatalf("root display flags = toast:%v announce:%v hidden:%v", display.ShowToast, display.AnnounceToChat, display.Hidden)
	}
	if got := decodeAdvancementText(t, display.Title); got != "根进度" {
		t.Fatalf("root title = %q", got)
	}
	if got := decodeAdvancementText(t, display.Description); got != "根描述" {
		t.Fatalf("root description = %q", got)
	}
	rootCriterion, ok := root.Criteria["root_done"]
	if !ok || rootCriterion.Trigger != "minecraft:tick" {
		t.Fatalf("root criterion = %+v ok=%v", rootCriterion, ok)
	}
	var conditions struct {
		Code int `json:"code"`
	}
	if err := json.Unmarshal(rootCriterion.Conditions, &conditions); err != nil {
		t.Fatalf("root conditions: %v", err)
	}
	if conditions.Code != 7 {
		t.Fatalf("root conditions code = %d, want 7", conditions.Code)
	}
	// 未提供 requirements 时默认全部条件都需完成。
	if len(root.Requirements.All) != 1 || root.Requirements.All[0] != "root_done" {
		t.Fatalf("root requirements = %+v", root.Requirements)
	}
	if len(root.Requirements.Groups) != 0 {
		t.Fatalf("root requirement groups = %+v, want none", root.Requirements.Groups)
	}
	if root.Rewards.Experience != 25 ||
		len(root.Rewards.Recipes) != 1 || root.Rewards.Recipes[0] != "test:recipe" ||
		len(root.Rewards.Loot) != 1 || root.Rewards.Loot[0] != "test:loot" ||
		root.Rewards.Function != "test:function" {
		t.Fatalf("root rewards = %+v", root.Rewards)
	}

	child, ok := server.advancementByID("test:story/child")
	if !ok {
		t.Fatal("test:story/child 未加载")
	}
	if child.Parent != "test:root" {
		t.Fatalf("child parent = %q, want test:root", child.Parent)
	}
	if child.Display == nil || child.Display.Frame != advancementFrameGoal {
		t.Fatalf("child display = %+v", child.Display)
	}
	if !child.Display.ShowToast || !child.Display.AnnounceToChat || child.Display.Hidden {
		t.Fatalf("child display flags = toast:%v announce:%v hidden:%v",
			child.Display.ShowToast, child.Display.AnnounceToChat, child.Display.Hidden)
	}
	if child.Display.Icon.Count != 1 {
		t.Fatalf("child icon count = %d, want default 1", child.Display.Icon.Count)
	}
	if got := decodeAdvancementText(t, child.Display.Title); got != "子进度" {
		t.Fatalf("child title = %q", got)
	}
	childCriterion, ok := child.Criteria["b"]
	if !ok || childCriterion.Trigger != "minecraft:consume_item" {
		t.Fatalf("child criterion b = %+v ok=%v", childCriterion, ok)
	}
	var consumeConditions struct {
		Item struct {
			Items string `json:"items"`
		} `json:"item"`
	}
	if err := json.Unmarshal(childCriterion.Conditions, &consumeConditions); err != nil {
		t.Fatalf("child conditions: %v", err)
	}
	if consumeConditions.Item.Items != "minecraft:apple" {
		t.Fatalf("child conditions = %+v", consumeConditions)
	}
	if len(child.Requirements.All) != 2 || child.Requirements.All[0] != "b" || child.Requirements.All[1] != "a" {
		t.Fatalf("child requirements = %+v, want [b a]", child.Requirements.All)
	}
}

const advancementANDJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"}
  },
  "requirements": ["a", "b"]
}`

const advancementORJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"},
    "c": {"trigger": "minecraft:tick"},
    "d": {"trigger": "minecraft:tick"}
  },
  "requirements": [["a", "b"], ["c", "d"]]
}`

// TestAdvancementRequirementsANDAndOR 验证扁平 AND 列表与 OR-of-AND 分组。
func TestAdvancementRequirementsANDAndOR(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"pack/data/test/advancement/and.json": advancementANDJSON,
		"pack/data/test/advancement/or.json":  advancementORJSON,
	})
	player := &session{}

	// AND：只完成一个条件不满足，全部完成后才 newly completed。
	if server.grantAdvancementCriterion(player, "test:and", "a") {
		t.Fatal("AND 进度在部分条件完成时不应返回 newly completed")
	}
	if server.advancementCompleted(player, "test:and") {
		t.Fatal("AND 进度在部分条件完成时不应完成")
	}
	if !server.grantAdvancementCriterion(player, "test:and", "b") {
		t.Fatal("AND 条件全部完成后应返回 newly completed")
	}
	if !server.advancementCompleted(player, "test:and") {
		t.Fatal("AND 条件全部完成后应完成")
	}
	if server.grantAdvancementCriterion(player, "test:and", "b") {
		t.Fatal("重复授予不应再次返回 newly completed")
	}

	// OR-of-AND：a+b 一组即可完成，不需要 c/d。
	if server.grantAdvancementCriterion(player, "test:or", "a") {
		t.Fatal("OR 进度在分组未满足时不应返回 newly completed")
	}
	if server.advancementCompleted(player, "test:or") {
		t.Fatal("OR 进度在分组未满足时不应完成")
	}
	if !server.grantAdvancementCriterion(player, "test:or", "b") {
		t.Fatal("第一组满足后 OR 进度应返回 newly completed")
	}
	if !server.advancementCompleted(player, "test:or") {
		t.Fatal("第一组满足后 OR 进度应完成")
	}

	// 撤销后，跨组的 a+c 不满足任何一组；c+d 满足第二组。
	server.revokeAdvancement(player, "test:or")
	if server.advancementCompleted(player, "test:or") {
		t.Fatal("撤销后 OR 进度不应完成")
	}
	server.grantAdvancementCriterion(player, "test:or", "a")
	server.grantAdvancementCriterion(player, "test:or", "c")
	if server.advancementCompleted(player, "test:or") {
		t.Fatal("跨组各完成一个条件不应满足 OR-of-AND")
	}
	if !server.grantAdvancementCriterion(player, "test:or", "d") {
		t.Fatal("第二组满足后 OR 进度应返回 newly completed")
	}
	if !server.advancementCompleted(player, "test:or") {
		t.Fatal("第二组满足后 OR 进度应完成")
	}
}

const advancementPartialJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"},
    "c": {"trigger": "minecraft:tick"}
  },
  "requirements": ["a", "b", "c"]
}`

// TestAdvancementPartialProgressNotComplete 验证部分条件、未知条件与未知
// 进度都不会让进度提前完成。
func TestAdvancementPartialProgressNotComplete(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"pack/data/test/advancement/partial.json": advancementPartialJSON,
	})
	player := &session{}

	if server.grantAdvancementCriterion(player, "test:partial", "a") {
		t.Fatal("完成一个条件不应返回 newly completed")
	}
	if server.advancementCompleted(player, "test:partial") {
		t.Fatal("完成一个条件不应完成进度")
	}
	if server.grantAdvancementCriterion(player, "test:partial", "unknown") {
		t.Fatal("未知条件不应返回 newly completed")
	}
	if server.grantAdvancementCriterion(player, "test:missing", "a") {
		t.Fatal("未知进度不应返回 newly completed")
	}
	if server.advancementCompleted(player, "test:missing") {
		t.Fatal("未知进度不应报告完成")
	}
	if server.grantAdvancementCriterion(player, "test:partial", "b") {
		t.Fatal("两个条件完成后仍不应返回 newly completed")
	}
	if server.advancementCompleted(player, "test:partial") {
		t.Fatal("两个条件完成后仍不应完成进度")
	}
	if !server.grantAdvancementCriterion(player, "test:partial", "c") {
		t.Fatal("全部条件完成后应返回 newly completed")
	}
	if !server.advancementCompleted(player, "test:partial") {
		t.Fatal("全部条件完成后应完成进度")
	}
}

const advancementGrantJSON = `{
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"}
  },
  "requirements": ["a", "b"]
}`

// TestAdvancementGrantRevoke 验证整体授予、撤销与未知进度的 no-op。
func TestAdvancementGrantRevoke(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"pack/data/test/advancement/grant.json": advancementGrantJSON,
	})
	player := &session{}

	server.grantAdvancement(player, "test:grant")
	if !server.advancementCompleted(player, "test:grant") {
		t.Fatal("grant 后进度应完成")
	}
	server.revokeAdvancement(player, "test:grant")
	if server.advancementCompleted(player, "test:grant") {
		t.Fatal("revoke 后进度不应完成")
	}
	server.grantAdvancement(player, "test:grant")
	if !server.advancementCompleted(player, "test:grant") {
		t.Fatal("再次 grant 后进度应完成")
	}

	// 未知进度与 nil 玩家都是 no-op。
	server.grantAdvancement(player, "test:missing")
	server.revokeAdvancement(player, "test:missing")
	if server.advancementCompleted(player, "test:missing") {
		t.Fatal("未知进度不应报告完成")
	}
	if server.advancementCompleted(nil, "test:grant") {
		t.Fatal("nil 玩家不应报告完成")
	}
	if server.grantAdvancementCriterion(nil, "test:grant", "a") {
		t.Fatal("nil 玩家不应授予条件")
	}
}

// TestAdvancementDatapackErrors 验证未知 parent、parent 循环、非法 JSON 与
// 未知 requirement 引用都会让加载失败。
func TestAdvancementDatapackErrors(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
	}{
		{
			name: "malformed json",
			files: map[string]string{
				"pack/data/test/advancement/broken.json": `{"criteria":`,
			},
		},
		{
			name: "unknown parent",
			files: map[string]string{
				"pack/data/test/advancement/orphan.json": `{
  "parent": "test:missing",
  "criteria": {"a": {"trigger": "minecraft:tick"}}
}`,
			},
		},
		{
			name: "parent cycle",
			files: map[string]string{
				"pack/data/test/advancement/a.json": `{
  "parent": "test:b",
  "criteria": {"a": {"trigger": "minecraft:tick"}}
}`,
				"pack/data/test/advancement/b.json": `{
  "parent": "test:a",
  "criteria": {"b": {"trigger": "minecraft:tick"}}
}`,
			},
		},
		{
			name: "unknown requirement criterion",
			files: map[string]string{
				"pack/data/test/advancement/bad_requirement.json": `{
  "criteria": {"a": {"trigger": "minecraft:tick"}},
  "requirements": ["a", "b"]
}`,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server := newAdvancementTestServer(t)
			writeAdvancementFiles(t, server.config.WorldDir, tc.files)
			if err := server.loadAdvancementDatapack(server.config.WorldDir); err == nil {
				t.Fatalf("%s: 期望加载失败", tc.name)
			}
		})
	}

	// 缺失 datapacks 目录视为空注册表，不报错。
	server := newAdvancementTestServer(t)
	if err := server.loadAdvancementDatapack(server.config.WorldDir); err != nil {
		t.Fatalf("缺失 datapacks 目录: %v", err)
	}
	if _, ok := server.advancementByID("test:missing"); ok {
		t.Fatal("空注册表不应包含进度")
	}
}

// TestAdvancementDuplicateIDOverride 验证重复 ID 的覆盖行为：后扫描的
// 数据包（字典序靠后）覆盖先扫描的数据包。
func TestAdvancementDuplicateIDOverride(t *testing.T) {
	first := `{
  "display": {"title": {"text": "first"}, "description": {"text": "first"}, "icon": {"item": "minecraft:apple"}},
  "criteria": {"done": {"trigger": "minecraft:tick"}}
}`
	second := `{
  "display": {"title": {"text": "second"}, "description": {"text": "second"}, "icon": {"item": "minecraft:stone"}},
  "criteria": {"done": {"trigger": "minecraft:tick"}}
}`
	server := newAdvancementTestServer(t)
	writeAdvancementFiles(t, server.config.WorldDir, map[string]string{
		"a_first/data/test/advancement/same.json":  first,
		"b_second/data/test/advancement/same.json": second,
	})
	adv, ok := server.advancementByID("test:same")
	if !ok {
		t.Fatal("test:same 未加载")
	}
	if got := decodeAdvancementText(t, adv.Display.Title); got != "second" {
		t.Fatalf("duplicate advancement title = %q, want second", got)
	}
	if adv.Display.Icon.Item != "minecraft:stone" {
		t.Fatalf("duplicate advancement icon = %q, want minecraft:stone", adv.Display.Icon.Item)
	}
}

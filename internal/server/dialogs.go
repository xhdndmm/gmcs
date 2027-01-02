//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

	"gmcs/internal/protocol"
)

// 1.21.11 Dialogs 对话框系统（data/<ns>/dialog/<id>.json）：
//   - 注册表定义：5 种原版对话框类型（notice / confirmation / multi_action / server_links / dialog_list）；
//   - 表单控件：4 种输入控件（boolean / number_range / single_option / text）及提交值校验与模板宏展开；
//   - 内置对话框：minecraft:server_links、minecraft:custom_options、minecraft:quick_actions；
//   - 暂停菜单快捷操作：#minecraft:quick_actions 与 #minecraft:pause_screen_additions。

const (
	dialogTypeNotice       = "minecraft:notice"
	dialogTypeConfirmation = "minecraft:confirmation"
	dialogTypeMultiAction  = "minecraft:multi_action"
	dialogTypeServerLinks  = "minecraft:server_links"
	dialogTypeDialogList   = "minecraft:dialog_list"

	dialogInputBoolean      = "minecraft:boolean"
	dialogInputNumberRange  = "minecraft:number_range"
	dialogInputSingleOption = "minecraft:single_option"
	dialogInputText         = "minecraft:text"
)

// dialogBodyElement 表示对话框正文条目（minecraft:plain_message 或 minecraft:item）。
type dialogBodyElement struct {
	Type     string          `json:"type"`
	Contents json.RawMessage `json:"contents,omitempty"`
	Width    int             `json:"width,omitempty"`
	Item     json.RawMessage `json:"item,omitempty"`
}

// dialogSingleOptionEntry 表示 single_option 下拉/单选控件的一个选项。
type dialogSingleOptionEntry struct {
	ID      string          `json:"id"`
	Display json.RawMessage `json:"display,omitempty"`
	Initial bool            `json:"initial,omitempty"`
}

// dialogInput 表示 1.21.11 表单输入控件（boolean / number_range / single_option / text）。
type dialogInput struct {
	Type  string          `json:"type"`
	Key   string          `json:"key"`
	Label json.RawMessage `json:"label,omitempty"`
	Width int             `json:"width,omitempty"`

	// boolean
	InitialBool *bool  `json:"-"`
	OnTrue      string `json:"on_true,omitempty"`
	OnFalse     string `json:"on_false,omitempty"`

	// number_range
	Start       float64  `json:"start,omitempty"`
	End         float64  `json:"end,omitempty"`
	Step        *float64 `json:"step,omitempty"`
	LabelFormat string   `json:"label_format,omitempty"`

	// single_option
	Options []dialogSingleOptionEntry `json:"options,omitempty"`

	// text
	MaxLength int `json:"max_length,omitempty"`

	// 原始 initial（不同控件类型对应 bool / float64 / string）
	Initial json.RawMessage `json:"initial,omitempty"`
}

// dialogAction 表示对话框按钮定义。
type dialogAction struct {
	Label   json.RawMessage `json:"label"`
	Tooltip json.RawMessage `json:"tooltip,omitempty"`
	Width   int             `json:"width,omitempty"`
	Action  *dialogClick    `json:"action,omitempty"`
}

// dialogClick 表示按钮点击后触发的动作（run_command / dynamic/run_command / dynamic/custom / show_dialog 等）。
type dialogClick struct {
	Type      string          `json:"type"`
	Template  string          `json:"template,omitempty"`
	Command   string          `json:"command,omitempty"`
	ID        string          `json:"id,omitempty"`
	Additions json.RawMessage `json:"additions,omitempty"`
}

// dialogDefinition 表示完整的对话框注册表条目。
type dialogDefinition struct {
	ID                 string              `json:"-"`
	Type               string              `json:"type"`
	Title              json.RawMessage     `json:"title"`
	ExternalTitle      json.RawMessage     `json:"external_title,omitempty"`
	CanCloseWithEscape *bool               `json:"can_close_with_escape,omitempty"`
	Pause              *bool               `json:"pause,omitempty"`
	AfterAction        string              `json:"after_action,omitempty"` // "close" | "none" | "wait_for_response"
	Body               []dialogBodyElement `json:"body,omitempty"`
	Inputs             []dialogInput       `json:"inputs,omitempty"`

	// notice
	Action *dialogAction `json:"action,omitempty"`
	// confirmation
	Yes *dialogAction `json:"yes,omitempty"`
	No  *dialogAction `json:"no,omitempty"`
	// multi_action
	Actions    []dialogAction `json:"actions,omitempty"`
	ExitAction *dialogAction  `json:"exit_action,omitempty"`
	Columns    int            `json:"columns,omitempty"`
	// dialog_list / server_links
	Dialogs     json.RawMessage `json:"dialogs,omitempty"`
	ButtonWidth int             `json:"button_width,omitempty"`
}

func isValidDialogType(t string) bool {
	switch normalizeNamespacedID(t) {
	case dialogTypeNotice, dialogTypeConfirmation, dialogTypeMultiAction,
		dialogTypeServerLinks, dialogTypeDialogList:
		return true
	}
	return false
}

func isValidDialogInputType(t string) bool {
	switch normalizeNamespacedID(t) {
	case dialogInputBoolean, dialogInputNumberRange, dialogInputSingleOption, dialogInputText:
		return true
	}
	return false
}

// parseDialogJSON 解析并校验单个 data/<ns>/dialog/<id>.json。
func parseDialogJSON(id string, raw []byte) (dialogDefinition, error) {
	var def dialogDefinition
	if err := json.Unmarshal(raw, &def); err != nil {
		return dialogDefinition{}, fmt.Errorf("dialog %q: %w", id, err)
	}
	def.ID = normalizeNamespacedID(id)
	def.Type = normalizeNamespacedID(def.Type)
	if !isValidDialogType(def.Type) {
		return dialogDefinition{}, fmt.Errorf("dialog %q: unsupported type %q", def.ID, def.Type)
	}
	if def.AfterAction == "" {
		def.AfterAction = "close"
	}
	const (
		maxDialogInputs     = 64
		maxDialogTextLength = 1024
	)
	if len(def.Inputs) > maxDialogInputs {
		return dialogDefinition{}, fmt.Errorf("dialog %q: too many inputs (%d > %d)", def.ID, len(def.Inputs), maxDialogInputs)
	}
	seenKeys := make(map[string]struct{}, len(def.Inputs))
	for i := range def.Inputs {
		in := &def.Inputs[i]
		in.Type = normalizeNamespacedID(in.Type)
		if !isValidDialogInputType(in.Type) {
			return dialogDefinition{}, fmt.Errorf("dialog %q: unsupported input type %q", def.ID, in.Type)
		}
		if strings.TrimSpace(in.Key) == "" {
			return dialogDefinition{}, fmt.Errorf("dialog %q: input[%d] missing key", def.ID, i)
		}
		if _, dup := seenKeys[in.Key]; dup {
			return dialogDefinition{}, fmt.Errorf("dialog %q: duplicate input key %q", def.ID, in.Key)
		}
		seenKeys[in.Key] = struct{}{}
		if in.Type == dialogInputNumberRange {
			if !finiteFloat(in.Start) || !finiteFloat(in.End) || in.Start > in.End {
				return dialogDefinition{}, fmt.Errorf("dialog %q: number_range %q invalid range [%v, %v]", def.ID, in.Key, in.Start, in.End)
			}
			if in.Step != nil && (!finiteFloat(*in.Step) || *in.Step < 0) {
				return dialogDefinition{}, fmt.Errorf("dialog %q: number_range %q invalid step %v", def.ID, in.Key, *in.Step)
			}
		}
		if in.Type == dialogInputSingleOption && len(in.Options) == 0 {
			return dialogDefinition{}, fmt.Errorf("dialog %q: single_option %q has no options", def.ID, in.Key)
		}
		if in.Type == dialogInputText {
			if in.MaxLength < 0 {
				return dialogDefinition{}, fmt.Errorf("dialog %q: text %q negative max_length %d", def.ID, in.Key, in.MaxLength)
			}
			if in.MaxLength == 0 {
				in.MaxLength = 32
			} else if in.MaxLength > maxDialogTextLength {
				in.MaxLength = maxDialogTextLength
			}
		}
		if in.Type == dialogInputBoolean && len(in.Initial) > 0 {
			var b bool
			if err := json.Unmarshal(in.Initial, &b); err == nil {
				in.InitialBool = &b
			}
		}
	}
	return def, nil
}

// validateDialogSubmission 校验客户端提交的表单控件值并返回用于宏展开的字符串映射。
func validateDialogSubmission(def dialogDefinition, values map[string]any) (map[string]string, error) {
	resolved := make(map[string]string, len(def.Inputs))
	for _, in := range def.Inputs {
		rawVal, exists := values[in.Key]
		switch in.Type {
		case dialogInputBoolean:
			var b bool
			if !exists {
				if in.InitialBool != nil {
					b = *in.InitialBool
				}
			} else {
				v, ok := rawVal.(bool)
				if !ok {
					return nil, fmt.Errorf("input %q expects boolean", in.Key)
				}
				b = v
			}
			if b {
				if in.OnTrue != "" {
					resolved[in.Key] = in.OnTrue
				} else {
					resolved[in.Key] = "true"
				}
			} else {
				if in.OnFalse != "" {
					resolved[in.Key] = in.OnFalse
				} else {
					resolved[in.Key] = "false"
				}
			}

		case dialogInputNumberRange:
			var num float64
			if !exists {
				num = in.Start
				if len(in.Initial) > 0 {
					_ = json.Unmarshal(in.Initial, &num)
				}
			} else {
				switch v := rawVal.(type) {
				case float64:
					num = v
				case int:
					num = float64(v)
				default:
					return nil, fmt.Errorf("input %q expects number", in.Key)
				}
			}
			if math.IsNaN(num) || math.IsInf(num, 0) || num < in.Start-1e-9 || num > in.End+1e-9 {
				return nil, fmt.Errorf("input %q value %v out of range [%v, %v]", in.Key, num, in.Start, in.End)
			}
			if in.Step != nil && *in.Step > 0 {
				steps := (num - in.Start) / *in.Step
				if !finiteFloat(steps) || math.Abs(steps-math.Round(steps)) > 1e-4 {
					return nil, fmt.Errorf("input %q value %v does not align with step %v", in.Key, num, *in.Step)
				}
			}
			resolved[in.Key] = strconv.FormatFloat(num, 'f', -1, 64)

		case dialogInputSingleOption:
			var choice string
			if !exists {
				for _, opt := range in.Options {
					if opt.Initial {
						choice = opt.ID
						break
					}
				}
				if choice == "" && len(in.Options) > 0 {
					choice = in.Options[0].ID
				}
			} else {
				v, ok := rawVal.(string)
				if !ok {
					return nil, fmt.Errorf("input %q expects option string", in.Key)
				}
				choice = v
			}
			matched := false
			for _, opt := range in.Options {
				if opt.ID == choice {
					matched = true
					break
				}
			}
			if !matched {
				return nil, fmt.Errorf("input %q unknown option %q", in.Key, choice)
			}
			resolved[in.Key] = choice

		case dialogInputText:
			var txt string
			if !exists {
				if len(in.Initial) > 0 {
					_ = json.Unmarshal(in.Initial, &txt)
				}
			} else {
				v, ok := rawVal.(string)
				if !ok {
					return nil, fmt.Errorf("input %q expects text string", in.Key)
				}
				txt = v
			}
			if in.MaxLength > 0 && utf8.RuneCountInString(txt) > in.MaxLength {
				return nil, fmt.Errorf("input %q exceeds max_length %d", in.Key, in.MaxLength)
			}
			resolved[in.Key] = txt
		}
	}
	return resolved, nil
}

// expandDialogTemplate 按原版 $(key) 宏语法展开动态命令模板。
func expandDialogTemplate(tmpl string, values map[string]string) string {
	if len(values) == 0 || !strings.Contains(tmpl, "$(") {
		return tmpl
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	pairs := make([]string, 0, len(keys)*2)
	for _, k := range keys {
		pairs = append(pairs, "$("+k+")", values[k])
	}
	return strings.NewReplacer(pairs...).Replace(tmpl)
}

var (
	r1809VanillaDialogsOnce sync.Once
	r1809VanillaDialogsBase map[string]dialogDefinition
)

// defaultVanillaDialogs 返回 1.21.11 内置的 3 个原版对话框：
// minecraft:server_links、minecraft:custom_options、minecraft:quick_actions。
func defaultVanillaDialogs() map[string]dialogDefinition {
	r1809VanillaDialogsOnce.Do(func() {
		builtins := map[string]string{
			"minecraft:server_links": `{
				"type": "minecraft:server_links",
				"title": {"translate": "menu.server_links.title"},
				"external_title": {"translate": "menu.server_links"},
				"columns": 1,
				"button_width": 310,
				"exit_action": {"label": {"translate": "gui.back"}, "width": 200}
			}`,
			"minecraft:custom_options": `{
				"type": "minecraft:dialog_list",
				"title": {"translate": "menu.custom_options.title"},
				"external_title": {"translate": "menu.custom_options"},
				"dialogs": "#minecraft:pause_screen_additions",
				"columns": 1,
				"button_width": 310,
				"exit_action": {"label": {"translate": "gui.back"}, "width": 200}
			}`,
			"minecraft:quick_actions": `{
				"type": "minecraft:dialog_list",
				"title": {"translate": "menu.quick_actions.title"},
				"external_title": {"translate": "menu.quick_actions"},
				"dialogs": "#minecraft:quick_actions",
				"columns": 1,
				"button_width": 310,
				"exit_action": {"label": {"translate": "gui.back"}, "width": 200}
			}`,
		}
		out := make(map[string]dialogDefinition, len(builtins))
		for id, raw := range builtins {
			if def, err := parseDialogJSON(id, []byte(raw)); err == nil {
				out[id] = def
			}
		}
		r1809VanillaDialogsBase = out
	})
	return maps.Clone(r1809VanillaDialogsBase)
}

// loadDatapackDialogs 加载 <world>/datapacks/<pack>/data/<ns>/dialog/*.json 与
// tags/dialog/{quick_actions,pause_screen_additions}.json。
func loadDatapackDialogs(worldDir string) (map[string]dialogDefinition, []string) {
	defs := defaultVanillaDialogs()
	var quickActions []string
	if worldDir == "" {
		return defs, quickActions
	}
	packsDir := filepath.Join(worldDir, "datapacks")
	packs, err := os.ReadDir(packsDir)
	if err != nil {
		return defs, quickActions
	}
	names := make([]string, 0, len(packs))
	for _, e := range packs {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	seenQuick := make(map[string]struct{})
	var budget datapackReadBudget
	for _, packName := range names {
		dataDir := filepath.Join(packsDir, packName, "data")
		namespaces, err := os.ReadDir(dataDir)
		if err != nil {
			continue
		}
		for _, ns := range namespaces {
			if !ns.IsDir() {
				continue
			}
			nsName := ns.Name()
			dialogRoot := filepath.Join(dataDir, nsName, "dialog")
			_ = filepath.WalkDir(dialogRoot, func(path string, d fs.DirEntry, walkErr error) error {
				if walkErr != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".json") {
					return nil
				}
				rel, err := filepath.Rel(dialogRoot, path)
				if err != nil {
					return nil
				}
				id := nsName + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
				raw, err := readDatapackFileLimited(path, &budget)
				if err != nil {
					return nil
				}
				parsed, err := parseDialogJSON(id, raw)
				if err != nil {
					slog.Warn("datapack dialog 解析失败，已跳过", "id", id, "err", err)
					return nil
				}
				defs[parsed.ID] = parsed
				return nil
			})

			// 加载 #minecraft:quick_actions 暂停菜单快捷操作标签
			if nsName == "minecraft" {
				qaPath := filepath.Join(dataDir, "minecraft", "tags", "dialog", "quick_actions.json")
				if raw, err := readDatapackFileLimited(qaPath, &budget); err == nil {
					var tagFile struct {
						Replace bool     `json:"replace"`
						Values  []string `json:"values"`
					}
					if err := json.Unmarshal(raw, &tagFile); err == nil {
						if tagFile.Replace {
							quickActions = quickActions[:0]
							clear(seenQuick)
						}
						for _, v := range tagFile.Values {
							norm := normalizeNamespacedID(v)
							if _, dup := seenQuick[norm]; !dup {
								seenQuick[norm] = struct{}{}
								quickActions = append(quickActions, norm)
							}
						}
					}
				}
			}
		}
	}
	return defs, quickActions
}

// encodeDialogInlineNBT 将 dialogDefinition 编码为匿名 NBT Compound（供 ShowDialog 内联下发）。
func encodeDialogInlineNBT(def dialogDefinition) []byte {
	const maxDialogNBTStringLen = 32767
	titleBytes := bytes.Trim(def.Title, "\"")
	est := 64 + len(def.Type) + len(titleBytes) + len(def.AfterAction)
	b := make([]byte, 0, est)
	b = append(b, 0x0a) // TAG_Compound (anonymous)
	appendStringTagBytes := func(name string, val []byte) {
		if len(name) > maxDialogNBTStringLen {
			name = name[:maxDialogNBTStringLen]
		}
		if len(val) > maxDialogNBTStringLen {
			val = val[:maxDialogNBTStringLen]
		}
		b = append(b, 0x08) // TAG_String
		b = append(b, byte(len(name)>>8), byte(len(name)))
		b = append(b, name...)
		b = append(b, byte(len(val)>>8), byte(len(val)))
		b = append(b, val...)
	}
	appendStringTag := func(name, val string) {
		if len(name) > maxDialogNBTStringLen {
			name = name[:maxDialogNBTStringLen]
		}
		if len(val) > maxDialogNBTStringLen {
			val = val[:maxDialogNBTStringLen]
		}
		b = append(b, 0x08) // TAG_String
		b = append(b, byte(len(name)>>8), byte(len(name)))
		b = append(b, name...)
		b = append(b, byte(len(val)>>8), byte(len(val)))
		b = append(b, val...)
	}
	appendStringTag("type", def.Type)
	if len(titleBytes) == 0 {
		appendStringTag("title", def.ID)
	} else {
		appendStringTagBytes("title", titleBytes)
	}
	if def.AfterAction != "" {
		appendStringTag("after_action", def.AfterAction)
	}
	b = append(b, 0x00) // TAG_End
	return b
}

func (s *Server) ensureDialogsLoaded() {
	if s == nil {
		return
	}
	s.dialogsMu.RLock()
	loaded := s.dialogsLoaded
	s.dialogsMu.RUnlock()
	if loaded {
		return
	}
	defs, quick := loadDatapackDialogs(s.config.WorldDir)
	s.dialogsMu.Lock()
	if !s.dialogsLoaded {
		s.dialogs = defs
		s.dialogQuickActions = quick
		s.dialogsLoaded = true
	}
	s.dialogsMu.Unlock()
}

func (s *Server) dialogByID(id string) (dialogDefinition, bool) {
	s.ensureDialogsLoaded()
	s.dialogsMu.RLock()
	def, ok := s.dialogs[normalizeNamespacedID(id)]
	s.dialogsMu.RUnlock()
	return def, ok
}

func (s *Server) quickActionDialogs() []string {
	s.ensureDialogsLoaded()
	s.dialogsMu.RLock()
	out := append([]string(nil), s.dialogQuickActions...)
	s.dialogsMu.RUnlock()
	return out
}

// showDialogToPlayer 向玩家发送 ShowDialog 包（若对话框在注册表中则内联编码下发）。
func (s *Server) showDialogToPlayer(player *session, dialogID string) bool {
	if s == nil || player == nil || !player.isJoined() {
		return false
	}
	def, ok := s.dialogByID(dialogID)
	if !ok {
		return false
	}
	nbt := encodeDialogInlineNBT(def)
	player.tryWrite(protocol.EncodePlayShowDialog(-1, nbt))
	return true
}

// handleCustomClickAction 处理客户端通过对话框按钮提交的 custom_click_action。
func (s *Server) handleCustomClickAction(player *session, act protocol.CustomClickAction) {
	if s == nil || player == nil || !player.isJoined() || player.isDead() || act.ID == "" {
		return
	}
	// 如果目标是已注册的对话框 ID，直接打开对应对话框；否则按自定义动作保留扩展钩子。
	if def, ok := s.dialogByID(act.ID); ok {
		s.showDialogToPlayer(player, def.ID)
	}
}

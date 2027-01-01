//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gmcs/internal/protocol"
)

const datapackUsage = "用法：/datapack create <id> <name> | /datapack list [available|enabled] | /datapack enable <name> | /datapack disable <name>"

// isValidDatapackID 校验数据包目录名（防路径穿越与非法文件名）。
func isValidDatapackID(id string) bool {
	if id == "" || id == "." || id == ".." || len(id) > 128 || strings.HasPrefix(id, ".") {
		return false
	}
	if strings.Contains(id, "..") || strings.ContainsAny(id, `/\:*?"<>|`) {
		return false
	}
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func isValidDatapackToggleName(rawName string) bool {
	name := strings.TrimSpace(rawName)
	if name == "" || len(name) > 160 || strings.ContainsRune(name, '\x00') {
		return false
	}
	name = strings.TrimPrefix(name, "file/")
	if name == "" || name == "." || name == ".." || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return false
	}
	return true
}

// parseDatapackCreateName 解析 /datapack create <id> <name> 的显示名（支持普通字符串、引号字符串或 JSON text 组件）。
func parseDatapackCreateName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "{") {
		var comp struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(trimmed), &comp); err == nil && strings.TrimSpace(comp.Text) != "" {
			return comp.Text
		}
	}
	if len(trimmed) >= 2 && ((trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"') || (trimmed[0] == '\'' && trimmed[len(trimmed)-1] == '\'')) {
		return trimmed[1 : len(trimmed)-1]
	}
	return trimmed
}

// handleDatapackCommand 处理 /datapack create 与 /datapack list。
func (s *Server) handleDatapackCommand(player *session, rawArg string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	trimmed := strings.TrimSpace(rawArg)
	if trimmed == "" {
		player.tryWrite(protocol.EncodeSystemChat(datapackUsage))
		return commandFailure()
	}
	parts := strings.SplitN(trimmed, " ", 2)
	action := strings.ToLower(parts[0])
	rest := ""
	if len(parts) == 2 {
		rest = strings.TrimSpace(parts[1])
	}

	switch action {
	case "create":
		return s.handleDatapackCreate(player, rest)
	case "list":
		return s.handleDatapackList(player, rest)
	case "enable":
		return s.handleDatapackToggle(player, rest, true)
	case "disable":
		return s.handleDatapackToggle(player, rest, false)
	default:
		player.tryWrite(protocol.EncodeSystemChat(datapackUsage))
		return commandFailure()
	}
}

func (s *Server) handleDatapackCreate(player *session, rest string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	if rest == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/datapack create <id> <name>"))
		return commandFailure()
	}
	// 提取 id 与剩余的 name（保留引号或 JSON 文本）。
	sep := strings.IndexAny(rest, " \t")
	if sep < 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/datapack create <id> <name>"))
		return commandFailure()
	}
	id := strings.TrimSpace(rest[:sep])
	name := parseDatapackCreateName(rest[sep+1:])
	if !isValidDatapackID(id) {
		player.tryWrite(protocol.EncodeSystemChat("无效的数据包 ID：" + id))
		return commandFailure()
	}
	if name == "" || len(name) > 256 || strings.ContainsAny(name, "\x00\r\n") {
		player.tryWrite(protocol.EncodeSystemChat("数据包名称无效或过长"))
		return commandFailure()
	}
	if s.config.WorldDir == "" {
		player.tryWrite(protocol.EncodeSystemChat("当前服务器未配置世界目录，无法创建数据包"))
		return commandFailure()
	}

	datapacksDir := filepath.Join(s.config.WorldDir, "datapacks")
	absBase, err := filepath.Abs(datapacksDir)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("数据包目录路径无效：" + err.Error()))
		return commandFailure()
	}
	packDir := filepath.Join(absBase, id)
	rel, err := filepath.Rel(absBase, packDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		player.tryWrite(protocol.EncodeSystemChat("无效的数据包 ID：" + id))
		return commandFailure()
	}
	if info, err := os.Lstat(absBase); err == nil && info.Mode()&os.ModeSymlink != 0 {
		player.tryWrite(protocol.EncodeSystemChat("拒绝写入符号链接数据包目录"))
		return commandFailure()
	}
	if _, err := os.Lstat(packDir); err == nil {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("数据包 %s 已存在", id)))
		return commandFailure()
	}
	if _, err := os.Lstat(packDir + ".zip"); err == nil {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("同名压缩数据包 %s.zip 已存在", id)))
		return commandFailure()
	}

	dataDir := filepath.Join(packDir, "data")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("创建数据包目录失败：" + err.Error()))
		return commandFailure()
	}
	metaBytes, err := DefaultDataPackMetaJSON(name)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("生成 pack.mcmeta 失败：" + err.Error()))
		return commandFailure()
	}
	metaPath := filepath.Join(packDir, "pack.mcmeta")
	if err := writeAtomicFile(metaPath, metaBytes, 0o644); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("写入 pack.mcmeta 失败：" + err.Error()))
		return commandFailure()
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已创建数据包 file/%s（%s）", id, name)))
	return commandSuccess(1)
}

func (s *Server) handleDatapackList(player *session, filter string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	mode := strings.ToLower(strings.TrimSpace(filter))
	if mode != "" && mode != "available" && mode != "enabled" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/datapack list [available|enabled]"))
		return commandFailure()
	}
	enabled, available := s.listDatapacks()
	if mode == "available" {
		if len(available) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有额外未启用的可用数据包"))
			return commandSuccess(0)
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("未启用的可用数据包（%d 个）：%s", len(available), strings.Join(available, ", "))))
		return commandSuccess(len(available))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已启用 %d 个数据包：%s", len(enabled), strings.Join(enabled, ", "))))
	return commandSuccess(len(enabled))
}

func (s *Server) handleDatapackToggle(player *session, rawName string, enable bool) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	name := strings.TrimSpace(rawName)
	if name == "" {
		if enable {
			player.tryWrite(protocol.EncodeSystemChat("用法：/datapack enable <name>"))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("用法：/datapack disable <name>"))
		}
		return commandFailure()
	}
	if !isValidDatapackToggleName(name) {
		player.tryWrite(protocol.EncodeSystemChat("无效的数据包名称：" + name))
		return commandFailure()
	}
	packName, err := s.setDatapackEnabled(name, enable)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return commandFailure()
	}
	if enable {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已启用数据包 %s", packName)))
	} else {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已禁用数据包 %s", packName)))
	}
	return commandSuccess(1)
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

const datapackUsage = "用法：/datapack create <id> <name> | /datapack list [available|enabled] | /datapack enable <name> | /datapack disable <name>"

// isValidDatapackID 校验数据包目录名（防路径穿越与非法文件名）。
func isValidDatapackID(id string) bool {
	if id == "" || id == "." || id == ".." || len(id) > 128 || id[0] == '.' {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		if c == '.' {
			if i+1 < len(id) && id[i+1] == '.' {
				return false
			}
			continue
		}
		return false
	}
	return true
}

func isValidDatapackToggleName(rawName string) bool {
	name := r1910TrimSpace(rawName)
	if name == "" || len(name) > 160 || strings.IndexByte(name, 0) >= 0 {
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
	trimmed := r1910TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if trimmed[0] == '{' {
		var comp struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(trimmed), &comp); err == nil && r1910TrimSpace(comp.Text) != "" {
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
	trimmed := r1910TrimSpace(rawArg)
	if trimmed == "" {
		player.tryWrite(protocol.EncodeSystemChat(datapackUsage))
		return commandFailure()
	}
	action := trimmed
	rest := ""
	if idx := strings.IndexByte(trimmed, ' '); idx >= 0 {
		action = trimmed[:idx]
		rest = r1910TrimSpace(trimmed[idx+1:])
	}

	switch {
	case r1910EqualFoldASCII(action, "create"):
		return s.handleDatapackCreate(player, rest)
	case r1910EqualFoldASCII(action, "list"):
		return s.handleDatapackList(player, rest)
	case r1910EqualFoldASCII(action, "enable"):
		return s.handleDatapackToggle(player, rest, true)
	case r1910EqualFoldASCII(action, "disable"):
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
	id := r1910TrimSpace(rest[:sep])
	name := parseDatapackCreateName(rest[sep+1:])
	if strings.Contains(id, "..") {
		player.tryWrite(protocol.EncodeSystemChat("无效的数据包 ID：" + id))
		return commandFailure()
	}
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
		player.tryWrite(protocol.EncodeSystemChat("数据包 " + id + " 已存在"))
		return commandFailure()
	}
	if _, err := os.Lstat(packDir + ".zip"); err == nil {
		player.tryWrite(protocol.EncodeSystemChat("同名压缩数据包 " + id + ".zip 已存在"))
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
	var buf [256]byte
	b := append(buf[:0], "已创建数据包 file/"...)
	b = append(b, id...)
	b = append(b, "（"...)
	b = append(b, name...)
	b = append(b, "）"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
	return commandSuccess(1)
}

func (s *Server) handleDatapackList(player *session, filter string) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	trimmed := r1910TrimSpace(filter)
	isAvailable := r1910EqualFoldASCII(trimmed, "available")
	isEnabled := r1910EqualFoldASCII(trimmed, "enabled")
	if trimmed != "" && !isAvailable && !isEnabled {
		player.tryWrite(protocol.EncodeSystemChat("用法：/datapack list [available|enabled]"))
		return commandFailure()
	}
	enabled, available := s.listDatapacks()
	if isAvailable {
		if len(available) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有额外未启用的可用数据包"))
			return commandSuccess(0)
		}
		var b strings.Builder
		var numBuf [24]byte
		b.WriteString("未启用的可用数据包（")
		b.Write(strconv.AppendInt(numBuf[:0], int64(len(available)), 10))
		b.WriteString(" 个）：")
		for i, name := range available {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(name)
		}
		player.tryWrite(protocol.EncodeSystemChat(b.String()))
		return commandSuccess(len(available))
	}
	var b strings.Builder
	var numBuf [24]byte
	b.WriteString("已启用 ")
	b.Write(strconv.AppendInt(numBuf[:0], int64(len(enabled)), 10))
	b.WriteString(" 个数据包：")
	for i, name := range enabled {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(name)
	}
	player.tryWrite(protocol.EncodeSystemChat(b.String()))
	return commandSuccess(len(enabled))
}

func (s *Server) handleDatapackToggle(player *session, rawName string, enable bool) commandResult {
	if s == nil || player == nil {
		return commandFailure()
	}
	name := r1910TrimSpace(rawName)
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
		player.tryWrite(protocol.EncodeSystemChat("已启用数据包 " + packName))
	} else {
		player.tryWrite(protocol.EncodeSystemChat("已禁用数据包 " + packName))
	}
	return commandSuccess(1)
}

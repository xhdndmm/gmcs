//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gmcs/internal/protocol"
)

// whitelist.json 是 gmcs 的白名单状态（原版把白名单放在服务器根目录的
// whitelist.json；gmcs 放在世界目录，避免多世界共用同一配置）。
// 写入时以 entries 保存 {uuid, name}（与原版 UUID 语义对齐），同时兼容读取
// 旧版纯名称数组 players 与原版顶层 JSON 数组 [{"uuid":...,"name":...}]。
const whitelistFileName = "whitelist.json"

// whitelistSaveMu 串行化 whitelist.json 的临时文件/重命名。
var (
	whitelistSaveMu    sync.Mutex
	whitelistCommandMu sync.Mutex
)

func r1809TrimSpaceASCII(s string) string {
	start := 0
	end := len(s)
	for start < end {
		c := s[start]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			start++
		} else if c >= 0x80 {
			return strings.TrimSpace(s)
		} else {
			break
		}
	}
	for end > start {
		c := s[end-1]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f' {
			end--
		} else if c >= 0x80 {
			return strings.TrimSpace(s[start:])
		} else {
			break
		}
	}
	return s[start:end]
}

func r1809LowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' {
			var b strings.Builder
			b.Grow(len(s))
			b.WriteString(s[:i])
			b.WriteByte(c + ('a' - 'A'))
			for j := i + 1; j < len(s); j++ {
				cj := s[j]
				if cj >= 0x80 {
					return strings.ToLower(s)
				}
				if cj >= 'A' && cj <= 'Z' {
					cj += 'a' - 'A'
				}
				b.WriteByte(cj)
			}
			return b.String()
		}
	}
	return s
}

func r1809LowerTrimASCII(s string) string {
	return r1809LowerASCII(r1809TrimSpaceASCII(s))
}

type diskWhitelistEntry struct {
	UUID string `json:"uuid,omitempty"`
	Name string `json:"name"`
}

type diskWhitelist struct {
	Enabled bool                 `json:"enabled"`
	Entries []diskWhitelistEntry `json:"entries,omitempty"`
	// Players 仅用于兼容读取旧版 gmcs 的纯名称列表。
	Players []string `json:"players,omitempty"`
}

func (s *Server) whitelistPath() string {
	return filepath.Join(s.config.WorldDir, whitelistFileName)
}

// loadWhitelist 读取 whitelist.json；文件不存在时保持默认关闭/空列表。
func (s *Server) loadWhitelist() error {
	raw, err := os.ReadFile(s.whitelistPath())
	if err != nil {
		if os.IsNotExist(err) {
			s.whitelistMu.Lock()
			s.whitelistEnabled = false
			s.whitelistPlayers = nil
			s.whitelistUUIDs = nil
			s.whitelistMu.Unlock()
			return nil
		}
		return err
	}
	trimmed := bytes.TrimSpace(raw)
	players := make(map[string]struct{})
	uuids := make(map[[16]byte]string)

	// 兼容原版顶层数组格式：[{"uuid":"...","name":"..."}]
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var entries []diskWhitelistEntry
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return fmt.Errorf("解析 %s：%w", whitelistFileName, err)
		}
		for _, entry := range entries {
			name := strings.TrimSpace(entry.Name)
			lower := lowerASCII(name)
			if lower != "" {
				players[lower] = struct{}{}
			}
			if entry.UUID != "" {
				if parsed, err := parseVanillaPlayerDatUUID(entry.UUID); err == nil {
					if name == "" {
						name = vanillaPlayerDatUUIDString(parsed)
					}
					uuids[parsed] = name
				}
			}
		}
		s.whitelistMu.Lock()
		s.whitelistPlayers = players
		s.whitelistUUIDs = uuids
		s.whitelistMu.Unlock()
		return nil
	}

	var disk diskWhitelist
	if err := json.Unmarshal(trimmed, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", whitelistFileName, err)
	}
	for _, entry := range disk.Entries {
		name := r1101TrimSpaceASCII(entry.Name)
		lower := r1809LowerASCII(name)
		if lower != "" {
			players[lower] = struct{}{}
		}
		if entry.UUID != "" {
			if parsed, err := parseVanillaPlayerDatUUID(entry.UUID); err == nil {
				if name == "" {
					name = vanillaPlayerDatUUIDString(parsed)
				}
				uuids[parsed] = name
			}
		}
	}
	for _, name := range disk.Players {
		name = r1809LowerTrimASCII(name)
		if name != "" {
			players[name] = struct{}{}
		}
	}
	s.whitelistMu.Lock()
	s.whitelistEnabled = disk.Enabled
	s.whitelistPlayers = players
	s.whitelistUUIDs = uuids
	s.whitelistMu.Unlock()
	return nil
}

// saveWhitelist 原子写入白名单（含 UUID 与玩家名）；空且关闭时删除旧文件。
func (s *Server) saveWhitelist() error {
	s.whitelistSaveMu.Lock()
	defer s.whitelistSaveMu.Unlock()
	s.whitelistMu.Lock()
	enabled := s.whitelistEnabled
	entries := make([]diskWhitelistEntry, 0, len(s.whitelistUUIDs)+len(s.whitelistPlayers))
	seenLower := make(map[string]struct{}, len(s.whitelistUUIDs))
	for uuid, name := range s.whitelistUUIDs {
		display := strings.TrimSpace(name)
		if display == "" {
			display = vanillaPlayerDatUUIDString(uuid)
		}
		entries = append(entries, diskWhitelistEntry{
			UUID: vanillaPlayerDatUUIDString(uuid),
			Name: display,
		})
		seenLower[lowerASCII(display)] = struct{}{}
	}
	for name := range s.whitelistPlayers {
		lower := lowerTrimASCII(name)
		if lower == "" {
			continue
		}
		if _, exists := seenLower[lower]; exists {
			continue
		}
		entries = append(entries, diskWhitelistEntry{
			UUID: vanillaPlayerDatUUIDString(protocol.OfflineUUID(lower)),
			Name: lower,
		})
		seenLower[lower] = struct{}{}
	}
	s.whitelistMu.Unlock()
	if !enabled && len(entries) == 0 {
		if err := os.Remove(s.whitelistPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if len(entries) > 1 {
		slices.SortFunc(entries, func(a, b diskWhitelistEntry) int {
			if c := cmp.Compare(r1809LowerASCII(a.Name), r1809LowerASCII(b.Name)); c != 0 {
				return c
			}
			return cmp.Compare(a.UUID, b.UUID)
		})
	}
	disk := diskWhitelist{Enabled: enabled, Entries: entries}
	raw, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFile(s.whitelistPath(), raw, 0o644)
}

func (s *Server) isWhitelisted(name string) bool {
	return s.isWhitelistedPlayer([16]byte{}, name)
}

// isWhitelistedPlayer 按 UUID 优先、名称回退判断玩家是否在白名单中。
func (s *Server) isWhitelistedPlayer(uuid [16]byte, name string) bool {
	lower := r1809LowerTrimASCII(name)
	var zero [16]byte
	onlineOrVelocity := s.config.OnlineMode || s.config.VelocityForwardingEnabled
	s.whitelistMu.Lock()
	defer s.whitelistMu.Unlock()
	if !s.whitelistEnabled {
		return true
	}
	if uuid != zero {
		if _, ok := s.whitelistUUIDs[uuid]; ok {
			return true
		}
		// 在线/Velocity 模式下，若白名单中已存在绑定了其他 UUID 的同名条目，拒绝按姓名回退绕过。
		if onlineOrVelocity && lower != "" {
			for _, boundName := range s.whitelistUUIDs {
				if r1809LowerTrimASCII(boundName) == lower {
					return false
				}
			}
		}
	}
	if lower == "" {
		return false
	}
	_, ok := s.whitelistPlayers[lower]
	return ok
}

func (s *Server) whitelistNames() []string {
	s.whitelistMu.Lock()
	if len(s.whitelistUUIDs) == 0 && len(s.whitelistPlayers) == 0 {
		s.whitelistMu.Unlock()
		return nil
	}
	seen := make(map[string]struct{}, len(s.whitelistUUIDs)+len(s.whitelistPlayers))
	for uuid, name := range s.whitelistUUIDs {
		lower := r1809LowerTrimASCII(name)
		if lower == "" {
			lower = vanillaPlayerDatUUIDString(uuid)
		}
		seen[lower] = struct{}{}
	}
	for name := range s.whitelistPlayers {
		lower := r1809LowerTrimASCII(name)
		if lower != "" {
			seen[lower] = struct{}{}
		}
	}
	s.whitelistMu.Unlock()
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// resolveWhitelistTarget 解析目标玩家的 UUID 与显示名：优先匹配在线玩家，
// 其次匹配已持久化玩家记录，再次识别直接传入的 UUID，最后回退离线 UUID。
func (s *Server) resolveWhitelistTarget(raw string) ([16]byte, string) {
	trimmed := strings.TrimSpace(raw)
	for _, online := range s.playerSnapshot() {
		if strings.EqualFold(online.name, trimmed) {
			return online.uuid, online.name
		}
	}
	s.playerDataMu.Lock()
	for uuid, rec := range s.playerData {
		if strings.EqualFold(rec.Name, trimmed) {
			s.playerDataMu.Unlock()
			return uuid, rec.Name
		}
	}
	s.playerDataMu.Unlock()
	if parsed, err := parseVanillaPlayerDatUUID(trimmed); err == nil {
		return parsed, vanillaPlayerDatUUIDString(parsed)
	}
	return protocol.OfflineUUID(trimmed), trimmed
}

// handleWhitelistCommand 实现 /whitelist on|off|add|remove|list|reload。
func (s *Server) handleWhitelistCommand(player *session, argument string) {
	s.whitelistCommandMu.Lock()
	defer s.whitelistCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/whitelist on|off|add <玩家>|remove <玩家>|list|reload"))
		return
	}
	action := r1809LowerASCII(fields[0])
	switch action {
	case "on", "off":
		enabled := action == "on"
		s.whitelistMu.Lock()
		s.whitelistEnabled = enabled
		s.whitelistMu.Unlock()
		if err := s.saveWhitelist(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("白名单已修改，但保存失败：" + err.Error()))
			return
		}
		if enabled {
			player.tryWrite(protocol.EncodeSystemChat("白名单已开启"))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("白名单已关闭"))
		}
	case "add", "remove":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/whitelist " + action + " <玩家>"))
			return
		}
		rawTarget := r1101TrimSpaceASCII(fields[1])
		lower := r1809LowerASCII(rawTarget)
		if lower == "" {
			player.tryWrite(protocol.EncodeSystemChat("玩家名不能为空"))
			return
		}
		const maxWhitelistTargetLen = 64
		if len(rawTarget) > maxWhitelistTargetLen {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("玩家名或 UUID 过长（最多 %d 字节）", maxWhitelistTargetLen)))
			return
		}
		if action == "add" {
			uuid, display := s.resolveWhitelistTarget(rawTarget)
			s.whitelistMu.Lock()
			if s.whitelistPlayers == nil {
				s.whitelistPlayers = make(map[string]struct{})
			}
			if s.whitelistUUIDs == nil {
				s.whitelistUUIDs = make(map[[16]byte]string)
			}
			s.whitelistPlayers[r1809LowerASCII(display)] = struct{}{}
			s.whitelistUUIDs[uuid] = display
			s.whitelistMu.Unlock()
		} else {
			parsedUUID, isUUID := parseVanillaPlayerDatUUID(rawTarget)
			s.whitelistMu.Lock()
			delete(s.whitelistPlayers, lower)
			for u, storedName := range s.whitelistUUIDs {
				if strings.EqualFold(storedName, rawTarget) || (isUUID == nil && u == parsedUUID) {
					delete(s.whitelistUUIDs, u)
					delete(s.whitelistPlayers, r1809LowerASCII(storedName))
				}
			}
			s.whitelistMu.Unlock()
		}
		if err := s.saveWhitelist(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("白名单已修改，但保存失败：" + err.Error()))
			return
		}
		if action == "add" {
			player.tryWrite(protocol.EncodeSystemChat("白名单已添加 " + lower))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("白名单已移除 " + lower))
		}
	case "list":
		names := s.whitelistNames()
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("白名单为空"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("白名单：" + strings.Join(names, ", ")))
	case "reload":
		if err := s.loadWhitelist(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("白名单重载失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("白名单已重载"))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/whitelist on|off|add <玩家>|remove <玩家>|list|reload"))
	}
}

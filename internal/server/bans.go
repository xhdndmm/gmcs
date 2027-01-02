//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/protocol"
)

// banned-players.json 是 gmcs 的玩家封禁名单（按玩家名；原版使用
// banned-players.json 的 UUID/name 条目，gmcs 暂不实现 UUID 级封禁）。
const (
	bannedPlayersFileName     = "banned-players.json"
	maxBannedPlayersFileBytes = 4 << 20
	maxBannedPlayersEntries   = 10000
	maxBanNameLen             = 64
)

var (
	banSaveMu    sync.Mutex
	banCommandMu sync.Mutex
)

type diskBannedPlayer struct {
	UUID   string `json:"uuid,omitempty"`
	Name   string `json:"name"`
	Reason string `json:"reason,omitempty"`
}

type diskBannedPlayers struct {
	Players []diskBannedPlayer `json:"players,omitempty"`
}

func (s *Server) bannedPlayersPath() string {
	return filepath.Join(s.config.WorldDir, bannedPlayersFileName)
}

func (s *Server) loadBanList() error {
	raw, err := readRegularFileLimited(s.bannedPlayersPath(), maxBannedPlayersFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			s.banMu.Lock()
			s.bannedPlayers = nil
			s.bannedUUIDs = nil
			s.banMu.Unlock()
			return nil
		}
		return err
	}
	// 兼容旧版 {"players":["name",...]} 与新格式
	// {"players":[{"name":"name","reason":"..."}]}。
	var disk struct {
		Players []json.RawMessage `json:"players"`
	}
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", bannedPlayersFileName, err)
	}
	if len(disk.Players) > maxBannedPlayersEntries {
		return fmt.Errorf("%s 条目过多（%d > %d）", bannedPlayersFileName, len(disk.Players), maxBannedPlayersEntries)
	}
	players := make(map[string]string, len(disk.Players))
	uuids := make(map[[16]byte]string)
	for _, entry := range disk.Players {
		var name, reason, rawUUID string
		if err := json.Unmarshal(entry, &name); err != nil {
			var record diskBannedPlayer
			if err := json.Unmarshal(entry, &record); err != nil {
				continue
			}
			name, reason, rawUUID = record.Name, record.Reason, record.UUID
		}
		name = strings.ToLower(strings.TrimSpace(name))
		reason = sanitizeBanIPReason(reason)
		if name != "" && len(name) <= maxBanNameLen {
			players[name] = reason
		}
		if rawUUID != "" {
			if parsed, err := parseVanillaPlayerDatUUID(rawUUID); err == nil {
				uuids[parsed] = reason
			}
		}
	}
	s.banMu.Lock()
	s.bannedPlayers = players
	s.bannedUUIDs = uuids
	s.banMu.Unlock()
	return nil
}

func (s *Server) saveBanList() error {
	s.banSaveMu.Lock()
	defer s.banSaveMu.Unlock()
	s.banMu.Lock()
	players := make([]diskBannedPlayer, 0, len(s.bannedPlayers)+len(s.bannedUUIDs))
	for name, reason := range s.bannedPlayers {
		players = append(players, diskBannedPlayer{Name: name, Reason: reason})
	}
	for uuid, reason := range s.bannedUUIDs {
		players = append(players, diskBannedPlayer{UUID: vanillaPlayerDatUUIDString(uuid), Reason: reason})
	}
	s.banMu.Unlock()
	sort.Slice(players, func(i, j int) bool {
		if players[i].Name != players[j].Name {
			return players[i].Name < players[j].Name
		}
		return players[i].UUID < players[j].UUID
	})
	if len(players) == 0 {
		if err := os.Remove(s.bannedPlayersPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(diskBannedPlayers{Players: players}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFile(s.bannedPlayersPath(), raw, 0o600)
}

func (s *Server) isBanned(name string) bool {
	s.banMu.Lock()
	defer s.banMu.Unlock()
	_, ok := s.bannedPlayers[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (s *Server) isBannedPlayer(uuid [16]byte, name string) bool {
	s.banMu.Lock()
	defer s.banMu.Unlock()
	var zero [16]byte
	if uuid != zero {
		if _, ok := s.bannedUUIDs[uuid]; ok {
			return true
		}
	}
	_, ok := s.bannedPlayers[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// banReason 返回封禁原因；未封禁返回空串。
func (s *Server) banReason(name string) string {
	s.banMu.Lock()
	defer s.banMu.Unlock()
	return s.bannedPlayers[strings.ToLower(strings.TrimSpace(name))]
}

func (s *Server) banReasonPlayer(uuid [16]byte, name string) string {
	s.banMu.Lock()
	defer s.banMu.Unlock()
	var zero [16]byte
	if uuid != zero {
		if reason, ok := s.bannedUUIDs[uuid]; ok {
			return reason
		}
	}
	return s.bannedPlayers[strings.ToLower(strings.TrimSpace(name))]
}

func (s *Server) banList() []string {
	s.banMu.Lock()
	names := make([]string, 0, len(s.bannedPlayers))
	for name, reason := range s.bannedPlayers {
		if reason != "" {
			names = append(names, name+" ("+reason+")")
		} else {
			names = append(names, name)
		}
	}
	s.banMu.Unlock()
	sort.Strings(names)
	return names
}

// handleBanCommand 实现 /ban <玩家> [原因] 与 /pardon <玩家>。
func (s *Server) handleBanCommand(player *session, action, argument string) {
	s.banCommandMu.Lock()
	defer s.banCommandMu.Unlock()
	fields := strings.Fields(argument)
	if strings.ToLower(action) == "banlist" {
		names := s.banList()
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("封禁名单为空"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("封禁名单：" + strings.Join(names, ", ")))
		return
	}
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/ban <玩家> [原因] | /pardon <玩家> | /banlist"))
		return
	}
	name := strings.ToLower(strings.TrimSpace(fields[0]))
	if name == "" {
		player.tryWrite(protocol.EncodeSystemChat("玩家名不能为空"))
		return
	}
	if len(name) > maxBanNameLen {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("玩家名过长（最多 %d 字节）", maxBanNameLen)))
		return
	}
	reason := sanitizeBanIPReason(strings.Join(fields[1:], " "))
	switch strings.ToLower(action) {
	case "ban":
		s.banMu.Lock()
		if s.bannedPlayers == nil {
			s.bannedPlayers = make(map[string]string)
		}
		s.bannedPlayers[name] = reason
		s.banMu.Unlock()
		if err := s.saveBanList(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("封禁已应用，但保存失败：" + err.Error()))
		} else {
			message := "已封禁 " + name
			if reason != "" {
				message += "（原因：" + reason + "）"
			}
			player.tryWrite(protocol.EncodeSystemChat(message))
		}
		// 在线目标立即断开，避免只拦截下一次登录或因保存失败而继续在线。
		if target := s.findJoinedPlayer(name); target != nil {
			target.kickWithMessage("You are banned from this server!")
		}
	case "pardon":
		parsedUUID, isUUID := parseVanillaPlayerDatUUID(name)
		s.banMu.Lock()
		delete(s.bannedPlayers, name)
		if isUUID == nil {
			delete(s.bannedUUIDs, parsedUUID)
		}
		s.banMu.Unlock()
		if err := s.saveBanList(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("解除封禁已应用，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("已解除封禁 " + name))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/ban <玩家> [原因] | /pardon <玩家> | /banlist"))
	}
}

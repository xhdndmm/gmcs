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
const bannedPlayersFileName = "banned-players.json"

var (
	banSaveMu    sync.Mutex
	banCommandMu sync.Mutex
)

type diskBannedPlayers struct {
	Players []string `json:"players,omitempty"`
}

func (s *Server) bannedPlayersPath() string {
	return filepath.Join(s.config.WorldDir, bannedPlayersFileName)
}

func (s *Server) loadBanList() error {
	raw, err := os.ReadFile(s.bannedPlayersPath())
	if err != nil {
		if os.IsNotExist(err) {
			s.banMu.Lock()
			s.bannedPlayers = nil
			s.banMu.Unlock()
			return nil
		}
		return err
	}
	var disk diskBannedPlayers
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", bannedPlayersFileName, err)
	}
	players := make(map[string]struct{}, len(disk.Players))
	for _, name := range disk.Players {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" {
			players[name] = struct{}{}
		}
	}
	s.banMu.Lock()
	s.bannedPlayers = players
	s.banMu.Unlock()
	return nil
}

func (s *Server) saveBanList() error {
	banSaveMu.Lock()
	defer banSaveMu.Unlock()
	s.banMu.Lock()
	players := make([]string, 0, len(s.bannedPlayers))
	for name := range s.bannedPlayers {
		players = append(players, name)
	}
	s.banMu.Unlock()
	sort.Strings(players)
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
	if err := os.MkdirAll(s.config.WorldDir, 0o755); err != nil {
		return err
	}
	path := s.bannedPlayersPath()
	temp := path + ".tmp"
	if err := os.WriteFile(temp, raw, 0o644); err != nil {
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return err
	}
	return nil
}

func (s *Server) isBanned(name string) bool {
	s.banMu.Lock()
	defer s.banMu.Unlock()
	_, ok := s.bannedPlayers[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (s *Server) banList() []string {
	s.banMu.Lock()
	names := make([]string, 0, len(s.bannedPlayers))
	for name := range s.bannedPlayers {
		names = append(names, name)
	}
	s.banMu.Unlock()
	sort.Strings(names)
	return names
}

// handleBanCommand 实现 /ban <玩家> [原因] 与 /pardon <玩家>。
func (s *Server) handleBanCommand(player *session, action, argument string) {
	banCommandMu.Lock()
	defer banCommandMu.Unlock()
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
	switch strings.ToLower(action) {
	case "ban":
		s.banMu.Lock()
		if s.bannedPlayers == nil {
			s.bannedPlayers = make(map[string]struct{})
		}
		s.bannedPlayers[name] = struct{}{}
		s.banMu.Unlock()
		if err := s.saveBanList(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("封禁已应用，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("已封禁 " + name))
		// 在线目标立即断开，避免只拦截下一次登录。
		if target := s.findJoinedPlayer(name); target != nil {
			target.kickWithMessage("You are banned from this server!")
		}
	case "pardon":
		s.banMu.Lock()
		delete(s.bannedPlayers, name)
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

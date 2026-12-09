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

// whitelist.json 是 gmcs 的白名单状态（原版把白名单放在服务器根目录的
// whitelist.json；gmcs 放在世界目录，避免多世界共用同一配置）。
// 在线模式仍按玩家名匹配；UUID 与正版档案的额外校验尚未实现。
const whitelistFileName = "whitelist.json"

// whitelistSaveMu 串行化 whitelist.json 的临时文件/重命名。
var (
	whitelistSaveMu    sync.Mutex
	whitelistCommandMu sync.Mutex
)

type diskWhitelist struct {
	Enabled bool     `json:"enabled"`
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
			s.whitelistMu.Unlock()
			return nil
		}
		return err
	}
	var disk diskWhitelist
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", whitelistFileName, err)
	}
	players := make(map[string]struct{}, len(disk.Players))
	for _, name := range disk.Players {
		name = strings.ToLower(strings.TrimSpace(name))
		if name != "" {
			players[name] = struct{}{}
		}
	}
	s.whitelistMu.Lock()
	s.whitelistEnabled = disk.Enabled
	s.whitelistPlayers = players
	s.whitelistMu.Unlock()
	return nil
}

// saveWhitelist 原子写入白名单；空且关闭时删除旧文件。
func (s *Server) saveWhitelist() error {
	whitelistSaveMu.Lock()
	defer whitelistSaveMu.Unlock()
	s.whitelistMu.Lock()
	enabled := s.whitelistEnabled
	players := make([]string, 0, len(s.whitelistPlayers))
	for name := range s.whitelistPlayers {
		players = append(players, name)
	}
	s.whitelistMu.Unlock()
	sort.Strings(players)
	disk := diskWhitelist{Enabled: enabled, Players: players}
	if !enabled && len(players) == 0 {
		if err := os.Remove(s.whitelistPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(s.config.WorldDir, 0o755); err != nil {
		return err
	}
	path := s.whitelistPath()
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

func (s *Server) isWhitelisted(name string) bool {
	s.whitelistMu.Lock()
	defer s.whitelistMu.Unlock()
	if !s.whitelistEnabled {
		return true
	}
	_, ok := s.whitelistPlayers[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

func (s *Server) whitelistNames() []string {
	s.whitelistMu.Lock()
	names := make([]string, 0, len(s.whitelistPlayers))
	for name := range s.whitelistPlayers {
		names = append(names, name)
	}
	s.whitelistMu.Unlock()
	sort.Strings(names)
	return names
}

// handleWhitelistCommand 实现 /whitelist on|off|add|remove|list|reload。
func (s *Server) handleWhitelistCommand(player *session, argument string) {
	whitelistCommandMu.Lock()
	defer whitelistCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/whitelist on|off|add <玩家>|remove <玩家>|list|reload"))
		return
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "on", "off":
		s.whitelistMu.Lock()
		s.whitelistEnabled = action == "on"
		s.whitelistMu.Unlock()
		if err := s.saveWhitelist(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("白名单已修改，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("白名单已" + map[bool]string{true: "开启", false: "关闭"}[action == "on"]))
	case "add", "remove":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/whitelist " + action + " <玩家>"))
			return
		}
		name := strings.ToLower(strings.TrimSpace(fields[1]))
		if name == "" {
			player.tryWrite(protocol.EncodeSystemChat("玩家名不能为空"))
			return
		}
		s.whitelistMu.Lock()
		if s.whitelistPlayers == nil {
			s.whitelistPlayers = make(map[string]struct{})
		}
		if action == "add" {
			s.whitelistPlayers[name] = struct{}{}
		} else {
			delete(s.whitelistPlayers, name)
		}
		s.whitelistMu.Unlock()
		if err := s.saveWhitelist(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("白名单已修改，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("白名单已" + map[bool]string{true: "添加", false: "移除"}[action == "add"] + " " + name))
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

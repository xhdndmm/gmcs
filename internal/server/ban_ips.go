//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/protocol"
)

const bannedIPsFileName = "banned-ips.json"

var banIPSaveMu sync.Mutex

type diskBannedIP struct {
	IP     string `json:"ip"`
	Reason string `json:"reason,omitempty"`
}

type diskBannedIPs struct {
	Players []diskBannedIP `json:"ips,omitempty"`
}

func (s *Server) bannedIPsPath() string {
	return filepath.Join(s.config.WorldDir, bannedIPsFileName)
}

func (s *Server) loadBanIPs() error {
	raw, err := os.ReadFile(s.bannedIPsPath())
	if err != nil {
		if os.IsNotExist(err) {
			s.banIPMu.Lock()
			s.bannedIPs = nil
			s.banIPMu.Unlock()
			return nil
		}
		return err
	}
	var disk diskBannedIPs
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", bannedIPsFileName, err)
	}
	ips := make(map[string]string, len(disk.Players))
	for _, entry := range disk.Players {
		ip := normalizeIP(entry.IP)
		if ip != "" {
			ips[ip] = entry.Reason
		}
	}
	s.banIPMu.Lock()
	s.bannedIPs = ips
	s.banIPMu.Unlock()
	return nil
}

func (s *Server) saveBanIPs() error {
	banIPSaveMu.Lock()
	defer banIPSaveMu.Unlock()
	s.banIPMu.Lock()
	entries := make([]diskBannedIP, 0, len(s.bannedIPs))
	for ip, reason := range s.bannedIPs {
		entries = append(entries, diskBannedIP{IP: ip, Reason: reason})
	}
	s.banIPMu.Unlock()
	sort.Slice(entries, func(i, j int) bool { return entries[i].IP < entries[j].IP })
	if len(entries) == 0 {
		if err := os.Remove(s.bannedIPsPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(diskBannedIPs{Players: entries}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFile(s.bannedIPsPath(), raw, 0o644)
}

func normalizeIP(value string) string {
	value = strings.TrimSpace(value)
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = host
	}
	return strings.ToLower(value)
}

func (s *Server) isIPBanned(ip string) bool {
	ip = normalizeIP(ip)
	if ip == "" {
		return false
	}
	s.banIPMu.Lock()
	_, ok := s.bannedIPs[ip]
	s.banIPMu.Unlock()
	return ok
}

func (s *Server) ipBanReason(ip string) string {
	s.banIPMu.Lock()
	reason := s.bannedIPs[normalizeIP(ip)]
	s.banIPMu.Unlock()
	return reason
}

// handleBanIPCommand 实现 /ban-ip <IP|在线玩家> [原因] 与 /pardon-ip <IP>。
func (s *Server) handleBanIPCommand(player *session, action, argument string) {
	s.banCommandMu.Lock()
	defer s.banCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/ban-ip <IP|玩家> [原因] | /pardon-ip <IP>"))
		return
	}
	ip := normalizeIP(fields[0])
	if target := s.findJoinedPlayer(fields[0]); target != nil {
		ip = remoteIP(target.conn)
	}
	if ip == "" {
		player.tryWrite(protocol.EncodeSystemChat("IP 无效"))
		return
	}
	reason := strings.TrimSpace(strings.Join(fields[1:], " "))
	switch strings.ToLower(action) {
	case "ban-ip":
		s.banIPMu.Lock()
		if s.bannedIPs == nil {
			s.bannedIPs = make(map[string]string)
		}
		s.bannedIPs[ip] = reason
		s.banIPMu.Unlock()
		if err := s.saveBanIPs(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("IP 封禁已应用，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("已封禁 IP " + ip))
		for _, victim := range s.playerSnapshot() {
			if victim != nil && remoteIP(victim.conn) == ip {
				victim.kickWithMessage("You are banned from this server!")
			}
		}
	case "pardon-ip":
		s.banIPMu.Lock()
		delete(s.bannedIPs, ip)
		s.banIPMu.Unlock()
		if err := s.saveBanIPs(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("IP 解封已应用，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("已解除 IP 封禁 " + ip))
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/ban-ip <IP|玩家> [原因] | /pardon-ip <IP>"))
	}
}

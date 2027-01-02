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

const (
	bannedIPsFileName     = "banned-ips.json"
	maxBannedIPsFileBytes = 4 << 20
	maxBannedIPsEntries   = 10000
	maxBanIPReasonLen     = 256
)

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

func sanitizeBanIPReason(reason string) string {
	var b strings.Builder
	b.Grow(len(reason))
	for _, r := range strings.TrimSpace(reason) {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if b.Len()+len(string(r)) > maxBanIPReasonLen {
			break
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

func (s *Server) loadBanIPs() error {
	if s == nil {
		return nil
	}
	raw, err := readRegularFileLimited(s.bannedIPsPath(), maxBannedIPsFileBytes)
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
	if len(disk.Players) > maxBannedIPsEntries {
		return fmt.Errorf("%s 条目过多（%d > %d）", bannedIPsFileName, len(disk.Players), maxBannedIPsEntries)
	}
	ips := make(map[string]string, len(disk.Players))
	for _, entry := range disk.Players {
		ip := normalizeIP(entry.IP)
		if ip != "" {
			ips[ip] = sanitizeBanIPReason(entry.Reason)
		}
	}
	s.banIPMu.Lock()
	s.bannedIPs = ips
	s.banIPMu.Unlock()
	return nil
}

func (s *Server) saveBanIPs() error {
	if s == nil {
		return nil
	}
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
	return writeAtomicFile(s.bannedIPsPath(), raw, 0o600)
}

func normalizeIP(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(value); err == nil {
		value = strings.TrimSpace(host)
	}
	value = strings.Trim(value, "[]")
	if strings.Contains(value, "/") {
		if _, ipNet, err := net.ParseCIDR(value); err == nil && ipNet != nil {
			return strings.ToLower(ipNet.String())
		}
		return ""
	}
	parsed := net.ParseIP(value)
	if parsed == nil {
		return ""
	}
	return strings.ToLower(parsed.String())
}

func ipMatchesBanKey(candidateIP net.IP, key string) bool {
	if candidateIP == nil || key == "" {
		return false
	}
	if strings.Contains(key, "/") {
		_, ipNet, err := net.ParseCIDR(key)
		return err == nil && ipNet != nil && ipNet.Contains(candidateIP)
	}
	keyIP := net.ParseIP(key)
	return keyIP != nil && keyIP.Equal(candidateIP)
}

func (s *Server) isIPBanned(ip string) bool {
	if s == nil {
		return false
	}
	ip = normalizeIP(ip)
	if ip == "" {
		return false
	}
	parsed := net.ParseIP(ip)
	s.banIPMu.Lock()
	defer s.banIPMu.Unlock()
	if _, ok := s.bannedIPs[ip]; ok {
		return true
	}
	if parsed != nil {
		for key := range s.bannedIPs {
			if strings.Contains(key, "/") && ipMatchesBanKey(parsed, key) {
				return true
			}
		}
	}
	return false
}

func (s *Server) ipBanReason(ip string) string {
	if s == nil {
		return ""
	}
	ip = normalizeIP(ip)
	if ip == "" {
		return ""
	}
	parsed := net.ParseIP(ip)
	s.banIPMu.Lock()
	defer s.banIPMu.Unlock()
	if reason, ok := s.bannedIPs[ip]; ok {
		return reason
	}
	if parsed != nil {
		for key, reason := range s.bannedIPs {
			if strings.Contains(key, "/") && ipMatchesBanKey(parsed, key) {
				return reason
			}
		}
	}
	return ""
}

// handleBanIPCommand 实现 /ban-ip <IP|CIDR|在线玩家> [原因] 与 /pardon-ip <IP|CIDR>。
func (s *Server) handleBanIPCommand(player *session, action, argument string) {
	if s == nil || player == nil {
		return
	}
	s.banCommandMu.Lock()
	defer s.banCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/ban-ip <IP|玩家> [原因] | /pardon-ip <IP>"))
		return
	}
	ip := normalizeIP(fields[0])
	if target := s.findJoinedPlayer(fields[0]); target != nil {
		ip = normalizeIP(target.clientIP())
	}
	if ip == "" {
		player.tryWrite(protocol.EncodeSystemChat("IP 无效"))
		return
	}
	reason := sanitizeBanIPReason(strings.Join(fields[1:], " "))
	switch strings.ToLower(action) {
	case "ban-ip":
		s.banIPMu.Lock()
		if s.bannedIPs == nil {
			s.bannedIPs = make(map[string]string)
		}
		if _, exists := s.bannedIPs[ip]; !exists && len(s.bannedIPs) >= maxBannedIPsEntries {
			s.banIPMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("IP 封禁列表已满"))
			return
		}
		s.bannedIPs[ip] = reason
		s.banIPMu.Unlock()
		if err := s.saveBanIPs(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("IP 封禁已应用，但保存失败：" + err.Error()))
		} else {
			player.tryWrite(protocol.EncodeSystemChat("已封禁 IP " + ip))
		}
		for _, victim := range s.playerSnapshot() {
			if victim == nil {
				continue
			}
			vip := normalizeIP(victim.clientIP())
			if vip == "" {
				continue
			}
			if vip == ip || (strings.Contains(ip, "/") && ipMatchesBanKey(net.ParseIP(vip), ip)) {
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

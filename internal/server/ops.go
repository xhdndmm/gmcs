//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/config"

	"gmcs/internal/protocol"
)

// ops.json 是 /op 运行时的管理员名单。存在时优先于 gmcs.json 的 ops，
// 避免 /deop 后重启又从未修改的配置文件恢复权限。
const (
	opsFileName     = "ops.json"
	maxOpsFileBytes = 1 << 20 // 1 MiB
	maxOpsEntries   = 4096
)

var (
	opsSaveMu    sync.Mutex
	opsCommandMu sync.Mutex
)

type diskOps struct {
	Ops []string `json:"ops,omitempty"`
}

func isValidOpName(name string) bool {
	if name == "" || len(name) > 64 {
		return false
	}
	for _, r := range name {
		if r == ':' || r <= ' ' || r == 0x7f {
			return false
		}
	}
	return true
}

func (s *Server) opsPath() string {
	return filepath.Join(s.config.WorldDir, opsFileName)
}

func (s *Server) loadOps() error {
	if s == nil || s.config.WorldDir == "" {
		return nil
	}
	raw, err := readRegularFileLimited(s.opsPath(), maxOpsFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var disk diskOps
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", opsFileName, err)
	}
	ops := make([]string, 0, min(len(disk.Ops), maxOpsEntries))
	seen := make(map[string]struct{}, min(len(disk.Ops), maxOpsEntries))
	for _, entry := range disk.Ops {
		if len(ops) >= maxOpsEntries {
			break
		}
		entry = r1809TrimSpaceASCII(entry)
		if entry == "" {
			continue
		}
		entryName, level := splitOpEntry(entry)
		if !isValidOpName(entryName) {
			continue
		}
		key := r1809LowerASCII(entryName)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		level = min(max(level, 1), 4)
		if level == 4 {
			ops = append(ops, entryName)
		} else {
			ops = append(ops, entryName+":"+strconv.Itoa(level))
		}
	}
	s.opsMu.Lock()
	s.config.Ops = config.StringList(ops)
	s.opsMu.Unlock()
	return nil
}

func (s *Server) saveOps() error {
	if s == nil || s.config.WorldDir == "" {
		return nil
	}
	s.opsSaveMu.Lock()
	defer s.opsSaveMu.Unlock()
	s.opsMu.Lock()
	ops := append([]string(nil), s.config.Ops...)
	s.opsMu.Unlock()
	slices.SortFunc(ops, func(a, b string) int {
		left, _ := splitOpEntry(a)
		right, _ := splitOpEntry(b)
		return cmp.Compare(r1809LowerASCII(left), r1809LowerASCII(right))
	})
	// 空名单也要写文件：ops.json 是权威覆盖，避免 /deop 后重启又从
	// 未修改的 gmcs.json ops 恢复权限。
	raw, err := json.MarshalIndent(diskOps{Ops: ops}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFile(s.opsPath(), raw, 0o600)
}

// setOpLevel 替换同名项并写入 ops.json；调用方应持有 opsCommandMu。
func (s *Server) setOpLevel(name string, level int) error {
	if s == nil {
		return fmt.Errorf("server is nil")
	}
	name = strings.TrimSpace(name)
	if !isValidOpName(name) {
		return fmt.Errorf("无效的管理员名称")
	}
	if level < 1 || level > 4 {
		return fmt.Errorf("管理员等级必须是 1–4")
	}
	s.opsMu.Lock()
	filtered := make(config.StringList, 0, len(s.config.Ops)+1)
	for _, entry := range s.config.Ops {
		entryName, _ := splitOpEntry(entry)
		if entryName == "" || !strings.EqualFold(entryName, name) {
			filtered = append(filtered, entry)
		}
	}
	if len(filtered) >= maxOpsEntries {
		s.opsMu.Unlock()
		return fmt.Errorf("管理员名单已达上限（%d）", maxOpsEntries)
	}
	if level == 4 {
		filtered = append(filtered, name)
	} else {
		filtered = append(filtered, name+":"+strconv.Itoa(level))
	}
	s.config.Ops = filtered
	s.opsMu.Unlock()
	return s.saveOps()
}

// removeOpLevel 移除同名项并写入 ops.json；调用方应持有 opsCommandMu。
func (s *Server) removeOpLevel(name string) error {
	if s == nil {
		return fmt.Errorf("server is nil")
	}
	s.opsMu.Lock()
	filtered := make(config.StringList, 0, len(s.config.Ops))
	for _, entry := range s.config.Ops {
		entryName, _ := splitOpEntry(entry)
		if entryName == "" || !strings.EqualFold(entryName, name) {
			filtered = append(filtered, entry)
		}
	}
	s.config.Ops = filtered
	s.opsMu.Unlock()
	return s.saveOps()
}

// playerPermissionLevelEvent 返回权限等级对应的 Entity Event 状态
// （原版 PlayerList.sendPlayerPermissionLevel：24..28 对应等级 0..4）。
// 超出 0–4 的等级夹取到边界值。
func playerPermissionLevelEvent(level int) uint8 {
	return uint8(24 + min(max(level, 0), 4))
}

// sendPlayerPermissionLevel 向同名且已进入世界的在线玩家下发权限等级变更。
// 客户端依赖该 Entity Event 更新 LocalPlayer.permissionLevel（F3+F4 切换
// 游戏模式与命令树显示）；未进入世界的玩家不必发送——其登录流程会按当时
// 的名单下发。
func (s *Server) sendPlayerPermissionLevel(name string, level int) {
	if s == nil {
		return
	}
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() || !strings.EqualFold(player.name, name) {
			continue
		}
		player.tryWrite(protocol.EncodeEntityEvent(player.entityID, playerPermissionLevelEvent(level)))
	}
}

// callerOpLevel 返回命令执行者的权限等级（控制台/systemLevel==0 返回 4）。
func (s *Server) callerOpLevel(player *session) int {
	if s == nil || player == nil {
		return 0
	}
	if player.system {
		if player.systemLevel > 0 {
			return min(player.systemLevel, 4)
		}
		return 4
	}
	return s.opLevel(player.name)
}

// handleOpCommand 实现 /op <玩家> [等级] 与 /deop <玩家>。
func (s *Server) handleOpCommand(player *session, action, argument string) {
	if s == nil || player == nil {
		return
	}
	s.opsCommandMu.Lock()
	defer s.opsCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) < 1 || len(fields) > 2 || (strings.EqualFold(action, "deop") && len(fields) != 1) {
		player.tryWrite(protocol.EncodeSystemChat("用法：/op <玩家> [等级 1-4] | /deop <玩家>"))
		return
	}
	name := strings.TrimSpace(fields[0])
	if !isValidOpName(name) {
		player.tryWrite(protocol.EncodeSystemChat("玩家名无效"))
		return
	}
	callerLevel := s.callerOpLevel(player)
	targetLevel := s.opLevel(name)
	if strings.EqualFold(action, "op") {
		level := min(4, callerLevel)
		if len(fields) == 2 {
			parsed, err := strconv.Atoi(fields[1])
			if err != nil || parsed < 1 || parsed > 4 {
				player.tryWrite(protocol.EncodeSystemChat("等级必须是 1–4"))
				return
			}
			level = parsed
		}
		if level < 1 || level > callerLevel {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("权限不足：不能授予高于自身等级（%d）的管理员权限", callerLevel)))
			return
		}
		if targetLevel > callerLevel {
			player.tryWrite(protocol.EncodeSystemChat("权限不足：不能修改高于自身等级的管理员"))
			return
		}
		if err := s.setOpLevel(name, level); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("管理员名单已修改，但保存失败：" + err.Error()))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 设为管理员（等级 %d）", name, level)))
		s.sendPlayerPermissionLevel(name, level)
		return
	}
	if targetLevel > callerLevel {
		player.tryWrite(protocol.EncodeSystemChat("权限不足：不能撤销高于自身等级的管理员"))
		return
	}
	if err := s.removeOpLevel(name); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("管理员名单已修改，但保存失败：" + err.Error()))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat("已移除管理员 " + name))
	s.sendPlayerPermissionLevel(name, 0)
}

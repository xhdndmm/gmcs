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
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/config"

	"gmcs/internal/protocol"
)

// ops.json 是 /op 运行时的管理员名单。存在时优先于 gmcs.json 的 ops，
// 避免 /deop 后重启又从未修改的配置文件恢复权限。
const opsFileName = "ops.json"

var (
	opsSaveMu    sync.Mutex
	opsCommandMu sync.Mutex
)

type diskOps struct {
	Ops []string `json:"ops,omitempty"`
}

func (s *Server) opsPath() string {
	return filepath.Join(s.config.WorldDir, opsFileName)
}

func (s *Server) loadOps() error {
	raw, err := os.ReadFile(s.opsPath())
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
	ops := make([]string, 0, len(disk.Ops))
	for _, entry := range disk.Ops {
		entry = strings.TrimSpace(entry)
		if entry != "" {
			ops = append(ops, entry)
		}
	}
	s.opsMu.Lock()
	s.config.Ops = config.StringList(ops)
	s.opsMu.Unlock()
	return nil
}

func (s *Server) saveOps() error {
	opsSaveMu.Lock()
	defer opsSaveMu.Unlock()
	s.opsMu.Lock()
	ops := append([]string(nil), s.config.Ops...)
	s.opsMu.Unlock()
	sort.Slice(ops, func(i, j int) bool {
		left, _ := splitOpEntry(ops[i])
		right, _ := splitOpEntry(ops[j])
		return strings.ToLower(left) < strings.ToLower(right)
	})
	// 空名单也要写文件：ops.json 是权威覆盖，避免 /deop 后重启又从
	// 未修改的 gmcs.json ops 恢复权限。
	raw, err := json.MarshalIndent(diskOps{Ops: ops}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := os.MkdirAll(s.config.WorldDir, 0o755); err != nil {
		return err
	}
	path := s.opsPath()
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

// handleOpCommand 实现 /op <玩家> [等级] 与 /deop <玩家>。
func (s *Server) handleOpCommand(player *session, action, argument string) {
	opsCommandMu.Lock()
	defer opsCommandMu.Unlock()
	fields := strings.Fields(argument)
	if len(fields) < 1 || len(fields) > 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/op <玩家> [等级 1-4] | /deop <玩家>"))
		return
	}
	name := strings.TrimSpace(fields[0])
	if name == "" {
		player.tryWrite(protocol.EncodeSystemChat("玩家名不能为空"))
		return
	}
	level := 4
	if strings.EqualFold(action, "op") && len(fields) == 2 {
		parsed, err := strconv.Atoi(fields[1])
		if err != nil || parsed < 1 || parsed > 4 {
			player.tryWrite(protocol.EncodeSystemChat("等级必须是 1–4"))
			return
		}
		level = parsed
	}
	s.opsMu.Lock()
	filtered := make(config.StringList, 0, len(s.config.Ops))
	for _, entry := range s.config.Ops {
		entryName, _ := splitOpEntry(entry)
		if entryName == "" || !strings.EqualFold(entryName, name) {
			filtered = append(filtered, entry)
		}
	}
	if strings.EqualFold(action, "op") {
		if level == 4 {
			filtered = append(filtered, name)
		} else {
			filtered = append(filtered, name+":"+strconv.Itoa(level))
		}
	}
	s.config.Ops = filtered
	s.opsMu.Unlock()
	if err := s.saveOps(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("管理员名单已修改，但保存失败：" + err.Error()))
		return
	}
	if strings.EqualFold(action, "op") {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %s 设为管理员（等级 %d）", name, level)))
	} else {
		player.tryWrite(protocol.EncodeSystemChat("已移除管理员 " + name))
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
)

// command_state.json 持久化 /tag 与 /scoreboard 的进程内状态。
// 原版把标签/记分板存进 level.dat/scoreboard.dat；gmcs 的世界数据目录
// 已有 players.json/entities.json，因此使用独立 JSON 文件，避免污染 Anvil。
const commandStateFileName = "command_state.json"

type diskCommandObjective struct {
	Name     string `json:"name"`
	Criteria string `json:"criteria"`
	Display  string `json:"display"`
}

type diskCommandState struct {
	Objectives []diskCommandObjective      `json:"objectives,omitempty"`
	Scores     map[string]map[string]int32 `json:"scores,omitempty"`
	Tags       map[string][]string         `json:"tags,omitempty"`
	Display    map[string]string           `json:"display,omitempty"`
}

func (s *Server) commandStatePath() string {
	return filepath.Join(s.config.WorldDir, commandStateFileName)
}

// saveCommandState 原子写入标签与记分板。命令状态为空时不创建文件。
func (s *Server) saveCommandState() error {
	disk := diskCommandState{
		Scores:  make(map[string]map[string]int32),
		Tags:    make(map[string][]string),
		Display: make(map[string]string),
	}
	s.scoreboardMu.Lock()
	for _, objective := range s.objectives {
		if objective == nil {
			continue
		}
		disk.Objectives = append(disk.Objectives, diskCommandObjective{
			Name: objective.name, Criteria: objective.criteria, Display: objective.display,
		})
	}
	for objective, scores := range s.scores {
		if len(scores) == 0 {
			continue
		}
		copyScores := make(map[string]int32, len(scores))
		for owner, score := range scores {
			copyScores[owner] = score
		}
		disk.Scores[objective] = copyScores
	}
	for slot, objective := range s.scoreboardDisplay {
		if objective != "" {
			disk.Display[slot] = objective
		}
	}
	s.scoreboardMu.Unlock()
	s.tagMu.Lock()
	for uuid, tags := range s.entityTags {
		if len(tags) == 0 {
			continue
		}
		disk.Tags[hex.EncodeToString(uuid[:])] = append([]string(nil), tags...)
	}
	s.tagMu.Unlock()
	if len(disk.Objectives) == 0 && len(disk.Scores) == 0 && len(disk.Tags) == 0 {
		return nil
	}
	raw, err := json.Marshal(disk)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.config.WorldDir, 0o755); err != nil {
		return err
	}
	path := s.commandStatePath()
	temp, err := os.CreateTemp(s.config.WorldDir, commandStateFileName+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return err
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return err
	}
	return os.Rename(tempName, path)
}

// loadCommandState 恢复标签与记分板；文件不存在/损坏时忽略并保留空状态。
func (s *Server) loadCommandState() error {
	raw, err := os.ReadFile(s.commandStatePath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var disk diskCommandState
	if err := json.Unmarshal(raw, &disk); err != nil {
		return err
	}
	s.scoreboardMu.Lock()
	if s.objectives == nil {
		s.objectives = make(map[string]*scoreboardObjective)
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	for _, objective := range disk.Objectives {
		if objective.Name == "" {
			continue
		}
		s.objectives[objective.Name] = &scoreboardObjective{
			name: objective.Name, criteria: objective.Criteria, display: objective.Display,
		}
	}
	for objective, scores := range disk.Scores {
		if s.scores[objective] == nil {
			s.scores[objective] = make(map[string]int32)
		}
		for owner, score := range scores {
			s.scores[objective][owner] = score
		}
	}
	s.scoreboardDisplay = make(map[string]string, len(disk.Display))
	for slot, objective := range disk.Display {
		if objective != "" {
			s.scoreboardDisplay[slot] = objective
		}
	}
	s.scoreboardMu.Unlock()
	s.tagMu.Lock()
	if s.entityTags == nil {
		s.entityTags = make(map[[16]byte][]string)
	}
	for encoded, tags := range disk.Tags {
		decoded, err := hex.DecodeString(encoded)
		if err != nil || len(decoded) != 16 {
			continue
		}
		var uuid [16]byte
		copy(uuid[:], decoded)
		s.entityTags[uuid] = append([]string(nil), tags...)
	}
	s.tagMu.Unlock()
	return nil
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// command_state.json 持久化 /tag、/scoreboard 与 /team 的状态。
// 原版把标签/记分板存进 level.dat/scoreboard.dat；gmcs 的世界数据目录
// 已有 players.json/entities.json，因此使用独立 JSON 文件，避免污染 Anvil。
const commandStateFileName = "command_state.json"

// commandStateSaveMu 串行化 command_state.json 的写入（自动保存与关闭路径
// 可能并发调用；快照在各自锁内完成，文件替换必须互斥）。
var commandStateSaveMu sync.Mutex

type diskCommandObjective struct {
	Name       string `json:"name"`
	Criteria   string `json:"criteria"`
	Display    string `json:"display"`
	RenderType int32  `json:"render_type,omitempty"`
}

type diskCommandTeam struct {
	Name                   string   `json:"name"`
	Display                string   `json:"display,omitempty"`
	Prefix                 string   `json:"prefix,omitempty"`
	Suffix                 string   `json:"suffix,omitempty"`
	Color                  int32    `json:"color,omitempty"`
	Options                byte     `json:"options,omitempty"`
	NametagVisibility      byte     `json:"nametag_visibility,omitempty"`
	DeathMessageVisibility byte     `json:"death_message_visibility,omitempty"`
	CollisionRule          byte     `json:"collision_rule,omitempty"`
	Members                []string `json:"members,omitempty"`
}

type diskCommandState struct {
	Objectives []diskCommandObjective      `json:"objectives,omitempty"`
	Scores     map[string]map[string]int32 `json:"scores,omitempty"`
	Tags       map[string][]string         `json:"tags,omitempty"`
	Display    map[string]string           `json:"display,omitempty"`
	Teams      []diskCommandTeam           `json:"teams,omitempty"`
}

func (s *Server) commandStatePath() string {
	return filepath.Join(s.config.WorldDir, commandStateFileName)
}

// saveCommandState 原子写入标签、记分板与队伍。命令状态为空时删除旧文件。
func (s *Server) saveCommandState() error {
	commandStateSaveMu.Lock()
	defer commandStateSaveMu.Unlock()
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
			Name: objective.name, Criteria: objective.criteria,
			Display: objective.display, RenderType: objective.renderType,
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
	for _, team := range s.teams {
		if team == nil {
			continue
		}
		disk.Teams = append(disk.Teams, diskCommandTeam{
			Name:                   team.name,
			Display:                team.display,
			Prefix:                 team.prefix,
			Suffix:                 team.suffix,
			Color:                  team.color,
			Options:                team.options,
			NametagVisibility:      team.nametagVisibility,
			DeathMessageVisibility: team.deathMessageVisibility,
			CollisionRule:          team.collisionRule,
			Members:                team.memberNames(),
		})
	}
	s.scoreboardMu.Unlock()
	sort.Slice(disk.Teams, func(i, j int) bool { return disk.Teams[i].Name < disk.Teams[j].Name })
	s.tagMu.Lock()
	for uuid, tags := range s.entityTags {
		if len(tags) == 0 {
			continue
		}
		disk.Tags[hex.EncodeToString(uuid[:])] = append([]string(nil), tags...)
	}
	s.tagMu.Unlock()
	if len(disk.Objectives) == 0 && len(disk.Scores) == 0 && len(disk.Tags) == 0 && len(disk.Teams) == 0 {
		// 删除全部记分板/队伍后不能留下旧文件，否则重启会“复活”已删除状态。
		if err := os.Remove(s.commandStatePath()); err != nil && !os.IsNotExist(err) {
			return err
		}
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

// loadCommandState 恢复标签、记分板与队伍；文件不存在/损坏时忽略并保留空状态。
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
			name: objective.Name, criteria: objective.Criteria,
			display: objective.Display, renderType: objective.RenderType,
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
	if s.teams == nil {
		s.teams = make(map[string]*scoreboardTeam)
	}
	for _, saved := range disk.Teams {
		if saved.Name == "" {
			continue
		}
		team := newScoreboardTeam(saved.Name)
		if saved.Display != "" {
			team.display = saved.Display
		}
		team.prefix = saved.Prefix
		team.suffix = saved.Suffix
		team.color = saved.Color
		team.options = saved.Options
		team.nametagVisibility = saved.NametagVisibility
		team.deathMessageVisibility = saved.DeathMessageVisibility
		team.collisionRule = saved.CollisionRule
		for _, member := range saved.Members {
			if member != "" {
				team.members[member] = struct{}{}
			}
		}
		s.teams[team.name] = team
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

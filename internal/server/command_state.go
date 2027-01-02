//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
)

// command_state.json 持久化 /tag、/scoreboard、/team 与 /bossbar 的状态。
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

type diskCommandBossBar struct {
	ID      string            `json:"id"`
	UUID    string            `json:"uuid"`
	Title   string            `json:"title"` // 网络 NBT 组件的 base64
	Value   int32             `json:"value"`
	Max     int32             `json:"max"`
	Color   int32             `json:"color"`
	Overlay int32             `json:"overlay"`
	Visible bool              `json:"visible"`
	Players map[string]string `json:"players,omitempty"` // UUID hex -> 玩家名
}

type diskScheduledFunction struct {
	DueTick  int64  `json:"due_tick"`
	Target   string `json:"target"`
	Executor string `json:"executor,omitempty"`
}

type diskCommandState struct {
	Objectives []diskCommandObjective      `json:"objectives,omitempty"`
	Scores     map[string]map[string]int32 `json:"scores,omitempty"`
	Tags       map[string][]string         `json:"tags,omitempty"`
	Display    map[string]string           `json:"display,omitempty"`
	Teams      []diskCommandTeam           `json:"teams,omitempty"`
	BossBars   []diskCommandBossBar        `json:"boss_bars,omitempty"`
	// EntityData 保存 /data 写入的任意实体自定义字段（UUID hex -> 顶层键 -> SNBT）。
	EntityData         map[string]map[string]string `json:"entity_data,omitempty"`
	ScheduledFunctions []diskScheduledFunction      `json:"scheduled_functions,omitempty"`
}

func (s *Server) commandStatePath() string {
	return filepath.Join(s.config.WorldDir, commandStateFileName)
}

// saveCommandState 原子写入标签、记分板、队伍与 Boss 条。命令状态为空时删除旧文件。
func (s *Server) saveCommandState() error {
	commandStateSaveMu.Lock()
	defer commandStateSaveMu.Unlock()
	var disk diskCommandState
	s.scoreboardMu.Lock()
	if len(s.objectives) > 0 {
		disk.Objectives = make([]diskCommandObjective, 0, len(s.objectives))
		for _, objective := range s.objectives {
			if objective == nil {
				continue
			}
			disk.Objectives = append(disk.Objectives, diskCommandObjective{
				Name: objective.name, Criteria: objective.criteria,
				Display: objective.display, RenderType: objective.renderType,
			})
		}
	}
	if len(s.scores) > 0 {
		disk.Scores = make(map[string]map[string]int32, len(s.scores))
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
	}
	if len(s.scoreboardDisplay) > 0 {
		disk.Display = make(map[string]string, len(s.scoreboardDisplay))
		for slot, objective := range s.scoreboardDisplay {
			if objective != "" {
				disk.Display[slot] = objective
			}
		}
	}
	if len(s.teams) > 0 {
		disk.Teams = make([]diskCommandTeam, 0, len(s.teams))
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
	}
	s.scoreboardMu.Unlock()
	if len(disk.Teams) > 1 {
		slices.SortFunc(disk.Teams, func(a, b diskCommandTeam) int {
			return cmp.Compare(a.Name, b.Name)
		})
	}
	s.tagMu.Lock()
	if len(s.entityTags) > 0 {
		disk.Tags = make(map[string][]string, len(s.entityTags))
		for uuid, tags := range s.entityTags {
			if len(tags) == 0 {
				continue
			}
			disk.Tags[r1810Hex16(uuid)] = append([]string(nil), tags...)
		}
	}
	s.tagMu.Unlock()
	s.entityDataMu.Lock()
	if len(s.entityCustomData) > 0 {
		disk.EntityData = make(map[string]map[string]string, len(s.entityCustomData))
		for uuid, fields := range s.entityCustomData {
			if len(fields) == 0 {
				continue
			}
			copyFields := make(map[string]string, len(fields))
			for key, value := range fields {
				copyFields[key] = value
			}
			disk.EntityData[uuid] = copyFields
		}
	}
	s.entityDataMu.Unlock()
	s.customBossMu.Lock()
	if len(s.customBossBars) > 0 {
		disk.BossBars = make([]diskCommandBossBar, 0, len(s.customBossBars))
		for _, bar := range s.customBossBars {
			if bar == nil {
				continue
			}
			players := make(map[string]string, len(bar.players))
			for uuid, name := range bar.players {
				players[r1810Hex16(uuid)] = name
			}
			disk.BossBars = append(disk.BossBars, diskCommandBossBar{
				ID: bar.id, UUID: r1810Hex16(bar.uuid),
				Title: base64.StdEncoding.EncodeToString(bar.titleNBT),
				Value: bar.value, Max: bar.max, Color: bar.color, Overlay: bar.overlay,
				Visible: bar.visible, Players: players,
			})
		}
	}
	s.customBossMu.Unlock()
	if len(disk.BossBars) > 1 {
		slices.SortFunc(disk.BossBars, func(a, b diskCommandBossBar) int {
			return cmp.Compare(a.ID, b.ID)
		})
	}
	s.scheduledMu.Lock()
	if len(s.scheduledFunctions) > 0 {
		disk.ScheduledFunctions = make([]diskScheduledFunction, 0, len(s.scheduledFunctions))
		for _, item := range s.scheduledFunctions {
			if item.target == "" {
				continue
			}
			disk.ScheduledFunctions = append(disk.ScheduledFunctions, diskScheduledFunction{
				DueTick:  item.dueTick,
				Target:   item.target,
				Executor: item.executor,
			})
		}
	}
	s.scheduledMu.Unlock()
	if len(disk.ScheduledFunctions) > 1 {
		slices.SortFunc(disk.ScheduledFunctions, func(a, b diskScheduledFunction) int {
			if c := cmp.Compare(a.DueTick, b.DueTick); c != 0 {
				return c
			}
			return cmp.Compare(a.Target, b.Target)
		})
	}
	empty := len(disk.Objectives) == 0 && len(disk.Scores) == 0 && len(disk.Tags) == 0 &&
		len(disk.Teams) == 0 && len(disk.BossBars) == 0 && len(disk.EntityData) == 0 &&
		len(disk.ScheduledFunctions) == 0
	if empty {
		// 删除全部记分板/队伍后不能留下旧文件，否则重启会“复活”已删除状态。
		if err := os.Remove(s.commandStatePath()); err != nil && !os.IsNotExist(err) {
			return err
		}
	} else {
		raw, err := json.Marshal(disk)
		if err != nil {
			return err
		}
		if err := writeAtomicFile(s.commandStatePath(), raw, 0o644); err != nil {
			return err
		}
	}
	// 同步镜像原版 scoreboard.dat（失败返回错误，JSON 主存储已写入）。
	return s.saveVanillaScoreboardDat()
}

const (
	maxCommandStateFileSize   int64 = 64 << 20
	maxCommandBossBarTitleLen       = 64 << 10
)

// loadCommandState 恢复标签、记分板、队伍与 Boss 条；文件不存在/损坏时忽略并保留空状态。
func (s *Server) loadCommandState() error {
	raw, err := readRegularFileBounded(s.commandStatePath(), maxCommandStateFileSize)
	if err != nil {
		if os.IsNotExist(err) {
			// 兼容原版存档：没有 command_state.json 时读取 scoreboard.dat 与 level.dat 的 CustomBossEvents。
			if datErr := s.loadVanillaScoreboardDat(); datErr != nil && !os.IsNotExist(datErr) {
				return datErr
			}
			if bossErr := s.loadVanillaCustomBossEventsFromLevelDat(); bossErr != nil {
				return bossErr
			}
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
		s.objectives = make(map[string]*scoreboardObjective, len(disk.Objectives))
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32, len(disk.Scores))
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
		if objective == "" {
			continue
		}
		if s.scores[objective] == nil {
			s.scores[objective] = make(map[string]int32, len(scores))
		}
		for owner, score := range scores {
			if owner == "" {
				continue
			}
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
		s.teams = make(map[string]*scoreboardTeam, len(disk.Teams))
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
		s.entityTags = make(map[[16]byte][]string, len(disk.Tags))
	}
	for encoded, tags := range disk.Tags {
		uuid, ok := r2210DecodeHex16(encoded)
		if !ok {
			continue
		}
		s.entityTags[uuid] = append([]string(nil), tags...)
	}
	s.tagMu.Unlock()
	if len(disk.EntityData) > 0 {
		s.entityDataMu.Lock()
		s.entityCustomData = make(map[string]map[string]string, len(disk.EntityData))
		for uuid, fields := range disk.EntityData {
			if len(fields) == 0 {
				continue
			}
			copyFields := make(map[string]string, len(fields))
			for key, value := range fields {
				copyFields[key] = value
			}
			s.entityCustomData[uuid] = copyFields
		}
		s.entityDataMu.Unlock()
	}
	if len(disk.BossBars) > 0 {
		s.customBossMu.Lock()
		if s.customBossBars == nil {
			s.customBossBars = make(map[string]*customBossBar, len(disk.BossBars))
		}
		for _, saved := range disk.BossBars {
			id := normalizeBossBarID(saved.ID)
			title, titleErr := base64.StdEncoding.DecodeString(saved.Title)
			uuid, uuidOK := r2210DecodeHex16(saved.UUID)
			if id == "" || saved.Title == "" || titleErr != nil || len(title) > maxCommandBossBarTitleLen || !uuidOK ||
				saved.Color < 0 || saved.Color > 6 || saved.Overlay < 0 || saved.Overlay > 4 {
				continue
			}
			players := make(map[[16]byte]string, len(saved.Players))
			for raw, name := range saved.Players {
				playerUUID, ok := r2210DecodeHex16(raw)
				if !ok {
					continue
				}
				players[playerUUID] = name
			}
			maxValue := saved.Max
			if maxValue < 1 {
				maxValue = 100
			}
			value := saved.Value
			if value < 0 {
				value = 0
			} else if value > maxValue {
				value = maxValue
			}
			s.customBossBars[id] = &customBossBar{
				id: id, protoID: s.customBossSeq.Add(-1), uuid: uuid,
				titleNBT: title, title: string(title),
				value: value, max: maxValue, color: saved.Color, overlay: saved.Overlay,
				visible: saved.Visible, players: players,
			}
		}
		s.customBossMu.Unlock()
	}
	s.scheduledMu.Lock()
	if cap(s.scheduledFunctions) < len(disk.ScheduledFunctions) {
		s.scheduledFunctions = make([]scheduledFunction, 0, len(disk.ScheduledFunctions))
	} else {
		s.scheduledFunctions = s.scheduledFunctions[:0]
	}
	for _, item := range disk.ScheduledFunctions {
		if item.Target == "" {
			continue
		}
		s.scheduledFunctions = append(s.scheduledFunctions, scheduledFunction{
			dueTick:  item.DueTick,
			target:   item.Target,
			executor: item.Executor,
		})
	}
	s.scheduledMu.Unlock()
	return nil
}

// r2210DecodeHex16 decodes a 32-character hex UUID into a [16]byte without heap allocations.
func r2210DecodeHex16(s string) ([16]byte, bool) {
	var out [16]byte
	if len(s) != 32 {
		return out, false
	}
	var src [32]byte
	copy(src[:], s)
	n, err := hex.Decode(out[:], src[:])
	return out, err == nil && n == 16
}

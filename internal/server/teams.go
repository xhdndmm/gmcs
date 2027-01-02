//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"slices"
	"strings"

	"gmcs/internal/protocol"
)

// scoreboardTeam 是 1.21.11 PlayerTeam 的服务器侧状态。队伍与记分板一起
// 持久化到 command_state.json（gmcs 自定义格式，不是原版 level.dat）。
type scoreboardTeam struct {
	name                   string
	display                string
	prefix                 string
	suffix                 string
	color                  int32
	options                byte
	nametagVisibility      byte
	deathMessageVisibility byte
	collisionRule          byte
	members                map[string]struct{}
}

func newScoreboardTeam(name string) *scoreboardTeam {
	return &scoreboardTeam{
		name:                   name,
		display:                name,
		color:                  -1,
		options:                protocol.TeamOptionFriendlyFire | protocol.TeamOptionSeeFriendlyInvisibles,
		nametagVisibility:      0,
		deathMessageVisibility: 0,
		collisionRule:          0,
		members:                make(map[string]struct{}),
	}
}

func (t *scoreboardTeam) parameters() protocol.TeamParameters {
	return protocol.TeamParameters{
		DisplayName:       t.display,
		Options:           t.options,
		NametagVisibility: t.nametagVisibility,
		CollisionRule:     t.collisionRule,
		Color:             t.color,
		Prefix:            t.prefix,
		Suffix:            t.suffix,
	}
}

func (t *scoreboardTeam) memberNames() []string {
	names := make([]string, 0, len(t.members))
	for name := range t.members {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// commandEntityTeam 返回实体名当前所在队伍；selectors 的 team 选项使用
// 与 /team 相同的成员表，空字符串表示无队伍。
func (s *Server) commandEntityTeam(name string) string {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	for teamName, team := range s.teams {
		if team == nil || len(team.members) == 0 {
			continue
		}
		if _, ok := team.members[name]; ok {
			return teamName
		}
	}
	return ""
}

// commandTeamMatches 支持 team=red 与 team=!red。
func commandTeamMatches(actual, wanted string) bool {
	if len(wanted) > 0 && wanted[0] != ' ' && wanted[0] != '\t' && wanted[len(wanted)-1] != ' ' && wanted[len(wanted)-1] != '\t' {
		if wanted[0] != '!' {
			if actual == wanted {
				return true
			}
			return strings.EqualFold(actual, wanted)
		}
		if actual == wanted[1:] {
			return false
		}
		return !strings.EqualFold(actual, wanted[1:])
	}
	wanted = r1610TrimSpace(wanted)
	negate := strings.HasPrefix(wanted, "!")
	if negate {
		wanted = wanted[1:]
	}
	match := strings.EqualFold(actual, wanted)
	if negate {
		return !match
	}
	return match
}

// handleTeamCommand 实现 /team 的命令子集：
//
//	/team add <队伍> [显示名]
//	/team remove <队伍>
//	/team empty <队伍>
//	/team join <队伍> <成员...>
//	/team leave <成员...>
//	/team list [队伍]
//	/team modify <队伍> <选项> <值>
//
// 与原版一致，加入队伍会先从旧队伍移除；队伍参数通过 Set Player Team
// 广播，客户端据此渲染名字颜色、前后缀和可见性。
func (s *Server) handleTeamCommand(player *session, source commandSource, argument string) {
	var fieldBuf [12]string
	fields := r1610SplitFields(argument, fieldBuf[:])
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team add|remove|empty|join|leave|list|modify ..."))
		return
	}
	switch r1610LowerASCII(fields[0]) {
	case "add":
		s.handleTeamAdd(player, fields[1:])
	case "remove":
		s.handleTeamRemove(player, fields[1:])
	case "empty":
		s.handleTeamEmpty(player, fields[1:])
	case "join":
		s.handleTeamJoin(player, source, fields[1:])
	case "leave":
		s.handleTeamLeave(player, source, fields[1:])
	case "list":
		s.handleTeamList(player, fields[1:])
	case "modify":
		s.handleTeamModify(player, fields[1:])
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/team add|remove|empty|join|leave|list|modify ..."))
	}
}

const (
	maxScoreboardTeams   = 1024
	maxTeamNameLength    = 64
	maxTeamDisplayLength = 128
	maxTeamAffixLength   = 128
	maxTeamMembers       = 4096
)

func (s *Server) handleTeamAdd(player *session, fields []string) {
	if len(fields) < 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team add <队伍> [显示名]"))
		return
	}
	name := fields[0]
	if name == "" {
		player.tryWrite(protocol.EncodeSystemChat("队伍名不能为空。"))
		return
	}
	if len(name) > maxTeamNameLength {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍名过长（最多 %d 字节）。", maxTeamNameLength)))
		return
	}
	display := name
	if len(fields) > 1 {
		display = strings.Trim(strings.Join(fields[1:], " "), `"'`)
	}
	if len(display) > maxTeamDisplayLength {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍显示名过长（最多 %d 字节）。", maxTeamDisplayLength)))
		return
	}
	s.scoreboardMu.Lock()
	if s.teams == nil {
		s.teams = make(map[string]*scoreboardTeam)
	}
	if _, exists := s.teams[name]; exists {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("队伍已存在：" + name))
		return
	}
	if len(s.teams) >= maxScoreboardTeams {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍数量已达上限（%d）。", maxScoreboardTeams)))
		return
	}
	team := newScoreboardTeam(name)
	team.display = display
	s.teams[name] = team
	s.scoreboardMu.Unlock()
	s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodAdd, team.parameters(), nil))
	player.tryWrite(protocol.EncodeSystemChat("已创建队伍 " + name))
}

func (s *Server) handleTeamRemove(player *session, fields []string) {
	if len(fields) != 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team remove <队伍>"))
		return
	}
	name := fields[0]
	s.scoreboardMu.Lock()
	_, exists := s.teams[name]
	delete(s.teams, name)
	s.scoreboardMu.Unlock()
	if !exists {
		player.tryWrite(protocol.EncodeSystemChat("未知队伍：" + name))
		return
	}
	s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodRemove, protocol.TeamParameters{}, nil))
	player.tryWrite(protocol.EncodeSystemChat("已移除队伍 " + name))
}

func (s *Server) handleTeamEmpty(player *session, fields []string) {
	if len(fields) != 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team empty <队伍>"))
		return
	}
	name := fields[0]
	s.scoreboardMu.Lock()
	team := s.teams[name]
	if team == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知队伍：" + name))
		return
	}
	members := team.memberNames()
	clear(team.members)
	s.scoreboardMu.Unlock()
	if len(members) > 0 {
		s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodLeave, protocol.TeamParameters{}, members))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已清空队伍 %s（%d 名成员）", name, len(members))))
}

func (s *Server) handleTeamJoin(player *session, source commandSource, fields []string) {
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team join <队伍> <成员...>"))
		return
	}
	name := fields[0]
	members := s.resolveTeamMemberNames(player, source, fields[1:])
	if len(members) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的成员。"))
		return
	}
	var oldTeams map[string][]string
	var joined []string
	s.scoreboardMu.Lock()
	team := s.teams[name]
	if team == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知队伍：" + name))
		return
	}
	for _, member := range members {
		if _, exists := team.members[member]; exists {
			continue
		}
		if len(team.members) >= maxTeamMembers {
			break
		}
		for otherName, other := range s.teams {
			if otherName == name || other == nil || len(other.members) == 0 {
				continue
			}
			if _, exists := other.members[member]; exists {
				delete(other.members, member)
				if oldTeams == nil {
					oldTeams = make(map[string][]string)
				}
				oldTeams[otherName] = append(oldTeams[otherName], member)
			}
		}
		team.members[member] = struct{}{}
		joined = append(joined, member)
	}
	s.scoreboardMu.Unlock()
	for otherName, names := range oldTeams {
		s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(otherName, protocol.TeamMethodLeave, protocol.TeamParameters{}, names))
	}
	if len(joined) > 0 {
		s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodJoin, protocol.TeamParameters{}, joined))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已将 %d 名成员加入队伍 %s", len(joined), name)))
}

func (s *Server) handleTeamLeave(player *session, source commandSource, fields []string) {
	if len(fields) < 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team leave <成员...>"))
		return
	}
	members := s.resolveTeamMemberNames(player, source, fields)
	if len(members) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("没有匹配的成员。"))
		return
	}
	var leaving map[string][]string
	s.scoreboardMu.Lock()
	for _, member := range members {
		for name, team := range s.teams {
			if team == nil || len(team.members) == 0 {
				continue
			}
			if _, exists := team.members[member]; exists {
				delete(team.members, member)
				if leaving == nil {
					leaving = make(map[string][]string)
				}
				leaving[name] = append(leaving[name], member)
				break
			}
		}
	}
	s.scoreboardMu.Unlock()
	for name, names := range leaving {
		s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodLeave, protocol.TeamParameters{}, names))
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已让 %d 名成员离开队伍", len(members))))
}

func (s *Server) handleTeamList(player *session, fields []string) {
	if len(fields) > 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team list [队伍]"))
		return
	}
	s.scoreboardMu.Lock()
	if len(fields) == 0 {
		names := make([]string, 0, len(s.teams))
		for name := range s.teams {
			names = append(names, name)
		}
		s.scoreboardMu.Unlock()
		slices.Sort(names)
		if len(names) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有队伍。"))
			return
		}
		player.tryWrite(protocol.EncodeSystemChat("队伍：" + strings.Join(names, ", ")))
		return
	}
	team := s.teams[fields[0]]
	if team == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知队伍：" + fields[0]))
		return
	}
	members := team.memberNames()
	s.scoreboardMu.Unlock()
	if len(members) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍 %s 没有成员。", fields[0])))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍 %s：%s", fields[0], strings.Join(members, ", "))))
}

func (s *Server) handleTeamModify(player *session, fields []string) {
	if len(fields) < 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/team modify <队伍> <选项> <值>"))
		return
	}
	name, option := fields[0], r1610LowerASCII(fields[1])
	value := strings.Trim(strings.Join(fields[2:], " "), `"'`)
	s.scoreboardMu.Lock()
	team := s.teams[name]
	if team == nil {
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知队伍：" + name))
		return
	}
	switch option {
	case "displayname":
		if value == "" {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("显示名不能为空。"))
			return
		}
		if len(value) > maxTeamDisplayLength {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍显示名过长（最多 %d 字节）。", maxTeamDisplayLength)))
			return
		}
		team.display = value
	case "prefix":
		if len(value) > maxTeamAffixLength {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍前缀过长（最多 %d 字节）。", maxTeamAffixLength)))
			return
		}
		team.prefix = value
	case "suffix":
		if len(value) > maxTeamAffixLength {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("队伍后缀过长（最多 %d 字节）。", maxTeamAffixLength)))
			return
		}
		team.suffix = value
	case "color":
		color, ok := teamColorID(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知颜色：" + value))
			return
		}
		team.color = color
	case "friendlyfire":
		enabled, ok := parseTeamBool(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("friendlyFire 必须是 true 或 false。"))
			return
		}
		if enabled {
			team.options |= protocol.TeamOptionFriendlyFire
		} else {
			team.options &^= protocol.TeamOptionFriendlyFire
		}
	case "seefriendlyinvisibles":
		enabled, ok := parseTeamBool(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("seeFriendlyInvisibles 必须是 true 或 false。"))
			return
		}
		if enabled {
			team.options |= protocol.TeamOptionSeeFriendlyInvisibles
		} else {
			team.options &^= protocol.TeamOptionSeeFriendlyInvisibles
		}
	case "nametagvisibility":
		visibility, ok := teamVisibilityID(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知 nametagVisibility：" + value))
			return
		}
		team.nametagVisibility = visibility
	case "deathmessagevisibility":
		visibility, ok := teamVisibilityID(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知 deathMessageVisibility：" + value))
			return
		}
		team.deathMessageVisibility = visibility
	case "collisionrule":
		rule, ok := teamCollisionID(value)
		if !ok {
			s.scoreboardMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat("未知 collisionRule：" + value))
			return
		}
		team.collisionRule = rule
	default:
		s.scoreboardMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat("未知队伍选项：" + option))
		return
	}
	parameters := team.parameters()
	s.scoreboardMu.Unlock()
	s.broadcastScoreboard(protocol.EncodeSetPlayerTeam(name, protocol.TeamMethodChange, parameters, nil))
	player.tryWrite(protocol.EncodeSystemChat("已修改队伍 " + name + " 的 " + option))
}

func (s *Server) resolveTeamMemberNames(player *session, source commandSource, fields []string) []string {
	if len(fields) == 1 && !strings.HasPrefix(fields[0], "@") {
		name := strings.Trim(fields[0], `"'`)
		if name == "" {
			return nil
		}
		return []string{name}
	}
	seen := make(map[string]struct{}, len(fields))
	names := make([]string, 0, len(fields))
	add := func(name string) {
		name = strings.Trim(name, `"'`)
		if name == "" {
			return
		}
		if _, exists := seen[name]; exists {
			return
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	for _, field := range fields {
		if strings.HasPrefix(field, "@") {
			entities, err := s.resolveCommandEntitiesFrom(player, source, field)
			if err != nil {
				continue
			}
			for _, entity := range entities {
				add(entity.name)
			}
			continue
		}
		add(field)
	}
	return names
}

func parseTeamBool(value string) (bool, bool) {
	switch r1610LowerASCII(value) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

var teamColorNames = [...]string{
	"black", "dark_blue", "dark_green", "dark_aqua",
	"dark_red", "dark_purple", "gold", "gray",
	"dark_gray", "blue", "green", "aqua",
	"red", "light_purple", "yellow", "white",
}

var teamColorIDs = map[string]int32{
	"black": 0, "dark_blue": 1, "dark_green": 2, "dark_aqua": 3,
	"dark_red": 4, "dark_purple": 5, "gold": 6, "gray": 7,
	"dark_gray": 8, "blue": 9, "green": 10, "aqua": 11,
	"red": 12, "light_purple": 13, "yellow": 14, "white": 15,
	"reset": -1,
}

func teamColorID(value string) (int32, bool) {
	value = normalizeScoreboardLowerTrim(strings.TrimPrefix(value, "minecraft:"))
	switch value {
	case "black":
		return 0, true
	case "dark_blue":
		return 1, true
	case "dark_green":
		return 2, true
	case "dark_aqua":
		return 3, true
	case "dark_red":
		return 4, true
	case "dark_purple":
		return 5, true
	case "gold":
		return 6, true
	case "gray":
		return 7, true
	case "dark_gray":
		return 8, true
	case "blue":
		return 9, true
	case "green":
		return 10, true
	case "aqua":
		return 11, true
	case "red":
		return 12, true
	case "light_purple":
		return 13, true
	case "yellow":
		return 14, true
	case "white":
		return 15, true
	case "reset":
		return -1, true
	default:
		return 0, false
	}
}

func teamVisibilityID(value string) (byte, bool) {
	switch r1610LowerASCII(value) {
	case "always":
		return 0, true
	case "never":
		return 1, true
	case "hideforotherteams":
		return 2, true
	case "hideforownteam":
		return 3, true
	default:
		return 0, false
	}
}

func teamCollisionID(value string) (byte, bool) {
	switch r1610LowerASCII(value) {
	case "always":
		return 0, true
	case "never":
		return 1, true
	case "pushotherteams":
		return 2, true
	case "pushownteam":
		return 3, true
	default:
		return 0, false
	}
}

// hasTeams 用于在无队伍时跳过玩家实体 ID 扫描，避免给每次生物攻击增加
// O(在线玩家数) 开销。记分板/队伍都是低频状态，短临界区可接受。
func (s *Server) hasTeams() bool {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	return len(s.teams) > 0
}

// friendlyFireAllowed 判断攻击者与受害者是否属于同一队伍且关闭了友伤。
// 只处理玩家来源；生物/环境伤害不受队伍规则影响。
func (s *Server) friendlyFireAllowed(attacker, victim *session) bool {
	if attacker == nil || victim == nil || attacker == victim {
		return true
	}
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	for _, team := range s.teams {
		if team == nil || len(team.members) == 0 {
			continue
		}
		_, attackerIn := team.members[attacker.name]
		if !attackerIn {
			continue
		}
		if _, victimIn := team.members[victim.name]; victimIn {
			return team.options&protocol.TeamOptionFriendlyFire != 0
		}
	}
	return true
}

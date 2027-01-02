//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"strings"

	"gmcs/internal/protocol"
)

// handleRecipeCommand 处理 /recipe give|take <targets> <recipe>：
//
//   - give 向每个目标玩家下发该配方的 Recipe Book Add（不替换已有条目，
//     与原版解锁单个配方的效果一致）；
//   - take 下发 Recipe Book Remove（按服务端显示的 displayId 移除）。
//
// 配方名使用注册名（如 minecraft:oak_planks），缺省命名空间补 minecraft；
// "*" 表示全部配方（原版 /recipe give|take 的通配符），名字表来自配方书
// 构建（book.recipeIDs）。目标支持命令目标解析器已实现的
// 名字与 @a/@p/@r/@s 选择器，只接受玩家目标（与原版实体参数 players 一致）。
//
// give/take 的显式解锁/加锁覆盖写入 players.json（session.recipeOverrides），
// 重连时在默认全量配方之后重放：take 过的配方下发 Remove，give 过的配方
// 再显式下发 Add。
const (
	maxRecipeOverrides = 4096
	maxRecipeNameLen   = 128
)

func (s *Server) handleRecipeCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [6]string
	fields := r1810FieldsASCII(argument, fieldBuf[:0])
	if len(fields) != 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/recipe give|take <目标> <配方>"))
		return
	}
	action := r1810ToLowerASCII(fields[0])
	if action != "give" && action != "take" {
		player.tryWrite(protocol.EncodeSystemChat("未知操作：" + fields[0] + "（可用：give、take）"))
		return
	}
	book := s.currentRecipeBook()
	if book == nil {
		player.tryWrite(protocol.EncodeSystemChat("配方书不可用：服务端缺少配方数据"))
		return
	}
	recipeName, displayIDs := book.lookupRecipe(fields[2])
	if len(displayIDs) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("未知配方：" + fields[2]))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[1])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	for _, target := range targets {
		if target == nil {
			continue
		}
		if action == "give" {
			entries := make([]protocol.RecipeBookAddItem, 0, len(displayIDs))
			for _, displayID := range displayIDs {
				if displayID < 0 || int(displayID) >= len(book.addItems) {
					continue
				}
				entries = append(entries, book.addItems[displayID])
			}
			if len(entries) > 0 {
				target.tryWrite(protocol.EncodeRecipeBookAdd(entries, false))
			}
			if recipeName == "*" {
				player.tryWrite(protocol.EncodeSystemChat("已为 " + target.name + " 解锁全部配方"))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("已为 " + target.name + " 解锁配方 " + recipeName))
			}
		} else {
			target.tryWrite(protocol.EncodeRecipeBookRemove(displayIDs))
			if recipeName == "*" {
				player.tryWrite(protocol.EncodeSystemChat("已为 " + target.name + " 移除全部配方"))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("已为 " + target.name + " 移除配方 " + recipeName))
			}
		}
		if recipeName == "*" {
			target.setRecipeOverrideWildcard(action == "give")
		} else {
			target.setRecipeOverride(recipeName, action == "give")
		}
		if r1810TrimSpaceASCII(s.config.WorldDir) != "" {
			s.savePlayerData(target)
		}
	}
}

// setRecipeOverrideWildcard 记录原版 /recipe give|take * 的“全部配方”覆盖：
// give * 等价于默认的全量解锁，因此清除所有单项覆盖；take * 用 "*" 一条
// 记录表示全部加锁，重连时在默认全量配方之后移除全部显示条目。
func (player *session) setRecipeOverrideWildcard(unlocked bool) {
	if player == nil {
		return
	}
	player.recipeMu.Lock()
	if unlocked {
		player.recipeOverrides = nil
	} else {
		player.recipeOverrides = map[string]bool{"*": false}
	}
	player.recipeMu.Unlock()
}

// setRecipeOverride 记录一个配方的显式解锁/加锁状态。
func (player *session) setRecipeOverride(name string, unlocked bool) {
	if player == nil {
		return
	}
	name = r1810ToLowerASCII(r1810TrimSpaceASCII(name))
	if name == "" || len(name) > maxRecipeNameLen {
		return
	}
	player.recipeMu.Lock()
	if player.recipeOverrides == nil {
		player.recipeOverrides = make(map[string]bool)
	}
	if _, exists := player.recipeOverrides[name]; !exists && len(player.recipeOverrides) >= maxRecipeOverrides {
		player.recipeMu.Unlock()
		return
	}
	player.recipeOverrides[name] = unlocked
	player.recipeMu.Unlock()
}

// recipeOverrideSnapshot 返回配方覆盖的副本（测试与重连重放使用）。
func (player *session) recipeOverrideSnapshot() map[string]bool {
	if player == nil {
		return nil
	}
	player.recipeMu.Lock()
	defer player.recipeMu.Unlock()
	if len(player.recipeOverrides) == 0 {
		return nil
	}
	out := make(map[string]bool, len(player.recipeOverrides))
	for name, unlocked := range player.recipeOverrides {
		out[name] = unlocked
	}
	return out
}

// storedRecipeOverrides 把会话配方覆盖转为 players.json 条目（按名称排序）。
func storedRecipeOverrides(player *session) []recipeOverrideRecord {
	overrides := player.recipeOverrideSnapshot()
	if len(overrides) == 0 {
		return nil
	}
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	slices.Sort(names)
	records := make([]recipeOverrideRecord, 0, len(names))
	for _, name := range names {
		records = append(records, recipeOverrideRecord{Name: name, Unlocked: overrides[name]})
	}
	return records
}

// restoreRecipeOverrides 把 players.json 的配方覆盖恢复到会话；数据包中已不
// 存在的配方名被丢弃（与 /recipe 的名字校验一致）。
func (s *Server) restoreRecipeOverrides(player *session, records []recipeOverrideRecord) {
	if s == nil || player == nil || len(records) == 0 {
		return
	}
	book := s.currentRecipeBook()
	if book == nil {
		return
	}
	player.recipeMu.Lock()
	defer player.recipeMu.Unlock()
	for _, record := range records {
		if len(record.Name) > maxRecipeNameLen {
			continue
		}
		name, displayIDs := book.lookupRecipe(record.Name)
		if len(displayIDs) == 0 {
			continue
		}
		if player.recipeOverrides == nil {
			player.recipeOverrides = make(map[string]bool)
		}
		if _, exists := player.recipeOverrides[name]; !exists && len(player.recipeOverrides) >= maxRecipeOverrides {
			break
		}
		player.recipeOverrides[name] = record.Unlocked
	}
}

// playerRecipeRestorePackets 在进入世界时重放配方覆盖：先移除已加锁配方，
// 再显式解锁已 give 的配方（默认 addPacket 已包含全部配方，因此这里只负责
// 让显式状态在重连后仍然可见）。
func (s *Server) playerRecipeRestorePackets(player *session) [][]byte {
	if s == nil || player == nil {
		return nil
	}
	overrides := player.recipeOverrideSnapshot()
	if len(overrides) == 0 {
		return nil
	}
	book := s.currentRecipeBook()
	if book == nil {
		return nil
	}
	names := make([]string, 0, len(overrides))
	for name := range overrides {
		names = append(names, name)
	}
	slices.Sort(names)
	var removeIDs []int32
	var addEntries []protocol.RecipeBookAddItem
	for _, name := range names {
		if name == "*" && overrides[name] {
			// 默认 addPacket 已包含全部配方，give * 无需再下发一份全量条目。
			continue
		}
		_, displayIDs := book.lookupRecipe(name)
		if len(displayIDs) == 0 {
			continue
		}
		if overrides[name] {
			for _, displayID := range displayIDs {
				if displayID < 0 || int(displayID) >= len(book.addItems) {
					continue
				}
				addEntries = append(addEntries, book.addItems[displayID])
			}
			continue
		}
		removeIDs = append(removeIDs, displayIDs...)
	}
	var packets [][]byte
	if len(removeIDs) > 0 {
		packets = append(packets, protocol.EncodeRecipeBookRemove(removeIDs))
	}
	if len(addEntries) > 0 {
		packets = append(packets, protocol.EncodeRecipeBookAdd(addEntries, false))
	}
	return packets
}

// hasUnlockedRecipe 按玩家的 recipeOverrides 集合判定配方是否已解锁：
// 显式单条覆盖优先于通配符 "*"；无覆盖时默认已解锁（与登录全量 addPacket 一致）。
func (s *session) hasUnlockedRecipe(name string) bool {
	if s == nil {
		return false
	}
	canonical := r1810ToLowerASCII(r1810TrimSpaceASCII(name))
	if canonical != "" && canonical != "*" && !strings.Contains(canonical, ":") {
		canonical = "minecraft:" + canonical
	}
	s.recipeMu.Lock()
	defer s.recipeMu.Unlock()
	if unlocked, ok := s.recipeOverrides[canonical]; ok {
		return unlocked
	}
	if allUnlocked, ok := s.recipeOverrides["*"]; ok {
		return allUnlocked
	}
	return true
}

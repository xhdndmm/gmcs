//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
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
// 名字表来自配方书构建（book.recipeIDs）。目标支持命令目标解析器已实现的
// 名字与 @a/@p/@r/@s 选择器，只接受玩家目标（与原版实体参数 players 一致）。
//
// 已知限制：本实现的配方书在玩家进入世界时一次性下发全部配方，玩家数据模型
// 也没有配方解锁集合，因此 take 只影响当前会话；玩家重新登录后仍会收到
// 全部配方（见 buildRecipeBook 与玩家进入世界的配方书下发）。
func (s *Server) handleRecipeCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/recipe give|take <目标> <配方>"))
		return
	}
	action := strings.ToLower(fields[0])
	if action != "give" && action != "take" {
		player.tryWrite(protocol.EncodeSystemChat("未知操作：" + fields[0] + "（可用：give、take）"))
		return
	}
	book := s.recipeBook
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
		if action == "give" {
			entries := make([]protocol.RecipeBookAddItem, 0, len(displayIDs))
			for _, displayID := range displayIDs {
				entries = append(entries, book.addItems[displayID])
			}
			target.tryWrite(protocol.EncodeRecipeBookAdd(entries, false))
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %s 解锁配方 %s", target.name, recipeName)))
			continue
		}
		target.tryWrite(protocol.EncodeRecipeBookRemove(displayIDs))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已为 %s 移除配方 %s", target.name, recipeName)))
	}
}

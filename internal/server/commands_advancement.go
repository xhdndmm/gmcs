//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"

	"gmcs/internal/protocol"
)

// handleAdvancementCommand 处理 /advancement grant|revoke：
//
//	/advancement grant|revoke <目标> <进度> [only <条件>]
//
// 目标使用命令目标解析器（名字与 @a/@p/@r/@s）；进度 ID 缺省命名空间补
// minecraft:，未知进度或未知条件只报错、不修改任何玩家。grant 把全部条件
// 标记为已完成（only 时只授予一个条件），进度因此新完成时按 rewards 发放
// 经验、配方与战利品奖励一次；revoke 清除全部条件（only 时只清除一个条件），
// 不发放奖励。
//
// 授予/撤销后由 advancements.go 下发 Update Advancements，客户端据此更新
// 进度界面并按进度变化播放 toast；命令本身不触发事件，玩家进度随会话
// 保存持久化。
func (s *Server) handleAdvancementCommand(player *session, source commandSource, argument string) {
	fields := strings.Fields(argument)
	if len(fields) != 3 && len(fields) != 5 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/advancement grant|revoke <目标> <进度> [only <条件>]"))
		return
	}
	action := strings.ToLower(fields[0])
	if action != "grant" && action != "revoke" {
		player.tryWrite(protocol.EncodeSystemChat("未知操作：" + fields[0] + "（可用：grant、revoke）"))
		return
	}
	only := ""
	if len(fields) == 5 {
		if strings.ToLower(fields[3]) != "only" {
			player.tryWrite(protocol.EncodeSystemChat("用法：/advancement grant|revoke <目标> <进度> [only <条件>]"))
			return
		}
		only = fields[4]
	}
	adv, ok := s.advancementByID(fields[2])
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("未知进度：" + fields[2]))
		return
	}
	if only != "" {
		if _, ok := adv.Criteria[only]; !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知进度条件：" + only))
			return
		}
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[1])
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	for _, target := range targets {
		switch {
		case action == "grant" && only != "":
			if s.grantAdvancementCriterion(target, adv.ID, only) {
				s.awardAdvancementRewards(target, adv)
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"已授予 %s 进度 %s 的条件 %s", target.name, adv.ID, only)))
		case action == "grant":
			if s.grantAdvancement(target, adv.ID) {
				s.awardAdvancementRewards(target, adv)
			}
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"已授予 %s 进度 %s", target.name, adv.ID)))
		case only != "":
			s.revokeAdvancementCriterion(target, adv.ID, only)
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"已撤销 %s 的进度 %s 的条件 %s", target.name, adv.ID, only)))
		default:
			s.revokeAdvancement(target, adv.ID)
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"已撤销 %s 的进度 %s", target.name, adv.ID)))
		}
	}
}

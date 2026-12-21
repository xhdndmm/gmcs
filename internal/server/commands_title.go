//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
)

// handleTitleCommand 实现 /title：
//
//	/title <targets> title <JSON>
//	/title <targets> subtitle <JSON>
//	/title <targets> actionbar <JSON>
//	/title <targets> times <fadeIn> <stay> <fadeOut>
//	/title <targets> clear|reset
//
// JSON 使用与 /tellraw 相同的文本组件编码；reset 同时恢复默认 times。
func (s *Server) handleTitleCommand(player *session, source commandSource, argument string) {
	argument = strings.TrimSpace(argument)
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("命令语法错误：" + err.Error()))
		return
	}
	if len(spans) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/title <目标> title|subtitle|actionbar <JSON> | times <淡入> <停留> <淡出> | clear|reset"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, spans[0].text)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
		return
	}
	action := strings.ToLower(spans[1].text)
	switch action {
	case "clear", "reset":
		if len(spans) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("/title " + action + " 不接受额外参数"))
			return
		}
		resetTimes := action == "reset"
		packet := protocol.EncodeClearTitles(resetTimes)
		for _, target := range targets {
			target.tryWrite(packet)
		}
		if resetTimes {
			animation := protocol.EncodeSetTitlesAnimation(10, 70, 20)
			for _, target := range targets {
				target.tryWrite(animation)
			}
		}
		return
	case "times":
		if len(spans) != 5 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/title <目标> times <淡入> <停留> <淡出>"))
			return
		}
		values := [3]int32{}
		for i := 0; i < 3; i++ {
			parsed, err := strconv.ParseInt(spans[i+2].text, 10, 32)
			if err != nil || parsed < 0 || parsed > 1<<31-1 {
				player.tryWrite(protocol.EncodeSystemChat("times 需要三个非负整数 tick（0..2147483647）"))
				return
			}
			values[i] = int32(parsed)
		}
		packet := protocol.EncodeSetTitlesAnimation(values[0], values[1], values[2])
		for _, target := range targets {
			target.tryWrite(packet)
		}
		return
	case "title", "subtitle", "actionbar":
		if len(spans) < 3 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/title <目标> " + action + " <JSON>"))
			return
		}
		jsonText := strings.TrimSpace(argument[spans[2].start:])
		if spans[2].start < len(argument) && (argument[spans[2].start] == '\'' || argument[spans[2].start] == '"') {
			jsonText = spans[2].text
		}
		component, err := encodeTellrawComponent(jsonText)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("JSON 组件无效：" + err.Error()))
			return
		}
		var packet []byte
		switch action {
		case "title":
			packet = protocol.EncodeSetTitleText(component)
		case "subtitle":
			packet = protocol.EncodeSetSubtitleText(component)
		default:
			packet = protocol.EncodeSetActionBarText(component)
		}
		for _, target := range targets {
			target.tryWrite(packet)
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("未知 title 动作：%s", action)))
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gmcs/internal/protocol"
)

// /tellraw 的文本组件编码。支持常用 text/translate/color/格式布尔/font/
// extra/with；clickEvent、hoverEvent 尚未覆盖，遇到未知字段会返回错误，
// 而不是静默发送与输入不一致的组件。

const (
	nbtTagByte     = 0x01
	nbtTagString   = 0x08
	nbtTagList     = 0x09
	nbtTagCompound = 0x0A
)

// executeTellRawCommand 实现 /tellraw <targets> <json>。
func (s *Server) executeTellRawCommand(player *session, source commandSource, argument string) {
	argument = strings.TrimSpace(argument)
	if argument == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil || len(spans) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	targetText := spans[0].text
	// JSON 可能包含空格（字符串值/格式空白）。如果整个参数被单/双引号
	// 包住，使用词法解出的 token（保留内部 JSON 引号）；否则取第一个
	// JSON token 到行尾的原始子串，避免通用词法去掉 JSON 双引号。
	jsonText := strings.TrimSpace(argument[spans[1].start:])
	if spans[1].start < len(argument) {
		switch argument[spans[1].start] {
		case '\'':
			// 外层单引号：内部双引号是 JSON 的一部分，token 文本即 JSON。
			jsonText = spans[1].text
		case '"':
			// 外层双引号有两种意图：JSON 对象（内部引号转义）或根字符串
			// （"hello"）。先尝试 token 文本作为 JSON；若它不是合法 JSON，
			// 则保留外层双引号，按 JSON 字符串处理。
			jsonText = spans[1].text
			if !json.Valid([]byte(jsonText)) {
				jsonText = strings.TrimSpace(argument[spans[1].start:spans[1].end])
			}
		}
	}
	if targetText == "" || jsonText == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, targetText)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
		return
	}
	component, err := encodeTellrawComponent(jsonText)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("JSON 组件无效：" + err.Error()))
		return
	}
	packet := protocol.EncodeSystemChatComponent(component, false)
	for _, target := range targets {
		target.tryWrite(packet)
	}
}

func encodeTellrawComponent(text string) ([]byte, error) {
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, err
	}
	return appendTellrawValue(nil, value, true)
}

// appendTellrawValue 把 JSON 文本组件编码为网络 NBT。
// root=true 时字符串可直接作为根 String Tag；嵌套字符串统一包装成
// Compound{"text":...}，便于组成 List<Compound>。
func appendTellrawValue(dst []byte, value any, root bool) ([]byte, error) {
	switch typed := value.(type) {
	case string:
		if root {
			return protocol.AppendNBTString(dst, typed), nil
		}
		return appendTellrawCompound(dst, map[string]any{"text": typed})
	case map[string]any:
		return appendTellrawCompound(dst, typed)
	case []any:
		compound := map[string]any{"extra": typed}
		return appendTellrawCompound(dst, compound)
	default:
		return nil, fmt.Errorf("不支持的文本组件类型 %T", value)
	}
}

func appendTellrawCompound(dst []byte, fields map[string]any) ([]byte, error) {
	dst = append(dst, nbtTagCompound)
	for key, value := range fields {
		switch key {
		case "text", "translate", "color", "fallback", "font":
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("%s 必须是字符串", key)
			}
			dst = appendNBTFieldString(dst, key, text)
		case "bold", "italic", "underlined", "strikethrough", "obfuscated":
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s 必须是布尔值", key)
			}
			byteValue := byte(0)
			if flag {
				byteValue = 1
			}
			dst = appendNBTFieldByte(dst, key, byteValue)
		case "extra":
			list, ok := value.([]any)
			if !ok {
				return nil, errors.New("extra 必须是数组")
			}
			var err error
			dst, err = appendNBTComponentList(dst, "extra", list)
			if err != nil {
				return nil, err
			}
		case "with":
			list, ok := value.([]any)
			if !ok {
				return nil, errors.New("with 必须是数组")
			}
			var err error
			dst, err = appendNBTComponentList(dst, "with", list)
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("暂不支持文本组件字段 %s", key)
		}
	}
	return append(dst, 0), nil // TAG_End
}

func appendNBTComponentList(dst []byte, name string, values []any) ([]byte, error) {
	dst = append(dst, nbtTagList)
	dst = appendNBTName(dst, name)
	dst = append(dst, nbtTagCompound)
	dst = appendInt32(dst, int32(len(values)))
	for _, value := range values {
		element, err := appendTellrawValue(nil, value, false)
		if err != nil {
			return nil, err
		}
		// NBT List 的元素类型由表头统一声明，元素负载不能再带 tag 字节。
		if len(element) == 0 || element[0] != nbtTagCompound {
			return nil, errors.New("列表元素必须是文本组件 Compound")
		}
		dst = append(dst, element[1:]...)
	}
	return dst, nil
}

func appendNBTFieldString(dst []byte, name, value string) []byte {
	dst = append(dst, nbtTagString)
	dst = appendNBTName(dst, name)
	return appendNBTStringPayload(dst, value)
}

func appendNBTFieldByte(dst []byte, name string, value byte) []byte {
	dst = append(dst, nbtTagByte)
	dst = appendNBTName(dst, name)
	return append(dst, value)
}

func appendNBTName(dst []byte, name string) []byte {
	if len(name) > 0xFFFF {
		name = name[:0xFFFF]
	}
	dst = append(dst, byte(len(name)>>8), byte(len(name)))
	return append(dst, name...)
}

func appendNBTStringPayload(dst []byte, value string) []byte {
	if len(value) > 0xFFFF {
		value = value[:0xFFFF]
	}
	dst = append(dst, byte(len(value)>>8), byte(len(value)))
	return append(dst, value...)
}

func appendInt32(dst []byte, value int32) []byte {
	return append(dst, byte(value>>24), byte(value>>16), byte(value>>8), byte(value))
}

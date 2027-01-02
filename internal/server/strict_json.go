//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sync"
)

const (
	maxStrictJSONDepth       = 64
	maxStrictJSONBytes       = 16 << 20
	r1903StrictJSONSmallKeys = 16
)

type r1903StrictJSONState struct {
	keyBuf  []string
	mapPool []map[string]struct{}
}

var r1903StrictJSONPool = sync.Pool{
	New: func() any {
		return &r1903StrictJSONState{
			keyBuf: make([]string, 0, 64),
		}
	},
}

func (st *r1903StrictJSONState) acquireMap() map[string]struct{} {
	if n := len(st.mapPool); n > 0 {
		m := st.mapPool[n-1]
		st.mapPool = st.mapPool[:n-1]
		clear(m)
		return m
	}
	return make(map[string]struct{}, r1903StrictJSONSmallKeys*2)
}

func (st *r1903StrictJSONState) releaseMap(m map[string]struct{}) {
	if len(st.mapPool) < maxStrictJSONDepth && len(m) <= 256 {
		st.mapPool = append(st.mapPool, m)
	}
}

// ValidateStrictJSON 按 Minecraft 1.21.6+ 严格 JSON（RFC 8259）语义校验字节流：
//   - 拒绝 UTF-8 BOM、注释、尾随逗号、单引号、未加引号的键名；
//   - 拒绝根值之后的任何多余 token；
//   - 拒绝任意嵌套层级中的重复对象键名；
//   - 限制对象/数组最大嵌套深度与输入大小，防止超深或超大输入导致资源耗尽。
func ValidateStrictJSON(data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("严格 JSON 校验失败：内容为空")
	}
	if len(data) > maxStrictJSONBytes {
		return fmt.Errorf("严格 JSON 校验失败：输入大小超过上限 %d 字节", maxStrictJSONBytes)
	}
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		return fmt.Errorf("严格 JSON 校验失败：不允许 UTF-8 BOM")
	}
	st := r1903StrictJSONPool.Get().(*r1903StrictJSONState)
	st.keyBuf = st.keyBuf[:0]
	defer func() {
		clear(st.keyBuf)
		st.keyBuf = st.keyBuf[:0]
		r1903StrictJSONPool.Put(st)
	}()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := r1903ValidateStrictJSONValue(dec, st, 0); err != nil {
		return err
	}
	if tok, err := dec.Token(); err != io.EOF {
		if err != nil {
			return fmt.Errorf("严格 JSON 校验失败：%w", err)
		}
		return fmt.Errorf("严格 JSON 校验失败：根值后存在多余 token %v", tok)
	}
	return nil
}

func r1903ValidateStrictJSONValue(dec *json.Decoder, st *r1903StrictJSONState, depth int) error {
	tok, err := dec.Token()
	if err != nil {
		return fmt.Errorf("严格 JSON 校验失败：%w", err)
	}
	return r1903ValidateStrictJSONToken(dec, st, tok, depth)
}

func r1903ValidateStrictJSONToken(dec *json.Decoder, st *r1903StrictJSONState, tok json.Token, depth int) error {
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		if depth >= maxStrictJSONDepth {
			return fmt.Errorf("严格 JSON 校验失败：嵌套深度超过上限 %d", maxStrictJSONDepth)
		}
		base := len(st.keyBuf)
		var seenMap map[string]struct{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				if seenMap != nil {
					st.releaseMap(seenMap)
				}
				st.keyBuf = st.keyBuf[:base]
				return fmt.Errorf("严格 JSON 校验失败：%w", err)
			}
			key, ok := keyTok.(string)
			if !ok {
				if seenMap != nil {
					st.releaseMap(seenMap)
				}
				st.keyBuf = st.keyBuf[:base]
				return fmt.Errorf("严格 JSON 校验失败：对象键名必须是字符串")
			}
			if seenMap == nil {
				cur := st.keyBuf[base:]
				for i := range cur {
					if cur[i] == key {
						st.keyBuf = st.keyBuf[:base]
						return fmt.Errorf("严格 JSON 校验失败：对象存在重复键名 %q", key)
					}
				}
				if len(cur) < r1903StrictJSONSmallKeys {
					st.keyBuf = append(st.keyBuf, key)
				} else {
					seenMap = st.acquireMap()
					for i := range cur {
						seenMap[cur[i]] = struct{}{}
					}
					st.keyBuf = st.keyBuf[:base]
					seenMap[key] = struct{}{}
				}
			} else {
				if _, dup := seenMap[key]; dup {
					st.releaseMap(seenMap)
					st.keyBuf = st.keyBuf[:base]
					return fmt.Errorf("严格 JSON 校验失败：对象存在重复键名 %q", key)
				}
				seenMap[key] = struct{}{}
			}
			if err := r1903ValidateStrictJSONValue(dec, st, depth+1); err != nil {
				if seenMap != nil {
					st.releaseMap(seenMap)
				}
				st.keyBuf = st.keyBuf[:base]
				return err
			}
		}
		if seenMap != nil {
			st.releaseMap(seenMap)
		}
		st.keyBuf = st.keyBuf[:base]
		endTok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("严格 JSON 校验失败：%w", err)
		}
		if endDelim, ok := endTok.(json.Delim); !ok || endDelim != '}' {
			return fmt.Errorf("严格 JSON 校验失败：期望 '}'，实际为 %v", endTok)
		}
	case '[':
		if depth >= maxStrictJSONDepth {
			return fmt.Errorf("严格 JSON 校验失败：嵌套深度超过上限 %d", maxStrictJSONDepth)
		}
		for dec.More() {
			if err := r1903ValidateStrictJSONValue(dec, st, depth+1); err != nil {
				return err
			}
		}
		endTok, err := dec.Token()
		if err != nil {
			return fmt.Errorf("严格 JSON 校验失败：%w", err)
		}
		if endDelim, ok := endTok.(json.Delim); !ok || endDelim != ']' {
			return fmt.Errorf("严格 JSON 校验失败：期望 ']'，实际为 %v", endTok)
		}
	default:
		return fmt.Errorf("严格 JSON 校验失败：意外分隔符 %q", delim)
	}
	return nil
}

// UnmarshalStrictJSON 先执行严格 JSON 校验，再解码到目标结构体。
func UnmarshalStrictJSON(data []byte, dst any) error {
	if dst == nil {
		return fmt.Errorf("严格 JSON 校验失败：目标对象不能为空")
	}
	if err := ValidateStrictJSON(data); err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

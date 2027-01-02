//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"slices"
	"strconv"
	"strings"
	"sync"
)

var r1703SNBTBufPool sync.Pool

var r1703SNBTWordChar = func() [128]bool {
	var t [128]bool
	for c := 'A'; c <= 'Z'; c++ {
		t[c] = true
	}
	for c := 'a'; c <= 'z'; c++ {
		t[c] = true
	}
	for c := '0'; c <= '9'; c++ {
		t[c] = true
	}
	t['.'] = true
	t['_'] = true
	t['+'] = true
	t['-'] = true
	return t
}()

// templateEntityNBTString 把模板实体原始 NBT 编码为 SNBT 复合值，供服务器
// /summon 路径应用完整 NBT。id 与 pos 由命令参数携带，因此从结果中剔除。
func templateEntityNBTString(raw nbtCompound) string {
	if len(raw) == 0 {
		return ""
	}
	initCap := len(raw) * 24
	if initCap > maxSNBTOutputBytes {
		initCap = maxSNBTOutputBytes
	}
	var buf []byte
	if pooled := r1703SNBTBufPool.Get(); pooled != nil {
		p := pooled.(*[]byte)
		buf = (*p)[:0]
		if cap(buf) < initCap {
			buf = make([]byte, 0, initCap)
		}
		defer func() {
			if cap(buf) <= 64<<10 {
				*p = buf[:0]
				r1703SNBTBufPool.Put(p)
			}
		}()
	} else {
		buf = make([]byte, 0, initCap)
		p := &buf
		defer func() {
			if cap(*p) <= 64<<10 {
				*p = (*p)[:0]
				r1703SNBTBufPool.Put(p)
			}
		}()
	}
	budget := maxSNBTOutputBytes
	if !r1703AppendSNBTCompoundBytes(&buf, raw, 1, true, &budget) {
		return ""
	}
	return string(buf)
}

const (
	maxSNBTDepth       = 32
	maxSNBTOutputBytes = 1 << 20
)

func formatSNBTKey(key string) string {
	if isSNBTWordKey(key) {
		return key
	}
	return strconv.Quote(key)
}

func isSNBTWordKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		if c >= 128 || !r1703SNBTWordChar[c] {
			return false
		}
	}
	return true
}

func appendSNBTKey(b *strings.Builder, key string) {
	if isSNBTWordKey(key) {
		b.WriteString(key)
		return
	}
	var scratch [64]byte
	b.Write(strconv.AppendQuote(scratch[:0], key))
}

func r1703AppendSNBTKeyBytes(buf *[]byte, key string, budget *int) bool {
	if isSNBTWordKey(key) {
		if len(key) > *budget {
			return false
		}
		*buf = append(*buf, key...)
		*budget -= len(key)
		return true
	}
	if len(key)+2 > *budget {
		return false
	}
	prev := len(*buf)
	*buf = strconv.AppendQuote(*buf, key)
	wrote := len(*buf) - prev
	if wrote > *budget {
		*buf = (*buf)[:prev]
		return false
	}
	*budget -= wrote
	return true
}

func snbtTruncate(b *strings.Builder, n int) {
	s := b.String()[:n]
	b.Reset()
	b.WriteString(s)
}

func r1703SortKeys(keys []string) {
	switch len(keys) {
	case 0, 1:
		return
	case 2:
		if keys[1] < keys[0] {
			keys[0], keys[1] = keys[1], keys[0]
		}
		return
	default:
		if len(keys) <= 16 {
			for i := 1; i < len(keys); i++ {
				k := keys[i]
				j := i - 1
				for j >= 0 && keys[j] > k {
					keys[j+1] = keys[j]
					j--
				}
				keys[j+1] = k
			}
			return
		}
		slices.Sort(keys)
	}
}

func r1703AppendSNBTCompoundBytes(buf *[]byte, raw nbtCompound, depth int, skipEntityRootKeys bool, budget *int) bool {
	var stackKeys [16]string
	var keys []string
	if len(raw) <= len(stackKeys) {
		keys = stackKeys[:0]
	} else {
		keys = make([]string, 0, len(raw))
	}
	for key := range raw {
		if skipEntityRootKeys && (key == "id" || key == "pos") {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		if skipEntityRootKeys {
			return false
		}
		if *budget < 2 {
			return false
		}
		*buf = append(*buf, '{', '}')
		*budget -= 2
		return true
	}
	if *budget < 2 {
		return false
	}
	r1703SortKeys(keys)
	start := len(*buf)
	startBudget := *budget
	*buf = append(*buf, '{')
	*budget--
	wrote := false
	for _, key := range keys {
		prevLen := len(*buf)
		prevBudget := *budget
		if wrote {
			if *budget < 2 {
				break
			}
			*buf = append(*buf, ',')
			*budget--
		}
		keyBudget := *budget - 2 // reserve ':' + closing '}'
		if keyBudget <= 0 {
			*buf = (*buf)[:prevLen]
			*budget = prevBudget
			break
		}
		if !r1703AppendSNBTKeyBytes(buf, key, &keyBudget) {
			*buf = (*buf)[:prevLen]
			*budget = prevBudget
			break
		}
		*buf = append(*buf, ':')
		*budget = keyBudget + 1 // restore reserved closing '}'
		if *budget <= 1 {
			*buf = (*buf)[:prevLen]
			*budget = prevBudget
			break
		}
		childBudget := *budget - 1 // reserve closing '}'
		if !r1703AppendSNBTValueBytes(buf, raw[key], depth, &childBudget) {
			*buf = (*buf)[:prevLen]
			*budget = prevBudget
			break
		}
		*budget = childBudget
		wrote = true
	}
	if !wrote && skipEntityRootKeys {
		*buf = (*buf)[:start]
		*budget = startBudget
		return false
	}
	if *budget < 1 {
		*buf = (*buf)[:start]
		*budget = startBudget
		return false
	}
	*buf = append(*buf, '}')
	*budget--
	return true
}

func nbtValueToSNBT(value any) (string, bool) {
	return nbtValueToSNBTDepth(value, 0)
}

func nbtValueToSNBTDepth(value any, depth int) (string, bool) {
	var buf []byte
	if pooled := r1703SNBTBufPool.Get(); pooled != nil {
		p := pooled.(*[]byte)
		buf = (*p)[:0]
		defer func() {
			if cap(buf) <= 64<<10 {
				*p = buf[:0]
				r1703SNBTBufPool.Put(p)
			}
		}()
	} else {
		buf = make([]byte, 0, 64)
		p := &buf
		defer func() {
			if cap(*p) <= 64<<10 {
				*p = (*p)[:0]
				r1703SNBTBufPool.Put(p)
			}
		}()
	}
	budget := maxSNBTOutputBytes
	if !r1703AppendSNBTValueBytes(&buf, value, depth, &budget) {
		return "", false
	}
	return string(buf), true
}

func r1703AppendSNBTIntBytes(buf *[]byte, value int64, suffix byte, budget *int) bool {
	prev := len(*buf)
	*buf = strconv.AppendInt(*buf, value, 10)
	if suffix != 0 {
		*buf = append(*buf, suffix)
	}
	need := len(*buf) - prev
	if need > *budget {
		*buf = (*buf)[:prev]
		return false
	}
	*budget -= need
	return true
}

func r1703AppendSNBTFloatBytes(buf *[]byte, value float64, bits int, suffix byte, budget *int) bool {
	prev := len(*buf)
	*buf = strconv.AppendFloat(*buf, value, 'g', -1, bits)
	*buf = append(*buf, suffix)
	need := len(*buf) - prev
	if need > *budget {
		*buf = (*buf)[:prev]
		return false
	}
	*budget -= need
	return true
}

func r1703AppendSNBTValueBytes(buf *[]byte, value any, depth int, budget *int) bool {
	if depth > maxSNBTDepth || *budget <= 0 {
		return false
	}
	switch typed := value.(type) {
	case string:
		if len(typed)+2 > *budget {
			return false
		}
		prev := len(*buf)
		*buf = strconv.AppendQuote(*buf, typed)
		need := len(*buf) - prev
		if need > *budget {
			*buf = (*buf)[:prev]
			return false
		}
		*budget -= need
		return true
	case int8:
		return r1703AppendSNBTIntBytes(buf, int64(typed), 'b', budget)
	case int16:
		return r1703AppendSNBTIntBytes(buf, int64(typed), 's', budget)
	case int32:
		return r1703AppendSNBTIntBytes(buf, int64(typed), 0, budget)
	case int64:
		return r1703AppendSNBTIntBytes(buf, typed, 'L', budget)
	case float32:
		return r1703AppendSNBTFloatBytes(buf, float64(typed), 32, 'f', budget)
	case float64:
		return r1703AppendSNBTFloatBytes(buf, typed, 64, 'd', budget)
	case bool:
		if *budget < 2 {
			return false
		}
		if typed {
			*buf = append(*buf, '1', 'b')
		} else {
			*buf = append(*buf, '0', 'b')
		}
		*budget -= 2
		return true
	case []byte:
		if *budget < 4 {
			return false
		}
		*buf = append(*buf, '[', 'B', ';')
		*budget -= 3
		for i, item := range typed {
			prev := len(*buf)
			if i > 0 {
				*buf = append(*buf, ',')
			}
			*buf = strconv.AppendInt(*buf, int64(int8(item)), 10)
			*buf = append(*buf, 'b')
			need := len(*buf) - prev
			if need > *budget-1 {
				*buf = (*buf)[:prev]
				break
			}
			*budget -= need
		}
		*buf = append(*buf, ']')
		*budget--
		return true
	case []int32:
		if *budget < 4 {
			return false
		}
		*buf = append(*buf, '[', 'I', ';')
		*budget -= 3
		for i, item := range typed {
			prev := len(*buf)
			if i > 0 {
				*buf = append(*buf, ',')
			}
			*buf = strconv.AppendInt(*buf, int64(item), 10)
			need := len(*buf) - prev
			if need > *budget-1 {
				*buf = (*buf)[:prev]
				break
			}
			*budget -= need
		}
		*buf = append(*buf, ']')
		*budget--
		return true
	case []int64:
		if *budget < 4 {
			return false
		}
		*buf = append(*buf, '[', 'L', ';')
		*budget -= 3
		for i, item := range typed {
			prev := len(*buf)
			if i > 0 {
				*buf = append(*buf, ',')
			}
			*buf = strconv.AppendInt(*buf, item, 10)
			*buf = append(*buf, 'L')
			need := len(*buf) - prev
			if need > *budget-1 {
				*buf = (*buf)[:prev]
				break
			}
			*budget -= need
		}
		*buf = append(*buf, ']')
		*budget--
		return true
	case []any:
		if *budget < 2 {
			return false
		}
		*buf = append(*buf, '[')
		*budget--
		wrote := false
		for _, item := range typed {
			prevLen := len(*buf)
			prevBudget := *budget
			if wrote {
				if *budget < 2 {
					break
				}
				*buf = append(*buf, ',')
				*budget--
			}
			if *budget <= 1 {
				*buf = (*buf)[:prevLen]
				*budget = prevBudget
				break
			}
			childBudget := *budget - 1 // reserve closing ']'
			if !r1703AppendSNBTValueBytes(buf, item, depth+1, &childBudget) {
				*buf = (*buf)[:prevLen]
				*budget = prevBudget
				break
			}
			*budget = childBudget
			wrote = true
		}
		*buf = append(*buf, ']')
		*budget--
		return true
	case nbtCompound:
		return r1703AppendSNBTCompoundBytes(buf, typed, depth+1, false, budget)
	case map[string]any:
		return r1703AppendSNBTCompoundBytes(buf, nbtCompound(typed), depth+1, false, budget)
	}
	return false
}

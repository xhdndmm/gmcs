//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"gmcs/internal/protocol"
)

const (
	dataStorageFileName = "data_storage.json"
	// maxDataStorageBytes 限制所有 /data storage 命名空间序列化后的总大小，防止内存与磁盘耗尽。
	maxDataStorageBytes      = 4 << 20
	maxDataStorageNamespaces = 1024
	maxDataStorageSNBTNodes  = 8192
)

// isValidDataStorageID validates a normalized resource-location storage ID against traversal and control chars.
func isValidDataStorageID(id string) bool {
	if id == "" || len(id) > 256 {
		return false
	}
	colon := strings.IndexByte(id, ':')
	if colon <= 0 || colon >= len(id)-1 || strings.IndexByte(id[colon+1:], ':') >= 0 {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c <= ' ' || c >= 0x7f || c == '\\' {
			return false
		}
	}
	pathPart := id[colon+1:]
	if strings.HasPrefix(pathPart, "/") || strings.HasSuffix(pathPart, "/") || strings.Contains(pathPart, "//") {
		return false
	}
	for _, seg := range strings.Split(pathPart, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// normalizeDataStorageID 把 /data storage 的命名空间 ID 归一化（无冒号时补 minecraft:）。
func normalizeDataStorageID(raw string) string {
	if raw == "" {
		return ""
	}
	hasColon := false
	clean := true
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == ':' {
			hasColon = true
		} else if c >= 'A' && c <= 'Z' || c <= ' ' || c >= 0x7f {
			clean = false
			break
		}
	}
	if clean {
		if hasColon {
			return raw
		}
		return "minecraft:" + raw
	}
	id := strings.ToLower(strings.TrimSpace(raw))
	if id == "" {
		return ""
	}
	if strings.IndexByte(id, ':') < 0 {
		return "minecraft:" + id
	}
	return id
}

// loadDataStorage 从世界目录加载 data_storage.json；文件不存在时跳过。
func (s *Server) loadDataStorage() error {
	if s.config.WorldDir == "" {
		return nil
	}
	path := filepath.Join(s.config.WorldDir, dataStorageFileName)
	lfi, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	if !lfi.Mode().IsRegular() {
		return fmt.Errorf("拒绝读取非常规文件 %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("拒绝读取非常规文件 %s", path)
	}
	content, err := io.ReadAll(io.LimitReader(f, maxDataStorageBytes+1))
	if err != nil {
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	if len(content) > maxDataStorageBytes {
		return fmt.Errorf("%s 超过最大允许大小 %d 字节", path, maxDataStorageBytes)
	}
	var loaded map[string]map[string]any
	if err := json.Unmarshal(content, &loaded); err != nil {
		return fmt.Errorf("解析 %s：%w", path, err)
	}
	if len(loaded) > maxDataStorageNamespaces {
		return fmt.Errorf("%s 命名空间数量超过上限 %d", path, maxDataStorageNamespaces)
	}
	s.dataStorageMu.Lock()
	s.dataStorage = make(map[string]map[string]any, len(loaded))
	for id, comp := range loaded {
		nid := normalizeDataStorageID(id)
		if !isValidDataStorageID(nid) {
			continue
		}
		if comp == nil {
			comp = make(map[string]any)
		}
		s.dataStorage[nid] = cloneStorageValue(comp).(map[string]any)
	}
	s.dataStorageMu.Unlock()
	return nil
}

var (
	r1509DataStorageBufPool = sync.Pool{
		New: func() any {
			return bytes.NewBuffer(make([]byte, 0, 4096))
		},
	}
	r1509ErrDataStorageLimit = errors.New("data storage size limit exceeded")
)

type r1509LimitCountWriter struct {
	n     int
	limit int
}

func (w *r1509LimitCountWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	if w.n > w.limit {
		return 0, r1509ErrDataStorageLimit
	}
	return len(p), nil
}

// saveDataStorage 原子保存所有 /data storage 命名空间数据到 data_storage.json。
func (s *Server) saveDataStorage() error {
	if s.config.WorldDir == "" {
		return nil
	}
	s.dataStorageMu.RLock()
	if len(s.dataStorage) == 0 {
		s.dataStorageMu.RUnlock()
		path := filepath.Join(s.config.WorldDir, dataStorageFileName)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	// 在持有读锁期间完成深层遍历序列化，避免浅拷贝后并发修改内层 map 触发运行时 panic。
	buf := r1509DataStorageBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	err := enc.Encode(s.dataStorage)
	s.dataStorageMu.RUnlock()
	if err != nil {
		if buf.Cap() <= maxDataStorageBytes {
			r1509DataStorageBufPool.Put(buf)
		}
		return err
	}
	content := buf.Bytes()
	// json.Encoder.Encode appends a trailing '\n'; trim it to match json.MarshalIndent output exactly.
	if len(content) > 0 && content[len(content)-1] == '\n' {
		content = content[:len(content)-1]
	}
	if len(content) > maxDataStorageBytes {
		if buf.Cap() <= maxDataStorageBytes {
			r1509DataStorageBufPool.Put(buf)
		}
		return fmt.Errorf("data storage 超过最大允许大小 %d 字节", maxDataStorageBytes)
	}
	path := filepath.Join(s.config.WorldDir, dataStorageFileName)
	tmpFile, err := os.CreateTemp(s.config.WorldDir, dataStorageFileName+".tmp-*")
	if err != nil {
		if buf.Cap() <= maxDataStorageBytes {
			r1509DataStorageBufPool.Put(buf)
		}
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	_, writeErr := tmpFile.Write(content)
	if buf.Cap() <= maxDataStorageBytes {
		r1509DataStorageBufPool.Put(buf)
	}
	if writeErr != nil {
		_ = tmpFile.Close()
		return writeErr
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// dataStorageExceedsLimitLocked 校验当前 dataStorage 序列化后是否超出总大小上限（调用方须持锁）。
func (s *Server) dataStorageExceedsLimitLocked() bool {
	// Allow +1 for the trailing newline added by json.Encoder.Encode.
	w := r1509LimitCountWriter{limit: maxDataStorageBytes + 1}
	err := json.NewEncoder(&w).Encode(s.dataStorage)
	if err != nil {
		return true
	}
	return w.n-1 > maxDataStorageBytes
}

// handleDataGetStorage 实现 /data get storage <id> [<path>] [<scale>]。
func (s *Server) handleDataGetStorage(player *session, fields []string) {
	if len(fields) < 3 || len(fields) > 5 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data get storage <id> [路径] [缩放]"))
		return
	}
	id := normalizeDataStorageID(fields[2])
	if !isValidDataStorageID(id) {
		player.tryWrite(protocol.EncodeSystemChat("Storage ID 无效：" + fields[2]))
		return
	}
	path := ""
	if len(fields) >= 4 {
		path = fields[3]
	}
	hasScale := len(fields) == 5
	var scale float64 = 1
	if hasScale {
		parsedScale, err := strconv.ParseFloat(fields[4], 64)
		if err != nil || math.IsNaN(parsedScale) || math.IsInf(parsedScale, 0) {
			player.tryWrite(protocol.EncodeSystemChat("缩放系数无效：" + fields[4]))
			return
		}
		scale = parsedScale
	}
	s.dataStorageMu.RLock()
	root := s.dataStorage[id]
	var val any
	var exists bool
	var err error
	if path == "" {
		if root == nil {
			val = map[string]any{}
		} else {
			val = cloneStorageValue(root)
		}
		exists = true
	} else if root != nil {
		val, exists, err = storageGetPath(root, path)
		if exists && err == nil {
			val = cloneStorageValue(val)
		}
	}
	s.dataStorageMu.RUnlock()

	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if !exists {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage %s 中未找到路径 %s。", id, path)))
		return
	}
	if hasScale {
		num, ok := storageAsFloat64(val)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("指定路径的值不是数值，无法按缩放系数读取。"))
			return
		}
		scaled := int64(math.Floor(num * scale))
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage %s has the following contents after scale factor of %v: %d", id, scale, scaled)))
		return
	}
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage %s has the following contents: %s", id, formatStorageSNBT(val))))
}

// handleDataStorageMutation 实现 /data merge|modify|remove storage <id> ...。
func (s *Server) handleDataStorageMutation(player *session, source commandSource, action string, fields []string) bool {
	if len(fields) < 4 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/data " + action + " storage <id> ..."))
		return true
	}
	id := normalizeDataStorageID(fields[2])
	if !isValidDataStorageID(id) {
		player.tryWrite(protocol.EncodeSystemChat("Storage ID 无效：" + fields[2]))
		return true
	}
	switch action {
	case "merge":
		if len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data merge storage <id> <NBT>"))
			return true
		}
		val, err := parseStorageSNBTValue(fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("NBT 语法错误：" + err.Error()))
			return true
		}
		comp, ok := val.(map[string]any)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("/data merge storage 需要 Compound NBT（{...}）。"))
			return true
		}
		s.dataStorageMu.Lock()
		if s.dataStorage == nil {
			s.dataStorage = make(map[string]map[string]any)
		}
		oldRoot, existed := s.dataStorage[id]
		if !existed && len(s.dataStorage) >= maxDataStorageNamespaces {
			s.dataStorageMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage 命名空间数量超过上限（%d），修改已拒绝。", maxDataStorageNamespaces)))
			return true
		}
		var candidate map[string]any
		if oldRoot != nil {
			candidate = cloneStorageValue(oldRoot).(map[string]any)
		} else {
			candidate = make(map[string]any)
		}
		mergeStorageCompound(candidate, comp)
		s.dataStorage[id] = candidate
		overLimit := s.dataStorageExceedsLimitLocked()
		if overLimit {
			if existed {
				s.dataStorage[id] = oldRoot
			} else {
				delete(s.dataStorage, id)
			}
		}
		s.dataStorageMu.Unlock()
		if overLimit {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage 总大小超过上限（%d 字节），修改已拒绝。", maxDataStorageBytes)))
			return true
		}
		_ = s.saveDataStorage()
		player.tryWrite(protocol.EncodeSystemChat("Modified storage " + id))
		return true

	case "remove":
		if len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data remove storage <id> <路径>"))
			return true
		}
		s.dataStorageMu.Lock()
		root := s.dataStorage[id]
		var removed bool
		var err error
		if root != nil {
			removed, err = storageRemovePath(root, fields[3])
		}
		s.dataStorageMu.Unlock()
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		if !removed {
			player.tryWrite(protocol.EncodeSystemChat("未找到可移除的路径：" + fields[3]))
			return true
		}
		_ = s.saveDataStorage()
		player.tryWrite(protocol.EncodeSystemChat("Modified storage " + id))
		return true

	case "modify":
		if len(fields) < 6 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/data modify storage <id> <路径> set|merge|append|prepend|insert <下标> value <NBT>|from ..."))
			return true
		}
		targetPath := fields[3]
		op := strings.ToLower(fields[4])
		idx := 5
		insertIdx := 0
		if op == "insert" {
			if len(fields) < 7 {
				player.tryWrite(protocol.EncodeSystemChat("用法：/data modify storage <id> <路径> insert <下标> value <NBT>|from ..."))
				return true
			}
			parsedIdx, err := strconv.Atoi(fields[5])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("insert 下标无效：" + fields[5]))
				return true
			}
			insertIdx = parsedIdx
			idx = 6
		}
		switch op {
		case "set", "merge", "append", "prepend", "insert":
		default:
			player.tryWrite(protocol.EncodeSystemChat("不支持的 modify 操作：" + fields[4]))
			return true
		}
		if idx >= len(fields) {
			player.tryWrite(protocol.EncodeSystemChat("缺少 value 或 from 来源。"))
			return true
		}
		var newVal any
		var err error
		if strings.EqualFold(fields[idx], "value") {
			if idx+1 >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat("value 缺少 NBT 参数。"))
				return true
			}
			raw := strings.Join(fields[idx+1:], " ")
			newVal, err = parseStorageSNBTValue(raw)
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("NBT 语法错误：" + err.Error()))
				return true
			}
		} else if strings.EqualFold(fields[idx], "from") {
			raw, srcErr := s.commandDataModifySource(player, source, fields[idx:])
			if srcErr != nil {
				player.tryWrite(protocol.EncodeSystemChat(srcErr.Error()))
				return true
			}
			newVal, err = parseStorageSNBTValue(raw)
			if err != nil {
				newVal = raw
			}
		} else {
			player.tryWrite(protocol.EncodeSystemChat("期望 value 或 from，收到：" + fields[idx]))
			return true
		}

		s.dataStorageMu.Lock()
		if s.dataStorage == nil {
			s.dataStorage = make(map[string]map[string]any)
		}
		oldRoot, existed := s.dataStorage[id]
		if !existed && len(s.dataStorage) >= maxDataStorageNamespaces {
			s.dataStorageMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage 命名空间数量超过上限（%d），修改已拒绝。", maxDataStorageNamespaces)))
			return true
		}
		var candidate map[string]any
		if oldRoot != nil {
			candidate = cloneStorageValue(oldRoot).(map[string]any)
		} else {
			candidate = make(map[string]any)
		}
		err = storageModifyPath(candidate, targetPath, op, insertIdx, newVal)
		overLimit := false
		if err == nil {
			s.dataStorage[id] = candidate
			overLimit = s.dataStorageExceedsLimitLocked()
			if overLimit {
				if existed {
					s.dataStorage[id] = oldRoot
				} else {
					delete(s.dataStorage, id)
				}
			}
		}
		s.dataStorageMu.Unlock()
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return true
		}
		if overLimit {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("Storage 总大小超过上限（%d 字节），修改已拒绝。", maxDataStorageBytes)))
			return true
		}
		_ = s.saveDataStorage()
		player.tryWrite(protocol.EncodeSystemChat("Modified storage " + id))
		return true
	}
	return false
}

// storageValueSNBTForModify 供 /data modify ... from storage <id> [<path>] 读取 SNBT 值。
func (s *Server) storageValueSNBTForModify(rawID, path string) (string, error) {
	id := normalizeDataStorageID(rawID)
	s.dataStorageMu.RLock()
	defer s.dataStorageMu.RUnlock()
	root := s.dataStorage[id]
	if path == "" {
		if root == nil {
			return "{}", nil
		}
		return formatStorageSNBT(root), nil
	}
	if root == nil {
		return "", fmt.Errorf("storage %s 不存在路径 %s", id, path)
	}
	val, ok, err := storageGetPath(root, path)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("storage %s 不存在路径 %s", id, path)
	}
	return formatStorageSNBT(val), nil
}

type storagePathSeg struct {
	key      string
	hasIndex bool
	index    int
}

const maxStoragePathCacheEntries = 512

var (
	storagePathCacheMu       sync.RWMutex
	storagePathCache         = make(map[string][]storagePathSeg, 64)
	r1509StoragePathSnapshot atomic.Pointer[map[string][]storagePathSeg]
)

func parseStoragePath(path string) ([]storagePathSeg, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("路径不能为空")
	}
	if snap := r1509StoragePathSnapshot.Load(); snap != nil {
		if cached, ok := (*snap)[path]; ok {
			return cached, nil
		}
	}

	segs := make([]storagePathSeg, 0, strings.Count(path, ".")+strings.Count(path, "[")+1)
	rest := path
	for {
		dot := strings.IndexByte(rest, '.')
		var part string
		if dot < 0 {
			part = rest
			rest = ""
		} else {
			part = rest[:dot]
			rest = rest[dot+1:]
		}
		if part == "" {
			return nil, fmt.Errorf("无效路径：%s", path)
		}
		rem := part
		for rem != "" {
			if len(segs) >= maxDataStorageDepth {
				return nil, fmt.Errorf("路径深度超过上限 %d：%s", maxDataStorageDepth, path)
			}
			lb := strings.IndexByte(rem, '[')
			if lb < 0 {
				segs = append(segs, storagePathSeg{key: rem})
				break
			}
			if lb > 0 {
				segs = append(segs, storagePathSeg{key: rem[:lb]})
			}
			rb := strings.IndexByte(rem[lb:], ']')
			if rb < 0 {
				return nil, fmt.Errorf("路径括号未闭合：%s", path)
			}
			idxStr := strings.TrimSpace(rem[lb+1 : lb+rb])
			idx, err := strconv.Atoi(idxStr)
			if err != nil {
				return nil, fmt.Errorf("无效列表下标 %q", idxStr)
			}
			segs = append(segs, storagePathSeg{hasIndex: true, index: idx})
			rem = rem[lb+rb+1:]
		}
		if dot < 0 {
			break
		}
	}

	storagePathCacheMu.Lock()
	if existing, ok := storagePathCache[path]; ok {
		storagePathCacheMu.Unlock()
		return existing, nil
	}
	if len(storagePathCache) >= maxStoragePathCacheEntries {
		clear(storagePathCache)
	}
	storagePathCache[path] = segs
	next := make(map[string][]storagePathSeg, len(storagePathCache))
	for k, v := range storagePathCache {
		next[k] = v
	}
	r1509StoragePathSnapshot.Store(&next)
	storagePathCacheMu.Unlock()
	return segs, nil
}

func resolveSliceIndex(n, idx int) (int, bool) {
	if idx < 0 {
		idx = n + idx
	}
	if idx < 0 || idx >= n {
		return 0, false
	}
	return idx, true
}

func storageGetPath(root map[string]any, path string) (any, bool, error) {
	segs, err := parseStoragePath(path)
	if err != nil {
		return nil, false, err
	}
	var cur any = root
	for _, seg := range segs {
		if seg.hasIndex {
			list, ok := cur.([]any)
			if !ok {
				return nil, false, nil
			}
			i, ok := resolveSliceIndex(len(list), seg.index)
			if !ok {
				return nil, false, nil
			}
			cur = list[i]
		} else {
			m, ok := cur.(map[string]any)
			if !ok {
				return nil, false, nil
			}
			next, exists := m[seg.key]
			if !exists {
				return nil, false, nil
			}
			cur = next
		}
	}
	return cur, true, nil
}

func storageModifyPath(root map[string]any, path, op string, insertIdx int, val any) error {
	segs, err := parseStoragePath(path)
	if err != nil {
		return err
	}
	var cur any = root
	for i := 0; i < len(segs)-1; i++ {
		seg := segs[i]
		if seg.hasIndex {
			list, ok := cur.([]any)
			if !ok {
				return fmt.Errorf("路径 %s 中间节点不是列表", path)
			}
			idx, ok := resolveSliceIndex(len(list), seg.index)
			if !ok {
				return fmt.Errorf("列表下标越界：%d", seg.index)
			}
			cur = list[idx]
		} else {
			m, ok := cur.(map[string]any)
			if !ok {
				return fmt.Errorf("路径 %s 中间节点不是 Compound", path)
			}
			next, exists := m[seg.key]
			if !exists {
				nextMap := make(map[string]any)
				m[seg.key] = nextMap
				next = nextMap
			}
			cur = next
		}
	}
	last := segs[len(segs)-1]
	applyOp := func(existing any, hasExisting bool) (any, error) {
		switch op {
		case "set":
			return cloneStorageValue(val), nil
		case "merge":
			srcComp, ok := val.(map[string]any)
			if !ok {
				return nil, errors.New("merge 操作需要 Compound 值")
			}
			if !hasExisting {
				return cloneStorageValue(srcComp), nil
			}
			dstComp, ok := existing.(map[string]any)
			if !ok {
				return nil, errors.New("目标路径不是 Compound，无法 merge")
			}
			mergeStorageCompound(dstComp, srcComp)
			return dstComp, nil
		case "append", "prepend", "insert":
			var list []any
			if hasExisting {
				var ok bool
				list, ok = existing.([]any)
				if !ok {
					return nil, fmt.Errorf("目标路径不是列表，无法执行 %s", op)
				}
			}
			item := cloneStorageValue(val)
			switch op {
			case "append":
				return append(list, item), nil
			case "prepend":
				out := make([]any, len(list)+1)
				out[0] = item
				copy(out[1:], list)
				return out, nil
			case "insert":
				pos := insertIdx
				if pos < 0 {
					pos = len(list) + pos
				}
				if pos < 0 || pos > len(list) {
					return nil, fmt.Errorf("insert 下标越界：%d", insertIdx)
				}
				out := make([]any, len(list)+1)
				copy(out, list[:pos])
				out[pos] = item
				copy(out[pos+1:], list[pos:])
				return out, nil
			}
		}
		return nil, fmt.Errorf("不支持的操作：%s", op)
	}

	if last.hasIndex {
		list, ok := cur.([]any)
		if !ok {
			return fmt.Errorf("路径 %s 目标父节点不是列表", path)
		}
		idx, ok := resolveSliceIndex(len(list), last.index)
		if !ok {
			return fmt.Errorf("列表下标越界：%d", last.index)
		}
		updated, err := applyOp(list[idx], true)
		if err != nil {
			return err
		}
		list[idx] = updated
		return nil
	}
	m, ok := cur.(map[string]any)
	if !ok {
		return fmt.Errorf("路径 %s 目标父节点不是 Compound", path)
	}
	existing, exists := m[last.key]
	updated, err := applyOp(existing, exists)
	if err != nil {
		return err
	}
	m[last.key] = updated
	return nil
}

func storageRemovePath(root map[string]any, path string) (bool, error) {
	segs, err := parseStoragePath(path)
	if err != nil {
		return false, err
	}
	var parent any = root
	var parentMap map[string]any
	var parentKey string
	for i := 0; i < len(segs)-1; i++ {
		seg := segs[i]
		if seg.hasIndex {
			list, ok := parent.([]any)
			if !ok {
				return false, nil
			}
			idx, ok := resolveSliceIndex(len(list), seg.index)
			if !ok {
				return false, nil
			}
			parentMap = nil
			parent = list[idx]
		} else {
			m, ok := parent.(map[string]any)
			if !ok {
				return false, nil
			}
			next, exists := m[seg.key]
			if !exists {
				return false, nil
			}
			parentMap = m
			parentKey = seg.key
			parent = next
		}
	}
	last := segs[len(segs)-1]
	if last.hasIndex {
		list, ok := parent.([]any)
		if !ok {
			return false, nil
		}
		idx, ok := resolveSliceIndex(len(list), last.index)
		if !ok {
			return false, nil
		}
		if parentMap == nil {
			return false, errors.New("暂不支持移除嵌套多维列表的直接元素")
		}
		parentMap[parentKey] = append(list[:idx], list[idx+1:]...)
		return true, nil
	}
	m, ok := parent.(map[string]any)
	if !ok {
		return false, nil
	}
	if _, exists := m[last.key]; !exists {
		return false, nil
	}
	delete(m, last.key)
	return true, nil
}

const maxDataStorageDepth = 64

func mergeStorageCompound(dst, src map[string]any) {
	mergeStorageCompoundDepth(dst, src, 0)
}

func mergeStorageCompoundDepth(dst, src map[string]any, depth int) {
	if depth >= maxDataStorageDepth {
		return
	}
	for k, v := range src {
		if srcSub, ok := v.(map[string]any); ok {
			if dstSub, exists := dst[k].(map[string]any); exists {
				mergeStorageCompoundDepth(dstSub, srcSub, depth+1)
				continue
			}
		}
		dst[k] = cloneStorageValueDepth(v, depth+1)
	}
}

func cloneStorageValue(v any) any {
	return cloneStorageValueDepth(v, 0)
}

func cloneStorageValueDepth(v any, depth int) any {
	if depth > maxDataStorageDepth {
		return nil
	}
	switch typed := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[k] = cloneStorageValueDepth(val, depth+1)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, val := range typed {
			out[i] = cloneStorageValueDepth(val, depth+1)
		}
		return out
	default:
		return typed
	}
}

func storageAsFloat64(v any) (float64, bool) {
	switch typed := v.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case int32:
		return float64(typed), true
	default:
		return 0, false
	}
}

// parseStorageSNBTValue 解析简化的 SNBT 值（Compound、List、引号字符串、布尔与数值）。
func parseStorageSNBTValue(raw string) (any, error) {
	remaining := maxDataStorageSNBTNodes
	return parseStorageSNBTValueDepth(raw, 0, &remaining)
}

func parseStorageSNBTValueDepth(raw string, depth int, remaining *int) (any, error) {
	if depth > maxDataStorageDepth {
		return nil, fmt.Errorf("SNBT 嵌套深度超过上限 %d", maxDataStorageDepth)
	}
	if remaining != nil {
		if *remaining <= 0 {
			return nil, fmt.Errorf("SNBT 节点数超过上限 %d", maxDataStorageSNBTNodes)
		}
		*remaining--
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("空 SNBT 值")
	}
	switch raw[0] {
	case '{':
		if raw[len(raw)-1] != '}' {
			return nil, errors.New("Compound 缺少右括号 }")
		}
		body := strings.TrimSpace(raw[1 : len(raw)-1])
		out := make(map[string]any)
		if body == "" {
			return out, nil
		}
		for _, entry := range splitTopLevel(body, ',') {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			colon := indexTopLevelColon(entry)
			if colon < 0 {
				return nil, fmt.Errorf("无效 Compound 字段：%s", entry)
			}
			key := unquoteSNBTKey(strings.TrimSpace(entry[:colon]))
			val, err := parseStorageSNBTValueDepth(entry[colon+1:], depth+1, remaining)
			if err != nil {
				return nil, err
			}
			out[key] = val
		}
		return out, nil
	case '[':
		if raw[len(raw)-1] != ']' {
			return nil, errors.New("List 缺少右括号 ]")
		}
		body := strings.TrimSpace(raw[1 : len(raw)-1])
		out := make([]any, 0)
		if body == "" {
			return out, nil
		}
		for _, elem := range splitTopLevel(body, ',') {
			elem = strings.TrimSpace(elem)
			if elem == "" {
				continue
			}
			val, err := parseStorageSNBTValueDepth(elem, depth+1, remaining)
			if err != nil {
				return nil, err
			}
			out = append(out, val)
		}
		return out, nil
	case '"', '\'':
		quote := raw[0]
		if len(raw) < 2 || raw[len(raw)-1] != quote {
			return nil, errors.New("字符串引号未闭合")
		}
		inner := raw[1 : len(raw)-1]
		if strings.IndexByte(inner, '\\') < 0 {
			return inner, nil
		}
		var b strings.Builder
		b.Grow(len(inner))
		escaped := false
		for i := 0; i < len(inner); i++ {
			ch := inner[i]
			if escaped {
				b.WriteByte(ch)
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			b.WriteByte(ch)
		}
		return b.String(), nil
	default:
		if raw == "true" {
			return true, nil
		}
		if raw == "false" {
			return false, nil
		}
		// 去掉常见 SNBT 数值后缀（b/s/l/f/d）
		numStr := raw
		if len(numStr) > 1 {
			switch numStr[len(numStr)-1] {
			case 'b', 'B', 's', 'S', 'l', 'L', 'f', 'F', 'd', 'D':
				numStr = numStr[:len(numStr)-1]
			}
		}
		if f, err := strconv.ParseFloat(numStr, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return f, nil
		}
		return raw, nil
	}
}

func indexTopLevelColon(s string) int {
	depth := 0
	var quote byte
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '{', '[':
			depth++
		case '}', ']':
			depth--
		case ':':
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func unquoteSNBTKey(key string) string {
	if len(key) >= 2 && (key[0] == '"' || key[0] == '\'') && key[len(key)-1] == key[0] {
		return key[1 : len(key)-1]
	}
	return key
}

var r1509SNBTBuilderPool = sync.Pool{
	New: func() any {
		return new(strings.Builder)
	},
}

const r1509MaxPooledSNBTCap = 64 << 10

func formatStorageSNBT(v any) string {
	b := r1509SNBTBuilderPool.Get().(*strings.Builder)
	b.Reset()
	writeStorageSNBTDepth(b, v, 0)
	out := b.String()
	if b.Cap() <= r1509MaxPooledSNBTCap {
		r1509SNBTBuilderPool.Put(b)
	}
	return out
}

func r1509IsSimpleSNBTString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c >= 0x7f || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

func writeStorageSNBTDepth(b *strings.Builder, v any, depth int) {
	if depth > maxDataStorageDepth {
		b.WriteString("{...}")
		return
	}
	switch typed := v.(type) {
	case map[string]any:
		if len(typed) == 0 {
			b.WriteString("{}")
			return
		}
		var keyStack [16]string
		var keys []string
		if len(typed) <= len(keyStack) {
			keys = keyStack[:0]
		} else {
			keys = make([]string, 0, len(typed))
		}
		for k := range typed {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		b.WriteByte('{')
		for i, k := range keys {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString(k)
			b.WriteString(": ")
			writeStorageSNBTDepth(b, typed[k], depth+1)
		}
		b.WriteByte('}')
	case []any:
		if len(typed) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteByte('[')
		for i, elem := range typed {
			if i > 0 {
				b.WriteString(", ")
			}
			writeStorageSNBTDepth(b, elem, depth+1)
		}
		b.WriteByte(']')
	case string:
		if r1509IsSimpleSNBTString(typed) {
			b.WriteByte('"')
			b.WriteString(typed)
			b.WriteByte('"')
			return
		}
		b.WriteString(strconv.Quote(typed))
	case bool:
		if typed {
			b.WriteString("1b")
		} else {
			b.WriteString("0b")
		}
	case float64:
		var numBuf [32]byte
		if typed == math.Trunc(typed) && typed >= math.MinInt64 && typed <= math.MaxInt64 {
			b.Write(strconv.AppendInt(numBuf[:0], int64(typed), 10))
			return
		}
		b.Write(strconv.AppendFloat(numBuf[:0], typed, 'g', -1, 64))
		b.WriteByte('d')
	case int:
		var numBuf [24]byte
		b.Write(strconv.AppendInt(numBuf[:0], int64(typed), 10))
	case int64:
		var numBuf [24]byte
		b.Write(strconv.AppendInt(numBuf[:0], typed, 10))
	case int32:
		var numBuf [16]byte
		b.Write(strconv.AppendInt(numBuf[:0], int64(typed), 10))
	default:
		b.WriteString(fmt.Sprint(typed))
	}
}

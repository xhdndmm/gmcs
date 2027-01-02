//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"cmp"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// 原版玩家统计/进度 JSON 兼容层。
//
// 原版（1.21.11）把玩家统计与进度分别保存在世界目录下的
// stats/<uuid>.json 与 advancements/<uuid>.json，而不是 playerdata/<uuid>.dat
// 的 NBT 里。gmcs 的主存储仍是 players.json；写入玩家数据时把统计与进度
// 镜像到这两个原版 JSON 文件，players.json 缺少对应字段（或玩家记录完全
// 不存在）时从原版 JSON 读取，使原版世界存档与 gmcs 存档可以互相读取统计
// 与进度。
//
// 已知边界：
//   - 进度条件的时间戳不保存在 players.json，写出时统一写成保存时刻；
//     读取只关心“已完成条件”，不比较时间先后。
//   - 原版 JSON 中 gmcs 未接入的自定义统计/未知注册条目在读取时跳过，
//     不会伪造为已支持。
//   - 只镜像 stats 与 advancements 两个文件，不读写 playerdata/<uuid>.dat。

const vanillaPlayerStatsDir = "stats"
const vanillaPlayerAdvancementsDir = "advancements"

// vanillaStatsFile 是 stats/<uuid>.json 的结构。
type vanillaStatsFile struct {
	DataVersion int32                       `json:"DataVersion"`
	Stats       map[string]map[string]int32 `json:"stats"`
}

// vanillaAdvancementsFile 是 advancements/<uuid>.json 的结构。
type vanillaAdvancementsFile struct {
	DataVersion int32                                 `json:"DataVersion"`
	Data        map[string]vanillaAdvancementProgress `json:"Data"`
}

// vanillaAdvancementProgress 是单个进度的已完成条件。Conditions 的值在
// 原版是 ISO 风格时间戳字符串；gmcs 只保留“已完成”语义，读取时接受任意
// 非空值（字符串或对象），写出时写保存时刻。
type vanillaAdvancementProgress struct {
	Criteria map[string]json.RawMessage `json:"criteria"`
	Done     bool                       `json:"done"`
}

// vanillaPlayerFilePath 返回某个玩家原版 JSON 的路径。
func vanillaPlayerFilePath(worldDir, subdir string, uuid [16]byte) string {
	var name [37]byte
	hex.Encode(name[:32], uuid[:])
	copy(name[32:], ".json")
	if worldDir == "" {
		var b strings.Builder
		b.Grow(len(subdir) + 1 + len(name))
		b.WriteString(subdir)
		b.WriteByte(filepath.Separator)
		b.Write(name[:])
		return b.String()
	}
	var b strings.Builder
	b.Grow(len(worldDir) + 1 + len(subdir) + 1 + len(name))
	b.WriteString(worldDir)
	if !os.IsPathSeparator(worldDir[len(worldDir)-1]) {
		b.WriteByte(filepath.Separator)
	}
	b.WriteString(subdir)
	b.WriteByte(filepath.Separator)
	b.Write(name[:])
	return b.String()
}

// vanillaNamespaced 给缺少命名空间的注册名补上 minecraft:。
func vanillaNamespaced(name string) string {
	name = strings.TrimSpace(name)
	if name == "" || strings.IndexByte(name, ':') >= 0 {
		return name
	}
	return "minecraft:" + name
}

const maxVanillaPlayerJSONSize int64 = 16 << 20

// readVanillaPlayerStats 从 stats/<uuid>.json 读取统计。文件不存在时返回
// (nil, nil)；JSON 损坏时返回错误，由调用方记录并继续按无统计处理。
func readVanillaPlayerStats(worldDir string, uuid [16]byte) ([]storedStat, error) {
	path := vanillaPlayerFilePath(worldDir, vanillaPlayerStatsDir, uuid)
	content, err := readRegularFileBounded(path, maxVanillaPlayerJSONSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取 %s：%w", path, err)
	}
	var file vanillaStatsFile
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, fmt.Errorf("解析 %s：%w", path, err)
	}
	total := 0
	for _, entries := range file.Stats {
		total += len(entries)
	}
	out := make([]storedStat, 0, total)
	for rawCategory, entries := range file.Stats {
		categoryName := strings.TrimPrefix(r1102ToLowerASCII(strings.TrimSpace(rawCategory)), "minecraft:")
		category, ok := statCategoryID(categoryName)
		if !ok {
			continue
		}
		for rawName, value := range entries {
			if value <= 0 {
				continue
			}
			name := vanillaNamespaced(r1102ToLowerASCII(strings.TrimSpace(rawName)))
			if _, ok := statRegistryID(category, name); !ok {
				continue
			}
			out = append(out, storedStat{
				Category: categoryName,
				Stat:     name,
				Value:    value,
			})
		}
	}
	sortStoredStats(out)
	return out, nil
}

// writeVanillaPlayerStats 把统计写入 stats/<uuid>.json；统计为空时写空
// stats 对象，覆盖可能存在的旧文件以保持与 players.json 一致。
func writeVanillaPlayerStats(worldDir string, uuid [16]byte, records []storedStat) error {
	file := vanillaStatsFile{
		DataVersion: vanillaDataVersion,
		Stats:       make(map[string]map[string]int32, min(len(records), 8)),
	}
	for _, record := range records {
		if record.Value <= 0 {
			continue
		}
		categoryName := strings.TrimPrefix(r1102ToLowerASCII(strings.TrimSpace(record.Category)), "minecraft:")
		if _, ok := statCategoryID(categoryName); !ok {
			continue
		}
		name := vanillaNamespaced(r1102ToLowerASCII(strings.TrimSpace(record.Stat)))
		if name == "" {
			continue
		}
		key := "minecraft:" + categoryName
		entries := file.Stats[key]
		if entries == nil {
			entries = make(map[string]int32)
			file.Stats[key] = entries
		}
		entries[name] = record.Value
	}
	buf, err := r1709MarshalIndentNewline(file)
	if err != nil {
		return err
	}
	defer r1709PutJSONBuf(buf)
	return writeAtomicFile(vanillaPlayerFilePath(worldDir, vanillaPlayerStatsDir, uuid), buf.Bytes(), 0o644)
}

// readVanillaPlayerAdvancements 从 advancements/<uuid>.json 读取进度。只
// 保留 criteria 中已完成的条目；done=false 但没有 criteria 的进度的无需
// 保存（players.json 只保存已完成条件）。
func readVanillaPlayerAdvancements(worldDir string, uuid [16]byte) ([]advancementProgressRecord, error) {
	path := vanillaPlayerFilePath(worldDir, vanillaPlayerAdvancementsDir, uuid)
	content, err := readRegularFileBounded(path, maxVanillaPlayerJSONSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取 %s：%w", path, err)
	}
	var file vanillaAdvancementsFile
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, fmt.Errorf("解析 %s：%w", path, err)
	}
	const (
		maxVanillaAdvancements        = 4096
		maxVanillaAdvancementCriteria = 1024
		maxVanillaAdvancementKeyLen   = 256
	)
	out := make([]advancementProgressRecord, 0, min(len(file.Data), maxVanillaAdvancements))
	for rawID, progress := range file.Data {
		if len(out) >= maxVanillaAdvancements {
			break
		}
		id := normalizeAdvancementID(rawID)
		if id == "" || len(id) > maxVanillaAdvancementKeyLen || len(progress.Criteria) == 0 {
			continue
		}
		criteria := make([]string, 0, min(len(progress.Criteria), maxVanillaAdvancementCriteria))
		for name, raw := range progress.Criteria {
			if len(criteria) >= maxVanillaAdvancementCriteria {
				break
			}
			name = strings.TrimSpace(name)
			if name == "" || len(name) > maxVanillaAdvancementKeyLen || !vanillaCriterionCompleted(raw) {
				continue
			}
			criteria = append(criteria, name)
		}
		if len(criteria) == 0 {
			continue
		}
		slices.Sort(criteria)
		out = append(out, advancementProgressRecord{ID: id, Criteria: criteria})
	}
	slices.SortFunc(out, func(a, b advancementProgressRecord) int { return cmp.Compare(a.ID, b.ID) })
	return out, nil
}

// vanillaCriterionCompleted 判断进度条件的时间戳值是否表示已完成。
// 原版写出的是非空时间戳字符串；也接受 {"achieved": ...} 形式的对象，
// null/空字符串视为未完成。
func vanillaCriterionCompleted(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, r1709NullJSON) {
		return false
	}
	if trimmed[0] == '"' {
		if len(trimmed) >= 2 && trimmed[len(trimmed)-1] == '"' && bytes.IndexByte(trimmed[1:len(trimmed)-1], '\\') < 0 {
			return len(bytes.TrimSpace(trimmed[1:len(trimmed)-1])) != 0
		}
		var text string
		if err := json.Unmarshal(trimmed, &text); err != nil {
			return false
		}
		return strings.TrimSpace(text) != ""
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return false
	}
	if len(object) == 0 {
		return true
	}
	for _, value := range object {
		val := bytes.TrimSpace(value)
		if len(val) != 0 && !bytes.Equal(val, r1709NullJSON) {
			return true
		}
	}
	return false
}

var r1709NullJSON = []byte("null")

// writeVanillaPlayerAdvancements 把进度写入 advancements/<uuid>.json。
// 条件时间戳使用保存时刻（UTC），格式与原版一致。
func writeVanillaPlayerAdvancements(worldDir string, uuid [16]byte, records []advancementProgressRecord) error {
	file := vanillaAdvancementsFile{
		DataVersion: vanillaDataVersion,
		Data:        make(map[string]vanillaAdvancementProgress, len(records)),
	}
	var tsBuf [29]byte // `"2006-01-02 15:04:05 +0000"` = 27 bytes
	ts := tsBuf[:0]
	ts = append(ts, '"')
	ts = time.Now().UTC().AppendFormat(ts, "2006-01-02 15:04:05 +0000")
	ts = append(ts, '"')
	timestamp := json.RawMessage(ts)
	for _, record := range records {
		id := normalizeAdvancementID(record.ID)
		if id == "" || len(record.Criteria) == 0 {
			continue
		}
		criteria := make(map[string]json.RawMessage, len(record.Criteria))
		for _, name := range record.Criteria {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			criteria[name] = timestamp
		}
		if len(criteria) == 0 {
			continue
		}
		file.Data[id] = vanillaAdvancementProgress{Criteria: criteria, Done: true}
	}
	buf, err := r1709MarshalIndentNewline(file)
	if err != nil {
		return err
	}
	defer r1709PutJSONBuf(buf)
	return writeAtomicFile(vanillaPlayerFilePath(worldDir, vanillaPlayerAdvancementsDir, uuid), buf.Bytes(), 0o644)
}

// vanillaPlayerFileExists 报告玩家对应的原版 JSON 是否存在，用于避免为
// 没有任何统计/进度的新玩家创建空文件。
func vanillaPlayerFileExists(worldDir, subdir string, uuid [16]byte) bool {
	_, err := os.Stat(vanillaPlayerFilePath(worldDir, subdir, uuid))
	return err == nil
}

// loadVanillaPlayerExtras 在 players.json 缺少某个玩家记录时，从原版 JSON
// 加载统计/进度，返回可用于 applyPlayerRecord 的零值记录补充字段。
func (s *Server) loadVanillaPlayerExtras(uuid [16]byte) ([]storedStat, []advancementProgressRecord) {
	stats, err := readVanillaPlayerStats(s.config.WorldDir, uuid)
	if err != nil {
		slog.Warn("读取原版玩家统计失败，按无统计处理", "uuid", hex.EncodeToString(uuid[:]), "error", err)
	}
	advancements, err := readVanillaPlayerAdvancements(s.config.WorldDir, uuid)
	if err != nil {
		slog.Warn("读取原版玩家进度失败，按无进度处理", "uuid", hex.EncodeToString(uuid[:]), "error", err)
	}
	return stats, advancements
}

// sortStoredStats 按类别、统计名排序，保证输出确定。
func sortStoredStats(records []storedStat) {
	slices.SortFunc(records, func(a, b storedStat) int {
		if c := cmp.Compare(a.Category, b.Category); c != 0 {
			return c
		}
		return cmp.Compare(a.Stat, b.Stat)
	})
}

// writeVanillaPlayerExtras 把一条玩家记录的统计/进度镜像到原版 JSON。
// 没有数据且原文件不存在时不写文件。
func writeVanillaPlayerExtras(worldDir string, record playerRecord) error {
	// players.json 的 UUID 通常是 32 位十六进制，旧测试/外部写入也可能使用
	// 带连字符的 36 位标准形式；两种都接受。
	uuidText := record.UUID
	if strings.IndexByte(uuidText, '-') >= 0 {
		uuidText = strings.ReplaceAll(uuidText, "-", "")
	}
	uuid, err := parseMobUUID(uuidText)
	if err != nil {
		return fmt.Errorf("无效的玩家 UUID %q：%w", record.UUID, err)
	}
	if len(record.Stats) > 0 || vanillaPlayerFileExists(worldDir, vanillaPlayerStatsDir, uuid) {
		if err := writeVanillaPlayerStats(worldDir, uuid, record.Stats); err != nil {
			return err
		}
	}
	if len(record.Advancements) > 0 || vanillaPlayerFileExists(worldDir, vanillaPlayerAdvancementsDir, uuid) {
		if err := writeVanillaPlayerAdvancements(worldDir, uuid, record.Advancements); err != nil {
			return err
		}
	}
	if err := writeVanillaPlayerDat(worldDir, record); err != nil {
		return err
	}
	return nil
}

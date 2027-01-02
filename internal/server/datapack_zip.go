//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"archive/zip"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
)

const (
	maxZipDatapackEntryBytes = 8 << 20  // 单个压缩条目上限 8 MiB，防 zip 炸弹
	maxZipDatapackTotalBytes = 32 << 20 // 单个数据包累计解压总上限 32 MiB
	maxZipDatapackMaxFiles   = 4096     // 单个数据包最大文件条目数
	maxZipDatapackMaxEntries = 8192     // 单个数据包最大总条目数（含目录，防目录洪泛）
	maxZipCompressionRatio   = 100      // 单个较大条目的最大解压/压缩比
	minZipRatioCheckBytes    = 64 << 10 // 小于 64 KiB 的条目跳过压缩比拦截以防误报
	maxZipEntryPathLen       = 1024     // 单个 zip 条目路径最大字节数
)

const r1809MaxPooledZipBufCap = 256 << 10

var r1809ZipReadBufPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 16<<10))
	},
}

// isZipDatapackFile 报告目录项是否为 .zip 压缩数据包。
func isZipDatapackFile(name string) bool {
	n := len(name)
	if n < 4 {
		return false
	}
	return name[n-4] == '.' &&
		(name[n-3] == 'z' || name[n-3] == 'Z') &&
		(name[n-2] == 'i' || name[n-2] == 'I') &&
		(name[n-1] == 'p' || name[n-1] == 'P')
}

func r1809HasDotDotSegment(s string) bool {
	for {
		idx := strings.IndexByte(s, '/')
		var seg string
		if idx < 0 {
			seg = s
		} else {
			seg = s[:idx]
		}
		if seg == ".." {
			return true
		}
		if idx < 0 {
			return false
		}
		s = s[idx+1:]
	}
}

func isSafeZipEntryPath(rawName string) (string, bool) {
	if rawName == "" || len(rawName) > maxZipEntryPathLen {
		return "", false
	}
	for i := 0; i < len(rawName); i++ {
		c := rawName[i]
		if c < 0x20 || c == 0x7f {
			return "", false
		}
	}
	if strings.IndexByte(rawName, '\\') >= 0 {
		return "", false
	}
	normalized := rawName
	if strings.HasPrefix(normalized, "/") || strings.HasSuffix(normalized, "/") || (len(normalized) >= 2 && normalized[1] == ':') {
		return "", false
	}
	if r1809HasDotDotSegment(normalized) {
		return "", false
	}
	cleaned := path.Clean(normalized)
	cleaned = strings.TrimPrefix(cleaned, "./")
	if cleaned == "" || cleaned == "." || strings.HasPrefix(cleaned, "/") || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false
	}
	return cleaned, true
}

// walkZipDatapackFiles 按路径字典序遍历 .zip 数据包内所有常规文件，
// 拒绝符号链接、路径穿越（..），并对单个条目、累计体积、文件数与压缩比设置上限。
func walkZipDatapackFiles(zipPath string, fn func(slashPath string, data []byte) error) error {
	if fn == nil {
		return nil
	}
	info, err := os.Lstat(zipPath)
	if err != nil {
		return fmt.Errorf("检查 zip 数据包 %s：%w", zipPath, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("拒绝读取非常规 zip 文件或符号链接：%s", zipPath)
	}
	f, err := os.Open(zipPath)
	if err != nil {
		return fmt.Errorf("打开 zip 数据包 %s：%w", zipPath, err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("检查 zip 数据包 %s：%w", zipPath, err)
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("拒绝读取非常规 zip 文件或符号链接：%s", zipPath)
	}
	reader, err := zip.NewReader(f, fi.Size())
	if err != nil {
		return fmt.Errorf("打开 zip 数据包 %s：%w", zipPath, err)
	}
	if len(reader.File) > maxZipDatapackMaxEntries {
		return fmt.Errorf("zip 数据包 %s 条目数超过 %d 上限", zipPath, maxZipDatapackMaxEntries)
	}

	files := append([]*zip.File(nil), reader.File...)
	slices.SortFunc(files, func(a, b *zip.File) int {
		return cmp.Compare(a.Name, b.Name)
	})

	buf := r1809ZipReadBufPool.Get().(*bytes.Buffer)
	defer func() {
		buf.Reset()
		if buf.Cap() <= r1809MaxPooledZipBufCap {
			r1809ZipReadBufPool.Put(buf)
		}
	}()

	var totalFiles int
	var totalBytes int64
	for _, entry := range files {
		if entry == nil {
			continue
		}
		mode := entry.Mode()
		if mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsDir() && !mode.IsRegular()) {
			return fmt.Errorf("zip 数据包 %s 包含符号链接或非常规条目 %s", zipPath, entry.Name)
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		totalFiles++
		if totalFiles > maxZipDatapackMaxFiles {
			return fmt.Errorf("zip 数据包 %s 文件数超过 %d 上限", zipPath, maxZipDatapackMaxFiles)
		}
		cleaned, ok := isSafeZipEntryPath(entry.Name)
		if !ok {
			return fmt.Errorf("zip 数据包 %s 包含非法路径 %s", zipPath, entry.Name)
		}
		if entry.UncompressedSize64 > maxZipDatapackEntryBytes {
			return fmt.Errorf("zip 条目 %s 声明体积超过 %d 字节上限", entry.Name, maxZipDatapackEntryBytes)
		}
		if entry.UncompressedSize64 > minZipRatioCheckBytes {
			compressed := entry.CompressedSize64
			if compressed == 0 {
				compressed = 1
			}
			if entry.UncompressedSize64/compressed > maxZipCompressionRatio {
				return fmt.Errorf("zip 条目 %s 压缩比超过 %d 上限", entry.Name, maxZipCompressionRatio)
			}
		}
		rc, err := entry.Open()
		if err != nil {
			return fmt.Errorf("读取 zip 条目 %s：%w", entry.Name, err)
		}
		buf.Reset()
		if entry.UncompressedSize64 > 0 {
			growHint := entry.UncompressedSize64
			if growHint > r1809MaxPooledZipBufCap {
				growHint = r1809MaxPooledZipBufCap
			}
			buf.Grow(int(growHint))
		}
		_, readErr := buf.ReadFrom(io.LimitReader(rc, maxZipDatapackEntryBytes+1))
		closeErr := rc.Close()
		if readErr != nil {
			return fmt.Errorf("读取 zip 条目 %s：%w", entry.Name, readErr)
		}
		if closeErr != nil {
			return closeErr
		}
		data := buf.Bytes()
		if len(data) > maxZipDatapackEntryBytes {
			return fmt.Errorf("zip 条目 %s 超过 %d 字节上限", entry.Name, maxZipDatapackEntryBytes)
		}
		if len(data) > minZipRatioCheckBytes {
			compressed := entry.CompressedSize64
			if compressed == 0 {
				compressed = 1
			}
			if uint64(len(data))/compressed > maxZipCompressionRatio {
				return fmt.Errorf("zip 条目 %s 实际压缩比超过 %d 上限", entry.Name, maxZipCompressionRatio)
			}
		}
		totalBytes += int64(len(data))
		if totalBytes > maxZipDatapackTotalBytes {
			return fmt.Errorf("zip 数据包 %s 累计解压体积超过 %d 字节上限", zipPath, maxZipDatapackTotalBytes)
		}
		if err := fn(cleaned, data); err != nil {
			return err
		}
	}
	return nil
}

// splitDatapackResourcePath 解析 data/<namespace>/<kind>/<rest> 形式的数据包路径。
func splitDatapackResourcePath(slashPath string) (namespace, kind, rest string, ok bool) {
	if strings.IndexByte(slashPath, 0) >= 0 || strings.IndexByte(slashPath, '\\') >= 0 {
		return "", "", "", false
	}
	prefix, afterData, found := strings.Cut(slashPath, "/")
	if !found || prefix != "data" {
		return "", "", "", false
	}
	rawNS, afterNS, found := strings.Cut(afterData, "/")
	if !found {
		return "", "", "", false
	}
	kind, rest, found = strings.Cut(afterNS, "/")
	if !found {
		return "", "", "", false
	}
	ns := r1809TrimSpaceASCII(rawNS)
	if ns == "" || kind == "" || rest == "" {
		return "", "", "", false
	}
	if strings.IndexByte(ns, ':') >= 0 || strings.IndexByte(kind, ':') >= 0 {
		return "", "", "", false
	}
	if ns == "." || kind == "." || r1809HasDotDotSegment(ns) || r1809HasDotDotSegment(kind) || r1809HasDotDotSegment(rest) {
		return "", "", "", false
	}
	return ns, kind, rest, true
}

// readAdvancementZipPack 从 .zip 数据包加载 data/<ns>/advancement(s)/*.json。
func readAdvancementZipPack(zipPath string, advancements map[string]*advancement) error {
	return walkZipDatapackFiles(zipPath, func(slashPath string, data []byte) error {
		ns, kind, rest, ok := splitDatapackResourcePath(slashPath)
		if !ok || (kind != "advancement" && kind != "advancements") || !strings.HasSuffix(rest, ".json") {
			return nil
		}
		if len(advancements) >= maxAdvancements {
			return fmt.Errorf("进度数量超过上限 %d", maxAdvancements)
		}
		id := normalizeAdvancementID(ns + ":" + strings.TrimSuffix(rest, ".json"))
		adv, err := parseAdvancement(id, data)
		if err != nil {
			return fmt.Errorf("%s/%s: %w", zipPath, slashPath, err)
		}
		advancements[id] = adv
		return nil
	})
}

// readFunctionZipPack 从 .zip 数据包加载函数（.mcfunction）与函数标签（tags/function(s)/*.json）。
func readFunctionZipPack(zipPath string, functions, rawTags map[string][]string) error {
	return walkZipDatapackFiles(zipPath, func(slashPath string, data []byte) error {
		ns, kind, rest, ok := splitDatapackResourcePath(slashPath)
		if !ok {
			return nil
		}
		switch kind {
		case "function", "functions":
			if !strings.HasSuffix(rest, ".mcfunction") {
				return nil
			}
			id := ns + ":" + strings.TrimSuffix(rest, ".mcfunction")
			var lines []string
			rem := data
			for len(rem) > 0 {
				var rawLine []byte
				if nl := bytes.IndexByte(rem, '\n'); nl >= 0 {
					rawLine = rem[:nl]
					rem = rem[nl+1:]
				} else {
					rawLine = rem
					rem = nil
				}
				line := bytes.TrimSpace(rawLine)
				if len(line) == 0 || line[0] == '#' {
					continue
				}
				lines = append(lines, string(line))
			}
			functions[id] = lines
		case "tags":
			var tagRel string
			switch {
			case strings.HasPrefix(rest, "function/"):
				tagRel = strings.TrimPrefix(rest, "function/")
			case strings.HasPrefix(rest, "functions/"):
				tagRel = strings.TrimPrefix(rest, "functions/")
			default:
				return nil
			}
			if !strings.HasSuffix(tagRel, ".json") {
				return nil
			}
			var tagFile struct {
				Replace bool            `json:"replace"`
				Values  json.RawMessage `json:"values"`
			}
			if err := UnmarshalStrictJSON(data, &tagFile); err != nil {
				return fmt.Errorf("%s/%s: %w", zipPath, slashPath, err)
			}
			var values []string
			if len(tagFile.Values) > 0 {
				var rawList []json.RawMessage
				if err := json.Unmarshal(tagFile.Values, &rawList); err != nil {
					return fmt.Errorf("%s/%s: %w", zipPath, slashPath, err)
				}
				values = make([]string, 0, len(rawList))
				for _, itemRaw := range rawList {
					itemTrim := r1809TrimJSONSpace(itemRaw)
					if len(itemTrim) == 0 {
						continue
					}
					if itemTrim[0] == '"' {
						var s string
						if err := json.Unmarshal(itemTrim, &s); err == nil {
							values = append(values, s)
						}
						continue
					}
					if itemTrim[0] == '{' {
						var obj struct {
							ID string `json:"id"`
						}
						if err := json.Unmarshal(itemTrim, &obj); err == nil && obj.ID != "" {
							values = append(values, obj.ID)
						}
					}
				}
			}
			tagID := ns + ":" + strings.TrimSuffix(tagRel, ".json")
			if tagFile.Replace {
				rawTags[tagID] = values
			} else {
				rawTags[tagID] = append(rawTags[tagID], values...)
			}
		}
		return nil
	})
}

// readLootTableZipPack 从 .zip 数据包加载 data/<ns>/loot_table(s)/*.json。
func (s *Server) readLootTableZipPack(zipPath string) error {
	return walkZipDatapackFiles(zipPath, func(slashPath string, data []byte) error {
		ns, kind, rest, ok := splitDatapackResourcePath(slashPath)
		if !ok || (kind != "loot_table" && kind != "loot_tables") || !strings.HasSuffix(rest, ".json") {
			return nil
		}
		id := ns + ":" + strings.TrimSuffix(rest, ".json")
		return s.loadLootTableJSON(id, data)
	})
}

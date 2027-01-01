//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strings"
)

const (
	maxZipDatapackEntryBytes = 8 << 20  // 单个压缩条目上限 8 MiB，防 zip 炸弹
	maxZipDatapackTotalBytes = 32 << 20 // 单个数据包累计解压总上限 32 MiB
	maxZipDatapackMaxFiles   = 4096     // 单个数据包最大文件条目数
	maxZipCompressionRatio   = 100      // 单个较大条目的最大解压/压缩比
	minZipRatioCheckBytes    = 64 << 10 // 小于 64 KiB 的条目跳过压缩比拦截以防误报
)

// isZipDatapackFile 报告目录项是否为 .zip 压缩数据包。
func isZipDatapackFile(name string) bool {
	return strings.HasSuffix(strings.ToLower(name), ".zip")
}

func isSafeZipEntryPath(rawName string) (string, bool) {
	if rawName == "" || strings.ContainsRune(rawName, '\x00') {
		return "", false
	}
	normalized := strings.ReplaceAll(rawName, "\\", "/")
	if strings.HasPrefix(normalized, "/") || (len(normalized) >= 2 && normalized[1] == ':') {
		return "", false
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", false
		}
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
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开 zip 数据包 %s：%w", zipPath, err)
	}
	defer reader.Close()

	files := append([]*zip.File(nil), reader.File...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })

	var totalFiles int
	var totalBytes int64
	for _, f := range files {
		if f == nil {
			continue
		}
		mode := f.Mode()
		if mode&os.ModeSymlink != 0 || (mode.Type() != 0 && !mode.IsDir() && !mode.IsRegular()) {
			return fmt.Errorf("zip 数据包 %s 包含符号链接或非常规条目 %s", zipPath, f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		totalFiles++
		if totalFiles > maxZipDatapackMaxFiles {
			return fmt.Errorf("zip 数据包 %s 文件数超过 %d 上限", zipPath, maxZipDatapackMaxFiles)
		}
		cleaned, ok := isSafeZipEntryPath(f.Name)
		if !ok {
			return fmt.Errorf("zip 数据包 %s 包含非法路径 %s", zipPath, f.Name)
		}
		if f.UncompressedSize64 > maxZipDatapackEntryBytes {
			return fmt.Errorf("zip 条目 %s 声明体积超过 %d 字节上限", f.Name, maxZipDatapackEntryBytes)
		}
		if f.UncompressedSize64 > minZipRatioCheckBytes && f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > maxZipCompressionRatio {
			return fmt.Errorf("zip 条目 %s 压缩比超过 %d 上限", f.Name, maxZipCompressionRatio)
		}
		rc, err := f.Open()
		if err != nil {
			return fmt.Errorf("读取 zip 条目 %s：%w", f.Name, err)
		}
		data, readErr := io.ReadAll(io.LimitReader(rc, maxZipDatapackEntryBytes+1))
		closeErr := rc.Close()
		if readErr != nil {
			return fmt.Errorf("读取 zip 条目 %s：%w", f.Name, readErr)
		}
		if closeErr != nil {
			return closeErr
		}
		if len(data) > maxZipDatapackEntryBytes {
			return fmt.Errorf("zip 条目 %s 超过 %d 字节上限", f.Name, maxZipDatapackEntryBytes)
		}
		if len(data) > minZipRatioCheckBytes && f.CompressedSize64 > 0 && uint64(len(data))/f.CompressedSize64 > maxZipCompressionRatio {
			return fmt.Errorf("zip 条目 %s 实际压缩比超过 %d 上限", f.Name, maxZipCompressionRatio)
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
	if strings.ContainsRune(slashPath, '\x00') || strings.Contains(slashPath, "\\") {
		return "", "", "", false
	}
	parts := strings.SplitN(slashPath, "/", 4)
	if len(parts) != 4 || parts[0] != "data" {
		return "", "", "", false
	}
	ns := strings.TrimSpace(parts[1])
	if ns == "" || parts[2] == "" || parts[3] == "" {
		return "", "", "", false
	}
	if ns == ".." || parts[2] == ".." || strings.Contains(parts[3], "..") {
		return "", "", "", false
	}
	return ns, parts[2], parts[3], true
}

// readAdvancementZipPack 从 .zip 数据包加载 data/<ns>/advancement(s)/*.json。
func readAdvancementZipPack(zipPath string, advancements map[string]*advancement) error {
	return walkZipDatapackFiles(zipPath, func(slashPath string, data []byte) error {
		ns, kind, rest, ok := splitDatapackResourcePath(slashPath)
		if !ok || (kind != "advancement" && kind != "advancements") || !strings.HasSuffix(rest, ".json") {
			return nil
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
			for _, rawLine := range strings.Split(string(data), "\n") {
				line := strings.TrimSpace(rawLine)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				lines = append(lines, line)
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
				for _, itemRaw := range rawList {
					var s string
					if err := json.Unmarshal(itemRaw, &s); err == nil {
						values = append(values, s)
						continue
					}
					var obj struct {
						ID string `json:"id"`
					}
					if err := json.Unmarshal(itemRaw, &obj); err == nil && obj.ID != "" {
						values = append(values, obj.ID)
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

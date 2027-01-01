//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxCodeOfConductFileBytes = 256 << 10 // 单语言行为准则上限 256 KiB
	maxCodeOfConductFiles     = 128
	maxCodeOfConductLocaleLen = 64
)

// codeOfConductStore 保存从 <WorldDir>/codeofconduct/*.txt 加载的多语言行为准则。
type codeOfConductStore struct {
	byLocale map[string]string
}

// loadCodeOfConductDir 读取 root/codeofconduct/*.txt。目录不存在时返回空集合。
func loadCodeOfConductDir(root string) (codeOfConductStore, error) {
	store := codeOfConductStore{byLocale: make(map[string]string)}
	if strings.TrimSpace(root) == "" {
		return store, nil
	}
	dir := filepath.Join(root, "codeofconduct")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return store, nil
		}
		return store, fmt.Errorf("读取 codeofconduct 目录失败：%w", err)
	}
	loaded := 0
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(strings.ToLower(name), ".txt") {
			continue
		}
		locale := normalizeCodeOfConductLocale(strings.TrimSuffix(name, filepath.Ext(name)))
		if locale == "" || len(locale) > maxCodeOfConductLocaleLen || hasControlChar(locale) {
			continue
		}
		if loaded >= maxCodeOfConductFiles {
			return store, fmt.Errorf("行为准则文件数量超过 %d 上限", maxCodeOfConductFiles)
		}
		data, err := readRegularFileLimited(filepath.Join(dir, name), maxCodeOfConductFileBytes)
		if err != nil {
			return store, fmt.Errorf("读取行为准则文件 %s 失败：%w", name, err)
		}
		if bytes.IndexByte(data, 0) >= 0 {
			return store, fmt.Errorf("行为准则文件 %s 包含非法 NUL 字节", name)
		}
		store.byLocale[locale] = string(data)
		loaded++
	}
	return store, nil
}

func normalizeCodeOfConductLocale(locale string) string {
	s := strings.ToLower(strings.TrimSpace(locale))
	return strings.ReplaceAll(s, "-", "_")
}

// Select 按原版 1.21.9+ 优先级选择行为准则文本：精确语言匹配 -> en_us 回退 -> 字典序首项。
func (c codeOfConductStore) Select(locale string) (string, bool) {
	if len(c.byLocale) == 0 {
		return "", false
	}
	if norm := normalizeCodeOfConductLocale(locale); norm != "" {
		if text, ok := c.byLocale[norm]; ok {
			return text, true
		}
	}
	if text, ok := c.byLocale["en_us"]; ok {
		return text, true
	}
	keys := make([]string, 0, len(c.byLocale))
	for k := range c.byLocale {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return c.byLocale[keys[0]], true
}

// codeOfConductForLocale 从世界目录加载并选择对应语言的行为准则文本。
func (s *Server) codeOfConductForLocale(locale string) (string, bool, error) {
	if s == nil {
		return "", false, nil
	}
	store, err := loadCodeOfConductDir(s.config.WorldDir)
	if err != nil {
		return "", false, err
	}
	text, ok := store.Select(locale)
	return text, ok, nil
}

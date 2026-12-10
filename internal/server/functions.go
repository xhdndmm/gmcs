//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"gmcs/internal/protocol"
)

// 数据包函数：从世界目录下的未压缩数据包读取 .mcfunction 文件与函数标签，
// 由 /function 命令执行。
//
// 支持的目录布局（与原版一致）：
//
//	<world>/datapacks/<pack>/data/<namespace>/function/**/*.mcfunction
//	<world>/datapacks/<pack>/data/<namespace>/tags/function/*.json
//
// 函数 ID 为 <namespace>:<相对 function 目录的路径去扩展名>。
// 已知限制：不读取 .zip/.jar 形式的压缩数据包；标签只读取
// tags/function 目录下的直接文件（不递归子目录）。

// maxFunctionRecursionDepth 限制函数嵌套调用的深度，避免自递归导致
// 命令执行永不结束。
const maxFunctionRecursionDepth = 8

// parseFunctionFile 解析 .mcfunction 文本：去掉 UTF-8 BOM、CRLF 行尾、
// 空行与首个非空白字符为 '#' 的注释行；每个保留行去掉一个前导 '/' 并
// 去除首尾空白。空文件返回空切片（合法）。
func parseFunctionFile(data []byte) ([]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("不是有效的 UTF-8 文本")
	}
	lines := make([]string, 0, 8)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "/"))
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// normalizeFunctionID 规范化函数/标签 ID：去除空白、转小写；
// 缺少命名空间时按原版补 minecraft:。
func normalizeFunctionID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || strings.Contains(id, ":") {
		return id
	}
	return "minecraft:" + id
}

// loadFunctionDatapack 读取 root/datapacks 下的全部函数与函数标签并替换
// 当前注册表（root 通常是世界目录）。缺失 datapacks 目录视为空注册表。
func (s *Server) loadFunctionDatapack(root string) error {
	functions, tags, err := readFunctionDatapack(root)
	s.functionMu.Lock()
	defer s.functionMu.Unlock()
	s.functionsLoaded = true
	s.functionLoadErr = err
	if err != nil {
		return err
	}
	s.functions = functions
	s.functionTags = tags
	return nil
}

// ensureFunctionsLoaded 在首次执行 /function 时惰性加载注册表；
// 加载失败会缓存错误，避免每个命令都重新扫描磁盘。
func (s *Server) ensureFunctionsLoaded() error {
	s.functionMu.Lock()
	loaded, loadErr := s.functionsLoaded, s.functionLoadErr
	s.functionMu.Unlock()
	if loaded {
		return loadErr
	}
	return s.loadFunctionDatapack(s.config.WorldDir)
}

// readFunctionDatapack 扫描数据包目录，返回函数表（ID -> 命令行）与
// 已展开嵌套引用的函数标签表（ID -> 命令行）。
func readFunctionDatapack(root string) (map[string][]string, map[string][]string, error) {
	functions := make(map[string][]string)
	rawTags := make(map[string][]string)
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return functions, make(map[string][]string), nil
		}
		return nil, nil, err
	}
	for _, pack := range packs {
		// 仅支持未压缩数据包目录；.zip/.jar 形式的数据包被忽略。
		if !pack.IsDir() {
			continue
		}
		if err := readPackData(filepath.Join(datapacksDir, pack.Name()), functions, rawTags); err != nil {
			return nil, nil, err
		}
	}
	return functions, flattenFunctionTags(functions, rawTags), nil
}

// readPackData 读取单个数据包的 data/<namespace> 目录。
func readPackData(packDir string, functions, rawTags map[string][]string) error {
	dataDir := filepath.Join(packDir, "data")
	namespaces, err := os.ReadDir(dataDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, namespace := range namespaces {
		if !namespace.IsDir() {
			continue
		}
		namespaceDir := filepath.Join(dataDir, namespace.Name())
		if err := readFunctionDirectory(namespaceDir, namespace.Name(), functions); err != nil {
			return err
		}
		if err := readFunctionTagDirectory(namespaceDir, namespace.Name(), rawTags); err != nil {
			return err
		}
	}
	return nil
}

// readFunctionDirectory 递归读取 <namespace>/function 下的 .mcfunction 文件。
func readFunctionDirectory(namespaceDir, namespace string, functions map[string][]string) error {
	functionDir := filepath.Join(namespaceDir, "function")
	return filepath.WalkDir(functionDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == functionDir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".mcfunction") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines, err := parseFunctionFile(data)
		if err != nil {
			return fmt.Errorf("解析函数 %s: %w", path, err)
		}
		rel, err := filepath.Rel(functionDir, path)
		if err != nil {
			return err
		}
		id := namespace + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".mcfunction")
		functions[strings.ToLower(id)] = lines
		return nil
	})
}

// readFunctionTagDirectory 读取 <namespace>/tags/function/*.json。
func readFunctionTagDirectory(namespaceDir, namespace string, tags map[string][]string) error {
	tagDir := filepath.Join(namespaceDir, "tags", "function")
	entries, err := os.ReadDir(tagDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(tagDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var file struct {
			Values []string `json:"values"`
		}
		if err := json.Unmarshal(data, &file); err != nil {
			return fmt.Errorf("解析函数标签 %s: %w", path, err)
		}
		id := namespace + ":" + strings.TrimSuffix(entry.Name(), ".json")
		tags[strings.ToLower(id)] = file.Values
	}
	return nil
}

// flattenFunctionTags 把标签中的函数引用与嵌套标签（"#ns:tag"）展开为
// 命令行列表；循环引用被跳过（该分支不产生命令）。只有完整求值且未遇到
// 循环的子标签会被缓存，避免循环内的部分结果污染其他根的展开。
func flattenFunctionTags(functions, rawTags map[string][]string) map[string][]string {
	flattened := make(map[string][]string, len(rawTags))
	var resolve func(id string, stack map[string]struct{}) ([]string, bool)
	resolve = func(id string, stack map[string]struct{}) ([]string, bool) {
		if lines, ok := flattened[id]; ok {
			return lines, true
		}
		if _, ok := stack[id]; ok {
			return nil, false
		}
		stack[id] = struct{}{}
		defer delete(stack, id)
		lines := make([]string, 0, 4)
		clean := true
		for _, value := range rawTags[id] {
			value = strings.TrimSpace(value)
			if value == "" {
				continue
			}
			if strings.HasPrefix(value, "#") {
				nestedLines, nestedClean := resolve(normalizeFunctionID(strings.TrimPrefix(value, "#")), stack)
				lines = append(lines, nestedLines...)
				if !nestedClean {
					clean = false
				}
				continue
			}
			lines = append(lines, functions[normalizeFunctionID(value)]...)
		}
		if clean {
			flattened[id] = lines
		}
		return lines, clean
	}
	for id := range rawTags {
		resolve(id, make(map[string]struct{}))
	}
	return flattened
}

// handleFunctionCommand 执行 /function <ID> 或 /function #<标签>。
// depth 为当前嵌套深度，顶层为 0。
func (s *Server) handleFunctionCommand(executor, player *session, source commandSource, argument string, depth int) {
	if depth >= maxFunctionRecursionDepth {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"函数递归深度超过限制（%d），已停止执行", maxFunctionRecursionDepth)))
		return
	}
	if err := s.ensureFunctionsLoaded(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("加载数据包函数失败：" + err.Error()))
		return
	}
	raw := strings.TrimSpace(argument)
	if raw == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/function <命名空间:路径> 或 /function #<命名空间:标签>"))
		return
	}
	var lines []string
	var ok bool
	if strings.HasPrefix(raw, "#") {
		lines, ok = s.functionTagLines(strings.TrimPrefix(raw, "#"))
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知函数标签：" + raw))
			return
		}
	} else {
		lines, ok = s.functionLines(raw)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知函数：" + raw))
			return
		}
	}
	for _, line := range lines {
		s.executeFunctionLine(executor, player, source, line, depth+1)
	}
}

// functionLines 返回函数的命令行副本。
func (s *Server) functionLines(id string) ([]string, bool) {
	key := normalizeFunctionID(id)
	s.functionMu.Lock()
	defer s.functionMu.Unlock()
	lines, ok := s.functions[key]
	return lines, ok
}

// functionTagLines 返回已展开标签的命令行副本。
func (s *Server) functionTagLines(tag string) ([]string, bool) {
	key := normalizeFunctionID(tag)
	s.functionMu.Lock()
	defer s.functionMu.Unlock()
	lines, ok := s.functionTags[key]
	return lines, ok
}

// executeFunctionLine 执行函数中的一行命令。普通命令走
// handleCommandWithSource；嵌套的 /function 直接递归以传递深度计数。
func (s *Server) executeFunctionLine(executor, player *session, source commandSource, line string, depth int) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	name := line
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		name = line[:i]
	}
	// 函数文件允许一行以一个 '/' 开头（parseFunctionFile 已去掉一层）；
	// 这里再容忍残留的 '/'，避免绕过递归深度限制。
	if !strings.EqualFold(strings.TrimPrefix(name, "/"), "function") {
		s.handleCommandWithSource(executor, player, source, line)
		return
	}
	command, found := commandByName("function")
	if !found || !s.canUseCommand(executor, command) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(command)))
		return
	}
	s.handleFunctionCommand(executor, player, source, strings.TrimSpace(line[len(name):]), depth)
}

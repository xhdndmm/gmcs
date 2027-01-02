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
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

// functionExecution 是一次顶层 /function 命令链的共享执行状态。
// 每条函数命令行（包括嵌套的 /function 行）消耗 1 个预算；嵌套函数
// 共享同一计数，对应原版 maxCommandChainLength 游戏规则。
type functionExecution struct {
	limit    int
	executed int
	reported bool
}

func newFunctionExecution(limit int) *functionExecution {
	return &functionExecution{limit: limit}
}

// allow 为下一行命令计入预算；超出限制时只报告一次并返回 false。
// 服务器来源（#minecraft:load/tick）没有可读输出，改为写日志。
func (e *functionExecution) allow(player *session) bool {
	if e.executed < e.limit {
		e.executed++
		return true
	}
	if !e.reported {
		e.reported = true
		if player.system {
			slog.Warn("function command chain length exceeded", "limit", e.limit)
		} else {
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
				"命令链长度超过限制（%d），已停止执行后续命令", e.limit)))
		}
	}
	return false
}

// parseFunctionFile 解析 .mcfunction 文本：去掉 UTF-8 BOM、CRLF 行尾、
// 空行与首个非空白字符为 '#' 的注释行；每个保留行去掉一个前导 '/' 并
// 去除首尾空白。空文件返回空切片（合法）。
func parseFunctionFile(data []byte) ([]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("不是有效的 UTF-8 文本")
	}
	if len(data) == 0 {
		return make([]string, 0), nil
	}
	estLines := bytes.Count(data, []byte{'\n'}) + 1
	if estLines < 8 {
		estLines = 8
	}
	rest := string(data)
	lines := make([]string, 0, estLines)
	for {
		var line string
		nl := strings.IndexByte(rest, '\n')
		if nl < 0 {
			line = rest
			rest = ""
		} else {
			line = rest[:nl]
			rest = rest[nl+1:]
		}
		line = r1510TrimSpace(line)
		if line == "" || line[0] == '#' {
			if nl < 0 {
				break
			}
			continue
		}
		if line[0] == '/' {
			line = r1510TrimSpace(line[1:])
			if line == "" {
				if nl < 0 {
					break
				}
				continue
			}
		}
		lines = append(lines, line)
		if nl < 0 {
			break
		}
	}
	return lines, nil
}

// r1510TrimSpace trims ASCII whitespace without scanning for Unicode unless needed.
func r1510TrimSpace(s string) string {
	start := 0
	for start < len(s) && (s[start] == ' ' || s[start] == '\t' || s[start] == '\r' || s[start] == '\n') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == ' ' || s[end-1] == '\t' || s[end-1] == '\r' || s[end-1] == '\n') {
		end--
	}
	if start < end && (s[start] >= 0x80 || s[end-1] >= 0x80) {
		return strings.TrimSpace(s[start:end])
	}
	return s[start:end]
}

// normalizeFunctionID 规范化函数/标签 ID：去除空白、转小写；
// 缺少命名空间时按原版补 minecraft:。
func normalizeFunctionID(id string) string {
	id = r1510TrimSpace(id)
	if id == "" {
		return ""
	}
	hasColon := false
	for i := 0; i < len(id); i++ {
		c := id[i]
		if c == ':' {
			hasColon = true
		} else if c >= 'A' && c <= 'Z' || c >= 0x80 {
			id = strings.ToLower(id)
			if !hasColon {
				hasColon = strings.IndexByte(id, ':') >= 0
			}
			break
		}
	}
	if hasColon {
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

// reloadFunctionDatapack 重新扫描 root/datapacks 并原子替换函数与标签
// 注册表。读取失败时保留旧注册表并返回错误，使已经可用的 /function
// 不受失败的 /reload 影响。成功后重置 #minecraft:load 的执行占位，
// 下一次 tick 会重新执行该标签（#minecraft:tick 不会被追溯执行）。
// 已排期的 /schedule 条目保留；目标在重载后不存在时会在执行时报错。
func (s *Server) reloadFunctionDatapack(root string) error {
	functions, tags, err := readFunctionDatapack(root)
	if err != nil {
		return err
	}
	s.functionMu.Lock()
	defer s.functionMu.Unlock()
	s.functions = functions
	s.functionTags = tags
	s.functionsLoaded = true
	s.functionLoadErr = nil
	s.functionLoadTagDone = false
	s.predicateMu.Lock()
	s.predicatesLoaded = false
	s.predicateLoadErr = nil
	s.predicateMu.Unlock()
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
	var budget datapackReadBudget
	for _, pack := range packs {
		packPath := filepath.Join(datapacksDir, pack.Name())
		if pack.IsDir() {
			if err := readPackData(packPath, functions, rawTags, &budget); err != nil {
				return nil, nil, err
			}
		} else if isZipDatapackFile(pack.Name()) {
			if err := readFunctionZipPack(packPath, functions, rawTags); err != nil {
				return nil, nil, err
			}
		}
	}
	return functions, flattenFunctionTags(functions, rawTags), nil
}

// readPackData 读取单个数据包的 data/<namespace> 目录。
func readPackData(packDir string, functions, rawTags map[string][]string, budget *datapackReadBudget) error {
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
		if err := readFunctionDirectory(namespaceDir, namespace.Name(), functions, budget); err != nil {
			return err
		}
		if err := readFunctionTagDirectory(namespaceDir, namespace.Name(), rawTags, budget); err != nil {
			return err
		}
	}
	return nil
}

type datapackReadBudget struct {
	files int
	bytes int64
}

func readDatapackFileLimited(path string, budget *datapackReadBudget) ([]byte, error) {
	if budget != nil {
		budget.files++
		if budget.files > maxZipDatapackMaxFiles {
			return nil, fmt.Errorf("数据包文件数量超过上限 %d", maxZipDatapackMaxFiles)
		}
	}
	linfo, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !linfo.Mode().IsRegular() {
		return nil, fmt.Errorf("数据包文件 %s 不是常规文件（禁止符号链接）", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxZipDatapackEntryBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxZipDatapackEntryBytes {
		return nil, fmt.Errorf("数据包文件 %s 超过 %d 字节上限", path, maxZipDatapackEntryBytes)
	}
	if budget != nil {
		budget.bytes += int64(len(data))
		if budget.bytes > maxZipDatapackTotalBytes {
			return nil, fmt.Errorf("数据包总大小超过 %d 字节上限", maxZipDatapackTotalBytes)
		}
	}
	return data, nil
}

// readFunctionDirectory 递归读取 <namespace>/function 下的 .mcfunction 文件。
func readFunctionDirectory(namespaceDir, namespace string, functions map[string][]string, budget *datapackReadBudget) error {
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
		data, err := readDatapackFileLimited(path, budget)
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
func readFunctionTagDirectory(namespaceDir, namespace string, tags map[string][]string, budget *datapackReadBudget) error {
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
		data, err := readDatapackFileLimited(path, budget)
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
const (
	maxFunctionTagExpandedLines = 16384    // 单函数标签展平后的最大命令行数
	maxFunctionMacroLineBytes   = 32 << 10 // 宏展开后单行最大字节数（32 KiB）
	maxScheduledFunctions       = 1024     // /schedule 待执行队列上限
)

func flattenFunctionTags(functions, rawTags map[string][]string) map[string][]string {
	flattened := make(map[string][]string, len(rawTags))
	memo := make(map[string][]string, len(rawTags))
	// 每个根标签独立展开，对无环子标签启用记忆化缓存并强制总行数上限，
	// 防止多层菱形 DAG 引用引发指数级展开 OOM。
	var expand func(id string, stack map[string]struct{}, limit int) (lines []string, sawCycle bool, truncated bool)
	expand = func(id string, stack map[string]struct{}, limit int) ([]string, bool, bool) {
		if limit <= 0 {
			return nil, false, true
		}
		if cached, ok := memo[id]; ok {
			if len(cached) > limit {
				return cached[:limit], false, true
			}
			return cached, false, false
		}
		if _, ok := stack[id]; ok {
			return nil, true, false
		}
		stack[id] = struct{}{}
		defer delete(stack, id)
		lines := make([]string, 0, 4)
		hadCycle := false
		truncated := false
		for _, value := range rawTags[id] {
			value = r1510TrimSpace(value)
			if value == "" {
				continue
			}
			remaining := limit - len(lines)
			if remaining <= 0 {
				truncated = true
				break
			}
			if strings.HasPrefix(value, "#") {
				sub, cyc, trunc := expand(normalizeFunctionID(strings.TrimPrefix(value, "#")), stack, remaining)
				if cyc {
					hadCycle = true
				}
				if trunc {
					truncated = true
				}
				if len(sub) > remaining {
					sub = sub[:remaining]
					truncated = true
				}
				lines = append(lines, sub...)
				continue
			}
			funcLines := functions[normalizeFunctionID(value)]
			if len(funcLines) > remaining {
				lines = append(lines, funcLines[:remaining]...)
				truncated = true
				break
			}
			lines = append(lines, funcLines...)
		}
		if !hadCycle && !truncated {
			memo[id] = lines
		}
		return lines, hadCycle, truncated
	}
	stack := make(map[string]struct{})
	for id := range rawTags {
		lines, _, _ := expand(id, stack, maxFunctionTagExpandedLines)
		flattened[id] = lines
	}
	return flattened
}

// handleFunctionCommand 执行 /function <ID> [JSON 宏参数] 或
// /function #<标签>。depth 为当前嵌套深度，顶层为 0。每次顶层调用
// 开始一条新的命令链，按 maxCommandChainLength 限制执行行数。
func (s *Server) handleFunctionCommand(executor, player *session, source commandSource, argument string, depth int) commandResult {
	if source.funcDepth > depth {
		depth = source.funcDepth
	}
	exec := source.funcExec
	if exec == nil {
		exec = newFunctionExecution(s.rules.maxCommandChainLengthLimit())
	}
	return s.handleFunctionCommandWithExecution(executor, player, source, argument, depth, exec)
}

// handleFunctionCommandWithExecution 在给定命令链预算内执行函数。
// 非宏函数收到参数对象时忽略参数（保守选择：不报错，避免破坏已有调用方）；
// 函数标签不接受宏参数。
func (s *Server) handleFunctionCommandWithExecution(executor, player *session, source commandSource, argument string, depth int, execution *functionExecution) (out commandResult) {
	if execution == nil {
		execution = newFunctionExecution(s.rules.maxCommandChainLengthLimit())
	}
	if depth >= maxFunctionRecursionDepth {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
			"函数递归深度超过限制（%d），已停止执行", maxFunctionRecursionDepth)))
		return
	}
	if err := s.ensureFunctionsLoaded(); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("加载数据包函数失败：" + err.Error()))
		return
	}
	raw := r1510TrimSpace(argument)
	if raw == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/function <命名空间:路径> [JSON 宏参数] 或 /function #<命名空间:标签>"))
		return
	}
	target, macroArgs, hasMacroArgs, err := s.resolveFunctionMacroCall(player, source, raw)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if target == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/function <命名空间:路径> [JSON 宏参数] 或 /function #<命名空间:标签>"))
		return
	}
	var lines []string
	var ok bool
	if strings.HasPrefix(target, "#") {
		if hasMacroArgs {
			player.tryWrite(protocol.EncodeSystemChat("函数标签不支持宏参数：" + target))
			return
		}
		lines, ok = s.functionTagLines(strings.TrimPrefix(target, "#"))
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知函数标签：" + target))
			return
		}
	} else {
		lines, ok = s.functionLines(target)
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("未知函数：" + target))
			return
		}
		if isMacroFunction(lines) {
			// 宏函数中不以 '$' 开头的行按原版视为注释；先替换全部行再执行，
			// 保证缺少参数时函数不会执行任何一行。
			expanded := make([]string, 0, len(lines))
			for _, line := range lines {
				line = r1510TrimSpace(line)
				if !strings.HasPrefix(line, "$") {
					continue
				}
				line, err = expandFunctionMacroLine(line, macroArgs)
				if err != nil {
					player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("函数 %s 宏替换失败：%v", target, err)))
					return
				}
				if line = r1510TrimSpace(line); line != "" {
					expanded = append(expanded, line)
				}
			}
			lines = expanded
		}
	}
	before := execution.executed
	lineSource := source
	lineSource.funcDepth = depth + 1
	lineSource.funcExec = execution
	for _, line := range lines {
		if !execution.allow(player) {
			return commandSuccess(execution.executed - before)
		}
		s.executeFunctionLine(executor, player, lineSource, line, depth+1, execution)
	}
	return commandSuccess(execution.executed - before)
}

// parseFunctionMacroCall 拆分 /function 的参数：函数/标签 ID 与可选的
// 结尾 JSON 对象。参数值转换为字符串（字符串原样，数字/布尔值按 JSON
// 文本），嵌套对象、数组与 null 会被拒绝。hasArgs 表示是否提供了对象。
func parseFunctionMacroCall(argument string) (string, map[string]string, bool, error) {
	raw := r1510TrimSpace(argument)
	if raw == "" {
		return "", nil, false, nil
	}
	index := strings.IndexByte(raw, '{')
	if index < 0 {
		if strings.ContainsAny(raw, " \t") {
			return "", nil, false, fmt.Errorf("宏参数必须是 JSON 对象")
		}
		return raw, nil, false, nil
	}
	target := r1510TrimSpace(raw[:index])
	decoder := json.NewDecoder(strings.NewReader(raw[index:]))
	decoder.UseNumber()
	var values map[string]any
	if err := decoder.Decode(&values); err != nil {
		return "", nil, false, fmt.Errorf("宏参数必须是合法的 JSON 对象：%v", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		return "", nil, false, fmt.Errorf("宏参数必须是合法的 JSON 对象：对象后存在多余内容")
	}
	converted, err := convertFunctionMacroValues(values)
	if err != nil {
		return "", nil, false, err
	}
	return target, converted, true, nil
}

// convertFunctionMacroValues 把 JSON 值转换为宏参数字符串。
func convertFunctionMacroValues(values map[string]any) (map[string]string, error) {
	converted := make(map[string]string, len(values))
	for name, value := range values {
		switch typed := value.(type) {
		case string:
			converted[name] = typed
		case json.Number:
			converted[name] = typed.String()
		case bool:
			// 原版宏替换把布尔值当作 NBT 的 1b/0b，插入时去掉后缀。
			if typed {
				converted[name] = "1"
			} else {
				converted[name] = "0"
			}
		case nil:
			return nil, fmt.Errorf("宏参数 %q 不支持 null", name)
		default:
			return nil, fmt.Errorf("宏参数 %q 不支持嵌套值（仅支持字符串、数字与布尔值）", name)
		}
	}
	return converted, nil
}

// isMacroFunction 报告函数是否包含以 '$' 开头的行；只要存在一行，
// 整个函数就是宏函数。
func isMacroFunction(lines []string) bool {
	for _, line := range lines {
		if line == "" {
			continue
		}
		if line[0] == '$' {
			return true
		}
		if line[0] > ' ' && line[0] < 0x80 {
			continue
		}
		if trimmed := r1510TrimSpace(line); trimmed != "" && trimmed[0] == '$' {
			return true
		}
	}
	return false
}

// expandFunctionMacroLine 去掉宏行的 '$' 并把 $(name) 占位符替换为参数值。
// 缺少参数或占位符语法不完整时返回错误。
func hasMacroIllegalControl(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c == '\r' || c == '\n' || c == 0 {
			return true
		}
	}
	return false
}

func expandFunctionMacroLine(line string, args map[string]string) (string, error) {
	line = r1510TrimSpace(line)
	if len(line) > 0 && line[0] == '$' {
		line = line[1:]
	}
	start := strings.Index(line, "$(")
	if start < 0 {
		if len(line) > maxFunctionMacroLineBytes {
			return "", fmt.Errorf("宏展开单行长度超过上限（%d 字节）", maxFunctionMacroLineBytes)
		}
		return line, nil
	}
	var expanded strings.Builder
	expanded.Grow(len(line))
	for {
		if start < 0 {
			if expanded.Len()+len(line) > maxFunctionMacroLineBytes {
				return "", fmt.Errorf("宏展开单行长度超过上限（%d 字节）", maxFunctionMacroLineBytes)
			}
			expanded.WriteString(line)
			break
		}
		if expanded.Len()+start > maxFunctionMacroLineBytes {
			return "", fmt.Errorf("宏展开单行长度超过上限（%d 字节）", maxFunctionMacroLineBytes)
		}
		expanded.WriteString(line[:start])
		rest := line[start+2:]
		end := strings.IndexByte(rest, ')')
		if end < 0 {
			return "", fmt.Errorf("占位符 $(%s 缺少右括号", rest)
		}
		name := rest[:end]
		if name == "" {
			return "", fmt.Errorf("宏占位符名称不能为空")
		}
		if !validFunctionMacroName(name) {
			return "", fmt.Errorf("宏占位符名称只能包含字母、数字与下划线：%s", name)
		}
		value, ok := args[name]
		if !ok {
			return "", fmt.Errorf("缺少宏参数：%s", name)
		}
		if hasMacroIllegalControl(value) {
			return "", fmt.Errorf("宏参数 %s 包含非法控制字符", name)
		}
		if expanded.Len()+len(value) > maxFunctionMacroLineBytes {
			return "", fmt.Errorf("宏展开单行长度超过上限（%d 字节）", maxFunctionMacroLineBytes)
		}
		expanded.WriteString(value)
		line = rest[end+1:]
		start = strings.Index(line, "$(")
	}
	return expanded.String(), nil
}

// validFunctionMacroName 报告宏占位符名称是否符合原版允许的字符集：
// a-z、A-Z、0-9 与下划线。
func validFunctionMacroName(name string) bool {
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '_' {
			continue
		}
		return false
	}
	return name != ""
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
// handleCommandWithSource；嵌套的 /function 直接递归以传递深度计数
// 与共享的命令链预算。
func (s *Server) executeFunctionLine(executor, player *session, source commandSource, line string, depth int, execution *functionExecution) {
	line = r1510TrimSpace(line)
	if line == "" {
		return
	}
	if c := line[0]; c != 'f' && c != 'F' && c != '/' {
		s.handleCommandWithSource(executor, player, source, line)
		return
	}
	name := line
	if i := strings.IndexAny(line, " \t"); i >= 0 {
		name = line[:i]
	}
	// 函数文件允许一行以一个 '/' 开头（parseFunctionFile 已去掉一层）；
	// 这里再容忍残留的 '/'，避免绕过递归深度限制。
	trimmedName := name
	for len(trimmedName) > 0 && trimmedName[0] == '/' {
		trimmedName = trimmedName[1:]
	}
	if !strings.EqualFold(trimmedName, "function") {
		s.handleCommandWithSource(executor, player, source, line)
		return
	}
	command, found := commandByName("function")
	if !found || !s.canUseCommand(executor, command) {
		player.tryWrite(protocol.EncodeSystemChat(permissionDeniedMessage(command)))
		return
	}
	s.handleFunctionCommandWithExecution(executor, player, source, r1510TrimSpace(line[len(name):]), depth, execution)
}

// 计划函数（/schedule）与函数标签生命周期（#minecraft:load / #minecraft:tick）。
//
// 到期刻使用 server.worldAge（原版 game time）。调度表由 scheduledMu
// 保护，但函数执行不持锁：函数内容可以继续调用 /schedule 或发送网络包。

const (
	loadFunctionTag = "minecraft:load"
	tickFunctionTag = "minecraft:tick"

	scheduleTicksPerSecond = 20
	scheduleTicksPerDay    = 24000

	scheduleUsage = "用法：/schedule function <命名空间:路径>|#<命名空间:标签> <时间> | /schedule clear <目标>（时间支持 t/s/d 后缀，1s=20t，1d=24000t）"
)

// scheduledFunction 是一条待执行的计划函数。target 为规范化后的
// "ns:path" 或 "#ns:tag"；executor 为空表示服务器来源（函数标签）。
type scheduledFunction struct {
	dueTick  int64
	target   string
	executor string
}

// handleScheduleCommand 执行 /schedule function|clear。
func (s *Server) handleScheduleCommand(player *session, argument string) {
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(scheduleUsage))
		return
	}
	switch strings.ToLower(fields[0]) {
	case "function":
		if len(fields) < 3 || len(fields) > 4 {
			player.tryWrite(protocol.EncodeSystemChat(scheduleUsage))
			return
		}
		replaceMode := true
		if len(fields) == 4 {
			switch strings.ToLower(fields[3]) {
			case "replace":
				replaceMode = true
			case "append":
				replaceMode = false
			default:
				player.tryWrite(protocol.EncodeSystemChat(scheduleUsage))
				return
			}
		}
		target, ok := normalizeScheduleTarget(fields[1])
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("目标无效：需要 <命名空间:路径> 或 #<命名空间:标签>"))
			return
		}
		if err := s.ensureFunctionsLoaded(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("加载数据包函数失败：" + err.Error()))
			return
		}
		if !s.scheduleTargetExists(target) {
			player.tryWrite(protocol.EncodeSystemChat(scheduleTargetError(target)))
			return
		}
		delay, err := parseScheduleTime(fields[2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("时间无效：" + err.Error()))
			return
		}
		now := s.worldAge.Load()
		if delay > math.MaxInt64-now {
			player.tryWrite(protocol.EncodeSystemChat("时间无效：到期刻超出范围"))
			return
		}
		s.scheduledMu.Lock()
		if replaceMode {
			kept := s.scheduledFunctions[:0]
			for _, existing := range s.scheduledFunctions {
				if existing.target == target {
					continue
				}
				kept = append(kept, existing)
			}
			s.scheduledFunctions = kept
		}
		if len(s.scheduledFunctions) >= maxScheduledFunctions {
			s.scheduledMu.Unlock()
			player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("计划函数队列已满（上限 %d）", maxScheduledFunctions)))
			return
		}
		s.scheduledFunctions = append(s.scheduledFunctions, scheduledFunction{
			dueTick:  now + delay,
			target:   target,
			executor: player.name,
		})
		s.scheduledMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已安排函数 %s 在 %d tick 后执行", target, delay)))
	case "clear":
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat(scheduleUsage))
			return
		}
		target, ok := normalizeScheduleTarget(fields[1])
		if !ok {
			player.tryWrite(protocol.EncodeSystemChat("目标无效：需要 <命名空间:路径> 或 #<命名空间:标签>"))
			return
		}
		s.scheduledMu.Lock()
		removed := 0
		kept := s.scheduledFunctions[:0]
		for _, scheduled := range s.scheduledFunctions {
			if scheduled.target == target {
				removed++
				continue
			}
			kept = append(kept, scheduled)
		}
		s.scheduledFunctions = kept
		s.scheduledMu.Unlock()
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("已清除 %d 个计划中的 %s", removed, target)))
	default:
		player.tryWrite(protocol.EncodeSystemChat(scheduleUsage))
	}
}

// normalizeScheduleTarget 规范化 /schedule 的目标并校验基本形状。
func normalizeScheduleTarget(raw string) (string, bool) {
	raw = r1510TrimSpace(raw)
	tag := strings.HasPrefix(raw, "#")
	if tag {
		raw = r1510TrimSpace(strings.TrimPrefix(raw, "#"))
	}
	id := normalizeFunctionID(raw)
	namespace, path, ok := strings.Cut(id, ":")
	if !ok || namespace == "" || path == "" || strings.Contains(path, ":") || strings.ContainsAny(id, " \t") {
		return "", false
	}
	if tag {
		return "#" + id, true
	}
	return id, true
}

// scheduleTargetExists 报告函数或函数标签是否已注册。
func (s *Server) scheduleTargetExists(target string) bool {
	if strings.HasPrefix(target, "#") {
		_, ok := s.functionTagLines(strings.TrimPrefix(target, "#"))
		return ok
	}
	_, ok := s.functionLines(target)
	return ok
}

// scheduleTargetError 生成未注册目标的错误文本。
func scheduleTargetError(target string) string {
	if strings.HasPrefix(target, "#") {
		return "未知函数标签：" + target
	}
	return "未知函数：" + target
}

// parseScheduleTime 解析 /schedule 的时间：整数 tick，或带 t/s/d 后缀的
// 整数（1s=20t，1d=24000t）。拒绝非正数与溢出。
func parseScheduleTime(text string) (int64, error) {
	text = toLowerIfNeeded(r1510TrimSpace(text))
	if text == "" {
		return 0, fmt.Errorf("缺少时间")
	}
	multiplier := int64(1)
	switch text[len(text)-1] {
	case 't':
		text = text[:len(text)-1]
	case 's':
		text = text[:len(text)-1]
		multiplier = scheduleTicksPerSecond
	case 'd':
		text = text[:len(text)-1]
		multiplier = scheduleTicksPerDay
	}
	if text == "" {
		return 0, fmt.Errorf("缺少时间数值")
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("不是有效的整数 tick 数")
	}
	if value <= 0 {
		return 0, fmt.Errorf("时间必须大于 0")
	}
	if value > math.MaxInt64/multiplier {
		return 0, fmt.Errorf("时间过大")
	}
	return value * multiplier, nil
}

// tickFunctions 推进函数生命周期：首次执行 #minecraft:load，每帧执行
// #minecraft:tick，然后执行到期的计划函数。调用方已推进 worldAge。
func (s *Server) tickFunctions() {
	if err := s.ensureFunctionsLoaded(); err != nil {
		return
	}
	if s.claimLoadFunctionTag() {
		s.runFunctionTag(loadFunctionTag)
	}
	s.runFunctionTag(tickFunctionTag)
	s.runDueScheduledFunctions()
}

// claimLoadFunctionTag 占位 #minecraft:load，保证它只执行一次。
func (s *Server) claimLoadFunctionTag() bool {
	s.functionMu.Lock()
	defer s.functionMu.Unlock()
	if s.functionLoadTagDone {
		return false
	}
	s.functionLoadTagDone = true
	return true
}

func r2110FunctionTagArg(tag string) string {
	switch tag {
	case "minecraft:load":
		return "#minecraft:load"
	case "minecraft:tick":
		return "#minecraft:tick"
	default:
		return "#" + tag
	}
}

// runFunctionTag 在标签存在且非空时以服务器来源执行它。
func (s *Server) runFunctionTag(tag string) {
	if lines, ok := s.functionTagLines(tag); !ok || len(lines) == 0 {
		return
	}
	executor, source := s.functionExecutionSource("")
	s.handleFunctionCommand(executor, executor, source, r2110FunctionTagArg(tag), 0)
}

// runDueScheduledFunctions 取出并执行本帧到期的计划函数；执行在锁外进行。
func (s *Server) runDueScheduledFunctions() {
	now := s.worldAge.Load()
	s.scheduledMu.Lock()
	if len(s.scheduledFunctions) == 0 {
		s.scheduledMu.Unlock()
		return
	}
	var due []scheduledFunction
	kept := s.scheduledFunctions[:0]
	for _, scheduled := range s.scheduledFunctions {
		if scheduled.dueTick <= now {
			due = append(due, scheduled)
			continue
		}
		kept = append(kept, scheduled)
	}
	s.scheduledFunctions = kept
	s.scheduledMu.Unlock()
	for _, scheduled := range due {
		executor, source := s.functionExecutionSource(scheduled.executor)
		s.handleFunctionCommand(executor, executor, source, scheduled.target, 0)
	}
}

// functionExecutionSource 解析计划/标签函数的执行会话与命令来源：优先
// 复用同名在线玩家（保留位置与输出），否则构造不联网的虚拟会话。
// 空名称表示服务器来源，权限按控制台放行（见 canUseCommand）。
func (s *Server) functionExecutionSource(name string) (*session, commandSource) {
	if name != "" {
		for _, player := range s.playerSnapshot() {
			if player != nil && strings.EqualFold(player.name, name) {
				return player, commandSourceForSession(player)
			}
		}
	}
	permLevel := s.config.FunctionPermissionLevel
	if permLevel <= 0 {
		permLevel = 2
	}
	return &session{server: s, name: name, writer: io.Discard, system: name == "", systemLevel: permLevel}, commandSource{}
}

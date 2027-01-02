//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Node 是密度函数图中的一个节点（原版 DensityFunction 的 JSON 形式）。
//
// 解析阶段只做结构校验与引用解析：未知类型、缺少必需参数、引用了不存在的
// 密度函数/噪声参数都会报错，而不是在计算时静默当作 0。
// 采样求值（第 2 阶段）在此结构上实现。
type Node struct {
	// Type 是节点类型（已去掉 minecraft: 前缀，如 "add"）。
	Type string
	// GridSlot 是该节点在 Evaluator 内插值网格槽位表中的下标 +1（0 = 未分配）。
	// 密集采样对每个方块查询一次 interpolated 网格，用 map[*Node] 查表会产生
	// 每秒数百万次哈希；Router 构造时统一分配下标后改为切片直取。
	GridSlot int32
	// FlatSlot / Cache2DSlot / OnceSlot 是 flat_cache / cache_2d / cache_once
	// 在 Evaluator 定长槽位缓存中的下标 +1（0 = 未分配，回退到 map）。
	FlatSlot    int32
	Cache2DSlot int32
	OnceSlot    int32
	// Kind 是 Type 的数值编码，在解析阶段一次性解析。求值器每点调用
	// Evaluate，字符串 switch 的哈希/比较是纯开销；Kind 让热路径只做
	// 整数跳转（未设置时为 nodeUnknown，回退按 Type 解析，兼容测试中
	// 直接构造的节点）。
	Kind nodeKind
	// Children 是子节点，顺序随类型而定（见 parseNode）。
	Children []*Node
	// Noise 是引用的噪声参数名（noise/shifted_noise/weird_scaled_sampler）。
	Noise string
	// NoiseRef 是解析阶段绑定的不可变噪声实例。它只依赖世界种子和噪声名，
	// 可在所有 Router 会话间共享，避免每个采样点做 string map 查询。
	NoiseRef *NormalNoise
	// BlendedRef 是 old_blended_noise 节点绑定的只读 BlendedNoise 实例。
	BlendedRef *BlendedNoise
	// Value 是 constant 的取值。
	Value float64
	// Min / Max 是 clamp、range_choice 的边界。
	Min float64
	Max float64
	// XZScale / YScale 是 noise、shifted_noise、old_blended_noise 的缩放。
	XZScale float64
	YScale  float64
	// Spline 是 spline 节点的控制点表。
	Spline *Spline
	// RarityMapper 是 weird_scaled_sampler 的映射方式（type_1/type_2）。
	RarityMapper string
	// r1602RarityKind / r1602CoordAxis are pre-encoded enum values to avoid
	// string switches on hot evaluation paths.
	r1602RarityKind uint8
	r1602CoordAxis  uint8
	// RefName 是被引用密度函数的注册名（本节点来自字符串引用时填充）。
	RefName string
	// CellHeight 是 find_top_surface 的网格高度。
	CellHeight int
	// LowerBound 是 find_top_surface 的搜索下界。
	LowerBound int
	// FromY / ToY / FromValue / ToValue 是 y_clamped_gradient 的四个端点参数。
	FromY     float64
	ToY       float64
	FromValue float64
	ToValue   float64
	// From 是 old_blended_noise 的遗留参数（按原版 JSON 顺序保存）。
	Legacy [5]float64
}

const (
	r1602CoordUnknown uint8 = iota
	r1602CoordX
	r1602CoordY
	r1602CoordZ
)

const (
	r1602RarityUnknown uint8 = iota
	r1602RarityType1
	r1602RarityType2
)

func r1602CoordAxisOf(name string) uint8 {
	switch name {
	case "minecraft:x":
		return r1602CoordX
	case "minecraft:y":
		return r1602CoordY
	case "minecraft:z":
		return r1602CoordZ
	}
	return r1602CoordUnknown
}

func r1602RarityKindOf(mapper string) uint8 {
	switch mapper {
	case "type_1":
		return r1602RarityType1
	case "type_2":
		return r1602RarityType2
	}
	return r1602RarityUnknown
}

// Spline 是原版 spline 密度函数（沿某个坐标做三次插值）。
type Spline struct {
	// Coordinate 是被插值的密度函数（如 weirdness）。
	Coordinate *Node
	// Points 是控制点，按 location 升序。
	Points []SplinePoint
}

// SplinePoint 是 spline 的一个控制点；Value 与 Sub 互斥
// （Sub 非空表示该点嵌套了子 spline）。
//
// Derivative 是原版控制点的 derivative（float 精度）。原版允许省略并自动补全，
// 本包目前要求数据显式提供：1.21.11 的原版数据 54 个控制点全部带 derivative。
type SplinePoint struct {
	Location   float64
	Value      float64
	Derivative float64
	Sub        *Spline
}

// nodeFields 描述每种节点类型需要的字段名。
type nodeFields struct {
	// nodes 是需要按密度函数节点解析的字段（顺序即 Children 顺序）。
	nodes []string
	// numbers 是需要数值的字段（顺序即写回语义）。
	numbers []string
	// refs 是需要噪声参数名的字段。
	refs []string
	// enums 是枚举字符串字段。
	enums []string
	// spline 表示该类型带 spline 字段。
	spline bool
}

// nodeSchemas 是原版 overworld 路由实际用到的节点类型表。
var nodeSchemas = map[string]nodeFields{
	"constant":           {numbers: []string{"argument"}},
	"add":                {nodes: []string{"argument1", "argument2"}},
	"mul":                {nodes: []string{"argument1", "argument2"}},
	"min":                {nodes: []string{"argument1", "argument2"}},
	"max":                {nodes: []string{"argument1", "argument2"}},
	"abs":                {nodes: []string{"argument"}},
	"square":             {nodes: []string{"argument"}},
	"cube":               {nodes: []string{"argument"}},
	"half_negative":      {nodes: []string{"argument"}},
	"quarter_negative":   {nodes: []string{"argument"}},
	"squeeze":            {nodes: []string{"argument"}},
	"clamp":              {nodes: []string{"input"}, numbers: []string{"min", "max"}},
	"y_clamped_gradient": {numbers: []string{"from_y", "to_y", "from_value", "to_value"}},
	"noise":              {refs: []string{"noise"}, numbers: []string{"xz_scale", "y_scale"}},
	"shifted_noise":      {refs: []string{"noise"}, numbers: []string{"xz_scale", "y_scale"}, nodes: []string{"shift_x", "shift_y", "shift_z"}},
	"shift_a":            {refs: []string{"argument"}},
	"shift_b":            {refs: []string{"argument"}},
	// shift 的参数和 shift_a/shift_b 一样是噪声参数名（原版 Shift 记录持有
	// NoiseHolder，JSON 里就是噪声 ID 字符串），不是密度函数引用。
	"shift":                {refs: []string{"argument"}},
	"weird_scaled_sampler": {nodes: []string{"input"}, refs: []string{"noise"}, enums: []string{"rarity_value_mapper"}},
	"old_blended_noise":    {numbers: []string{"xz_scale", "y_scale", "xz_factor", "y_factor", "smear_scale_multiplier"}},
	"spline":               {spline: true},
	"range_choice":         {nodes: []string{"input", "when_in_range", "when_out_of_range"}, numbers: []string{"min_inclusive", "max_exclusive"}},
	"interpolated":         {nodes: []string{"argument"}},
	"flat_cache":           {nodes: []string{"argument"}},
	"cache_2d":             {nodes: []string{"argument"}},
	"cache_once":           {nodes: []string{"argument"}},
	"cache_all_in_cell":    {nodes: []string{"argument"}},
	"blend_density":        {nodes: []string{"argument"}},
	"blend_alpha":          {},
	"blend_offset":         {},
	"end_islands":          {},
	"invert":               {nodes: []string{"argument"}},
	"find_top_surface":     {nodes: []string{"density", "upper_bound"}, numbers: []string{"lower_bound", "cell_height"}},
}

// nodeKind 是密度函数节点类型的数值编码（求值热路径避免字符串 switch）。
type nodeKind uint8

const (
	nodeUnknown nodeKind = iota
	nodeConstant
	nodeCoordinate
	nodeAdd
	nodeMul
	nodeMin
	nodeMax
	nodeAbs
	nodeSquare
	nodeCube
	nodeHalfNegative
	nodeQuarterNegative
	nodeInvert
	nodeSqueeze
	nodeClamp
	nodeYClampedGradient
	nodeNoise
	nodeShiftedNoise
	nodeShift
	nodeShiftA
	nodeShiftB
	nodeWeirdScaledSampler
	nodeRangeChoice
	nodeBlendDensity
	nodeEndIslands
	nodeBlendAlpha
	nodeBlendOffset
	nodeFlatCache
	nodeCache2D
	nodeCacheOnce
	nodeCacheAllInCell
	nodeSpline
	nodeOldBlendedNoise
	nodeInterpolated
	nodeFindTopSurface
)

// nodeKindOf 把节点类型名映射为数值编码；未知类型返回 nodeUnknown。
func nodeKindOf(kind string) nodeKind {
	switch kind {
	case "constant":
		return nodeConstant
	case "coordinate":
		return nodeCoordinate
	case "add":
		return nodeAdd
	case "mul":
		return nodeMul
	case "min":
		return nodeMin
	case "max":
		return nodeMax
	case "abs":
		return nodeAbs
	case "square":
		return nodeSquare
	case "cube":
		return nodeCube
	case "half_negative":
		return nodeHalfNegative
	case "quarter_negative":
		return nodeQuarterNegative
	case "invert":
		return nodeInvert
	case "squeeze":
		return nodeSqueeze
	case "clamp":
		return nodeClamp
	case "y_clamped_gradient":
		return nodeYClampedGradient
	case "noise":
		return nodeNoise
	case "shifted_noise":
		return nodeShiftedNoise
	case "shift":
		return nodeShift
	case "shift_a":
		return nodeShiftA
	case "shift_b":
		return nodeShiftB
	case "weird_scaled_sampler":
		return nodeWeirdScaledSampler
	case "range_choice":
		return nodeRangeChoice
	case "blend_density":
		return nodeBlendDensity
	case "end_islands":
		return nodeEndIslands
	case "blend_alpha":
		return nodeBlendAlpha
	case "blend_offset":
		return nodeBlendOffset
	case "flat_cache":
		return nodeFlatCache
	case "cache_2d":
		return nodeCache2D
	case "cache_once":
		return nodeCacheOnce
	case "cache_all_in_cell":
		return nodeCacheAllInCell
	case "spline":
		return nodeSpline
	case "old_blended_noise":
		return nodeOldBlendedNoise
	case "interpolated":
		return nodeInterpolated
	case "find_top_surface":
		return nodeFindTopSurface
	}
	return nodeUnknown
}

// parseNode 解析一个密度函数节点（raw 可以是字符串引用或对象）。
// data 用于解析引用；where 用于报错定位。
func parseNode(data *Data, where string, raw json.RawMessage) (*Node, []Problem) {
	return parseNodeMemo(data, where, raw, make(map[string]*Node))
}

// parseNodeMemo 与 parseNode 相同，但通过 memo 复用到同一命名密度函数的引用，
// 使 DAG 中多次引用的 flat_cache / cache_2d / interpolated / cache_once 共享
// 同一个 *Node（与原版 Registry<DensityFunction> 语义一致），消除重复建格与重复求值。
func trimLeftJSON(raw []byte) []byte {
	for len(raw) > 0 && (raw[0] == ' ' || raw[0] == '\t' || raw[0] == '\r' || raw[0] == '\n') {
		raw = raw[1:]
	}
	return raw
}

func parseNodeMemo(data *Data, where string, raw json.RawMessage, memo map[string]*Node) (*Node, []Problem) {
	raw = trimLeftJSON(raw)
	if len(raw) == 0 {
		return nil, []Problem{{Where: where, Detail: "空节点"}}
	}
	// 字符串形式：对密度函数的引用。
	if raw[0] == '"' {
		var ref string
		if err := json.Unmarshal(raw, &ref); err == nil {
			name := qualify(ref)
			if memo != nil {
				if cached, ok := memo[name]; ok {
					return cached, nil
				}
			}
			payload, ok := data.Functions[name]
			if !ok {
				// 原版内置的坐标密度函数没有 JSON 文件，直接按名字识别
				// （DensityFunctions.Y/X/Z）。
				if builtinCoordinateNode(name) {
					node := &Node{Type: "coordinate", Kind: nodeCoordinate, RefName: name, r1602CoordAxis: r1602CoordAxisOf(name)}
					if memo != nil {
						memo[name] = node
					}
					return node, nil
				}
				return nil, []Problem{{Where: where, Detail: "缺少密度函数 " + name}}
			}
			node, problems := parseNodeMemo(data, name, payload, memo)
			if node != nil {
				node.RefName = name
				if memo != nil && len(problems) == 0 {
					memo[name] = node
				}
			}
			return node, problems
		}
	}
	if raw[0] != '{' {
		// 数据文件也可以是纯数字（如 minecraft:zero = 0），等价于 constant。
		var number float64
		if numberErr := json.Unmarshal(raw, &number); numberErr == nil {
			return &Node{Type: "constant", Kind: nodeConstant, Value: number}, nil
		}
		return nil, []Problem{{Where: where, Detail: "节点不是 JSON 对象"}}
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, []Problem{{Where: where, Detail: "节点不是 JSON 对象"}}
	}
	rawType, ok := object["type"]
	if !ok {
		return nil, []Problem{{Where: where, Detail: "节点缺少 type 字段"}}
	}
	var typeName string
	if err := json.Unmarshal(rawType, &typeName); err != nil || typeName == "" {
		return nil, []Problem{{Where: where, Detail: "节点缺少 type 字段"}}
	}
	short := strings.TrimPrefix(typeName, "minecraft:")
	schema, ok := nodeSchemas[short]
	if !ok {
		return nil, []Problem{{Where: where, Detail: "不支持的节点类型 " + typeName}}
	}
	node := &Node{Type: short, Kind: nodeKindOf(short)}
	if len(schema.nodes) > 0 {
		node.Children = make([]*Node, 0, len(schema.nodes))
	}
	var problems []Problem

	for _, key := range schema.nodes {
		childRaw, ok := object[key]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 " + key})
			continue
		}
		child, childProblems := parseNodeMemo(data, where+"/"+key, childRaw, memo)
		problems = append(problems, childProblems...)
		if child != nil {
			node.Children = append(node.Children, child)
		}
	}
	for i, key := range schema.numbers {
		numRaw, present := object[key]
		if !present {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 " + key})
			continue
		}
		var value float64
		if err := json.Unmarshal(numRaw, &value); err != nil {
			problems = append(problems, Problem{Where: where, Detail: "字段 " + key + " 不是数字"})
			continue
		}
		switch {
		case short == "constant" && key == "argument":
			node.Value = value
		case short == "clamp" && key == "min":
			node.Min = value
		case short == "clamp" && key == "max":
			node.Max = value
		case short == "range_choice" && key == "min_inclusive":
			node.Min = value
		case short == "range_choice" && key == "max_exclusive":
			node.Max = value
		case key == "xz_scale":
			node.XZScale = value
		case key == "y_scale":
			node.YScale = value
		case short == "old_blended_noise":
			node.Legacy[i] = value
		case short == "find_top_surface" && key == "cell_height":
			node.CellHeight = int(value)
		case short == "find_top_surface" && key == "lower_bound":
			node.LowerBound = int(value)
		case short == "y_clamped_gradient" && key == "from_y":
			node.FromY = value
		case short == "y_clamped_gradient" && key == "to_y":
			node.ToY = value
		case short == "y_clamped_gradient" && key == "from_value":
			node.FromValue = value
		case short == "y_clamped_gradient" && key == "to_value":
			node.ToValue = value
		}
	}
	for _, key := range schema.refs {
		refRaw, ok := object[key]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 " + key})
			continue
		}
		var name string
		if err := json.Unmarshal(refRaw, &name); err != nil {
			problems = append(problems, Problem{Where: where, Detail: "字段 " + key + " 不是字符串"})
			continue
		}
		noise := qualify(name)
		if _, ok := data.Noises[noise]; !ok {
			problems = append(problems, Problem{Where: where, Detail: "缺少噪声参数 " + noise})
			continue
		}
		node.Noise = noise
	}
	for _, key := range schema.enums {
		enumRaw, ok := object[key]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 " + key})
			continue
		}
		var value string
		if err := json.Unmarshal(enumRaw, &value); err != nil {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 " + key})
			continue
		}
		node.RarityMapper = value
		node.r1602RarityKind = r1602RarityKindOf(value)
	}
	if schema.spline {
		splineRaw, ok := object["spline"]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: "缺少字段 spline"})
		} else {
			spline, splineProblems := parseSplineMemo(data, where+"/spline", splineRaw, memo)
			problems = append(problems, splineProblems...)
			node.Spline = spline
		}
	}
	return node, problems
}

func parseSplineMemo(data *Data, where string, raw json.RawMessage, memo map[string]*Node) (*Spline, []Problem) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return nil, []Problem{{Where: where, Detail: "spline 不是对象"}}
	}
	coordRaw, ok := object["coordinate"]
	if !ok {
		return nil, []Problem{{Where: where, Detail: "spline 缺少 coordinate"}}
	}
	coordNode, problems := parseNodeMemo(data, where+"/coordinate", coordRaw, memo)
	if coordNode == nil {
		return nil, problems
	}
	spline := &Spline{Coordinate: coordNode}
	pointsRaw, ok := object["points"]
	if !ok {
		return spline, append(problems, Problem{Where: where, Detail: "spline 缺少 points"})
	}
	var points []map[string]json.RawMessage
	if err := json.Unmarshal(pointsRaw, &points); err != nil || len(points) == 0 {
		return spline, append(problems, Problem{Where: where, Detail: "spline 缺少 points"})
	}
	spline.Points = make([]SplinePoint, 0, len(points))
	for i, point := range points {
		if point == nil {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点不是对象", i)})
			continue
		}
		locRaw, ok := point["location"]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点缺少 location", i)})
			continue
		}
		var location float64
		if err := json.Unmarshal(locRaw, &location); err != nil {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点缺少 location", i)})
			continue
		}
		out := SplinePoint{Location: location}
		derivRaw, ok := point["derivative"]
		if !ok {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点缺少 derivative（本包未实现缺省导数补全）", i)})
			continue
		}
		var derivative float64
		if err := json.Unmarshal(derivRaw, &derivative); err != nil {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点缺少 derivative（本包未实现缺省导数补全）", i)})
			continue
		}
		out.Derivative = derivative
		valRaw := trimLeftJSON(point["value"])
		if len(valRaw) == 0 {
			problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点 value 非法", i)})
			continue
		}
		if valRaw[0] == '{' {
			sub, subProblems := parseSplineMemo(data, where, valRaw, memo)
			problems = append(problems, subProblems...)
			out.Sub = sub
		} else {
			var typed float64
			if err := json.Unmarshal(valRaw, &typed); err != nil {
				problems = append(problems, Problem{Where: where, Detail: fmt.Sprintf("第 %d 个控制点 value 非法", i)})
				continue
			}
			out.Value = typed
		}
		spline.Points = append(spline.Points, out)
	}
	slices.SortStableFunc(spline.Points, func(a, b SplinePoint) int {
		if a.Location < b.Location {
			return -1
		}
		if a.Location > b.Location {
			return 1
		}
		return 0
	})
	return spline, problems
}

// indexOf 返回 key 在列表中的下标（不存在时返回 -1）。
func indexOf(list []string, key string) int {
	for i, item := range list {
		if item == key {
			return i
		}
	}
	return -1
}

// builtinCoordinateNode 报告该名字是否是原版内置的坐标密度函数
// （DensityFunctions.Y/X/Z，没有对应的数据文件）。
func builtinCoordinateNode(name string) bool {
	switch name {
	case "minecraft:x", "minecraft:y", "minecraft:z":
		return true
	}
	return false
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"sync"
)

// BlockChange 是命令放置产生的一次方块写入（世界坐标 + 完整方块状态）。
type BlockChange struct {
	X, Y, Z int
	Block   SurfaceBlock
}

// commandJigsawMaxDepth 是 /place jigsaw 的默认连接展开深度。
const commandJigsawMaxDepth = 6

// Placement 为 /place 命令提供已加载的原版地物/结构数据。每个放置调用使用
// 独立的 Router 会话，因此可以在多个玩家命令之间并发使用。
type Placement struct {
	base *Router
}

// NewPlacement 加载原版世界生成数据并为指定噪声设置创建放置器。
func NewPlacement(settingName string, seed int64) (*Placement, error) {
	data, err := Load()
	if err != nil {
		return nil, err
	}
	base, err := NewRouter(data, settingName, seed)
	if err != nil {
		return nil, err
	}
	return &Placement{base: base}, nil
}

// PlaceFeature 在方块坐标 (x, y, z) 放置一个 placed_feature；若名称只存在于
// configured_feature 注册表，则直接执行该配置（不应用 placement 修饰器）。
// center 是目标区块的已加载地形快照，用于地物的高度/支撑判断。
func (p *Placement) PlaceFeature(name string, x, y, z int, center *GeneratedChunk, seed int64) ([]BlockChange, error) {
	if center == nil {
		return nil, fmt.Errorf("目标区块快照为空")
	}
	name = qualify(strings.TrimSpace(name))
	if name == "" {
		return nil, fmt.Errorf("地物名称为空")
	}
	if !center.InRange(x, y, z) {
		return nil, fmt.Errorf("目标坐标不在区块快照范围内")
	}
	session := p.base.NewSession()
	defer p.base.ReleaseSession(session)
	placed, err := session.commandFeature(name)
	if err != nil {
		return nil, err
	}
	var writes []featureWrite
	center.capture = &writes
	center.captureOutside = false
	world := session.newFeatureWorld(center)
	random := newFeatureRandom(seed)
	// biomes 传 nil：/place feature 由玩家显式选择目标位置，不能因为当前
	// 区块的原版群系与 feature 的 biome 标签不一致而静默不放置。
	session.applyPlacedFeatureFrom(center, world, random, placed, nil, featurePosition{x: x, y: y, z: z})
	return blockChanges(writes), nil
}

// PlaceStructure 在区块 (chunkX, chunkZ) 生成并放置一个已加载结构。
// center 是该区块的已加载地形快照；结构的起点高度、模板池展开与专用生成器
// 完全复用区块生成时的实现。
func (p *Placement) PlaceStructure(name string, chunkX, chunkZ int, center *GeneratedChunk, seed int64) ([]BlockChange, error) {
	if center == nil {
		return nil, fmt.Errorf("目标区块快照为空")
	}
	if center.ChunkX != chunkX || center.ChunkZ != chunkZ {
		return nil, fmt.Errorf("目标区块快照与坐标不一致")
	}
	name = qualify(strings.TrimSpace(name))
	if name == "" {
		return nil, fmt.Errorf("结构名称为空")
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil, err
	}
	definition, ok := runtime.defs[name]
	if !ok {
		return nil, fmt.Errorf("未知结构：%s", name)
	}
	session := p.base.NewSession()
	defer p.base.ReleaseSession(session)
	start := runtime.buildStructure(definition, seed, chunkX, chunkZ, chunkX, chunkZ, session)
	if start == nil || len(start.pieces) == 0 {
		return nil, fmt.Errorf("结构 %s 无法在该位置生成起点", name)
	}
	var writes []featureWrite
	center.capture = &writes
	center.captureOutside = false
	structureRandom := newFeatureRandom(0)
	decorationRandom := newFeatureWorldgenRandom()
	decorationSeed := decorationRandom.setDecorationSeed(seed, center.MinX, center.MinZ)
	featureIndex := runtime.stepIndexes[name]
	step := structureGenerationStep(definition.Step)
	structureRandom.setSeed(decorationSeed + int64(featureIndex) + int64(10000*step))
	session.placeStructurePieces(center, start.pieces, nil, structureRandom, nil, false)
	return blockChanges(writes), nil
}

// PlaceJigsaw 在精确坐标 (x, y, z) 放置一个 jigsaw 结构起点：从 startPool
// 按权重选择起点模板，再用 targetPool 覆盖展开连接；未知模板池明确报错。
// 世界生成路径的 buildStructure 仍使用各 jigsaw 方块自带的池，不受影响。
func (p *Placement) PlaceJigsaw(startPool, targetPool string, x, y, z int, center *GeneratedChunk, seed int64) ([]BlockChange, error) {
	if center == nil {
		return nil, fmt.Errorf("目标区块快照为空")
	}
	startPool = qualify(strings.TrimSpace(startPool))
	targetPool = qualify(strings.TrimSpace(targetPool))
	if startPool == "" || targetPool == "" {
		return nil, fmt.Errorf("模板池名称不能为空")
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil, err
	}
	startDefinition, err := runtime.pool(startPool)
	if err != nil {
		return nil, err
	}
	if startDefinition == nil || len(startDefinition.Elements) == 0 {
		return nil, fmt.Errorf("未知模板池：%s", startPool)
	}
	targetDefinition, err := runtime.pool(targetPool)
	if err != nil {
		return nil, err
	}
	if targetDefinition == nil || len(targetDefinition.Elements) == 0 {
		return nil, fmt.Errorf("未知模板池：%s", targetPool)
	}
	session := p.base.NewSession()
	defer p.base.ReleaseSession(session)

	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, x>>4, z>>4)
	element, ok := runtime.choosePoolElement(startPool, random)
	if !ok || isEmptyPoolElement(element) {
		return nil, fmt.Errorf("模板池 %s 没有可放置的起点元素", startPool)
	}
	template, err := runtime.data.ParsedTemplate(element.Location)
	if err != nil {
		return nil, fmt.Errorf("模板池 %s 的起点元素不是结构模板：%w", startPool, err)
	}
	rotation := templateRotation(random.nextIntBounded(4))
	piece := makeJigsawPiece(runtime, element, template, x, y, z, rotation)
	start := &structureStart{pieces: []structurePiece{piece}}
	layoutRandom := newLegacyRandom(0)
	layoutRandom.setLargeFeatureSeed(seed, x>>4, z>>4)
	layoutRandom.consumeCount(2)
	definition := structureDefinition{
		Type:                  "minecraft:jigsaw",
		StartPool:             startPool,
		Size:                  commandJigsawMaxDepth,
		MaxDistanceFromCenter: 80,
	}
	runtime.expandJigsawStart(definition, piece, start, layoutRandom, session, targetPool)

	var writes []featureWrite
	center.capture = &writes
	center.captureOutside = false
	structureRandom := newFeatureRandom(0)
	session.placeStructurePieces(center, start.pieces, nil, structureRandom, nil, false)
	return blockChanges(writes), nil
}

var templatePoolNamesCached = sync.OnceValues(func() ([]string, error) {
	data, err := LoadStructureData()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(data.TemplatePools))
	for name := range data.TemplatePools {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
})

// TemplatePoolNames 返回全部已加载模板池的注册名（排序），供 /place jigsaw 补全。
func TemplatePoolNames() ([]string, error) {
	names, err := templatePoolNamesCached()
	if err != nil {
		return nil, err
	}
	return slices.Clone(names), nil
}

// commandFeature 解析 placed_feature 或 configured_feature。configured 定义
// 只执行一次并缓存到会话中。
func (r *Router) commandFeature(name string) (placedFeature, error) {
	if placed, ok := r.features.placed[name]; ok {
		if !placed.supported || !placed.hasRuntime() {
			return placedFeature{}, fmt.Errorf("地物 %s 尚未支持运行时放置", name)
		}
		return placed, nil
	}
	raw, ok := r.features.configured[name]
	if !ok {
		return placedFeature{}, fmt.Errorf("未知地物：%s", name)
	}
	if cached, ok := r.configuredCache[name]; ok {
		return cached, nil
	}
	var configured struct {
		Type   string          `json:"type"`
		Config json.RawMessage `json:"config"`
	}
	if err := json.Unmarshal(raw, &configured); err != nil {
		return placedFeature{}, fmt.Errorf("解析 configured_feature %s 失败：%w", name, err)
	}
	placed := r.parseConfiguredFeature(placedFeature{
		feature: name, kind: qualify(configured.Type), supported: true,
	}, configured.Config)
	if !placed.supported || !placed.hasRuntime() {
		return placedFeature{}, fmt.Errorf("地物 %s 尚未支持运行时放置", name)
	}
	r.configuredCache[name] = placed
	return placed, nil
}

func blockChanges(writes []featureWrite) []BlockChange {
	if len(writes) == 0 {
		return nil
	}
	changes := make([]BlockChange, len(writes))
	for i, write := range writes {
		changes[i] = BlockChange{X: write.x, Y: write.y, Z: write.z, Block: write.block}
	}
	return changes
}

var worldgenFeatureNames = sync.OnceValues(func() ([]string, error) {
	data, err := Load()
	if err != nil {
		return nil, err
	}
	features, err := parseFeatureRegistry(data)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(features.placed)+len(features.configured))
	for name := range features.placed {
		seen[name] = struct{}{}
	}
	for name := range features.configured {
		seen[name] = struct{}{}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
})

// FeatureNames 返回全部已加载的 placed/configured feature 注册名（排序）。
func FeatureNames() ([]string, error) {
	return worldgenFeatureNames()
}

var structureNamesCached = sync.OnceValues(func() ([]string, error) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(runtime.defs))
	for name := range runtime.defs {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
})

// StructureNames 返回全部已加载结构的注册名（排序）。
func StructureNames() ([]string, error) {
	names, err := structureNamesCached()
	if err != nil {
		return nil, err
	}
	return slices.Clone(names), nil
}

// TemplateEntity 是 /place template 放置模板时带出的实体（位置已按
// rotation/mirror 变换到世界坐标）。
type TemplateEntity struct {
	Type   string
	X      float64
	Y      float64
	Z      float64
	Item   string
	Facing string
	// NBT 是模板实体的完整 SNBT（不含 id/pos），由服务器走 /summon 路径应用。
	NBT string
}

// TemplateBlockEntityChange 是一次模板放置产生的方块实体写入。Clear 为 true
// 表示规则 clear 修改器要求清除该位置已有方块实体；否则 Entity 是最终实体。
type TemplateBlockEntityChange struct {
	X, Y, Z int
	Entity  GeneratedBlockEntity
	Clear   bool
}

// TemplatePlacementResult 是 /place template 的结果：方块变更、模板实体与
// 方块实体变更。
type TemplatePlacementResult struct {
	Changes       []BlockChange
	Entities      []TemplateEntity
	BlockEntities []TemplateBlockEntityChange
}

// PlaceTemplate 在精确坐标 (x, y, z) 放置一个结构模板，支持原版
// rotation（none/clockwise_90/180/counterclockwise_90）与 mirror
// （none/left_right/front_back），并可通过 blocks/entities 控制是否写入
// 方块/收集模板实体。center 用于记录写入；越界写入也通过 capture 返回。
func (p *Placement) PlaceTemplate(name string, x, y, z int, rotationName, mirrorName string, blocks, entities bool, center *GeneratedChunk, seed int64) (*TemplatePlacementResult, error) {
	return p.PlaceTemplateWithProcessors(name, x, y, z, rotationName, mirrorName, "", blocks, entities, center, seed)
}

// PlaceTemplateWithProcessors 与 PlaceTemplate 相同，但会先对模板应用指定的
// processor_list（空名称表示不应用处理器）。处理器列表来自原版
// worldgen/processor_list 注册表；未知名称返回错误而不是静默忽略。
func (p *Placement) PlaceTemplateWithProcessors(name string, x, y, z int, rotationName, mirrorName, processorName string, blocks, entities bool, center *GeneratedChunk, seed int64) (*TemplatePlacementResult, error) {
	if center == nil {
		return nil, fmt.Errorf("目标区块快照为空")
	}
	name = qualify(strings.TrimSpace(name))
	if name == "" {
		return nil, fmt.Errorf("模板名称为空")
	}
	rotation, err := parseTemplateRotationName(rotationName)
	if err != nil {
		return nil, err
	}
	mirrorX, mirrorZ, err := parseTemplateMirrorName(mirrorName)
	if err != nil {
		return nil, err
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		return nil, err
	}
	template, err := runtime.data.ParsedTemplate(name)
	if err != nil {
		return nil, fmt.Errorf("未知模板：%s", name)
	}
	if len(template.Palettes) > 1 {
		idx := newFeatureRandom(seed).nextIntBounded(len(template.Palettes))
		copyTemplate := *template
		copyTemplate.Palette = append([]SurfaceBlock(nil), template.Palettes[idx]...)
		copyTemplate.Palettes = nil
		copyTemplate.paletteRoll = len(template.Palettes)
		template = &copyTemplate
	}
	processorName = qualify(strings.TrimSpace(processorName))
	if processorName != "" {
		if _, ok := runtime.data.ProcessorList(processorName); !ok {
			return nil, fmt.Errorf("未知处理器列表：%s", processorName)
		}
		template = runtime.applyProcessorList(template, processorName, newFeatureRandom(seed))
	}
	result := &TemplatePlacementResult{}
	if blocks {
		var writes []featureWrite
		var beCaptured map[[3]int]GeneratedBlockEntity
		var beCleared map[[3]int]struct{}
		needBE := processorName != ""
		if !needBE {
			for i := range template.Blocks {
				if template.Blocks[i].NBT != nil {
					needBE = true
					break
				}
			}
		}
		if needBE {
			beCaptured = make(map[[3]int]GeneratedBlockEntity)
			beCleared = make(map[[3]int]struct{})
			center.captureEntities = beCaptured
			center.captureClearedEntities = beCleared
		}
		center.capture = &writes
		center.captureOutside = false
		random := newFeatureRandom(seed)
		placeTemplateWithSettingsMirror(center, center, template, x, y, z, rotation, mirrorX, mirrorZ,
			random, nil, "rigid", [3]int{}, true, nil)
		center.capture = nil
		center.captureEntities = nil
		center.captureClearedEntities = nil
		result.Changes = blockChanges(writes)
		if totalBE := len(beCaptured) + len(beCleared); totalBE > 0 {
			positions := make([][3]int, 0, totalBE)
			for pos := range beCaptured {
				positions = append(positions, pos)
			}
			for pos := range beCleared {
				if _, ok := beCaptured[pos]; !ok {
					positions = append(positions, pos)
				}
			}
			if len(positions) > 1 {
				sort.Slice(positions, func(i, j int) bool {
					a, b := positions[i], positions[j]
					if a[1] != b[1] {
						return a[1] < b[1]
					}
					if a[2] != b[2] {
						return a[2] < b[2]
					}
					return a[0] < b[0]
				})
			}
			result.BlockEntities = make([]TemplateBlockEntityChange, 0, len(positions))
			for _, pos := range positions {
				if entity, ok := beCaptured[pos]; ok {
					result.BlockEntities = append(result.BlockEntities, TemplateBlockEntityChange{
						X: pos[0], Y: pos[1], Z: pos[2], Entity: entity,
					})
				} else {
					result.BlockEntities = append(result.BlockEntities, TemplateBlockEntityChange{
						X: pos[0], Y: pos[1], Z: pos[2], Clear: true,
					})
				}
			}
		}
	}
	if entities && len(template.Entities) > 0 {
		// 重新按相同的 rotation/mirror 变换模板实体位置；placeTemplateWithSettingsMirror
		// 也会把实体追加到 center.entities，这里直接用变换结果构造返回列表。
		result.Entities = make([]TemplateEntity, 0, len(template.Entities))
		for _, rawEntity := range template.Entities {
			pos, ok := templateEntityPos(rawEntity["pos"])
			if !ok {
				continue
			}
			fx, fy, fz := math.Floor(pos[0]), math.Floor(pos[1]), math.Floor(pos[2])
			local := [3]int{int(fx), int(fy), int(fz)}
			if mirrorX {
				local[0] = template.Size[0] - 1 - local[0]
			}
			if mirrorZ {
				local[2] = template.Size[2] - 1 - local[2]
			}
			transformed := transformTemplatePos(local, template.Size, rotation, false)
			entityType, _ := nbtStringValue(rawEntity["id"])
			if entityType == "" {
				continue
			}
			itemID := ""
			if item, ok := nbtCompoundValue(rawEntity["Item"]); ok {
				itemID, _ = nbtStringValue(item["id"])
				itemID = qualify(itemID)
			}
			facing := ""
			if raw, ok := rawEntity["facing"]; ok {
				facing, _ = nbtStringValue(raw)
			}
			result.Entities = append(result.Entities, TemplateEntity{
				Type: qualify(entityType),
				X:    float64(x+transformed[0]) + pos[0] - fx,
				Y:    float64(y+transformed[1]) + pos[1] - fy,
				Z:    float64(z+transformed[2]) + pos[2] - fz,
				Item: itemID, Facing: facing,
				NBT: templateEntityNBTString(rawEntity),
			})
		}
	}
	return result, nil
}

func parseTemplateRotationName(name string) (templateRotation, error) {
	switch name {
	case "", "none", "0":
		return rotateNone, nil
	case "clockwise_90", "90", "clockwise90":
		return rotateClockwise90, nil
	case "180":
		return rotate180, nil
	case "counterclockwise_90", "270", "counterclockwise90":
		return rotateCounterClockwise90, nil
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "none", "0":
		return rotateNone, nil
	case "clockwise_90", "90", "clockwise90":
		return rotateClockwise90, nil
	case "180":
		return rotate180, nil
	case "counterclockwise_90", "270", "counterclockwise90":
		return rotateCounterClockwise90, nil
	}
	return rotateNone, fmt.Errorf("未知模板旋转：%s（可用：none、clockwise_90、180、counterclockwise_90）", name)
}

func parseTemplateMirrorName(name string) (mirrorX, mirrorZ bool, err error) {
	switch name {
	case "", "none":
		return false, false, nil
	case "left_right":
		return true, false, nil
	case "front_back":
		return false, true, nil
	}
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "none":
		return false, false, nil
	case "left_right":
		return true, false, nil
	case "front_back":
		return false, true, nil
	}
	return false, false, fmt.Errorf("未知模板镜像：%s（可用：none、left_right、front_back）", name)
}

var templateNamesCached = sync.OnceValues(func() ([]string, error) {
	data, err := LoadStructureData()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(data.Templates))
	for name := range data.Templates {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
})

// TemplateNames 返回全部已加载结构模板的注册名（排序），供 /place template 补全。
func TemplateNames() ([]string, error) {
	names, err := templateNamesCached()
	if err != nil {
		return nil, err
	}
	return slices.Clone(names), nil
}

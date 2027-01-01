//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"sync/atomic"
)

type templateWorld interface {
	BlockAt(x, y, z int) SurfaceBlock
}

// templateRotation 是结构模板的 0/90/180/270 度旋转。
type templateRotation int

const (
	rotateNone templateRotation = iota
	rotateClockwise90
	rotate180
	rotateCounterClockwise90
)

// transformTemplatePos 把模板局部坐标变换到放置后的局部坐标。
func transformTemplatePos(pos [3]int, size [3]int, rotation templateRotation, mirror bool) [3]int {
	x, y, z := pos[0], pos[1], pos[2]
	if mirror {
		x = size[0] - 1 - x
	}
	switch rotation {
	case rotateClockwise90:
		return [3]int{size[2] - 1 - z, y, x}
	case rotate180:
		return [3]int{size[0] - 1 - x, y, size[2] - 1 - z}
	case rotateCounterClockwise90:
		return [3]int{z, y, size[0] - 1 - x}
	default:
		return [3]int{x, y, z}
	}
}

// transformedSize 返回旋转后的模板尺寸。
func transformedSize(size [3]int, rotation templateRotation) [3]int {
	if rotation == rotateClockwise90 || rotation == rotateCounterClockwise90 {
		return [3]int{size[2], size[1], size[0]}
	}
	return size
}

// placeTemplate 把一个结构模板按旋转/镜像写入区块；越界部分裁掉。
func placeTemplate(chunk *GeneratedChunk, template *structureTemplate, originX, originY, originZ int, rotation templateRotation, mirror bool, random *legacyRandom) {
	placeTemplateWithWorld(chunk, nil, template, originX, originY, originZ, rotation, mirror, random)
}

func placeTemplateWithWorld(chunk *GeneratedChunk, world templateWorld, template *structureTemplate,
	originX, originY, originZ int, rotation templateRotation, mirror bool, random *legacyRandom) {
	placeTemplateWithWorldProjection(chunk, world, template, originX, originY, originZ, rotation, mirror, random, "rigid")
}

// placeTemplateWithWorldProjection 按模板池元素的 projection 放置模板。
// terrain_matching 对应原版 HeightmapProcessor(WORLD_SURFACE_WG, -1)：
// 非空气方块的最终 y = 该列 NOISE 阶段最高非空气 y + 模板局部 y。
func placeTemplateWithWorldProjection(chunk *GeneratedChunk, world templateWorld, template *structureTemplate,
	originX, originY, originZ int, rotation templateRotation, mirror bool, random *legacyRandom, projection string) {
	placeTemplateWithWorldProjectionAnchor(chunk, world, template, originX, originY, originZ, rotation, mirror, random, nil, projection, [3]int{}, false)
}

// placeTemplateWithWorldProjectionAnchor 的 structureRandom 是结构放置共享随机流
// （ChunkGenerator.applyBiomeDecoration 的 WorldgenRandom）。原版模板放置中
// 每个 BlockEntityInfo 若对应的方块实体实现 RandomizableContainer，且该方块
// 落在当前区块内，就会调用 random.nextLong() 写入 LootTableSeed；该消耗会
// 影响同一结构后续 FeaturePoolElement 等片段的随机流。普通模板放置/测试
// 传入 nil 即可跳过这项共享流消耗。
func placeTemplateWithWorldProjectionAnchor(chunk *GeneratedChunk, world templateWorld, template *structureTemplate,
	originX, originY, originZ int, rotation templateRotation, mirror bool, random *legacyRandom, structureRandom *legacyRandom, projection string, anchor [3]int, placeAir bool) {
	placeTemplateWithSettings(chunk, world, template, originX, originY, originZ, rotation, mirror, random, structureRandom, projection, anchor, placeAir, nil)
}

func placeTemplateWithSettings(chunk *GeneratedChunk, world templateWorld, template *structureTemplate,
	originX, originY, originZ int, rotation templateRotation, mirror bool, random, structureRandom *legacyRandom,
	projection string, anchor [3]int, placeAir bool, piece *structurePiece) {
	placeTemplateWithSettingsMirror(chunk, world, template, originX, originY, originZ, rotation, mirror, false, random, structureRandom, projection, anchor, placeAir, piece)
}

// templateHeightmapMatches 按原版 Heightmap.Types 的判定规则过滤方块：
// WORLD_SURFACE 取最高非空气方块；OCEAN_FLOOR 忽略流体；MOTION_BLOCKING
// 包含流体但忽略花草等非阻挡方块；MOTION_BLOCKING_NO_LEAVES 再忽略树叶。
func templateHeightmapMatches(block SurfaceBlock, heightmap string) bool {
	kind := strings.ToUpper(strings.TrimSpace(heightmap))
	switch kind {
	case "", "WORLD_SURFACE_WG", "WORLD_SURFACE":
		return !block.IsAir()
	case "OCEAN_FLOOR_WG", "OCEAN_FLOOR":
		if block.IsAir() || block.HasFluid() || strings.HasSuffix(block.Name, "_leaves") {
			return false
		}
		return !templateNonMotionBlocking(block.Name)
	case "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES":
		if block.IsAir() {
			return false
		}
		if strings.HasSuffix(block.Name, "_leaves") && kind == "MOTION_BLOCKING_NO_LEAVES" {
			return false
		}
		if block.HasFluid() {
			return true
		}
		return !templateNonMotionBlocking(block.Name)
	default:
		return false
	}
}

// templateNonMotionBlocking 列出不阻挡移动的常见植物/装饰方块；完整碰撞
// 形状仍由客户端/物理层处理，这里只用于高度图查询。
var templateNonMotionBlockingSuffixes = [...]string{
	"_sapling", "_torch", "_wall_torch", "_sign", "_wall_sign", "_hanging_sign",
	"_wall_hanging_sign", "_banner", "_wall_banner", "_carpet", "_pressure_plate",
	"_button", "_rail", "_powered_rail", "_detector_rail", "_activator_rail",
	"_flower", "_tulip", "_bush", "_grass", "_fern", "_vine", "_crop", "_stem",
	"_wart", "_lily_pad", "_snow", "_sculk_vein", "_glow_lichen", "_hanging_roots",
	"_cave_vines", "_kelp", "_seagrass", "_dead_bush", "_dandelion", "_poppy",
	"_orchid", "_allium", "_bluet", "_daisy", "_cornflower", "_lilac", "_rose",
	"_peony", "_sunflower", "short_grass", "tall_grass", "large_fern", "sweet_berry_bush",
	"dead_bush", "brown_mushroom", "red_mushroom", "crimson_fungus", "warped_fungus",
	"cobweb", "fire", "soul_fire", "lantern", "soul_lantern", "lever", "tripwire",
	"tripwire_hook", "string", "redstone_wire", "repeater", "comparator", "sea_pickle",
	"turtle_egg", "frogspawn", "pink_petals", "candle",
}

func templateNonMotionBlocking(name string) bool {
	n := strings.TrimPrefix(name, "minecraft:")
	for _, suffix := range templateNonMotionBlockingSuffixes {
		if n == suffix || strings.HasSuffix(n, suffix) {
			return true
		}
	}
	return false
}

const (
	templateHMValidBit          uint32 = 1 << 0
	templateHMOceanFloorBit     uint32 = 1 << 1
	templateHMMotionBlockingBit uint32 = 1 << 2
	templateHMMotionNoLeavesBit uint32 = 1 << 3
)

var templateHeightmapMaskCache [65536]atomic.Uint32

func templateHeightmapFlagsForID(id uint16) uint32 {
	if v := templateHeightmapMaskCache[id].Load(); v != 0 {
		return v
	}
	block := SurfaceBlockByID(id)
	flags := templateHMValidBit
	if !block.IsAir() {
		isLeaf := strings.HasSuffix(block.Name, "_leaves")
		hasFluid := block.HasFluid()
		nonBlocking := templateNonMotionBlocking(block.Name)
		if !hasFluid && !isLeaf && !nonBlocking {
			flags |= templateHMOceanFloorBit
		}
		if hasFluid || !nonBlocking {
			flags |= templateHMMotionBlockingBit
			if !isLeaf {
				flags |= templateHMMotionNoLeavesBit
			}
		}
	}
	templateHeightmapMaskCache[id].Store(flags)
	return flags
}

func (c *GeneratedChunk) HeightmapY(x, z int, heightmap string) (int, bool) {
	if c == nil || !c.InRange(x, c.MinY, z) {
		return 0, false
	}
	var wantBit uint32
	switch heightmap {
	case "", "WORLD_SURFACE_WG", "WORLD_SURFACE":
		col := (z-c.MinZ)*16 + (x - c.MinX)
		return c.heights[col], true
	case "OCEAN_FLOOR_WG", "OCEAN_FLOOR":
		wantBit = templateHMOceanFloorBit
	case "MOTION_BLOCKING":
		wantBit = templateHMMotionBlockingBit
	case "MOTION_BLOCKING_NO_LEAVES":
		wantBit = templateHMMotionNoLeavesBit
	default:
		kind := strings.ToUpper(strings.TrimSpace(heightmap))
		switch kind {
		case "", "WORLD_SURFACE_WG", "WORLD_SURFACE":
			col := (z-c.MinZ)*16 + (x - c.MinX)
			return c.heights[col], true
		case "OCEAN_FLOOR_WG", "OCEAN_FLOOR":
			wantBit = templateHMOceanFloorBit
		case "MOTION_BLOCKING":
			wantBit = templateHMMotionBlockingBit
		case "MOTION_BLOCKING_NO_LEAVES":
			wantBit = templateHMMotionNoLeavesBit
		default:
			return 0, false
		}
	}
	col := (z-c.MinZ)*16 + (x - c.MinX)
	top := c.heights[col]
	minY := c.MinY
	blocks := c.blocks
	for y := top; y >= minY; y-- {
		idx := (y-minY)*256 + col
		if idx < 0 || idx >= len(blocks) {
			continue
		}
		id := blocks[idx]
		if id == blockIDAir {
			continue
		}
		if (templateHeightmapFlagsForID(id) & wantBit) != 0 {
			return y, true
		}
	}
	return minY - 1, true
}

func templateGravityHeight(world templateWorld, x, z int, heightmap string) (int, bool) {
	type heightmapProvider interface {
		HeightmapY(int, int, string) (int, bool)
	}
	if provider, ok := world.(heightmapProvider); ok {
		return provider.HeightmapY(x, z, heightmap)
	}
	kind := strings.ToUpper(strings.TrimSpace(heightmap))
	switch kind {
	case "", "WORLD_SURFACE_WG", "WORLD_SURFACE", "OCEAN_FLOOR_WG", "OCEAN_FLOOR",
		"MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES":
	default:
		return 0, false
	}
	// 普通 templateWorld（如命令放置时的区块快照/自定义测试世界）从世界顶
	// 向下扫描，按所选高度图类型返回真实最高方块。
	for y := 319; y >= -64; y-- {
		if templateHeightmapMatches(world.BlockAt(x, y, z), kind) {
			return y, true
		}
	}
	type surfaceProvider interface{ SurfaceY(int, int) int }
	if provider, ok := world.(surfaceProvider); ok {
		return provider.SurfaceY(x, z), true
	}
	return 0, false
}

func placeTemplateWithSettingsMirror(chunk *GeneratedChunk, world templateWorld, template *structureTemplate,
	originX, originY, originZ int, rotation templateRotation, mirror, mirrorZ bool, random, structureRandom *legacyRandom,
	projection string, anchor [3]int, placeAir bool, piece *structurePiece) {
	if chunk == nil || template == nil {
		return
	}
	if world == nil {
		world = chunk
	}
	if template != nil && len(template.Palettes) > 1 {
		idx := 0
		if random != nil {
			idx = random.nextIntBounded(len(template.Palettes))
		}
		copyTemplate := *template
		copyTemplate.Palette = template.Palettes[idx]
		copyTemplate.Palettes = nil
		template = &copyTemplate
	} else if template != nil && template.paletteRoll > 0 && random != nil {
		// 多调色板已在 PlaceTemplate 阶段结合 processor 预先选定；这里只消费
		// 相同绑定的随机数，保持后续放置随机流与原版一致。
		random.nextIntBounded(template.paletteRoll)
	}
	hasRules := len(template.rules) > 0
	var limits map[int]int
	if hasRules {
		for i := range template.rules {
			if template.rules[i].Limit > 0 {
				limits = make(map[int]int)
				break
			}
		}
	}
	var written, pendingWater [][3]int
	if piece != nil && len(template.Blocks) > 0 {
		capHint := len(template.Blocks)
		if capHint > 64 {
			capHint = 64
		}
		written = make([][3]int, 0, capHint)
	}
	var placedSources map[[3]int]bool
	needWorldCheck := len(template.protectedBlocks) > 0 || template.lavaSubmerged
	transform := func(pos [3]int) [3]int {
		if piece != nil && piece.mansionMirrorZ {
			pos[2] = template.Size[2] - 1 - pos[2]
		}
		if mirrorZ {
			pos[2] = template.Size[2] - 1 - pos[2]
		}
		if mirror {
			pos[0] = template.Size[0] - 1 - pos[0]
		}
		return transformTemplatePos(pos, template.Size, rotation, false)
	}
	var gravityMinY map[[2]int]int
	if template.gravityHeightmap != "" {
		gravityMinY = make(map[[2]int]int)
		for _, block := range template.Blocks {
			if block.State < 0 || block.State >= len(template.Palette) {
				continue
			}
			pos := transform(block.Pos)
			key := [2]int{originX + pos[0], originZ + pos[2]}
			if current, ok := gravityMinY[key]; !ok || pos[1] < current {
				gravityMinY[key] = pos[1]
			}
		}
	}
	for _, block := range template.Blocks {
		if block.State < 0 || block.State >= len(template.Palette) {
			continue
		}
		state := template.Palette[block.State]
		pos := transform(block.Pos)
		x, y, z := originX+pos[0], originY+pos[1], originZ+pos[2]
		if template.gravityHeightmap != "" {
			if surface, ok := templateGravityHeight(world, x, z, template.gravityHeightmap); ok {
				y = surface + template.gravityOffset + (pos[1] - gravityMinY[[2]int{x, z}])
			}
		}
		var blockNBT = block.NBT
		if needWorldCheck {
			if existing := world.BlockAt(x, y, z); templateWorldBlockProtected(template, existing) {
				// 原版 ProtectedBlockProcessor 返回 null：该模板方块整体跳过，
				// 保留世界已有受保护方块，也不再运行后续 rule/NBT 修改器。
				continue
			} else if template.lavaSubmerged && existing.Name == "minecraft:lava" {
				// LavaSubmergedBlockProcessor：目标位置世界方块为熔岩时改为黑曜石。
				state = SurfaceBlock{Name: "minecraft:obsidian"}
			}
		}
		if state.Name == "minecraft:jigsaw" {
			// 原版设置中 JigsawReplacementProcessor 在元素 processor（如
			// bastion high_wall）之前执行：先把 jigsaw 替换为 final_state，
			// 再对替换后的状态应用 rule processor；final_state 为
			// structure_void 时该方块被移除。
			if final, ok := nbtStringValue(block.NBT["final_state"]); ok {
				parsed, err := parseSimpleBlockState(final)
				if err != nil || parsed.Name == "minecraft:structure_void" {
					continue
				}
				state = parsed
			} else {
				continue
			}
		}
		if hasRules {
			var clearedBlockEntity bool
			state, blockNBT, clearedBlockEntity = applyTemplateRulesWithNBTAtStatus(template, state, blockNBT, world.BlockAt, x, y, z, limits, anchor)
			if clearedBlockEntity && chunk.captureClearedEntities != nil {
				chunk.captureClearedEntities[[3]int{x, y, z}] = struct{}{}
			}
		}
		// SinglePoolElement 不忽略 air（只忽略 structure_block），需要按模板
		// 写入空气清空结构空间；Legacy/化石/传送门等忽略模板 air。
		if state.Name == "minecraft:air" && !placeAir {
			continue
		}
		if state.Name == "minecraft:structure_block" {
			if piece == nil {
				placeStructureMarker(chunk, block.NBT, x, y, z, rotation, mirror, random)
			}
			continue
		}
		if state.Name == "minecraft:structure_void" {
			continue
		}
		if projection == "terrain_matching" {
			if x < chunk.MinX || x >= chunk.MinX+16 || z < chunk.MinZ || z >= chunk.MinZ+16 {
				continue
			}
			top := chunk.baseHeights[(z-chunk.MinZ)*16+(x-chunk.MinX)]
			y = top + block.Pos[1]
		}
		if piece != nil {
			if !chunk.InRange(x, y, z) {
				continue
			}
			state = rotateMansionBlock(state, rotation, mirror, piece.mansionMirrorZ)
			placed := [3]int{x, y, z}
			written = append(written, placed)
			if templateWaterSource(state) {
				if placedSources == nil {
					placedSources = make(map[[3]int]bool)
				}
				placedSources[placed] = true
			} else if state.Properties["waterlogged"] == "false" && !(state.IsWater() || state.IsLava()) {
				replaced := world.BlockAt(x, y, z)
				if templateWaterSource(replaced) {
					state.Properties = maps.Clone(state.Properties)
					state.Properties["waterlogged"] = "true"
				} else if replaced.IsWater() {
					pendingWater = append(pendingWater, placed)
				}
			}
		} else if mirrorZ {
			state = rotateMansionBlock(state, rotation, mirror, mirrorZ)
		} else {
			state = rotateSurfaceBlock(state, rotation, mirror)
		}
		chunk.SetBlock(x, y, z, state)
		if structureRandom != nil && blockNBT != nil &&
			chunk.InRange(x, y, z) && isRandomizableContainerBlock(state.Name) {
			// 原版 StructureTemplate.placeInWorld 对模板中带 NBT 的容器方块实体
			// 会写入 LootTableSeed = sharedRandom.nextLong()，无论该容器是否
			// 声明 LootTable。gmcs 战利品内容仍在生成阶段物化，但共享随机流
			// 必须与官方保持同一次 nextLong 消耗。
			structureRandom.nextLong()
		}
		if entity, ok := generatedBlockEntityFromNBT(state.Name, blockNBT); ok {
			entity.Type = blockEntityTypeName(entity.Type)
			if random != nil {
				initLootBlockEntity(&entity, random)
			}
			chunk.SetBlockEntity(x, y, z, entity)
		}
	}
	if piece != nil {
		updateTemplateWater(chunk, world, pendingWater, placedSources)
		// The official pass updates both sides of template boundaries, then
		// updates the shape of each placed block against its neighbors.
		for _, pos := range written {
			x, y, z := pos[0], pos[1], pos[2]
			for _, d := range [...][3]int{{0, 1, 0}, {0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}, {0, -1, 0}} {
				refreshTemplateShape(chunk, world, x+d[0], y+d[1], z+d[2])
			}
			refreshTemplateShape(chunk, world, x, y, z)
		}
		for _, block := range template.Blocks {
			if block.NBT == nil || block.State < 0 || block.State >= len(template.Palette) ||
				template.Palette[block.State].Name != "minecraft:structure_block" {
				continue
			}
			pos := transform(block.Pos)
			if isMansionPiece(*piece) {
				placeMansionMarker(chunk, block.NBT, originX+pos[0], originY+pos[1], originZ+pos[2], rotation, structureRandom)
			} else {
				placeEndCityMarker(chunk, block.NBT, originX+pos[0], originY+pos[1], originZ+pos[2], rotation, structureRandom)
			}
		}
	}
	// 模板自带的实体（村民/动物等）也转入生成阶段实体列表。服务器目前只
	// 接管其中的展示框/潜影贝；其他类型保留给后续实体系统扩展。
	for _, rawEntity := range template.Entities {
		pos, ok := templateEntityPos(rawEntity["pos"])
		if !ok {
			continue
		}
		transformed := transform([3]int{int(math.Floor(pos[0])), int(math.Floor(pos[1])), int(math.Floor(pos[2]))})
		if piece != nil && !chunk.InRange(originX+transformed[0], originY+transformed[1], originZ+transformed[2]) {
			continue
		}
		entityType, _ := nbtStringValue(rawEntity["id"])
		if entityType == "" {
			continue
		}
		entity := GeneratedEntity{
			Type: qualify(entityType),
			Pos:  [3]float64{float64(originX+transformed[0]) + pos[0] - math.Floor(pos[0]), float64(originY+transformed[1]) + pos[1] - math.Floor(pos[1]), float64(originZ+transformed[2]) + pos[2] - math.Floor(pos[2])},
			NBT:  templateEntityNBTString(rawEntity),
		}
		if item, ok := nbtCompoundValue(rawEntity["Item"]); ok {
			entity.Item, _ = nbtStringValue(item["id"])
			entity.Item = qualify(entity.Item)
		}
		chunk.AddEntity(entity)
	}
}

func templateEntityPos(value any) ([3]float64, bool) {
	list, ok := value.([]any)
	if !ok || len(list) < 3 {
		return [3]float64{}, false
	}
	var result [3]float64
	for i := 0; i < 3; i++ {
		switch number := list[i].(type) {
		case float64:
			result[i] = number
		case float32:
			result[i] = float64(number)
		case int32:
			result[i] = float64(number)
		case int64:
			result[i] = float64(number)
		default:
			return [3]float64{}, false
		}
		if math.IsNaN(result[i]) || math.IsInf(result[i], 0) {
			return [3]float64{}, false
		}
	}
	return result, true
}

func parseSimpleBlockState(value string) (SurfaceBlock, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return SurfaceBlock{}, fmt.Errorf("空方块状态")
	}
	var properties map[string]string
	if index := strings.IndexByte(value, '['); index >= 0 && strings.HasSuffix(value, "]") {
		propertiesText := value[index+1 : len(value)-1]
		value = value[:index]
		for propertiesText != "" {
			entry, rest, hasMore := strings.Cut(propertiesText, ",")
			propertiesText = rest
			if k, v, ok := strings.Cut(entry, "="); ok {
				if properties == nil {
					properties = make(map[string]string, 4)
				}
				properties[strings.TrimSpace(k)] = strings.TrimSpace(v)
			}
			if !hasMore {
				break
			}
		}
	}
	return SurfaceBlock{Name: qualify(value), Properties: properties}, nil
}

// placeStructureMarker 处理末地城等模板中的结构方块标记。原版模板用
// mode=DATA / metadata=Sentry|Chest|Elytra 表示要生成的实体或箱子。
func placeStructureMarker(chunk *GeneratedChunk, data nbtCompound, x, y, z int, rotation templateRotation, mirror bool, random *legacyRandom) {
	metadata, _ := nbtStringValue(data["metadata"])
	switch metadata {
	case "Chest":
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:chest", Properties: map[string]string{"facing": "north", "waterlogged": "false"}})
		chunk.SetBlockEntity(x, y, z, GeneratedBlockEntity{
			Type: "minecraft:chest", LootTable: "minecraft:chests/end_city_treasure", Data: nbtCompound{"id": "minecraft:chest"},
		})
	case "Sentry":
		chunk.AddEntity(GeneratedEntity{Type: "minecraft:shulker", Pos: [3]float64{float64(x) + 0.5, float64(y), float64(z) + 0.5}})
	case "Elytra":
		facing := rotateDirection("north", rotation, mirror)
		chunk.AddEntity(GeneratedEntity{
			Type: "minecraft:item_frame",
			Pos:  [3]float64{float64(x) + 0.5, float64(y), float64(z) + 0.5},
			Item: "minecraft:elytra", Facing: facing,
		})
	}
	_ = random
}

// r1404NeedsRotateSurfaceBlock reports whether any property in state.Properties
// would actually be transformed by rotation or mirror, allowing rotateSurfaceBlock
// to return state directly without cloning its property map.
func r1404NeedsRotateSurfaceBlock(state SurfaceBlock, rotation templateRotation, mirror bool) bool {
	props := state.Properties
	if _, ok := props["facing"]; ok {
		return true
	}
	if _, ok := props["north"]; ok {
		return true
	}
	if _, ok := props["east"]; ok {
		return true
	}
	if _, ok := props["south"]; ok {
		return true
	}
	if _, ok := props["west"]; ok {
		return true
	}
	if rotation == rotateClockwise90 || rotation == rotateCounterClockwise90 {
		if axis, ok := props["axis"]; ok && (axis == "x" || axis == "z") {
			return true
		}
	}
	if _, ok := props["orientation"]; ok {
		return true
	}
	if mirror {
		if hinge, ok := props["hinge"]; ok && (hinge == "left" || hinge == "right") {
			return true
		}
	}
	return false
}

// rotateSurfaceBlock 旋转/镜像方块状态的朝向属性。结构模板只有 palette
// 的方块名和属性；不旋转 stairs/fence/chest 等朝向会让建筑内部方向错乱。
func rotateSurfaceBlock(state SurfaceBlock, rotation templateRotation, mirror bool) SurfaceBlock {
	if len(state.Properties) == 0 || (rotation == rotateNone && !mirror) {
		return state
	}
	if !r1404NeedsRotateSurfaceBlock(state, rotation, mirror) {
		return state
	}
	properties := maps.Clone(state.Properties)
	origFacing := state.Properties["facing"]
	if facing, ok := properties["facing"]; ok {
		facing = rotateDirection(facing, rotation, mirror)
		properties["facing"] = facing
	}
	for _, name := range [...]string{"north", "east", "south", "west"} {
		if value, ok := state.Properties[name]; ok {
			properties[rotateDirection(name, rotation, mirror)] = value
		}
	}
	if axis, ok := properties["axis"]; ok && (rotation == rotateClockwise90 || rotation == rotateCounterClockwise90) {
		switch axis {
		case "x":
			properties["axis"] = "z"
		case "z":
			properties["axis"] = "x"
		}
	}
	if orientation, ok := properties["orientation"]; ok {
		if first, second, hasSep := strings.Cut(orientation, "_"); hasSep {
			properties["orientation"] = rotateDirection(first, rotation, mirror) + "_" + rotateDirection(second, rotation, mirror)
		} else {
			properties["orientation"] = rotateDirection(first, rotation, mirror)
		}
	}
	if hinge, ok := properties["hinge"]; ok && mirror {
		if hinge == "left" {
			properties["hinge"] = "right"
		} else if hinge == "right" {
			properties["hinge"] = "left"
		}
	}
	if strings.HasSuffix(state.Name, "_stairs") && mirror && (origFacing == "east" || origFacing == "west") {
		switch properties["shape"] {
		case "inner_left":
			properties["shape"] = "inner_right"
		case "inner_right":
			properties["shape"] = "inner_left"
		case "outer_left":
			properties["shape"] = "outer_right"
		case "outer_right":
			properties["shape"] = "outer_left"
		}
	}
	return SurfaceBlock{Name: state.Name, Properties: properties}
}

// isRandomizableContainerBlock 对应 1.21.11 中实现 RandomizableContainer 的
// 方块实体（Chest/Barrel/ShulkerBox/Hopper/Dispenser/Dropper/Crafter/
// DecoratedPot）。模板放置只在当前区块内的这类方块实体上消耗一次
// sharedRandom.nextLong()；告示牌、刷怪笼、熔炉等不在此列。
func isRandomizableContainerBlock(name string) bool {
	switch name {
	case "minecraft:chest", "minecraft:trapped_chest", "minecraft:barrel",
		"minecraft:dispenser", "minecraft:dropper", "minecraft:hopper",
		"minecraft:crafter", "minecraft:decorated_pot", "minecraft:shulker_box":
		return true
	}
	return strings.HasSuffix(name, "_shulker_box")
}

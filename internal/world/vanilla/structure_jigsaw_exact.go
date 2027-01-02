//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

type jigsawRect struct {
	minX, minY, minZ int
	maxX, maxY, maxZ int
}

func (r jigsawRect) height() int {
	return r.maxY - r.minY + 1
}

func (r jigsawRect) size() [3]int {
	return [3]int{r.maxX - r.minX + 1, r.maxY - r.minY + 1, r.maxZ - r.minZ + 1}
}

func (r jigsawRect) contains(pos [3]int) bool {
	return pos[0] >= r.minX && pos[0] <= r.maxX &&
		pos[1] >= r.minY && pos[1] <= r.maxY &&
		pos[2] >= r.minZ && pos[2] <= r.maxZ
}

func (r *jigsawRect) includeY(y int) {
	if y < r.minY {
		r.minY = y
	}
	if y > r.maxY {
		r.maxY = y
	}
}

func (r jigsawRect) union(other jigsawRect) jigsawRect {
	if other.minX < r.minX {
		r.minX = other.minX
	}
	if other.minY < r.minY {
		r.minY = other.minY
	}
	if other.minZ < r.minZ {
		r.minZ = other.minZ
	}
	if other.maxX > r.maxX {
		r.maxX = other.maxX
	}
	if other.maxY > r.maxY {
		r.maxY = other.maxY
	}
	if other.maxZ > r.maxZ {
		r.maxZ = other.maxZ
	}
	return r
}

// jigsawShapeBox 使用 1/4 方块作为整数单位，对应原版 VoxelShape
// 在 JigsawPlacement 中先扩张 0.25 再做精确覆盖判断。
type jigsawShapeBox struct {
	minX, minY, minZ int64
	maxX, maxY, maxZ int64
}

type jigsawFreeSpace struct {
	boxes []jigsawShapeBox
	// 复用 contains/remove 的临时切片：结构候选会反复做自由空间差集，
	// 每次 make 会制造大量短命分配。两个缓冲在每次调用后交换，避免
	// 目标切片与源切片别名。
	containsFragments []jigsawShapeBox
	containsNext      []jigsawShapeBox
	removeScratch     []jigsawShapeBox
}

func jigsawShapeFromRect(rect jigsawRect) jigsawShapeBox {
	return jigsawShapeBox{
		minX: int64(rect.minX) * 4,
		minY: int64(rect.minY) * 4,
		minZ: int64(rect.minZ) * 4,
		maxX: int64(rect.maxX+1) * 4,
		maxY: int64(rect.maxY+1) * 4,
		maxZ: int64(rect.maxZ+1) * 4,
	}
}

func jigsawFreeSpaceFromRect(rect jigsawRect) *jigsawFreeSpace {
	return &jigsawFreeSpace{boxes: []jigsawShapeBox{jigsawShapeFromRect(rect)}}
}

func jigsawShapeIntersects(left, right jigsawShapeBox) bool {
	return left.minX < right.maxX && left.maxX > right.minX &&
		left.minY < right.maxY && left.maxY > right.minY &&
		left.minZ < right.maxZ && left.maxZ > right.minZ
}

// appendSubtractJigsawShape 是 subtractJigsawShape 的复用目标切片版本；
// 结果按同样的顺序追加到 dst，调用方可使用池化/对象内缓冲。
func appendSubtractJigsawShape(dst []jigsawShapeBox, source, hole jigsawShapeBox) []jigsawShapeBox {
	if !jigsawShapeIntersects(source, hole) {
		return append(dst, source)
	}
	result := dst
	if source.minX < hole.minX {
		part := source
		part.maxX = hole.minX
		result = append(result, part)
	}
	if hole.maxX < source.maxX {
		part := source
		part.minX = hole.maxX
		result = append(result, part)
	}

	middle := source
	middle.minX = max(source.minX, hole.minX)
	middle.maxX = min(source.maxX, hole.maxX)
	if middle.minX >= middle.maxX {
		return result
	}
	if source.minY < hole.minY {
		part := middle
		part.minY = source.minY
		part.maxY = hole.minY
		result = append(result, part)
	}
	if hole.maxY < source.maxY {
		part := middle
		part.minY = hole.maxY
		part.maxY = source.maxY
		result = append(result, part)
	}

	middleY := middle
	middleY.minY = max(source.minY, hole.minY)
	middleY.maxY = min(source.maxY, hole.maxY)
	if middleY.minY >= middleY.maxY {
		return result
	}
	if source.minZ < hole.minZ {
		part := middleY
		part.minZ = source.minZ
		part.maxZ = hole.minZ
		result = append(result, part)
	}
	if hole.maxZ < source.maxZ {
		part := middleY
		part.minZ = hole.maxZ
		part.maxZ = source.maxZ
		result = append(result, part)
	}
	return result
}

func (s *jigsawFreeSpace) remove(hole jigsawShapeBox) {
	if s == nil {
		return
	}
	if cap(s.removeScratch) < len(s.boxes) {
		s.removeScratch = make([]jigsawShapeBox, 0, len(s.boxes)+4)
	}
	next := s.removeScratch[:0]
	for _, box := range s.boxes {
		next = appendSubtractJigsawShape(next, box, hole)
	}
	old := s.boxes
	s.boxes = next
	s.removeScratch = old[:0]
}

func (s *jigsawFreeSpace) contains(shape jigsawShapeBox) bool {
	if s == nil {
		return false
	}
	if shape.minX >= shape.maxX || shape.minY >= shape.maxY || shape.minZ >= shape.maxZ {
		return true
	}
	fragments := append(s.containsFragments[:0], shape)
	for _, freeBox := range s.boxes {
		if len(fragments) == 0 {
			s.containsFragments = fragments
			return true
		}
		if cap(s.containsNext) < len(fragments) {
			s.containsNext = make([]jigsawShapeBox, 0, len(fragments)+4)
		}
		next := s.containsNext[:0]
		for _, fragment := range fragments {
			if !jigsawShapeIntersects(fragment, freeBox) {
				next = append(next, fragment)
				continue
			}
			next = appendSubtractJigsawShape(next, fragment, freeBox)
		}
		fragments, s.containsNext = next, fragments
	}
	s.containsFragments = fragments
	return len(fragments) == 0
}

// transformJigsawPos 对应 StructureTemplate 绕原点旋转后的原始坐标。
// 它不同于普通模板放置使用的 0..size-1 归一化坐标。
func transformJigsawPos(pos [3]int, rotation templateRotation) [3]int {
	switch rotation {
	case rotateClockwise90:
		return [3]int{-pos[2], pos[1], pos[0]}
	case rotate180:
		return [3]int{-pos[0], pos[1], -pos[2]}
	case rotateCounterClockwise90:
		return [3]int{pos[2], pos[1], -pos[0]}
	default:
		return pos
	}
}

func jigsawRectFromTemplate(position [3]int, template *structureTemplate, rotation templateRotation) jigsawRect {
	if template == nil {
		return jigsawRect{
			minX: position[0], minY: position[1], minZ: position[2],
			maxX: position[0], maxY: position[1], maxZ: position[2],
		}
	}
	first := transformJigsawPos([3]int{0, 0, 0}, rotation)
	last := transformJigsawPos([3]int{template.Size[0] - 1, template.Size[1] - 1, template.Size[2] - 1}, rotation)
	minX, maxX := min(first[0], last[0]), max(first[0], last[0])
	minY, maxY := min(first[1], last[1]), max(first[1], last[1])
	minZ, maxZ := min(first[2], last[2]), max(first[2], last[2])
	return jigsawRect{
		minX: position[0] + minX, minY: position[1] + minY, minZ: position[2] + minZ,
		maxX: position[0] + maxX, maxY: position[1] + maxY, maxZ: position[2] + maxZ,
	}
}

func isSinglePoolElement(element templatePoolElementDef) bool {
	return element.Type == "minecraft:single_pool_element" || element.Type == "minecraft:legacy_single_pool_element"
}

func isFeaturePoolElement(element templatePoolElementDef) bool {
	return element.Type == "minecraft:feature_pool_element"
}

func isListPoolElement(element templatePoolElementDef) bool {
	return element.Type == "minecraft:list_pool_element"
}

func isEmptyPoolElement(element templatePoolElementDef) bool {
	return element.Type == "minecraft:empty_pool_element" || element.Type == ""
}

// poolElementPlacesAir 对应原版模板放置设置：SinglePoolElement 只安装
// BlockIgnoreProcessor(STRUCTURE_BLOCK)，模板中的 air 会实际写入以清空空间；
// LegacySinglePoolElement 使用 BlockIgnoreProcessor(AIR, STRUCTURE_BLOCK)，
// 忽略 air。列表池元素按第一个元素判断。
const maxJigsawElementDepth = 32

func poolElementPlacesAir(element templatePoolElementDef) bool {
	return poolElementPlacesAirDepth(element, 0)
}

func poolElementPlacesAirDepth(element templatePoolElementDef, depth int) bool {
	if depth >= maxJigsawElementDepth {
		return false
	}
	switch element.Type {
	case "minecraft:single_pool_element":
		return true
	case "minecraft:list_pool_element":
		for _, nested := range element.Elements {
			if poolElementPlacesAirDepth(nested.Element, depth+1) {
				return true
			}
		}
	}
	return false
}

func poolElementProjection(element templatePoolElementDef) string {
	if element.Projection == "" {
		return "terrain_matching"
	}
	return element.Projection
}

func isRigidPoolElement(piece structurePiece) bool {
	return piece.projection == "rigid"
}

func isRigidPoolElementDef(element templatePoolElementDef) bool {
	return poolElementProjection(element) == "rigid"
}

func (r *structureRuntime) jigsawElementTemplate(element templatePoolElementDef) (*structureTemplate, bool) {
	if r == nil || r.data == nil || !isSinglePoolElement(element) || element.Location == "" {
		return nil, false
	}
	template, err := r.data.ParsedTemplate(element.Location)
	if err != nil || template == nil {
		return nil, false
	}
	return template, true
}

func (r *structureRuntime) jigsawElementBox(element templatePoolElementDef, template *structureTemplate, position [3]int, rotation templateRotation) jigsawRect {
	return r.jigsawElementBoxDepth(element, template, position, rotation, 0)
}

func (r *structureRuntime) jigsawElementBoxDepth(element templatePoolElementDef, template *structureTemplate, position [3]int, rotation templateRotation, depth int) jigsawRect {
	if depth >= maxJigsawElementDepth {
		return jigsawRect{minX: position[0], minY: position[1], minZ: position[2], maxX: position[0], maxY: position[1], maxZ: position[2]}
	}
	switch {
	case isSinglePoolElement(element) && template != nil:
		return jigsawRectFromTemplate(position, template, rotation)
	case isFeaturePoolElement(element):
		return jigsawRect{minX: position[0], minY: position[1], minZ: position[2], maxX: position[0], maxY: position[1], maxZ: position[2]}
	case isListPoolElement(element):
		var result jigsawRect
		have := false
		for _, nested := range element.Elements {
			child := nested.Element
			child.Projection = poolElementProjection(element)
			childTemplate, _ := r.jigsawElementTemplate(child)
			if isEmptyPoolElement(child) {
				continue
			}
			childBox := r.jigsawElementBoxDepth(child, childTemplate, position, rotation, depth+1)
			if !have {
				result = childBox
				have = true
			} else {
				result = result.union(childBox)
			}
		}
		if have {
			return result
		}
	}
	return jigsawRect{minX: position[0], minY: position[1], minZ: position[2], maxX: position[0], maxY: position[1], maxZ: position[2]}
}

func (r *structureRuntime) jigsawElementJigsaws(element templatePoolElementDef, rotation templateRotation, random *legacyRandom) []jigsawBlock {
	return r.jigsawElementJigsawsDepth(element, rotation, random, 0)
}

func (r *structureRuntime) jigsawElementJigsawsDepth(element templatePoolElementDef, rotation templateRotation, random *legacyRandom, depth int) []jigsawBlock {
	if depth >= maxJigsawElementDepth {
		return nil
	}
	switch {
	case isSinglePoolElement(element):
		template, ok := r.jigsawElementTemplate(element)
		if !ok {
			return nil
		}
		return shuffledJigsaws(template, random)
	case isFeaturePoolElement(element):
		return []jigsawBlock{{
			Pos:       [3]int{},
			Name:      "minecraft:bottom",
			Target:    "minecraft:empty",
			Pool:      "minecraft:empty",
			Joint:     "rollable",
			Direction: "down",
		}}
	case isListPoolElement(element) && len(element.Elements) > 0:
		child := element.Elements[0].Element
		child.Projection = poolElementProjection(element)
		return r.jigsawElementJigsawsDepth(child, rotation, random, depth+1)
	default:
		return nil
	}
}

func (r *structureRuntime) jigsawElementGeometry(element templatePoolElementDef, rotation templateRotation, random *legacyRandom) ([]jigsawBlock, jigsawRect, bool) {
	if isEmptyPoolElement(element) {
		return nil, jigsawRect{}, false
	}
	jigsaws := r.jigsawElementJigsaws(element, rotation, random)
	if len(jigsaws) == 0 {
		return nil, jigsawRect{}, false
	}
	template, _ := r.jigsawElementTemplate(element)
	return jigsaws, r.jigsawElementBox(element, template, [3]int{}, rotation), true
}

func makeJigsawPiece(runtime *structureRuntime, element templatePoolElementDef, template *structureTemplate, positionX, positionY, positionZ int, rotation templateRotation) structurePiece {
	position := [3]int{positionX, positionY, positionZ}
	box := runtime.jigsawElementBox(element, template, position, rotation)
	return makeJigsawPieceAtBox(element, template, position, rotation, box)
}

func makeJigsawPieceAtBox(element templatePoolElementDef, template *structureTemplate, position [3]int, rotation templateRotation, box jigsawRect) structurePiece {
	name := element.Location
	if name == "" {
		name = element.Feature
	}
	return structurePiece{
		name:             name,
		template:         template,
		templateName:     element.Location,
		processors:       element.Processors,
		element:          element,
		projection:       poolElementProjection(element),
		placeAir:         poolElementPlacesAir(element),
		feature:          element.Feature,
		position:         position,
		origin:           [3]int{box.minX, box.minY, box.minZ},
		rotation:         rotation,
		size:             box.size(),
		groundLevelDelta: 1,
	}
}

func jigsawPieceBox(piece structurePiece) jigsawRect {
	return jigsawRect{
		minX: piece.origin[0], minY: piece.origin[1], minZ: piece.origin[2],
		maxX: piece.origin[0] + piece.size[0] - 1,
		maxY: piece.origin[1] + piece.size[1] - 1,
		maxZ: piece.origin[2] + piece.size[2] - 1,
	}
}

const maxShuffledPoolElements = 4096

func (r *structureRuntime) shuffledPoolElements(name string, random *legacyRandom) []templatePoolElementDef {
	if r == nil {
		return nil
	}
	pool, err := r.pool(name)
	if err != nil || pool == nil || len(pool.Elements) == 0 {
		return nil
	}
	totalWeight := 0
	for _, entry := range pool.Elements {
		if entry.Weight > 0 {
			totalWeight += entry.Weight
		}
	}
	if totalWeight == 0 {
		return nil
	}
	result := make([]templatePoolElementDef, 0, totalWeight)
	for _, entry := range pool.Elements {
		if entry.Weight <= 0 {
			continue
		}
		for count := 0; count < entry.Weight && len(result) < maxShuffledPoolElements; count++ {
			result = append(result, entry.Element)
		}
		if len(result) >= maxShuffledPoolElements {
			break
		}
	}
	shuffleList(result, random)
	return result
}

func (r *structureRuntime) shuffledPieceConnectors(piece structurePiece, random *legacyRandom) []pieceConnector {
	if isEmptyPoolElement(piece.element) {
		return nil
	}
	jigsaws := r.jigsawElementJigsaws(piece.element, piece.rotation, random)
	result := make([]pieceConnector, 0, len(jigsaws))
	for _, jigsaw := range jigsaws {
		local := transformJigsawPos(jigsaw.Pos, piece.rotation)
		name := jigsaw.Name
		target := jigsaw.Target
		pool := jigsaw.Pool
		joint := jigsaw.Joint
		if name == "" {
			name = "minecraft:empty"
		}
		if target == "" {
			target = "minecraft:empty"
		}
		if pool == "" {
			pool = "minecraft:empty"
		}
		if joint == "" {
			joint = "aligned"
		}
		result = append(result, pieceConnector{
			pos:               [3]int{piece.position[0] + local[0], piece.position[1] + local[1], piece.position[2] + local[2]},
			direction:         rotateDirection(jigsaw.Direction, piece.rotation, false),
			topDirection:      rotateDirection(jigsaw.TopDirection, piece.rotation, false),
			name:              name,
			target:            target,
			pool:              pool,
			joint:             joint,
			selectionPriority: jigsaw.SelectionPriority,
			placementPriority: jigsaw.PlacementPriority,
		})
	}
	return result
}

func jigsawConnectorsAttach(source pieceConnector, target jigsawBlock, rotation templateRotation) bool {
	targetDirection := rotateDirection(target.Direction, rotation, false)
	if oppositeDirection(source.direction) != targetDirection {
		return false
	}
	if source.joint != "rollable" {
		targetTop := rotateDirection(target.TopDirection, rotation, false)
		if targetTop == "" {
			targetTop = "up"
		}
		sourceTop := source.topDirection
		if sourceTop == "" {
			sourceTop = "up"
		}
		if sourceTop != targetTop {
			return false
		}
	}
	targetName := target.Name
	if targetName == "" {
		targetName = "minecraft:empty"
	}
	sourceTarget := source.target
	if sourceTarget == "" {
		sourceTarget = "minecraft:empty"
	}
	return sourceTarget == targetName
}

func (r *structureRuntime) requiredJigsawClearance(jigsaws []jigsawBlock, rotation templateRotation, box jigsawRect) int {
	required := 0
	for _, jigsaw := range jigsaws {
		local := transformJigsawPos(jigsaw.Pos, rotation)
		direction := directionVector(rotateDirection(jigsaw.Direction, rotation, false))
		front := [3]int{local[0] + direction[0], local[1] + direction[1], local[2] + direction[2]}
		if !box.contains(front) {
			continue
		}
		required = max(required, r.maxPoolHeight(jigsaw.Pool))
	}
	return required
}

func (r *structureRuntime) maxPoolHeight(name string) int {
	if r == nil || name == "" || name == "minecraft:empty" {
		return 0
	}
	pool, err := r.pool(name)
	if err != nil || pool == nil {
		return 0
	}
	height := 0
	for _, entry := range pool.Elements {
		height = max(height, r.maxElementHeight(entry.Element))
	}
	if pool.Fallback != "" && pool.Fallback != "minecraft:empty" {
		fallback, err := r.pool(pool.Fallback)
		if err == nil && fallback != nil {
			for _, entry := range fallback.Elements {
				height = max(height, r.maxElementHeight(entry.Element))
			}
		}
	}
	return height
}

func (r *structureRuntime) maxElementHeight(element templatePoolElementDef) int {
	return r.maxElementHeightDepth(element, 0)
}

func (r *structureRuntime) maxElementHeightDepth(element templatePoolElementDef, depth int) int {
	if depth >= maxJigsawElementDepth {
		return 0
	}
	switch {
	case isEmptyPoolElement(element):
		return 0
	case isFeaturePoolElement(element):
		return 1
	case isSinglePoolElement(element):
		template, ok := r.jigsawElementTemplate(element)
		if !ok {
			return 0
		}
		return template.Size[1]
	case isListPoolElement(element):
		height := 0
		for _, nested := range element.Elements {
			height = max(height, r.maxElementHeightDepth(nested.Element, depth+1))
		}
		return height
	default:
		return 0
	}
}

const maxMaterializedListChildren = 4096

// materializeListChildren 按官方 ListPoolElement.place 的顺序展开子元素：
// 每个子元素继承列表的 projection（ListPoolElement.setProjection 会覆盖
// 子元素自身的 projection），子模板独立应用各自的 processor_list 与
// placeAir 语义。嵌套 list_pool_element 递归展开。
func (r *structureRuntime) materializeListChildren(element templatePoolElementDef, parent structurePiece, random *legacyRandom) []structurePiece {
	if r == nil {
		return nil
	}
	projection := poolElementProjection(element)
	var result []structurePiece
	var appendElement func(templatePoolElementDef, int)
	appendElement = func(child templatePoolElementDef, depth int) {
		if depth >= maxJigsawElementDepth || len(result) >= maxMaterializedListChildren {
			return
		}
		child.Projection = projection
		switch {
		case isEmptyPoolElement(child):
			return
		case isListPoolElement(child):
			for _, nested := range child.Elements {
				if len(result) >= maxMaterializedListChildren {
					return
				}
				next := nested.Element
				next.Projection = projection
				appendElement(next, depth+1)
			}
		case isFeaturePoolElement(child):
			result = append(result, structurePiece{
				name:             child.Feature,
				feature:          child.Feature,
				element:          child,
				projection:       projection,
				position:         parent.position,
				origin:           parent.position,
				rotation:         parent.rotation,
				mirror:           parent.mirror,
				size:             [3]int{1, 1, 1},
				groundLevelDelta: parent.groundLevelDelta,
			})
		case isSinglePoolElement(child):
			template, ok := r.jigsawElementTemplate(child)
			if !ok {
				return
			}
			if child.Processors != "" {
				template = r.applyProcessorList(template, child.Processors, random)
			}
			box := jigsawRectFromTemplate(parent.position, template, parent.rotation)
			result = append(result, structurePiece{
				name:              child.Location,
				template:          template,
				templateName:      child.Location,
				processors:        child.Processors,
				element:           child,
				projection:        projection,
				placeAir:          poolElementPlacesAir(child),
				position:          parent.position,
				origin:            [3]int{box.minX, box.minY, box.minZ},
				rotation:          parent.rotation,
				mirror:            parent.mirror,
				size:              box.size(),
				terrainAdaptation: parent.terrainAdaptation,
				groundLevelDelta:  parent.groundLevelDelta,
			})
		}
	}
	for _, entry := range element.Elements {
		appendElement(entry.Element, 0)
	}
	return result
}

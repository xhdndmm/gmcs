//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// paintingEntity 是服务器端的画实体。画是固定装饰实体，不参与 AI。
//
// X/Y/Z 保存画锚点方块的中心（原版 HangingEntity 的 block_pos 方块中心），
// 不是实体碰撞盒中心；多格画的实际中心与碰撞盒由 paintingCenter /
// paintingBounds 按朝向与变体尺寸计算。这样 entities.json 的 X/Y/Z 仍可
// 直接还原锚点，不受画尺寸影响。
type paintingEntity struct {
	ID        int32
	UUID      [16]byte
	Dim       world.Dimension
	X, Y, Z   float64
	Direction byte
	Variant   int32
}

// paintingFootprint 是画在墙面上占据的方块格（含端点），深度只有锚点一层。
type paintingFootprint struct {
	x1, y1, z1 int
	x2, y2, z2 int
}

const (
	maxPaintingsGlobal        = 4096
	maxPaintingsPerChunk      = 64
	maxPendingPaintingRefresh = 256
)

type paintingChunkKey struct {
	dim world.Dimension
	cx  int
	cz  int
}

func paintingChunkKeyOf(p *paintingEntity) paintingChunkKey {
	ax, _, az := paintingAnchor(p)
	return paintingChunkKey{dim: p.Dim, cx: ax >> 4, cz: az >> 4}
}

func paintingFootprintsOverlap(a, b paintingFootprint) bool {
	return a.x1 <= b.x2 && a.x2 >= b.x1 &&
		a.y1 <= b.y2 && a.y2 >= b.y1 &&
		a.z1 <= b.z2 && a.z2 >= b.z1
}

func (s *Server) addPaintingChunkIndexLocked(p *paintingEntity) {
	if p == nil {
		return
	}
	if s.paintingByChunk == nil {
		s.paintingByChunk = make(map[paintingChunkKey]map[int32]struct{})
	}
	ck := paintingChunkKeyOf(p)
	bucket := s.paintingByChunk[ck]
	if bucket == nil {
		bucket = make(map[int32]struct{})
		s.paintingByChunk[ck] = bucket
	}
	bucket[p.ID] = struct{}{}
}

func (s *Server) removePaintingChunkIndexLocked(p *paintingEntity) {
	if p == nil || len(s.paintingByChunk) == 0 {
		return
	}
	ck := paintingChunkKeyOf(p)
	bucket := s.paintingByChunk[ck]
	if bucket == nil {
		return
	}
	delete(bucket, p.ID)
	if len(bucket) == 0 {
		delete(s.paintingByChunk, ck)
	}
}

func (s *Server) paintingCanInsertLocked(p *paintingEntity) bool {
	if p == nil {
		return false
	}
	if len(s.paintings) >= maxPaintingsGlobal {
		return false
	}
	ck := paintingChunkKeyOf(p)
	if len(s.paintingByChunk[ck]) >= maxPaintingsPerChunk {
		return false
	}
	fp, ok := paintingFootprintFor(p)
	if !ok {
		return false
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for id := range s.paintingByChunk[paintingChunkKey{dim: ck.dim, cx: ck.cx + dx, cz: ck.cz + dz}] {
				existing := s.paintings[id]
				if existing == nil || existing.Dim != p.Dim || existing.Direction != p.Direction {
					continue
				}
				efp, ok := paintingFootprintFor(existing)
				if ok && paintingFootprintsOverlap(fp, efp) {
					return false
				}
			}
		}
	}
	return true
}

func (s *Server) paintingFootprintProtected(player *session, dim world.Dimension, fp paintingFootprint) bool {
	for x := fp.x1; x <= fp.x2; x++ {
		for z := fp.z1; z <= fp.z2; z++ {
			if s.spawnProtected(player, x, z) {
				return true
			}
		}
	}
	return false
}

// paintingAnchor 返回画锚点方块坐标。
func paintingAnchor(p *paintingEntity) (x, y, z int) {
	return int(math.Floor(p.X)), int(math.Floor(p.Y)), int(math.Floor(p.Z))
}

var paintingVariantDimsTable = sync.OnceValue(func() [][2]int {
	names := registry.SyncEntryNames("minecraft:painting_variant")
	table := make([][2]int, len(names))
	for i, name := range names {
		size, found := paintingVariantSizes[strings.TrimPrefix(name, "minecraft:")]
		if found && size[0] > 0 && size[1] > 0 {
			table[i] = size
		}
	}
	return table
})

var placeablePaintingVariants = sync.OnceValue(func() []int32 {
	variants := registry.SyncTagEntries("minecraft:painting_variant", "minecraft:placeable")
	if len(variants) == 0 {
		names := registry.SyncEntryNames("minecraft:painting_variant")
		variants = make([]int32, len(names))
		for i := range names {
			variants[i] = int32(i)
		}
	}
	return variants
})

// paintingVariantDimensions 返回官方 painting_variant 的宽高（格）。
func paintingVariantDimensions(variant int32) (width, height int, ok bool) {
	table := paintingVariantDimsTable()
	if variant < 0 || int(variant) >= len(table) {
		return 0, 0, false
	}
	size := table[variant]
	if size[0] <= 0 || size[1] <= 0 {
		return 0, 0, false
	}
	return size[0], size[1], true
}

// paintingFootprintAt 计算画占据的方块格。原版以锚点方块中心为基准，
// 偶数尺寸向宽/高的负方向多占一格（offsetForPaintingSize 返回 0.5），
// 奇数尺寸则以锚点方块为中心。
func paintingFootprintAt(x, y, z int, direction byte, width, height int) (paintingFootprint, bool) {
	if width <= 0 || height <= 0 {
		return paintingFootprint{}, false
	}
	// 宽度轴是朝向的逆时针方向：NORTH→WEST、SOUTH→EAST、WEST→SOUTH、EAST→NORTH。
	var dx, dz int
	switch direction {
	case 2: // north
		dx = -1
	case 3: // south
		dx = 1
	case 4: // west
		dz = 1
	case 5: // east
		dz = -1
	default:
		return paintingFootprint{}, false
	}
	widthStart := -((width - 1) / 2)
	widthEnd := widthStart + width - 1
	heightStart := -((height - 1) / 2)
	heightEnd := heightStart + height - 1
	startX, endX := x+dx*widthStart, x+dx*widthEnd
	startZ, endZ := z+dz*widthStart, z+dz*widthEnd
	if startX > endX {
		startX, endX = endX, startX
	}
	if startZ > endZ {
		startZ, endZ = endZ, startZ
	}
	return paintingFootprint{
		x1: startX, y1: y + heightStart, z1: startZ,
		x2: endX, y2: y + heightEnd, z2: endZ,
	}, true
}

// paintingFootprintFor 返回画实体占据的方块格。
func paintingFootprintFor(p *paintingEntity) (paintingFootprint, bool) {
	width, height, ok := paintingVariantDimensions(p.Variant)
	if !ok {
		return paintingFootprint{}, false
	}
	x, y, z := paintingAnchor(p)
	return paintingFootprintAt(x, y, z, p.Direction, width, height)
}

// paintingCenter 返回原版 AABB 中心，用于攻击判定、跟踪与音效位置。
// 中心以锚点方块中心为基准计算，避免持久化浮点值的微小误差累积。
func paintingCenter(p *paintingEntity) (x, y, z float64) {
	ax, ay, az := paintingAnchor(p)
	x, y, z = float64(ax)+0.5, float64(ay)+0.5, float64(az)+0.5
	width, height, ok := paintingVariantDimensions(p.Variant)
	if !ok {
		return x, y, z
	}
	offset := func(size int) float64 {
		if size%2 == 0 {
			return 0.5
		}
		return 0
	}
	// 宽度沿朝向的逆时针方向偏移，高度沿 +Y 偏移。
	var widthX, widthZ float64
	switch p.Direction {
	case 2: // north → west
		widthX = -1
	case 3: // south → east
		widthX = 1
	case 4: // west → south
		widthZ = 1
	case 5: // east → north
		widthZ = -1
	default:
		return x, y, z
	}
	widthOffset := offset(width)
	x += widthX * widthOffset
	z += widthZ * widthOffset
	y += offset(height)
	// 原版把 AABB 从锚点方块中心向墙内收 0.46875。
	normal := blockFaceOffsets[p.Direction]
	x -= float64(normal[0]) * 0.46875
	z -= float64(normal[2]) * 0.46875
	return x, y, z
}

// paintingBounds 返回原版画碰撞盒：墙面方向厚度 1/16，宽高随变体尺寸。
func paintingBounds(p *paintingEntity) (world.Box, bool) {
	width, height, ok := paintingVariantDimensions(p.Variant)
	if !ok {
		return world.Box{}, false
	}
	cx, cy, cz := paintingCenter(p)
	sizeX, sizeZ := float64(width), 1.0/16
	if p.Direction == 4 || p.Direction == 5 {
		sizeX, sizeZ = 1.0/16, float64(width)
	}
	return world.Box{
		MinX: cx - sizeX/2, MinY: cy - float64(height)/2, MinZ: cz - sizeZ/2,
		MaxX: cx + sizeX/2, MaxY: cy + float64(height)/2, MaxZ: cz + sizeZ/2,
	}, true
}

// paintingSupportState 对应原版 HangingEntity.survives 的
// BlockState.isSolid() || DiodeBlock.isDiode(state)。
func paintingSupportState(state uint16) bool {
	boxes := registry.BlockStateShape(state)
	if len(boxes) == 0 {
		return false
	}
	minX, minY, minZ := 255, 255, 255
	maxX, maxY, maxZ := 0, 0, 0
	for _, box := range boxes {
		if int(box.X1) < minX {
			minX = int(box.X1)
		}
		if int(box.Y1) < minY {
			minY = int(box.Y1)
		}
		if int(box.Z1) < minZ {
			minZ = int(box.Z1)
		}
		if int(box.X2) > maxX {
			maxX = int(box.X2)
		}
		if int(box.Y2) > maxY {
			maxY = int(box.Y2)
		}
		if int(box.Z2) > maxZ {
			maxZ = int(box.Z2)
		}
	}
	// 复刻 BlockStateBase.isSolid 对碰撞形状的判定（1/16 单位）：
	// 平均边长 >= 0.7291666667 或高度 >= 1。
	sum := (maxX - minX) + (maxY - minY) + (maxZ - minZ)
	if sum >= 35 || maxY-minY >= 16 {
		return true
	}
	name, ok := registry.BlockNameByState(state)
	return ok && (name == "minecraft:repeater" || name == "minecraft:comparator") // DiodeBlock.isDiode
}

// paintingFootprintValid 检查画占据的空气格与后方的支撑墙。strict 为 true
// 时未加载区块视为不满足（放置路径）；false 时跳过未加载格（实体维护路径
// 不应仅因区块不在内存就误删画）。
func paintingFootprintValid(w *world.World, footprint paintingFootprint, direction byte, strict bool) bool {
	if w == nil || direction < 2 || direction > 5 || int(direction) >= len(blockFaceOffsets) {
		return false
	}
	normal := blockFaceOffsets[direction]
	for x := footprint.x1; x <= footprint.x2; x++ {
		sx := x - normal[0]
		for z := footprint.z1; z <= footprint.z2; z++ {
			if !w.ChunkLoaded(x, z) {
				if strict {
					return false
				}
				continue
			}
			sz := z - normal[2]
			supportLoaded := w.ChunkLoaded(sx, sz)
			if !supportLoaded && strict {
				return false
			}
			for y := footprint.y1; y <= footprint.y2; y++ {
				if len(registry.BlockStateShape(w.BlockAtNoLoad(x, y, z))) != 0 {
					return false
				}
				if !supportLoaded {
					continue
				}
				if !paintingSupportState(w.BlockAtNoLoad(sx, y, sz)) {
					return false
				}
			}
		}
	}
	return true
}

// paintingSpaceValid 检查画实体占据的空气格与后方支撑墙。
func paintingSpaceValid(w *world.World, p *paintingEntity, strict bool) bool {
	footprint, ok := paintingFootprintFor(p)
	if !ok {
		return false
	}
	return paintingFootprintValid(w, footprint, p.Direction, strict)
}

// paintingWallSpace 返回锚点周围沿宽度/高度两个轴分别能容纳的最大格数。
// 与原版一致，偶数尺寸会向负方向多占一格；两个轴独立探测，与变体选择时
// 的完整矩形检查配合使用。
func paintingWallSpace(w *world.World, x, y, z int, direction byte) (width, height int) {
	if direction < 2 || direction > 5 {
		return 0, 0
	}
	for size := 1; size <= 16; size++ {
		footprint, ok := paintingFootprintAt(x, y, z, direction, size, 1)
		if !ok || !paintingFootprintValid(w, footprint, direction, true) {
			break
		}
		width = size
	}
	for size := 1; size <= 16; size++ {
		footprint, ok := paintingFootprintAt(x, y, z, direction, 1, size)
		if !ok || !paintingFootprintValid(w, footprint, direction, true) {
			break
		}
		height = size
	}
	return width, height
}

// encodePaintingAddEntity 编码画的 Add Entity。原版 Painting.getAddEntityPacket
// 使用 HangingEntity 的 block_pos（方块整数坐标）而不是 AABB 中心，并把
// Direction 的 3D data 放进对象数据字段；客户端 recreateFromPacket 会先按
// 该字段设置朝向再重建碰撞盒。通用 EncodeAddEntity 的对象数据固定为 0，
// 会把画当成 DOWN 朝向，因此这里单独编码。
func encodePaintingAddEntity(id int32, uuid [16]byte, typeID int32, x, y, z float64, direction byte) []byte {
	packet := protocol.AppendVarInt(make([]byte, 0, 80), int32(protocol.PlayPacketIDAddEntity))
	packet = protocol.AppendVarInt(packet, id)
	packet = append(packet, uuid[:]...)
	packet = protocol.AppendVarInt(packet, typeID)
	packet = protocol.AppendFloat64(packet, x)
	packet = protocol.AppendFloat64(packet, y)
	packet = protocol.AppendFloat64(packet, z)
	packet = append(packet, 0x00)    // LpVec3 全零速度
	packet = append(packet, 0, 0, 0) // pitch、yaw、head yaw
	return protocol.AppendVarInt(packet, int32(direction))
}

func (s *Server) paintingPackets(p *paintingEntity) [][]byte {
	if p == nil || s.paintingTypeID == 0 {
		return nil
	}
	x, y, z := paintingAnchor(p)
	return [][]byte{
		encodePaintingAddEntity(p.ID, p.UUID, s.paintingTypeID,
			float64(x), float64(y), float64(z), p.Direction),
		protocol.EncodeEntityMetadataDirection(p.ID, protocol.EntityMetadataHangingDirectionIndex, int32(p.Direction)),
		protocol.EncodeEntityMetadataPaintingVariant(p.ID, protocol.EntityMetadataPaintingVariantIndex, p.Variant),
	}
}

// paintingVariantSizes 是 1.21.11 官方 painting_variant 的宽高。
var paintingVariantSizes = map[string][2]int{
	"alban": {1, 1}, "aztec": {1, 1}, "aztec2": {1, 1},
	"backyard": {3, 4}, "baroque": {2, 2}, "bomb": {1, 1},
	"bouquet": {3, 3}, "burning_skull": {4, 4}, "bust": {2, 2},
	"cavebird": {3, 3}, "changing": {4, 2}, "cotan": {3, 3},
	"courbet": {2, 1}, "creebet": {2, 1}, "dennis": {3, 3},
	"donkey_kong": {4, 3}, "earth": {2, 2}, "endboss": {3, 3},
	"fern": {3, 3}, "fighters": {4, 2}, "finding": {4, 2},
	"fire": {2, 2}, "graham": {1, 2}, "humble": {2, 2},
	"kebab": {1, 1}, "lowmist": {4, 2}, "match": {2, 2},
	"meditative": {1, 1}, "orb": {4, 4}, "owlemons": {3, 3},
	"passage": {4, 2}, "pigscene": {4, 4}, "plant": {1, 1},
	"pointer": {4, 4}, "pond": {3, 4}, "pool": {2, 1},
	"prairie_ride": {1, 2}, "sea": {2, 1}, "skeleton": {4, 3},
	"skull_and_roses": {2, 2}, "stage": {2, 2}, "sunflowers": {3, 3},
	"sunset": {2, 1}, "tides": {3, 3}, "unpacked": {4, 4},
	"void": {2, 2}, "wanderer": {1, 2}, "wasteland": {1, 1},
	"water": {2, 2}, "wind": {2, 2}, "wither": {2, 2},
}

// choosePaintingVariant 复刻原版 Painting.create：只考虑 placeable 标签中的
// 变体，按完整占位过滤后保留最大面积，面积相同随机。
func (s *Server) choosePaintingVariant(w *world.World, x, y, z int, direction byte) (int32, bool) {
	if direction < 2 || direction > 5 {
		return 0, false
	}
	variants := placeablePaintingVariants()
	dims := paintingVariantDimsTable()
	bestArea := 0
	var candBuf [16]int32
	candidates := candBuf[:0]
	for _, variant := range variants {
		if variant < 0 || int(variant) >= len(dims) {
			continue
		}
		size := dims[variant]
		width, height := size[0], size[1]
		if width <= 0 || height <= 0 {
			continue
		}
		area := width * height
		if area < bestArea {
			continue
		}
		fp, ok := paintingFootprintAt(x, y, z, direction, width, height)
		if !ok || !paintingFootprintValid(w, fp, direction, true) {
			continue
		}
		if area > bestArea {
			bestArea = area
			candidates = candidates[:0]
		}
		candidates = append(candidates, variant)
	}
	if len(candidates) == 0 {
		return 0, false
	}
	return candidates[int(s.nextRandom()%uint64(len(candidates)))], true
}

// tryPlacePainting 处理画物品右键：在点击面的相邻方块放置画。
func (s *Server) tryPlacePainting(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, clicked uint16) bool {
	if s.paintingTypeID == 0 || player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeAdventure) ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		use.Direction < 2 || use.Direction > 5 {
		return false
	}
	if len(registry.BlockStateShape(clicked)) == 0 {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if s.spawnProtected(player, use.X, use.Z) || s.spawnProtected(player, x, z) {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	variant, ok := s.choosePaintingVariant(w, x, y, z, byte(use.Direction))
	if !ok {
		return false
	}
	p := &paintingEntity{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y) + 0.5, Z: float64(z) + 0.5,
		Direction: byte(use.Direction), Variant: variant,
	}
	if fp, ok := paintingFootprintFor(p); !ok || s.paintingFootprintProtected(player, dim, fp) {
		return false
	}
	packets := s.paintingPackets(p)
	soundX, soundY, soundZ := paintingCenter(p)
	s.entityMu.Lock()
	if !s.paintingCanInsertLocked(p) {
		s.entityMu.Unlock()
		return false
	}
	if s.paintings == nil {
		s.paintings = make(map[int32]*paintingEntity)
	}
	s.paintings[p.ID] = p
	s.addPaintingChunkIndexLocked(p)
	targets := s.markTrackedNearbyLocked(dim, soundX, soundZ, player, p.ID)
	s.entityMu.Unlock()
	for _, packet := range packets {
		player.tryWrite(packet)
		for _, target := range targets {
			target.tryWrite(packet)
		}
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeItemAt(player, player.selectedHotbarSlot())
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.place"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			soundX, soundY, soundZ, 1, 1, 0), soundX, soundZ, s.playerSnapshot())
	}
	return true
}

// paintingWithinAttackReach 按碰撞盒最近点判定攻击距离；多格画的中心可能
// 离玩家较远，不能用单点距离误判。
func paintingWithinAttackReach(player *session, p *paintingEntity, px, py, pz float64) bool {
	box, ok := paintingBounds(p)
	if !ok {
		return false
	}
	dx := math.Max(box.MinX-px, math.Max(0, px-box.MaxX))
	dy := math.Max(box.MinY-py, math.Max(0, py-box.MaxY))
	dz := math.Max(box.MinZ-pz, math.Max(0, pz-box.MaxZ))
	limit := playerEntityInteractionRange(player)
	return dx*dx+dy*dy+dz*dz <= limit*limit
}

// finishPaintingRemoval 广播删除、播放破碎音效并按原版规则掉落画物品。
// 创造模式玩家破坏时不掉落物品，但音效仍播放；doEntityDrops=false 时
// 音效与掉落都不产生。
func (s *Server) finishPaintingRemoval(p *paintingEntity, player *session) {
	if p == nil {
		return
	}
	s.entityMu.Lock()
	s.detachAttachedPassengersLocked(p.ID)
	s.entityMu.Unlock()
	x, y, z := paintingCenter(p)
	dim := p.Dim
	var destroyIDs [1]int32
	destroyIDs[0] = p.ID
	s.broadcastToNearby(dim, protocol.EncodeEntityDestroy(destroyIDs[:]), x, z, s.playerSnapshot())
	if !s.rules.doEntityDrops.Load() {
		return
	}
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.painting.break"); ok {
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(sound, protocol.SoundCategoryNeutral,
			x, y, z, 1, 1, 0), x, z, s.playerSnapshot())
	}
	if player != nil && player.gameModeID() == uint8(config.GameModeCreative) {
		return
	}
	if stack, err := item.FromName("minecraft:painting", 1); err == nil {
		s.spawnItem(dim, stack, x, y, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
}

// refreshPaintingsAt 在方块变化后复核受影响画是否仍有完整空间与支撑。
// 仅检查占位或支撑墙命中的画，避免每次方块更新扫描全部实体。
func (s *Server) queuePendingPaintingRefresh(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.pendingPaintingMu.Lock()
	if len(s.pendingPaintingRefreshes) < maxPendingPaintingRefresh {
		dup := false
		for _, existing := range s.pendingPaintingRefreshes {
			if existing == key {
				dup = true
				break
			}
		}
		if !dup {
			s.pendingPaintingRefreshes = append(s.pendingPaintingRefreshes, key)
		}
	}
	s.pendingPaintingMu.Unlock()
}

func (s *Server) flushPendingPaintingRefreshes() {
	s.pendingPaintingMu.Lock()
	if len(s.pendingPaintingRefreshes) == 0 {
		s.pendingPaintingMu.Unlock()
		return
	}
	pending := s.pendingPaintingRefreshes
	s.pendingPaintingRefreshes = nil
	s.pendingPaintingMu.Unlock()
	for _, key := range pending {
		s.refreshPaintingsAt(key.dim, key.x, key.y, key.z)
	}
}

func (s *Server) refreshPaintingsAt(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	var removedBuf [4]*paintingEntity
	removed := removedBuf[:0]
	// broadcastBlockUpdate 可能由持有 entityMu 的路径调用（例如合唱花
	// setChorusBlock）；这里不能阻塞等待同一把锁。拿不到锁时写入延迟队列，
	// 在本 tick 解锁后统一复核。
	if !s.entityMu.TryLock() {
		s.queuePendingPaintingRefresh(dim, x, y, z)
		return
	}
	checkPainting := func(id int32, p *paintingEntity) {
		if p == nil || p.Dim != dim {
			return
		}
		footprint, ok := paintingFootprintFor(p)
		if !ok {
			delete(s.paintings, id)
			s.removePaintingChunkIndexLocked(p)
			removed = append(removed, p)
			return
		}
		normal := blockFaceOffsets[p.Direction]
		inSpace := x >= footprint.x1 && x <= footprint.x2 &&
			y >= footprint.y1 && y <= footprint.y2 &&
			z >= footprint.z1 && z <= footprint.z2
		supportX, supportZ := x+normal[0], z+normal[2]
		inSupport := supportX >= footprint.x1 && supportX <= footprint.x2 &&
			y >= footprint.y1 && y <= footprint.y2 &&
			supportZ >= footprint.z1 && supportZ <= footprint.z2
		if !inSpace && !inSupport {
			return
		}
		if paintingSpaceValid(w, p, false) {
			return
		}
		delete(s.paintings, id)
		s.removePaintingChunkIndexLocked(p)
		removed = append(removed, p)
	}
	if len(s.paintingByChunk) > 0 {
		cx, cz := x>>4, z>>4
		checked := [5]paintingChunkKey{
			{dim: dim, cx: cx, cz: cz},
			{dim: dim, cx: cx - 1, cz: cz},
			{dim: dim, cx: cx + 1, cz: cz},
			{dim: dim, cx: cx, cz: cz - 1},
			{dim: dim, cx: cx, cz: cz + 1},
		}
		var candBuf [32]int32
		candidateIDs := candBuf[:0]
		for _, ck := range checked {
			for id := range s.paintingByChunk[ck] {
				candidateIDs = append(candidateIDs, id)
			}
		}
		for _, id := range candidateIDs {
			checkPainting(id, s.paintings[id])
		}
	} else {
		for id, p := range s.paintings {
			checkPainting(id, p)
		}
	}
	s.entityMu.Unlock()
	for _, p := range removed {
		s.finishPaintingRemoval(p, nil)
	}
}

// tryAttackPainting 处理攻击画：掉落画物品并删除实体。
func (s *Server) tryAttackPainting(player *session, targetID int32) bool {
	if player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeAdventure) ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	p := s.paintings[targetID]
	if p == nil || p.Dim != player.dimensionID() ||
		!paintingWithinAttackReach(player, p, px, py, pz) {
		s.entityMu.Unlock()
		return false
	}
	ax, _, az := paintingAnchor(p)
	if s.spawnProtected(player, ax, az) {
		s.entityMu.Unlock()
		return false
	}
	if fp, ok := paintingFootprintFor(p); ok && s.paintingFootprintProtected(player, p.Dim, fp) {
		s.entityMu.Unlock()
		return false
	}
	delete(s.paintings, targetID)
	s.removePaintingChunkIndexLocked(p)
	s.entityMu.Unlock()
	s.finishPaintingRemoval(p, player)
	return true
}

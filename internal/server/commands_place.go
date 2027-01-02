//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"cmp"
	"errors"
	"io"
	"math"
	"math/rand"
	"slices"
	"strconv"
	"sync"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

// placeMaxChanges 是单次 /place 最多接受的方块写入数，防止异常结构定义
// 在管理命令中产生无界的内存/磁盘写入。
const placeMaxChanges = 1 << 20

// placeMaxChunks 是单次 /place 最多允许加载或修改的唯一区块数。
const placeMaxChunks = 256

type commandPlacementKey struct {
	setting string
	seed    int64
}

var commandPlacements sync.Map // commandPlacementKey -> *vanilla.Placement

var (
	placeYRangeErrMsg = "Y 坐标超出世界范围（" +
		strconv.Itoa(world.WorldMinY) + ".." +
		strconv.Itoa(world.WorldMinY+world.WorldHeight-1) + "）"
	placeMaxChunksErrMsg         = "放置涉及区块数超出上限 " + strconv.Itoa(placeMaxChunks)
	errR1202PlaceMaxChunks       = errors.New(placeMaxChunksErrMsg)
	errR1202PlaceEntityMaxChunks = errors.New("放置方块实体涉及区块数超出上限 " + strconv.Itoa(placeMaxChunks))
)

// handlePlaceCommand 实现 /place feature、/place structure 与 /place jigsaw：
//
//	/place feature <feature> [x y z]
//	/place structure <structure> [x y z]
//	/place jigsaw <start_pool> <target_pool> [x y z]
//
// 坐标省略时使用命令来源位置。结构只使用目标方块所在的区块（与原版
// /place structure 一致），起点高度由结构生成器按地形决定；jigsaw 在
// 指定坐标放置起点，并用 target_pool 覆盖连接展开。
func r1710IsSpaceASCII(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\v' || c == '\f'
}

func r1710TrimSpaceASCII(s string) string {
	start := 0
	for start < len(s) && r1710IsSpaceASCII(s[start]) {
		start++
	}
	end := len(s)
	for end > start && r1710IsSpaceASCII(s[end-1]) {
		end--
	}
	if start < end && (s[start] >= 0x80 || s[end-1] >= 0x80) {
		return strings.TrimSpace(s[start:end])
	}
	return s[start:end]
}

func r1710HasNonSpaceASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if !r1710IsSpaceASCII(s[i]) {
			return true
		}
	}
	return false
}

func r1710TrimQuotesASCII(s string) string {
	s = r1710TrimSpaceASCII(s)
	start := 0
	for start < len(s) && (s[start] == '"' || s[start] == '\'') {
		start++
	}
	end := len(s)
	for end > start && (s[end-1] == '"' || s[end-1] == '\'') {
		end--
	}
	return s[start:end]
}

func r1710FieldsASCII(s string, dst []string) []string {
	dst = dst[:0]
	i := 0
	n := len(s)
	for i < n {
		for i < n && r1710IsSpaceASCII(s[i]) {
			i++
		}
		if i >= n {
			break
		}
		if s[i] >= 0x80 {
			return append(dst[:0], strings.Fields(s)...)
		}
		start := i
		for i < n && !r1710IsSpaceASCII(s[i]) {
			if s[i] >= 0x80 {
				return append(dst[:0], strings.Fields(s)...)
			}
			i++
		}
		dst = append(dst, s[start:i])
	}
	return dst
}

func (s *Server) handlePlaceCommand(player *session, source commandSource, argument string) (out commandResult) {
	var fieldBuf [12]string
	fields := r1710FieldsASCII(argument, fieldBuf[:0])
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/place feature|structure <名称> [x y z] | /place jigsaw <起点池> <目标池> [x y z] | /place template <模板> [x y z] [rotation] [mirror] [blocks|entities]"))
		return
	}
	kind := toLowerIfNeeded(fields[0])
	if kind == "template" {
		return s.handlePlaceTemplateCommand(player, source, fields)
	}
	if kind != "feature" && kind != "structure" && kind != "jigsaw" {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/place feature|structure <名称> [x y z] | /place jigsaw <起点池> <目标池> [x y z] | /place template <模板> [x y z] [rotation] [mirror] [blocks|entities]"))
		return
	}
	if kind == "jigsaw" {
		if len(fields) != 3 && len(fields) != 6 {
			player.tryWrite(protocol.EncodeSystemChat(
				"用法：/place jigsaw <起点池> <目标池> [x y z]"))
			return
		}
	} else if len(fields) != 2 && len(fields) != 5 {
		player.tryWrite(protocol.EncodeSystemChat(
			"用法：/place feature|structure <名称> [x y z] | /place jigsaw <起点池> <目标池> [x y z] | /place template <模板> [x y z] [rotation] [mirror] [blocks|entities]"))
		return
	}
	var name, startPool, targetPool string
	if kind == "jigsaw" {
		startPool = qualifyEntityName(fields[1])
		targetPool = qualifyEntityName(fields[2])
		if !isSafePlaceResourceName(startPool) || !isSafePlaceResourceName(targetPool) {
			player.tryWrite(protocol.EncodeSystemChat("模板池名称无效。"))
			return
		}
	} else {
		name = qualifyEntityName(fields[1])
		if !isSafePlaceResourceName(name) {
			player.tryWrite(protocol.EncodeSystemChat("名称无效。"))
			return
		}
	}
	x := int(math.Floor(source.x))
	y := int(math.Floor(source.y))
	z := int(math.Floor(source.z))
	positionFields := fields
	positionOffset := 2
	if kind == "jigsaw" {
		positionOffset = 3
	}
	if (kind == "jigsaw" && len(fields) == 6) || (kind != "jigsaw" && len(fields) == 5) {
		var err error
		x, y, z, err = commandBlockPositionFrom(source, positionFields[positionOffset], positionFields[positionOffset+1], positionFields[positionOffset+2])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("坐标无效：" + err.Error()))
			return
		}
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(placeYRangeErrMsg))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	chunkX, chunkZ := x>>4, z>>4
	if _, err := w.Chunk(chunkX, chunkZ); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标区块不可用：" + err.Error()))
		return
	}
	snapshot, ok := w.VanillaChunkSnapshot(chunkX, chunkZ)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
		return
	}
	defer snapshot.Release()
	placement, err := commandPlacementFor(source.dim, s.config.WorldSeed)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("加载世界生成数据失败：" + err.Error()))
		return
	}
	var changes []vanilla.BlockChange
	switch kind {
	case "feature":
		changes, err = placement.PlaceFeature(name, x, y, z, snapshot, s.config.WorldSeed)
	case "structure":
		changes, err = placement.PlaceStructure(name, chunkX, chunkZ, snapshot, s.config.WorldSeed)
	case "jigsaw":
		changes, err = placement.PlaceJigsaw(startPool, targetPool, x, y, z, snapshot, s.config.WorldSeed)
	}
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	changed, err := s.applyPlacementChanges(source.dim, w, changes)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	if changed == 0 {
		player.tryWrite(protocol.EncodeSystemChat("放置失败：没有方块被修改。"))
		return
	}
	var buf [192]byte
	switch kind {
	case "feature":
		b := append(buf[:0], "已放置地物 "...)
		b = append(b, name...)
		b = append(b, "，修改了 "...)
		b = strconv.AppendInt(b, int64(changed), 10)
		b = append(b, " 个方块。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	case "structure":
		b := append(buf[:0], "已放置结构 "...)
		b = append(b, name...)
		b = append(b, "，修改了 "...)
		b = strconv.AppendInt(b, int64(changed), 10)
		b = append(b, " 个方块。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	case "jigsaw":
		b := append(buf[:0], "已放置拼图结构（起点池 "...)
		b = append(b, startPool...)
		b = append(b, "，目标池 "...)
		b = append(b, targetPool...)
		b = append(b, "），修改了 "...)
		b = strconv.AppendInt(b, int64(changed), 10)
		b = append(b, " 个方块。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	}
	return commandSuccess(changed)
}

// commandPlacementFor 返回指定维度的放置器。Router 的基础数据不可变，
// 每个放置调用都会创建独立会话，因此这里可以安全缓存并按需并发使用。
func commandPlacementFor(dim world.Dimension, seed int64) (*vanilla.Placement, error) {
	setting := "minecraft:overworld"
	switch dim {
	case world.DimensionNether:
		setting = "minecraft:nether"
	case world.DimensionEnd:
		setting = "minecraft:end"
	}
	key := commandPlacementKey{setting: setting, seed: seed}
	if cached, ok := commandPlacements.Load(key); ok {
		return cached.(*vanilla.Placement), nil
	}
	placement, err := vanilla.NewPlacement(setting, seed)
	if err != nil {
		return nil, err
	}
	actual, _ := commandPlacements.LoadOrStore(key, placement)
	return actual.(*vanilla.Placement), nil
}

// applyPlacementChanges 把生成结果按最终状态去重后写入世界并广播方块/光照
// 更新。重复坐标只保留最后一次写入，避免中间状态触发无意义的包。
func (s *Server) applyPlacementChanges(dim world.Dimension, w *world.World, changes []vanilla.BlockChange) (int, error) {
	return s.applyPlacementChangesWithMode(dim, w, changes, true)
}

func (s *Server) applyPlacementChangesWithMode(dim world.Dimension, w *world.World, changes []vanilla.BlockChange, strict bool) (int, error) {
	if len(changes) == 0 {
		return 0, nil
	}
	if len(changes) > placeMaxChanges {
		var buf [96]byte
		b := append(buf[:0], "放置方块数 "...)
		b = strconv.AppendInt(b, int64(len(changes)), 10)
		b = append(b, " 超出上限 "...)
		b = strconv.AppendInt(b, placeMaxChanges, 10)
		return 0, errors.New(string(b))
	}
	final := make(map[[3]int]uint16, len(changes))
	for _, change := range changes {
		if _, ok := world.SectionIndex(change.Y); !ok {
			continue
		}
		state, ok := world.SurfaceBlockState(change.Block)
		if !ok {
			continue
		}
		final[[3]int{change.X, change.Y, change.Z}] = state
	}
	positions := make([][3]int, 0, len(final))
	for pos := range final {
		positions = append(positions, pos)
	}
	slices.SortFunc(positions, func(a, b [3]int) int {
		if c := cmp.Compare(a[1], b[1]); c != 0 {
			return c
		}
		if c := cmp.Compare(a[2], b[2]); c != 0 {
			return c
		}
		return cmp.Compare(a[0], b[0])
	})
	const (
		placeChunkLoaded uint8 = 1 << iota
		placeChunkLight
	)
	chunkInit := len(positions)/256 + 1
	if chunkInit > placeMaxChunks {
		chunkInit = placeMaxChunks
	}
	chunkFlags := make(map[[2]int]uint8, chunkInit)
	for _, pos := range positions {
		chunkPos := [2]int{pos[0] >> 4, pos[2] >> 4}
		chunkFlags[chunkPos] = 0
		if len(chunkFlags) > placeMaxChunks {
			return 0, errR1202PlaceMaxChunks
		}
	}
	players := s.playerSnapshot()
	changed := 0
	var lastChunkPos [2]int
	var lastFlags uint8
	lastChunkValid := false
	for _, pos := range positions {
		chunkPos := [2]int{pos[0] >> 4, pos[2] >> 4}
		var flags uint8
		if lastChunkValid && chunkPos == lastChunkPos {
			flags = lastFlags
		} else {
			flags = chunkFlags[chunkPos]
			lastChunkPos = chunkPos
			lastFlags = flags
			lastChunkValid = true
		}
		if flags&placeChunkLoaded == 0 {
			if _, err := w.Chunk(chunkPos[0], chunkPos[1]); err != nil {
				continue
			}
			flags |= placeChunkLoaded
			chunkFlags[chunkPos] = flags
			lastFlags = flags
		}
		state := final[pos]
		old := w.BlockAt(pos[0], pos[1], pos[2])
		if old == state {
			continue
		}
		if !w.SetBlock(pos[0], pos[1], pos[2], state) {
			continue
		}
		if old != world.AirBlock {
			_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
		}
		s.broadcastBlockUpdateNoLightTo(players, dim, pos[0], pos[1], pos[2], int32(state))
		if flags&placeChunkLight == 0 {
			flags |= placeChunkLight
			chunkFlags[chunkPos] = flags
			lastFlags = flags
		}
		changed++
		if !strict {
			s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
			s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
		}
	}
	for chunk, flags := range chunkFlags {
		if flags&placeChunkLight != 0 {
			s.broadcastLightUpdatesAroundTo(players, dim, chunk[0]<<4, chunk[1]<<4)
		}
	}
	return changed, nil
}

// applyPlacementBlockEntities 把模板放置得到的方块实体合并/清除到世界，
// 覆盖已有同类型实体时保留未在模板中出现的槽位与运行状态。clear 修改器
// 即使目标方块状态未变化也会显式移除已有方块实体。
func (s *Server) applyPlacementBlockEntities(dim world.Dimension, w *world.World, changes []vanilla.TemplateBlockEntityChange) (int, error) {
	if len(changes) == 0 {
		return 0, nil
	}
	if len(changes) > placeMaxChanges {
		var buf [96]byte
		b := append(buf[:0], "放置方块实体数 "...)
		b = strconv.AppendInt(b, int64(len(changes)), 10)
		b = append(b, " 超出上限 "...)
		b = strconv.AppendInt(b, placeMaxChanges, 10)
		return 0, errors.New(string(b))
	}
	chunkInit := len(changes)/16 + 1
	if chunkInit > placeMaxChunks {
		chunkInit = placeMaxChunks
	}
	uniqueChunks := make(map[[2]int]struct{}, chunkInit)
	for _, change := range changes {
		if _, ok := world.SectionIndex(change.Y); !ok {
			continue
		}
		chunkPos := [2]int{change.X >> 4, change.Z >> 4}
		uniqueChunks[chunkPos] = struct{}{}
		if len(uniqueChunks) > placeMaxChunks {
			return 0, errR1202PlaceEntityMaxChunks
		}
	}
	changed := 0
	for _, change := range changes {
		if _, ok := world.SectionIndex(change.Y); !ok {
			continue
		}
		if change.Clear {
			existing, err := w.BlockEntityAt(change.X, change.Y, change.Z)
			if err != nil {
				return changed, err
			}
			if existing.TypeID == 0 && existing.Empty() {
				continue
			}
			if err := w.RemoveBlockEntity(change.X, change.Y, change.Z); err != nil {
				return changed, err
			}
			changed++
			continue
		}
		incoming, ok := world.BlockEntityFromVanilla(change.Entity)
		if !ok {
			continue
		}
		existing, err := w.BlockEntityAt(change.X, change.Y, change.Z)
		if err != nil {
			return changed, err
		}
		merged := world.MergePlacedBlockEntity(existing, incoming)
		if err := w.SetBlockEntity(change.X, change.Y, change.Z, merged); err != nil {
			return changed, err
		}
		changed++
	}
	_ = dim
	return changed, nil
}

// handlePlaceTemplateCommand 实现原版 1.21.6+ /place template <模板> [x y z]
// [rotation] [mirror] [integrity] [seed] [strict] [blocks|entities] [processors <name>]。
// 默认同时放置方块与模板实体；integrity∈[0,1] 按 seed 决定放置概率，strict 跳过邻域更新。
func (s *Server) handlePlaceTemplateCommand(player *session, source commandSource, fields []string) (out commandResult) {
	const usage = "用法：/place template <模板> [x y z] [rotation] [mirror] [integrity] [seed] [strict] [blocks|entities]"
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat(usage))
		return
	}
	name := qualifyEntityName(fields[1])
	if !isSafePlaceResourceName(name) {
		player.tryWrite(protocol.EncodeSystemChat("模板名称无效。"))
		return
	}
	x := int(math.Floor(source.x))
	y := int(math.Floor(source.y))
	z := int(math.Floor(source.z))
	rotation := "none"
	mirror := "none"
	processorName := ""
	integrity := 1.0
	integritySpecified := false
	seed := int64(0)
	seedSpecified := false
	strict := false
	blocks, entities := true, true
	flagsSpecified := false
	index := 2
	if len(fields)-index >= 3 {
		if px, py, pz, err := commandBlockPositionFrom(source, fields[index], fields[index+1], fields[index+2]); err == nil {
			x, y, z = px, py, pz
			index += 3
		}
	}
	if index < len(fields) {
		switch toLowerIfNeeded(fields[index]) {
		case "none":
			rotation = "none"
			index++
		case "clockwise_90":
			rotation = "clockwise_90"
			index++
		case "180":
			rotation = "180"
			index++
		case "counterclockwise_90":
			rotation = "counterclockwise_90"
			index++
		}
	}
	if index < len(fields) {
		switch toLowerIfNeeded(fields[index]) {
		case "none":
			mirror = "none"
			index++
		case "left_right":
			mirror = "left_right"
			index++
		case "front_back":
			mirror = "front_back"
			index++
		}
	}
	if index < len(fields) {
		if val, err := strconv.ParseFloat(fields[index], 64); err == nil {
			if math.IsNaN(val) || val < 0 || val > 1 {
				player.tryWrite(protocol.EncodeSystemChat("完整度 integrity 必须在 0.0 到 1.0 之间。"))
				return
			}
			integrity = val
			integritySpecified = true
			index++
		}
	}
	if integritySpecified && index < len(fields) {
		if val, err := strconv.ParseInt(fields[index], 10, 64); err == nil {
			seed = val
			seedSpecified = true
			index++
		}
	}
	for ; index < len(fields); index++ {
		switch toLowerIfNeeded(fields[index]) {
		case "strict":
			strict = true
		case "blocks":
			if !flagsSpecified {
				blocks, entities = false, false
				flagsSpecified = true
			}
			blocks = true
		case "entities":
			if !flagsSpecified {
				blocks, entities = false, false
				flagsSpecified = true
			}
			entities = true
		case "processors", "processor":
			if index+1 >= len(fields) {
				player.tryWrite(protocol.EncodeSystemChat(usage))
				return
			}
			processorName = qualifyEntityName(fields[index+1])
			if !isSafePlaceResourceName(processorName) {
				player.tryWrite(protocol.EncodeSystemChat("处理器名称无效。"))
				return
			}
			index++
		default:
			player.tryWrite(protocol.EncodeSystemChat(usage))
			return
		}
	}
	if _, ok := world.SectionIndex(y); !ok {
		player.tryWrite(protocol.EncodeSystemChat(placeYRangeErrMsg))
		return
	}
	w := s.worldFor(source.dim)
	if w == nil {
		player.tryWrite(protocol.EncodeSystemChat("目标维度不可用。"))
		return
	}
	chunkX, chunkZ := x>>4, z>>4
	if _, err := w.Chunk(chunkX, chunkZ); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标区块不可用：" + err.Error()))
		return
	}
	snapshot, ok := w.VanillaChunkSnapshot(chunkX, chunkZ)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("目标区块未加载。"))
		return
	}
	defer snapshot.Release()
	placement, err := commandPlacementFor(source.dim, s.config.WorldSeed)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("加载世界生成数据失败：" + err.Error()))
		return
	}
	result, err := placement.PlaceTemplateWithProcessors(name, x, y, z, rotation, mirror, processorName, blocks, entities, snapshot, s.config.WorldSeed)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	changed := 0
	blockEntitiesChanged := 0
	if blocks {
		blockChanges := result.Changes
		blockEntityChanges := result.BlockEntities
		if integrity < 1.0 {
			if integrity <= 0.0 {
				blockChanges = nil
				blockEntityChanges = nil
			} else {
				useSeed := seed
				if !seedSpecified {
					useSeed = time.Now().UnixNano()
				}
				rng := rand.New(rand.NewSource(useSeed))
				filtered := make([]vanilla.BlockChange, 0, len(blockChanges))
				var keptPos map[[3]int]struct{}
				if len(blockEntityChanges) > 0 {
					keptPos = make(map[[3]int]struct{}, len(blockChanges))
				}
				for _, ch := range blockChanges {
					if rng.Float64() < integrity {
						filtered = append(filtered, ch)
						if keptPos != nil {
							keptPos[[3]int{ch.X, ch.Y, ch.Z}] = struct{}{}
						}
					}
				}
				blockChanges = filtered
				if len(blockEntityChanges) > 0 {
					filteredBE := make([]vanilla.TemplateBlockEntityChange, 0, len(blockEntityChanges))
					for _, be := range blockEntityChanges {
						if _, ok := keptPos[[3]int{be.X, be.Y, be.Z}]; ok {
							filteredBE = append(filteredBE, be)
						}
					}
					blockEntityChanges = filteredBE
				}
			}
		}
		changed, err = s.applyPlacementChangesWithMode(source.dim, w, blockChanges, strict)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		blockEntitiesChanged, err = s.applyPlacementBlockEntities(source.dim, w, blockEntityChanges)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
	}
	spawned := 0
	if entities {
		spawned = s.spawnTemplateEntities(player, source, result.Entities)
	}
	if changed == 0 && blockEntitiesChanged == 0 && spawned == 0 {
		player.tryWrite(protocol.EncodeSystemChat("放置失败：没有方块或实体被修改。"))
		return
	}
	var buf [192]byte
	b := append(buf[:0], "已放置模板 "...)
	b = append(b, name...)
	b = append(b, "，修改了 "...)
	b = strconv.AppendInt(b, int64(changed), 10)
	b = append(b, " 个方块，生成了 "...)
	b = strconv.AppendInt(b, int64(spawned), 10)
	b = append(b, " 个实体。"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
	return commandSuccess(changed + spawned)
}

const (
	placeTemplateMaxEntities  = 4096
	placeTemplateMaxNBTBytes  = 65536
	placeMaxResourceNameBytes = 256
)

func isSafePlaceResourceName(name string) bool {
	if name == "" || len(name) > placeMaxResourceNameBytes {
		return false
	}
	var prev byte
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c <= 0x20 || c == 0x7f || c == '\\' || (c == '.' && prev == '.') {
			return false
		}
		prev = c
	}
	return true
}

// spawnTemplateEntities 把 /place template 模板自带的实体生成到世界。
// 覆盖已注册生物（PersistenceRequired=true）、物品展示框；未知/未支持实体
// 跳过并计入未生成，避免单个模板失败整体放置。
func (s *Server) spawnTemplateEntities(player *session, source commandSource, entities []vanilla.TemplateEntity) int {
	if len(entities) > placeTemplateMaxEntities {
		entities = entities[:placeTemplateMaxEntities]
	}
	dim := source.dim
	spawned := 0
	silentName := ""
	if player != nil {
		silentName = player.name
	}
	silent := &session{server: s, name: silentName, writer: io.Discard, system: true}
	var argBuf [192]byte
	for _, entity := range entities {
		if _, ok := world.SectionIndex(int(math.Floor(entity.Y))); !ok {
			continue
		}
		if !isSafePlaceResourceName(entity.Type) || len(entity.NBT) > placeTemplateMaxNBTBytes {
			continue
		}
		if entity.Type == "minecraft:item_frame" || entity.Type == "minecraft:glow_item_frame" {
			if entity.Item == "" && entity.NBT == "" {
				continue
			}
			s.spawnGeneratedFrame(world.PendingEntity{
				Dim: dim, Type: entity.Type, X: entity.X, Y: entity.Y, Z: entity.Z,
				Item: entity.Item, Facing: entity.Facing, NBT: entity.NBT,
			})
			spawned++
			continue
		}
		// 其余模板实体统一构造 /summon 命令并走 summon 路径，从而完整应用
		// 模板实体 NBT（CustomName/Equipment/Rotation/Motion 等）。
		b := append(argBuf[:0], entity.Type...)
		b = append(b, ' ')
		b = strconv.AppendFloat(b, entity.X, 'f', -1, 64)
		b = append(b, ' ')
		b = strconv.AppendFloat(b, entity.Y, 'f', -1, 64)
		b = append(b, ' ')
		b = strconv.AppendFloat(b, entity.Z, 'f', -1, 64)
		if r1710HasNonSpaceASCII(entity.NBT) {
			b = append(b, ' ')
			b = append(b, entity.NBT...)
		}
		if result := s.handleSummonCommand(silent, source, string(b)); result.success {
			spawned++
		}
	}
	return spawned
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// ruinedPortalOriginalBlock 是废弃传送门模板目标位置的放置前快照。方块实体
// 也要保存：ProtectedBlockProcessor 会跳过整个放置，原版箱子等方块实体不会
// 被模板 NBT 替换。
type ruinedPortalOriginalBlock struct {
	state     SurfaceBlock
	entity    GeneratedBlockEntity
	hasEntity bool
}

type ruinedPortalOriginalEntry struct {
	pos      [3]int
	original ruinedPortalOriginalBlock
}

// ruinedPortalOriginalBlocks 记录废弃传送门模板目标位置在放置前的世界方块。
// 原版 RuinedPortalPiece.makeSettings 把 ProtectedBlockProcessor 与
// LavaSubmergedBlockProcessor 放在规则处理器之后；gmcs 的通用 placeTemplate
// 已经直接写入最终方块，丢失了放置前状态，因此需要在放置前抓一份快照，
// 放置后把不该被覆盖的位置恢复。
func ruinedPortalOriginalBlocks(chunk *GeneratedChunk, piece structurePiece) map[[3]int]ruinedPortalOriginalBlock {
	if chunk == nil || piece.template == nil {
		return nil
	}
	blocks := piece.template.Blocks
	paletteLen := len(piece.template.Palette)
	size := piece.template.Size
	ox, oy, oz := piece.origin[0], piece.origin[1], piece.origin[2]
	cMinX, cMinZ, cMinY := chunk.MinX, chunk.MinZ, chunk.MinY
	cMaxX, cMaxZ, cMaxY := cMinX+15, cMinZ+15, cMinY+chunk.Height-1
	capHint := len(blocks)
	if capHint > 512 {
		capHint = 512
	}
	originals := make(map[[3]int]ruinedPortalOriginalBlock, capHint)
	for _, block := range blocks {
		if block.State < 0 || block.State >= paletteLen {
			continue
		}
		local := transformTemplatePos(block.Pos, size, piece.rotation, piece.mirror)
		x, y, z := ox+local[0], oy+local[1], oz+local[2]
		if x < cMinX || x > cMaxX || z < cMinZ || z > cMaxZ || y < cMinY || y > cMaxY {
			continue
		}
		key := [3]int{x, y, z}
		if _, seen := originals[key]; seen {
			continue
		}
		original := ruinedPortalOriginalBlock{state: chunk.BlockAt(x, y, z)}
		original.entity, original.hasEntity = chunk.BlockEntityAt(x, y, z)
		originals[key] = original
	}
	return originals
}

func ruinedPortalOriginalEntries(chunk *GeneratedChunk, piece structurePiece) []ruinedPortalOriginalEntry {
	var buf [32]ruinedPortalOriginalEntry
	entries := r1902RuinedPortalOriginalEntriesBuf(chunk, piece, buf[:0])
	if len(entries) == 0 {
		return nil
	}
	out := make([]ruinedPortalOriginalEntry, len(entries))
	copy(out, entries)
	return out
}

func r1902RuinedPortalOriginalEntriesBuf(chunk *GeneratedChunk, piece structurePiece, dst []ruinedPortalOriginalEntry) []ruinedPortalOriginalEntry {
	if chunk == nil || piece.template == nil {
		return dst
	}
	blocks := piece.template.Blocks
	paletteLen := len(piece.template.Palette)
	size := piece.template.Size
	ox, oy, oz := piece.origin[0], piece.origin[1], piece.origin[2]
	cMinX, cMinZ, cMinY := chunk.MinX, chunk.MinZ, chunk.MinY
	cMaxX, cMaxZ, cMaxY := cMinX+15, cMinZ+15, cMinY+chunk.Height-1
	hasEntities := len(chunk.blockEntities) > 0 || len(chunk.captureEntities) > 0
	var seen map[[3]int]struct{}
	for _, block := range blocks {
		if block.State < 0 || block.State >= paletteLen {
			continue
		}
		local := transformTemplatePos(block.Pos, size, piece.rotation, piece.mirror)
		x, y, z := ox+local[0], oy+local[1], oz+local[2]
		if x < cMinX || x > cMaxX || z < cMinZ || z > cMaxZ || y < cMinY || y > cMaxY {
			continue
		}
		id := chunk.BlockIDAt(x, y, z)
		entry := blockEntryByID(id)
		// 只记录可能触发边界恢复的位置（岩浆或受保护方块），大幅减少快照体积与开销。
		if !entry.isLava && ruinedPortalProcessorBoundaryAllows(entry.block) {
			continue
		}
		pos := [3]int{x, y, z}
		if seen != nil {
			if _, dup := seen[pos]; dup {
				continue
			}
			seen[pos] = struct{}{}
		} else {
			dup := false
			for i := range dst {
				if dst[i].pos == pos {
					dup = true
					break
				}
			}
			if dup {
				continue
			}
			if len(dst) >= 16 {
				seen = make(map[[3]int]struct{}, len(dst)+8)
				for i := range dst {
					seen[dst[i].pos] = struct{}{}
				}
				seen[pos] = struct{}{}
			}
		}
		original := ruinedPortalOriginalBlock{state: entry.block}
		if hasEntities {
			original.entity, original.hasEntity = chunk.BlockEntityAt(x, y, z)
		}
		dst = append(dst, ruinedPortalOriginalEntry{
			pos:      pos,
			original: original,
		})
	}
	return dst
}

// restoreRuinedPortalProcessorBoundaries 复刻废弃传送门放置处理器链里
// 尚未覆盖到非空气模板方块的两个边界（均以放置前世界状态判断）：
//   - ProtectedBlockProcessor(BlockTags.FEATURES_CANNOT_REPLACE)：世界方块
//     在保护标签内时，结构不能覆盖它；
//   - LavaSubmergedBlockProcessor：世界位置是岩浆且待放置方块没有完整碰撞
//     形状时，放置结果改回岩浆。
//
// gmcs 没有逐状态碰撞形状，这里用 solidRenderBlock 近似原版 isSolid()：
// 石头/砖块等完整方块允许覆盖岩浆，楼梯/台阶/火把等非完整方块保留岩浆。
// 返回值是恢复的方块数。
func restoreRuinedPortalProcessorBoundaries(chunk *GeneratedChunk, originals map[[3]int]ruinedPortalOriginalBlock) int {
	if chunk == nil || len(originals) == 0 {
		return 0
	}
	restored := 0
	for pos, original := range originals {
		if restoreRuinedPortalOne(chunk, pos, original) {
			restored++
		}
	}
	return restored
}

func restoreRuinedPortalOne(chunk *GeneratedChunk, pos [3]int, original ruinedPortalOriginalBlock) bool {
	placed := blockEntryByID(chunk.BlockIDAt(pos[0], pos[1], pos[2])).block
	if original.state.IsLava() {
		if placed.Equal(original.state) || solidRenderBlock(placed) {
			return false
		}
	} else if ruinedPortalProcessorBoundaryAllows(original.state) {
		// 非保护、非岩浆位置允许被模板覆盖；protected 位置即使方块名
		// 相同也要恢复，因为模板可能替换了方块实体（例如把原有战利品
		// 箱换成模板箱子）。
		return false
	}
	chunk.SetBlock(pos[0], pos[1], pos[2], original.state)
	if original.hasEntity {
		chunk.SetBlockEntity(pos[0], pos[1], pos[2], original.entity)
	} else {
		// 模板可能在新方块位置生成了箱子等实体；恢复原方块后必须清掉。
		delete(chunk.blockEntities, pos)
		if chunk.captureEntities != nil {
			delete(chunk.captureEntities, pos)
		}
	}
	return true
}

// placeRuinedPortalTemplate 放置废弃传送门模板，并在写入后恢复
// protected_blocks / lava_submerged 边界。world 用于 rule processor 读取
// 放置前世界状态；nil 时退回 chunk。
func placeRuinedPortalTemplate(chunk *GeneratedChunk, world templateWorld, piece structurePiece, random *legacyRandom) int {
	var buf [32]ruinedPortalOriginalEntry
	entries := r1902RuinedPortalOriginalEntriesBuf(chunk, piece, buf[:0])
	placeTemplateWithWorld(chunk, world, piece.template, piece.origin[0], piece.origin[1], piece.origin[2],
		piece.rotation, piece.mirror, random)
	if len(entries) == 0 {
		return 0
	}
	restored := 0
	for i := range entries {
		if restoreRuinedPortalOne(chunk, entries[i].pos, entries[i].original) {
			restored++
		}
	}
	return restored
}

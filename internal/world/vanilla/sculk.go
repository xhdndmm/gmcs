//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"sync"

	"gmcs/internal/registry"
)

type sculkPatchConfiguration struct {
	chargeCount      int
	amountPerCharge  int
	spreadAttempts   int
	spreadRounds     int
	growthRounds     int
	catalystChance   float64
	extraRareGrowths intProvider
}

func parseSculkPatchConfiguration(raw json.RawMessage) (*sculkPatchConfiguration, error) {
	var encoded struct {
		ChargeCount      int             `json:"charge_count"`
		AmountPerCharge  int             `json:"amount_per_charge"`
		SpreadAttempts   int             `json:"spread_attempts"`
		SpreadRounds     int             `json:"spread_rounds"`
		GrowthRounds     int             `json:"growth_rounds"`
		CatalystChance   float64         `json:"catalyst_chance"`
		ExtraRareGrowths json.RawMessage `json:"extra_rare_growths"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	config := &sculkPatchConfiguration{
		chargeCount:     encoded.ChargeCount,
		amountPerCharge: encoded.AmountPerCharge,
		spreadAttempts:  encoded.SpreadAttempts,
		spreadRounds:    encoded.SpreadRounds,
		growthRounds:    encoded.GrowthRounds,
		catalystChance:  encoded.CatalystChance,
	}
	if config.chargeCount <= 0 {
		config.chargeCount = 10
	}
	if config.amountPerCharge <= 0 {
		config.amountPerCharge = 32
	}
	if config.spreadAttempts <= 0 {
		config.spreadAttempts = 64
	}
	if config.spreadRounds <= 0 {
		config.spreadRounds = 1
	}
	if config.chargeCount > 128 {
		config.chargeCount = 128
	}
	if config.amountPerCharge > 256 {
		config.amountPerCharge = 256
	}
	if config.spreadAttempts > 512 {
		config.spreadAttempts = 512
	}
	if config.spreadRounds > 16 {
		config.spreadRounds = 16
	}
	if config.growthRounds < 0 {
		config.growthRounds = 0
	}
	if config.growthRounds > 16 {
		config.growthRounds = 16
	}
	if config.catalystChance < 0 || config.catalystChance > 1 || math.IsNaN(config.catalystChance) || math.IsInf(config.catalystChance, 0) {
		config.catalystChance = 0
	}
	// extra_rare_growths 是 int provider：原版 SculkPatchFeature 在放置时用
	// context.random() 采样；此前按 int 读取，provider 配置会被折叠成固定值。
	var extraRareGrowths intProvider
	if len(encoded.ExtraRareGrowths) == 0 {
		extraRareGrowths = intProvider{kind: "constant"}
	} else {
		provider, err := parseIntProvider(encoded.ExtraRareGrowths)
		if err != nil {
			return nil, err
		}
		extraRareGrowths = provider
	}
	config.extraRareGrowths = extraRareGrowths
	return config, nil
}

var (
	sculkBlock         = SurfaceBlock{Name: "minecraft:sculk"}
	sculkCatalystBlock = SurfaceBlock{Name: "minecraft:sculk_catalyst"}
	sculkShriekerBlock = SurfaceBlock{
		Name:       "minecraft:sculk_shrieker",
		Properties: map[string]string{"can_summon": "true", "waterlogged": "false"},
	}
	sculkDirections = [6][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}}

	r1802SculkIDsOnce    sync.Once
	r1802SculkBlockID    uint16
	r1802SculkCatalystID uint16
	r1802SculkShriekerID uint16
)

func r1802InitSculkIDs() {
	r1802SculkIDsOnce.Do(func() {
		r1802SculkBlockID = internBlock(sculkBlock)
		r1802SculkCatalystID = internBlock(sculkCatalystBlock)
		r1802SculkShriekerID = internBlock(sculkShriekerBlock)
	})
}

func sculkReplaceable(block SurfaceBlock) bool {
	if block.IsAir() {
		return false
	}
	return registry.BlockNameInTag("minecraft:sculk_replaceable_world_gen", block.Name)
}

// surfaceBlockFullCollision 近似原版 BlockState.isCollisionShapeFullBlock：
// 碰撞形状恰好是一个 0..16 的整块。sculk 扩散源与 catalyst/鸣骇者落点
// 在 1.21.11 中用整块碰撞形状/上表面支撑判断，不能用“非空气非流体”。
func surfaceBlockFullCollision(block SurfaceBlock) bool {
	state, ok := blockStateIDForPredicate(block)
	if !ok {
		return isSolidBlock(block)
	}
	boxes := registry.BlockStateShape(state)
	if len(boxes) != 1 {
		return false
	}
	box := boxes[0]
	return box.X1 == 0 && box.Y1 == 0 && box.Z1 == 0 &&
		box.X2 == 16 && box.Y2 == 16 && box.Z2 == 16
}

// surfaceBlockFluidSource 等价原版 FluidState.isSource()：水源/岩浆源
// 用 level=0（或缺省 level）表示。
func surfaceBlockFluidSource(block SurfaceBlock) bool {
	if block.Name != "minecraft:water" && block.Name != "minecraft:lava" {
		return false
	}
	level, ok := block.Properties["level"]
	return !ok || level == "0"
}

// sculkCanSpreadFrom 等价 SculkPatchFeature.canSpreadFrom：起点必须是
// SculkBehaviour 方块（sculk 系列，含 calibrated_sculk_sensor），或者空气/水源
// 且周围存在碰撞形状完整的方块。否则这个随机高度点只是地表上方的空气，
// 不能凭空生成 sculk。
func (r *Router) sculkCanSpreadFromAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	if !treeViewInRange(chunk, world, x, y, z) {
		return false
	}
	entries := blockInternSnap.Load().entries
	entry := r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, x, y, z))
	if entry.r1802Flags&r1802FlagSculkBehaviour != 0 {
		return true
	}
	waterSource := entry.isWater && entry.r1802FluidLevel == 0
	if !entry.isAir && !waterSource {
		return false
	}
	for _, direction := range sculkDirections {
		n := r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, x+direction[0], y+direction[1], z+direction[2]))
		if n.r1802Flags&r1802FlagFullCollision != 0 {
			return true
		}
	}
	return false
}

func (r *Router) sculkCanSpreadFrom(chunk *GeneratedChunk, x, y, z int) bool {
	return r.sculkCanSpreadFromAt(chunk, nil, x, y, z)
}

func sculkSetBlock(chunk *GeneratedChunk, world *featureWorld, px, py, pz int, state SurfaceBlock) {
	if world != nil {
		world.SetBlock(px, py, pz, state)
	} else {
		chunk.SetBlock(px, py, pz, state)
	}
}

func r1802SculkSetBlockID(chunk *GeneratedChunk, world *featureWorld, px, py, pz int, id uint16) {
	if world != nil {
		world.SetBlockID(px, py, pz, id)
	} else {
		chunk.SetBlockID(px, py, pz, id)
	}
}

func (r *Router) placeSculkPatch(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeSculkPatchInWorld(chunk, nil, random, raw, x, y, z)
}

func (r *Router) placeSculkPatchInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	config, err := parseSculkPatchConfiguration(raw)
	if err != nil {
		return
	}
	r.placeSculkPatchWithConfig(chunk, world, random, config, x, y, z)
}

func (r *Router) placeSculkPatchWithConfig(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, config *sculkPatchConfiguration, x, y, z int) {
	if config == nil {
		return
	}
	if !r.sculkCanSpreadFromAt(chunk, world, x, y, z) {
		return
	}
	r1802InitSculkIDs()
	entries := blockInternSnap.Load().entries
	type sculkCursor struct{ x, y, z int }
	var cursorBuf [16]sculkCursor
	cursors := cursorBuf[:0]
	if config.chargeCount > len(cursorBuf) {
		cursors = make([]sculkCursor, 0, config.chargeCount)
	}
	for charge := 0; charge < config.chargeCount; charge++ {
		cursor := sculkCursor{x: x, y: y, z: z}
		for step := 0; step < config.amountPerCharge; step++ {
			if treeViewInRange(chunk, world, cursor.x, cursor.y, cursor.z) {
				entry := r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, cursor.x, cursor.y, cursor.z))
				if entry.r1802Flags&r1802FlagSculkReplaceable != 0 {
					r1802SculkSetBlockID(chunk, world, cursor.x, cursor.y, cursor.z, r1802SculkBlockID)
				}
			}
			switch random.nextIntBounded(6) {
			case 0:
				cursor.x++
			case 1:
				cursor.x--
			case 2:
				cursor.y++
			case 3:
				cursor.y--
			case 4:
				cursor.z++
			default:
				cursor.z--
			}
		}
		cursors = append(cursors, cursor)
	}
	numCursors := len(cursors)
	for round := 0; round < config.spreadRounds; round++ {
		for attempt := 0; attempt < config.spreadAttempts; attempt++ {
			base := cursors[random.nextIntBounded(numCursors)]
			px := base.x + random.nextIntBounded(9) - 4
			py := base.y + random.nextIntBounded(9) - 4
			pz := base.z + random.nextIntBounded(9) - 4
			if treeViewInRange(chunk, world, px, py, pz) {
				entry := r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, px, py, pz))
				if entry.r1802Flags&r1802FlagSculkReplaceable != 0 {
					r1802SculkSetBlockID(chunk, world, px, py, pz, r1802SculkBlockID)
				}
			}
		}
	}
	if random.nextFloat() <= float32(config.catalystChance) &&
		r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, x, y+1, z)).r1802Flags&r1802FlagFullCollision != 0 {
		r1802SculkSetBlockID(chunk, world, x, y, z, r1802SculkCatalystID)
	}
	extraRareGrowths := config.extraRareGrowths.sample(random)
	for growth := 0; growth < extraRareGrowths; growth++ {
		px := x + random.nextIntBounded(5) - 2
		pz := z + random.nextIntBounded(5) - 2
		if !treeViewInRange(chunk, world, px, y, pz) {
			continue
		}
		if !r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, px, y, pz)).isAir ||
			r1802BlockEntrySafe(&entries, treeViewBlockIDAt(chunk, world, px, y-1, pz)).r1802Flags&r1802FlagFullCollision == 0 {
			continue
		}
		r1802SculkSetBlockID(chunk, world, px, y, pz, r1802SculkShriekerID)
	}
}

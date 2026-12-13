//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"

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

func sculkReplaceable(block SurfaceBlock) bool {
	if block.IsAir() {
		return false
	}
	state, err := registry.BlockStateID(block.Name)
	return err == nil && registry.BlockTagContains("minecraft:sculk_replaceable_world_gen", state)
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
func (r *Router) sculkCanSpreadFrom(chunk *GeneratedChunk, x, y, z int) bool {
	if !chunk.InRange(x, y, z) {
		return false
	}
	block := chunk.BlockAt(x, y, z)
	switch block.Name {
	case "minecraft:sculk", "minecraft:sculk_vein", "minecraft:sculk_catalyst",
		"minecraft:sculk_sensor", "minecraft:calibrated_sculk_sensor", "minecraft:sculk_shrieker":
		return true
	}
	waterSource := block.Name == "minecraft:water" && surfaceBlockFluidSource(block)
	if !block.IsAir() && !waterSource {
		return false
	}
	for _, direction := range [][3]int{{0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}, {0, -1, 0}, {0, 1, 0}} {
		if surfaceBlockFullCollision(chunk.BlockAt(x+direction[0], y+direction[1], z+direction[2])) {
			return true
		}
	}
	return false
}

func (r *Router) placeSculkPatch(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	config, err := parseSculkPatchConfiguration(raw)
	if err != nil {
		return
	}
	if !r.sculkCanSpreadFrom(chunk, x, y, z) {
		return
	}
	type sculkCursor struct{ x, y, z int }
	cursors := make([]sculkCursor, 0, config.chargeCount)
	for charge := 0; charge < config.chargeCount; charge++ {
		cursor := sculkCursor{x: x, y: y, z: z}
		for step := 0; step < config.amountPerCharge; step++ {
			if chunk.InRange(cursor.x, cursor.y, cursor.z) && sculkReplaceable(chunk.BlockAt(cursor.x, cursor.y, cursor.z)) {
				chunk.SetBlock(cursor.x, cursor.y, cursor.z, SurfaceBlock{Name: "minecraft:sculk"})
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
	for round := 0; round < config.spreadRounds; round++ {
		for attempt := 0; attempt < config.spreadAttempts; attempt++ {
			base := cursors[random.nextIntBounded(len(cursors))]
			px := base.x + random.nextIntBounded(9) - 4
			py := base.y + random.nextIntBounded(9) - 4
			pz := base.z + random.nextIntBounded(9) - 4
			if chunk.InRange(px, py, pz) && sculkReplaceable(chunk.BlockAt(px, py, pz)) {
				chunk.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:sculk"})
			}
		}
	}
	// 原版 catalyst 判定是 origin.above() 的上表面支撑（isFaceSturdy），且随机数用
	// nextFloat()（1 次 next）与 <= chance 比较；此处用整块碰撞形状近似支撑面。
	// 此前写成 below 实心 + nextDouble()，既把催化剂放到悬空位置，也错位了后续
	// rare growth 随机流。
	if random.nextFloat() <= float32(config.catalystChance) &&
		surfaceBlockFullCollision(chunk.BlockAt(x, y+1, z)) {
		chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:sculk_catalyst"})
	}
	extraRareGrowths := config.extraRareGrowths.sample(random)
	for growth := 0; growth < extraRareGrowths; growth++ {
		px := x + random.nextIntBounded(5) - 2
		pz := z + random.nextIntBounded(5) - 2
		if !chunk.InRange(px, y, pz) {
			continue
		}
		// 原版要求目标格是空气且下方方块的上表面可支撑
		// （BlockState.isFaceSturdy(level, below, UP)）；这里用整块碰撞形状
		// 近似，避免把半砖/台阶等非完整上表面当成合法鸣骇者落点。
		if !chunk.BlockAt(px, y, pz).IsAir() || !surfaceBlockFullCollision(chunk.BlockAt(px, y-1, pz)) {
			continue
		}
		chunk.SetBlock(px, y, pz, SurfaceBlock{Name: "minecraft:sculk_shrieker",
			Properties: map[string]string{"can_summon": "true", "waterlogged": "false"}})
	}
}

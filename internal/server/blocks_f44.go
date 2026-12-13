//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件是 F44 批次补充的方块交互残差。所有入口都由 blocks.go 的
// handleUseItemOn 调用，或复用其它方块文件已有的状态/广播辅助函数；
// 不改变这些方块原有的交互顺序。

// tryBedExplosion 处理非主世界使用床：原版 BedBlock.useWithoutItem 在
// 维度不允许睡觉时以床中心 5.0 爆炸，并带 createFire=true。gmcs 的通用
// explode 不带 createFire 参数，因此爆炸后按原版 Explosion.finalizeExplosion
// 的概率（1/3）在受爆炸影响、上方为空气且下方可支撑的位置补放火焰。
//
// 调用方负责只在非主世界调用；测试直接调用本函数验证爆炸与火焰逻辑。
func (s *Server) tryBedExplosion(w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	table, ok := registry.PlacementBeds[name]
	if !ok {
		return false
	}
	if _, _, ok := bedPartsOf(table, state); !ok {
		return false
	}
	centerX := float64(use.X) + 0.5
	centerY := float64(use.Y) + 0.5
	centerZ := float64(use.Z) + 0.5
	s.explode(dim, centerX, centerY, centerZ, 5, 5, "Bed", false)
	s.igniteBedExplosionFire(dim, w, use.X, use.Y, use.Z)
	return true
}

// igniteBedExplosionFire 复刻带 createFire 的爆炸收尾：在半径 5 的球形
// 范围内，对每个空气位置按 1/3 概率放火；只放在下方有碰撞形状的非流体
// 方块上（原版 BaseFireBlock.canSurvive 的近似）。
func (s *Server) igniteBedExplosionFire(dim world.Dimension, w *world.World, x, y, z int) {
	fireState, ok := registry.BlockStateIDs["minecraft:fire"]
	if !ok {
		return
	}
	const radius = 5
	for dx := -radius; dx <= radius; dx++ {
		for dy := -radius; dy <= radius; dy++ {
			for dz := -radius; dz <= radius; dz++ {
				if dx*dx+dy*dy+dz*dz > radius*radius {
					continue
				}
				bx, by, bz := x+dx, y+dy, z+dz
				if _, ok := world.SectionIndex(by); !ok {
					continue
				}
				if w.BlockAtNoLoad(bx, by, bz) != world.AirBlock {
					continue
				}
				below := w.BlockAtNoLoad(bx, by-1, bz)
				if below == world.AirBlock || isWaterState(below) || isLavaState(below) ||
					len(registry.BlockStateShape(below)) == 0 {
					continue
				}
				if randUnit(s) >= 1.0/3.0 {
					continue
				}
				if w.SetBlock(bx, by, bz, fireState) {
					s.broadcastBlockUpdate(dim, bx, by, bz, int32(fireState))
				}
			}
		}
	}
}

// toggleTrapdoorHand 处理徒手开合活板门：铁活板门只能由红石开合；通电
// 活板门保留 powered（原版 TrapDoorBlock.useWithoutItem 的 state.cycle(OPEN)
// 只切换 open 属性）。其它状态继续走既有的 toggleTrapdoor。
func (s *Server) toggleTrapdoorHand(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || !strings.HasSuffix(name, "_trapdoor") || name == "minecraft:iron_trapdoor" {
		return false
	}
	if next, opening, ok := poweredTrapdoorToggle(name, current); ok {
		if !w.SetBlock(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
		s.playTrapdoorSound(player.dimensionID(), [3]int{use.X, use.Y, use.Z}, name, opening)
		return true
	}
	return s.toggleTrapdoor(player, w, use, current)
}

// poweredTrapdoorToggle 返回通电活板门切换后的状态（保留 powered）。
func poweredTrapdoorToggle(name string, current uint16) (uint16, bool, bool) {
	closedPowered, ok := registry.PlacementTrapdoorsClosedPowered[name]
	if !ok {
		return 0, false, false
	}
	openPowered, ok := registry.PlacementTrapdoorsPowered[name]
	if !ok {
		return 0, false, false
	}
	for half := 0; half < 2; half++ {
		for facing := 0; facing < 4; facing++ {
			switch current {
			case closedPowered[half][facing]:
				return openPowered[half][facing], true, true
			case openPowered[half][facing]:
				return closedPowered[half][facing], false, true
			}
		}
	}
	return 0, false, false
}

// toggleFenceGateHand 处理手动开合栅栏门：原版 FenceGateBlock.useWithoutItem
// 只切换 open，powered 保持原值。既有的 toggleFenceGate 在通电状态下会
// 落到无电关闭状态，因此这里先处理 powered 状态，其余继续走旧路径。
func (s *Server) toggleFenceGateHand(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	openPowered, ok := registry.PlacementFenceGatesPowered[name]
	if !ok {
		return s.toggleFenceGate(player, w, use, current)
	}
	closedPowered, ok := registry.PlacementFenceGatesClosedPowered[name]
	if !ok {
		return s.toggleFenceGate(player, w, use, current)
	}
	for inWall := 0; inWall < 2; inWall++ {
		for facing := 0; facing < 4; facing++ {
			var next uint16
			var opening bool
			switch current {
			case openPowered[inWall][facing]:
				next, opening = closedPowered[inWall][facing], false
			case closedPowered[inWall][facing]:
				next, opening = openPowered[inWall][facing], true
			default:
				continue
			}
			if !w.SetBlock(use.X, use.Y, use.Z, next) {
				return false
			}
			s.broadcastBlockUpdate(player.dimensionID(), use.X, use.Y, use.Z, int32(next))
			s.playFenceGateSound(player.dimensionID(), [3]int{use.X, use.Y, use.Z}, opening)
			return true
		}
	}
	return s.toggleFenceGate(player, w, use, current)
}

// tryFillCauldronFromWaterBottle 实现水瓶向炼药锅补水：空锅或 level 1–2
// 的 water_cauldron 水位 +1，水瓶变为玻璃瓶；满锅不消耗（原版
// CauldronInteraction.WATER 的 water 药水分支）。
func (s *Server) tryFillCauldronFromWaterBottle(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player.sneaking {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.IsEmpty() {
		return false
	}
	heldName, ok := registry.ItemName(held.ItemID)
	if !ok || heldName != "minecraft:potion" {
		return false
	}
	// PotionID == 0 是药水物品的默认组件（水瓶）；显式写出的 water 药水
	// 使用注册表 ID + 1（与 buckets.go 的玻璃瓶取水一致）。
	if held.PotionID > 0 {
		waterID, ok := registry.PotionIDByName("minecraft:water")
		if !ok || held.PotionID != waterID+1 {
			return false
		}
	}
	state := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	level, ok := cauldronLevel(state)
	if !ok || level >= 3 {
		return false
	}
	next, ok := cauldronWaterState(level + 1)
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, next) {
		return false
	}
	dim := player.dimensionID()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.playBucketSound(dim, use.X, use.Y, use.Z, "minecraft:item.bottle.empty")
	if player.gameModeID() != uint8(config.GameModeCreative) {
		glassBottleID, err := registry.ItemID("minecraft:glass_bottle")
		if err != nil {
			return true
		}
		s.replaceHeldItemWithRemainder(player, glassBottleID)
	}
	return true
}

// tryPlacePowderSnowBucket 放置细雪桶：在点击面外侧的可替换位置放置
// minecraft:powder_snow 方块并退还空桶；创造模式保留细雪桶。
func (s *Server) tryPlacePowderSnowBucket(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn) bool {
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.IsEmpty() {
		return false
	}
	heldName, ok := registry.ItemName(held.ItemID)
	if !ok || heldName != powderSnowBucketItemName {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if !replaceableForPlacement(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	state, ok := registry.BlockStateIDs["minecraft:powder_snow"]
	if !ok || !w.SetBlock(x, y, z, state) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	s.updateFluidsAround(dim, x, y, z)
	s.playBucketSound(dim, x, y, z, "minecraft:item.bucket.empty_powder_snow")
	if player.gameModeID() == uint8(config.GameModeCreative) {
		return true
	}
	bucketID, err := registry.ItemID(bucketItemName)
	if err != nil {
		return true
	}
	s.replaceHeldItemWithRemainder(player, bucketID)
	return true
}

// tryUseCandleWaterloggedGuard 在既有 tryUseCandle 前拦截含水蜡烛：
// 原版 CandleBlock.canLight 要求 lit=false 且 waterlogged=false，打火石
// 在含水蜡烛上应返回 PASS，不能点燃。
func (s *Server) tryUseCandleWaterloggedGuard(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, props, ok := registry.StateProps(current)
	if ok {
		if _, isCandle := candleBlockNames[name]; isCandle && props["waterlogged"] == "true" {
			held := player.inventory.Get(player.selectedHotbarSlot())
			if heldName, ok := registry.ItemName(held.ItemID); ok && heldName == "minecraft:flint_and_steel" {
				return false
			}
		}
	}
	return s.tryUseCandle(player, w, use, current)
}

// tryUseFlowerPotBush 处理花盆与杜鹃类物品：物品名与 potted 方块名不是
// 简单加前缀（azalea → potted_azalea_bush），既有 tryUseFlowerPot 的
// 前缀推导因此会漏掉这两种植物。
func (s *Server) tryUseFlowerPotBush(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || name != "minecraft:flower_pot" || player.sneaking {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName, ok := registry.ItemName(held.ItemID)
	if !ok {
		return false
	}
	var pottedName string
	switch heldName {
	case "minecraft:azalea":
		pottedName = "minecraft:potted_azalea_bush"
	case "minecraft:flowering_azalea":
		pottedName = "minecraft:potted_flowering_azalea_bush"
	default:
		return false
	}
	state, ok := registry.BlockStateIDs[pottedName]
	if !ok || !w.SetBlock(use.X, use.Y, use.Z, state) {
		return false
	}
	dim := player.dimensionID()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(state))
	s.consumeHeldItem(player)
	return true
}

// refreshScaffoldingAround 在流体/支撑变化后重算六邻域脚手架：
// 原版 ScaffoldingBlock.updateShape 会同步 distance 与 bottom（下方为水），
// 桶放置流体时不会经过方块破坏路径，需要显式刷新。
func (s *Server) refreshScaffoldingAround(dim world.Dimension, w *world.World, pos [3]int) {
	for _, offset := range neighborOffsets6 {
		next := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
		state := w.BlockAtNoLoad(next[0], next[1], next[2])
		if blockNameOfState(state) != "minecraft:scaffolding" {
			continue
		}
		updated, ok := scaffoldingPlacementState(w, next[0], next[1], next[2])
		if !ok || updated == state {
			continue
		}
		if w.SetBlock(next[0], next[1], next[2], updated) {
			s.broadcastBlockUpdate(dim, next[0], next[1], next[2], int32(updated))
		}
	}
}

// wallSignPlacementSupported 报告墙式告示牌的依附面是否完整：原版
// WallSignBlock.canSurvive 要求依附方块朝向告示牌的面为完整面。
func wallSignPlacementSupported(w *world.World, use protocol.UseItemOn) bool {
	return fullBlockSupportAt(w, use.X, use.Y, use.Z)
}

// isWallSignBlockName 报告方块名是否为墙式告示牌（含悬挂告示牌）。
func isWallSignBlockName(name string) bool {
	return strings.HasSuffix(name, "_wall_sign") || strings.HasSuffix(name, "_wall_hanging_sign")
}

// ladderPlacementSupported 报告梯子的依附方块是否可支撑：LadderBlock 的
// facing 指向墙面（支撑格位于 facing 方向）。梯子不在
// registry.BlockPropertyStates 中，facing 直接由点击面推导。
func ladderPlacementSupported(w *world.World, x, y, z int, use protocol.UseItemOn) bool {
	if use.Direction < 2 || int(use.Direction) >= len(faceNames) {
		return false
	}
	facing := oppositeDir(faceNames[use.Direction])
	offset := blockFaceOffsets[directionIndex(facing)]
	return fullBlockSupportAt(w, x+offset[0], y+offset[1], z+offset[2])
}

// snowLayerSupportBelow 报告雪层下方是否有可支撑的完整顶面；原版
// SnowLayerBlock.canSurvive 允许下方同是雪层，或下方方块的顶面为完整面。
func snowLayerSupportBelow(w *world.World, x, y, z int) bool {
	below := w.BlockAtNoLoad(x, y-1, z)
	if name, ok := registry.BlockNameByState(below); ok && name == "minecraft:snow" {
		return true
	}
	return fullTopFaceSupport(below)
}

// fullTopFaceSupport 报告方块碰撞形状的最高面是否覆盖完整 16×16 顶面。
// 只检查最高层，避免把楼梯底板的完整面误当成可支撑顶面。
func fullTopFaceSupport(state uint16) bool {
	if state == world.AirBlock || isWaterState(state) || isLavaState(state) {
		return false
	}
	boxes := registry.BlockStateShape(state)
	maxY := uint8(0)
	for _, box := range boxes {
		if box.Y2 > maxY {
			maxY = box.Y2
		}
	}
	for _, box := range boxes {
		if box.Y2 == maxY && box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
			return true
		}
	}
	return false
}

// chestOpenBlocked 报告箱子正上方是否有导强充能方块（原版
// ChestBlock.isChestBlockedAt：上方 isRedstoneConductor 时无法打开）。
func (s *Server) chestOpenBlocked(w *world.World, x, y, z int) bool {
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	return s.conductorState(w.BlockAtNoLoad(x, y+1, z))
}

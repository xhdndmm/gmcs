//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// pieceWorldPos 将结构片段局部坐标 (lx, ly, lz) 按包围盒与朝向变换为世界坐标。
// 原版 StructurePiece.getWorldX / getWorldY / getWorldZ 的统一实现。
func pieceWorldPos(box fortBox, dir fortDir, lx, ly, lz int) (int, int, int) {
	wy := box.minY + ly
	switch dir {
	case fortNorth:
		return box.minX + lx, wy, box.maxZ - lz
	case fortSouth:
		return box.minX + lx, wy, box.minZ + lz
	case fortWest:
		return box.maxX - lz, wy, box.minZ + lx
	default: // fortEast
		return box.minX + lz, wy, box.minZ + lx
	}
}

// fillPieceBox 在片段局部包围盒 [x1..x2, y1..y2, z1..z2] 内填充外框 boundary 与内部 inside 方块；
// skipAir 为 true 时跳过原方块为空气的格子。
func fillPieceBox(
	x1, y1, z1, x2, y2, z2 int,
	boundary, inside SurfaceBlock,
	skipAir bool,
	getBlock func(x, y, z int) SurfaceBlock,
	placeBlock func(x, y, z int, block SurfaceBlock),
) {
	for y := y1; y <= y2; y++ {
		for x := x1; x <= x2; x++ {
			for z := z1; z <= z2; z++ {
				if skipAir && getBlock(x, y, z).IsAir() {
					continue
				}
				if y == y1 || y == y2 || x == x1 || x == x2 || z == z1 || z == z2 {
					placeBlock(x, y, z, boundary)
				} else {
					placeBlock(x, y, z, inside)
				}
			}
		}
	}
}

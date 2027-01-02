//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "math"

// 本文件复刻 1.21.11 Beardifier（eud）的密度偏移核心。结构在 NOISE 阶段
// 通过它把模板包围盒附近的 final_density 向上/向下推，形成 beard_thin、
// beard_box、bury 等地形贴合效果。当前的 adaptStructureTerrain 仍是生成后
// 近似；这里的纯计算实现用于逐项对拍和后续接入密度阶段。

const beardKernelRadius = 12
const beardKernelSize = beardKernelRadius * 2 // 24

// beardBox 是原版 BoundingBox（ffg）的整数包围盒，使用闭区间。
type beardBox struct {
	MinX, MinY, MinZ int
	MaxX, MaxY, MaxZ int
}

func pointBeardBox(x, y, z int) beardBox {
	return beardBox{MinX: x, MinY: y, MinZ: z, MaxX: x, MaxY: y, MaxZ: z}
}

func (b beardBox) empty() bool {
	return b.MaxX < b.MinX || b.MaxY < b.MinY || b.MaxZ < b.MinZ
}

func (b beardBox) contains(x, y, z int) bool {
	return x >= b.MinX && x <= b.MaxX &&
		y >= b.MinY && y <= b.MaxY &&
		z >= b.MinZ && z <= b.MaxZ
}

func satAddInt(a, b int) int {
	if b > 0 && a > math.MaxInt-b {
		return math.MaxInt
	}
	if b < 0 && a < math.MinInt-b {
		return math.MinInt
	}
	return a + b
}

func satSubInt(a, b int) int {
	if b > 0 && a < math.MinInt+b {
		return math.MinInt
	}
	if b < 0 && a > math.MaxInt+b {
		return math.MaxInt
	}
	return a - b
}

func (b beardBox) expand(amount int) beardBox {
	return beardBox{
		MinX: satSubInt(b.MinX, amount), MinY: satSubInt(b.MinY, amount), MinZ: satSubInt(b.MinZ, amount),
		MaxX: satAddInt(b.MaxX, amount), MaxY: satAddInt(b.MaxY, amount), MaxZ: satAddInt(b.MaxZ, amount),
	}
}

// beardRigid 对应原版 Beardifier.Rigid（eud$a）：
// 一个结构片段的包围盒、地形调整类型与地面高度差。
const (
	beardAdjNone uint8 = iota
	beardAdjBury
	beardAdjBeardThin
	beardAdjBeardBox
	beardAdjEncapsulate
)

func parseBeardAdjustment(name string) uint8 {
	switch name {
	case "minecraft:bury":
		return beardAdjBury
	case "minecraft:beard_thin":
		return beardAdjBeardThin
	case "minecraft:beard_box":
		return beardAdjBeardBox
	case "minecraft:encapsulate":
		return beardAdjEncapsulate
	default:
		return beardAdjNone
	}
}

type beardRigid struct {
	box               beardBox
	terrainAdjustment string
	groundLevelDelta  int
	adjKind           uint8
	groundY           int
}

// Beardifier 是原版 eud 的纯数据部分。底层结构片段（r 列表）也用
// beardBox 表示；它们只参与 *0.4 的 bury 贡献。
type Beardifier struct {
	rigids []beardRigid
	pieces []beardBox
	bounds beardBox
}

// NewBeardifier 按原版 eud.a 的输入构造 Beardifier。bounds 为所有片段
// 包围盒先取并集、再外扩 24 格；没有片段时返回 nil，等价原版 EMPTY。
//
// 注意不能逐个外扩后取并集：对于彼此相隔较远的片段，这样做会丢失外层
// 公共边界，导致区块边缘的 Beardifier 偏移被提前裁剪。
func NewBeardifier(rigids []beardRigid, pieces []beardBox) *Beardifier {
	if len(rigids) == 0 && len(pieces) == 0 {
		return nil
	}
	var activeRigids []beardRigid
	var bounds beardBox
	first := true
	for _, rigid := range rigids {
		if rigid.box.empty() {
			continue
		}
		box := rigid.box
		if first {
			bounds, first = box, false
		} else {
			bounds = unionBeardBox(bounds, box)
		}
		if kind := parseBeardAdjustment(rigid.terrainAdjustment); kind != beardAdjNone {
			if activeRigids == nil {
				activeRigids = make([]beardRigid, 0, len(rigids))
			}
			rigid.adjKind = kind
			rigid.groundY = rigid.box.MinY + rigid.groundLevelDelta
			activeRigids = append(activeRigids, rigid)
		}
	}
	hasEmptyPiece := false
	hasNonEmptyPiece := false
	for _, box := range pieces {
		if box.empty() {
			hasEmptyPiece = true
			continue
		}
		hasNonEmptyPiece = true
		if first {
			bounds, first = box, false
		} else {
			bounds = unionBeardBox(bounds, box)
		}
	}
	if first || (len(activeRigids) == 0 && !hasNonEmptyPiece) {
		return nil
	}
	activePieces := pieces
	if !hasNonEmptyPiece {
		activePieces = nil
	} else if hasEmptyPiece {
		activePieces = make([]beardBox, 0, len(pieces))
		for _, box := range pieces {
			if !box.empty() {
				activePieces = append(activePieces, box)
			}
		}
	}
	return &Beardifier{
		rigids: activeRigids,
		pieces: activePieces,
		bounds: bounds.expand(beardKernelRadius * 2),
	}
}

func unionBeardBox(a, b beardBox) beardBox {
	return beardBox{
		MinX: min(a.MinX, b.MinX), MinY: min(a.MinY, b.MinY), MinZ: min(a.MinZ, b.MinZ),
		MaxX: max(a.MaxX, b.MaxX), MaxY: max(a.MaxY, b.MaxY), MaxZ: max(a.MaxZ, b.MaxZ),
	}
}

// Offset 返回 (x,y,z) 处的密度偏移，等价原版 Beardifier.compute。
// 返回 0 表示该位置不受结构影响。
func (b *Beardifier) Offset(x, y, z int) float64 {
	if b == nil || !b.bounds.contains(x, y, z) {
		return 0
	}
	result := 0.0
	rigids := b.rigids
	for i := range rigids {
		rigid := &rigids[i]
		dx := max(0, max(rigid.box.MinX-x, x-rigid.box.MaxX))
		if dx >= beardKernelRadius {
			continue
		}
		dz := max(0, max(rigid.box.MinZ-z, z-rigid.box.MaxZ))
		if dz >= beardKernelRadius {
			continue
		}
		aboveGround := y - rigid.groundY
		switch rigid.adjKind {
		case beardAdjBury:
			if dx >= 6 || dz >= 6 || aboveGround <= -12 || aboveGround >= 12 {
				continue
			}
			result += beardBurialOffset(float64(dx), float64(aboveGround)/2, float64(dz))
		case beardAdjBeardThin:
			if aboveGround < -beardKernelRadius || aboveGround >= beardKernelRadius {
				continue
			}
			result += beardKernelOffset(dx, aboveGround, dz, aboveGround) * 0.8
		case beardAdjBeardBox:
			dy := max(0, max(rigid.groundY-y, y-rigid.box.MaxY))
			if dy >= beardKernelRadius {
				continue
			}
			result += beardKernelOffset(dx, dy, dz, aboveGround) * 0.8
		case beardAdjEncapsulate:
			dy := max(0, max(rigid.box.MinY-y, y-rigid.box.MaxY))
			if dy >= 12 {
				continue
			}
			result += beardBurialOffset(float64(dx)/2, float64(dy)/2, float64(dz)/2) * 0.8
		}
	}
	pieces := b.pieces
	for i := range pieces {
		piece := &pieces[i]
		dx := x - piece.MinX
		if dx < -beardKernelRadius || dx >= beardKernelRadius {
			continue
		}
		dz := z - piece.MinZ
		if dz < -beardKernelRadius || dz >= beardKernelRadius {
			continue
		}
		dy := y - piece.MinY
		if dy < -beardKernelRadius || dy >= beardKernelRadius {
			continue
		}
		result += beardKernelOffset(dx, dy, dz, dy) * 0.4
	}
	return result
}

// beardBurialOffset 对应 eud.a(double,double,double)：
// length = sqrt(x²+y²+z²)，再把 [0,6] 线性映射到 [1,0]。
func beardBurialOffset(x, y, z float64) float64 {
	length := math.Sqrt(x*x + y*y + z*z)
	return clampedMap(length, 0, 6, 1, 0)
}

// beardKernelOffset 对应 eud.a(int,int,int,int)。height 是用于计算
// 垂直衰减的距离；dy 是核函数查表使用的 y 偏移。两者在 beard_thin 中
// 相同，在 beard_box 中不同。
var beardKernelTable = func() [beardKernelSize * beardKernelSize * beardKernelSize]float32 {
	var table [beardKernelSize * beardKernelSize * beardKernelSize]float32
	for z := 0; z < beardKernelSize; z++ {
		dz := z - beardKernelRadius
		dz2 := float64(dz * dz)
		for x := 0; x < beardKernelSize; x++ {
			dx := x - beardKernelRadius
			dx2 := float64(dx * dx)
			base := (z*beardKernelSize + x) * beardKernelSize
			for y := 0; y < beardKernelSize; y++ {
				kernelY := float64(y-beardKernelRadius) + 0.5
				table[base+y] = float32(math.Exp(-(dx2 + kernelY*kernelY + dz2) / 16))
			}
		}
	}
	return table
}()

func beardKernelOffset(dx, dy, dz, height int) float64 {
	x := dx + beardKernelRadius
	y := dy + beardKernelRadius
	z := dz + beardKernelRadius
	if !beardKernelInRange(x) || !beardKernelInRange(y) || !beardKernelInRange(z) {
		return 0
	}
	idx := (z*beardKernelSize+x)*beardKernelSize + y
	d := float64(height) + 0.5
	kernel := float64(beardKernelTable[idx])
	factor := -d * invSqrtApprox((float64(dx*dx)+d*d+float64(dz*dz))/2) / 2
	return factor * kernel
}

func beardKernelInRange(v int) bool {
	return uint(v) < beardKernelSize
}

// invSqrtApprox 精确复刻 Mth.invsqrt(double)：位级初始猜测 + 一次牛顿迭代。
// Beardifier 的核函数使用该近似，而不是 math.Sqrt 的倒数。
func invSqrtApprox(value float64) float64 {
	if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	half := 0.5 * value
	bits := math.Float64bits(value)
	bits = 6910469410427058090 - (bits >> 1)
	estimate := math.Float64frombits(bits)
	return estimate * (1.5 - half*estimate*estimate)
}

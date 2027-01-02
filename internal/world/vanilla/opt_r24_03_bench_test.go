//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func BenchmarkR2403ImprovedNoise(b *testing.B) {
	n := NewImprovedNoise(NewXoroshiro(42))
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&127) * 0.137
		y := float64((i>>7)&63) * 0.213
		z := float64((i>>13)&127) * 0.179
		acc += n.Noise(x, y, z)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403ImprovedNoiseSmeared(b *testing.B) {
	n := NewImprovedNoise(NewXoroshiro(42))
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&127) * 0.137
		y := float64((i>>7)&63) * 0.213
		z := float64((i>>13)&127) * 0.179
		acc += n.NoiseSmeared(x, y, z, 0.25, 0.5)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403PerlinNoise(b *testing.B) {
	p := NewPerlinNoiseLegacy(NewXoroshiro(12345), -7, []float64{1, 1, 1, 0, 1, 1, 1})
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255) * 0.5
		y := float64((i>>8)&63) * 0.25
		z := float64((i>>14)&255) * 0.5
		acc += p.Value(x, y, z)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403NormalNoise(b *testing.B) {
	nn := NewNormalNoiseLegacy(NewXoroshiro(67890), -6, []float64{1, 0.5, 0.25, 1, 0.5})
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255) * 0.5
		y := float64((i>>8)&63) * 0.25
		z := float64((i>>14)&255) * 0.5
		acc += nn.Value(x, y, z)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403SimplexValue2D(b *testing.B) {
	s := newBiomeSimplexNoise(newLegacyRandom(1234))
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&511) * 0.125
		z := float64((i>>9)&511) * 0.125
		acc += s.Value2D(x, z)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403PerlinSimplexValue(b *testing.B) {
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&511) * 0.125
		z := float64((i>>9)&511) * 0.125
		acc += biomeFrozenTemperatureNoise.Value(x, z, false)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403DensityEval(b *testing.B) {
	nn := NewNormalNoiseLegacy(NewXoroshiro(999), -5, []float64{1, 1, 0.5})
	coord := &Node{Type: "minecraft:y_clamped_gradient", Kind: nodeYClampedGradient, FromY: -64, ToY: 256, FromValue: 1, ToValue: -1}
	noiseNode := &Node{Type: "minecraft:noise", Kind: nodeNoise, NoiseRef: nn, XZScale: 0.25, YScale: 0.25}
	interp := &Node{Type: "minecraft:interpolated", Kind: nodeInterpolated, GridSlot: 1, Children: []*Node{noiseNode}}
	spline := &Node{
		Type: "minecraft:spline",
		Kind: nodeSpline,
		Spline: &Spline{
			Coordinate: coord,
			Points: []SplinePoint{
				{Location: -1, Value: -0.5, Derivative: 0.2},
				{Location: -0.3, Value: 0.1, Derivative: 0.4},
				{Location: 0.2, Value: 0.35, Derivative: 0.1},
				{Location: 0.7, Value: 0.8, Derivative: 0.0},
				{Location: 1.0, Value: 1.0, Derivative: 0.0},
			},
		},
	}
	root := &Node{
		Type: "minecraft:clamp",
		Kind: nodeClamp,
		Min:  -1,
		Max:  1,
		Children: []*Node{
			{
				Type: "minecraft:add",
				Kind: nodeAdd,
				Children: []*Node{
					interp,
					spline,
				},
			},
		},
	}
	e := NewEvaluator(nil)
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i&4095 == 0 {
			e.ResetInterpolationCache()
		}
		acc += e.Evaluate(root, Context{
			X: (i & 15),
			Y: -64 + ((i >> 4) & 127),
			Z: ((i >> 11) & 15),
		})
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403SurfaceCompiledApply(b *testing.B) {
	stoneID := internBlock(SurfaceBlock{Name: "minecraft:stone"})
	deepslateID := internBlock(SurfaceBlock{Name: "minecraft:deepslate"})
	bedrockID := internBlock(SurfaceBlock{Name: "minecraft:bedrock"})
	grassID := internBlock(SurfaceBlock{Name: "minecraft:grass_block"})
	dirtID := internBlock(SurfaceBlock{Name: "minecraft:dirt"})
	nn := NewNormalNoiseLegacy(NewXoroshiro(77), -5, []float64{1, 1})
	absNeg64 := -64
	absNeg59 := -59
	abs0 := 0
	abs8 := 8
	rule := sequenceRule{
		rules: []surfaceRule{
			conditionRule{
				condition: verticalGradientCondition{
					randomName: "minecraft:bedrock_floor",
					trueAt:     verticalAnchor{absolute: &absNeg64},
					falseAt:    verticalAnchor{absolute: &absNeg59},
				},
				then: blockRule{stateID: bedrockID, hasID: true},
			},
			conditionRule{
				condition: abovePreliminarySurfaceCondition{},
				then: sequenceRule{
					rules: []surfaceRule{
						conditionRule{
							condition: stoneDepthCondition{offset: 0, addSurfaceDepth: false, secondaryDepthRange: 0, ceiling: false},
							then:      conditionRule{condition: waterCondition{offset: -1, surfaceDepthMultiplier: 0, addStoneDepth: false}, then: blockRule{stateID: grassID, hasID: true}},
						},
						conditionRule{
							condition: stoneDepthCondition{offset: 0, addSurfaceDepth: true, secondaryDepthRange: 0, ceiling: false},
							then:      blockRule{stateID: dirtID, hasID: true},
						},
					},
				},
			},
			conditionRule{
				condition: noiseThresholdCondition{noise: nn, minimum: -0.2, maximum: 0.2},
				then:      blockRule{stateID: stoneID, hasID: true},
			},
			conditionRule{
				condition: verticalGradientCondition{
					randomName: "minecraft:deepslate",
					trueAt:     verticalAnchor{absolute: &abs0},
					falseAt:    verticalAnchor{absolute: &abs8},
				},
				then: blockRule{stateID: deepslateID, hasID: true},
			},
		},
	}
	setting := NoiseSetting{MinY: -64, Height: 384}
	reg := &NoiseRegistry{
		factory: NewXoroshiro(111).ForkPositional(),
	}
	prog := compileSurfaceProgram(rule, setting, reg)
	ctx := &surfaceContext{
		noiseProgram:            prog,
		preliminarySurfaceLevel: 60,
		minSurfaceLevel:         3,
		stoneDepthBelow:         noStoneDepth,
	}
	var sink uint16
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		bx := (i >> 8) & 15
		bz := (i >> 12) & 15
		if i&255 == 0 {
			ctx.blockX = bx
			ctx.blockZ = bz
			ctx.noiseValidMask = 0
		}
		y := 70 - (i & 127)
		ctx.blockY = y
		ctx.stoneDepthAbove = (i & 127) + 1
		id, ok := prog.applyID(ctx, bx, y, bz)
		if ok {
			sink += id
		}
	}
	if sink == 65535 && b.N == 0 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2403BeardifierOffset(b *testing.B) {
	rigids := []beardRigid{
		{box: beardBox{MinX: 0, MinY: 60, MinZ: 0, MaxX: 8, MaxY: 68, MaxZ: 8}, terrainAdjustment: "minecraft:beard_thin", groundLevelDelta: 0},
		{box: beardBox{MinX: 10, MinY: 58, MinZ: 2, MaxX: 20, MaxY: 70, MaxZ: 14}, terrainAdjustment: "minecraft:beard_box", groundLevelDelta: 2},
		{box: beardBox{MinX: -12, MinY: 55, MinZ: -10, MaxX: -4, MaxY: 65, MaxZ: -2}, terrainAdjustment: "minecraft:bury", groundLevelDelta: 1},
		{box: beardBox{MinX: 4, MinY: 50, MinZ: -16, MaxX: 12, MaxY: 60, MaxZ: -8}, terrainAdjustment: "minecraft:encapsulate", groundLevelDelta: 0},
	}
	pieces := []beardBox{
		{MinX: 2, MinY: 62, MinZ: 4, MaxX: 6, MaxY: 66, MaxZ: 8},
		{MinX: 14, MinY: 60, MinZ: 6, MaxX: 18, MaxY: 64, MaxZ: 10},
		{MinX: -8, MinY: 58, MinZ: -6, MaxX: -4, MaxY: 62, MaxZ: -2},
	}
	bf := NewBeardifier(rigids, pieces)
	var acc float64
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := -20 + (i & 63)
		y := 32 + ((i >> 6) & 63)
		z := -20 + ((i >> 12) & 63)
		acc += bf.Offset(x, y, z)
	}
	if math.IsNaN(acc) {
		b.Fatal("unexpected NaN")
	}
}

func BenchmarkR2403LeafDistance(b *testing.B) {
	logID := internBlock(SurfaceBlock{Name: "minecraft:oak_log"})
	leafID := internBlock(SurfaceBlock{Name: "minecraft:oak_leaves", Properties: map[string]string{"distance": "7", "persistent": "false"}})

	chunk := NewGeneratedChunk(0, 0, -64, 384)
	logs := make([]featurePosition, 0, 8)
	leaves := make([]featurePosition, 0, 128)
	for y := 64; y < 70; y++ {
		pos := featurePosition{8, y, 8}
		chunk.SetBlockID(pos.x, pos.y, pos.z, logID)
		logs = append(logs, pos)
	}
	for dy := 0; dy <= 3; dy++ {
		r := 2
		if dy == 3 {
			r = 1
		}
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				if dx == 0 && dz == 0 && dy < 2 {
					continue
				}
				pos := featurePosition{8 + dx, 68 + dy, 8 + dz}
				leaves = append(leaves, pos)
			}
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, p := range leaves {
			chunk.SetBlockID(p.x, p.y, p.z, leafID)
		}
		finishTreePlacement(chunk, nil, logs, leaves, nil)
	}
}

func buildR2403BenchNBT() []byte {
	var buf bytes.Buffer
	writeStr := func(s string) {
		var lenBuf [2]byte
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(s)))
		buf.Write(lenBuf[:])
		buf.WriteString(s)
	}
	writeInt := func(v int32) {
		var b [4]byte
		binary.BigEndian.PutUint32(b[:], uint32(v))
		buf.Write(b[:])
	}
	// Root compound ""
	buf.WriteByte(nbtTagCompound)
	writeStr("")

	// size: list of 3 ints
	buf.WriteByte(nbtTagList)
	writeStr("size")
	buf.WriteByte(nbtTagInt)
	writeInt(3)
	writeInt(8)
	writeInt(8)
	writeInt(8)

	// palette: list of 16 compounds
	buf.WriteByte(nbtTagList)
	writeStr("palette")
	buf.WriteByte(nbtTagCompound)
	writeInt(16)
	for i := 0; i < 16; i++ {
		buf.WriteByte(nbtTagString)
		writeStr("Name")
		writeStr("minecraft:stone_bricks")
		buf.WriteByte(nbtTagCompound)
		writeStr("Properties")
		buf.WriteByte(nbtTagString)
		writeStr("facing")
		writeStr("north")
		buf.WriteByte(nbtTagEnd)
		buf.WriteByte(nbtTagEnd)
	}

	// blocks: list of 64 compounds
	buf.WriteByte(nbtTagList)
	writeStr("blocks")
	buf.WriteByte(nbtTagCompound)
	writeInt(64)
	for i := 0; i < 64; i++ {
		buf.WriteByte(nbtTagList)
		writeStr("pos")
		buf.WriteByte(nbtTagInt)
		writeInt(3)
		writeInt(int32(i & 7))
		writeInt(int32((i >> 3) & 7))
		writeInt(int32((i >> 6) & 7))
		buf.WriteByte(nbtTagInt)
		writeStr("state")
		writeInt(int32(i & 15))
		buf.WriteByte(nbtTagEnd)
	}

	// end root
	buf.WriteByte(nbtTagEnd)
	return buf.Bytes()
}

func BenchmarkR2403NBTDecode(b *testing.B) {
	raw := buildR2403BenchNBT()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		root, err := decodeNBT(raw)
		if err != nil || len(root) == 0 {
			b.Fatalf("decodeNBT failed: %v", err)
		}
	}
}

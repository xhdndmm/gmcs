//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// 本文件将地表规则树（surfaceRule / surfaceCondition）一次性编译为 16 字节紧凑线性字节码，
// 消除 BuildSurface 逐方块求值时的接口动态派发、sequenceRule/conditionRule 递归栈帧、
// notCondition 嵌套、VerticalAnchor 重复解析与 vertical_gradient 随机工厂锁/map 查找。
// 所有浮点表达式与条件短路顺序均与原解释器逐比特等价。

type surfaceOp uint8

const (
	opBlock surfaceOp = iota
	opBandlands
	opAbovePrelim
	opBiomeSingle
	opBiomeList
	opBiomeMap
	opHole
	opSteep
	opTemperature
	opNoiseThreshold
	opStoneDepth
	opWater
	opYAbove
	opVerticalGradient
)

const (
	sfNegate   uint8 = 1 << 0
	sfAddDepth uint8 = 1 << 1
	sfCeiling  uint8 = 1 << 2
)

// surfaceInstr 占 16 字节，每条 CPU 缓存行可容纳 4 条指令。
type surfaceInstr struct {
	op     surfaceOp
	flags  uint8
	auxIdx uint16 // opBlock 时为 stateID；其余为对应辅助表索引
	failPC int32  // 条件不满足时的跳转目标
	arg0   int32  // offset / anchorY / trueY
	arg1   int32  // secondaryDepthRange / surfaceDepthMultiplier / falseY
}

type compiledNoiseCond struct {
	noise   *NormalNoise
	minimum float64
	maximum float64
}

type compiledGradCond struct {
	legacy        bool
	xoroshiro     positionalRandomFactory
	legacyFactory legacyPositionalRandomFactory
}

type compiledSurfaceProgram struct {
	code         []surfaceInstr
	biomeSingles []string
	biomeLists   [][]string
	biomeMaps    []map[string]struct{}
	noises       []compiledNoiseCond
	grads        []compiledGradCond
}

func compileSurfaceProgram(root surfaceRule, setting NoiseSetting, reg *NoiseRegistry) *compiledSurfaceProgram {
	if root == nil {
		return nil
	}
	prog := &compiledSurfaceProgram{
		code: make([]surfaceInstr, 0, 128),
	}
	prog.emitRule(root, setting, reg)
	return prog
}

func (p *compiledSurfaceProgram) emitRule(r surfaceRule, setting NoiseSetting, reg *NoiseRegistry) {
	switch node := r.(type) {
	case blockRule:
		id := node.stateID
		if !node.hasID {
			id = internBlock(node.state)
		}
		p.code = append(p.code, surfaceInstr{
			op:     opBlock,
			auxIdx: id,
		})
	case bandlandsRule:
		p.code = append(p.code, surfaceInstr{
			op: opBandlands,
		})
	case sequenceRule:
		for _, child := range node.rules {
			p.emitRule(child, setting, reg)
		}
	case conditionRule:
		condPC := p.emitCond(node.condition, setting, reg)
		p.emitRule(node.then, setting, reg)
		p.code[condPC].failPC = int32(len(p.code))
	default:
		panic("vanilla: 未知的 surfaceRule 类型")
	}
}

func (p *compiledSurfaceProgram) emitCond(c surfaceCondition, setting NoiseSetting, reg *NoiseRegistry) int {
	var flags uint8
	for {
		nc, ok := c.(notCondition)
		if !ok {
			break
		}
		flags ^= sfNegate
		c = nc.inner
	}
	pc := len(p.code)
	switch cond := c.(type) {
	case abovePreliminarySurfaceCondition:
		p.code = append(p.code, surfaceInstr{op: opAbovePrelim, flags: flags})
	case biomeCondition:
		if cond.single != "" {
			idx := uint16(len(p.biomeSingles))
			p.biomeSingles = append(p.biomeSingles, cond.single)
			p.code = append(p.code, surfaceInstr{op: opBiomeSingle, flags: flags, auxIdx: idx})
		} else if cond.list != nil {
			idx := uint16(len(p.biomeLists))
			p.biomeLists = append(p.biomeLists, cond.list)
			p.code = append(p.code, surfaceInstr{op: opBiomeList, flags: flags, auxIdx: idx})
		} else {
			idx := uint16(len(p.biomeMaps))
			p.biomeMaps = append(p.biomeMaps, cond.names)
			p.code = append(p.code, surfaceInstr{op: opBiomeMap, flags: flags, auxIdx: idx})
		}
	case holeCondition:
		p.code = append(p.code, surfaceInstr{op: opHole, flags: flags})
	case steepCondition:
		p.code = append(p.code, surfaceInstr{op: opSteep, flags: flags})
	case temperatureCondition:
		p.code = append(p.code, surfaceInstr{op: opTemperature, flags: flags})
	case noiseThresholdCondition:
		idx := uint16(len(p.noises))
		p.noises = append(p.noises, compiledNoiseCond{
			noise:   cond.noise,
			minimum: cond.minimum,
			maximum: cond.maximum,
		})
		p.code = append(p.code, surfaceInstr{op: opNoiseThreshold, flags: flags, auxIdx: idx})
	case stoneDepthCondition:
		if cond.addSurfaceDepth {
			flags |= sfAddDepth
		}
		if cond.ceiling {
			flags |= sfCeiling
		}
		p.code = append(p.code, surfaceInstr{
			op:    opStoneDepth,
			flags: flags,
			arg0:  int32(cond.offset),
			arg1:  int32(cond.secondaryDepthRange),
		})
	case waterCondition:
		if cond.addStoneDepth {
			flags |= sfAddDepth
		}
		p.code = append(p.code, surfaceInstr{
			op:    opWater,
			flags: flags,
			arg0:  int32(cond.offset),
			arg1:  int32(cond.surfaceDepthMultiplier),
		})
	case yAboveCondition:
		if cond.addStoneDepth {
			flags |= sfAddDepth
		}
		p.code = append(p.code, surfaceInstr{
			op:    opYAbove,
			flags: flags,
			arg0:  int32(safeResolveAnchor(cond.anchor, setting.MinY, setting.Height)),
			arg1:  int32(cond.surfaceDepthMultiplier),
		})
	case verticalGradientCondition:
		gc := compiledGradCond{}
		if reg != nil {
			gc.legacy = reg.legacy
			if reg.legacy {
				gc.legacyFactory = reg.legacyFactory.FromHashOf(cond.randomName).ForkPositional()
			} else {
				gc.xoroshiro = reg.factory.FromHashOf(cond.randomName).ForkPositional()
			}
		}
		idx := uint16(len(p.grads))
		p.grads = append(p.grads, gc)
		p.code = append(p.code, surfaceInstr{
			op:     opVerticalGradient,
			flags:  flags,
			auxIdx: idx,
			arg0:   int32(safeResolveAnchor(cond.trueAt, setting.MinY, setting.Height)),
			arg1:   int32(safeResolveAnchor(cond.falseAt, setting.MinY, setting.Height)),
		})
	default:
		panic("vanilla: 未知的 surfaceCondition 类型")
	}
	return pc
}

func (p *compiledSurfaceProgram) applyID(c *surfaceContext, _, y, _ int) (uint16, bool) {
	if p == nil || c == nil {
		return 0, false
	}
	if c.noiseProgram != p {
		c.noiseProgram = p
		c.noiseValidMask = 0
	}
	code := p.code
	n := len(code)
	if n == 0 {
		return 0, false
	}
	bx, by, bz := c.blockX, c.blockY, c.blockZ
	stoneAbove := c.stoneDepthAbove
	minSurf := c.minSurfaceLevel
	var biome string
	var biomeLoaded bool
	for pc := uint(0); pc < uint(n); {
		ins := code[pc]
		var res bool
		switch ins.op {
		case opBlock:
			return ins.auxIdx, true
		case opBandlands:
			return c.bandIDAtY(y), true
		case opAbovePrelim:
			res = by >= c.preliminarySurfaceLevel
		case opBiomeSingle:
			if !biomeLoaded {
				biome = c.biome()
				biomeLoaded = true
			}
			res = biome == p.biomeSingles[ins.auxIdx]
		case opBiomeList:
			if !biomeLoaded {
				biome = c.biome()
				biomeLoaded = true
			}
			for _, name := range p.biomeLists[ins.auxIdx] {
				if biome == name {
					res = true
					break
				}
			}
		case opBiomeMap:
			if !biomeLoaded {
				biome = c.biome()
				biomeLoaded = true
			}
			_, res = p.biomeMaps[ins.auxIdx][biome]
		case opHole:
			res = minSurf <= 0
		case opSteep:
			res = c.steep()
		case opTemperature:
			res = c.coldEnoughToSnow()
		case opNoiseThreshold:
			if ins.auxIdx < 64 {
				bit := uint64(1) << ins.auxIdx
				if c.noiseValidMask&bit != 0 {
					res = c.noiseResultMask&bit != 0
				} else {
					nc := &p.noises[ins.auxIdx]
					val := nc.noise.Value(float64(bx), 0, float64(bz))
					res = val >= nc.minimum && val <= nc.maximum
					c.noiseValidMask |= bit
					if res {
						c.noiseResultMask |= bit
					} else {
						c.noiseResultMask &^= bit
					}
				}
			} else {
				nc := &p.noises[ins.auxIdx]
				val := nc.noise.Value(float64(bx), 0, float64(bz))
				res = val >= nc.minimum && val <= nc.maximum
			}
		case opStoneDepth:
			depth := stoneAbove
			if ins.flags&sfCeiling != 0 {
				depth = c.surfaceDepth
			}
			add := 0
			if ins.flags&sfAddDepth != 0 {
				add = minSurf
			}
			secondary := 0
			if ins.arg1 != 0 {
				secondary = int(lerpUnclamped(inverseLerp(c.secondaryDepth(), -1, 1),
					0, float64(ins.arg1)))
			}
			res = depth <= 1+int(ins.arg0)+add+secondary
		case opWater:
			if c.stoneDepthBelow == noStoneDepth {
				res = true
			} else {
				wy := by
				if ins.flags&sfAddDepth != 0 {
					wy += stoneAbove
				}
				res = wy >= c.stoneDepthBelow+int(ins.arg0)+minSurf*int(ins.arg1)
			}
		case opYAbove:
			yy := by
			if ins.flags&sfAddDepth != 0 {
				yy += stoneAbove
			}
			res = yy >= int(ins.arg0)+minSurf*int(ins.arg1)
		case opVerticalGradient:
			trueY := int(ins.arg0)
			falseY := int(ins.arg1)
			if by <= trueY {
				res = true
			} else if by >= falseY {
				res = false
			} else {
				chance := lerpUnclamped(inverseLerp(float64(by), float64(trueY), float64(falseY)), 1, 0)
				gc := &p.grads[ins.auxIdx]
				var rnd float32
				if gc.legacy {
					rnd = gc.legacyFactory.AtFloat(bx, by, bz)
				} else {
					rnd = gc.xoroshiro.AtFloat(bx, by, bz)
				}
				res = float64(rnd) < chance
			}
		}
		if res == (ins.flags&sfNegate != 0) {
			pc = uint(ins.failPC)
			continue
		}
		pc++
	}
	return 0, false
}

func safeResolveAnchor(a verticalAnchor, minY, height int) int {
	if a.absolute == nil && a.aboveBottom == nil && a.belowTop == nil {
		return 0
	}
	return a.resolveY(minY, height)
}

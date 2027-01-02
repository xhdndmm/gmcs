//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 光照引擎实现（区块级增量光照 + 网络 Light Data）。
//
// 与原版相比，这里使用 gmcs 紧凑的 nibble 数组与本地/跨区块 BFS：
//   - 天空光：从世界顶部向下按方块光衰减；透明方块不衰减，垂直直射不衰减，
//     水平/向上传播每格至少衰减 1；
//   - 方块光：发光方块作为 BFS 源，按目标方块不透明度衰减；
//   - 方块修改时从旧光照值执行移除 BFS，再从新光源/邻居重新传播；
//   - 光照数组按 section（4096 个值，2048 字节）保存，并生成区块包与
//     Light Update 包所需的边界 section。
//
// 注意：这里不是原版 LightEngine 的逐位复刻；方块状态的 lightEmission /
// lightBlock 已由官方 1.21.11 服务端逐状态导出（见 tools/vgoracle/BlockLight.java），
// 但异步调度、区块重发等运行时策略仍为简化实现。

const (
	lightMaxLevel       = 15
	lightSectionValues  = SectionVolume / 2 // 4096 个 nibble
	lightSectionsStored = SectionCount
)

// chunkLight 是一个区块的天空光/方块光 nibble 数组以及待发送的 section。
// 所有字段由 Chunk.lightMu 保护；数组按 section 连续存放。
type chunkLight struct {
	sky   []byte
	block []byte
	ready bool
	// settledRevision 是光照完成传播时的区块 revision。存取区块负载时只有
	// 与当前 revision 相同才写盘：方块修改与光照更新之间可能存在保存快照，
	// 这种情况下宁可下次加载重算，也不持久化过期光照。
	settledRevision uint64

	dirtySky   uint32
	dirtyBlock uint32
}

// lightProperty 是方块状态的光照属性。
type lightProperty struct {
	emission uint8
	opacity  uint8
}

// lightPropertyOf 返回方块状态的光照属性。数据表由 tools/genregistries 从
// 官方导出的快照生成，按状态 ID 直接下标访问，不做字符串/属性匹配。
func lightPropertyOf(state uint16) lightProperty {
	emission, block := registry.BlockLightAttributes(state)
	return lightProperty{emission: emission, opacity: block}
}

// lightIndex 返回方块在 nibble 数组中的字节下标与半字节位置。
func lightIndex(x, y, z int) (int, uint) {
	if y < WorldMinY || y >= WorldMinY+WorldHeight {
		return -1, 0
	}
	dy := y - WorldMinY
	sectionIndex := dy >> 4
	localY := dy & 15
	value := (localY << 8) | (z << 4) | x
	return sectionIndex*lightSectionValues + (value >> 1), uint(value & 1)
}

func lightAtArray(data []byte, x, y, z int, fallback uint8) uint8 {
	index, half := lightIndex(x, y, z)
	if index < 0 || index >= len(data) {
		return fallback
	}
	if half == 0 {
		return data[index] & 0x0F
	}
	return data[index] >> 4
}

func setLightArray(data []byte, x, y, z int, value uint8) {
	index, half := lightIndex(x, y, z)
	if index < 0 || index >= len(data) {
		return
	}
	value &= 0x0F
	if half == 0 {
		data[index] = data[index]&0xF0 | value
		return
	}
	data[index] = data[index]&0x0F | value<<4
}

// EnsureLight 保证区块拥有当前方块数据对应的光照数组。生成阶段或首次
// 编码时调用一次；之后方块修改走增量更新。
func (c *Chunk) EnsureLight() {
	c.lightOnce.Do(func() {
		c.computeLocalLight()
	})
}

var fullSkyLightSection = func() [lightSectionValues]byte {
	var b [lightSectionValues]byte
	for i := range b {
		b[i] = 0xFF
	}
	return b
}()

var localLightQueuePool = sync.Pool{
	New: func() any {
		q := make([]lightCell, 0, 1024)
		return &q
	},
}

func sectionHasOpaque(s *section) bool {
	if s == nil {
		return false
	}
	return s.storage.mayContainState(func(state uint16) bool {
		return lightPropertyOf(state).opacity > 0
	})
}

func sectionHasEmission(s *section) bool {
	if s == nil {
		return false
	}
	return s.storage.mayContainState(func(state uint16) bool {
		return lightPropertyOf(state).emission > 0
	})
}

// computeLocalLight 只使用当前区块的方块计算天空光/方块光。跨区块边界
// 的光照会在 World 的运行时更新路径中传播；新区块加载时先保证本地
// 光照正确，避免客户端收到全黑/全亮区块。
func (c *Chunk) computeLocalLight() {
	c.mu.RLock()
	defer c.mu.RUnlock()

	light := &chunkLight{
		sky:   make([]byte, lightSectionsStored*lightSectionValues),
		ready: true,
	}

	// 天空光按段自顶向下扫描（section-major，保证 st.storage 顺序读取与
	// 整字节成对写入 light.sky）。所有列归零且低于 maxOpaqueY 后立即终止。
	skyNeedsSpread := false
	maxOpaqueY := WorldMinY - 1
	if c.dim.HasSkyLight() {
		topOpaqueSec := -1
		for secIdx := SectionCount - 1; secIdx >= 0; secIdx-- {
			if sectionHasOpaque(c.sections[secIdx]) {
				topOpaqueSec = secIdx
				break
			}
			base := secIdx * lightSectionValues
			copy(light.sky[base:base+lightSectionValues], fullSkyLightSection[:])
		}
		if topOpaqueSec >= 0 {
			var colLevel [256]uint8
			for i := range colLevel {
				colLevel[i] = lightMaxLevel
			}
			activeCols := 256
			var palOpacity [256]uint8

			for secIdx := topOpaqueSec; secIdx >= 0; secIdx-- {
				secBaseY := WorldMinY + (secIdx << 4)
				if activeCols == 0 && secBaseY+SectionSize-1 <= maxOpaqueY {
					break
				}
				secByteBase := secIdx * lightSectionValues
				sec := c.sections[secIdx]
				if sec == nil {
					if activeCols == 0 {
						continue
					}
					if activeCols == 256 {
						allMax := true
						for i := 0; i < 256; i++ {
							if colLevel[i] != lightMaxLevel {
								allMax = false
								break
							}
						}
						if allMax {
							copy(light.sky[secByteBase:secByteBase+lightSectionValues], fullSkyLightSection[:])
							continue
						}
					}
					var layer [128]byte
					for z := 0; z < SectionSize; z++ {
						xzBase := z << 4
						rowOff := z << 3
						for x := 0; x < SectionSize; x += 2 {
							l0 := colLevel[xzBase|x]
							l1 := colLevel[xzBase|x|1]
							if (l0 > 0 && l0 < lightMaxLevel) || (l1 > 0 && l1 < lightMaxLevel) {
								skyNeedsSpread = true
							}
							layer[rowOff+(x>>1)] = l0 | (l1 << 4)
						}
					}
					for ly := 0; ly < SectionSize; ly++ {
						dstOff := secByteBase + (ly << 7)
						copy(light.sky[dstOff:dstOff+128], layer[:])
					}
					continue
				}

				st := &sec.storage
				if st.bits == 0 {
					opacity := lightPropertyOf(st.uniform).opacity
					if opacity > 0 && secBaseY+SectionSize-1 > maxOpaqueY {
						maxOpaqueY = secBaseY + SectionSize - 1
					}
					if activeCols == 0 {
						continue
					}
					if opacity == 0 {
						var layer [128]byte
						for z := 0; z < SectionSize; z++ {
							xzBase := z << 4
							rowOff := z << 3
							for x := 0; x < SectionSize; x += 2 {
								l0 := colLevel[xzBase|x]
								l1 := colLevel[xzBase|x|1]
								if (l0 > 0 && l0 < lightMaxLevel) || (l1 > 0 && l1 < lightMaxLevel) {
									skyNeedsSpread = true
								}
								layer[rowOff+(x>>1)] = l0 | (l1 << 4)
							}
						}
						for ly := 0; ly < SectionSize; ly++ {
							dstOff := secByteBase + (ly << 7)
							copy(light.sky[dstOff:dstOff+128], layer[:])
						}
						continue
					}
					if opacity >= lightMaxLevel {
						activeCols = 0
						clear(colLevel[:])
						continue
					}
					for ly := SectionSize - 1; ly >= 0; ly-- {
						if activeCols == 0 {
							break
						}
						dstOff := secByteBase + (ly << 7)
						for z := 0; z < SectionSize; z++ {
							xzBase := z << 4
							rowOff := dstOff + (z << 3)
							for x := 0; x < SectionSize; x += 2 {
								xz0 := xzBase | x
								xz1 := xz0 | 1
								l0 := colLevel[xz0]
								if l0 > 0 {
									if l0 <= opacity {
										l0 = 0
										activeCols--
									} else {
										l0 -= opacity
									}
									colLevel[xz0] = l0
								}
								l1 := colLevel[xz1]
								if l1 > 0 {
									if l1 <= opacity {
										l1 = 0
										activeCols--
									} else {
										l1 -= opacity
									}
									colLevel[xz1] = l1
								}
								if l0|l1 != 0 {
									light.sky[rowOff+(x>>1)] = l0 | (l1 << 4)
								}
							}
						}
					}
					continue
				}

				usePalette := st.palette != nil
				if usePalette {
					for pi, state := range st.palette {
						palOpacity[pi] = lightPropertyOf(state).opacity
					}
				}
				secMaxOpaque := maxOpaqueY
				bitsW := uint(st.bits)
				mask := uint64(1)<<bitsW - 1
				entriesPerWord := 64 / bitsW

				for ly := SectionSize - 1; ly >= 0; ly-- {
					y := secBaseY + ly
					if activeCols == 0 && y <= secMaxOpaque {
						break
					}
					yOff := ly << 8
					dstOff := secByteBase + (ly << 7)
					for z := 0; z < SectionSize; z++ {
						yzOff := yOff | (z << 4)
						xzBase := z << 4
						rowOff := dstOff + (z << 3)
						if usePalette {
							for x := 0; x < SectionSize; x += 2 {
								idx0 := yzOff | x
								pos0 := uint(idx0) * bitsW
								word := st.data[pos0>>6]
								shift0 := pos0 & 63
								op0 := palOpacity[int((word>>shift0)&mask)]
								if op0 > 0 && y > secMaxOpaque {
									secMaxOpaque = y
								}
								xz0 := xzBase | x
								l0 := colLevel[xz0]
								if op0 >= lightMaxLevel || l0 <= op0 {
									if l0 > 0 {
										activeCols--
										colLevel[xz0] = 0
									}
									l0 = 0
								} else {
									l0 -= op0
									colLevel[xz0] = l0
								}
								if op0 == 0 && l0 != lightMaxLevel {
									skyNeedsSpread = true
								}

								var op1 uint8
								if shift0+bitsW < 64 && entriesPerWord > 1 {
									op1 = palOpacity[int((word>>(shift0+bitsW))&mask)]
								} else {
									pos1 := pos0 + bitsW
									op1 = palOpacity[int((st.data[pos1>>6]>>(pos1&63))&mask)]
								}
								if op1 > 0 && y > secMaxOpaque {
									secMaxOpaque = y
								}
								xz1 := xz0 | 1
								l1 := colLevel[xz1]
								if op1 >= lightMaxLevel || l1 <= op1 {
									if l1 > 0 {
										activeCols--
										colLevel[xz1] = 0
									}
									l1 = 0
								} else {
									l1 -= op1
									colLevel[xz1] = l1
								}
								if op1 == 0 && l1 != lightMaxLevel {
									skyNeedsSpread = true
								}

								if l0|l1 != 0 {
									light.sky[rowOff+(x>>1)] = l0 | (l1 << 4)
								}
							}
						} else {
							for x := 0; x < SectionSize; x += 2 {
								op0 := lightPropertyOf(st.at(yzOff | x)).opacity
								if op0 > 0 && y > secMaxOpaque {
									secMaxOpaque = y
								}
								xz0 := xzBase | x
								l0 := colLevel[xz0]
								if op0 >= lightMaxLevel || l0 <= op0 {
									if l0 > 0 {
										activeCols--
										colLevel[xz0] = 0
									}
									l0 = 0
								} else {
									l0 -= op0
									colLevel[xz0] = l0
								}
								if op0 == 0 && l0 != lightMaxLevel {
									skyNeedsSpread = true
								}

								op1 := lightPropertyOf(st.at(yzOff | x | 1)).opacity
								if op1 > 0 && y > secMaxOpaque {
									secMaxOpaque = y
								}
								xz1 := xz0 | 1
								l1 := colLevel[xz1]
								if op1 >= lightMaxLevel || l1 <= op1 {
									if l1 > 0 {
										activeCols--
										colLevel[xz1] = 0
									}
									l1 = 0
								} else {
									l1 -= op1
									colLevel[xz1] = l1
								}
								if op1 == 0 && l1 != lightMaxLevel {
									skyNeedsSpread = true
								}

								if l0|l1 != 0 {
									light.sky[rowOff+(x>>1)] = l0 | (l1 << 4)
								}
							}
						}
					}
				}
				maxOpaqueY = secMaxOpaque
			}
		}
	}

	// 方块光源种子：先按段调色板预筛，无发光方块的段 O(1) 跳过全部 4096 格。
	qPtr := localLightQueuePool.Get().(*[]lightCell)
	queue := (*qPtr)[:0]
	defer func() {
		if cap(queue) <= 32768 {
			*qPtr = queue[:0]
			localLightQueuePool.Put(qPtr)
		}
	}()
	var palEmit [256]uint8
	for secIdx := 0; secIdx < SectionCount; secIdx++ {
		sec := c.sections[secIdx]
		if !sectionHasEmission(sec) {
			continue
		}
		baseDY := secIdx << 4
		secByteBase := secIdx * lightSectionValues
		st := &sec.storage
		if st.bits == 0 {
			emission := lightPropertyOf(st.uniform).emission
			if emission == 0 {
				continue
			}
			if light.block == nil {
				light.block = make([]byte, lightSectionsStored*lightSectionValues)
			}
			packed := emission | (emission << 4)
			for i := 0; i < lightSectionValues; i++ {
				light.block[secByteBase+i] = packed
			}
			for ly := 0; ly < SectionSize; ly++ {
				dy := baseDY + ly
				yEdge := ly == 0 || ly == SectionSize-1
				for z := 0; z < SectionSize; z++ {
					yzEdge := yEdge || z == 0 || z == SectionSize-1
					if yzEdge {
						for x := 0; x < SectionSize; x++ {
							queue = append(queue, packLightCell(x, dy, z, emission))
						}
					} else {
						queue = append(queue, packLightCell(0, dy, z, emission))
						queue = append(queue, packLightCell(SectionSize-1, dy, z, emission))
					}
				}
			}
			continue
		}
		usePalette := st.palette != nil
		if usePalette {
			for pi, state := range st.palette {
				palEmit[pi] = lightPropertyOf(state).emission
			}
		}
		bitsW := uint(st.bits)
		mask := uint64(1)<<bitsW - 1
		data := st.data
		for ly := 0; ly < SectionSize; ly++ {
			dy := baseDY + ly
			yOff := ly << 8
			byteYOff := secByteBase + (ly << 7)
			for z := 0; z < SectionSize; z++ {
				yzOff := yOff | (z << 4)
				rowOff := byteYOff + (z << 3)
				for x := 0; x < SectionSize; x++ {
					var emission uint8
					if usePalette {
						pos := uint(yzOff|x) * bitsW
						emission = palEmit[int((data[pos>>6]>>(pos&63))&mask)]
					} else {
						emission = lightPropertyOf(st.at(yzOff | x)).emission
					}
					if emission == 0 {
						continue
					}
					if light.block == nil {
						light.block = make([]byte, lightSectionsStored*lightSectionValues)
					}
					idx := rowOff + (x >> 1)
					if x&1 == 0 {
						light.block[idx] = light.block[idx]&0xF0 | emission
					} else {
						light.block[idx] = light.block[idx]&0x0F | (emission << 4)
					}
					queue = append(queue, packLightCell(x, dy, z, emission))
				}
			}
		}
	}
	if len(queue) > 0 {
		queue = c.localLightBFS(light.block, queue, false)
	}

	// 天空光水平传播：高于 maxOpaqueY+1 的所有格天空光均为 15 且透明，
	// 不可能提高任何邻居，直接截断扫描上界；整行为 0 或全 15 且邻域全 15 时跳过。
	if skyNeedsSpread && maxOpaqueY >= WorldMinY {
		queue = queue[:0]
		scanMaxDY := maxOpaqueY - WorldMinY + 1
		if scanMaxDY >= WorldHeight {
			scanMaxDY = WorldHeight - 1
		}
		const fullRowWord = uint64(0xFFFFFFFFFFFFFFFF)
		sky := light.sky
		for dy := 0; dy <= scanMaxDY; dy++ {
			secByteBase := (dy>>4)*lightSectionValues + ((dy & 15) << 7)
			for z := 0; z < SectionSize; z++ {
				rowOff := secByteBase + (z << 3)
				rowWord := binary.LittleEndian.Uint64(sky[rowOff:])
				if rowWord == 0 {
					continue
				}
				if rowWord == fullRowWord {
					if (z == 0 || binary.LittleEndian.Uint64(sky[rowOff-8:]) == fullRowWord) &&
						(z == SectionSize-1 || binary.LittleEndian.Uint64(sky[rowOff+8:]) == fullRowWord) {
						belowFull := dy == 0
						if !belowFull {
							bdy := dy - 1
							bOff := (bdy>>4)*lightSectionValues + ((bdy & 15) << 7) + (z << 3)
							belowFull = binary.LittleEndian.Uint64(sky[bOff:]) == fullRowWord
						}
						if belowFull {
							aboveFull := dy == WorldHeight-1
							if !aboveFull {
								ady := dy + 1
								aOff := (ady>>4)*lightSectionValues + ((ady & 15) << 7) + (z << 3)
								aboveFull = binary.LittleEndian.Uint64(sky[aOff:]) == fullRowWord
							}
							if aboveFull {
								continue
							}
						}
					}
				}
				for x := 0; x < SectionSize; x++ {
					level := uint8((rowWord >> (uint(x) << 2)) & 0x0F)
					if level == 0 {
						continue
					}
					if c.skyCanImproveDY(sky, x, dy, z, level) {
						queue = append(queue, packLightCell(x, dy, z, level))
					}
				}
			}
		}
		if len(queue) > 0 {
			queue = c.localLightBFS(sky, queue, true)
		}
	}

	light.settledRevision = c.revision
	c.lightMu.Lock()
	c.light = light
	c.lightMu.Unlock()
}

// lightCell 将局部坐标与光照等级压缩到 uint32：
// bits 0..3: x, 4..7: z, 8..16: dy (y-WorldMinY), 17..20: level。
type lightCell uint32

func packLightCell(x, dy, z int, level uint8) lightCell {
	return lightCell(x) | lightCell(z<<4) | lightCell(dy<<8) | lightCell(uint32(level)<<17)
}

var lightDirections = [6][3]int{
	{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1},
}

func lightCost(sky bool, dy int, targetOpacity uint8) uint8 {
	if sky && dy < 0 && targetOpacity == 0 {
		return 0
	}
	return 1 + targetOpacity
}

// skyCanImprove 判断某格当前天空光能否通过六邻域提高另一格（调用方持有 c.mu 读锁）。
func (c *Chunk) skyCanImprove(data []byte, x, y, z int, level uint8) bool {
	return c.skyCanImproveDY(data, x, y-WorldMinY, z, level)
}

func (c *Chunk) skyCanImproveDY(data []byte, x, dy, z int, level uint8) bool {
	for _, direction := range lightDirections {
		nx, ndy, nz := x+direction[0], dy+direction[1], z+direction[2]
		if uint(nx) >= SectionSize || uint(nz) >= SectionSize || uint(ndy) >= WorldHeight {
			continue
		}
		secIdx := ndy >> 4
		ly := ndy & 15
		idx := secIdx*lightSectionValues + (ly << 7) + (nz << 3) + (nx >> 1)
		var target uint8
		if nx&1 == 0 {
			target = data[idx] & 0x0F
		} else {
			target = data[idx] >> 4
		}
		if target >= level {
			continue
		}
		var opacity uint8
		if sec := c.sections[secIdx]; sec != nil {
			opacity = lightPropertyOf(sec.storage.at((ly << 8) | (nz << 4) | nx)).opacity
		}
		var cost uint8
		if direction[1] < 0 && opacity == 0 {
			cost = 0
		} else {
			cost = 1 + opacity
		}
		if level > cost && level-cost > target {
			return true
		}
	}
	return false
}

func (c *Chunk) localLightBFS(data []byte, queue []lightCell, sky bool) []lightCell {
	var secData [SectionCount][]uint64
	var secPal [SectionCount][]uint16
	var secBits [SectionCount]uint8
	var secMask [SectionCount]uint64
	var secUniOp [SectionCount]uint8
	var secPalOp [SectionCount][256]uint8
	var secPalOpReady [SectionCount]bool
	for i := 0; i < SectionCount; i++ {
		sec := c.sections[i]
		if sec == nil || sec.storage.allAir() || !sec.storage.validLayout() {
			continue
		}
		st := &sec.storage
		if st.bits == 0 {
			secUniOp[i] = lightPropertyOf(st.uniform).opacity
		} else {
			secBits[i] = st.bits
			secData[i] = st.data
			secPal[i] = st.palette
			secMask[i] = (uint64(1) << uint(st.bits)) - 1
		}
	}
	for head := 0; head < len(queue); head++ {
		cell := queue[head]
		cx := int(cell & 0x0F)
		cz := int((cell >> 4) & 0x0F)
		cdy := int((cell >> 8) & 0x1FF)
		level := uint8((cell >> 17) & 0x0F)
		for _, direction := range lightDirections {
			nx, ndy, nz := cx+direction[0], cdy+direction[1], cz+direction[2]
			if uint(nx) >= SectionSize || uint(nz) >= SectionSize || uint(ndy) >= WorldHeight {
				continue
			}
			secIdx := ndy >> 4
			ly := ndy & 15
			idx := secIdx*lightSectionValues + (ly << 7) + (nz << 3) + (nx >> 1)
			b := data[idx]
			var current uint8
			if nx&1 == 0 {
				current = b & 0x0F
			} else {
				current = b >> 4
			}
			// 预筛：即使 cost==0（天空向下），也不可能提高 >= level 的邻居；
			// 非向下或方块光 cost>=1，不可能提高 >= level-1 的邻居。
			if current >= level || ((!sky || direction[1] >= 0) && current+1 >= level) {
				continue
			}
			var opacity uint8
			if bitsW := secBits[secIdx]; bitsW == 0 {
				opacity = secUniOp[secIdx]
			} else {
				pos := uint((ly<<8)|(nz<<4)|nx) * uint(bitsW)
				raw := (secData[secIdx][pos>>6] >> (pos & 63)) & secMask[secIdx]
				if bitsW == 16 {
					opacity = lightPropertyOf(uint16(raw)).opacity
				} else {
					if !secPalOpReady[secIdx] {
						for pi, st := range secPal[secIdx] {
							secPalOp[secIdx][pi] = lightPropertyOf(st).opacity
						}
						secPalOpReady[secIdx] = true
					}
					opacity = secPalOp[secIdx][byte(raw)]
				}
			}
			var cost uint8
			if sky && direction[1] < 0 && opacity == 0 {
				cost = 0
			} else {
				cost = 1 + opacity
			}
			if level <= cost {
				continue
			}
			next := level - cost
			if next <= current {
				continue
			}
			if nx&1 == 0 {
				data[idx] = b&0xF0 | next
			} else {
				data[idx] = b&0x0F | (next << 4)
			}
			queue = append(queue, packLightCell(nx, ndy, nz, next))
		}
	}
	return queue
}

// lightValueLocked 读取区块内某格的光照；未计算时天空光默认为 15，
// 方块光默认为 0（保持旧版“初始全亮”的网络行为）。
func (c *Chunk) lightValueLocked(light *chunkLight, sky bool, x, y, z int) uint8 {
	if light == nil || !light.ready {
		if sky {
			return lightMaxLevel
		}
		return 0
	}
	data := light.block
	if sky {
		data = light.sky
	}
	return lightAtArray(data, x, y, z, 0)
}

// lightAt 返回区块内某格的光照（世界 Y 坐标）。
func (c *Chunk) lightAt(sky bool, x, y, z int) uint8 {
	c.lightMu.RLock()
	defer c.lightMu.RUnlock()
	return c.lightValueLocked(c.light, sky, x, y, z)
}

// setLight 更新区块内某格光照并标记所在 section 待发送。
func (c *Chunk) setLight(sky bool, x, y, z int, value uint8) bool {
	c.lightMu.Lock()
	defer c.lightMu.Unlock()
	if c.light == nil || !c.light.ready {
		return false
	}
	data := c.light.block
	if sky {
		data = c.light.sky
	} else if data == nil {
		data = make([]byte, lightSectionsStored*lightSectionValues)
		c.light.block = data
	}
	index, _ := lightIndex(x, y, z)
	if index < 0 || index >= len(data) {
		// 数据长度与 section 布局不一致时不能假装写入成功：否则光照 BFS
		// 会反复把同一格当作“已提高”而入队（实测可膨胀到上亿条）。
		return false
	}
	previous := lightAtArray(data, x, y, z, 0)
	if previous == value {
		return false
	}
	setLightArray(data, x, y, z, value)
	section, ok := SectionIndex(y)
	if ok {
		bit := uint32(1) << uint(section)
		if sky {
			c.light.dirtySky |= bit
		} else {
			c.light.dirtyBlock |= bit
		}
	}
	return true
}

// r1402SetLightIfGreater raises the light level at (x, y, z) to value only if value is
// strictly greater than the current level, avoiding a separate RLock/RUnlock + Lock/Unlock
// double-read on the hot propagation path.
func (c *Chunk) r1402SetLightIfGreater(sky bool, x, y, z int, value uint8) bool {
	dy := y - WorldMinY
	if uint(dy) >= WorldHeight {
		return false
	}
	section := dy >> 4
	localY := dy & 15
	v := (localY << 8) | (z << 4) | x
	index := section*lightSectionValues + (v >> 1)
	half := uint(v & 1)
	value &= 0x0F

	c.lightMu.RLock()
	light := c.light
	if light == nil || !light.ready {
		c.lightMu.RUnlock()
		return false
	}
	data := light.block
	if sky {
		data = light.sky
	}
	if data != nil {
		if index >= len(data) {
			c.lightMu.RUnlock()
			return false
		}
		var prev uint8
		if half == 0 {
			prev = data[index] & 0x0F
		} else {
			prev = data[index] >> 4
		}
		if value <= prev {
			c.lightMu.RUnlock()
			return false
		}
	}
	c.lightMu.RUnlock()

	c.lightMu.Lock()
	light = c.light
	if light == nil || !light.ready {
		c.lightMu.Unlock()
		return false
	}
	data = light.block
	if sky {
		data = light.sky
	} else if data == nil {
		data = make([]byte, lightSectionsStored*lightSectionValues)
		light.block = data
	}
	if index >= len(data) {
		c.lightMu.Unlock()
		return false
	}
	b := data[index]
	var prev uint8
	if half == 0 {
		prev = b & 0x0F
	} else {
		prev = b >> 4
	}
	if value <= prev {
		c.lightMu.Unlock()
		return false
	}
	if half == 0 {
		data[index] = b&0xF0 | value
	} else {
		data[index] = b&0x0F | (value << 4)
	}
	bit := uint32(1) << uint(section)
	if sky {
		light.dirtySky |= bit
	} else {
		light.dirtyBlock |= bit
	}
	c.lightMu.Unlock()
	return true
}

// HasPendingLight 报告区块是否仍有尚未编码发送的光照 section。
func (c *Chunk) HasPendingLight() bool {
	c.lightMu.RLock()
	defer c.lightMu.RUnlock()
	return c.light != nil && (c.light.dirtySky != 0 || c.light.dirtyBlock != 0)
}

// takeLightDirty 取出待发送的光照 section 集合并清空。返回按 section 排序。
func (c *Chunk) takeLightDirty() (sky, block []int) {
	c.lightMu.Lock()
	defer c.lightMu.Unlock()
	if c.light == nil {
		return nil, nil
	}
	sky = sortedLightSections(c.light.dirtySky)
	block = sortedLightSections(c.light.dirtyBlock)
	c.light.dirtySky = 0
	c.light.dirtyBlock = 0
	return sky, block
}

func sortedLightSections(mask uint32) []int {
	if mask == 0 {
		return nil
	}
	result := make([]int, 0, bits.OnesCount32(mask))
	for mask != 0 {
		section := bits.TrailingZeros32(mask)
		result = append(result, section)
		mask &= mask - 1
	}
	return result
}

// appendLightData 把当前区块的完整 Light Data 追加到区块数据包。
// 掩码/数组按协议顺序：Sky Light Mask、Block Light Mask、Empty Sky Mask、
// Empty Block Mask、天空光数组、方块光数组。边界 section（维度最低-1 与
// 最高）由本函数合成：下方全 0，上方天空光全 15。
func (c *Chunk) appendLightData(dst []byte) []byte {
	c.lightMu.RLock()
	defer c.lightMu.RUnlock()
	low, high := c.dim.SectionRange()
	var skyBuf [SectionCount + 2][]byte
	var blockBuf [SectionCount + 2][]byte
	skyArrays := skyBuf[:0]
	blockArrays := blockBuf[:0]
	var skyMask, emptySky, blockMask, emptyBlock uint64
	for slot := low - 1; slot <= high; slot++ {
		bit := slot - low + 1
		if bit < 0 || bit >= 64 {
			continue
		}
		skyData := c.lightSectionViewLocked(true, slot, low, high)
		if allZeroLight(skyData) {
			emptySky |= uint64(1) << uint(bit)
		} else {
			skyMask |= uint64(1) << uint(bit)
			skyArrays = append(skyArrays, skyData)
		}
		blockData := c.lightSectionViewLocked(false, slot, low, high)
		if allZeroLight(blockData) {
			emptyBlock |= uint64(1) << uint(bit)
		} else {
			blockMask |= uint64(1) << uint(bit)
			blockArrays = append(blockArrays, blockData)
		}
	}
	return appendLightFields(dst, skyMask, blockMask, emptySky, emptyBlock, skyArrays, blockArrays)
}

// appendLightUpdatePacket 把待发送的光照 section 编码为 Light Update 包。
// 没有待发送 section 时返回 nil。
func (c *Chunk) appendLightUpdatePacket(dst []byte) []byte {
	skySections, blockSections := c.takeLightDirty()
	if len(skySections) == 0 && len(blockSections) == 0 {
		return nil
	}
	c.lightMu.RLock()
	defer c.lightMu.RUnlock()
	low, high := c.dim.SectionRange()
	var skyBuf [SectionCount + 2][]byte
	var blockBuf [SectionCount + 2][]byte
	skyArrays := skyBuf[:0]
	blockArrays := blockBuf[:0]
	var skyMask, emptySky, blockMask, emptyBlock uint64
	for _, slot := range skySections {
		bit := slot - low + 1
		if bit < 0 || bit >= 64 {
			continue
		}
		data := c.lightSectionViewLocked(true, slot, low, high)
		if allZeroLight(data) {
			emptySky |= uint64(1) << uint(bit)
		} else {
			skyMask |= uint64(1) << uint(bit)
			skyArrays = append(skyArrays, data)
		}
	}
	for _, slot := range blockSections {
		bit := slot - low + 1
		if bit < 0 || bit >= 64 {
			continue
		}
		data := c.lightSectionViewLocked(false, slot, low, high)
		if allZeroLight(data) {
			emptyBlock |= uint64(1) << uint(bit)
		} else {
			blockMask |= uint64(1) << uint(bit)
			blockArrays = append(blockArrays, data)
		}
	}
	dst = protocol.AppendVarInt(dst, protocol.PlayPacketIDLightUpdate)
	dst = protocol.AppendVarInt(dst, int32(c.X))
	dst = protocol.AppendVarInt(dst, int32(c.Z))
	return appendLightFields(dst, skyMask, blockMask, emptySky, emptyBlock, skyArrays, blockArrays)
}

// lightSectionViewLocked 返回只读视图（零拷贝），调用方必须在消费完切片前保持持有 lightMu.RLock。
func (c *Chunk) lightSectionViewLocked(sky bool, slot, low, high int) []byte {
	if slot < low {
		return zeroLightSection
	}
	if slot >= high {
		if sky && c.dim.HasSkyLight() {
			return fullBrightSkyLight
		}
		return zeroLightSection
	}
	if c.light == nil || !c.light.ready {
		if sky && c.dim.HasSkyLight() {
			return fullBrightSkyLight
		}
		return zeroLightSection
	}
	source := c.light.block
	if sky {
		source = c.light.sky
	}
	start := slot * lightSectionValues
	if source == nil || start < 0 || start+lightSectionValues > len(source) {
		return zeroLightSection
	}
	return source[start : start+lightSectionValues]
}

// lightSectionLocked 返回指定绝对 section 的 nibble 数组。边界 section 返回
// 共享的零数组/全亮天空光数组；内部 section 返回副本。
func (c *Chunk) lightSectionLocked(sky bool, slot, low, high int) []byte {
	if slot < low {
		return zeroLightSection
	}
	if slot >= high {
		if sky && c.dim.HasSkyLight() {
			return fullBrightSkyLight
		}
		return zeroLightSection
	}
	if c.light == nil || !c.light.ready {
		if sky && c.dim.HasSkyLight() {
			return fullBrightSkyLight
		}
		return zeroLightSection
	}
	source := c.light.block
	if sky {
		source = c.light.sky
	}
	start := slot * lightSectionValues
	if source == nil || start < 0 || start+lightSectionValues > len(source) {
		return zeroLightSection
	}
	result := make([]byte, lightSectionValues)
	copy(result, source[start:start+lightSectionValues])
	return result
}

var zeroLightSection = make([]byte, lightSectionValues)

func allZeroLight(data []byte) bool {
	n := len(data)
	if n == 0 {
		return true
	}
	if n == lightSectionValues {
		if &data[0] == &zeroLightSection[0] {
			return true
		}
		if &data[0] == &fullBrightSkyLight[0] {
			return false
		}
	}
	i := 0
	for ; i+32 <= n; i += 32 {
		w := binary.LittleEndian.Uint64(data[i:]) |
			binary.LittleEndian.Uint64(data[i+8:]) |
			binary.LittleEndian.Uint64(data[i+16:]) |
			binary.LittleEndian.Uint64(data[i+24:])
		if w != 0 {
			return false
		}
	}
	for ; i+8 <= n; i += 8 {
		if binary.LittleEndian.Uint64(data[i:]) != 0 {
			return false
		}
	}
	for ; i < n; i++ {
		if data[i] != 0 {
			return false
		}
	}
	return true
}

func appendLightFields(dst []byte, skyMask, blockMask, emptySky, emptyBlock uint64, skyArrays, blockArrays [][]byte) []byte {
	dst = protocol.AppendVarInt(dst, 1)
	dst = protocol.AppendInt64(dst, int64(skyMask))
	dst = protocol.AppendVarInt(dst, 1)
	dst = protocol.AppendInt64(dst, int64(blockMask))
	dst = protocol.AppendVarInt(dst, 1)
	dst = protocol.AppendInt64(dst, int64(emptySky))
	dst = protocol.AppendVarInt(dst, 1)
	dst = protocol.AppendInt64(dst, int64(emptyBlock))
	dst = protocol.AppendVarInt(dst, int32(len(skyArrays)))
	for _, data := range skyArrays {
		dst = protocol.AppendVarInt(dst, int32(len(data)))
		dst = append(dst, data...)
	}
	dst = protocol.AppendVarInt(dst, int32(len(blockArrays)))
	for _, data := range blockArrays {
		dst = protocol.AppendVarInt(dst, int32(len(data)))
		dst = append(dst, data...)
	}
	return dst
}

// lightUpdater 在已加载区块之间执行增量光照移除/传播。
// 区块指针从 World.chunks 快照读取；区块被卸载时指针仍然有效，写入一个
// 已卸载区块的光照数组不会影响世界数据，下一次重新加载会重新计算。
type lightUpdater struct {
	w          *World
	cachePos   [4]ChunkPos
	cacheChunk [4]*Chunk
	// removeQueue 是待清除的旧光照单元（FIFO，保证按 BFS 层级由高到低清空，
	// 避免 LIFO 先弹出低亮度单元误把同层未清空的高亮度邻居当边界重播种）；
	// queue 是待传播的新光照单元（FIFO，queueHead 为下一个未处理位置）。
	removeQueue   []lightCellWorld
	removeHead    int
	queue         []lightCellWorld
	queueHead     int
	touchedInline [8]*Chunk
	touchedN      int
	touched       map[*Chunk]struct{}
}

func (u *lightUpdater) r1402MarkTouched(c *Chunk) {
	n := u.touchedN
	for i := 0; i < n; i++ {
		if u.touchedInline[i] == c {
			return
		}
	}
	if n < len(u.touchedInline) {
		u.touchedInline[n] = c
		u.touchedN = n + 1
		return
	}
	if u.touched == nil {
		u.touched = make(map[*Chunk]struct{}, 8)
	}
	u.touched[c] = struct{}{}
}

func (u *lightUpdater) r1402ForEachTouched(fn func(*Chunk)) {
	for i := 0; i < u.touchedN; i++ {
		fn(u.touchedInline[i])
	}
	for c := range u.touched {
		fn(c)
	}
}

type lightCellWorld struct {
	x, y, z int
	level   uint8
	sky     bool
}

// queuedLightUpdate 是一次待结算的方块光照属性变化（延迟模式）。
type queuedLightUpdate struct {
	x, y, z            int
	oldState, newState uint16
}

var lightUpdaterPool = sync.Pool{
	New: func() any {
		return &lightUpdater{}
	},
}

func acquireLightUpdater(w *World, pos ChunkPos, chunk *Chunk) *lightUpdater {
	u := lightUpdaterPool.Get().(*lightUpdater)
	u.w = w
	u.cacheChunk = [4]*Chunk{}
	slot := (pos.X & 1) | ((pos.Z & 1) << 1)
	u.cachePos[slot] = pos
	u.cacheChunk[slot] = chunk
	u.removeQueue = u.removeQueue[:0]
	u.removeHead = 0
	u.queue = u.queue[:0]
	u.queueHead = 0
	u.touchedN = 0
	if len(u.touched) > 0 {
		clear(u.touched)
	}
	return u
}

func releaseLightUpdater(u *lightUpdater) {
	if u == nil {
		return
	}
	u.w = nil
	u.cacheChunk = [4]*Chunk{}
	u.cachePos = [4]ChunkPos{}
	if cap(u.removeQueue) > 32768 {
		u.removeQueue = nil
	} else {
		u.removeQueue = u.removeQueue[:0]
	}
	u.removeHead = 0
	if cap(u.queue) > 32768 {
		u.queue = nil
	} else {
		u.queue = u.queue[:0]
	}
	u.queueHead = 0
	for i := 0; i < u.touchedN; i++ {
		u.touchedInline[i] = nil
	}
	u.touchedN = 0
	if len(u.touched) > 0 {
		clear(u.touched)
	}
	lightUpdaterPool.Put(u)
}

// prepareLightUpdate 为一次方块变化构造增量 updater；没有光照影响或所在
// 区块未加载时返回 nil。updater 尚未执行任何 BFS，由 step 按预算推进。
func (w *World) prepareLightUpdate(x, y, z int, oldState, newState uint16) *lightUpdater {
	if w == nil || oldState == newState {
		return nil
	}
	if _, valid := SectionIndex(y); !valid {
		return nil
	}
	oldProps := lightPropertyOf(oldState)
	newProps := lightPropertyOf(newState)
	if oldProps.opacity == newProps.opacity && oldProps.emission == newProps.emission {
		// 红石/门/活板门等状态变化通常不改变遮光与发光属性；没有
		// 光照影响时不能进入 BFS（否则高频红石更新会产生大量无谓工作）。
		return nil
	}
	opacityChanged := oldProps.opacity != newProps.opacity
	emissionChanged := oldProps.emission != newProps.emission
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	w.mu.RLock()
	chunk := w.chunks[pos]
	w.mu.RUnlock()
	if chunk == nil {
		return nil
	}
	chunk.EnsureLight()

	updater := acquireLightUpdater(w, pos, chunk)
	for _, sky := range [2]bool{true, false} {
		if sky && !opacityChanged {
			continue // 只有发光属性变化时不会改变天空光
		}
		if !sky && !opacityChanged && !emissionChanged {
			continue
		}
		oldLevel := chunk.lightAt(sky, x&15, y, z&15)
		if oldLevel > 0 {
			// 移除 BFS 延后到 step 中执行，避免单次方块变化在 Tick 内
			// 同步扫完整片受影响的区域。
			updater.removeQueue = append(updater.removeQueue,
				lightCellWorld{x: x, y: y, z: z, level: oldLevel, sky: sky})
		}
		if !sky {
			if emission := newProps.emission; emission > 0 {
				updater.seed(x, y, z, emission, false)
			}
		}
		if oldLevel == 0 {
			// 没有移除 BFS 时直接播种六个邻居，覆盖方块变得更透明后
			// 邻居光进入本格的情况。有移除时边界会在 removeCell 中播种。
			for _, direction := range lightDirections {
				nx, ny, nz := x+direction[0], y+direction[1], z+direction[2]
				if level := updater.lightAt(nx, ny, nz, sky); level > 0 {
					updater.seed(nx, ny, nz, level, sky)
				}
			}
		}
	}
	return updater
}

func (w *World) finalizeLightUpdate(updater *lightUpdater) {
	updater.r1402ForEachTouched(func(touched *Chunk) {
		touched.touchLightRevision()
		touched.markLightSettled()
	})
}

const (
	maxSyncLightStepBudget  = 16384
	maxPendingLightUpdaters = 64
)

func (w *World) enqueuePendingLightUpdater(updater *lightUpdater) {
	w.lightQueueMu.Lock()
	if w.activeLight == nil {
		w.activeLight = updater
		w.lightQueueMu.Unlock()
		return
	}
	if len(w.pendingLightUpdaters) < maxPendingLightUpdaters {
		w.pendingLightUpdaters = append(w.pendingLightUpdaters, updater)
		w.lightQueueMu.Unlock()
		return
	}
	if w.dirtyLightChunk == nil {
		w.dirtyLightChunk = make(map[ChunkPos]struct{})
	}
	updater.r1402ForEachTouched(func(touched *Chunk) {
		w.dirtyLightChunk[ChunkPos{X: touched.X, Z: touched.Z}] = struct{}{}
	})
	w.lightQueueMu.Unlock()
	releaseLightUpdater(updater)
}

func (w *World) updateLight(x, y, z int, oldState, newState uint16) {
	updater := w.prepareLightUpdate(x, y, z, oldState, newState)
	if updater == nil {
		return
	}
	updater.stepBudget(maxSyncLightStepBudget)
	if updater.done() {
		w.finalizeLightUpdate(updater)
		releaseLightUpdater(updater)
		return
	}
	w.enqueuePendingLightUpdater(updater)
}

// ProcessLightUpdates 按预算推进延迟光照队列，返回本批完成光照变更的区块。
// 每次最多处理约 budget 个 BFS 单元格（方块更新与传播格均计数）；剩余工作
// 保留到下一次调用，避免爆炸/填充等大范围修改在单 tick 内阻塞。
func (w *World) ProcessLightUpdates(budget int) []ChunkPos {
	if budget <= 0 {
		return nil
	}
	var finished []ChunkPos
	for budget > 0 {
		w.lightQueueMu.Lock()
		if w.activeLight == nil {
			if len(w.pendingLightUpdaters) > 0 {
				w.activeLight = w.pendingLightUpdaters[0]
				w.pendingLightUpdaters[0] = nil
				w.pendingLightUpdaters = w.pendingLightUpdaters[1:]
				if len(w.pendingLightUpdaters) == 0 {
					w.pendingLightUpdaters = nil
				}
			} else {
				if w.lightQueueHead >= len(w.lightQueue) {
					w.lightQueue = w.lightQueue[:0]
					w.lightQueueHead = 0
					clear(w.lightQueueIndex)
					w.lightQueueMu.Unlock()
					break
				}
				event := w.lightQueue[w.lightQueueHead]
				w.lightQueueHead++
				delete(w.lightQueueIndex, [3]int{event.x, event.y, event.z})
				if w.lightQueueHead >= 64 && w.lightQueueHead*2 >= len(w.lightQueue) {
					w.lightQueue = append(w.lightQueue[:0], w.lightQueue[w.lightQueueHead:]...)
					w.lightQueueHead = 0
					clear(w.lightQueueIndex)
					for i, item := range w.lightQueue {
						w.lightQueueIndex[[3]int{item.x, item.y, item.z}] = i
					}
				}
				updater := w.prepareLightUpdate(event.x, event.y, event.z, event.oldState, event.newState)
				if updater == nil {
					w.lightQueueMu.Unlock()
					continue
				}
				w.activeLight = updater
			}
		}
		updater := w.activeLight
		w.lightQueueMu.Unlock()

		used := updater.stepBudget(budget)
		budget -= used
		if used == 0 {
			// 未消耗预算却未完成只可能是空队列（不应发生），防御性退出。
			w.lightQueueMu.Lock()
			w.activeLight = nil
			w.lightQueueMu.Unlock()
			releaseLightUpdater(updater)
			continue
		}
		w.lightQueueMu.Lock()
		if updater.done() {
			w.activeLight = nil
			if w.dirtyLightChunk == nil {
				w.dirtyLightChunk = make(map[ChunkPos]struct{})
			}
			updater.r1402ForEachTouched(func(touched *Chunk) {
				pos := ChunkPos{X: touched.X, Z: touched.Z}
				w.dirtyLightChunk[pos] = struct{}{}
			})
			w.lightQueueMu.Unlock()
			w.finalizeLightUpdate(updater)
			releaseLightUpdater(updater)
			continue
		}
		w.lightQueueMu.Unlock()
	}
	w.lightQueueMu.Lock()
	for pos := range w.dirtyLightChunk {
		finished = append(finished, pos)
		delete(w.dirtyLightChunk, pos)
	}
	w.lightQueueMu.Unlock()
	return finished
}

// PendingLightUpdates 返回延迟光照队列中尚未完成的方块变化数（诊断/测试）。
func (w *World) PendingLightUpdates() int {
	w.lightQueueMu.Lock()
	defer w.lightQueueMu.Unlock()
	pending := len(w.lightQueue) - w.lightQueueHead + len(w.pendingLightUpdaters)
	if w.activeLight != nil && !w.activeLight.done() {
		pending++
	}
	if pending < 0 {
		pending = 0
	}
	return pending
}

func (u *lightUpdater) chunkAt(x, z int) *Chunk {
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	slot := (pos.X & 1) | ((pos.Z & 1) << 1)
	if chunk := u.cacheChunk[slot]; chunk != nil && u.cachePos[slot] == pos {
		return chunk
	}
	u.w.mu.RLock()
	chunk := u.w.chunks[pos]
	u.w.mu.RUnlock()
	// 不在这里调用 EnsureLight：区块可能刚发布、本地光照还在加载 worker
	// 计算，同步补算会把整个邻域的光照成本拖进 Tick 线程。未就绪区块的
	// setLight 会安全返回 false，等 seedChunkBoundaryLight 完成后再传播。
	u.cachePos[slot] = pos
	u.cacheChunk[slot] = chunk
	return chunk
}

func (u *lightUpdater) blockAt(x, y, z int) uint16 {
	chunk := u.chunkAt(x, z)
	if chunk == nil {
		return AirBlock
	}
	return chunk.BlockStateAt(x&15, y, z&15)
}

func (u *lightUpdater) lightAt(x, y, z int, sky bool) uint8 {
	chunk := u.chunkAt(x, z)
	if chunk == nil {
		return 0
	}
	return chunk.lightAt(sky, x&15, y, z&15)
}

func (u *lightUpdater) setLight(x, y, z int, level uint8, sky bool) bool {
	chunk := u.chunkAt(x, z)
	if chunk == nil {
		return false
	}
	if !chunk.setLight(sky, x&15, y, z&15, level) {
		return false
	}
	u.r1402MarkTouched(chunk)
	return true
}

// seed 即使目标当前已经有相同光照也入队，用于移除后从边界重新传播。
func (u *lightUpdater) seed(x, y, z int, level uint8, sky bool) {
	if level == 0 {
		return
	}
	chunk := u.chunkAt(x, z)
	if chunk == nil {
		return
	}
	lx, lz := x&15, z&15
	if chunk.r1402SetLightIfGreater(sky, lx, y, lz, level) {
		u.r1402MarkTouched(chunk)
	}
	u.queue = append(u.queue, lightCellWorld{x: x, y: y, z: z, level: level, sky: sky})
}

func (c *Chunk) r2008OpacityAtLocked(lx, dy, lz int) uint8 {
	s := c.sections[dy>>4]
	if s == nil {
		return 0
	}
	return lightPropertyOf(s.storage.at(((dy & 15) << 8) | (lz << 4) | lx)).opacity
}

// removeCell 处理一个待清除的旧光照单元，并把相邻的移除/边界重播种
// 单元压入对应队列。每个调用消耗 1 个预算单位。
func (u *lightUpdater) removeCell(cell lightCellWorld) {
	sky := cell.sky
	selfChunk := u.chunkAt(cell.x, cell.z)
	if selfChunk == nil {
		return
	}
	clx, clz := cell.x&15, cell.z&15
	cdy := cell.y - WorldMinY
	if clx > 0 && clx < SectionSize-1 && clz > 0 && clz < SectionSize-1 && uint(cdy) < WorldHeight {
		selfChunk.mu.RLock()
		selfChunk.lightMu.Lock()
		light := selfChunk.light
		if light == nil || !light.ready {
			selfChunk.lightMu.Unlock()
			selfChunk.mu.RUnlock()
			return
		}
		data := light.block
		if sky {
			data = light.sky
		} else if data == nil {
			data = make([]byte, lightSectionsStored*lightSectionValues)
			light.block = data
		}
		sec := cdy >> 4
		v := ((cdy & 15) << 8) | (clz << 4) | clx
		idx := sec*lightSectionValues + (v >> 1)
		if idx >= len(data) {
			selfChunk.lightMu.Unlock()
			selfChunk.mu.RUnlock()
			return
		}
		b := data[idx]
		half := uint(v & 1)
		var prev uint8
		if half == 0 {
			prev = b & 0x0F
		} else {
			prev = b >> 4
		}
		if prev == 0 {
			selfChunk.lightMu.Unlock()
			selfChunk.mu.RUnlock()
			return
		}
		if half == 0 {
			data[idx] = b & 0xF0
		} else {
			data[idx] = b & 0x0F
		}
		bit := uint32(1) << uint(sec)
		if sky {
			light.dirtySky |= bit
		} else {
			light.dirtyBlock |= bit
		}
		for _, direction := range lightDirections {
			nx, ny, nz := cell.x+direction[0], cell.y+direction[1], cell.z+direction[2]
			ndy := ny - WorldMinY
			if uint(ndy) >= WorldHeight {
				continue
			}
			lx, lz := clx+direction[0], clz+direction[2]
			nsec := ndy >> 4
			nv := ((ndy & 15) << 8) | (lz << 4) | lx
			nidx := nsec*lightSectionValues + (nv >> 1)
			if nidx >= len(data) {
				continue
			}
			var neighbor uint8
			if nv&1 == 0 {
				neighbor = data[nidx] & 0x0F
			} else {
				neighbor = data[nidx] >> 4
			}
			if neighbor == 0 {
				continue
			}
			remove := neighbor < cell.level
			if !remove && sky && direction[1] < 0 && neighbor == cell.level {
				if selfChunk.r2008OpacityAtLocked(lx, ndy, lz) == 0 {
					remove = true
				}
			}
			if remove {
				u.removeQueue = append(u.removeQueue, lightCellWorld{x: nx, y: ny, z: nz, level: neighbor, sky: sky})
			} else {
				u.queue = append(u.queue, lightCellWorld{x: nx, y: ny, z: nz, level: neighbor, sky: sky})
			}
		}
		selfChunk.lightMu.Unlock()
		selfChunk.mu.RUnlock()
		u.r1402MarkTouched(selfChunk)
		return
	}
	if !selfChunk.setLight(sky, clx, cell.y, clz, 0) {
		return
	}
	u.r1402MarkTouched(selfChunk)
	for _, direction := range lightDirections {
		nx, ny, nz := cell.x+direction[0], cell.y+direction[1], cell.z+direction[2]
		if uint(ny-WorldMinY) >= WorldHeight {
			continue
		}
		chunk := u.chunkAt(nx, nz)
		if chunk == nil {
			continue
		}
		lx, lz := nx&15, nz&15
		neighbor := chunk.lightAt(sky, lx, ny, lz)
		if neighbor == 0 {
			continue
		}
		remove := neighbor < cell.level
		if !remove && sky && direction[1] < 0 && neighbor == cell.level {
			// 天空光向下穿过透明方块时不衰减，移除时必须继续清空
			// 下方同值的光，否则放置屋顶后地下仍保持全亮。
			if lightPropertyOf(chunk.BlockStateAt(lx, ny, lz)).opacity == 0 {
				remove = true
			}
		}
		if remove {
			u.removeQueue = append(u.removeQueue, lightCellWorld{x: nx, y: ny, z: nz, level: neighbor, sky: sky})
		} else {
			u.queue = append(u.queue, lightCellWorld{x: nx, y: ny, z: nz, level: neighbor, sky: sky})
		}
	}
}

// propagateCell 处理一个待传播的新光照单元。
func (u *lightUpdater) propagateCell(cell lightCellWorld) {
	sky := cell.sky
	level := cell.level
	clx, clz := cell.x&15, cell.z&15
	if clx > 0 && clx < SectionSize-1 && clz > 0 && clz < SectionSize-1 {
		selfChunk := u.chunkAt(cell.x, cell.z)
		if selfChunk == nil {
			return
		}
		selfChunk.mu.RLock()
		selfChunk.lightMu.Lock()
		light := selfChunk.light
		if light == nil || !light.ready {
			selfChunk.lightMu.Unlock()
			selfChunk.mu.RUnlock()
			return
		}
		data := light.block
		if sky {
			data = light.sky
		} else if data == nil {
			data = make([]byte, lightSectionsStored*lightSectionValues)
			light.block = data
		}
		var dirtyMask uint32
		for _, direction := range lightDirections {
			dyDir := direction[1]
			if level <= 1 && (!sky || dyDir >= 0) {
				continue
			}
			nx, ny, nz := cell.x+direction[0], cell.y+dyDir, cell.z+direction[2]
			ndy := ny - WorldMinY
			if uint(ndy) >= WorldHeight {
				continue
			}
			lx, lz := clx+direction[0], clz+direction[2]
			nsec := ndy >> 4
			nv := ((ndy & 15) << 8) | (lz << 4) | lx
			nidx := nsec*lightSectionValues + (nv >> 1)
			if nidx >= len(data) {
				continue
			}
			b := data[nidx]
			var prev uint8
			if nv&1 == 0 {
				prev = b & 0x0F
			} else {
				prev = b >> 4
			}
			if prev >= level || ((!sky || dyDir >= 0) && prev+1 >= level) {
				continue
			}
			opacity := selfChunk.r2008OpacityAtLocked(lx, ndy, lz)
			cost := lightCost(sky, dyDir, opacity)
			if level <= cost {
				continue
			}
			next := level - cost
			if next <= prev {
				continue
			}
			if nv&1 == 0 {
				data[nidx] = b&0xF0 | next
			} else {
				data[nidx] = b&0x0F | (next << 4)
			}
			dirtyMask |= uint32(1) << uint(nsec)
			u.queue = append(u.queue, lightCellWorld{x: nx, y: ny, z: nz, level: next, sky: sky})
		}
		if dirtyMask != 0 {
			if sky {
				light.dirtySky |= dirtyMask
			} else {
				light.dirtyBlock |= dirtyMask
			}
		}
		selfChunk.lightMu.Unlock()
		selfChunk.mu.RUnlock()
		if dirtyMask != 0 {
			u.r1402MarkTouched(selfChunk)
		}
		return
	}
	for _, direction := range lightDirections {
		dyDir := direction[1]
		if level <= 1 && (!sky || dyDir >= 0) {
			continue
		}
		nx, ny, nz := cell.x+direction[0], cell.y+dyDir, cell.z+direction[2]
		if uint(ny-WorldMinY) >= WorldHeight {
			continue
		}
		chunk := u.chunkAt(nx, nz)
		if chunk == nil {
			continue
		}
		lx, lz := nx&15, nz&15
		opacity := lightPropertyOf(chunk.BlockStateAt(lx, ny, lz)).opacity
		cost := lightCost(sky, dyDir, opacity)
		if level <= cost {
			continue
		}
		next := level - cost
		if !chunk.r1402SetLightIfGreater(sky, lx, ny, lz, next) {
			continue
		}
		u.r1402MarkTouched(chunk)
		u.queue = append(u.queue, lightCellWorld{x: nx, y: ny, z: nz, level: next, sky: sky})
	}
}

// done 报告移除队列与传播队列是否都已清空。
func (u *lightUpdater) done() bool {
	return u.removeHead >= len(u.removeQueue) && u.queueHead >= len(u.queue)
}

// stepBudget 在预算内推进 BFS，最多处理 budget 个单元，返回实际消耗量。
// 完成后同时回收切片引用，避免长生命周期 updater 持有大量单元。
func (u *lightUpdater) stepBudget(budget int) int {
	used := 0
	for used < budget {
		if u.removeHead < len(u.removeQueue) {
			cell := u.removeQueue[u.removeHead]
			u.removeHead++
			if u.removeHead >= 256 && u.removeHead*2 >= len(u.removeQueue) {
				u.removeQueue = append(u.removeQueue[:0], u.removeQueue[u.removeHead:]...)
				u.removeHead = 0
			}
			u.removeCell(cell)
			used++
			continue
		}
		if len(u.removeQueue) > 0 {
			u.removeQueue = u.removeQueue[:0]
			u.removeHead = 0
		}
		if u.queueHead >= len(u.queue) {
			u.queue = u.queue[:0]
			u.queueHead = 0
			break
		}
		cell := u.queue[u.queueHead]
		u.queueHead++
		if u.queueHead >= 256 && u.queueHead*2 >= len(u.queue) {
			u.queue = append(u.queue[:0], u.queue[u.queueHead:]...)
			u.queueHead = 0
		}
		u.propagateCell(cell)
		used++
	}
	if u.done() {
		u.removeQueue = u.removeQueue[:0]
		u.removeHead = 0
		u.queue = u.queue[:0]
		u.queueHead = 0
	}
	return used
}

// step 以给定预算推进并在完成时返回 true（保留旧同步调用语义）。
func (u *lightUpdater) step(budget int) bool {
	for {
		if u.stepBudget(budget) == 0 {
			return u.done()
		}
		if u.done() {
			return true
		}
	}
}

// markLightSettled 记录当前光照数组对应的区块 revision。
func (c *Chunk) markLightSettled() {
	c.mu.RLock()
	revision := c.revision
	c.mu.RUnlock()
	c.lightMu.Lock()
	if c.light != nil && c.light.ready {
		c.light.settledRevision = revision
	}
	c.lightMu.Unlock()
}

// lightReadyForStorage 报告光照数组是否可以安全写盘（已计算且与当前
// 方块内容对应）。调用方必须持有区块读锁。
func (c *Chunk) lightReadyForStorage() bool {
	c.lightMu.RLock()
	defer c.lightMu.RUnlock()
	return c.light != nil && c.light.ready && c.light.settledRevision == c.revision
}

// writeChunkLight 把光照数组写入区块负载（v14）。未计算或可能过期时
// 只写一个 0 标记，加载时重新计算。
func writeChunkLight(dst []byte, offset int, chunk *Chunk) int {
	chunk.lightMu.RLock()
	light := chunk.light
	if light == nil || !light.ready || light.settledRevision != chunk.revision {
		chunk.lightMu.RUnlock()
		dst[offset] = 0
		return offset + 1
	}
	dst[offset] = 1
	offset++
	sky, block := light.sky, light.block
	offset += binary.PutUvarint(dst[offset:], uint64(len(sky)))
	offset += copy(dst[offset:], sky)
	offset += binary.PutUvarint(dst[offset:], uint64(len(block)))
	offset += copy(dst[offset:], block)
	chunk.lightMu.RUnlock()
	return offset
}

// decodeChunkLight 读取 v14 光照数组。数据长度必须与当前 section 布局
// 一致（方块光数组允许为空）。损坏数据返回错误而不是部分接受。
func decodeChunkLight(payload []byte, offset int, chunk *Chunk) (int, error) {
	if offset >= len(payload) {
		return offset, fmt.Errorf("区块负载截断于光照标记")
	}
	flag := payload[offset]
	offset++
	if flag == 0 {
		return offset, nil
	}
	if flag != 1 {
		return offset, fmt.Errorf("区块负载光照标记无效：%d", flag)
	}
	want := lightSectionsStored * lightSectionValues
	readArray := func(what string) ([]byte, int, error) {
		length, n := binary.Uvarint(payload[offset:])
		if n <= 0 {
			return nil, offset, fmt.Errorf("区块负载光照%s长度无效", what)
		}
		offset += n
		if length > uint64(maxChunkPayload) || uint64(len(payload)-offset) < length {
			return nil, offset, fmt.Errorf("区块负载光照%s越界", what)
		}
		data := make([]byte, int(length))
		copy(data, payload[offset:offset+int(length)])
		offset += int(length)
		return data, offset, nil
	}
	sky, offset, err := readArray("天空光")
	if err != nil {
		return offset, err
	}
	if len(sky) != want {
		return offset, fmt.Errorf("区块负载天空光长度 %d，期望 %d", len(sky), want)
	}
	block, offset, err := readArray("方块光")
	if err != nil {
		return offset, err
	}
	if len(block) != 0 && len(block) != want {
		return offset, fmt.Errorf("区块负载方块光长度 %d，期望 0 或 %d", len(block), want)
	}
	chunk.lightMu.Lock()
	chunk.light = &chunkLight{
		sky:             sky,
		block:           block,
		ready:           true,
		settledRevision: chunk.revision,
	}
	chunk.lightMu.Unlock()
	// 已从磁盘恢复：标记一次性初始化已完成，避免 EnsureLight 重新计算。
	chunk.lightOnce.Do(func() {})
	return offset, nil
}

// touchLightRevision 递增区块 revision，使共享区块包缓存失效。光照本身
// 通过 Light Update 下发，但重新编码区块时仍需读取新的 nibble 数组。
func (c *Chunk) touchLightRevision() {
	c.mu.Lock()
	c.revision++
	c.mu.Unlock()
}

// seedChunkBoundaryLight 在区块加载后与已加载的四邻域交换边界光照。
// 新加载区块的本地光照不知道邻区块的火把/天空光；只对“边界两侧光照不同”
// 的格子播种，平坦地形两边都是天空光 15 时不会产生队列。
func (w *World) seedChunkBoundaryLight(chunk *Chunk) {
	if chunk == nil {
		return
	}
	chunk.EnsureLight()
	pos := ChunkPos{X: chunk.X, Z: chunk.Z}
	w.mu.RLock()
	neighbors := [4]*Chunk{
		w.chunks[ChunkPos{X: pos.X - 1, Z: pos.Z}],
		w.chunks[ChunkPos{X: pos.X + 1, Z: pos.Z}],
		w.chunks[ChunkPos{X: pos.X, Z: pos.Z - 1}],
		w.chunks[ChunkPos{X: pos.X, Z: pos.Z + 1}],
	}
	w.mu.RUnlock()
	if neighbors[0] == nil && neighbors[1] == nil && neighbors[2] == nil && neighbors[3] == nil {
		return
	}
	updater := acquireLightUpdater(w, pos, chunk)
	for index, neighbor := range neighbors {
		if neighbor == nil {
			continue
		}
		neighbor.EnsureLight()
		// 按确定性区块坐标序加读锁，避免与并发邻域边界播种死锁，同时把每邻域
		// 24,576 次 RLock/RUnlock 合并为 1 次。
		if chunk.X < neighbor.X || (chunk.X == neighbor.X && chunk.Z < neighbor.Z) {
			chunk.lightMu.RLock()
			neighbor.lightMu.RLock()
		} else {
			neighbor.lightMu.RLock()
			chunk.lightMu.RLock()
		}
		ownLight := chunk.light
		nbLight := neighbor.light
		var ownSky, nbSky, ownBlk, nbBlk []byte
		if ownLight != nil && ownLight.ready {
			ownSky = ownLight.sky
			ownBlk = ownLight.block
		}
		if nbLight != nil && nbLight.ready {
			nbSky = nbLight.sky
			nbBlk = nbLight.block
		}
		const fullLightLen = lightSectionsStored * lightSectionValues
		if len(ownSky) < fullLightLen {
			ownSky = nil
		}
		if len(nbSky) < fullLightLen {
			nbSky = nil
		}
		if len(ownBlk) < fullLightLen {
			ownBlk = nil
		}
		if len(nbBlk) < fullLightLen {
			nbBlk = nil
		}
		hasSky := len(ownSky) > 0 || len(nbSky) > 0
		hasBlk := len(ownBlk) > 0 || len(nbBlk) > 0
		if !hasSky && !hasBlk {
			chunk.lightMu.RUnlock()
			neighbor.lightMu.RUnlock()
			continue
		}
		ownBaseX, ownBaseZ := chunk.X*SectionSize, chunk.Z*SectionSize
		nbBaseX, nbBaseZ := neighbor.X*SectionSize, neighbor.Z*SectionSize
		for secIdx := 0; secIdx < SectionCount; secIdx++ {
			secOff := secIdx * lightSectionValues
			baseY := WorldMinY + secIdx*SectionSize
			for ly := 0; ly < SectionSize; ly++ {
				y := baseY + ly
				rowOff := secOff + (ly << 7) // ly*256 / 2
				if index >= 2 {
					// north (index=2): ownZ=0, nbZ=15; south (index=3): ownZ=15, nbZ=0
					ownZ, nbZ := 0, SectionSize-1
					if index == 3 {
						ownZ, nbZ = SectionSize-1, 0
					}
					ownRowOff := rowOff + (ownZ << 3)
					nbRowOff := rowOff + (nbZ << 3)
					if hasSky {
						var ownWord, nbWord uint64
						if len(ownSky) > 0 {
							ownWord = binary.LittleEndian.Uint64(ownSky[ownRowOff:])
						}
						if len(nbSky) > 0 {
							nbWord = binary.LittleEndian.Uint64(nbSky[nbRowOff:])
						}
						if ownWord != nbWord {
							for along := 0; along < SectionSize; along++ {
								shift := uint(along) << 2
								ownLevel := uint8((ownWord >> shift) & 0x0F)
								nbLevel := uint8((nbWord >> shift) & 0x0F)
								if ownLevel > nbLevel+1 {
									updater.queue = append(updater.queue, lightCellWorld{x: ownBaseX + along, y: y, z: ownBaseZ + ownZ, level: ownLevel, sky: true})
								} else if nbLevel > ownLevel+1 {
									updater.queue = append(updater.queue, lightCellWorld{x: nbBaseX + along, y: y, z: nbBaseZ + nbZ, level: nbLevel, sky: true})
								}
							}
						}
					}
					if hasBlk {
						var ownWord, nbWord uint64
						if len(ownBlk) > 0 {
							ownWord = binary.LittleEndian.Uint64(ownBlk[ownRowOff:])
						}
						if len(nbBlk) > 0 {
							nbWord = binary.LittleEndian.Uint64(nbBlk[nbRowOff:])
						}
						if ownWord != nbWord {
							for along := 0; along < SectionSize; along++ {
								shift := uint(along) << 2
								ownLevel := uint8((ownWord >> shift) & 0x0F)
								nbLevel := uint8((nbWord >> shift) & 0x0F)
								if ownLevel > nbLevel+1 {
									updater.queue = append(updater.queue, lightCellWorld{x: ownBaseX + along, y: y, z: ownBaseZ + ownZ, level: ownLevel, sky: false})
								} else if nbLevel > ownLevel+1 {
									updater.queue = append(updater.queue, lightCellWorld{x: nbBaseX + along, y: y, z: nbBaseZ + nbZ, level: nbLevel, sky: false})
								}
							}
						}
					}
				} else {
					// west (index=0): ownX=0 (low nibble of byte 0), nbX=15 (high nibble of byte 7)
					// east (index=1): ownX=15 (high nibble of byte 7), nbX=0 (low nibble of byte 0)
					ownX, nbX := 0, SectionSize-1
					ownByteOff, nbByteOff := 0, 7
					if index == 1 {
						ownX, nbX = SectionSize-1, 0
						ownByteOff, nbByteOff = 7, 0
					}
					ownWorldX, nbWorldX := ownBaseX+ownX, nbBaseX+nbX
					if hasSky {
						ownShift := uint(0)
						if ownByteOff != 0 {
							ownShift = 4
						}
						nbShift := uint(0)
						if nbByteOff != 0 {
							nbShift = 4
						}
						for along := 0; along < SectionSize; along++ {
							zOff := rowOff + (along << 3)
							var ownLevel, nbLevel uint8
							if ownSky != nil {
								ownLevel = (ownSky[zOff+ownByteOff] >> ownShift) & 0x0F
							}
							if nbSky != nil {
								nbLevel = (nbSky[zOff+nbByteOff] >> nbShift) & 0x0F
							}
							if ownLevel > nbLevel+1 {
								updater.queue = append(updater.queue, lightCellWorld{x: ownWorldX, y: y, z: ownBaseZ + along, level: ownLevel, sky: true})
							} else if nbLevel > ownLevel+1 {
								updater.queue = append(updater.queue, lightCellWorld{x: nbWorldX, y: y, z: nbBaseZ + along, level: nbLevel, sky: true})
							}
						}
					}
					if hasBlk {
						ownShift := uint(0)
						if ownByteOff != 0 {
							ownShift = 4
						}
						nbShift := uint(0)
						if nbByteOff != 0 {
							nbShift = 4
						}
						for along := 0; along < SectionSize; along++ {
							zOff := rowOff + (along << 3)
							var ownLevel, nbLevel uint8
							if ownBlk != nil {
								ownLevel = (ownBlk[zOff+ownByteOff] >> ownShift) & 0x0F
							}
							if nbBlk != nil {
								nbLevel = (nbBlk[zOff+nbByteOff] >> nbShift) & 0x0F
							}
							if ownLevel > nbLevel+1 {
								updater.queue = append(updater.queue, lightCellWorld{x: ownWorldX, y: y, z: ownBaseZ + along, level: ownLevel, sky: false})
							} else if nbLevel > ownLevel+1 {
								updater.queue = append(updater.queue, lightCellWorld{x: nbWorldX, y: y, z: nbBaseZ + along, level: nbLevel, sky: false})
							}
						}
					}
				}
			}
		}
		chunk.lightMu.RUnlock()
		neighbor.lightMu.RUnlock()
	}
	updater.stepBudget(maxSyncLightStepBudget)
	if updater.done() {
		w.finalizeLightUpdate(updater)
		releaseLightUpdater(updater)
		return
	}
	w.enqueuePendingLightUpdater(updater)
}

// EnableLightStorage / decodeChunkLight 等定义见下方。

// EncodeLightUpdatePacket 编码指定区块待发送的 Light Update 包；没有变化
// 时返回 nil。区块坐标使用世界坐标右移 4（负数同样向下取整）。
func (w *World) EncodeLightUpdatePacket(chunkX, chunkZ int) []byte {
	w.mu.RLock()
	chunk := w.chunks[ChunkPos{X: chunkX, Z: chunkZ}]
	w.mu.RUnlock()
	if chunk == nil {
		return nil
	}
	chunk.EnsureLight()
	return chunk.appendLightUpdatePacket(nil)
}

// EncodeLightUpdatesAround 返回目标区块及其八邻域中所有待发送的 Light Update
// 包。方块光/天空光最多传播 15 格，边界光源最多影响相邻一个区块；把邻域
// 一起编码可避免观察者收到旧光照直到区块重发。
func (w *World) EncodeLightUpdatesAround(x, z int) [][]byte {
	cx, cz := x>>4, z>>4
	var targets [9]*Chunk
	n := 0
	w.mu.RLock()
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			pos := ChunkPos{X: cx + dx, Z: cz + dz}
			if chunk := w.chunks[pos]; chunk != nil {
				targets[n] = chunk
				n++
			}
		}
	}
	w.mu.RUnlock()
	var packets [][]byte
	for i := 0; i < n; i++ {
		if packet := targets[i].appendLightUpdatePacket(nil); packet != nil {
			packets = append(packets, packet)
		}
	}
	return packets
}

// RawBrightnessAt 返回原版 Level.getRawBrightness(pos, skyDarken)：
// max(blockLight, max(0, skyLight-skyDarken))。一次区块查找同时读取两个
// 光照数组，避免农业随机刻等热路径对同一位置做两次 World.LightAt。
// ok=false 表示区块未加载或坐标越界，此时 value=0（保守回退）。
func (w *World) RawBrightnessAt(x, y, z, skyDarken int) (value int, ok bool) {
	if _, valid := SectionIndex(y); !valid {
		return 0, false
	}
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	w.mu.RLock()
	chunk := w.chunks[pos]
	w.mu.RUnlock()
	if chunk == nil {
		return 0, false
	}
	chunk.EnsureLight()
	localX, localZ := x&15, z&15
	chunk.lightMu.RLock()
	light := chunk.light
	block := int(chunk.lightValueLocked(light, false, localX, y, localZ))
	sky := int(chunk.lightValueLocked(light, true, localX, y, localZ))
	chunk.lightMu.RUnlock()
	if sky -= skyDarken; sky < 0 {
		sky = 0
	}
	if block > sky {
		return block, true
	}
	return sky, true
}

// LightAt 返回世界坐标处的光照值；区块未加载时返回 0，天空光在区块
// 未计算时保持旧版默认 15。供刷怪、光照观测与测试使用。
func (w *World) LightAt(x, y, z int, sky bool) uint8 {
	if _, ok := SectionIndex(y); !ok {
		return 0
	}
	pos := ChunkPos{X: x >> 4, Z: z >> 4}
	w.mu.RLock()
	chunk := w.chunks[pos]
	w.mu.RUnlock()
	if chunk == nil {
		return 0
	}
	chunk.EnsureLight()
	return chunk.lightAt(sky, x&15, y, z&15)
}

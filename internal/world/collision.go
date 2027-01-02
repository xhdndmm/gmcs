//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"math"

	"gmcs/internal/registry"
)

// 轴对齐碰撞（AABB）与方块碰撞形状的查询。
//
// 形状数据来自 registry.BlockStateShape（1/16 单位的盒子列表，随方块状态生成）。
// 本文件提供共享的碰撞原语，供玩家反穿墙/站立检测、掉落物与生物物理复用。
//
// 约定：
//   - 相触（边界重合）不算相交，允许实体贴着方块表面滑动；
//   - 形状盒最高 24/16（栅栏/墙），查询时按此向下扩展扫描范围。
const (
	// shapeMaxRise 是碰撞形状高出所在方块的最大值（栅栏/墙 24/16）。
	shapeMaxRise = 1.5
	// touchEpsilon 是支撑面检测的容差（玩家脚底与表面的浮点误差）。
	touchEpsilon = 0.01
	// maxCollisionCoord 限制浮点坐标进入整数转换前的绝对值，防止 NaN/Inf 或超大值导致溢出。
	maxCollisionCoord = 3e7 + 1024
	// maxCollisionSpan 限制单次碰撞/流体查询在单轴上扫描的方块跨度，防止超大盒或位移拖垮主循环。
	maxCollisionSpan = 128
)

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func (b Box) validFinite() bool {
	return isFiniteFloat(b.MinX) && isFiniteFloat(b.MinY) && isFiniteFloat(b.MinZ) &&
		isFiniteFloat(b.MaxX) && isFiniteFloat(b.MaxY) && isFiniteFloat(b.MaxZ) &&
		b.MinX <= b.MaxX && b.MinY <= b.MaxY && b.MinZ <= b.MaxZ &&
		math.Abs(b.MinX) <= maxCollisionCoord && math.Abs(b.MaxX) <= maxCollisionCoord &&
		math.Abs(b.MinY) <= maxCollisionCoord && math.Abs(b.MaxY) <= maxCollisionCoord &&
		math.Abs(b.MinZ) <= maxCollisionCoord && math.Abs(b.MaxZ) <= maxCollisionCoord
}

func spanExceeds(lo, hi, limit int) bool {
	if hi < lo {
		return false
	}
	return uint64(hi-lo) > uint64(limit)
}

// Box 是轴对齐碰撞盒（方块单位）。
type Box struct {
	MinX, MinY, MinZ float64
	MaxX, MaxY, MaxZ float64
}

// inv16 is 1/16, exact in IEEE 754 float64 because 16 is a power of 2.
const inv16 = 1.0 / 16.0

func isFullCube(shapes []registry.ShapeBox) bool {
	return len(shapes) == 1 &&
		shapes[0].X1 == 0 && shapes[0].Y1 == 0 && shapes[0].Z1 == 0 &&
		shapes[0].X2 == 16 && shapes[0].Y2 == 16 && shapes[0].Z2 == 16
}

// shapeOverlaps 报告碰撞盒与方块 (bx, by, bz) 处的形状盒是否相交（相触不算）。
func (b Box) shapeOverlaps(bx, by, bz int, s registry.ShapeBox) bool {
	sx1 := float64(bx) + float64(s.X1)*inv16
	sy1 := float64(by) + float64(s.Y1)*inv16
	sz1 := float64(bz) + float64(s.Z1)*inv16
	sx2 := float64(bx) + float64(s.X2)*inv16
	sy2 := float64(by) + float64(s.Y2)*inv16
	sz2 := float64(bz) + float64(s.Z2)*inv16
	return b.MinX < sx2 && b.MaxX > sx1 &&
		b.MinY < sy2 && b.MaxY > sy1 &&
		b.MinZ < sz2 && b.MaxZ > sz1
}

// cellRange 返回盒子覆盖的方块坐标范围（y 向下扩展 shapeMaxRise，
// 覆盖从下方方块升起的形状）。
func (b Box) cellRange() (x1, y1, z1, x2, y2, z2 int) {
	x1 = int(math.Floor(b.MinX))
	y1 = int(math.Floor(b.MinY - shapeMaxRise))
	z1 = int(math.Floor(b.MinZ))
	x2 = int(math.Floor(b.MaxX))
	y2 = int(math.Floor(b.MaxY))
	z2 = int(math.Floor(b.MaxZ))
	return
}

// collisionColumnMaxSpan 是批量列读取的栈缓冲上限；超出时退化为逐格查询
// （实体的碰撞盒不会达到该高度）。
const collisionColumnMaxSpan = 32

// collisionColumn 读取列 (x, z) 上 y ∈ [y1, y2] 的方块状态（按区块加载
// 缓存一次解析、单次加锁）。返回覆盖 [y1, y2] 的缓冲；缓冲区不足或区块
// 不在内存中时返回 false，调用方回退到 BlockAt 的逐格查询以保持原有
// “按需加载区块”语义。
func (w *World) collisionColumn(buf []uint16, x, y1, y2, z int) ([]uint16, bool) {
	if w == nil {
		return nil, false
	}
	span := y2 - y1 + 1
	if span <= 0 || span > len(buf) {
		return nil, false
	}
	n := w.LoadedColumn(x, y1, y2, z, buf[:span])
	return buf[:n], n == span
}

// Collides 报告碰撞盒是否与世界中任意碰撞形状相交（相触不算）。
func (w *World) Collides(b Box) bool {
	if w == nil || !b.validFinite() {
		return false
	}
	x1, y1, z1, x2, y2, z2 := b.cellRange()
	if y2 < WorldMinY || y1 >= WorldMinY+WorldHeight {
		return false
	}
	if y1 < WorldMinY {
		y1 = WorldMinY
	}
	if y2 >= WorldMinY+WorldHeight {
		y2 = WorldMinY + WorldHeight - 1
	}
	if spanExceeds(x1, x2, maxCollisionSpan) || spanExceeds(y1, y2, maxCollisionSpan) || spanExceeds(z1, z2, maxCollisionSpan) {
		return false
	}
	cx1, cx2 := x1>>4, x2>>4
	cz1, cz2 := z1>>4, z2>>4
	s1, s2 := (y1-WorldMinY)>>4, (y2-WorldMinY)>>4
	for cx := cx1; cx <= cx2; cx++ {
		baseX := cx << 4
		localX1 := x1 - baseX
		if localX1 < 0 {
			localX1 = 0
		}
		localX2 := x2 - baseX
		if localX2 >= SectionSize {
			localX2 = SectionSize - 1
		}
		for cz := cz1; cz <= cz2; cz++ {
			w.mu.RLock()
			chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
			w.mu.RUnlock()
			if chunk == nil {
				continue
			}
			baseZ := cz << 4
			localZ1 := z1 - baseZ
			if localZ1 < 0 {
				localZ1 = 0
			}
			localZ2 := z2 - baseZ
			if localZ2 >= SectionSize {
				localZ2 = SectionSize - 1
			}
			chunk.mu.RLock()
			for si := s1; si <= s2; si++ {
				sec := chunk.sections[si]
				if sec == nil || sec.storage.allAir() || !sec.storage.validLayout() {
					continue
				}
				st := &sec.storage
				bits := int(st.bits)
				if bits == 0 {
					shapes := registry.BlockStateShape(st.uniform)
					if len(shapes) == 0 {
						continue
					}
					secBaseY := WorldMinY + (si << 4)
					ly1 := y1 - secBaseY
					if ly1 < 0 {
						ly1 = 0
					}
					ly2 := y2 - secBaseY
					if ly2 >= SectionSize {
						ly2 = SectionSize - 1
					}
					if isFullCube(shapes) {
						if b.MinX < float64(baseX+localX2+1) && b.MaxX > float64(baseX+localX1) &&
							b.MinY < float64(secBaseY+ly2+1) && b.MaxY > float64(secBaseY+ly1) &&
							b.MinZ < float64(baseZ+localZ2+1) && b.MaxZ > float64(baseZ+localZ1) {
							chunk.mu.RUnlock()
							return true
						}
						continue
					}
					for ly := ly1; ly <= ly2; ly++ {
						by := secBaseY + ly
						for lz := localZ1; lz <= localZ2; lz++ {
							bz := baseZ + lz
							for lx := localX1; lx <= localX2; lx++ {
								for _, sh := range shapes {
									if b.shapeOverlaps(baseX+lx, by, bz, sh) {
										chunk.mu.RUnlock()
										return true
									}
								}
							}
						}
					}
					continue
				}
				secBaseY := WorldMinY + (si << 4)
				ly1 := y1 - secBaseY
				if ly1 < 0 {
					ly1 = 0
				}
				ly2 := y2 - secBaseY
				if ly2 >= SectionSize {
					ly2 = SectionSize - 1
				}
				data := st.data
				palette := st.palette
				mask := uint64(1)<<uint(bits) - 1
				lastState := AirBlock
				var lastShapes []registry.ShapeBox
				lastFull := false
				for ly := ly1; ly <= ly2; ly++ {
					by := secBaseY + ly
					byFullHit := b.MinY < float64(by+1) && b.MaxY > float64(by)
					yOff := ly << 8
					for lz := localZ1; lz <= localZ2; lz++ {
						bz := baseZ + lz
						bzFullHit := byFullHit && b.MinZ < float64(bz+1) && b.MaxZ > float64(bz)
						pos := (yOff | (lz << 4) | localX1) * bits
						for lx := localX1; lx <= localX2; lx++ {
							raw := int((data[pos>>6] >> uint(pos&63)) & mask)
							pos += bits
							var state uint16
							if bits == 16 {
								state = uint16(raw)
							} else {
								state = palette[raw]
							}
							if state == AirBlock {
								continue
							}
							if state != lastState {
								lastState = state
								lastShapes = registry.BlockStateShape(state)
								lastFull = isFullCube(lastShapes)
							}
							if lastFull {
								if bzFullHit && b.MinX < float64(baseX+lx+1) && b.MaxX > float64(baseX+lx) {
									chunk.mu.RUnlock()
									return true
								}
								continue
							}
							for _, sh := range lastShapes {
								if b.shapeOverlaps(baseX+lx, by, bz, sh) {
									chunk.mu.RUnlock()
									return true
								}
							}
						}
					}
				}
			}
			chunk.mu.RUnlock()
		}
	}
	return false
}

// ClipMove 沿单轴（0=X、1=Y、2=Z）把碰撞盒移动 delta，
// 返回被碰撞形状裁剪后的实际位移（扫描式逐轴碰撞）。
func (w *World) ClipMove(b Box, axis int, delta float64) float64 {
	if w == nil || delta == 0 || !isFiniteFloat(delta) || !b.validFinite() || axis < 0 || axis > 2 {
		return 0
	}
	if delta > maxCollisionSpan {
		delta = maxCollisionSpan
	} else if delta < -maxCollisionSpan {
		delta = -maxCollisionSpan
	}
	// 扫掠区域：盒子并上移动后的盒子。
	swept := b
	switch axis {
	case 0:
		if delta < 0 {
			swept.MinX += delta
		} else {
			swept.MaxX += delta
		}
	case 1:
		if delta < 0 {
			swept.MinY += delta
		} else {
			swept.MaxY += delta
		}
	case 2:
		if delta < 0 {
			swept.MinZ += delta
		} else {
			swept.MaxZ += delta
		}
	}
	x1, y1, z1, x2, y2, z2 := swept.cellRange()
	if y2 < WorldMinY || y1 >= WorldMinY+WorldHeight {
		return delta
	}
	if y1 < WorldMinY {
		y1 = WorldMinY
	}
	if y2 >= WorldMinY+WorldHeight {
		y2 = WorldMinY + WorldHeight - 1
	}
	if spanExceeds(x1, x2, maxCollisionSpan) || spanExceeds(y1, y2, maxCollisionSpan) || spanExceeds(z1, z2, maxCollisionSpan) {
		return 0
	}
	cx1, cx2 := x1>>4, x2>>4
	cz1, cz2 := z1>>4, z2>>4
	s1, s2 := (y1-WorldMinY)>>4, (y2-WorldMinY)>>4
	for cx := cx1; cx <= cx2; cx++ {
		baseX := cx << 4
		localX1 := x1 - baseX
		if localX1 < 0 {
			localX1 = 0
		}
		localX2 := x2 - baseX
		if localX2 >= SectionSize {
			localX2 = SectionSize - 1
		}
		for cz := cz1; cz <= cz2; cz++ {
			w.mu.RLock()
			chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
			w.mu.RUnlock()
			if chunk == nil {
				continue
			}
			baseZ := cz << 4
			localZ1 := z1 - baseZ
			if localZ1 < 0 {
				localZ1 = 0
			}
			localZ2 := z2 - baseZ
			if localZ2 >= SectionSize {
				localZ2 = SectionSize - 1
			}
			chunk.mu.RLock()
			for si := s1; si <= s2; si++ {
				sec := chunk.sections[si]
				if sec == nil || sec.storage.allAir() || !sec.storage.validLayout() {
					continue
				}
				st := &sec.storage
				bits := int(st.bits)
				if bits == 0 {
					shapes := registry.BlockStateShape(st.uniform)
					if len(shapes) == 0 {
						continue
					}
					secBaseY := WorldMinY + (si << 4)
					ly1 := y1 - secBaseY
					if ly1 < 0 {
						ly1 = 0
					}
					ly2 := y2 - secBaseY
					if ly2 >= SectionSize {
						ly2 = SectionSize - 1
					}
					if isFullCube(shapes) {
						bx1, bx2 := float64(baseX+localX1), float64(baseX+localX2+1)
						by1, by2 := float64(secBaseY+ly1), float64(secBaseY+ly2+1)
						bz1, bz2 := float64(baseZ+localZ1), float64(baseZ+localZ2+1)
						switch axis {
						case 0:
							if delta > 0 && b.MaxX <= bx1 {
								if b.MinY < by2 && b.MaxY > by1 && b.MinZ < bz2 && b.MaxZ > bz1 {
									if limit := bx1 - b.MaxX; limit < delta && limit >= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							} else if delta < 0 && b.MinX >= bx2 {
								if b.MinY < by2 && b.MaxY > by1 && b.MinZ < bz2 && b.MaxZ > bz1 {
									if limit := bx2 - b.MinX; limit > delta && limit <= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							}
						case 1:
							if delta > 0 && b.MaxY <= by1 {
								if b.MinX < bx2 && b.MaxX > bx1 && b.MinZ < bz2 && b.MaxZ > bz1 {
									if limit := by1 - b.MaxY; limit < delta && limit >= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							} else if delta < 0 && b.MinY >= by2 {
								if b.MinX < bx2 && b.MaxX > bx1 && b.MinZ < bz2 && b.MaxZ > bz1 {
									if limit := by2 - b.MinY; limit > delta && limit <= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							}
						case 2:
							if delta > 0 && b.MaxZ <= bz1 {
								if b.MinX < bx2 && b.MaxX > bx1 && b.MinY < by2 && b.MaxY > by1 {
									if limit := bz1 - b.MaxZ; limit < delta && limit >= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							} else if delta < 0 && b.MinZ >= bz2 {
								if b.MinX < bx2 && b.MaxX > bx1 && b.MinY < by2 && b.MaxY > by1 {
									if limit := bz2 - b.MinZ; limit > delta && limit <= 0 {
										delta = limit
										if delta == 0 {
											chunk.mu.RUnlock()
											return 0
										}
									}
								}
								continue
							}
						}
					}
					for ly := ly1; ly <= ly2; ly++ {
						by := secBaseY + ly
						for lz := localZ1; lz <= localZ2; lz++ {
							bz := baseZ + lz
							for lx := localX1; lx <= localX2; lx++ {
								for _, sh := range shapes {
									delta = clipAgainst(b, axis, delta, baseX+lx, by, bz, sh)
									if delta == 0 {
										chunk.mu.RUnlock()
										return 0
									}
								}
							}
						}
					}
					continue
				}
				secBaseY := WorldMinY + (si << 4)
				ly1 := y1 - secBaseY
				if ly1 < 0 {
					ly1 = 0
				}
				ly2 := y2 - secBaseY
				if ly2 >= SectionSize {
					ly2 = SectionSize - 1
				}
				data := st.data
				palette := st.palette
				mask := uint64(1)<<uint(bits) - 1
				lastState := AirBlock
				var lastShapes []registry.ShapeBox
				lastFull := false
				for ly := ly1; ly <= ly2; ly++ {
					by := secBaseY + ly
					fby := float64(by)
					yFullHit := axis == 1 || (b.MinY < fby+1 && b.MaxY > fby)
					yOff := ly << 8
					for lz := localZ1; lz <= localZ2; lz++ {
						bz := baseZ + lz
						fbz := float64(bz)
						yzFullHit := yFullHit && (axis == 2 || (b.MinZ < fbz+1 && b.MaxZ > fbz))
						pos := (yOff | (lz << 4) | localX1) * bits
						for lx := localX1; lx <= localX2; lx++ {
							raw := int((data[pos>>6] >> uint(pos&63)) & mask)
							pos += bits
							var state uint16
							if bits == 16 {
								state = uint16(raw)
							} else {
								state = palette[raw]
							}
							if state == AirBlock {
								continue
							}
							if state != lastState {
								lastState = state
								lastShapes = registry.BlockStateShape(state)
								lastFull = isFullCube(lastShapes)
							}
							if lastFull {
								if !yzFullHit {
									continue
								}
								fbx := float64(baseX + lx)
								switch axis {
								case 0:
									if delta > 0 {
										if limit := fbx - b.MaxX; limit < delta && limit >= 0 {
											delta = limit
										}
									} else if limit := fbx + 1 - b.MinX; limit > delta && limit <= 0 {
										delta = limit
									}
								case 1:
									if b.MinX >= fbx+1 || b.MaxX <= fbx {
										continue
									}
									if delta > 0 {
										if limit := fby - b.MaxY; limit < delta && limit >= 0 {
											delta = limit
										}
									} else if limit := fby + 1 - b.MinY; limit > delta && limit <= 0 {
										delta = limit
									}
								case 2:
									if b.MinX >= fbx+1 || b.MaxX <= fbx {
										continue
									}
									if delta > 0 {
										if limit := fbz - b.MaxZ; limit < delta && limit >= 0 {
											delta = limit
										}
									} else if limit := fbz + 1 - b.MinZ; limit > delta && limit <= 0 {
										delta = limit
									}
								}
								if delta == 0 {
									chunk.mu.RUnlock()
									return 0
								}
								continue
							}
							for _, sh := range lastShapes {
								delta = clipAgainst(b, axis, delta, baseX+lx, by, bz, sh)
								if delta == 0 {
									chunk.mu.RUnlock()
									return 0
								}
							}
						}
					}
				}
			}
			chunk.mu.RUnlock()
		}
	}
	return delta
}

// clipAgainst 用单个形状盒裁剪沿 axis 的位移。
func clipAgainst(b Box, axis int, delta float64, bx, by, bz int, s registry.ShapeBox) float64 {
	sx1 := float64(bx) + float64(s.X1)*inv16
	sy1 := float64(by) + float64(s.Y1)*inv16
	sz1 := float64(bz) + float64(s.Z1)*inv16
	sx2 := float64(bx) + float64(s.X2)*inv16
	sy2 := float64(by) + float64(s.Y2)*inv16
	sz2 := float64(bz) + float64(s.Z2)*inv16
	// 非移动轴必须严格相交（相触可沿面滑动）。
	switch axis {
	case 0:
		if b.MinY >= sy2 || b.MaxY <= sy1 || b.MinZ >= sz2 || b.MaxZ <= sz1 {
			return delta
		}
		if delta > 0 {
			if limit := sx1 - b.MaxX; limit < delta && limit >= 0 {
				return limit
			}
		} else if limit := sx2 - b.MinX; limit > delta && limit <= 0 {
			return limit
		}
	case 1:
		if b.MinX >= sx2 || b.MaxX <= sx1 || b.MinZ >= sz2 || b.MaxZ <= sz1 {
			return delta
		}
		if delta > 0 {
			if limit := sy1 - b.MaxY; limit < delta && limit >= 0 {
				return limit
			}
		} else if limit := sy2 - b.MinY; limit > delta && limit <= 0 {
			return limit
		}
	case 2:
		if b.MinX >= sx2 || b.MaxX <= sx1 || b.MinY >= sy2 || b.MaxY <= sy1 {
			return delta
		}
		if delta > 0 {
			if limit := sz1 - b.MaxZ; limit < delta && limit >= 0 {
				return limit
			}
		} else if limit := sz2 - b.MinZ; limit > delta && limit <= 0 {
			return limit
		}
	}
	return delta
}

// SurfaceBelow 返回碰撞盒底面下方 gap 范围内、与盒子水平范围相交的最高
// 碰撞面高度与提供该表面的方块状态（脚底支撑面检测）。
// 水平相触视为相交（贴边站立算支撑）。
func (w *World) SurfaceBelow(b Box, gap float64) (float64, uint16, bool) {
	if w == nil || !b.validFinite() || !isFiniteFloat(gap) || gap < 0 {
		return 0, 0, false
	}
	if gap > maxCollisionSpan {
		gap = maxCollisionSpan
	}
	low := b.MinY - gap
	x1 := int(math.Floor(b.MinX))
	z1 := int(math.Floor(b.MinZ))
	x2 := int(math.Floor(b.MaxX))
	z2 := int(math.Floor(b.MaxZ))
	y1 := int(math.Floor(low - shapeMaxRise))
	y2 := int(math.Floor(b.MinY))
	if y2 < WorldMinY || y1 >= WorldMinY+WorldHeight {
		return 0, 0, false
	}
	if y1 < WorldMinY {
		y1 = WorldMinY
	}
	if y2 >= WorldMinY+WorldHeight {
		y2 = WorldMinY + WorldHeight - 1
	}
	if spanExceeds(x1, x2, maxCollisionSpan) || spanExceeds(y1, y2, maxCollisionSpan) || spanExceeds(z1, z2, maxCollisionSpan) {
		return 0, 0, false
	}
	best, bestState, found := 0.0, uint16(0), false
	lastState := AirBlock
	var lastShapes []registry.ShapeBox
	lastFull := false
	maxFoot := b.MinY + touchEpsilon
	cx1, cx2 := x1>>4, x2>>4
	cz1, cz2 := z1>>4, z2>>4
	s1, s2 := (y1-WorldMinY)>>4, (y2-WorldMinY)>>4
	for cx := cx1; cx <= cx2; cx++ {
		baseX := cx << 4
		lx1 := x1 - baseX
		if lx1 < 0 {
			lx1 = 0
		}
		lx2 := x2 - baseX
		if lx2 >= SectionSize {
			lx2 = SectionSize - 1
		}
		for cz := cz1; cz <= cz2; cz++ {
			w.mu.RLock()
			chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
			w.mu.RUnlock()
			if chunk == nil {
				continue
			}
			baseZ := cz << 4
			lz1 := z1 - baseZ
			if lz1 < 0 {
				lz1 = 0
			}
			lz2 := z2 - baseZ
			if lz2 >= SectionSize {
				lz2 = SectionSize - 1
			}
			chunk.mu.RLock()
			for si := s1; si <= s2; si++ {
				sec := chunk.sections[si]
				if sec == nil || sec.storage.allAir() || !sec.storage.validLayout() {
					continue
				}
				secBaseY := WorldMinY + (si << 4)
				ly1 := y1 - secBaseY
				if ly1 < 0 {
					ly1 = 0
				}
				ly2 := y2 - secBaseY
				if ly2 >= SectionSize {
					ly2 = SectionSize - 1
				}
				st := &sec.storage
				bits := int(st.bits)
				if bits == 0 {
					state := st.uniform
					if state == AirBlock {
						continue
					}
					if state != lastState {
						lastState = state
						lastShapes = registry.BlockStateShape(state)
						lastFull = isFullCube(lastShapes)
					}
					if len(lastShapes) == 0 {
						continue
					}
					if lastFull {
						if b.MinX <= float64(baseX+lx2+1) && b.MaxX >= float64(baseX+lx1) &&
							b.MinZ <= float64(baseZ+lz2+1) && b.MaxZ >= float64(baseZ+lz1) {
							for ly := ly2; ly >= ly1; ly-- {
								by := secBaseY + ly
								top := float64(by + 1)
								if top >= low && top <= maxFoot && float64(by) <= maxFoot {
									if !found || top > best {
										best, bestState, found = top, state, true
									}
									break
								}
							}
						}
						continue
					}
					for ly := ly1; ly <= ly2; ly++ {
						by := secBaseY + ly
						for lz := lz1; lz <= lz2; lz++ {
							bz := baseZ + lz
							for lx := lx1; lx <= lx2; lx++ {
								bx := baseX + lx
								for _, s := range lastShapes {
									sx1 := float64(bx) + float64(s.X1)*inv16
									sy1 := float64(by) + float64(s.Y1)*inv16
									sz1 := float64(bz) + float64(s.Z1)*inv16
									sx2 := float64(bx) + float64(s.X2)*inv16
									top := float64(by) + float64(s.Y2)*inv16
									sz2 := float64(bz) + float64(s.Z2)*inv16
									if b.MinX > sx2 || b.MaxX < sx1 || b.MinZ > sz2 || b.MaxZ < sz1 {
										continue
									}
									if top < low || top > maxFoot || sy1 > maxFoot {
										continue
									}
									if !found || top > best {
										best, bestState, found = top, state, true
									}
								}
							}
						}
					}
					continue
				}
				data := st.data
				palette := st.palette
				mask := uint64(1)<<uint(bits) - 1
				for ly := ly1; ly <= ly2; ly++ {
					by := secBaseY + ly
					fby := float64(by)
					topFull := fby + 1
					lyFullOK := topFull >= low && topFull <= maxFoot && fby <= maxFoot && (!found || topFull > best)
					yOff := ly << 8
					for lz := lz1; lz <= lz2; lz++ {
						bz := baseZ + lz
						fbz := float64(bz)
						lzFullOK := lyFullOK && b.MinZ <= fbz+1 && b.MaxZ >= fbz
						pos := (yOff | (lz << 4) | lx1) * bits
						for lx := lx1; lx <= lx2; lx++ {
							raw := int((data[pos>>6] >> uint(pos&63)) & mask)
							pos += bits
							var state uint16
							if bits == 16 {
								state = uint16(raw)
							} else {
								state = palette[raw]
							}
							if state == AirBlock {
								continue
							}
							if state != lastState {
								lastState = state
								lastShapes = registry.BlockStateShape(state)
								lastFull = isFullCube(lastShapes)
							}
							if lastFull {
								if lzFullOK {
									fbx := float64(baseX + lx)
									if b.MinX <= fbx+1 && b.MaxX >= fbx {
										best, bestState, found = topFull, state, true
										lyFullOK = false
										lzFullOK = false
									}
								}
								continue
							}
							bx := baseX + lx
							for _, s := range lastShapes {
								sx1 := float64(bx) + float64(s.X1)*inv16
								sy1 := float64(by) + float64(s.Y1)*inv16
								sz1 := float64(bz) + float64(s.Z1)*inv16
								sx2 := float64(bx) + float64(s.X2)*inv16
								top := float64(by) + float64(s.Y2)*inv16
								sz2 := float64(bz) + float64(s.Z2)*inv16
								if b.MinX > sx2 || b.MaxX < sx1 || b.MinZ > sz2 || b.MaxZ < sz1 {
									continue
								}
								if top < low || top > maxFoot || sy1 > maxFoot {
									continue
								}
								if !found || top > best {
									best, bestState, found = top, state, true
									if topFull <= best {
										lyFullOK = false
										lzFullOK = false
									}
								}
							}
						}
					}
				}
			}
			chunk.mu.RUnlock()
		}
	}
	return best, bestState, found
}

// FluidSample 表示碰撞盒扫描命中的一个流体或含水方块及其正上方方块状态。
type FluidSample struct {
	By    int32
	State uint16
	Above uint16
	Kind  registry.StateKind
}

// CollectLoadedFluids 扫描 [x0..x1]×[y0..y1]×[z0..z1] 闭区间内所有已加载区块中
// 匹配 wantMask 的最高流体/含水方块（每列自顶向下扫描，命中最高一格即停止，
// 因为同列更低方块的液面高度不可能高于上方同种流体），写入 dst。
// 若命中数不超过 len(dst)，只返回写入个数 n 且 extra 为 nil（调用方栈数组零逃逸）。
func (w *World) CollectLoadedFluids(x0, y0, z0, x1, y1, z1 int, wantMask registry.StateKind, dst []FluidSample) (n int, extra []FluidSample) {
	if w == nil || wantMask == 0 || y1 < WorldMinY || y0 >= WorldMinY+WorldHeight || x1 < x0 || y1 < y0 || z1 < z0 {
		return 0, nil
	}
	if y0 < WorldMinY {
		y0 = WorldMinY
	}
	if y1 >= WorldMinY+WorldHeight {
		y1 = WorldMinY + WorldHeight - 1
	}
	if spanExceeds(x0, x1, maxCollisionSpan) || spanExceeds(y0, y1, maxCollisionSpan) || spanExceeds(z0, z1, maxCollisionSpan) {
		return 0, nil
	}
	cx1, cx2 := x0>>4, x1>>4
	cz1, cz2 := z0>>4, z1>>4
	s1, s2 := (y0-WorldMinY)>>4, (y1-WorldMinY)>>4
	for cx := cx1; cx <= cx2; cx++ {
		baseX := cx << 4
		lx1 := x0 - baseX
		if lx1 < 0 {
			lx1 = 0
		}
		lx2 := x1 - baseX
		if lx2 >= SectionSize {
			lx2 = SectionSize - 1
		}
		for cz := cz1; cz <= cz2; cz++ {
			w.mu.RLock()
			chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
			w.mu.RUnlock()
			if chunk == nil {
				continue
			}
			baseZ := cz << 4
			lz1 := z0 - baseZ
			if lz1 < 0 {
				lz1 = 0
			}
			lz2 := z1 - baseZ
			if lz2 >= SectionSize {
				lz2 = SectionSize - 1
			}
			chunk.mu.RLock()
			// 快速检查：按调色板掩码跳过不含目标流体的段（绝大多数陆地段直接跳过）。
			var secMask uint32
			var secLY [SectionCount][2]int
			for si := s1; si <= s2; si++ {
				if sec := chunk.sections[si]; sec != nil && !sec.storage.allAir() && sectionMayContainKind(&sec.storage, wantMask) {
					secMask |= 1 << uint(si)
					secBaseY := WorldMinY + (si << 4)
					ly1 := y0 - secBaseY
					if ly1 < 0 {
						ly1 = 0
					}
					ly2 := y1 - secBaseY
					if ly2 >= SectionSize {
						ly2 = SectionSize - 1
					}
					secLY[si] = [2]int{ly1, ly2}
				}
			}
			if secMask == 0 {
				chunk.mu.RUnlock()
				continue
			}
			// 按列自顶向下扫描：每列只需找到匹配 wantMask 的最高方块。
			for lz := lz1; lz <= lz2; lz++ {
				zOff := lz << 4
				for lx := lx1; lx <= lx2; lx++ {
					xzOff := zOff | lx
				colLoop:
					for si := s2; si >= s1; si-- {
						if secMask&(1<<uint(si)) == 0 {
							continue
						}
						sec := chunk.sections[si]
						st := &sec.storage
						if !st.validLayout() {
							continue
						}
						secBaseY := WorldMinY + (si << 4)
						ly1, ly2 := secLY[si][0], secLY[si][1]
						bits := int(st.bits)
						data := st.data
						palette := st.palette
						mask := uint64(1)<<uint(bits) - 1
						yStep := bits << 8
						pos := ((ly2 << 8) | xzOff) * bits
						for ly := ly2; ly >= ly1; ly-- {
							var state uint16
							if bits == 0 {
								state = st.uniform
							} else {
								raw := int((data[pos>>6] >> uint(pos&63)) & mask)
								if bits == 16 {
									state = uint16(raw)
								} else {
									state = palette[raw]
								}
							}
							if state == AirBlock {
								pos -= yStep
								continue
							}
							kind := registry.StateKindOf(state)
							if kind&wantMask == 0 {
								pos -= yStep
								continue
							}
							var above uint16
							if ly < SectionSize-1 {
								if bits == 0 {
									above = st.uniform
								} else {
									upPos := pos + yStep
									raw := int((data[upPos>>6] >> uint(upPos&63)) & mask)
									if bits == 16 {
										above = uint16(raw)
									} else {
										above = palette[raw]
									}
								}
							} else if si+1 < SectionCount {
								if upSec := chunk.sections[si+1]; upSec != nil && !upSec.storage.allAir() {
									above = upSec.blockState(xzOff)
								}
							}
							sample := FluidSample{By: int32(secBaseY + ly), State: state, Above: above, Kind: kind}
							if n < len(dst) {
								dst[n] = sample
								n++
							} else {
								extra = append(extra, sample)
							}
							break colLoop
						}
					}
				}
			}
			chunk.mu.RUnlock()
		}
	}
	return n, extra
}

// sectionMayContainKind 报告段调色板中是否可能含有满足 wantMask 的方块状态。
func sectionMayContainKind(st *sectionStorage, wantMask registry.StateKind) bool {
	if !st.validLayout() {
		return false
	}
	switch {
	case st.bits == 0:
		return st.uniform != AirBlock && registry.StateKindOf(st.uniform)&wantMask != 0
	case st.palette != nil:
		for _, state := range st.palette {
			if state != AirBlock && registry.StateKindOf(state)&wantMask != 0 {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func (st *sectionStorage) mayContainFluidKind(wantMask registry.StateKind) bool {
	if !st.validLayout() {
		return false
	}
	switch st.bits {
	case 0:
		return registry.StateKindOf(st.uniform)&wantMask != 0
	case 16:
		return true
	default:
		for _, state := range st.palette {
			if registry.StateKindOf(state)&wantMask != 0 {
				return true
			}
		}
		return false
	}
}

// HasLoadedFluid reports whether any loaded block in [minX..maxX] x [minY..maxY] x
// [minZ..maxZ] matches wantMask. Uses section palette pre-filtering and returns on
// the first match without allocating.
func (w *World) HasLoadedFluid(minX, minY, minZ, maxX, maxY, maxZ int, wantMask registry.StateKind) bool {
	if w == nil || wantMask == 0 || maxX < minX || maxY < minY || maxZ < minZ {
		return false
	}
	if minY < WorldMinY {
		minY = WorldMinY
	}
	if maxY >= WorldMinY+WorldHeight {
		maxY = WorldMinY + WorldHeight - 1
	}
	if maxY < minY || spanExceeds(minX, maxX, maxCollisionSpan) || spanExceeds(minY, maxY, maxCollisionSpan) || spanExceeds(minZ, maxZ, maxCollisionSpan) {
		return false
	}
	minCX, maxCX := minX>>4, maxX>>4
	minCZ, maxCZ := minZ>>4, maxZ>>4
	s1, s2 := (minY-WorldMinY)>>4, (maxY-WorldMinY)>>4
	for cx := minCX; cx <= maxCX; cx++ {
		baseX := cx << 4
		lx1 := minX - baseX
		if lx1 < 0 {
			lx1 = 0
		}
		lx2 := maxX - baseX
		if lx2 >= SectionSize {
			lx2 = SectionSize - 1
		}
		for cz := minCZ; cz <= maxCZ; cz++ {
			w.mu.RLock()
			chunk := w.chunks[ChunkPos{X: cx, Z: cz}]
			w.mu.RUnlock()
			if chunk == nil {
				continue
			}
			baseZ := cz << 4
			lz1 := minZ - baseZ
			if lz1 < 0 {
				lz1 = 0
			}
			lz2 := maxZ - baseZ
			if lz2 >= SectionSize {
				lz2 = SectionSize - 1
			}
			chunk.mu.RLock()
			found := false
			for si := s1; si <= s2 && !found; si++ {
				sec := chunk.sections[si]
				if sec == nil || sec.storage.allAir() || !sec.storage.validLayout() {
					continue
				}
				st := &sec.storage
				bits := int(st.bits)
				if bits == 0 {
					if registry.StateKindOf(st.uniform)&wantMask != 0 {
						found = true
						break
					}
					continue
				}
				baseY := WorldMinY + (si << 4)
				ly1 := minY - baseY
				if ly1 < 0 {
					ly1 = 0
				}
				ly2 := maxY - baseY
				if ly2 >= SectionSize {
					ly2 = SectionSize - 1
				}
				data := st.data
				mask := uint64(1)<<uint(bits) - 1
				if bits == 16 {
					for ly := ly1; ly <= ly2 && !found; ly++ {
						yOff := ly << 8
						for lz := lz1; lz <= lz2 && !found; lz++ {
							pos := (yOff | (lz << 4) | lx1) << 4
							for lx := lx1; lx <= lx2; lx++ {
								state := uint16((data[pos>>6] >> uint(pos&63)) & 0xFFFF)
								pos += 16
								if registry.StateKindOf(state)&wantMask != 0 {
									found = true
									break
								}
							}
						}
					}
					continue
				}
				var matchBits [4]uint64
				anyMatch := false
				for idx, state := range st.palette {
					if registry.StateKindOf(state)&wantMask != 0 {
						matchBits[idx>>6] |= 1 << uint(idx&63)
						anyMatch = true
					}
				}
				if !anyMatch {
					continue
				}
				for ly := ly1; ly <= ly2 && !found; ly++ {
					yOff := ly << 8
					for lz := lz1; lz <= lz2 && !found; lz++ {
						pos := (yOff | (lz << 4) | lx1) * bits
						for lx := lx1; lx <= lx2; lx++ {
							idx := int((data[pos>>6] >> uint(pos&63)) & mask)
							pos += bits
							if (matchBits[idx>>6]>>uint(idx&63))&1 != 0 {
								found = true
								break
							}
						}
					}
				}
			}
			chunk.mu.RUnlock()
			if found {
				return true
			}
		}
	}
	return false
}

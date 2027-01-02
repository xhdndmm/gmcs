//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// structureStartStore 把已经生成的结构 start 持久化到磁盘，避免服务器重启后
// 对同一结构重新展开出不同 pieces。原版把 StructureStart 存在区块 NBT 里；
// gmcs 的区块负载尚未迁移到 Anvil，因此先用独立目录保存，并保证同一
// (seed, set, origin) 的展开结果可复用。
//
// 这不是 Anvil 兼容格式，也不替代结构引用/区块状态；它只解决 gmcs 自身
// 重启后结构展开确定性的问题。
//
// store 是不可变的：dir 只在创建时设置，之后只能由 structureRuntime
// 整体替换（见 structureRuntime.SetStructureCacheDir）。因此 path/load/save
// 读 dir 不需要锁——多个 prefetch worker 并发展开区块时会共用同一个 store
// 实例，锁共享可变 dir 才是数据竞争。并发 save 各自写独立的
// <seed>_<set>_<x>_<z>.json（CreateTemp + Rename），同一 key 的并发写结果
// 也是某一次完整写入的内容，不需要额外串行化。
type structureStartStore struct {
	dir string
}

// diskStructureStart 是 structureStart 的可持久化表示。
type diskStructureStart struct {
	Pieces    []diskStructurePiece    `json:"pieces"`
	Junctions []diskStructureJunction `json:"junctions,omitempty"`
}

type diskStructurePiece struct {
	Name              string               `json:"name"`
	Template          string               `json:"template,omitempty"`
	Origin            [3]int               `json:"origin"`
	TemplatePosition  *[3]int              `json:"template_position,omitempty"`
	MansionMirrorZ    bool                 `json:"mansion_mirror_z,omitempty"`
	Rotation          int                  `json:"rotation"`
	Mirror            bool                 `json:"mirror,omitempty"`
	Materialized      bool                 `json:"materialized,omitempty"`
	Processors        string               `json:"processors,omitempty"`
	Projection        string               `json:"projection,omitempty"`
	PlaceAir          bool                 `json:"place_air,omitempty"`
	Feature           string               `json:"feature,omitempty"`
	TerrainAdaptation string               `json:"terrain_adaptation,omitempty"`
	GroundLevelDelta  int                  `json:"ground_level_delta,omitempty"`
	GenerationDepth   int32                `json:"generation_depth,omitempty"`
	Monument          *diskMonument        `json:"monument,omitempty"`
	Size              [3]int               `json:"size,omitempty"`
	BeardBoxes        [][6]int             `json:"beard_boxes,omitempty"`
	Blocks            []diskStructureBlock `json:"blocks,omitempty"`
	RuinedPortal      *diskRuinedPortal    `json:"ruined_portal,omitempty"`
	Fortress          *diskFortressPiece   `json:"fortress,omitempty"`
	Stronghold        *diskStrongholdPiece `json:"stronghold,omitempty"`
	Mineshaft         *diskMineshaftPiece  `json:"mineshaft,omitempty"`
	Scattered         *diskScatteredPiece  `json:"scattered,omitempty"`
	Igloo             *diskIglooPiece      `json:"igloo,omitempty"`
	OceanRuin         *diskOceanRuinPiece  `json:"ocean_ruin,omitempty"`
}

type diskStrongholdPiece struct {
	Kind      uint8 `json:"kind"`
	Dir       uint8 `json:"dir"`
	MinX      int   `json:"min_x"`
	MinY      int   `json:"min_y"`
	MinZ      int   `json:"min_z"`
	MaxX      int   `json:"max_x"`
	MaxY      int   `json:"max_y"`
	MaxZ      int   `json:"max_z"`
	GenDepth  int   `json:"gen_depth,omitempty"`
	EntryDoor uint8 `json:"entry_door,omitempty"`
	LeftExit  bool  `json:"left_exit,omitempty"`
	RightExit bool  `json:"right_exit,omitempty"`
	LeftHigh  bool  `json:"left_high,omitempty"`
	RightHigh bool  `json:"right_high,omitempty"`
	RoomType  int   `json:"room_type,omitempty"`
	IsSource  bool  `json:"is_source,omitempty"`
	IsTall    bool  `json:"is_tall,omitempty"`
	Steps     int   `json:"steps,omitempty"`
}

type diskMineshaftPiece struct {
	Kind         uint8    `json:"kind"`
	Mesa         bool     `json:"mesa,omitempty"`
	HasDir       bool     `json:"has_dir,omitempty"`
	Dir          uint8    `json:"dir,omitempty"`
	MinX         int      `json:"min_x"`
	MinY         int      `json:"min_y"`
	MinZ         int      `json:"min_z"`
	MaxX         int      `json:"max_x"`
	MaxY         int      `json:"max_y"`
	MaxZ         int      `json:"max_z"`
	GenDepth     int      `json:"gen_depth,omitempty"`
	CrossDir     uint8    `json:"cross_dir,omitempty"`
	IsTwoFloored bool     `json:"is_two_floored,omitempty"`
	HasRails     bool     `json:"has_rails,omitempty"`
	HasSpiders   bool     `json:"has_spiders,omitempty"`
	NumSections  int      `json:"num_sections,omitempty"`
	Entrances    [][6]int `json:"entrances,omitempty"`
}

type diskScatteredPiece struct {
	Kind    uint8 `json:"kind"`
	Dir     uint8 `json:"dir"`
	MinX    int   `json:"min_x"`
	MinY    int   `json:"min_y"`
	MinZ    int   `json:"min_z"`
	MaxX    int   `json:"max_x"`
	MaxY    int   `json:"max_y"`
	MaxZ    int   `json:"max_z"`
	Width   int   `json:"width"`
	Height  int   `json:"height"`
	Depth   int   `json:"depth"`
	HPos    int   `json:"h_pos"`
	Seed    int64 `json:"seed"`
	OriginX int   `json:"origin_x"`
	OriginZ int   `json:"origin_z"`
}

type diskIglooPiece struct {
	TemplateName string `json:"template_name"`
	Pos          [3]int `json:"pos"`
	Rotation     int    `json:"rotation"`
	Pivot        [3]int `json:"pivot"`
	Offset       [3]int `json:"offset"`
	PlacedY      int    `json:"placed_y"`
}

type diskOceanRuinPiece struct {
	TemplateName string  `json:"template_name"`
	Pos          [3]int  `json:"pos"`
	Rotation     int     `json:"rotation"`
	Integrity    float32 `json:"integrity"`
	IsWarm       bool    `json:"is_warm,omitempty"`
	IsLarge      bool    `json:"is_large,omitempty"`
	Seed         int64   `json:"seed"`
}

type diskFortressPiece struct {
	Kind     uint8 `json:"kind"`
	Dir      uint8 `json:"dir"`
	MinX     int   `json:"min_x"`
	MinY     int   `json:"min_y"`
	MinZ     int   `json:"min_z"`
	MaxX     int   `json:"max_x"`
	MaxY     int   `json:"max_y"`
	MaxZ     int   `json:"max_z"`
	SelfSeed int32 `json:"self_seed,omitempty"`
	HasChest bool  `json:"has_chest,omitempty"`
}

// diskRuinedPortal 是 structurePiece.ruinedPortal 的磁盘表示。除三个
// postProcess 标志外还保存 setup 快照：BlockAge 的随机流只由 origin/模板
// 坐标决定，Blackstone 与 rule 表只由这些 setup 字段决定，因此重启后重新
// 应用 applyRuinedPortalSetupProcessors 能重建与首次生成一致的模板。
type diskRuinedPortal struct {
	Placement             string  `json:"placement,omitempty"`
	Mossiness             float32 `json:"mossiness,omitempty"`
	Cold                  bool    `json:"cold,omitempty"`
	ReplaceWithBlackstone bool    `json:"replace_with_blackstone,omitempty"`
	AirPocket             bool    `json:"air_pocket,omitempty"`
	Overgrown             bool    `json:"overgrown,omitempty"`
	Vines                 bool    `json:"vines,omitempty"`
}

type diskStructureJunction struct {
	Point [3]int `json:"point"`
	Owner [6]int `json:"owner"`
}

type diskStructureBlock struct {
	Pos    [3]int                `json:"pos"`
	State  SurfaceBlock          `json:"state"`
	Entity *GeneratedBlockEntity `json:"entity,omitempty"`
}

func (s *structureStartStore) path(key structureStartKey) string {
	if s == nil || s.dir == "" {
		return ""
	}
	dimension := key.dimension
	if dimension == "" {
		// 兼容手工构造的键（测试/旧调用点）：缺省为主世界。
		dimension = "overworld"
	}
	if strings.ContainsAny(dimension, `/\`) || strings.Contains(dimension, "..") || dimension == "." {
		return ""
	}
	var buf [128]byte
	b := append(buf[:0], dimension...)
	b = append(b, '_')
	b = strconv.AppendInt(b, key.seed, 10)
	b = append(b, '_')
	b = strconv.AppendInt(b, int64(key.set), 10)
	b = append(b, '_')
	b = strconv.AppendInt(b, int64(key.originX), 10)
	b = append(b, '_')
	b = strconv.AppendInt(b, int64(key.originZ), 10)
	b = append(b, ".json"...)
	return filepath.Join(s.dir, string(b))
}

const (
	maxStructureStartFileBytes = 64 << 20
	maxStructureBoxSpan        = 4096
)

func validDiskBox(minX, minY, minZ, maxX, maxY, maxZ int) bool {
	return int64(maxX)-int64(minX) >= 0 && int64(maxX)-int64(minX) <= maxStructureBoxSpan &&
		int64(maxY)-int64(minY) >= 0 && int64(maxY)-int64(minY) <= maxStructureBoxSpan &&
		int64(maxZ)-int64(minZ) >= 0 && int64(maxZ)-int64(minZ) <= maxStructureBoxSpan
}

func validTemplateRotation(r int) bool {
	return r >= int(rotateNone) && r <= int(rotateCounterClockwise90)
}

func (s *structureStartStore) load(key structureStartKey, runtime *structureRuntime) (*structureStart, bool) {
	if s == nil || s.dir == "" {
		return nil, false
	}
	p := s.path(key)
	if p == "" {
		return nil, false
	}
	lfi, err := os.Lstat(p)
	if err != nil || !lfi.Mode().IsRegular() || lfi.Size() > maxStructureStartFileBytes {
		return nil, false
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxStructureStartFileBytes {
		return nil, false
	}
	var raw []byte
	if size := info.Size(); size > 0 {
		buf := make([]byte, size+1)
		n, err := io.ReadFull(f, buf)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return nil, false
		}
		raw = buf[:n]
	} else {
		var err error
		raw, err = io.ReadAll(io.LimitReader(f, maxStructureStartFileBytes+1))
		if err != nil {
			return nil, false
		}
	}
	if len(raw) > maxStructureStartFileBytes {
		return nil, false
	}
	var disk diskStructureStart
	if err := json.Unmarshal(raw, &disk); err != nil {
		return nil, false
	}
	start := &structureStart{
		pieces:    make([]structurePiece, 0, len(disk.Pieces)),
		junctions: make([]structureJunction, 0, len(disk.Junctions)),
	}
	for _, item := range disk.Junctions {
		if !validDiskBox(item.Owner[0], item.Owner[1], item.Owner[2], item.Owner[3], item.Owner[4], item.Owner[5]) {
			return nil, false
		}
		start.junctions = append(start.junctions, structureJunction{
			point: beardBox{
				MinX: item.Point[0], MinY: item.Point[1], MinZ: item.Point[2],
				MaxX: item.Point[0], MaxY: item.Point[1], MaxZ: item.Point[2],
			},
			owner: beardBox{
				MinX: item.Owner[0], MinY: item.Owner[1], MinZ: item.Owner[2],
				MaxX: item.Owner[3], MaxY: item.Owner[4], MaxZ: item.Owner[5],
			},
		})
	}
	for _, item := range disk.Pieces {
		if !validTemplateRotation(item.Rotation) {
			return nil, false
		}
		piece := structurePiece{
			name:              item.Name,
			origin:            item.Origin,
			rotation:          templateRotation(item.Rotation),
			mirror:            item.Mirror,
			mansionMirrorZ:    item.MansionMirrorZ,
			processors:        item.Processors,
			projection:        item.Projection,
			placeAir:          item.PlaceAir,
			feature:           item.Feature,
			terrainAdaptation: item.TerrainAdaptation,
			groundLevelDelta:  item.GroundLevelDelta,
			generationDepth:   item.GenerationDepth,
			materialized:      item.Materialized,
			size:              item.Size,
		}
		if len(item.BeardBoxes) > 0 {
			piece.beardBoxes = make([]beardBox, 0, len(item.BeardBoxes))
			for _, b := range item.BeardBoxes {
				if !validDiskBox(b[0], b[1], b[2], b[3], b[4], b[5]) {
					return nil, false
				}
				piece.beardBoxes = append(piece.beardBoxes, beardBox{MinX: b[0], MinY: b[1], MinZ: b[2], MaxX: b[3], MaxY: b[4], MaxZ: b[5]})
			}
		}
		if item.TemplatePosition != nil {
			piece.position = *item.TemplatePosition
		}
		if item.Template != "" && !item.Materialized {
			template, err := runtime.data.ParsedTemplate(item.Template)
			if err != nil {
				return nil, false
			}
			piece.template = template
			piece.templateName = item.Template
			if piece.processors != "" {
				random := newLegacyRandom(int64(piece.origin[0])*31 + int64(piece.origin[1])*17 + int64(piece.origin[2])*13)
				piece.template = runtime.applyProcessorList(piece.template, piece.processors, random)
			}
		} else {
			piece.blocks = make([]structureBlockPlacement, 0, len(item.Blocks))
			for _, block := range item.Blocks {
				piece.blocks = append(piece.blocks, structureBlockPlacement{
					pos: block.Pos, state: block.State, entity: block.Entity,
				})
			}
			piece.size = item.Size
		}
		if item.RuinedPortal != nil {
			if math.IsNaN(float64(item.RuinedPortal.Mossiness)) || math.IsInf(float64(item.RuinedPortal.Mossiness), 0) {
				return nil, false
			}
			restoreRuinedPortalPostProcess(&piece, *item.RuinedPortal)
		}
		if item.Fortress != nil {
			ft := item.Fortress
			if ft.Kind > uint8(fortStairsRoom) || ft.Dir > uint8(fortWest) ||
				!validDiskBox(ft.MinX, ft.MinY, ft.MinZ, ft.MaxX, ft.MaxY, ft.MaxZ) {
				return nil, false
			}
			piece.fortress = &fortressPieceData{
				kind: fortPieceKind(ft.Kind),
				dir:  fortDir(ft.Dir),
				box: fortBox{
					minX: ft.MinX, minY: ft.MinY, minZ: ft.MinZ,
					maxX: ft.MaxX, maxY: ft.MaxY, maxZ: ft.MaxZ,
				},
				selfSeed: ft.SelfSeed,
				hasChest: ft.HasChest,
			}
		}
		if item.Stronghold != nil {
			sh := item.Stronghold
			if sh.Kind > uint8(shFillerCorridor) || sh.Dir > uint8(fortWest) || sh.EntryDoor > uint8(shDoorIron) ||
				!validDiskBox(sh.MinX, sh.MinY, sh.MinZ, sh.MaxX, sh.MaxY, sh.MaxZ) {
				return nil, false
			}
			piece.stronghold = &strongholdPieceData{
				kind: shPieceKind(sh.Kind), dir: fortDir(sh.Dir),
				box:      fortBox{minX: sh.MinX, minY: sh.MinY, minZ: sh.MinZ, maxX: sh.MaxX, maxY: sh.MaxY, maxZ: sh.MaxZ},
				genDepth: sh.GenDepth, entryDoor: shDoorType(sh.EntryDoor),
				leftExit: sh.LeftExit, rightExit: sh.RightExit, leftHigh: sh.LeftHigh, rightHigh: sh.RightHigh,
				roomType: sh.RoomType, isSource: sh.IsSource, isTall: sh.IsTall, steps: sh.Steps,
			}
		}
		if item.Mineshaft != nil {
			ms := item.Mineshaft
			if ms.Kind > uint8(msStairs) || ms.Dir > uint8(fortWest) || ms.CrossDir > uint8(fortWest) ||
				!validDiskBox(ms.MinX, ms.MinY, ms.MinZ, ms.MaxX, ms.MaxY, ms.MaxZ) {
				return nil, false
			}
			var entrances []fortBox
			if len(ms.Entrances) > 0 {
				entrances = make([]fortBox, 0, len(ms.Entrances))
				for _, e := range ms.Entrances {
					if !validDiskBox(e[0], e[1], e[2], e[3], e[4], e[5]) {
						return nil, false
					}
					entrances = append(entrances, fortBox{minX: e[0], minY: e[1], minZ: e[2], maxX: e[3], maxY: e[4], maxZ: e[5]})
				}
			}
			piece.mineshaft = &mineshaftPieceData{
				kind: msPieceKind(ms.Kind), mesa: ms.Mesa, hasDir: ms.HasDir, dir: fortDir(ms.Dir),
				box:      fortBox{minX: ms.MinX, minY: ms.MinY, minZ: ms.MinZ, maxX: ms.MaxX, maxY: ms.MaxY, maxZ: ms.MaxZ},
				genDepth: ms.GenDepth, crossDir: fortDir(ms.CrossDir), isTwoFloored: ms.IsTwoFloored,
				hasRails: ms.HasRails, hasSpiders: ms.HasSpiders, numSections: ms.NumSections, entrances: entrances,
			}
		}
		if item.Scattered != nil {
			sc := item.Scattered
			if sc.Kind < uint8(scatteredSwampHut) || sc.Kind > uint8(scatteredJungleTemple) || sc.Dir > uint8(fortWest) ||
				!validDiskBox(sc.MinX, sc.MinY, sc.MinZ, sc.MaxX, sc.MaxY, sc.MaxZ) {
				return nil, false
			}
			piece.scattered = &scatteredPieceData{
				kind: scatteredPieceKind(sc.Kind), dir: fortDir(sc.Dir),
				box:   fortBox{minX: sc.MinX, minY: sc.MinY, minZ: sc.MinZ, maxX: sc.MaxX, maxY: sc.MaxY, maxZ: sc.MaxZ},
				width: sc.Width, height: sc.Height, depth: sc.Depth, hPos: sc.HPos,
				seed: sc.Seed, originX: sc.OriginX, originZ: sc.OriginZ,
			}
		}
		if item.Igloo != nil {
			ig := item.Igloo
			if !validTemplateRotation(ig.Rotation) {
				return nil, false
			}
			piece.igloo = &iglooPieceData{
				templateName: ig.TemplateName, pos: ig.Pos, rotation: templateRotation(ig.Rotation),
				pivot: ig.Pivot, offset: ig.Offset, placedY: ig.PlacedY,
			}
		}
		if item.OceanRuin != nil {
			orp := item.OceanRuin
			if !validTemplateRotation(orp.Rotation) || math.IsNaN(float64(orp.Integrity)) || math.IsInf(float64(orp.Integrity), 0) {
				return nil, false
			}
			piece.oceanRuin = &oceanRuinPieceData{
				templateName: orp.TemplateName, pos: orp.Pos, rotation: templateRotation(orp.Rotation),
				integrity: orp.Integrity, isWarm: orp.IsWarm, isLarge: orp.IsLarge, seed: orp.Seed,
			}
		}
		if item.Monument != nil {
			var ok bool
			piece.monument, ok = restoreMonument(*item.Monument)
			if !ok {
				return nil, false
			}
		}
		start.pieces = append(start.pieces, piece)
	}
	return start, true
}

// restoreRuinedPortalPostProcess 在重启读回时重建废弃传送门的 setup
// processor 与 postProcess 标志。模板已经按名字重新解析并应用过普通
// processor_list；这里再叠加 BlockAge/Blackstone/rule 处理器，结果与首次
// 生成确定性地一致（BlockAge 的随机流由 origin/模板坐标决定）。
func restoreRuinedPortalPostProcess(piece *structurePiece, disk diskRuinedPortal) {
	setup := ruinedPortalSetup{
		Placement:             disk.Placement,
		Mossiness:             disk.Mossiness,
		Overgrown:             disk.Overgrown,
		Vines:                 disk.Vines,
		ReplaceWithBlackstone: disk.ReplaceWithBlackstone,
	}
	if piece.template != nil {
		applyRuinedPortalSetupProcessors(piece, setup, disk.AirPocket, disk.Cold)
		return
	}
	piece.ruinedPortal = &ruinedPortalPostProcess{
		airPocket:             disk.AirPocket,
		overgrown:             disk.Overgrown,
		vines:                 disk.Vines,
		placement:             disk.Placement,
		mossiness:             disk.Mossiness,
		cold:                  disk.Cold,
		replaceWithBlackstone: disk.ReplaceWithBlackstone,
	}
}

func (s *structureStartStore) save(key structureStartKey, start *structureStart) {
	if s == nil || s.dir == "" || start == nil {
		return
	}
	disk := diskStructureStart{
		Pieces:    make([]diskStructurePiece, 0, len(start.pieces)),
		Junctions: make([]diskStructureJunction, 0, len(start.junctions)),
	}
	for _, junction := range start.junctions {
		disk.Junctions = append(disk.Junctions, diskStructureJunction{
			Point: [3]int{junction.point.MinX, junction.point.MinY, junction.point.MinZ},
			Owner: [6]int{
				junction.owner.MinX, junction.owner.MinY, junction.owner.MinZ,
				junction.owner.MaxX, junction.owner.MaxY, junction.owner.MaxZ,
			},
		})
	}
	for _, piece := range start.pieces {
		item := diskStructurePiece{
			Name:              piece.name,
			Origin:            piece.origin,
			Rotation:          int(piece.rotation),
			Mirror:            piece.mirror,
			Processors:        piece.processors,
			Projection:        piece.projection,
			PlaceAir:          piece.placeAir,
			Feature:           piece.feature,
			TerrainAdaptation: piece.terrainAdaptation,
			GroundLevelDelta:  piece.groundLevelDelta,
			GenerationDepth:   piece.generationDepth,
			Size:              piece.size,
			Template:          piece.templateName,
		}
		if isMansionPiece(piece) || isEndCityPiece(piece) {
			item.TemplatePosition = &piece.position
			item.MansionMirrorZ = piece.mansionMirrorZ
		}
		if len(piece.beardBoxes) > 0 {
			item.BeardBoxes = make([][6]int, 0, len(piece.beardBoxes))
			for _, b := range piece.beardBoxes {
				item.BeardBoxes = append(item.BeardBoxes, [6]int{b.MinX, b.MinY, b.MinZ, b.MaxX, b.MaxY, b.MaxZ})
			}
		}
		if piece.monument != nil {
			item.Monument = snapshotMonument(piece.monument)
		}
		if piece.stronghold != nil {
			sh := piece.stronghold
			item.Stronghold = &diskStrongholdPiece{
				Kind: uint8(sh.kind), Dir: uint8(sh.dir),
				MinX: sh.box.minX, MinY: sh.box.minY, MinZ: sh.box.minZ,
				MaxX: sh.box.maxX, MaxY: sh.box.maxY, MaxZ: sh.box.maxZ,
				GenDepth: sh.genDepth, EntryDoor: uint8(sh.entryDoor),
				LeftExit: sh.leftExit, RightExit: sh.rightExit, LeftHigh: sh.leftHigh, RightHigh: sh.rightHigh,
				RoomType: sh.roomType, IsSource: sh.isSource, IsTall: sh.isTall, Steps: sh.steps,
			}
		}
		if piece.mineshaft != nil {
			ms := piece.mineshaft
			var entrances [][6]int
			if len(ms.entrances) > 0 {
				entrances = make([][6]int, 0, len(ms.entrances))
				for _, e := range ms.entrances {
					entrances = append(entrances, [6]int{e.minX, e.minY, e.minZ, e.maxX, e.maxY, e.maxZ})
				}
			}
			item.Mineshaft = &diskMineshaftPiece{
				Kind: uint8(ms.kind), Mesa: ms.mesa, HasDir: ms.hasDir, Dir: uint8(ms.dir),
				MinX: ms.box.minX, MinY: ms.box.minY, MinZ: ms.box.minZ,
				MaxX: ms.box.maxX, MaxY: ms.box.maxY, MaxZ: ms.box.maxZ,
				GenDepth: ms.genDepth, CrossDir: uint8(ms.crossDir), IsTwoFloored: ms.isTwoFloored,
				HasRails: ms.hasRails, HasSpiders: ms.hasSpiders, NumSections: ms.numSections, Entrances: entrances,
			}
		}
		if piece.scattered != nil {
			sc := piece.scattered
			item.Scattered = &diskScatteredPiece{
				Kind: uint8(sc.kind), Dir: uint8(sc.dir),
				MinX: sc.box.minX, MinY: sc.box.minY, MinZ: sc.box.minZ,
				MaxX: sc.box.maxX, MaxY: sc.box.maxY, MaxZ: sc.box.maxZ,
				Width: sc.width, Height: sc.height, Depth: sc.depth, HPos: sc.hPos,
				Seed: sc.seed, OriginX: sc.originX, OriginZ: sc.originZ,
			}
		}
		if piece.igloo != nil {
			ig := piece.igloo
			item.Igloo = &diskIglooPiece{
				TemplateName: ig.templateName, Pos: ig.pos, Rotation: int(ig.rotation),
				Pivot: ig.pivot, Offset: ig.offset, PlacedY: ig.placedY,
			}
		}
		if piece.oceanRuin != nil {
			orp := piece.oceanRuin
			item.OceanRuin = &diskOceanRuinPiece{
				TemplateName: orp.templateName, Pos: orp.pos, Rotation: int(orp.rotation),
				Integrity: orp.integrity, IsWarm: orp.isWarm, IsLarge: orp.isLarge, Seed: orp.seed,
			}
		}
		if piece.fortress != nil {
			f := piece.fortress
			item.Fortress = &diskFortressPiece{
				Kind: uint8(f.kind), Dir: uint8(f.dir),
				MinX: f.box.minX, MinY: f.box.minY, MinZ: f.box.minZ,
				MaxX: f.box.maxX, MaxY: f.box.maxY, MaxZ: f.box.maxZ,
				SelfSeed: f.selfSeed, HasChest: f.hasChest,
			}
		}
		if piece.ruinedPortal != nil {
			item.RuinedPortal = &diskRuinedPortal{
				Placement:             piece.ruinedPortal.placement,
				Mossiness:             piece.ruinedPortal.mossiness,
				Cold:                  piece.ruinedPortal.cold,
				ReplaceWithBlackstone: piece.ruinedPortal.replaceWithBlackstone,
				AirPocket:             piece.ruinedPortal.airPocket,
				Overgrown:             piece.ruinedPortal.overgrown,
				Vines:                 piece.ruinedPortal.vines,
			}
		}
		blocks := piece.blocks
		if piece.template != nil && (piece.processors != "" || piece.materialized) && len(piece.template.rules) == 0 {
			// processor_list / RotProcessor 结果依赖随机流；直接保存处理后的
			// 方块，避免重启后用不同随机状态重新处理模板导致结构不同。
			item.Materialized = true
			blocks = materializeTemplatePiece(piece)
		}
		if len(blocks) > 0 {
			item.Blocks = make([]diskStructureBlock, 0, len(blocks))
			for _, block := range blocks {
				var entity *GeneratedBlockEntity
				if block.entity != nil {
					copy := *block.entity
					entity = &copy
				}
				item.Blocks = append(item.Blocks, diskStructureBlock{Pos: block.pos, State: block.state, Entity: entity})
			}
		}
		disk.Pieces = append(disk.Pieces, item)
	}
	raw, err := json.Marshal(disk)
	if err != nil {
		return
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return
	}
	path := s.path(key)
	temp, err := os.CreateTemp(s.dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return
	}
	tempName := temp.Name()
	if _, err := temp.Write(raw); err != nil {
		_ = temp.Close()
		_ = os.Remove(tempName)
		return
	}
	if err := temp.Close(); err != nil {
		_ = os.Remove(tempName)
		return
	}
	if err := os.Rename(tempName, path); err != nil {
		_ = os.Remove(tempName)
	}
}

// materializeTemplatePiece 把已经应用 processor 的模板展开成绝对坐标方块，
// 用于持久化依赖随机流的 processor 结果。
func materializeTemplatePiece(piece structurePiece) []structureBlockPlacement {
	if piece.template == nil {
		return piece.blocks
	}
	result := make([]structureBlockPlacement, 0, len(piece.template.Blocks))
	random := newLegacyRandom(int64(piece.origin[0])*31 + int64(piece.origin[1])*17 + int64(piece.origin[2])*13)
	for _, block := range piece.template.Blocks {
		if block.State < 0 || block.State >= len(piece.template.Palette) {
			continue
		}
		state := piece.template.Palette[block.State]
		if state.Name == "minecraft:jigsaw" {
			if final, ok := nbtStringValue(block.NBT["final_state"]); ok {
				if parsed, err := parseSimpleBlockState(final); err == nil {
					state = parsed
				} else {
					continue
				}
			} else {
				continue
			}
		}
		if state.Name == "minecraft:structure_void" || state.Name == "minecraft:structure_block" {
			continue
		}
		pos := transformTemplatePos(block.Pos, piece.template.Size, piece.rotation, piece.mirror)
		placement := structureBlockPlacement{
			pos:   [3]int{piece.origin[0] + pos[0], piece.origin[1] + pos[1], piece.origin[2] + pos[2]},
			state: state,
		}
		if entity, ok := generatedBlockEntityFromNBT(state.Name, block.NBT); ok {
			entity.Type = blockEntityTypeName(entity.Type)
			initLootBlockEntity(&entity, random)
			placement.entity = &entity
		}
		result = append(result, placement)
	}
	return result
}

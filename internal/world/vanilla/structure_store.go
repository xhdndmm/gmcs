//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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
	return filepath.Join(s.dir,
		fmt.Sprintf("%s_%d_%d_%d_%d.json", dimension, key.seed, key.set, key.originX, key.originZ))
}

func (s *structureStartStore) load(key structureStartKey, runtime *structureRuntime) (*structureStart, bool) {
	if s == nil || s.dir == "" {
		return nil, false
	}
	raw, err := os.ReadFile(s.path(key))
	if err != nil {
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
			restoreRuinedPortalPostProcess(&piece, *item.RuinedPortal)
		}
		if item.Fortress != nil {
			piece.fortress = &fortressPieceData{
				kind: fortPieceKind(item.Fortress.Kind),
				dir:  fortDir(item.Fortress.Dir),
				box: fortBox{
					minX: item.Fortress.MinX, minY: item.Fortress.MinY, minZ: item.Fortress.MinZ,
					maxX: item.Fortress.MaxX, maxY: item.Fortress.MaxY, maxZ: item.Fortress.MaxZ,
				},
				selfSeed: item.Fortress.SelfSeed,
				hasChest: item.Fortress.HasChest,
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
		for _, block := range blocks {
			var entity *GeneratedBlockEntity
			if block.entity != nil {
				copy := *block.entity
				entity = &copy
			}
			item.Blocks = append(item.Blocks, diskStructureBlock{Pos: block.pos, State: block.state, Entity: entity})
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

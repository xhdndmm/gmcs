//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 服务端地图数据（对应原版 MapItemSavedData）。
//
// gmcs 的地图不是原版 MapItemSavedData 的 Java 对象：每个地图 ID 保存一个
// 128×128 的当前缩放级别颜色数组、中心、维度与锁定状态，随 maps.json
// 原子持久化。空地图首次使用时分配 ID；已填充地图每次使用（以及每 2 秒
// 手持时）从世界最高方块采样并下发 Map Item Data。
//
// 客户端地图颜色格式：低 2 位是明暗，高 6 位是 MapColor ID。颜色数组按
// x 外层、z 内层排列，与客户端 fmw$c.apply 的 colors[x + z*width] 一致。
const (
	mapFilePixels = 128
	mapFileName   = "maps.json"
	// mapMaxScale 对应原版地图缩放 0..4（1:1 到 1:16）。
	mapMaxScale = 4
	// mapUpdateInterval 是手持地图的周期刷新间隔（tick）。完整 128×128
	// 采样约 1 ms；5 秒一次可显著降低大量玩家同时持图时的 Tick 峰值。
	mapUpdateInterval = 100
)

// mapBanner 对应原版 MapItemSavedData 的 banners 条目（MapBanner）。
type mapBanner struct {
	Pos   [3]int32 `json:"pos"`
	Color int32    `json:"color"`
	Name  string   `json:"name,omitempty"`
}

// mapFrame 对应原版 MapItemSavedData 的 frames 条目（MapFrame）。
type mapFrame struct {
	Pos      [3]int32 `json:"pos"`
	Rotation int32    `json:"rotation"`
	EntityID int32    `json:"entity_id"`
}

type mapState struct {
	dirty     bool  `json:"-"`
	ID        int32 `json:"id"`
	Scale     int32 `json:"scale"`
	Locked    bool  `json:"locked"`
	Dimension int   `json:"dimension"`
	CenterX   int32 `json:"center_x"`
	CenterZ   int32 `json:"center_z"`
	// Colors 是 128×128 的当前缩放级别像素（长度固定）。
	Colors []byte `json:"colors"`
	// 以下字段对应原版 MapItemSavedData 的同类字段，随 maps.json 与
	// data/map_<id>.dat 往返；当前 gmcs 只持久化，不在服务端逻辑中消费。
	TrackingPosition  bool        `json:"tracking_position,omitempty"`
	UnlimitedTracking bool        `json:"unlimited_tracking,omitempty"`
	Banners           []mapBanner `json:"banners,omitempty"`
	Frames            []mapFrame  `json:"frames,omitempty"`
}

type mapFile struct {
	NextID int32       `json:"next_id"`
	Maps   []*mapState `json:"maps"`
}

// mapBaseColor 返回方块名对应的 MapColor ID（见原版 MapColor）。
// 未列出的方块回退到石头色；空气/洞穴空气为 0（透明）。
var mapBaseColors = map[string]byte{
	"minecraft:air": 0, "minecraft:cave_air": 0, "minecraft:void_air": 0,
	"minecraft:water": 12, "minecraft:lava": 4, "minecraft:fire": 4,
	"minecraft:grass_block": 1, "minecraft:short_grass": 7, "minecraft:tall_grass": 7,
	"minecraft:fern": 7, "minecraft:large_fern": 7,
	"minecraft:sand": 2, "minecraft:sandstone": 2, "minecraft:red_sand": 15,
	"minecraft:snow": 8, "minecraft:snow_block": 8, "minecraft:powder_snow": 8,
	"minecraft:ice": 5, "minecraft:packed_ice": 5, "minecraft:blue_ice": 5,
	"minecraft:clay": 9, "minecraft:dirt": 10, "minecraft:coarse_dirt": 10,
	"minecraft:rooted_dirt": 10, "minecraft:podzol": 34, "minecraft:mycelium": 34,
	"minecraft:moss_block": 7, "minecraft:moss_carpet": 7,
	"minecraft:stone": 11, "minecraft:cobblestone": 11, "minecraft:andesite": 11,
	"minecraft:diorite": 14, "minecraft:granite": 10, "minecraft:deepslate": 11,
	"minecraft:tuff": 11, "minecraft:calcite": 14, "minecraft:quartz_block": 14,
	"minecraft:bedrock": 11, "minecraft:obsidian": 29, "minecraft:crying_obsidian": 29,
	"minecraft:netherrack": 35, "minecraft:soul_sand": 26, "minecraft:soul_soil": 26,
	"minecraft:end_stone": 14, "minecraft:purpur_block": 16,
	"minecraft:glass": 5, "minecraft:tinted_glass": 29,
	"minecraft:iron_block": 6, "minecraft:gold_block": 30, "minecraft:diamond_block": 31,
	"minecraft:emerald_block": 33, "minecraft:lapis_block": 32, "minecraft:netherite_block": 29,
	"minecraft:coal_ore": 11, "minecraft:iron_ore": 11, "minecraft:copper_ore": 11,
	"minecraft:gold_ore": 11, "minecraft:redstone_ore": 11, "minecraft:lapis_ore": 11,
	"minecraft:diamond_ore": 11, "minecraft:emerald_ore": 11,
}

func mapBaseColor(name string) byte {
	if color, ok := mapBaseColors[name]; ok {
		return color
	}
	switch {
	case strings.HasSuffix(name, "_planks"), strings.HasSuffix(name, "_log"),
		strings.HasSuffix(name, "_wood"), strings.HasSuffix(name, "_stem"),
		strings.HasSuffix(name, "_hyphae"):
		return 13
	case strings.HasSuffix(name, "_leaves"):
		return 7
	case strings.HasSuffix(name, "_wool"), strings.HasSuffix(name, "_concrete"),
		strings.HasSuffix(name, "_terracotta"), strings.HasSuffix(name, "_stained_glass"):
		return 3
	case strings.HasSuffix(name, "_ore"):
		return 11
	case strings.Contains(name, "copper"), strings.Contains(name, "iron"),
		strings.Contains(name, "gold"), strings.Contains(name, "netherite"):
		return 6
	case strings.Contains(name, "flower"), strings.Contains(name, "tulip"),
		strings.Contains(name, "daisy"), strings.Contains(name, "crop"),
		strings.Contains(name, "wheat"), strings.Contains(name, "carrot"),
		strings.Contains(name, "potato"), strings.Contains(name, "beetroot"):
		return 7
	}
	return 11 // stone
}

// mapBaseColorByState 缓存每个方块状态的 MapColor 基色。地图每次刷新要采样
// 128×128 个方块；原先逐像素调用 BlockNameByState（二分）与字符串前缀匹配，
// 现在只在首次构建时计算约 3 万个状态。
var mapBaseColorByState = sync.OnceValue(func() []byte {
	colors := make([]byte, registry.BlockLightStateCount)
	for state := uint16(0); state < registry.BlockLightStateCount; state++ {
		name, ok := registry.BlockNameByState(state)
		if !ok {
			continue
		}
		colors[state] = mapBaseColor(name)
	}
	return colors
})

func mapStateBaseColor(state uint16) byte {
	colors := mapBaseColorByState()
	if int(state) >= len(colors) {
		return 0
	}
	return colors[state]
}

const mapBrightBaseColorMask uint64 = (1 << 5) | (1 << 8) | (1 << 12)

// mapPixelColor 返回顶面方块的 MapColor 编码（低 2 位明暗）。
func mapPixelColor(state uint16, y int) byte {
	base := mapStateBaseColor(state)
	if base == 0 {
		return 0
	}
	var shade byte
	if mapBrightBaseColorMask&(uint64(1)<<(base&63)) == 0 {
		if y >= 100 {
			shade = 2
		} else if y < 40 {
			shade = 0
		} else {
			shade = 1
		}
	}
	return base<<2 | shade
}

// loadMaps 读取 maps.json；文件不存在时保持空表。
func (s *Server) loadMaps() error {
	path := filepath.Join(s.config.WorldDir, mapFileName)
	content, err := readRegularFileBounded(path, maxJSONBackupFileSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s.loadMapsFromVanillaData()
		}
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	var file mapFile
	if err := json.Unmarshal(content, &file); err != nil {
		return fmt.Errorf("解析 %s：%w", path, err)
	}
	s.mapMu.Lock()
	defer s.mapMu.Unlock()
	if s.maps == nil {
		s.maps = make(map[int32]*mapState)
	}
	next := file.NextID
	if next < 0 {
		next = 0
	}
	for _, state := range file.Maps {
		if state == nil || state.ID < 0 {
			continue
		}
		if _, exists := s.maps[state.ID]; !exists && len(s.maps) >= maxGlobalMaps {
			break
		}
		state.Scale = clampMapScale(state.Scale)
		if len(state.Colors) != mapFilePixels*mapFilePixels {
			colors := make([]byte, mapFilePixels*mapFilePixels)
			copy(colors, state.Colors)
			state.Colors = colors
		}
		if len(state.Banners) > maxVanillaMapDecorations {
			state.Banners = state.Banners[:maxVanillaMapDecorations]
		}
		if len(state.Frames) > maxVanillaMapDecorations {
			state.Frames = state.Frames[:maxVanillaMapDecorations]
		}
		s.maps[state.ID] = state
		if state.ID >= next && state.ID < math.MaxInt32 {
			next = state.ID + 1
		}
	}
	s.nextMapID = next
	slog.Info("loaded map data", "maps", len(s.maps), "nextId", next)
	return nil
}

// saveMaps 原子写入 maps.json。
func (s *Server) saveMaps() error {
	s.mapMu.Lock()
	file := mapFile{NextID: s.nextMapID, Maps: make([]*mapState, 0, len(s.maps))}
	var dirtyIDs map[int32]bool
	for _, state := range s.maps {
		copyState := *state
		copyState.Colors = append([]byte(nil), state.Colors...)
		file.Maps = append(file.Maps, &copyState)
		if state.dirty {
			if dirtyIDs == nil {
				dirtyIDs = make(map[int32]bool)
			}
			dirtyIDs[state.ID] = true
			state.dirty = false
		}
	}
	s.mapMu.Unlock()

	// 没有地图时不创建目录/文件：/save-all 在无世界、无地图的测试
	// 环境中仍应成功。
	if len(file.Maps) == 0 && file.NextID == 0 {
		return nil
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return err
	}
	content = append(content, '\n')
	path := filepath.Join(s.config.WorldDir, mapFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("创建地图目录：%w", err)
	}
	levelSaveMu.Lock()
	defer levelSaveMu.Unlock()
	if err := writeAtomicFile(path, content, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	// 仅增量写出脏地图或尚未落盘的原版 data/map_<id>.dat，避免每次保存全量重写所有地图。
	for _, state := range file.Maps {
		if !dirtyIDs[state.ID] {
			datPath := filepath.Join(s.config.WorldDir, "data", "map_"+strconv.FormatInt(int64(state.ID), 10)+".dat")
			if _, err := os.Stat(datPath); err == nil {
				continue
			}
		}
		if err := writeVanillaMapDat(s.config.WorldDir, state); err != nil {
			return err
		}
	}
	return nil
}

func mapDimensionName(dim int) string {
	switch world.Dimension(dim) {
	case world.DimensionNether:
		return "minecraft:the_nether"
	case world.DimensionEnd:
		return "minecraft:the_end"
	default:
		return "minecraft:overworld"
	}
}

func mapDimensionFromNBT(value any) (int, bool) {
	switch v := value.(type) {
	case string:
		switch strings.TrimPrefix(v, "minecraft:") {
		case "the_nether", "nether":
			return int(world.DimensionNether), true
		case "the_end", "end":
			return int(world.DimensionEnd), true
		default:
			return int(world.DimensionOverworld), true
		}
	case int8:
		return int(v) & 0xff, true
	case int16:
		return int(v) & 0xff, true
	case int32:
		return int(v) & 0xff, true
	}
	return 0, false
}

// mapNBTInt 从 NBT 数值标签读取 int32（兼容 byte/short/int）。
func mapNBTInt(value any) (int32, bool) {
	switch v := value.(type) {
	case int8:
		return int32(v), true
	case int16:
		return int32(v), true
	case int32:
		return v, true
	case int64:
		return int32(v), true
	}
	return 0, false
}

// mapNBTBool 从原版常用的 byte/bool 标志读取布尔值。
func mapNBTBool(value any) bool {
	switch v := value.(type) {
	case int8:
		return v != 0
	case bool:
		return v
	}
	return false
}

// mapNBTPos 解析原版 BlockPos 的 int 数组（也兼容 int 列表）。
func mapNBTPos(value any) ([3]int32, bool) {
	var out [3]int32
	switch v := value.(type) {
	case []int32:
		if len(v) != 3 {
			return out, false
		}
		out = [3]int32{v[0], v[1], v[2]}
		return out, true
	case []any:
		if len(v) != 3 {
			return out, false
		}
		for i := range v {
			n, ok := mapNBTInt(v[i])
			if !ok {
				return out, false
			}
			out[i] = n
		}
		return out, true
	}
	return out, false
}

const (
	maxVanillaMapDecorations = 256
	maxVanillaMapDatBytes    = 16 << 20
)

// parseVanillaMapBanners 解析原版 banners 列表；字段名大小写均兼容。
func parseVanillaMapBanners(value any) []mapBanner {
	entries, ok := value.([]any)
	if !ok {
		return nil
	}
	capLen := len(entries)
	if capLen > maxVanillaMapDecorations {
		capLen = maxVanillaMapDecorations
	}
	out := make([]mapBanner, 0, capLen)
	for _, raw := range entries {
		if len(out) >= maxVanillaMapDecorations {
			break
		}
		entry, ok := raw.(mcnbt.Compound)
		if !ok {
			continue
		}
		pos, ok := mapNBTPos(entry["Pos"])
		if !ok {
			pos, ok = mapNBTPos(entry["pos"])
		}
		if !ok {
			continue
		}
		color, _ := mapNBTInt(entry["Color"])
		name, _ := entry["Name"].(string)
		if name == "" {
			name, _ = entry["name"].(string)
		}
		out = append(out, mapBanner{Pos: pos, Color: color, Name: name})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseVanillaMapFrames 解析原版 frames 列表。
func parseVanillaMapFrames(value any) []mapFrame {
	entries, ok := value.([]any)
	if !ok {
		return nil
	}
	capLen := len(entries)
	if capLen > maxVanillaMapDecorations {
		capLen = maxVanillaMapDecorations
	}
	out := make([]mapFrame, 0, capLen)
	for _, raw := range entries {
		if len(out) >= maxVanillaMapDecorations {
			break
		}
		entry, ok := raw.(mcnbt.Compound)
		if !ok {
			continue
		}
		pos, ok := mapNBTPos(entry["Pos"])
		if !ok {
			pos, ok = mapNBTPos(entry["pos"])
		}
		if !ok {
			continue
		}
		rotation, _ := mapNBTInt(entry["Rotation"])
		if rotation == 0 {
			rotation, _ = mapNBTInt(entry["rotation"])
		}
		entityID, _ := mapNBTInt(entry["EntityId"])
		if entityID == 0 {
			entityID, _ = mapNBTInt(entry["entityId"])
		}
		out = append(out, mapFrame{Pos: pos, Rotation: rotation, EntityID: entityID})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func writeVanillaMapDat(worldDir string, state *mapState) error {
	if worldDir == "" || state == nil || state.ID < 0 {
		return nil
	}
	colors := state.Colors
	if len(colors) != mapFilePixels*mapFilePixels {
		colors = make([]byte, mapFilePixels*mapFilePixels)
		copy(colors, state.Colors)
	}
	data := mcnbt.Compound{
		"scale":             int8(clampMapScale(state.Scale)),
		"dimension":         mapDimensionName(state.Dimension),
		"locked":            int8(0),
		"trackingPosition":  int8(0),
		"unlimitedTracking": int8(0),
		"xCenter":           state.CenterX,
		"zCenter":           state.CenterZ,
		"colors":            colors,
	}
	if state.Locked {
		data["locked"] = int8(1)
	}
	if state.TrackingPosition {
		data["trackingPosition"] = int8(1)
	}
	if state.UnlimitedTracking {
		data["unlimitedTracking"] = int8(1)
	}
	if len(state.Banners) > 0 {
		list := make([]mcnbt.Compound, 0, len(state.Banners))
		for _, banner := range state.Banners {
			entry := mcnbt.Compound{
				"pos":   []int32{banner.Pos[0], banner.Pos[1], banner.Pos[2]},
				"Color": banner.Color,
			}
			if banner.Name != "" {
				entry["Name"] = banner.Name
			}
			list = append(list, entry)
		}
		data["banners"] = list
	}
	if len(state.Frames) > 0 {
		list := make([]mcnbt.Compound, 0, len(state.Frames))
		for _, frame := range state.Frames {
			list = append(list, mcnbt.Compound{
				"Pos":      []int32{frame.Pos[0], frame.Pos[1], frame.Pos[2]},
				"Rotation": frame.Rotation,
				"EntityId": frame.EntityID,
			})
		}
		data["frames"] = list
	}
	raw, err := mcnbt.Encode(mcnbt.Compound{"DataVersion": vanillaDataVersion, "data": data})
	if err != nil {
		return err
	}
	dir := filepath.Join(worldDir, "data")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建地图数据目录：%w", err)
	}
	path := filepath.Join(dir, "map_"+strconv.FormatInt(int64(state.ID), 10)+".dat")
	if err := writeAtomicFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	return nil
}

// loadMapsFromVanillaData 在 maps.json 缺失时扫描 data/map_*.dat，把原版
// MapItemSavedData NBT 导入内存地图表。
func (s *Server) loadMapsFromVanillaData() error {
	if s.config.WorldDir == "" {
		return nil
	}
	dir := filepath.Join(s.config.WorldDir, "data")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	loaded := 0
	var nextID int32
	s.mapMu.Lock()
	defer s.mapMu.Unlock()
	if s.maps == nil {
		s.maps = make(map[int32]*mapState)
	}
	for _, entry := range entries {
		if len(s.maps) >= maxGlobalMaps {
			break
		}
		name := entry.Name()
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasPrefix(name, "map_") || !strings.HasSuffix(name, ".dat") {
			continue
		}
		idText := strings.TrimSuffix(strings.TrimPrefix(name, "map_"), ".dat")
		parsed, parseErr := strconv.ParseInt(idText, 10, 32)
		if parseErr != nil || parsed < 0 {
			continue
		}
		fullPath := filepath.Join(dir, name)
		raw, readErr := readRegularFileBounded(fullPath, maxVanillaMapDatBytes)
		if readErr != nil {
			continue
		}
		root, decodeErr := mcnbt.Decode(raw)
		if decodeErr != nil {
			continue
		}
		data, ok := root["data"].(mcnbt.Compound)
		if !ok {
			data, ok = root["Data"].(mcnbt.Compound)
		}
		if !ok {
			continue
		}
		state := &mapState{ID: int32(parsed), Colors: make([]byte, mapFilePixels*mapFilePixels)}
		if v, ok := data["scale"].(int8); ok {
			state.Scale = clampMapScale(int32(v))
		} else if v, ok := data["scale"].(int32); ok {
			state.Scale = clampMapScale(v)
		}
		if v, ok := data["locked"].(int8); ok {
			state.Locked = v != 0
		} else if v, ok := data["locked"].(int32); ok {
			state.Locked = v != 0
		}
		if dim, ok := mapDimensionFromNBT(data["dimension"]); ok {
			state.Dimension = dim
		}
		if v, ok := data["xCenter"].(int32); ok {
			state.CenterX = v
		} else if v, ok := data["xCenter"].(int16); ok {
			state.CenterX = int32(v)
		}
		if v, ok := data["zCenter"].(int32); ok {
			state.CenterZ = v
		} else if v, ok := data["zCenter"].(int16); ok {
			state.CenterZ = int32(v)
		}
		if colors, ok := data["colors"].([]byte); ok {
			copy(state.Colors, colors)
		}
		state.TrackingPosition = mapNBTBool(data["trackingPosition"])
		if !state.TrackingPosition {
			state.TrackingPosition = mapNBTBool(data["TrackingPosition"])
		}
		state.UnlimitedTracking = mapNBTBool(data["unlimitedTracking"])
		if !state.UnlimitedTracking {
			state.UnlimitedTracking = mapNBTBool(data["UnlimitedTracking"])
		}
		if banners, ok := data["banners"]; ok {
			state.Banners = parseVanillaMapBanners(banners)
		}
		if frames, ok := data["frames"]; ok {
			state.Frames = parseVanillaMapFrames(frames)
		}
		s.maps[state.ID] = state
		loaded++
		if state.ID >= nextID && state.ID < math.MaxInt32 {
			nextID = state.ID + 1
		}
	}
	if nextID > s.nextMapID {
		s.nextMapID = nextID
	}
	if loaded > 0 {
		slog.Info("loaded vanilla map data", "maps", loaded, "nextId", s.nextMapID)
	}
	return nil
}

func clampMapScale(scale int32) int32 {
	if scale < 0 {
		return 0
	}
	if scale > mapMaxScale {
		return mapMaxScale
	}
	return scale
}

// ensureMapLocked 返回地图；不存在时按给定中心创建。
// 调用方必须持有 mapMu。
const maxGlobalMaps = 4096

func (s *Server) ensureMapLocked(id int32, dim world.Dimension, centerX, centerZ int) *mapState {
	if id < 0 {
		return nil
	}
	if state := s.maps[id]; state != nil {
		return state
	}
	if len(s.maps) >= maxGlobalMaps {
		return nil
	}
	if id >= s.nextMapID && id < math.MaxInt32 {
		s.nextMapID = id + 1
	}
	state := &mapState{
		dirty: true,
		ID:    id, Dimension: int(dim),
		CenterX: int32(centerX), CenterZ: int32(centerZ),
		Colors: make([]byte, mapFilePixels*mapFilePixels),
	}
	s.maps[id] = state
	return state
}

// createMap 分配地图 ID 并创建以玩家所在位置为中心的地图。
func (s *Server) createMap(dim world.Dimension, centerX, centerZ int) *mapState {
	s.mapMu.Lock()
	defer s.mapMu.Unlock()
	if s.maps == nil {
		s.maps = make(map[int32]*mapState)
	}
	if len(s.maps) >= maxGlobalMaps {
		return nil
	}
	id := s.nextMapID
	if id < 0 {
		id = 0
	}
	if s.maps[id] != nil {
		return nil
	}
	state := s.ensureMapLocked(id, dim, centerX, centerZ)
	if state == nil {
		return nil
	}
	if id >= s.nextMapID && id < math.MaxInt32 {
		s.nextMapID = id + 1
	}
	return state
}

// renderMapLocked 从世界最高方块填充 128×128 颜色数组。
// 调用方必须持有 mapMu。
func (s *Server) renderMapLocked(state *mapState) {
	if state == nil {
		return
	}
	dim := world.Dimension(state.Dimension)
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	step := 1 << clampMapScale(state.Scale)
	if len(state.Colors) != mapFilePixels*mapFilePixels {
		state.Colors = make([]byte, mapFilePixels*mapFilePixels)
	}
	baseX := int(state.CenterX) - mapFilePixels/2*step
	baseZ := int(state.CenterZ) - mapFilePixels/2*step
	colorsByState := mapBaseColorByState()
	colorsLen := len(colorsByState)
	var rowCols [world.SectionSize]world.Column
	for z := 0; z < mapFilePixels; z++ {
		wz := baseZ + z*step + step/2
		cz := wz >> 4
		localZ := wz & 15
		rowOffset := z * mapFilePixels
		dst := state.Colors[rowOffset : rowOffset+mapFilePixels]
		_ = dst[mapFilePixels-1]
		lastCX := 0
		haveChunk := false
		var lastChunk *world.Chunk
		for x := 0; x < mapFilePixels; x++ {
			wx := baseX + x*step + step/2
			cx := wx >> 4
			if !haveChunk || cx != lastCX {
				lastCX = cx
				haveChunk = true
				lastChunk = w.LoadedChunk(cx, cz)
				if lastChunk != nil {
					lastChunk.ColumnRow(localZ, &rowCols)
				}
			}
			if lastChunk == nil {
				dst[x] = 0
				continue
			}
			col := rowCols[wx&15]
			if !col.HasTop || int(col.TopState) >= colorsLen {
				dst[x] = 0
				continue
			}
			base := colorsByState[col.TopState]
			if base == 0 {
				dst[x] = 0
				continue
			}
			var shade byte
			if mapBrightBaseColorMask&(uint64(1)<<(base&63)) == 0 {
				if col.TopY >= 100 {
					shade = 2
				} else if col.TopY < 40 {
					shade = 0
				} else {
					shade = 1
				}
			}
			dst[x] = base<<2 | shade
		}
	}
}

// mapIconsLocked 构造玩家标记。调用方持有 mapMu；玩家快照与位置读取在
// 锁内完成，避免地图状态与玩家位置出现撕裂。
//
// 原版依据：MapItem.inventoryTick 会为物品栏（含副手）中每张已填充地图调用
// MapItemSavedData.tickCarriedBy，只有携带同一 MapID 的玩家才拥有 player
// 标记；gmcs 之前把同维度所有玩家都画到地图上，与 carriedBy 语义不符。
// 返回值始终非 nil：没有携带者时编码为 icons present=true + count=0，让
// 客户端清除旧的玩家标记（原版 decorations 是可选列表，空列表表示无标记）。
var r1507FilledMapItemID = sync.OnceValues(func() (int32, bool) {
	id, ok := registry.ItemIDs["minecraft:filled_map"]
	return id, ok && id > 0
})

func r1507MapYawDirection(yaw float32) int8 {
	if !finiteFloat(float64(yaw)) {
		return 0
	}
	angle := float64(yaw) + 180.0
	if angle < 0 || angle >= 360.0 {
		angle = math.Mod(angle+360.0, 360.0)
		if angle < 0 {
			angle += 360.0
		}
	}
	dir := int(angle / 22.5)
	if dir < 0 {
		dir = 0
	} else if dir > 15 {
		dir = 15
	}
	return int8(dir)
}

func (s *Server) mapIconsLocked(state *mapState) []protocol.MapIcon {
	step := 1 << clampMapScale(state.Scale)
	invStep := 1.0 / float64(step)
	baseX := int(state.CenterX) - mapFilePixels/2*step
	baseZ := int(state.CenterZ) - mapFilePixels/2*step
	var stackIcons [4]protocol.MapIcon
	icons := stackIcons[:0]
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() || int(player.dimensionID()) != state.Dimension {
			continue
		}
		if !playerCarriesMap(player, state.ID) {
			continue
		}
		px, _, pz, yaw, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(pz) {
			continue
		}
		x := int((px - float64(baseX)) * invStep)
		z := int((pz - float64(baseZ)) * invStep)
		if x < 0 || x >= mapFilePixels || z < 0 || z >= mapFilePixels {
			continue
		}
		// 0 = player 图标（MapDecorationTypes 的静态注册表顺序）。
		icons = append(icons, protocol.MapIcon{
			Type: 0, X: int8(x), Z: int8(z),
			Direction: r1507MapYawDirection(yaw),
		})
	}
	if len(icons) == 0 {
		return []protocol.MapIcon{}
	}
	out := make([]protocol.MapIcon, len(icons))
	copy(out, icons)
	return out
}

// playerCarriesMap 报告玩家物品栏（含副手）是否携带指定地图。
// 原版 MapItem.inventoryTick 对所有物品栏槽位调用 tickCarriedBy，因此背包
// 任意槽位（而不只是选中快捷栏）都算携带。
func playerCarriesMap(player *session, id int32) bool {
	filledID, hasFilledID := r1507FilledMapItemID()
	for _, stack := range player.inventory.Slots() {
		if stack.IsEmpty() {
			continue
		}
		if hasFilledID && stack.ItemID != filledID {
			continue
		}
		stackID, ok := stack.MapID()
		if !ok || stackID != id {
			continue
		}
		if hasFilledID {
			return true
		}
		if name, ok := registry.ItemName(stack.ItemID); ok && name == "minecraft:filled_map" {
			return true
		}
	}
	return false
}

// playersCarryingMap 返回在线且携带指定地图的玩家快照。
// 原版 MapItemSavedData 按 carriedBy 集合广播地图更新（setDirty 后由
// ServerLevel 发送），这里用于让同一地图的其它持有者立即看到缩放/锁定。
func (s *Server) playersCarryingMap(id int32) []*session {
	var carriers []*session
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() {
			continue
		}
		if playerCarriesMap(player, id) {
			carriers = append(carriers, player)
		}
	}
	return carriers
}

// sendMapUpdate 重新采样并发送一张持有中的地图。
func (s *Server) sendMapUpdate(player *session, stack item.Stack) {
	if s == nil || player == nil {
		return
	}
	id, ok := stack.MapID()
	if !ok {
		return
	}
	s.mapMu.Lock()
	if s.maps == nil {
		s.maps = make(map[int32]*mapState)
	}
	if id < 0 {
		s.mapMu.Unlock()
		return
	}
	state := s.maps[id]
	if state == nil {
		s.mapMu.Unlock()
		return // 禁止手持未知 map_id 触发自动建表与磁盘膨胀
	}
	if !state.Locked {
		s.renderMapLocked(state)
		state.dirty = true
	}
	scale := clampMapScale(state.Scale)
	locked := state.Locked
	icons := s.mapIconsLocked(state)
	packet := protocol.EncodeMapItemData(id, int8(scale), locked, icons, &protocol.MapPatch{
		Columns: mapFilePixels, Rows: mapFilePixels, X: 0, Z: 0, Colors: state.Colors,
	})
	s.mapMu.Unlock()

	player.tryWrite(packet)
}

// useMapItem 处理空地图与已填充地图的使用。返回 true 表示已消费该物品栏操作。
func (s *Server) useMapItem(player *session, slot int, stack item.Stack) bool {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if slot < 0 || slot >= item.InventorySlots {
		return false
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return false
	}
	switch name {
	case "minecraft:map":
		px, _, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(pz) {
			return false
		}
		template, err := item.FromName("minecraft:filled_map", 1)
		if err != nil {
			return false
		}
		state := s.createMap(player.dimensionID(), int(px), int(pz))
		if state == nil {
			return false
		}
		// 原版 MapItem.use 用 transmuteCopy(Items.FILLED_MAP, 1) 生成结果：
		// 空地图的数据组件（custom_name 等）随堆栈保留，只替换物品 ID、
		// 数量与新分配的 map_id。gmcs 之前新建空白堆栈，会丢失这些组件。
		var filled item.Stack
		var updatedSlot item.Stack
		consumed := false
		placedInSlot := false
		player.inventory.WithLock(func(slots *[item.InventorySlots]item.Stack) {
			current := slots[slot]
			if current.IsEmpty() || current.ItemID != stack.ItemID || current.Count <= 0 {
				return
			}
			filled = current
			filled.ItemID = template.ItemID
			filled.Count = 1
			filled = filled.WithMapID(state.ID)
			if current.Count <= 1 {
				slots[slot] = filled
				updatedSlot = filled
				placedInSlot = true
			} else {
				current.Count--
				slots[slot] = current
				updatedSlot = current
			}
			consumed = true
		})
		if !consumed {
			return false
		}
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updatedSlot.AppendSlot(nil)))
		if !placedInSlot {
			remaining, changed := player.inventory.Add(filled)
			for _, index := range changed {
				player.tryWrite(protocol.EncodeSetPlayerInventory(int32(index), player.inventory.Get(index).AppendSlot(nil)))
			}
			if remaining > 0 {
				s.dropMapItem(player, filled)
			}
		}
		s.sendMapUpdate(player, filled)
		return true
	case "minecraft:filled_map":
		if time.Since(player.lastMapUse) < 500*time.Millisecond {
			return true
		}
		player.lastMapUse = time.Now()
		s.sendMapUpdate(player, stack)
		return true
	}
	return false
}

// dropItemFromPlayer 在物品栏满时把地图丢到玩家脚下（保持物品不丢失）。
func (s *Server) dropMapItem(player *session, stack item.Stack) {
	px, py, pz, _, _ := player.playerPosition()
	s.spawnItem(player.dimensionID(), stack, px, py+1, pz, 0, 0.15, 0, itemPickupDelayPlayer)
}

// tickMaps 每 2 秒刷新在线玩家手持的地图。
func (s *Server) tickMaps(players []*session) {
	if s.gameTicks.Load()%mapUpdateInterval != 0 {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		for _, slot := range [2]int{player.selectedHotbarSlot(), item.SlotOffhand} {
			stack := player.inventory.Get(slot)
			if stack.IsEmpty() {
				continue
			}
			if _, ok := stack.MapID(); ok {
				s.sendMapUpdate(player, stack)
			}
		}
	}
}

// stripMapPostProcessing 返回移除 map_post_processing 组件后的副本（若存在）。
func stripMapPostProcessing(stack item.Stack) (cleaned item.Stack, flag int32, hasFlag bool) {
	flag, hasFlag = stack.MapPostProcessing()
	if !hasFlag {
		return stack, 0, false
	}
	return stack.WithMapPostProcessing(-1), flag, true
}

// commitMapPostProcessing 将已剥离的 map_post_processing 操作应用到全局地图并广播更新。
// 调用方应在确认物品放置并消耗输入后再调用，避免放置失败时仍永久修改地图。
func (s *Server) commitMapPostProcessing(player *session, id, flag int32, cleaned item.Stack) {
	if s == nil {
		return
	}
	s.mapMu.Lock()
	state := s.maps[id]
	changed := false
	if state != nil {
		switch flag {
		case 1: // SCALE
			if state.Scale < mapMaxScale {
				state.Scale++
				state.dirty = true
				changed = true
			}
		case 0: // LOCK
			if !state.Locked {
				state.Locked = true
				state.dirty = true
				changed = true
			}
		}
	}
	s.mapMu.Unlock()
	if !changed {
		return
	}
	if player != nil {
		s.sendMapUpdate(player, cleaned)
	}
	// 原版依据：缩放/锁定修改 MapItemSavedData 后 setDirty，由 carriedBy
	// 中的每个持有者收到 Map Item Data；其它持有同一地图的玩家无需重新
	// 打开制图台也能看到新的 scale/locked。
	for _, carrier := range s.playersCarryingMap(id) {
		if carrier == player {
			continue
		}
		s.sendMapUpdate(carrier, cleaned)
	}
}

// applyMapPostProcessing 在制图台取走结果时应用 map_post_processing 组件：
// SCALE 提升地图缩放，LOCK 锁定地图；返回移除该组件后的结果物品（原版
// CartographyTableMenu 在取走时移除组件，避免同一物品重复应用）。
// 地图状态确实改变时，向取走者（player 非空）以及所有携带同一地图的
// 玩家发送 Map Item Data（原版 setDirty 后按 carriedBy 广播）。
func (s *Server) applyMapPostProcessing(player *session, stack item.Stack) item.Stack {
	cleaned, flag, hasFlag := stripMapPostProcessing(stack)
	if !hasFlag {
		return cleaned
	}
	id, ok := stack.MapID()
	if !ok {
		return cleaned
	}
	s.commitMapPostProcessing(player, id, flag, cleaned)
	return cleaned
}

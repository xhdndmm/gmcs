//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gmcs/internal/world"
)

// 1.21.11 Timelines（data/<ns>/timeline/<id>.json）加载与关键帧求值。
//
// 原版 Timeline 将时间轴划分为可选周期 period_ticks，并为若干环境属性轨道
// （tracks）定义按 tick 排序的关键帧列表（keyframes），支持 constant / linear /
// in_out_sine 插值与 override / add / multiply 修饰方式。

type timelineKeyframe struct {
	Ticks int64           `json:"ticks"`
	Value json.RawMessage `json:"value"`
}

type timelineTrack struct {
	Ease      string             `json:"ease,omitempty"`
	Modifier  string             `json:"modifier,omitempty"`
	Keyframes []timelineKeyframe `json:"keyframes"`
}

type timelineDefinition struct {
	ID          string                   `json:"-"`
	PeriodTicks int64                    `json:"period_ticks,omitempty"`
	Tracks      map[string]timelineTrack `json:"tracks"`
}

// parseTimelineJSON 解析单个 data/<ns>/timeline/<id>.json 并校验与排序关键帧。
func parseTimelineJSON(id string, raw []byte) (timelineDefinition, error) {
	var def timelineDefinition
	if err := json.Unmarshal(raw, &def); err != nil {
		return timelineDefinition{}, fmt.Errorf("timeline %q: %w", id, err)
	}
	def.ID = normalizeNamespacedID(id)
	if def.PeriodTicks < 0 {
		return timelineDefinition{}, fmt.Errorf("timeline %q: negative period_ticks %d", def.ID, def.PeriodTicks)
	}
	normalizedTracks := make(map[string]timelineTrack, len(def.Tracks))
	for attr, track := range def.Tracks {
		normAttr := normalizeNamespacedID(attr)
		sorted := append([]timelineKeyframe(nil), track.Keyframes...)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].Ticks < sorted[j].Ticks
		})
		track.Keyframes = sorted
		normalizedTracks[normAttr] = track
	}
	def.Tracks = normalizedTracks
	return def, nil
}

// defaultVanillaTimelines 返回 1.21.11 内置的 4 条原版时间轴定义。
func defaultVanillaTimelines() map[string]timelineDefinition {
	builtins := map[string]string{
		"minecraft:day": `{
			"period_ticks": 24000,
			"tracks": {
				"minecraft:gameplay/creaking_active": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": false},
						{"ticks": 12600, "value": true},
						{"ticks": 23400, "value": false}
					]
				},
				"minecraft:gameplay/eyeblossom_open": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": false},
						{"ticks": 12000, "value": true},
						{"ticks": 23460, "value": false}
					]
				},
				"minecraft:gameplay/sky_light_level": {
					"ease": "linear",
					"keyframes": [
						{"ticks": 0, "value": 15.0},
						{"ticks": 12000, "value": 15.0},
						{"ticks": 13000, "value": 4.0},
						{"ticks": 23000, "value": 4.0},
						{"ticks": 23999, "value": 15.0}
					]
				},
				"minecraft:visual/sun_angle": {
					"ease": "linear",
					"keyframes": [
						{"ticks": 0, "value": 0.0},
						{"ticks": 6000, "value": 90.0},
						{"ticks": 12000, "value": 180.0},
						{"ticks": 18000, "value": 270.0},
						{"ticks": 24000, "value": 360.0}
					]
				}
			}
		}`,
		"minecraft:moon": `{
			"period_ticks": 192000,
			"tracks": {
				"minecraft:gameplay/moon_phase": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": "full_moon"},
						{"ticks": 24000, "value": "waning_gibbous"},
						{"ticks": 48000, "value": "third_quarter"},
						{"ticks": 72000, "value": "waning_crescent"},
						{"ticks": 96000, "value": "new_moon"},
						{"ticks": 120000, "value": "waxing_crescent"},
						{"ticks": 144000, "value": "first_quarter"},
						{"ticks": 168000, "value": "waxing_gibbous"}
					]
				},
				"minecraft:gameplay/surface_slime_spawn_chance": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": 1.0},
						{"ticks": 24000, "value": 0.75},
						{"ticks": 48000, "value": 0.5},
						{"ticks": 72000, "value": 0.25},
						{"ticks": 96000, "value": 0.0},
						{"ticks": 120000, "value": 0.25},
						{"ticks": 144000, "value": 0.5},
						{"ticks": 168000, "value": 0.75}
					]
				}
			}
		}`,
		"minecraft:villager_schedule": `{
			"period_ticks": 24000,
			"tracks": {
				"minecraft:gameplay/villager_activity": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": "minecraft:idle"},
						{"ticks": 2000, "value": "minecraft:work"},
						{"ticks": 9000, "value": "minecraft:meet"},
						{"ticks": 11000, "value": "minecraft:idle"},
						{"ticks": 12000, "value": "minecraft:rest"}
					]
				},
				"minecraft:gameplay/baby_villager_activity": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": "minecraft:idle"},
						{"ticks": 3000, "value": "minecraft:play"},
						{"ticks": 6000, "value": "minecraft:idle"},
						{"ticks": 10000, "value": "minecraft:play"},
						{"ticks": 12000, "value": "minecraft:rest"}
					]
				}
			}
		}`,
		"minecraft:early_game": `{
			"tracks": {
				"minecraft:gameplay/sky_light_level": {
					"ease": "constant",
					"keyframes": [
						{"ticks": 0, "value": 15.0}
					]
				}
			}
		}`,
	}
	out := make(map[string]timelineDefinition, len(builtins))
	for id, raw := range builtins {
		if def, err := parseTimelineJSON(id, []byte(raw)); err == nil {
			out[id] = def
		}
	}
	return out
}

// ensureTimelinesLoaded 惰性加载内置时间轴并合并世界目录下的数据包时间轴。
func (s *Server) ensureTimelinesLoaded() {
	if s == nil {
		return
	}
	s.timelinesMu.RLock()
	loaded := s.timelinesLoaded
	s.timelinesMu.RUnlock()
	if loaded {
		return
	}
	timelines := defaultVanillaTimelines()
	if s.config.WorldDir != "" {
		if err := loadTimelinesFromDatapacks(s.config.WorldDir, timelines); err != nil {
			slog.Warn("加载时间轴数据包失败", "dir", s.config.WorldDir, "error", err)
		}
	}
	s.timelinesMu.Lock()
	if !s.timelinesLoaded {
		s.timelines = timelines
		s.timelinesLoaded = true
	}
	s.timelinesMu.Unlock()
}

const maxDatapackJSONSize int64 = 4 << 20

// loadTimelinesFromDatapacks 扫描 root/datapacks/<pack>/data/<ns>/timeline/*.json。
func loadTimelinesFromDatapacks(root string, dst map[string]timelineDefinition) error {
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	packNames := make([]string, 0, len(packs))
	for _, entry := range packs {
		if entry.IsDir() {
			packNames = append(packNames, entry.Name())
		}
	}
	sort.Strings(packNames)

	for _, pack := range packNames {
		dataDir := filepath.Join(datapacksDir, pack, "data")
		namespaces, err := os.ReadDir(dataDir)
		if err != nil {
			continue
		}
		for _, ns := range namespaces {
			if !ns.IsDir() {
				continue
			}
			tlRoot := filepath.Join(dataDir, ns.Name(), "timeline")
			info, statErr := os.Stat(tlRoot)
			if statErr != nil || !info.IsDir() {
				continue
			}
			_ = filepath.WalkDir(tlRoot, func(path string, d fs.DirEntry, wErr error) error {
				if wErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".json") {
					return nil
				}
				rel, relErr := filepath.Rel(tlRoot, path)
				if relErr != nil {
					return nil
				}
				id := ns.Name() + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
				raw, readErr := readRegularFileBounded(path, maxDatapackJSONSize)
				if readErr != nil {
					slog.Warn("读取时间轴文件失败", "path", path, "error", readErr)
					return nil
				}
				def, parseErr := parseTimelineJSON(id, raw)
				if parseErr != nil {
					slog.Warn("解析时间轴文件失败", "path", path, "error", parseErr)
					return nil
				}
				dst[def.ID] = def
				return nil
			})
		}
	}
	return nil
}

// timelineActiveIDsForDimension 返回维度激活的时间轴列表（对应 #minecraft:in_overworld / in_nether / in_end + 自定义时间轴）。
func (s *Server) timelineActiveIDsForDimension(dim world.Dimension) []string {
	if s == nil {
		return nil
	}
	s.ensureTimelinesLoaded()
	var ids []string
	switch dim {
	case world.DimensionOverworld:
		ids = []string{"minecraft:early_game", "minecraft:day", "minecraft:moon", "minecraft:villager_schedule"}
	default:
		ids = []string{"minecraft:villager_schedule"}
	}
	s.timelinesMu.RLock()
	var custom []string
	for id := range s.timelines {
		if id != "minecraft:day" && id != "minecraft:early_game" && id != "minecraft:moon" && id != "minecraft:villager_schedule" {
			custom = append(custom, id)
		}
	}
	s.timelinesMu.RUnlock()
	sort.Strings(custom)
	return append(ids, custom...)
}

func clampProgress01(p float64) float64 {
	if math.IsNaN(p) || p <= 0 {
		return 0
	}
	if p >= 1 {
		return 1
	}
	return p
}

// sampleTimelineTrack 在给定 worldTime 处采样轨道关键帧（返回前后关键帧与归一化进度 t∈[0,1]）。
func sampleTimelineTrack(period int64, track timelineTrack, worldTime int64) (timelineKeyframe, timelineKeyframe, float64, bool) {
	n := len(track.Keyframes)
	if n == 0 {
		return timelineKeyframe{}, timelineKeyframe{}, 0, false
	}
	t := worldTime
	if period > 0 {
		t = ((worldTime % period) + period) % period
	}
	if n == 1 {
		return track.Keyframes[0], track.Keyframes[0], 0, true
	}
	// 寻找最后一个 ticks <= t 的关键帧
	idx := sort.Search(n, func(i int) bool { return track.Keyframes[i].Ticks > t }) - 1
	if idx < 0 {
		if period > 0 {
			prev := track.Keyframes[n-1]
			next := track.Keyframes[0]
			pF := float64(period)
			span := (pF - float64(prev.Ticks)) + float64(next.Ticks)
			if !isFiniteFloat64(span) || span <= 0 {
				return prev, next, 0, true
			}
			prog := ((pF - float64(prev.Ticks)) + float64(t)) / span
			return prev, next, clampProgress01(prog), true
		}
		return track.Keyframes[0], track.Keyframes[0], 0, true
	}
	if idx == n-1 {
		prev := track.Keyframes[n-1]
		if period > 0 {
			next := track.Keyframes[0]
			span := (float64(period) - float64(prev.Ticks)) + float64(next.Ticks)
			if !isFiniteFloat64(span) || span <= 0 {
				return prev, next, 0, true
			}
			prog := (float64(t) - float64(prev.Ticks)) / span
			return prev, next, clampProgress01(prog), true
		}
		return prev, prev, 0, true
	}
	prev := track.Keyframes[idx]
	next := track.Keyframes[idx+1]
	span := float64(next.Ticks) - float64(prev.Ticks)
	if !isFiniteFloat64(span) || span <= 0 {
		return prev, next, 0, true
	}
	return prev, next, clampProgress01((float64(t) - float64(prev.Ticks)) / span), true
}

func applyTimelineEase(ease string, progress float64) float64 {
	progress = clampProgress01(progress)
	if progress <= 0 {
		return 0
	}
	if progress >= 1 {
		return 1
	}
	switch strings.ToLower(strings.TrimSpace(ease)) {
	case "in_out_sine":
		return -(math.Cos(math.Pi*progress) - 1) / 2
	case "constant":
		return 0
	default: // linear
		return progress
	}
}

// timelineFloatAt 按指定时间轴求值浮点属性（支持 linear/in_out_sine/constant 与 override/add/multiply）。
func (s *Server) timelineFloatAt(timelineID, attr string, worldTime int64, fallback float64) (float64, bool) {
	if s == nil {
		return fallback, false
	}
	s.ensureTimelinesLoaded()
	s.timelinesMu.RLock()
	def, ok := s.timelines[normalizeNamespacedID(timelineID)]
	s.timelinesMu.RUnlock()
	if !ok {
		return fallback, false
	}
	track, ok := def.Tracks[normalizeNamespacedID(attr)]
	if !ok {
		return fallback, false
	}
	prev, next, prog, ok := sampleTimelineTrack(def.PeriodTicks, track, worldTime)
	if !ok {
		return fallback, false
	}
	var v1, v2 float64
	if err := json.Unmarshal(prev.Value, &v1); err != nil || !isFiniteFloat64(v1) {
		return fallback, false
	}
	if err := json.Unmarshal(next.Value, &v2); err != nil || !isFiniteFloat64(v2) {
		v2 = v1
	}
	eased := applyTimelineEase(track.Ease, prog)
	// Use v1*(1-eased) + v2*eased to avoid (v2-v1) overflowing to Inf when
	// v1 and v2 are opposite finite extremes.
	val := v1*(1-eased) + v2*eased
	if !isFiniteFloat64(val) {
		return fallback, false
	}
	var out float64
	switch strings.ToLower(strings.TrimSpace(track.Modifier)) {
	case "add":
		out = fallback + val
	case "multiply":
		out = fallback * val
	default:
		out = val
	}
	if !isFiniteFloat64(out) {
		return fallback, false
	}
	return out, true
}

// timelineBoolAt 按指定时间轴求值布尔属性。
func (s *Server) timelineBoolAt(timelineID, attr string, worldTime int64, fallback bool) (bool, bool) {
	if s == nil {
		return fallback, false
	}
	s.ensureTimelinesLoaded()
	s.timelinesMu.RLock()
	def, ok := s.timelines[normalizeNamespacedID(timelineID)]
	s.timelinesMu.RUnlock()
	if !ok {
		return fallback, false
	}
	track, ok := def.Tracks[normalizeNamespacedID(attr)]
	if !ok {
		return fallback, false
	}
	prev, _, _, ok := sampleTimelineTrack(def.PeriodTicks, track, worldTime)
	if !ok {
		return fallback, false
	}
	var b bool
	if err := json.Unmarshal(prev.Value, &b); err != nil {
		return fallback, false
	}
	return b, true
}

// timelineStringAt 按指定时间轴求值字符串属性（如月相、村民日程活动）。
func (s *Server) timelineStringAt(timelineID, attr string, worldTime int64, fallback string) (string, bool) {
	if s == nil {
		return fallback, false
	}
	s.ensureTimelinesLoaded()
	s.timelinesMu.RLock()
	def, ok := s.timelines[normalizeNamespacedID(timelineID)]
	s.timelinesMu.RUnlock()
	if !ok {
		return fallback, false
	}
	track, ok := def.Tracks[normalizeNamespacedID(attr)]
	if !ok {
		return fallback, false
	}
	prev, _, _, ok := sampleTimelineTrack(def.PeriodTicks, track, worldTime)
	if !ok {
		return fallback, false
	}
	var str string
	if err := json.Unmarshal(prev.Value, &str); err != nil {
		return fallback, false
	}
	return str, true
}

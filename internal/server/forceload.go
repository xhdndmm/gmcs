//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

const (
	forceloadFileName     = "forceload.json"
	maxForceloadFileBytes = 1 << 20
	maxForceloadArea      = 256
	maxForceloadPerDim    = 256
	maxForceloadGlobal    = 512
)

type diskForceloadChunk struct {
	Dimension string `json:"dimension"`
	X         int    `json:"x"`
	Z         int    `json:"z"`
}

type diskForceload struct {
	Chunks []diskForceloadChunk `json:"chunks,omitempty"`
}

func (s *Server) forceloadPath() string {
	return filepath.Join(s.config.WorldDir, forceloadFileName)
}

func (s *Server) loadForceload() error {
	raw, err := readRegularFileLimited(s.forceloadPath(), maxForceloadFileBytes)
	if err != nil {
		if os.IsNotExist(err) {
			s.forceLoadMu.Lock()
			s.forceLoaded = nil
			s.forceLoadMu.Unlock()
			return nil
		}
		return err
	}
	var disk diskForceload
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", forceloadFileName, err)
	}
	loaded := make(map[world.Dimension]map[world.ChunkPos]struct{}, 3)
	total := 0
	for _, entry := range disk.Chunks {
		dim, ok := parseDimensionName(entry.Dimension)
		if !ok {
			continue
		}
		if loaded[dim] == nil {
			loaded[dim] = make(map[world.ChunkPos]struct{})
		}
		pos := world.ChunkPos{X: entry.X, Z: entry.Z}
		if _, exists := loaded[dim][pos]; exists {
			continue
		}
		if len(loaded[dim]) >= maxForceloadPerDim || total >= maxForceloadGlobal {
			slog.Warn("forceload.json 超过上限，已截断剩余条目", "perDim", maxForceloadPerDim, "global", maxForceloadGlobal)
			break
		}
		loaded[dim][pos] = struct{}{}
		total++
	}
	s.forceLoadMu.Lock()
	s.forceLoaded = loaded
	s.forceLoadMu.Unlock()
	return nil
}

func (s *Server) saveForceload() error {
	s.forceLoadSaveMu.Lock()
	defer s.forceLoadSaveMu.Unlock()
	s.forceLoadMu.Lock()
	total := 0
	for _, chunks := range s.forceLoaded {
		total += len(chunks)
	}
	entries := make([]diskForceloadChunk, 0, total)
	for dim, chunks := range s.forceLoaded {
		name := dimensionName(dim)
		for pos := range chunks {
			entries = append(entries, diskForceloadChunk{Dimension: name, X: pos.X, Z: pos.Z})
		}
	}
	s.forceLoadMu.Unlock()
	slices.SortFunc(entries, func(a, b diskForceloadChunk) int {
		if c := cmp.Compare(a.Dimension, b.Dimension); c != 0 {
			return c
		}
		if c := cmp.Compare(a.X, b.X); c != 0 {
			return c
		}
		return cmp.Compare(a.Z, b.Z)
	})
	if len(entries) == 0 {
		if err := os.Remove(s.forceloadPath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	buf, err := r1709MarshalIndentNewline(diskForceload{Chunks: entries})
	if err != nil {
		return err
	}
	defer r1709PutJSONBuf(buf)
	return writeAtomicFile(s.forceloadPath(), buf.Bytes(), 0o644)
}

func parseDimensionName(name string) (world.Dimension, bool) {
	switch name {
	case "minecraft:overworld", "overworld":
		return world.DimensionOverworld, true
	case "minecraft:the_nether", "the_nether":
		return world.DimensionNether, true
	case "minecraft:the_end", "the_end":
		return world.DimensionEnd, true
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	switch name {
	case "minecraft:overworld":
		return world.DimensionOverworld, true
	case "minecraft:the_nether":
		return world.DimensionNether, true
	case "minecraft:the_end":
		return world.DimensionEnd, true
	default:
		return world.DimensionOverworld, false
	}
}

func (s *Server) forceLoadSnapshot() map[world.Dimension]map[world.ChunkPos]struct{} {
	s.forceLoadMu.Lock()
	defer s.forceLoadMu.Unlock()
	if len(s.forceLoaded) == 0 {
		return nil
	}
	out := make(map[world.Dimension]map[world.ChunkPos]struct{}, len(s.forceLoaded))
	for dim, chunks := range s.forceLoaded {
		set := make(map[world.ChunkPos]struct{}, len(chunks))
		for pos := range chunks {
			set[pos] = struct{}{}
		}
		out[dim] = set
	}
	return out
}

func (s *Server) forceLoadedChunk(dim world.Dimension, pos world.ChunkPos) bool {
	s.forceLoadMu.Lock()
	_, ok := s.forceLoaded[dim][pos]
	s.forceLoadMu.Unlock()
	return ok
}

func (s *Server) ensureForcedChunks() {
	type forcedEntry struct {
		dim world.Dimension
		pos world.ChunkPos
	}
	s.forceLoadMu.Lock()
	total := 0
	for _, chunks := range s.forceLoaded {
		total += len(chunks)
	}
	if total == 0 {
		s.forceLoadMu.Unlock()
		return
	}
	var stackBuf [32]forcedEntry
	entries := stackBuf[:0]
	if total > len(stackBuf) {
		entries = make([]forcedEntry, 0, total)
	}
	for dim, chunks := range s.forceLoaded {
		for pos := range chunks {
			entries = append(entries, forcedEntry{dim: dim, pos: pos})
		}
	}
	s.forceLoadMu.Unlock()
	var cachedDim world.Dimension
	var cachedWorld *world.World
	hasWorld := false
	for _, entry := range entries {
		if !hasWorld || entry.dim != cachedDim {
			cachedDim = entry.dim
			cachedWorld = s.worldFor(entry.dim)
			hasWorld = true
		}
		if cachedWorld == nil {
			continue
		}
		if _, err := cachedWorld.Chunk(entry.pos.X, entry.pos.Z); err != nil {
			slog.Debug("forceload chunk failed", "dimension", entry.dim, "x", entry.pos.X, "z", entry.pos.Z, "error", err)
		}
	}
}

// forceloadLoop 周期确保 forceload 区块仍在内存中；卸载循环通过 keep
// 谓词保留它们，这里主要处理重启后的首次加载和维度重新打开。
func (s *Server) forceloadLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.ensureForcedChunks()
		}
	}
}

// handleForceloadCommand 实现 /forceload add|remove|query。
func (s *Server) handleForceloadCommand(player *session, source commandSource, argument string) {
	if player == nil {
		return
	}
	fields := strings.Fields(argument)
	if len(fields) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/forceload add|remove <起点> [终点] | query [位置]"))
		return
	}
	action := strings.ToLower(fields[0])
	switch action {
	case "add", "remove":
		if len(fields) != 4 && len(fields) != 7 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/forceload " + action + " <x> <y> <z> [<x2> <y2> <z2>]"))
			return
		}
		x1, y1, z1, err := commandBlockPositionFrom(source, fields[1], fields[2], fields[3])
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("起点无效：" + err.Error()))
			return
		}
		x2, y2, z2 := x1, y1, z1
		if len(fields) == 7 {
			x2, y2, z2, err = commandBlockPositionFrom(source, fields[4], fields[5], fields[6])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("终点无效：" + err.Error()))
				return
			}
		}
		if x1 > x2 {
			x1, x2 = x2, x1
		}
		if z1 > z2 {
			z1, z2 = z2, z1
		}
		cx1, cx2, cz1, cz2 := x1>>4, x2>>4, z1>>4, z2>>4
		ux := uint64(cx2) - uint64(cx1)
		uz := uint64(cz2) - uint64(cz1)
		if ux >= maxForceloadArea || uz >= maxForceloadArea || (ux+1)*(uz+1) > maxForceloadArea {
			player.tryWrite(protocol.EncodeSystemChat("forceload 区域最多 256 个区块"))
			return
		}
		_ = y1
		_ = y2
		s.forceLoadMu.Lock()
		if s.forceLoaded == nil {
			s.forceLoaded = make(map[world.Dimension]map[world.ChunkPos]struct{})
		}
		set := s.forceLoaded[source.dim]
		if set == nil {
			set = make(map[world.ChunkPos]struct{})
			s.forceLoaded[source.dim] = set
		}
		if action == "add" {
			newCount := 0
			for cx := cx1; cx <= cx2; cx++ {
				for cz := cz1; cz <= cz2; cz++ {
					if _, exists := set[world.ChunkPos{X: cx, Z: cz}]; !exists {
						newCount++
					}
				}
			}
			totalForced := 0
			for _, dimSet := range s.forceLoaded {
				totalForced += len(dimSet)
			}
			if len(set)+newCount > maxForceloadPerDim || totalForced+newCount > maxForceloadGlobal {
				s.forceLoadMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("forceload 常驻区块数超过上限（单维度 %d / 全局 %d）", maxForceloadPerDim, maxForceloadGlobal)))
				return
			}
		}
		for cx := cx1; cx <= cx2; cx++ {
			for cz := cz1; cz <= cz2; cz++ {
				pos := world.ChunkPos{X: cx, Z: cz}
				if action == "add" {
					set[pos] = struct{}{}
				} else {
					delete(set, pos)
				}
			}
		}
		s.forceLoadMu.Unlock()
		if err := s.saveForceload(); err != nil {
			player.tryWrite(protocol.EncodeSystemChat("forceload 已修改，但保存失败：" + err.Error()))
			return
		}
		if action == "add" {
			w := s.worldFor(source.dim)
			if w == nil {
				player.tryWrite(protocol.EncodeSystemChat("目标维度不可用"))
				return
			}
			for cx := cx1; cx <= cx2; cx++ {
				for cz := cz1; cz <= cz2; cz++ {
					if _, err := w.Chunk(cx, cz); err != nil {
						player.tryWrite(protocol.EncodeSystemChat("加载区块失败：" + err.Error()))
						return
					}
				}
			}
		}
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("forceload %s 完成：%d 个区块", action, (cx2-cx1+1)*(cz2-cz1+1))))
	case "query":
		if len(fields) != 1 && len(fields) != 4 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/forceload query [<x> <y> <z>]"))
			return
		}
		if len(fields) == 4 {
			x, _, z, err := commandBlockPositionFrom(source, fields[1], fields[2], fields[3])
			if err != nil {
				player.tryWrite(protocol.EncodeSystemChat("位置无效：" + err.Error()))
				return
			}
			pos := world.ChunkPos{X: x >> 4, Z: z >> 4}
			if s.forceLoadedChunk(source.dim, pos) {
				player.tryWrite(protocol.EncodeSystemChat("该区块已 forceload"))
			} else {
				player.tryWrite(protocol.EncodeSystemChat("该区块未 forceload"))
			}
			return
		}
		s.forceLoadMu.Lock()
		total := 0
		for _, chunks := range s.forceLoaded {
			total += len(chunks)
		}
		lines := make([]string, 0, total)
		var lineBuf [64]byte
		for dim, chunks := range s.forceLoaded {
			name := dimensionName(dim)
			for pos := range chunks {
				b := append(lineBuf[:0], name...)
				b = append(b, ':')
				b = strconv.AppendInt(b, int64(pos.X), 10)
				b = append(b, ',')
				b = strconv.AppendInt(b, int64(pos.Z), 10)
				lines = append(lines, string(b))
			}
		}
		s.forceLoadMu.Unlock()
		slices.Sort(lines)
		if len(lines) == 0 {
			player.tryWrite(protocol.EncodeSystemChat("没有 forceload 区块"))
		} else {
			player.tryWrite(protocol.EncodeSystemChat(strings.Join(lines, ", ")))
		}
	default:
		player.tryWrite(protocol.EncodeSystemChat("用法：/forceload add|remove|query"))
	}
}

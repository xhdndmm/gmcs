//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"gmcs/internal/world"
)

const (
	raidsFileName          = "raids.json"
	maxRaidsFileBytes      = 8 << 20 // 8 MiB
	maxRaidRecords         = 1024
	maxRaidMobUUIDsPerRaid = 1024
)

func r1809DecodeUUIDHex(s string) ([16]byte, bool) {
	var u [16]byte
	if len(s) != 32 {
		return u, false
	}
	var src [32]byte
	copy(src[:], s)
	if _, err := hex.Decode(u[:], src[:]); err != nil {
		return u, false
	}
	return u, true
}

type raidRecord struct {
	ID           int32    `json:"id"`
	UUID         string   `json:"uuid"`
	Dimension    string   `json:"dimension"`
	CenterX      float64  `json:"center_x"`
	CenterY      float64  `json:"center_y"`
	CenterZ      float64  `json:"center_z"`
	BadOmenLevel int32    `json:"bad_omen_level"`
	Wave         int      `json:"wave"`
	MobUUIDs     []string `json:"mob_uuids,omitempty"`
	Delay        int      `json:"delay,omitempty"`
	SpawnPending bool     `json:"spawn_pending,omitempty"`
	EmptyTicks   int      `json:"empty_ticks,omitempty"`
}

// saveRaids 原子持久化进行中的袭击到 raids.json；无进行中袭击时清理旧文件。
func (s *Server) saveRaids() error {
	if s == nil || s.config.WorldDir == "" {
		return nil
	}
	s.raidMu.Lock()
	if len(s.raids) == 0 {
		s.raidMu.Unlock()
		path := filepath.Join(s.config.WorldDir, raidsFileName)
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	type raidSnap struct {
		r      raidState
		mobIDs []int32
	}
	snaps := make([]raidSnap, 0, len(s.raids))
	for _, r := range s.raids {
		if r == nil {
			continue
		}
		ids := make([]int32, 0, len(r.MobIDs))
		for id := range r.MobIDs {
			ids = append(ids, id)
		}
		snaps = append(snaps, raidSnap{r: *r, mobIDs: ids})
	}
	s.raidMu.Unlock()

	records := make([]raidRecord, 0, len(snaps))
	s.entityMu.Lock()
	for _, snap := range snaps {
		if !isFiniteFloat64(snap.r.CenterX) || !isFiniteFloat64(snap.r.CenterY) || !isFiniteFloat64(snap.r.CenterZ) {
			continue
		}
		uuids := make([]string, 0, len(snap.mobIDs))
		for _, id := range snap.mobIDs {
			if m := s.mobs[id]; m != nil && !m.Dead {
				uuids = append(uuids, hex.EncodeToString(m.UUID[:]))
			}
		}
		records = append(records, raidRecord{
			ID:           snap.r.ID,
			UUID:         hex.EncodeToString(snap.r.UUID[:]),
			Dimension:    snap.r.Dim.Name(),
			CenterX:      snap.r.CenterX,
			CenterY:      snap.r.CenterY,
			CenterZ:      snap.r.CenterZ,
			BadOmenLevel: snap.r.BadOmenLevel,
			Wave:         snap.r.Wave,
			MobUUIDs:     uuids,
			Delay:        snap.r.Delay,
			SpawnPending: snap.r.SpawnPending,
			EmptyTicks:   snap.r.EmptyTicks,
		})
	}
	s.entityMu.Unlock()

	content, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(s.config.WorldDir, raidsFileName)
	return writeAtomicFile(path, content, 0o644)
}

// loadRaids 从 raids.json 恢复进行中的袭击，并按生物 UUID 重新绑定已加载的袭击者。
func (s *Server) loadRaids() error {
	if s == nil || s.config.WorldDir == "" {
		return nil
	}
	path := filepath.Join(s.config.WorldDir, raidsFileName)
	content, err := readRegularFileLimited(path, maxRaidsFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	var records []raidRecord
	if err := json.Unmarshal(content, &records); err != nil {
		return fmt.Errorf("解析 %s：%w", path, err)
	}
	if len(records) == 0 {
		return nil
	}
	if len(records) > maxRaidRecords {
		return fmt.Errorf("袭击记录数超过上限（%d > %d）：%s", len(records), maxRaidRecords, path)
	}

	// 确保涉及维度的实体已加载，以便按 UUID 重新绑定袭击者。
	var loadedDims map[world.Dimension]struct{}
	for _, rec := range records {
		if !isFiniteFloat64(rec.CenterX) || !isFiniteFloat64(rec.CenterY) || !isFiniteFloat64(rec.CenterZ) {
			continue
		}
		dim, ok := world.ParseDimension(rec.Dimension)
		if !ok {
			dim = world.DimensionOverworld
		}
		if loadedDims == nil {
			loadedDims = make(map[world.Dimension]struct{}, 3)
		}
		if _, seen := loadedDims[dim]; seen {
			continue
		}
		loadedDims[dim] = struct{}{}
		s.ensureEntitiesLoaded(dim)
	}

	s.entityMu.Lock()
	byUUID := make(map[[16]byte]int32, len(s.mobs))
	for id, m := range s.mobs {
		if m != nil && !m.Dead {
			byUUID[m.UUID] = id
		}
	}
	s.entityMu.Unlock()

	s.raidMu.Lock()
	if s.raids == nil {
		s.raids = make(map[int32]*raidState, len(records))
	}
	var maxID int32
	for _, rec := range records {
		if !isFiniteFloat64(rec.CenterX) || !isFiniteFloat64(rec.CenterY) || !isFiniteFloat64(rec.CenterZ) {
			continue
		}
		dim, ok := world.ParseDimension(rec.Dimension)
		if !ok {
			dim = world.DimensionOverworld
		}
		u, uOK := r1809DecodeUUIDHex(rec.UUID)
		if !uOK {
			u = newEntityUUID()
		}
		mobLimit := len(rec.MobUUIDs)
		if mobLimit > maxRaidMobUUIDsPerRaid {
			mobLimit = maxRaidMobUUIDsPerRaid
		}
		mobIDs := make(map[int32]struct{}, mobLimit)
		for _, mu := range rec.MobUUIDs[:mobLimit] {
			if parsed, ok := r1809DecodeUUIDHex(mu); ok {
				if id, found := byUUID[parsed]; found {
					mobIDs[id] = struct{}{}
				}
			}
		}
		id := rec.ID
		if id <= 0 {
			for {
				s.raidSeq++
				if s.raidSeq <= 0 {
					s.raidSeq = 1
				}
				if _, exists := s.raids[s.raidSeq]; !exists {
					id = s.raidSeq
					break
				}
			}
		}
		if id > maxID {
			maxID = id
		}
		badOmen := min(max(rec.BadOmenLevel, 0), 5)
		wave := max(rec.Wave, 0)
		delay := max(rec.Delay, 0)
		emptyTicks := max(rec.EmptyTicks, 0)
		s.raids[id] = &raidState{
			ID:           id,
			UUID:         u,
			Dim:          dim,
			CenterX:      rec.CenterX,
			CenterY:      rec.CenterY,
			CenterZ:      rec.CenterZ,
			BadOmenLevel: badOmen,
			Wave:         wave,
			MobIDs:       mobIDs,
			Delay:        delay,
			SpawnPending: rec.SpawnPending,
			EmptyTicks:   emptyTicks,
		}
	}
	if maxID < math.MaxInt32 && maxID >= s.raidSeq {
		s.raidSeq = maxID + 1
	}
	s.raidMu.Unlock()
	return nil
}

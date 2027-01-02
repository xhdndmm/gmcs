//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

const (
	maxLevelStateFileBytes = 16 << 20
	r1709MaxPooledJSONBuf  = 256 << 10
)

var r1709JSONBufPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 4096))
	},
}

func r1709MarshalIndentNewline(v any) (*bytes.Buffer, error) {
	buf := r1709JSONBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		r1709PutJSONBuf(buf)
		return nil, err
	}
	return buf, nil
}

func r1709PutJSONBuf(buf *bytes.Buffer) {
	if buf == nil || buf.Cap() > r1709MaxPooledJSONBuf {
		return
	}
	buf.Reset()
	r1709JSONBufPool.Put(buf)
}

// readRegularFileLimited refuses symlinks/non-regular files and caps reads to maxBytes.
func readRegularFileLimited(path string, maxBytes int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("拒绝读取非常规文件或符号链接：%s", path)
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("文件过大（%d > %d 字节）：%s", info.Size(), maxBytes, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	initCap := int64(512)
	if sz := info.Size(); sz >= 0 {
		initCap = sz + 1
	}
	if initCap > maxBytes+1 {
		initCap = maxBytes + 1
	}
	buf := make([]byte, 0, int(initCap))
	limited := io.LimitReader(f, maxBytes+1)
	for {
		if len(buf) == cap(buf) {
			buf = append(buf, 0)[:len(buf)]
		}
		n, readErr := limited.Read(buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return nil, readErr
		}
	}
	if int64(len(buf)) > maxBytes {
		return nil, fmt.Errorf("文件过大（超过 %d 字节）：%s", maxBytes, path)
	}
	return buf, nil
}

// 主世界级别状态持久化（gmcs 自定义 level.json，不是原版 level.dat）。
//
// 原版把世界时间与天气写入主世界的 level.dat（ServerLevelData 的
// dayTime/gameTime、raining、thundering、rainTime、thunderTime、
// clearWeatherTime）。gmcs 之前只把它们放在内存里，服务器重启后时间从
// 0 开始，表现为“重新连接后变成白天”。这里按同样的字段语义持久化，
// 并在自动保存与关闭时原子写盘。
const levelFileName = "level.json"

// levelState 是 level.json 的内容。
type levelState struct {
	// WorldSeed 是创建该世界时使用的种子；用于阻止在旧区块上静默更换种子。
	WorldSeed int64 `json:"world_seed,omitempty"`
	// WorldAge 是游戏刻计数（原版 gameTime，同时用于 dayTime 取模）。
	WorldAge int64 `json:"world_age"`
	// 天气字段与原版 LevelData 一一对应。
	Raining      bool  `json:"raining,omitempty"`
	Thundering   bool  `json:"thundering,omitempty"`
	ClearTicks   int32 `json:"clear_ticks,omitempty"`
	RainTicks    int32 `json:"rain_ticks,omitempty"`
	ThunderTicks int32 `json:"thunder_ticks,omitempty"`
	// GameRules 是已实现游戏规则的持久化值；缺省时保持默认值。
	GameRules map[string]json.RawMessage `json:"gamerules,omitempty"`
	// Difficulty 是运行时难度（0–3）；缺省时保留 server.properties 配置。
	Difficulty *int `json:"difficulty,omitempty"`
	// DifficultyLocked 是难度锁定标志（原版 level.dat DifficultyLocked）。
	DifficultyLocked *bool `json:"difficulty_locked,omitempty"`
	// 世界边界运行时状态；缺省时保留 server.properties 配置。
	BorderCenterX      *float64 `json:"border_center_x,omitempty"`
	BorderCenterZ      *float64 `json:"border_center_z,omitempty"`
	BorderSize         *float64 `json:"border_size,omitempty"`
	BorderDamageAmount *float64 `json:"border_damage_amount,omitempty"`
	BorderDamageBuffer *float64 `json:"border_damage_buffer,omitempty"`
	BorderWarnBlocks   *int32   `json:"border_warning_blocks,omitempty"`
	BorderWarnTime     *int32   `json:"border_warning_time,omitempty"`
	// Spawns 是 /setworldspawn 设置的各维度出生点（缺省时按地形搜索）。
	Spawns []levelSpawn `json:"spawns,omitempty"`
	// DragonFight 是末影龙战斗与折跃门持久化状态。
	DragonFight *dragonFightState `json:"dragon_fight,omitempty"`
	// WanderingTrader 是流浪商人生成冷却与当前活跃商人寿命状态。
	WanderingTrader *wanderingTraderState `json:"wandering_trader,omitempty"`
	// SculkCursors 是未耗尽的幽匿催发体传播游标。
	SculkCursors []sculkCursorRecord `json:"sculk_cursors,omitempty"`
	// CoralDeathTicks 是未到期的珊瑚脱水死亡计划刻。
	CoralDeathTicks []coralDeathTickRecord `json:"coral_death_ticks,omitempty"`
	// FrostedIceTicks 是未融化的冰霜行者霜冰老化计划刻。
	FrostedIceTicks []frostedIceTickRecord `json:"frosted_ice_ticks,omitempty"`
}

// wanderingTraderState 持久化流浪商人生成器的冷却与活跃商人计时。
type wanderingTraderState struct {
	Started       bool   `json:"started,omitempty"`
	NextSpawnTick int64  `json:"next_spawn_tick,omitempty"`
	ActiveUUID    string `json:"active_uuid,omitempty"`
	ActiveSince   int64  `json:"active_since,omitempty"`
}

// dragonFightState 对应原版 EndDragonFight.Data 的核心持久化字段。
type dragonFightState struct {
	DragonKilled     bool  `json:"dragon_killed,omitempty"`
	PreviouslyKilled bool  `json:"previously_killed,omitempty"`
	Gateways         []int `json:"gateways,omitempty"`
}

// levelSpawn 是一个维度的持久化出生点。
type levelSpawn struct {
	Dimension string  `json:"dimension"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
}

// levelSaveMu 串行化 level.json 的写入（自动保存 goroutine 与关闭路径并发）。
var levelSaveMu sync.Mutex

// checkWorldSeed 在打开世界前检查 level.json 的种子。世界已经用另一个
// 种子生成时拒绝启动，避免把新地形写入旧区块、产生不可逆的交界接缝。
func checkWorldSeed(worldDir string, seed int64) error {
	_, err := handleWorldSeedChange(worldDir, seed, config.WorldSeedPolicyReject)
	return err
}

// handleWorldSeedChange 处理已有世界更换 world_seed 时的三种语义：
//   - "reject"（默认）：拒绝启动并返回冲突错误；
//   - "rebuild"：删除各维度已有 region/structure_starts 区块文件并更新持久化种子，保留玩家与规则状态；
//   - "blend"：保留已有区块、更新持久化种子，并由调用方开启新旧地形接缝平滑混合。
func handleWorldSeedChange(worldDir string, seed int64, policy string) (bool, error) {
	if worldDir == "" {
		return false, nil
	}
	normPolicy := strings.ToLower(strings.TrimSpace(policy))
	if normPolicy == "" {
		normPolicy = config.WorldSeedPolicyReject
	}
	path := filepath.Join(worldDir, levelFileName)
	var existingSeed int64
	var hasExisting bool
	var sourceLabel string
	var state levelState

	content, err := readRegularFileLimited(path, maxLevelStateFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			seedInDat, ok, readErr := readVanillaWorldSeed(worldDir)
			if readErr != nil {
				return false, readErr
			}
			if ok {
				existingSeed = seedInDat
				hasExisting = true
				sourceLabel = "level.dat"
			}
		} else {
			return false, fmt.Errorf("读取 %s：%w", path, err)
		}
	} else {
		if err := json.Unmarshal(content, &state); err != nil {
			return false, fmt.Errorf("解析 %s：%w", path, err)
		}
		if state.WorldSeed != 0 {
			existingSeed = state.WorldSeed
			hasExisting = true
			sourceLabel = path
		}
	}

	if !hasExisting || existingSeed == seed {
		return false, nil
	}

	switch normPolicy {
	case config.WorldSeedPolicyReject:
		return false, fmt.Errorf("世界种子冲突：%s 使用 %d，当前配置为 %d；请更换 world_dir、删除旧世界，或设置 world_seed_change_policy 为 rebuild/blend",
			sourceLabel, existingSeed, seed)
	case config.WorldSeedPolicyRebuild:
		if err := wipeWorldRegions(worldDir); err != nil {
			return false, fmt.Errorf("重建世界区块失败：%w", err)
		}
		state.WorldSeed = seed
		if err := writeLevelStateSeed(path, state); err != nil {
			return false, err
		}
		slog.Warn("已按 rebuild 策略清理旧区块并切换世界种子", "old_seed", existingSeed, "new_seed", seed, "world_dir", worldDir)
		return true, nil
	case config.WorldSeedPolicyBlend:
		state.WorldSeed = seed
		if err := writeLevelStateSeed(path, state); err != nil {
			return false, err
		}
		slog.Warn("已按 blend 策略保留旧区块并开启新旧地形接缝混合", "old_seed", existingSeed, "new_seed", seed, "world_dir", worldDir)
		return true, nil
	default:
		return false, fmt.Errorf("未知 world_seed_change_policy %q（可选 reject/rebuild/blend）", policy)
	}
}

func wipeWorldRegions(worldDir string) error {
	dirs := []string{
		filepath.Join(worldDir, "region"),
		filepath.Join(worldDir, "structure_starts"),
		filepath.Join(worldDir, "the_nether", "region"),
		filepath.Join(worldDir, "the_end", "region"),
		filepath.Join(worldDir, "DIM-1", "region"),
		filepath.Join(worldDir, "DIM1", "region"),
	}
	for _, dir := range dirs {
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	return nil
}

func writeLevelStateSeed(path string, state levelState) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomicFile(path, data, 0o644)
}

// loadLevelState 读取主世界级别状态；文件不存在时保持默认值（时间从 0 开始）。
// 文件损坏时返回错误，由调用方记录日志后继续运行。
func (s *Server) loadLevelState() error {
	path := filepath.Join(s.config.WorldDir, levelFileName)
	content, err := readRegularFileLimited(path, maxLevelStateFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// 兼容原版存档：没有 level.json 时尝试读取同目录的 level.dat。
			data, datErr := readVanillaLevelDat(s.config.WorldDir)
			if datErr != nil {
				if errors.Is(datErr, os.ErrNotExist) {
					return nil
				}
				return datErr
			}
			return s.applyVanillaLevelDat(data)
		}
		return fmt.Errorf("读取 %s：%w", path, err)
	}
	var state levelState
	if err := json.Unmarshal(content, &state); err != nil {
		return fmt.Errorf("解析 %s：%w", path, err)
	}
	if state.WorldAge < 0 {
		// 负数没有意义（原版 gameTime 单调递增），按 0 处理。
		state.WorldAge = 0
	}
	s.worldAge.Store(state.WorldAge)
	s.weatherMu.Lock()
	s.weather.raining = state.Raining
	s.weather.thundering = state.Thundering
	s.weather.clearTicks = state.ClearTicks
	s.weather.rainTicks = state.RainTicks
	s.weather.thunderTicks = state.ThunderTicks
	// 平滑等级直接对齐当前天气（避免重启后先播放一次过渡动画）。
	s.weather.rainLevel = boolLevel(state.Raining)
	s.weather.oRainLevel = s.weather.rainLevel
	s.weather.thunderLevel = boolLevel(state.Thundering)
	s.weather.oThunderLevel = s.weather.thunderLevel
	s.weatherMu.Unlock()
	s.rainingFlag.Store(state.Raining)
	// 难度：与原版专用服一致，gmcs.json 的 difficulty 在启动时强制生效
	// （DedicatedServer.forceDifficulty → setDifficulty(properties.difficulty, true)，
	// 连 difficulty_locked 都会被忽略）。/difficulty 的修改只在本进程内有效，
	// 重启后回到配置值；存档里的旧值只用于提示，不再覆盖配置。
	if configured, hasConfigured := config.DifficultyID(s.config.Difficulty); hasConfigured {
		s.difficulty.Store(uint32(configured))
		if state.Difficulty != nil && *state.Difficulty >= 0 && *state.Difficulty <= 3 &&
			*state.Difficulty != int(configured) {
			savedName, _ := config.DifficultyName(config.Difficulty(*state.Difficulty))
			configuredName, _ := config.DifficultyName(configured)
			slog.Info("以配置中的 difficulty 覆盖存档难度",
				"configured", configuredName, "saved", savedName)
		}
	} else if state.Difficulty != nil && *state.Difficulty >= 0 && *state.Difficulty <= 3 {
		s.difficulty.Store(uint32(*state.Difficulty))
	}
	if state.DifficultyLocked != nil && !s.config.DifficultyLocked {
		s.difficultyLockFlag.Store(*state.DifficultyLocked)
	}
	hasBorderSize := state.BorderSize != nil && finiteFloat(*state.BorderSize) && *state.BorderSize >= 0
	hasBorderDmg := state.BorderDamageAmount != nil && finiteFloat(*state.BorderDamageAmount) && *state.BorderDamageAmount >= 0
	hasBorderBuf := state.BorderDamageBuffer != nil && finiteFloat(*state.BorderDamageBuffer) && *state.BorderDamageBuffer >= 0
	hasBorderWarnBlocks := state.BorderWarnBlocks != nil && *state.BorderWarnBlocks >= 0
	hasBorderWarnTime := state.BorderWarnTime != nil && *state.BorderWarnTime >= 0
	if hasBorderSize || hasBorderDmg || hasBorderBuf || hasBorderWarnBlocks || hasBorderWarnTime {
		s.borderMu.Lock()
		if hasBorderSize {
			cx, cz := 0.0, 0.0
			if state.BorderCenterX != nil && finiteFloat(*state.BorderCenterX) {
				cx = *state.BorderCenterX
			}
			if state.BorderCenterZ != nil && finiteFloat(*state.BorderCenterZ) {
				cz = *state.BorderCenterZ
			}
			s.borderCenterX, s.borderCenterZ, s.borderHalfSize = cx, cz, *state.BorderSize/2
		}
		if hasBorderDmg {
			s.borderDamageAmount = *state.BorderDamageAmount
		}
		if hasBorderBuf {
			s.borderDamageBuffer = *state.BorderDamageBuffer
		}
		if hasBorderWarnBlocks {
			s.borderWarningBlocks = *state.BorderWarnBlocks
		}
		if hasBorderWarnTime {
			s.borderWarningTime = *state.BorderWarnTime
		}
		s.borderMu.Unlock()
		if hasBorderSize {
			// 世界边界没有 server.properties 对应项：运行时 /worldborder 的修改
			// 会被持久化并优先于 gmcs.json 的初始值，这里明确提示，避免
			// “改了配置却没生效”的困惑。
			if configured := float64(s.config.WorldBorderSize); configured > 0 && configured != *state.BorderSize {
				slog.Info("存档中的世界边界覆盖了配置的初始值",
					"configured", configured, "saved", *state.BorderSize)
			}
		}
	}
	if state.DragonFight != nil {
		s.dragonFightMu.Lock()
		s.dragonKilled = state.DragonFight.DragonKilled
		s.dragonPreviouslyKilled = state.DragonFight.PreviouslyKilled
		if len(state.DragonFight.Gateways) > 0 {
			s.dragonGateways = append([]int(nil), state.DragonFight.Gateways...)
		}
		s.dragonFightMu.Unlock()
	}
	if state.WanderingTrader != nil {
		s.wanderingTrader.started = state.WanderingTrader.Started
		s.wanderingTrader.nextSpawnTick = state.WanderingTrader.NextSpawnTick
		s.wanderingTrader.activeUUID = state.WanderingTrader.ActiveUUID
		s.wanderingTrader.activeSince = state.WanderingTrader.ActiveSince
		s.wanderingTrader.activeID = 0
		if s.wanderingTrader.activeUUID != "" {
			s.wanderingTrader.activeID = s.findMobIDByHexUUID(s.wanderingTrader.activeUUID, mobWanderingTrader)
		}
	}
	if len(state.SculkCursors) > 0 {
		s.restoreSculkCursors(state.SculkCursors)
	}
	if len(state.CoralDeathTicks) > 0 {
		s.restoreCoralDeathTicks(state.CoralDeathTicks)
	}
	if len(state.FrostedIceTicks) > 0 {
		s.restoreFrostedIceTicks(state.FrostedIceTicks)
	}
	if len(state.Spawns) > 0 {
		s.spawnMu.Lock()
		s.worldMu.Lock()
		for _, stored := range state.Spawns {
			dim, ok := world.ParseDimension(stored.Dimension)
			if !ok || !finiteFloat(stored.X) || !finiteFloat(stored.Y) || !finiteFloat(stored.Z) {
				s.worldMu.Unlock()
				s.spawnMu.Unlock()
				slog.Warn("跳过无效的世界出生点", "dimension", stored.Dimension)
				s.spawnMu.Lock()
				s.worldMu.Lock()
				continue
			}
			if s.spawns == nil {
				s.spawns = make(map[world.Dimension]spawnPoint, len(state.Spawns))
			}
			s.spawns[dim] = spawnPoint{x: stored.X, y: stored.Y, z: stored.Z}
		}
		s.worldMu.Unlock()
		s.spawnMu.Unlock()
	}
	if err := s.rules.load(state.GameRules); err != nil {
		return fmt.Errorf("恢复游戏规则：%w", err)
	}
	slog.Info("loaded level state", "worldAge", state.WorldAge,
		"raining", state.Raining, "thundering", state.Thundering)
	return nil
}

// boolLevel 把布尔状态换算为 0/1 的天气强度。
func boolLevel(value bool) float32 {
	if value {
		return 1
	}
	return 0
}

// saveLevelState 原子写入主世界级别状态（世界时间与天气）。
func (s *Server) saveLevelState() error {
	difficulty := int(s.difficultyID())
	s.borderMu.RLock()
	borderX, borderZ, borderHalf := s.borderCenterX, s.borderCenterZ, s.borderHalfSize
	borderAmount, borderBuffer := s.borderDamageAmount, s.borderDamageBuffer
	borderWarnBlocks, borderWarnTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	borderSize := borderHalf * 2
	if !finiteFloat(borderX) {
		borderX = 0
	}
	if !finiteFloat(borderZ) {
		borderZ = 0
	}
	if !finiteFloat(borderSize) || borderSize < 0 {
		borderSize = 0
	}
	if !finiteFloat(borderAmount) || borderAmount < 0 {
		borderAmount = 0
	}
	if !finiteFloat(borderBuffer) || borderBuffer < 0 {
		borderBuffer = 0
	}
	s.spawnMu.Lock()
	s.worldMu.Lock()
	spawns := make([]levelSpawn, 0, len(s.spawns))
	for dim, point := range s.spawns {
		if !finiteFloat(point.x) || !finiteFloat(point.y) || !finiteFloat(point.z) {
			continue
		}
		spawns = append(spawns, levelSpawn{Dimension: dim.Name(), X: point.x, Y: point.y, Z: point.z})
	}
	s.worldMu.Unlock()
	s.spawnMu.Unlock()
	locked := s.difficultyLocked()
	state := levelState{WorldSeed: s.config.WorldSeed, WorldAge: s.worldAge.Load(), GameRules: s.rules.raw(), Difficulty: &difficulty, DifficultyLocked: &locked,
		BorderCenterX: &borderX, BorderCenterZ: &borderZ, BorderSize: &borderSize,
		BorderDamageAmount: &borderAmount, BorderDamageBuffer: &borderBuffer,
		BorderWarnBlocks: &borderWarnBlocks, BorderWarnTime: &borderWarnTime,
		Spawns: spawns}
	s.weatherMu.Lock()
	state.Raining = s.weather.raining
	state.Thundering = s.weather.thundering
	state.ClearTicks = s.weather.clearTicks
	state.RainTicks = s.weather.rainTicks
	state.ThunderTicks = s.weather.thunderTicks
	s.weatherMu.Unlock()
	s.dragonFightMu.Lock()
	if s.dragonKilled || s.dragonPreviouslyKilled || len(s.dragonGateways) > 0 {
		state.DragonFight = &dragonFightState{
			DragonKilled:     s.dragonKilled,
			PreviouslyKilled: s.dragonPreviouslyKilled,
			Gateways:         append([]int(nil), s.dragonGateways...),
		}
	}
	s.dragonFightMu.Unlock()
	if s.wanderingTrader.started || s.wanderingTrader.activeID != 0 || s.wanderingTrader.activeUUID != "" {
		activeUUID := s.wanderingTrader.activeUUID
		if s.wanderingTrader.activeID != 0 {
			if resolved := s.mobHexUUID(s.wanderingTrader.activeID); resolved != "" {
				activeUUID = resolved
			}
		}
		state.WanderingTrader = &wanderingTraderState{
			Started:       s.wanderingTrader.started,
			NextSpawnTick: s.wanderingTrader.nextSpawnTick,
			ActiveUUID:    activeUUID,
			ActiveSince:   s.wanderingTrader.activeSince,
		}
	}
	state.SculkCursors = s.snapshotSculkCursors()
	state.CoralDeathTicks = s.snapshotCoralDeathTicks()
	state.FrostedIceTicks = s.snapshotFrostedIceTicks()
	_ = s.saveDataStorage()
	_ = s.saveRaids()

	buf, err := r1709MarshalIndentNewline(state)
	if err != nil {
		return err
	}
	defer r1709PutJSONBuf(buf)
	path := filepath.Join(s.config.WorldDir, levelFileName)
	levelSaveMu.Lock()
	defer levelSaveMu.Unlock()
	if err := writeAtomicFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	return s.mirrorVanillaLevelDat(state)
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"runtime/debug"
	"time"

	"gmcs/internal/world"
)

var r1310ErrHibernatePlayersOnline = errors.New("仍有在线玩家，无法进入休眠态")

// IsHibernating 返回服务器当前是否处于 Scale-to-Zero 无人休眠态。
func (s *Server) IsHibernating() bool {
	return s.hibernating.Load()
}

// Hibernate 将无在线玩家的服务器切入低功耗休眠态：
// 1. 全量刷盘玩家数据、实体与所有维度脏区块；
// 2. 卸载全部已加载区块并清空内存常驻实体；
// 3. 标记休眠态暂停后台 Tick 循环，并触发 GC 将闲置堆内存归还操作系统。
// TCP 监听与 Status/Ping 响应保持活跃，新玩家登录时自动秒级唤醒。
func (s *Server) Hibernate() (int, error) {
	s.hibernateMu.Lock()
	defer s.hibernateMu.Unlock()

	if len(s.playerSnapshot()) > 0 {
		return 0, r1310ErrHibernatePlayersOnline
	}
	if s.hibernating.Load() {
		return 0, nil
	}

	if err := s.saveAllPlayerData(); err != nil {
		slog.Warn("休眠前保存玩家数据失败", "error", err)
	}
	if err := s.saveEntities(); err != nil {
		slog.Warn("休眠前保存实体数据失败", "error", err)
	}
	if err := s.saveAllWorlds(); err != nil {
		return 0, fmt.Errorf("休眠前保存世界失败：%w", err)
	}

	var dimsBuf [tickDimensionBucketCount]world.Dimension
	var worldsBuf [tickDimensionBucketCount]*world.World
	s.worldMu.RLock()
	dims := dimsBuf[:0]
	worlds := worldsBuf[:0]
	for dim, w := range s.worlds {
		if w != nil {
			dims = append(dims, dim)
			worlds = append(worlds, w)
		}
	}
	s.worldMu.RUnlock()

	unloaded := 0
	for _, w := range worlds {
		w.WaitAsyncSave()
		chunks, err := w.UnloadAll()
		if err != nil {
			slog.Warn("休眠卸载区块失败", "error", err)
		}
		unloaded += len(chunks)
	}

	s.entityMu.Lock()
	clear(s.mobs)
	clear(s.items)
	s.entityMu.Unlock()

	s.hibernatedDims = append(s.hibernatedDims[:0], dims...)
	s.hibernating.Store(true)
	s.hibernateSince.Store(time.Now().Unix())
	s.hibernateCount.Add(1)

	runtime.GC()
	debug.FreeOSMemory()

	slog.Info("服务器已进入无人休眠态（Scale-to-Zero）", "unloaded_chunks", unloaded)
	return unloaded, nil
}

// Wake 将休眠中的服务器唤醒至正常服务态，重载已持久化的世界实体并恢复后台 Tick。
// 若当前未休眠则直接无锁返回 (false, 0, nil)。
func (s *Server) Wake() (bool, time.Duration, error) {
	if !s.hibernating.Load() {
		return false, 0, nil
	}
	s.hibernateMu.Lock()
	defer s.hibernateMu.Unlock()

	if !s.hibernating.Load() {
		return false, 0, nil
	}
	start := time.Now()
	for _, dim := range s.hibernatedDims {
		if err := s.loadEntitiesFor(dim); err != nil {
			slog.Warn("唤醒恢复实体失败", "dimension", dim, "error", err)
		}
	}
	s.hibernatedDims = s.hibernatedDims[:0]
	s.hibernating.Store(false)
	s.hibernateSince.Store(0)
	s.wakeCount.Add(1)

	elapsed := time.Since(start)
	slog.Info("服务器已从休眠态唤醒", "elapsed_ms", elapsed.Milliseconds())
	return true, elapsed, nil
}

func (s *Server) idleHibernateLoop(ctx context.Context) {
	threshold := time.Duration(s.serverIdleHibernateSeconds()) * time.Second
	if threshold <= 0 {
		return
	}
	poll := 5 * time.Second
	if threshold/2 < poll {
		poll = threshold / 2
	}
	if poll < 100*time.Millisecond {
		poll = 100 * time.Millisecond
	}
	ticker := time.NewTicker(poll)
	defer ticker.Stop()

	var idleSince time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.hibernating.Load() {
				continue
			}
			if len(s.playerSnapshot()) > 0 {
				idleSince = time.Time{}
				continue
			}
			if idleSince.IsZero() {
				idleSince = time.Now()
				continue
			}
			if time.Since(idleSince) >= threshold {
				if _, err := s.Hibernate(); err != nil {
					slog.Warn("自动进入休眠态失败", "error", err)
				}
			}
		}
	}
}

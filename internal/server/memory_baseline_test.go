//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"runtime"
	"testing"
	"unsafe"

	"gmcs/internal/config"
)

// TestPerPlayerMemoryBaselineAndGrowth 自动化验证每玩家会话结构体、异步输出队列
// 及多轮加入-退出周期后的堆内存增长曲线，防止会话/实体/队列引用泄漏。
func TestPerPlayerMemoryBaselineAndGrowth(t *testing.T) {
	sessionBytes := unsafe.Sizeof(session{})
	msgBytes := unsafe.Sizeof(outboundMessage{})
	queueBytes := msgBytes * sessionOutputQueueSize
	t.Logf("session 结构体 = %d B，outboundMessage = %d B，单会话主发送队列 = %d B",
		sessionBytes, msgBytes, queueBytes)
	if sessionBytes > 16*1024 {
		t.Fatalf("session 结构体 %d B 超过 16 KiB 上限", sessionBytes)
	}
	if queueBytes > 64*1024 {
		t.Fatalf("单会话主发送队列 %d B 超过 64 KiB 上限", queueBytes)
	}

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.aiPool.close()
	defer instance.worldFor(0).Close()

	measureHeap := func() uint64 {
		runtime.GC()
		runtime.GC()
		var ms runtime.MemStats
		runtime.ReadMemStats(&ms)
		return ms.HeapAlloc
	}

	// 预热一轮让包级/服务级缓存稳定。
	for i := 0; i < 4; i++ {
		p := newAIParallelTestPlayer(instance, fmt.Sprintf("Warm%d", i), uint64(0x100+i), 0, 64, 0, false)
		removeTestPlayer(instance, p)
	}
	baseline := measureHeap()

	const waves = 3
	const playersPerWave = 8
	var samples [waves]uint64
	for w := 0; w < waves; w++ {
		active := make([]*session, 0, playersPerWave)
		for i := 0; i < playersPerWave; i++ {
			id := uint64(0x200 + w*playersPerWave + i)
			p := newAIParallelTestPlayer(instance, fmt.Sprintf("MemW%dP%d", w, i), id, float64(i), 64, float64(w), false)
			active = append(active, p)
		}
		for _, p := range active {
			removeTestPlayer(instance, p)
		}
		samples[w] = measureHeap()
		t.Logf("第 %d 轮（%d 玩家进退）GC 后 HeapAlloc = %d B (相对基线 %+d B)",
			w+1, playersPerWave, samples[w], int64(samples[w])-int64(baseline))
	}

	// 连续多轮退出后，最后两轮的堆保留增量应保持有界（不超过 2 MiB）。
	var drift int64
	if samples[waves-1] > samples[0] {
		drift = int64(samples[waves-1] - samples[0])
	}
	t.Logf("多轮进退堆漂移 = %d B", drift)
	if drift > 2*1024*1024 {
		t.Fatalf("多轮玩家进退后堆内存持续增长 %d B（超过 2 MiB 阈值）", drift)
	}
}

func removeTestPlayer(instance *Server, target *session) {
	instance.mu.Lock()
	for id, s := range instance.players {
		if s == target {
			delete(instance.players, id)
			break
		}
	}
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
}

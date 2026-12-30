//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestRegionPartitionerDisjointAndMerge(t *testing.T) {
	sched := NewRegionScheduler(1, 2)

	// 两组相距较远的区块群应划分为 2 个互不重叠的区域。
	stats := sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0}, {X: 1, Z: 0},
			{X: 10, Z: 10}, {X: 11, Z: 10},
		},
	})
	if stats.RegionCount != 2 || stats.Created != 2 {
		t.Fatalf("expected 2 created regions, got %+v", stats)
	}
	idA, okA := sched.RegionForChunk(world.DimensionOverworld, world.ChunkPos{X: 0, Z: 0})
	idB, okB := sched.RegionForChunk(world.DimensionOverworld, world.ChunkPos{X: 10, Z: 10})
	if !okA || !okB || idA == idB {
		t.Fatalf("expected two distinct region IDs, got A=(%d,%v) B=(%d,%v)", idA, okA, idB, okB)
	}

	// 向两个区域各投递一条跨区任务；合并后两条任务都应完整保留。
	if !sched.RouteTask(RegionTask{
		Kind:        RegionTaskEntityTransfer,
		TargetDim:   world.DimensionOverworld,
		TargetChunk: world.ChunkPos{X: 0, Z: 0},
		Payload:     "from-A",
	}) {
		t.Fatal("failed to route task to region A")
	}
	if !sched.RouteTask(RegionTask{
		Kind:        RegionTaskBlockUpdate,
		TargetDim:   world.DimensionOverworld,
		TargetChunk: world.ChunkPos{X: 10, Z: 10},
		Payload:     "from-B",
	}) {
		t.Fatal("failed to route task to region B")
	}

	// 通过桥接区块把两个区域连通，触发 Merge。
	bridge := []world.ChunkPos{
		{X: 0, Z: 0}, {X: 1, Z: 0},
		{X: 10, Z: 10}, {X: 11, Z: 10},
	}
	for i := 1; i <= 9; i++ {
		bridge = append(bridge, world.ChunkPos{X: i, Z: i})
	}
	mergeStats := sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: bridge,
	})
	if mergeStats.RegionCount != 1 || mergeStats.MergeCount != 1 || mergeStats.Rerouted != 1 {
		t.Fatalf("expected 1 merged region with 1 rerouted task, got %+v", mergeStats)
	}

	var payloads []string
	report := sched.TickAll(context.Background(), func(r *TickRegion, inbound []RegionTask) {
		for _, task := range inbound {
			payloads = append(payloads, task.Payload.(string))
		}
	})
	if report.RegionCount != 1 || report.TasksDrained != 2 || len(payloads) != 2 {
		t.Fatalf("expected 2 preserved tasks after merge, report=%+v payloads=%v", report, payloads)
	}
}

func TestRegionPartitionerSplitAndReroute(t *testing.T) {
	sched := NewRegionScheduler(1, 2)

	// 初始为一个连通的条带区域 (0,0)..(4,0)。
	initial := []world.ChunkPos{
		{X: 0, Z: 0}, {X: 1, Z: 0}, {X: 2, Z: 0}, {X: 3, Z: 0}, {X: 4, Z: 0},
	}
	sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: initial,
	})
	origID, _ := sched.RegionForChunk(world.DimensionOverworld, world.ChunkPos{X: 0, Z: 0})

	// 分别向两端区块投递待处理任务。
	sched.RouteTask(RegionTask{
		TargetDim:   world.DimensionOverworld,
		TargetChunk: world.ChunkPos{X: 0, Z: 0},
		Payload:     "left",
	})
	sched.RouteTask(RegionTask{
		TargetDim:   world.DimensionOverworld,
		TargetChunk: world.ChunkPos{X: 4, Z: 0},
		Payload:     "right",
	})

	// 卸载中间区块 (2,0)，触发分裂为左 (0..1) 与右 (3..4) 两个区域。
	splitStats := sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: {
			{X: 0, Z: 0}, {X: 1, Z: 0},
			{X: 3, Z: 0}, {X: 4, Z: 0},
		},
	})
	if splitStats.RegionCount != 2 || splitStats.SplitCount != 1 || splitStats.Rerouted != 1 {
		t.Fatalf("expected split into 2 regions with 1 rerouted task, got %+v", splitStats)
	}
	leftID, _ := sched.RegionForChunk(world.DimensionOverworld, world.ChunkPos{X: 0, Z: 0})
	rightID, _ := sched.RegionForChunk(world.DimensionOverworld, world.ChunkPos{X: 4, Z: 0})
	if leftID != origID || rightID == origID {
		t.Fatalf("expected left to keep origID=%d and right to get new ID, got left=%d right=%d", origID, leftID, rightID)
	}

	gotByRegion := make(map[RegionID][]string)
	var mu atomic.Int32
	sched.TickAll(context.Background(), func(r *TickRegion, inbound []RegionTask) {
		for !mu.CompareAndSwap(0, 1) {
		}
		for _, task := range inbound {
			gotByRegion[r.ID] = append(gotByRegion[r.ID], task.Payload.(string))
		}
		mu.Store(0)
	})
	if len(gotByRegion[leftID]) != 1 || gotByRegion[leftID][0] != "left" {
		t.Fatalf("left region got %v, want [left]", gotByRegion[leftID])
	}
	if len(gotByRegion[rightID]) != 1 || gotByRegion[rightID][0] != "right" {
		t.Fatalf("right region got %v, want [right]", gotByRegion[rightID])
	}
}

func TestRegionSchedulerParallelAndCrossRegionTasks(t *testing.T) {
	sched := NewRegionScheduler(1, 4)

	const numRegions = 16
	chunks := make([]world.ChunkPos, 0, numRegions*4)
	for i := 0; i < numRegions; i++ {
		baseX := i * 10
		chunks = append(chunks,
			world.ChunkPos{X: baseX, Z: 0},
			world.ChunkPos{X: baseX + 1, Z: 0},
			world.ChunkPos{X: baseX, Z: 1},
			world.ChunkPos{X: baseX + 1, Z: 1},
		)
	}
	stats := sched.Reconcile(map[world.Dimension][]world.ChunkPos{
		world.DimensionOverworld: chunks,
	})
	if stats.RegionCount != numRegions {
		t.Fatalf("expected %d regions, got %d", numRegions, stats.RegionCount)
	}

	// 连续运行 20 tick，每 tick 每个区域向下一个区域投递 1 条跨区任务（无数据竞争）。
	var processed atomic.Int64
	const ticks = 20
	for tick := 0; tick < ticks; tick++ {
		report := sched.TickAll(context.Background(), func(r *TickRegion, inbound []RegionTask) {
			processed.Add(int64(len(inbound)))
			if tick < ticks-1 {
				nextIdx := (r.Chunks[0].X/10 + 1) % numRegions
				sched.RouteTask(RegionTask{
					Kind:        RegionTaskProjectileTransfer,
					TargetDim:   world.DimensionOverworld,
					TargetChunk: world.ChunkPos{X: nextIdx * 10, Z: 0},
					SourceID:    r.ID,
				})
			}
		})
		if report.RegionCount != numRegions {
			t.Fatalf("tick %d: expected %d regions ticked, got %d", tick, numRegions, report.RegionCount)
		}
	}
	want := int64((ticks - 1) * numRegions)
	if processed.Load() != want {
		t.Fatalf("processed %d cross-region tasks, want %d", processed.Load(), want)
	}
	snaps := sched.Snapshot()
	if len(snaps) != numRegions {
		t.Fatalf("snapshot len = %d, want %d", len(snaps), numRegions)
	}
	for _, snap := range snaps {
		if snap.TickCount != ticks || snap.PendingTasks != 0 || snap.DroppedTasks != 0 {
			t.Fatalf("unexpected region snapshot: %+v", snap)
		}
	}
}

func BenchmarkRegionSchedulerParallel100Players(b *testing.B) {
	// 模拟 100 名玩家分布在 16 个互不重叠的活跃区域中（每区 9 个区块）。
	chunks := make([]world.ChunkPos, 0, 16*9)
	for i := 0; i < 16; i++ {
		bx := i * 16
		for dx := 0; dx < 3; dx++ {
			for dz := 0; dz < 3; dz++ {
				chunks = append(chunks, world.ChunkPos{X: bx + dx, Z: dz})
			}
		}
	}
	run := func(b *testing.B, workers int) {
		sched := NewRegionScheduler(1, workers)
		sched.Reconcile(map[world.Dimension][]world.ChunkPos{
			world.DimensionOverworld: chunks,
		})
		ctx := context.Background()
		b.ReportAllocs()
		b.ResetTimer()
		for b.Loop() {
			sched.TickAll(ctx, func(r *TickRegion, inbound []RegionTask) {
				// 模拟每区域 6 名玩家 + 若干生物/方块实体轻计算负载。
				var acc uint64 = uint64(r.ID) + uint64(len(inbound))
				for i := 0; i < 4000; i++ {
					acc = acc*6364136223846793005 + 1442695040888963407
				}
				if acc == 0 {
					r.LastTickNanos.Store(0)
				}
			})
		}
	}
	b.Run("serial_1w", func(b *testing.B) { run(b, 1) })
	b.Run("parallel_gomaxprocs", func(b *testing.B) { run(b, runtime.GOMAXPROCS(0)) })
}

func TestRegionSchedulerServerIntegrationAndObservability(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WebAdminSecret = "test-secret-regions"
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatalf("newServer failed: %v", err)
	}
	defer srv.closeWorlds()

	// 在两个相距较远的坐标添加 /forceload 区块，验证 Server tick 自动形成 2 个独立区域。
	srv.forceLoadMu.Lock()
	srv.forceLoaded = map[world.Dimension]map[world.ChunkPos]struct{}{
		world.DimensionOverworld: {
			{X: 0, Z: 0}:   {},
			{X: 1, Z: 0}:   {},
			{X: 20, Z: 20}: {},
		},
	}
	srv.forceLoadMu.Unlock()

	srv.tick()
	snap := srv.MetricsSnapshot()
	if snap.ActiveRegions != 2 {
		t.Fatalf("expected 2 active regions, got %d", snap.ActiveRegions)
	}
	if snap.RegionReconciles < 1 {
		t.Fatalf("expected RegionReconciles >= 1, got %d", snap.RegionReconciles)
	}

	// 投递跨区域异步任务，验证在下一帧 tick 中被目标区域执行并计入指标。
	var ran atomic.Bool
	ok := srv.RouteRegionTask(RegionTask{
		Kind:        RegionTaskEntityTransfer,
		TargetDim:   world.DimensionOverworld,
		TargetChunk: world.ChunkPos{X: 20, Z: 20},
		Run: func(region *TickRegion) {
			if region.ContainsChunk(world.ChunkPos{X: 20, Z: 20}) {
				ran.Store(true)
			}
		},
	})
	if !ok {
		t.Fatalf("RouteRegionTask returned false for active forceload chunk")
	}
	srv.tick()
	if !ran.Load() {
		t.Fatalf("routed region task was not executed on tick")
	}
	snap = srv.MetricsSnapshot()
	if snap.RegionTasksDrained < 1 {
		t.Fatalf("expected RegionTasksDrained >= 1, got %d", snap.RegionTasksDrained)
	}

	// 验证 Prometheus 指标导出包含区域计数、每区 MSPT 与邮箱任务计数。
	prom := srv.RenderPrometheusMetrics()
	for _, want := range []string{
		"gmcs_regions_active 2",
		"gmcs_region_mspt_max_milliseconds",
		"gmcs_region_tasks_drained_total 1",
		"gmcs_region_last_tick_milliseconds{",
	} {
		if !strings.Contains(prom, want) {
			t.Fatalf("prometheus output missing %q", want)
		}
	}

	// 验证 WebAdmin /api/status 与 /api/regions 返回区域状态。
	handler := srv.webAdminHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	req.Header.Set("Authorization", "Bearer test-secret-regions")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/status status = %d, want 200", rec.Code)
	}
	var st webAdminStatusDTO
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode /api/status: %v", err)
	}
	if st.ActiveRegions != 2 || st.RegionTasksDrained < 1 {
		t.Fatalf("unexpected /api/status region fields: %+v", st)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/api/regions", nil)
	req2.Header.Set("Authorization", "Bearer test-secret-regions")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("/api/regions status = %d, want 200", rec2.Code)
	}
	var regResp struct {
		Regions      []webAdminRegionDTO `json:"regions"`
		TasksDrained uint64              `json:"tasks_drained"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &regResp); err != nil {
		t.Fatalf("decode /api/regions: %v", err)
	}
	if len(regResp.Regions) != 2 || regResp.TasksDrained < 1 {
		t.Fatalf("unexpected /api/regions payload: %+v", regResp)
	}
}

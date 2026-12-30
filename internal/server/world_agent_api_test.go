//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gmcs/internal/world"
)

func TestAgentObserveActAndHTTPAPI(t *testing.T) {
	srv := newTestHeadlessServer(t, 202604)
	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatalf("load chunk: %v", err)
	}
	w.SetBlock(2, 80, 2, world.AirBlock)

	h := srv.AgentHTTPHandler()
	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode: %v", err)
			}
		}
		req := httptest.NewRequest(method, path, &buf)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Take initial in-memory snapshot via HTTP
	snapRec := doJSON(http.MethodPost, "/v1/world/snapshot", map[string]any{})
	if snapRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/world/snapshot = %d: %s", snapRec.Code, snapRec.Body.String())
	}
	var snapResp struct {
		SnapshotID string `json:"snapshot_id"`
	}
	if err := json.Unmarshal(snapRec.Body.Bytes(), &snapResp); err != nil || snapResp.SnapshotID == "" {
		t.Fatalf("invalid snapshot response: %s", snapRec.Body.String())
	}

	// 2. Spawn virtual agent
	spawnRec := doJSON(http.MethodPost, "/v1/agents", map[string]any{
		"id": "bot-1", "x": 1.5, "y": 80.0, "z": 1.5,
	})
	if spawnRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/agents = %d: %s", spawnRec.Code, spawnRec.Body.String())
	}

	// 3. Observe local 5x5x5 voxel grid (radius=2 -> 125 voxels)
	obsRec := doJSON(http.MethodGet, "/v1/agents/bot-1/observe?radius=2", nil)
	if obsRec.Code != http.StatusOK {
		t.Fatalf("GET observe = %d: %s", obsRec.Code, obsRec.Body.String())
	}
	var obs AgentObservation
	if err := json.Unmarshal(obsRec.Body.Bytes(), &obs); err != nil {
		t.Fatalf("decode obs: %v", err)
	}
	if len(obs.Voxels) != 125 || obs.Health != 20 || obs.Food != 20 {
		t.Fatalf("unexpected observation: voxels=%d health=%v food=%d", len(obs.Voxels), obs.Health, obs.Food)
	}

	// 4. Place stone at (2, 80, 2) + advance 1 tick
	placeRec := doJSON(http.MethodPost, "/v1/agents/bot-1/step", AgentAction{
		Type: "place", TargetX: 2, TargetY: 80, TargetZ: 2,
		BlockName: "minecraft:stone", StepTicks: 1, ObserveRadius: 1,
	})
	if placeRec.Code != http.StatusOK {
		t.Fatalf("place step = %d: %s", placeRec.Code, placeRec.Body.String())
	}
	var placeRes AgentStepResult
	if err := json.Unmarshal(placeRec.Body.Bytes(), &placeRes); err != nil {
		t.Fatalf("decode place result: %v", err)
	}
	if !placeRes.Success || placeRes.SteppedTicks != 1 || w.BlockAt(2, 80, 2) != world.StoneBlock {
		t.Fatalf("place failed: %+v block=%d", placeRes, w.BlockAt(2, 80, 2))
	}

	// 5. Move + dig (2, 80, 2)
	moveRes, err := srv.ActAgent("bot-1", AgentAction{Type: "move", DX: 0.5, Yaw: 90, Pitch: 15, StepTicks: 2, ObserveRadius: 1})
	if err != nil || !moveRes.Success || moveRes.Observation.X != 2.0 || moveRes.Observation.Yaw != 90 {
		t.Fatalf("move failed: err=%v res=%+v", err, moveRes)
	}
	digRes, err := srv.ActAgent("bot-1", AgentAction{Type: "dig", TargetX: 2, TargetY: 80, TargetZ: 2, StepTicks: 1, ObserveRadius: 1})
	if err != nil || !digRes.Success || digRes.PreviousBlock != world.StoneBlock || w.BlockAt(2, 80, 2) != world.AirBlock {
		t.Fatalf("dig failed: err=%v res=%+v", err, digRes)
	}

	// 6. Restore snapshot via HTTP -> gameTick resets to 0
	restoreRec := doJSON(http.MethodPost, "/v1/world/restore", map[string]any{"snapshot_id": snapResp.SnapshotID})
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore = %d: %s", restoreRec.Code, restoreRec.Body.String())
	}
	if srv.GameTick() != 0 {
		t.Fatalf("expected GameTick=0 after restore, got %d", srv.GameTick())
	}
}

func BenchmarkAgentStepObserve(b *testing.B) {
	srv := newTestHeadlessServer(b, 2026)
	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		b.Fatalf("load chunk: %v", err)
	}
	srv.SpawnAgent("bench-bot", 8.5, 80.0, 8.5)
	act := AgentAction{Type: "move", DX: 0.01, StepTicks: 1, ObserveRadius: 2}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := srv.ActAgent("bench-bot", act); err != nil {
			b.Fatalf("ActAgent: %v", err)
		}
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gmcs/internal/config"
)

func TestWebAdminDashboardAndAPI(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.WebAdminEnabled = true
	cfg.WebAdminSecret = "super-secret-admin-token"
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("New server: %v", err)
	}

	h := srv.webAdminHandler()
	authHeader := "Bearer " + cfg.WebAdminSecret

	// 1. Embedded HTML dashboard at /
	rootRec := httptest.NewRecorder()
	h.ServeHTTP(rootRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rootRec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rootRec.Code)
	}
	if !strings.Contains(rootRec.Body.String(), "gmcs 嵌入式运维控制台") {
		t.Fatalf("GET / missing expected dashboard title")
	}

	// 2. Unauthorized / wrong token -> 401
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/status without token = %d, want 401", unauthRec.Code)
	}
	wrongRec := httptest.NewRecorder()
	wrongReq := httptest.NewRequest(http.MethodGet, "/api/status", nil)
	wrongReq.Header.Set("Authorization", "Bearer wrong-token")
	h.ServeHTTP(wrongRec, wrongReq)
	if wrongRec.Code != http.StatusUnauthorized {
		t.Fatalf("GET /api/status with wrong token = %d, want 401", wrongRec.Code)
	}

	doAuthed := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Authorization", authHeader)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 3. GET /api/status
	stRec := doAuthed(http.MethodGet, "/api/status", nil)
	if stRec.Code != http.StatusOK {
		t.Fatalf("GET /api/status = %d: %s", stRec.Code, stRec.Body.String())
	}
	var status webAdminStatusDTO
	if err := json.Unmarshal(stRec.Body.Bytes(), &status); err != nil {
		t.Fatalf("decode /api/status: %v", err)
	}
	if status.TPS <= 0 || status.Goroutines <= 0 {
		t.Fatalf("unexpected /api/status payload: %+v", status)
	}

	// 4. GET /api/players and /api/chunks
	plRec := doAuthed(http.MethodGet, "/api/players", nil)
	if plRec.Code != http.StatusOK {
		t.Fatalf("GET /api/players = %d", plRec.Code)
	}
	if _, err := srv.testWorld().Chunk(0, 0); err != nil {
		t.Fatalf("load chunk: %v", err)
	}
	chRec := doAuthed(http.MethodGet, "/api/chunks", nil)
	if chRec.Code != http.StatusOK || !strings.Contains(chRec.Body.String(), `"minecraft:overworld"`) {
		t.Fatalf("GET /api/chunks = %d body=%s", chRec.Code, chRec.Body.String())
	}

	// 5. GET & POST /api/config
	postCfg := doAuthed(http.MethodPost, "/api/config", webAdminConfigDTO{
		MOTD:                 "Updated via WebAdmin",
		MaxPlayers:           42,
		IdleHibernateSeconds: 120,
	})
	if postCfg.Code != http.StatusOK {
		t.Fatalf("POST /api/config = %d: %s", postCfg.Code, postCfg.Body.String())
	}
	getCfg := doAuthed(http.MethodGet, "/api/config", nil)
	var cfgResp webAdminConfigDTO
	if err := json.Unmarshal(getCfg.Body.Bytes(), &cfgResp); err != nil {
		t.Fatalf("decode /api/config: %v", err)
	}
	if cfgResp.MOTD != "Updated via WebAdmin" || cfgResp.MaxPlayers != 42 || cfgResp.IdleHibernateSeconds != 120 {
		t.Fatalf("unexpected updated config: %+v", cfgResp)
	}

	// 6. POST /api/action (command, hibernate, wake)
	cmdRec := doAuthed(http.MethodPost, "/api/action", webAdminActionRequest{Action: "command", Command: "list"})
	if cmdRec.Code != http.StatusOK {
		t.Fatalf("POST /api/action command = %d: %s", cmdRec.Code, cmdRec.Body.String())
	}
	hibRec := doAuthed(http.MethodPost, "/api/action", webAdminActionRequest{Action: "hibernate"})
	if hibRec.Code != http.StatusOK || !srv.IsHibernating() {
		t.Fatalf("POST /api/action hibernate = %d, hibernating=%v", hibRec.Code, srv.IsHibernating())
	}
	wakeRec := doAuthed(http.MethodPost, "/api/action", webAdminActionRequest{Action: "wake"})
	if wakeRec.Code != http.StatusOK || srv.IsHibernating() {
		t.Fatalf("POST /api/action wake = %d, hibernating=%v", wakeRec.Code, srv.IsHibernating())
	}
}

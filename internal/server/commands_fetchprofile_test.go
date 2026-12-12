//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestFetchProfileByNameAndUUID 验证 /fetchprofile 使用可注入 HTTP 客户端
// 查询 Mojang 档案服务，并按名字/UUID 两种输入输出 name 与 UUID。
func TestFetchProfileByNameAndUUID(t *testing.T) {
	spec, ok := commandByName("fetchprofile")
	if !ok || spec.Level != 2 || spec.Node != "gmcs.command.fetchprofile" {
		t.Fatalf("fetchprofile command spec = %#v, ok=%v", spec, ok)
	}
	const undashed = "069a79f444e94726a5befca90e38aaf5"
	uuid, err := parseUndashedUUID(undashed)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/users/profiles/minecraft/Steve":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + undashed + `","name":"Steve"}`))
		case "/session/minecraft/profile/" + undashed:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"` + undashed + `","name":"Steve","properties":[]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	instance, player, buffer := newExecuteTestServer(t)
	instance.profileAPIURL = server.URL
	instance.config.SessionServerURL = server.URL
	instance.httpClient = server.Client()

	instance.handleCommand(player, "/fetchprofile Steve")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "Steve") || !strings.Contains(output, uuidString(uuid)) {
		t.Fatalf("fetchprofile by name output = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, "/fetchprofile "+undashed)
	output = sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "Steve") || !strings.Contains(output, uuidString(uuid)) {
		t.Fatalf("fetchprofile by uuid output = %q", output)
	}
}

// TestFetchProfileNotFoundAndTimeout 验证 404 与超时都返回明确错误，且不依赖
// 真实网络。
func TestFetchProfileNotFoundAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "Slow") {
			time.Sleep(300 * time.Millisecond)
			_, _ = w.Write([]byte(`{"id":"069a79f444e94726a5befca90e38aaf5","name":"Slow"}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	instance, player, buffer := newExecuteTestServer(t)
	instance.profileAPIURL = server.URL
	instance.config.SessionServerURL = server.URL
	instance.httpClient = server.Client()

	instance.handleCommand(player, "/fetchprofile Nobody")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未找到档案") {
		t.Fatalf("404 output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/fetchprofile NameThatIsTooLong")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "无效的玩家名或 UUID") {
		t.Fatalf("long name output = %q", output)
	}

	slowClient := server.Client()
	slowClient.Timeout = 50 * time.Millisecond
	instance.httpClient = slowClient
	buffer.Reset()
	instance.handleCommand(player, "/fetchprofile Slow")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "查询档案失败") {
		t.Fatalf("timeout output = %q", output)
	}
}

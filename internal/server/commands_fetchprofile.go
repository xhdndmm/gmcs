//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gmcs/internal/protocol"
)

// defaultProfileAPIURL 是 Mojang 按玩家名查询档案的默认服务基地址。
// UUID 查询复用 config.SessionServerURL（默认 sessionserver.mojang.com）。
const defaultProfileAPIURL = "https://api.mojang.com"

var errProfileNotFound = errors.New("未找到档案")

// profileLookupResponse 是 Mojang 档案查询 API 的公共字段子集。
type profileLookupResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// handleFetchProfileCommand 实现 /fetchprofile <name|uuid>：
//
//	/fetchprofile <玩家名>   GET <api>/users/profiles/minecraft/<name>
//	/fetchprofile <UUID>     GET <session>/session/minecraft/profile/<uuid>
//
// HTTP 客户端通过 s.httpClient 注入（测试使用 httptest 服务）；网络错误、
// 404/204 与非法响应都会明确报错，不访问真实网络以外的地址。
func (s *Server) handleFetchProfileCommand(player *session, argument string) {
	var fieldBuf [2]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) != 1 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/fetchprofile <玩家名|UUID>"))
		return
	}
	query := fields[0]
	if uuid, err := parseUndashedUUID(query); err == nil {
		name, err := s.fetchProfileByUUID(uuid)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat(err.Error()))
			return
		}
		var buf [128]byte
		b := append(buf[:0], "档案："...)
		b = append(b, name...)
		b = append(b, "（UUID "...)
		b = r1910AppendUUIDHex(b, uuid)
		b = append(b, "）"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	if !isValidMinecraftProfileName(query) {
		player.tryWrite(protocol.EncodeSystemChat("无效的玩家名或 UUID：" + query))
		return
	}
	name, uuid, err := s.fetchProfileByName(query)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat(err.Error()))
		return
	}
	var buf [128]byte
	b := append(buf[:0], "档案："...)
	b = append(b, name...)
	b = append(b, "（UUID "...)
	b = r1910AppendUUIDHex(b, uuid)
	b = append(b, "）"...)
	player.tryWrite(protocol.EncodeSystemChat(string(b)))
}

func isValidMinecraftProfileName(name string) bool {
	if len(name) == 0 || len(name) > 16 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

func (s *Server) fetchProfileByName(name string) (string, [16]byte, error) {
	var uuid [16]byte
	if !isValidMinecraftProfileName(name) {
		return "", uuid, fmt.Errorf("无效的玩家名：%s", name)
	}
	// isValidMinecraftProfileName only allows [a-zA-Z0-9_], all URL-unreserved.
	const path = "/users/profiles/minecraft/"
	base := s.profileAPIBase()
	var b strings.Builder
	b.Grow(len(base) + len(path) + len(name))
	b.WriteString(base)
	b.WriteString(path)
	b.WriteString(name)
	response, err := s.fetchProfileLookup(b.String())
	if err != nil {
		return "", uuid, err
	}
	if response.Name == "" {
		return "", uuid, fmt.Errorf("档案服务返回缺少 name")
	}
	uuid, err = parseUndashedUUID(response.ID)
	if err != nil {
		return "", uuid, fmt.Errorf("档案服务返回无效 UUID：%w", err)
	}
	return response.Name, uuid, nil
}

func (s *Server) fetchProfileByUUID(uuid [16]byte) (string, error) {
	const path = "/session/minecraft/profile/"
	base := s.sessionServerBase()
	var hexBuf [32]byte
	hex.Encode(hexBuf[:], uuid[:])
	var b strings.Builder
	b.Grow(len(base) + len(path) + len(hexBuf))
	b.WriteString(base)
	b.WriteString(path)
	b.Write(hexBuf[:])
	response, err := s.fetchProfileLookup(b.String())
	if err != nil {
		return "", err
	}
	if response.Name == "" {
		return "", fmt.Errorf("档案服务返回缺少 name")
	}
	if response.ID != "" {
		parsed, err := parseUndashedUUID(response.ID)
		if err != nil {
			return "", fmt.Errorf("档案服务返回无效 UUID：%w", err)
		}
		if parsed != uuid {
			return "", fmt.Errorf("档案服务返回的 UUID 与查询不一致")
		}
	}
	return response.Name, nil
}

const (
	fetchProfileMaxResponseBytes = 128 << 10
	fetchProfileMaxInFlight      = 8
)

var (
	fetchProfileInFlightSem  = make(chan struct{}, fetchProfileMaxInFlight)
	defaultProfileHTTPClient = &http.Client{
		Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

// fetchProfileLookup 执行一次档案查询并解析公共字段。
func (s *Server) fetchProfileLookup(endpoint string) (profileLookupResponse, error) {
	var response profileLookupResponse
	parsedURL, err := url.Parse(endpoint)
	if err != nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") || parsedURL.Host == "" {
		return response, fmt.Errorf("构建档案请求失败：无效的档案服务地址")
	}
	select {
	case fetchProfileInFlightSem <- struct{}{}:
		defer func() { <-fetchProfileInFlightSem }()
	default:
		return response, fmt.Errorf("档案查询并发已达上限，请稍后重试")
	}
	request, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return response, fmt.Errorf("构建档案请求失败：%w", err)
	}
	client := s.httpClient
	if client == nil {
		client = defaultProfileHTTPClient
	} else if client.CheckRedirect == nil {
		copied := *client
		copied.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		if copied.Timeout <= 0 {
			copied.Timeout = 10 * time.Second
		}
		client = &copied
	}
	httpResponse, err := client.Do(request)
	if err != nil {
		return response, fmt.Errorf("查询档案失败：%w", err)
	}
	defer func() { _ = httpResponse.Body.Close() }()
	switch httpResponse.StatusCode {
	case http.StatusOK:
	case http.StatusNoContent, http.StatusNotFound:
		return response, errProfileNotFound
	default:
		return response, fmt.Errorf("档案服务返回状态码 %d", httpResponse.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(httpResponse.Body, fetchProfileMaxResponseBytes)).Decode(&response); err != nil {
		return response, fmt.Errorf("解析档案响应失败：%w", err)
	}
	return response, nil
}

func (s *Server) profileAPIBase() string {
	base := r1910TrimSuffixSlash(r1910TrimSpace(s.profileAPIURL))
	if base != "" {
		return base
	}
	// 测试/私有认证服务通常让档案查询与会话服务共用基地址；默认配置仍
	// 使用 Mojang 的 api.mojang.com。
	session := r1910TrimSuffixSlash(r1910TrimSpace(s.config.SessionServerURL))
	if session != "" && session != "https://sessionserver.mojang.com" {
		return session
	}
	return defaultProfileAPIURL
}

func (s *Server) sessionServerBase() string {
	base := r1910TrimSuffixSlash(r1910TrimSpace(s.config.SessionServerURL))
	if base == "" {
		return "https://sessionserver.mojang.com"
	}
	return base
}

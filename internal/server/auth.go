//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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

const (
	maxSessionResponseBytes = 1 << 20
	maxSessionTimeout       = 10 * time.Second
	maxSessionProperties    = 16
	maxSessionPropNameLen   = 64
	maxSessionPropValueLen  = 16384
	maxSessionPropSigLen    = 4096
	maxSessionUsernameLen   = 64
	maxSessionServerHashLen = 128
)

// errSessionRejected 表示会话服务器确认该玩家未通过正版认证。
var errSessionRejected = errors.New("session server rejected the account")

// playerProfile 是会话服务器返回的玩家档案。
type playerProfile struct {
	UUID       [16]byte
	Name       string
	Properties []protocol.GameProfileProperty
}

// verifySession 调用会话服务器（hasJoined）验证玩家已通过 Mojang 认证。
// serverHash 是由 protocol.ServerHash 计算的 serverId。
func (s *Server) verifySession(username, serverHash string) (*playerProfile, error) {
	if s == nil {
		return nil, errors.New("nil server")
	}
	if username == "" || len(username) > maxSessionUsernameLen || hasControlChar(username) {
		return nil, fmt.Errorf("无效的用户名：%q", username)
	}
	if serverHash == "" || len(serverHash) > maxSessionServerHashLen || hasControlChar(serverHash) {
		return nil, errors.New("无效的会话哈希")
	}
	endpoint := strings.TrimSuffix(strings.TrimSpace(s.config.SessionServerURL), "/") + "/session/minecraft/hasJoined"
	parsedURL, err := url.Parse(endpoint)
	if err != nil || (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || parsedURL.Host == "" {
		return nil, fmt.Errorf("无效的会话服务器地址：%q", s.config.SessionServerURL)
	}
	request, err := http.NewRequest(http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return nil, err
	}
	var qb strings.Builder
	qb.Grow(len(username) + len(serverHash) + 20)
	qb.WriteString("serverId=")
	qb.WriteString(url.QueryEscape(serverHash))
	qb.WriteString("&username=")
	qb.WriteString(url.QueryEscape(username))
	request.URL.RawQuery = qb.String()

	client := http.Client{Timeout: maxSessionTimeout}
	if s.httpClient != nil {
		client = *s.httpClient
		if client.Timeout <= 0 || client.Timeout > maxSessionTimeout {
			client.Timeout = maxSessionTimeout
		}
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}

	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("请求会话服务器：%w", err)
	}
	// 响应体已被完整读取/编码，Close 错误无可恢复动作。
	defer func() { _ = response.Body.Close() }()

	switch response.StatusCode {
	case http.StatusOK:
		// 继续解析。
	case http.StatusNoContent:
		return nil, errSessionRejected
	default:
		return nil, fmt.Errorf("会话服务器返回状态码 %d", response.StatusCode)
	}

	var payload struct {
		ID         string `json:"id"`
		Name       string `json:"name"`
		Properties []struct {
			Name      string `json:"name"`
			Value     string `json:"value"`
			Signature string `json:"signature"`
		} `json:"properties"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxSessionResponseBytes)).Decode(&payload); err != nil {
		return nil, fmt.Errorf("解析会话服务器响应：%w", err)
	}
	if payload.Name == "" || len(payload.Name) > maxSessionUsernameLen || hasControlChar(payload.Name) {
		return nil, fmt.Errorf("会话服务器返回无效玩家名：%q", payload.Name)
	}
	if !strings.EqualFold(payload.Name, username) {
		return nil, fmt.Errorf("会话服务器返回不匹配的玩家名：%q", payload.Name)
	}
	if len(payload.Properties) > maxSessionProperties {
		return nil, fmt.Errorf("会话服务器返回过多属性：%d", len(payload.Properties))
	}
	uuid, err := parseUndashedUUID(payload.ID)
	if err != nil {
		return nil, err
	}
	profile := &playerProfile{
		UUID:       uuid,
		Name:       payload.Name,
		Properties: make([]protocol.GameProfileProperty, 0, len(payload.Properties)),
	}
	for _, property := range payload.Properties {
		if len(property.Name) > maxSessionPropNameLen || len(property.Value) > maxSessionPropValueLen || len(property.Signature) > maxSessionPropSigLen {
			return nil, fmt.Errorf("会话服务器返回超长属性：%q", property.Name)
		}
		profile.Properties = append(profile.Properties, protocol.GameProfileProperty{
			Name:      property.Name,
			Value:     property.Value,
			Signature: property.Signature,
			Signed:    property.Signature != "",
		})
	}
	return profile, nil
}

func r1903HexNibble(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

// parseUndashedUUID 解析 32 位十六进制 UUID 或标准 36 位带连字符 UUID（8-4-4-4-12）。
func parseUndashedUUID(value string) ([16]byte, error) {
	var uuid [16]byte
	var compact [32]byte
	switch len(value) {
	case 32:
		if strings.IndexByte(value, '-') >= 0 {
			return uuid, fmt.Errorf("无效的 UUID：%q", value)
		}
		copy(compact[:], value)
	case 36:
		if value[8] != '-' || value[13] != '-' || value[18] != '-' || value[23] != '-' {
			return uuid, fmt.Errorf("无效的 UUID：%q", value)
		}
		copy(compact[0:8], value[0:8])
		copy(compact[8:12], value[9:13])
		copy(compact[12:16], value[14:18])
		copy(compact[16:20], value[19:23])
		copy(compact[20:32], value[24:36])
	default:
		return uuid, fmt.Errorf("无效的 UUID：%q", value)
	}
	for i := 0; i < 16; i++ {
		hi, ok1 := r1903HexNibble(compact[i*2])
		lo, ok2 := r1903HexNibble(compact[i*2+1])
		if !ok1 || !ok2 {
			return [16]byte{}, fmt.Errorf("无效的 UUID：%q", value)
		}
		uuid[i] = (hi << 4) | lo
	}
	return uuid, nil
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// defaultMojangPublicKeysURL 是 Mojang 玩家证书公钥接口。
const defaultMojangPublicKeysURL = "https://api.minecraftservices.com/publickeys"

// defaultMojangSessionServerURL 与 config 默认会话服务器一致；只有在线模式
// 且仍使用 Mojang 官方会话服务器时才自动拉取玩家证书公钥（测试/自定义
// 认证服务器不产生外网请求）。
const defaultMojangSessionServerURL = "https://sessionserver.mojang.com"

// Mojang 玩家证书（会话公钥）签名验证。
//
// 原版 ProfilePublicKey.Data 的 keySignature 由 Mojang 服务密钥用
// SHA1withRSA（PKCS#1 v1.5）签名，签名负载为：
//
//	profileUUID（16 字节，大端）
//	expiresAt（8 字节，Unix 毫秒，大端）
//	publicKey（客户端上报的 DER 编码 X.509 公钥原始字节）
//
// 服务端公钥来自 https://api.minecraftservices.com/publickeys 的
// playerCertificateKeys；gmcs 目前没有在启动时自动拉取并轮换该列表
// （离线/测试环境不应强制联网），而是提供验证函数与可注入的
// Server.chatServicesKeys。配置了至少一个服务公钥时 acceptChatSession
// 会执行验证并拒绝无效签名；未配置时保持旧行为并在文档中标注限制。

// mojangPlayerKeySignaturePayload 构造被 Mojang 签名的负载。
func mojangPlayerKeySignaturePayload(profileUUID [16]byte, expireMillis int64, encodedKey []byte) []byte {
	payload := make([]byte, 16+8+len(encodedKey))
	copy(payload[0:16], profileUUID[:])
	binary.BigEndian.PutUint64(payload[16:24], uint64(expireMillis))
	copy(payload[24:], encodedKey)
	return payload
}

// mojangPlayerKeySignatureDigest 计算 Mojang 玩家证书签名负载的 SHA-1 摘要，
// 对常见 DER 公钥（≤488 字节，覆盖 RSA-2048）使用栈缓冲避免堆分配。
func mojangPlayerKeySignatureDigest(profileUUID [16]byte, expireMillis int64, encodedKey []byte) [sha1.Size]byte {
	var stackBuf [640]byte
	total := 16 + 8 + len(encodedKey)
	if total <= len(stackBuf) {
		copy(stackBuf[0:16], profileUUID[:])
		binary.BigEndian.PutUint64(stackBuf[16:24], uint64(expireMillis))
		copy(stackBuf[24:total], encodedKey)
		return sha1.Sum(stackBuf[:total])
	}
	return sha1.Sum(mojangPlayerKeySignaturePayload(profileUUID, expireMillis, encodedKey))
}

// verifyMojangPlayerKeySignature 用单个服务公钥验证会话公钥签名。
func verifyMojangPlayerKeySignature(serviceKey *rsa.PublicKey, profileUUID [16]byte, expireMillis int64, encodedKey, signature []byte) error {
	if serviceKey == nil || serviceKey.N == nil {
		return fmt.Errorf("Mojang 服务公钥为空")
	}
	if len(signature) == 0 {
		return fmt.Errorf("会话公钥签名缺失")
	}
	digest := mojangPlayerKeySignatureDigest(profileUUID, expireMillis, encodedKey)
	if err := rsa.VerifyPKCS1v15(serviceKey, crypto.SHA1, digest[:], signature); err != nil {
		return fmt.Errorf("会话公钥签名无效：%w", err)
	}
	return nil
}

// mojangPublicKeysResponse 是 GET /publickeys 的 JSON 结构（只取玩家证书
// 公钥；profilePropertyKeys/authenticationKeys 用于其它签名）。
type mojangPublicKeysResponse struct {
	PlayerCertificateKeys []struct {
		PublicKey string `json:"publicKey"`
	} `json:"playerCertificateKeys"`
}

// parseMojangPlayerCertificateKeys 解析 /publickeys JSON 中的
// playerCertificateKeys（base64 编码的 SubjectPublicKeyInfo DER RSA 公钥）。
func parseMojangPlayerCertificateKeys(body []byte) ([]*rsa.PublicKey, error) {
	var response mojangPublicKeysResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("解析 Mojang publickeys JSON：%w", err)
	}
	keys := make([]*rsa.PublicKey, 0, len(response.PlayerCertificateKeys))
	for _, entry := range response.PlayerCertificateKeys {
		der, err := base64.StdEncoding.DecodeString(strings.TrimSpace(entry.PublicKey))
		if err != nil {
			return nil, fmt.Errorf("解码 playerCertificateKey base64：%w", err)
		}
		parsed, err := x509.ParsePKIXPublicKey(der)
		if err != nil {
			return nil, fmt.Errorf("解析 playerCertificateKey DER：%w", err)
		}
		key, ok := parsed.(*rsa.PublicKey)
		if !ok || key.N == nil {
			return nil, fmt.Errorf("playerCertificateKey 不是 RSA 公钥")
		}
		if bits := key.N.BitLen(); bits < 2048 || bits > 4096 {
			return nil, fmt.Errorf("playerCertificateKey RSA key size %d out of range [2048, 4096]", bits)
		}
		if key.E < 3 || key.E > (1<<24) || key.E%2 == 0 {
			return nil, fmt.Errorf("playerCertificateKey RSA public exponent %d invalid", key.E)
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// fetchMojangPlayerCertificateKeys 从指定 URL 拉取 Mojang 玩家证书公钥。
func fetchMojangPlayerCertificateKeys(client *http.Client, rawURL string) ([]*rsa.PublicKey, error) {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (parsedURL.Scheme != "https" && parsedURL.Scheme != "http") || parsedURL.Host == "" {
		return nil, fmt.Errorf("Mojang publickeys URL 无效")
	}
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	} else if client.Timeout <= 0 {
		copied := *client
		copied.Timeout = 10 * time.Second
		client = &copied
	}
	response, err := client.Get(parsedURL.String())
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Mojang publickeys HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	return parseMojangPlayerCertificateKeys(body)
}

// refreshChatServicesKeys 拉取一次 Mojang 玩家证书公钥并更新缓存。
func (s *Server) refreshChatServicesKeys() {
	_ = s.refreshChatServicesKeysOnce()
}

// refreshChatServicesKeysOnce 拉取一次 Mojang 玩家证书公钥，成功加载至少一个公钥时返回 true。
func (s *Server) refreshChatServicesKeysOnce() bool {
	s.chatServicesKeyMu.RLock()
	client := s.chatPublicKeysClient
	url := s.chatPublicKeysURL
	s.chatServicesKeyMu.RUnlock()
	if url == "" {
		url = defaultMojangPublicKeysURL
	}
	keys, err := fetchMojangPlayerCertificateKeys(client, url)
	if err != nil {
		slog.Warn("拉取 Mojang 玩家证书公钥失败，将在后台退避重试", "error", err)
		return false
	}
	if len(keys) == 0 {
		slog.Warn("Mojang publickeys 未返回玩家证书公钥，将在后台退避重试")
		return false
	}
	s.chatServicesKeyMu.Lock()
	s.chatServicesKeys = keys
	s.chatServicesKeyMu.Unlock()
	slog.Info("loaded Mojang player certificate keys", "count", len(keys))
	return true
}

// chatServicesKeysLoop 在在线模式运行期间持续维护 Mojang 玩家证书公钥：
// 首次拉取失败时按指数退避重试（5s -> 5m），拉取成功后每 6 小时轮换刷新。
func (s *Server) chatServicesKeysLoop(ctx context.Context) {
	if !s.config.OnlineMode || strings.TrimRight(s.config.SessionServerURL, "/") != defaultMojangSessionServerURL {
		return
	}
	const (
		initialRetryDelay = 5 * time.Second
		maxRetryDelay     = 5 * time.Minute
		refreshInterval   = 6 * time.Hour
	)
	retryDelay := initialRetryDelay
	for {
		s.chatServicesKeyMu.RLock()
		hasKeys := len(s.chatServicesKeys) > 0
		s.chatServicesKeyMu.RUnlock()

		wait := refreshInterval
		if !hasKeys {
			if s.refreshChatServicesKeysOnce() {
				retryDelay = initialRetryDelay
				wait = refreshInterval
			} else {
				wait = retryDelay
				retryDelay *= 2
				if retryDelay > maxRetryDelay {
					retryDelay = maxRetryDelay
				}
			}
		}

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			if hasKeys {
				_ = s.refreshChatServicesKeysOnce()
			}
		}
	}
}

// verifyChatKeySignature 使用服务器配置的任意一个 Mojang 服务公钥验证
// 会话公钥签名。在强制安全档案（OnlineMode && EnforceSecureProfile）下，
// 若服务公钥尚未加载则 Fail-Closed 拒绝；离线或非强制模式下允许跳过。
func (s *Server) verifyChatKeySignature(profileUUID [16]byte, expireMillis int64, encodedKey, signature []byte) error {
	if s == nil {
		return nil
	}
	s.chatServicesKeyMu.RLock()
	keys := s.chatServicesKeys
	customURL := s.chatPublicKeysURL
	s.chatServicesKeyMu.RUnlock()
	if len(keys) == 0 {
		sessionURL := strings.TrimRight(s.config.SessionServerURL, "/")
		if s.secureProfileEnforced() && (sessionURL == "" || sessionURL == defaultMojangSessionServerURL || customURL != "") {
			return fmt.Errorf("Mojang 玩家证书公钥尚未就绪，拒绝未验证的会话公钥签名")
		}
		return nil
	}
	if len(signature) == 0 {
		return fmt.Errorf("会话公钥签名缺失")
	}
	digest := mojangPlayerKeySignatureDigest(profileUUID, expireMillis, encodedKey)
	var lastErr error
	for _, key := range keys {
		if key == nil {
			lastErr = fmt.Errorf("Mojang 服务公钥为空")
			continue
		}
		if err := rsa.VerifyPKCS1v15(key, crypto.SHA1, digest[:], signature); err == nil {
			return nil
		} else {
			lastErr = fmt.Errorf("会话公钥签名无效：%w", err)
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("会话公钥签名无效")
	}
	return lastErr
}

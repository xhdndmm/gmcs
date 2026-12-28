//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
	payload := make([]byte, 0, 16+8+len(encodedKey))
	payload = append(payload, profileUUID[:]...)
	payload = binary.BigEndian.AppendUint64(payload, uint64(expireMillis))
	payload = append(payload, encodedKey...)
	return payload
}

// verifyMojangPlayerKeySignature 用单个服务公钥验证会话公钥签名。
func verifyMojangPlayerKeySignature(serviceKey *rsa.PublicKey, profileUUID [16]byte, expireMillis int64, encodedKey, signature []byte) error {
	if serviceKey == nil {
		return fmt.Errorf("Mojang 服务公钥为空")
	}
	if len(signature) == 0 {
		return fmt.Errorf("会话公钥签名缺失")
	}
	payload := mojangPlayerKeySignaturePayload(profileUUID, expireMillis, encodedKey)
	digest := sha1.Sum(payload)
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
		if !ok {
			return nil, fmt.Errorf("playerCertificateKey 不是 RSA 公钥")
		}
		keys = append(keys, key)
	}
	return keys, nil
}

// fetchMojangPlayerCertificateKeys 从指定 URL 拉取 Mojang 玩家证书公钥。
func fetchMojangPlayerCertificateKeys(client *http.Client, url string) ([]*rsa.PublicKey, error) {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	response, err := client.Get(url)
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

// refreshChatServicesKeys 在在线模式启动时后台拉取 Mojang 玩家证书公钥；
// 失败只记录日志，不阻止服务器启动（下一次启动重试）。
func (s *Server) refreshChatServicesKeys() {
	s.chatServicesKeyMu.RLock()
	client := s.chatPublicKeysClient
	url := s.chatPublicKeysURL
	s.chatServicesKeyMu.RUnlock()
	if url == "" {
		url = defaultMojangPublicKeysURL
	}
	keys, err := fetchMojangPlayerCertificateKeys(client, url)
	if err != nil {
		slog.Warn("拉取 Mojang 玩家证书公钥失败，会话公钥 KeySignature 暂不校验", "error", err)
		return
	}
	if len(keys) == 0 {
		slog.Warn("Mojang publickeys 未返回玩家证书公钥")
		return
	}
	s.chatServicesKeyMu.Lock()
	s.chatServicesKeys = keys
	s.chatServicesKeyMu.Unlock()
	slog.Info("loaded Mojang player certificate keys", "count", len(keys))
}

// verifyChatKeySignature 使用服务器配置的任意一个 Mojang 服务公钥验证
// 会话公钥签名。服务器没有配置服务公钥时返回 nil（保持旧行为，由调用方
// 在日志/文档中标注未验证）。
func (s *Server) verifyChatKeySignature(profileUUID [16]byte, expireMillis int64, encodedKey, signature []byte) error {
	if s == nil {
		return nil
	}
	s.chatServicesKeyMu.RLock()
	keys := s.chatServicesKeys
	s.chatServicesKeyMu.RUnlock()
	if len(keys) == 0 {
		return nil
	}
	var lastErr error
	for _, key := range keys {
		if err := verifyMojangPlayerKeySignature(key, profileUUID, expireMillis, encodedKey, signature); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("会话公钥签名无效")
	}
	return lastErr
}

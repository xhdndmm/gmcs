//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"encoding/binary"
	"fmt"
)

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

// verifyChatKeySignature 使用服务器配置的任意一个 Mojang 服务公钥验证
// 会话公钥签名。服务器没有配置服务公钥时返回 nil（保持旧行为，由调用方
// 在日志/文档中标注未验证）。
func (s *Server) verifyChatKeySignature(profileUUID [16]byte, expireMillis int64, encodedKey, signature []byte) error {
	if s == nil || len(s.chatServicesKeys) == 0 {
		return nil
	}
	var lastErr error
	for _, key := range s.chatServicesKeys {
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

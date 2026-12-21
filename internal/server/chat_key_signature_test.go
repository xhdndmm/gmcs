//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"testing"
)

// signMojangPlayerKey 用测试服务私钥按原版 SHA1withRSA 规则签名会话公钥。
func signMojangPlayerKey(t *testing.T, serviceKey *rsa.PrivateKey, profileUUID [16]byte, expireMillis int64, encodedKey []byte) []byte {
	t.Helper()
	payload := mojangPlayerKeySignaturePayload(profileUUID, expireMillis, encodedKey)
	digest := sha1.Sum(payload)
	signature, err := rsa.SignPKCS1v15(rand.Reader, serviceKey, crypto.SHA1, digest[:])
	if err != nil {
		t.Fatalf("sign player key: %v", err)
	}
	return signature
}

// TestMojangPlayerKeySignatureVerification 验证会话公钥 KeySignature 的
// 负载顺序（UUID + expiresAt + DER 公钥）与错误分支。
func TestMojangPlayerKeySignatureVerification(t *testing.T) {
	serviceKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	playerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encodedKey, err := x509.MarshalPKIXPublicKey(&playerKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseChatPublicKey(encodedKey); err != nil {
		t.Fatalf("parseChatPublicKey: %v", err)
	}
	profileUUID := [16]byte{0x10, 0x20, 0x30, 0x40}
	expire := int64(1_800_000_000_000)
	signature := signMojangPlayerKey(t, serviceKey, profileUUID, expire, encodedKey)

	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, profileUUID, expire, encodedKey, signature); err != nil {
		t.Fatalf("valid signature rejected: %v", err)
	}
	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, [16]byte{0x11}, expire, encodedKey, signature); err == nil {
		t.Fatal("changed profile UUID should fail verification")
	}
	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, profileUUID, expire+1, encodedKey, signature); err == nil {
		t.Fatal("changed expiry should fail verification")
	}
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherEncoded, err := x509.MarshalPKIXPublicKey(&otherKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, profileUUID, expire, otherEncoded, signature); err == nil {
		t.Fatal("changed public key should fail verification")
	}
	tampered := append([]byte(nil), signature...)
	tampered[0] ^= 0x01
	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, profileUUID, expire, encodedKey, tampered); err == nil {
		t.Fatal("tampered signature should fail verification")
	}
	if err := verifyMojangPlayerKeySignature(&serviceKey.PublicKey, profileUUID, expire, encodedKey, nil); err == nil {
		t.Fatal("empty signature should fail verification")
	}
}

// TestServerVerifyChatKeySignature 验证服务器可以配置多个服务公钥轮换，
// 且未配置公钥时保持旧行为（返回 nil）。
func TestServerVerifyChatKeySignature(t *testing.T) {
	oldKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	newKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	playerKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	encodedKey, err := x509.MarshalPKIXPublicKey(&playerKey.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	profileUUID := [16]byte{0x55}
	expire := int64(1_900_000_000_000)
	signature := signMojangPlayerKey(t, newKey, profileUUID, expire, encodedKey)

	empty := &Server{}
	if err := empty.verifyChatKeySignature(profileUUID, expire, encodedKey, []byte{1, 2, 3}); err != nil {
		t.Fatalf("no configured keys should skip verification: %v", err)
	}
	instance := &Server{chatServicesKeys: []*rsa.PublicKey{&oldKey.PublicKey, &newKey.PublicKey}}
	if err := instance.verifyChatKeySignature(profileUUID, expire, encodedKey, signature); err != nil {
		t.Fatalf("second rotated key should verify: %v", err)
	}
	if err := instance.verifyChatKeySignature(profileUUID, expire, encodedKey, []byte{1, 2, 3}); err == nil {
		t.Fatal("invalid signature should fail when keys are configured")
	}
}

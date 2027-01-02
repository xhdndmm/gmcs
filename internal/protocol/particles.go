//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
)

// Level Particles（1.21.11 clientbound 0x2E）编码。
//
// 字段（官方 ClientboundLevelParticlesPacket.write）：
//
//	overrideLimiter boolean（/particle force）
//	alwaysShow      boolean（/particle 命令固定 false）
//	x,y,z           double
//	distX,distY,distZ float
//	maxSpeed        float
//	count           int（定长 4 字节；不是 VarInt）
//	particle        ParticleOptions（VarInt 注册表 ID；无参数粒子到此结束）
//
// 带参数的粒子（block/dust/item 等）由命令层拒绝，避免发送与粒子类型
// 不匹配的尾部数据。
const PlayPacketIDLevelParticles = 0x2E

// EncodeLevelParticles 编码无参数粒子包。
func EncodeLevelParticles(x, y, z float64, distX, distY, distZ, maxSpeed float32, count int32, particleID int32, force bool) []byte {
	if count < 0 {
		count = 0
	}
	x, y, z = sanitizeFiniteFloat64(x), sanitizeFiniteFloat64(y), sanitizeFiniteFloat64(z)
	distX, distY, distZ = sanitizeFiniteFloat32(distX), sanitizeFiniteFloat32(distY), sanitizeFiniteFloat32(distZ)
	maxSpeed = sanitizeFiniteFloat32(maxSpeed)
	size := 47 + varIntLen(particleID)
	packet := make([]byte, size)
	_ = packet[46]
	packet[0] = PlayPacketIDLevelParticles
	if force {
		packet[1] = 1
	}
	packet[2] = 0
	binary.BigEndian.PutUint64(packet[3:11], math.Float64bits(x))
	binary.BigEndian.PutUint64(packet[11:19], math.Float64bits(y))
	binary.BigEndian.PutUint64(packet[19:27], math.Float64bits(z))
	binary.BigEndian.PutUint32(packet[27:31], math.Float32bits(distX))
	binary.BigEndian.PutUint32(packet[31:35], math.Float32bits(distY))
	binary.BigEndian.PutUint32(packet[35:39], math.Float32bits(distZ))
	binary.BigEndian.PutUint32(packet[39:43], math.Float32bits(maxSpeed))
	binary.BigEndian.PutUint32(packet[43:47], uint32(count))
	r1501PutVarInt(packet, 47, particleID)
	return packet
}

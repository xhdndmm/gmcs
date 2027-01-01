//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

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
	size := 47 + varIntLen(particleID)
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDLevelParticles)
	packet = AppendBool(packet, force)
	packet = AppendBool(packet, false)
	packet = AppendFloat64(packet, x)
	packet = AppendFloat64(packet, y)
	packet = AppendFloat64(packet, z)
	packet = AppendFloat32(packet, distX)
	packet = AppendFloat32(packet, distY)
	packet = AppendFloat32(packet, distZ)
	packet = AppendFloat32(packet, maxSpeed)
	packet = AppendInt32(packet, count)
	return AppendVarInt(packet, particleID)
}

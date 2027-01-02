//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
)

// 1.21.11 战斗与爆炸相关的 clientbound 包编码。

// Play 阶段战斗相关的包 ID。
const (
	// PlayPacketIDExplosion 是 Explode（爆炸效果；官方名 minecraft:explode）。
	PlayPacketIDExplosion = 0x24
	// PlayPacketIDEntityVelocity 是 Set Entity Motion（设置实体速度）。
	PlayPacketIDEntityVelocity = 0x63
	// PlayPacketIDPlayerCombatKill 是 Player Combat Kill（官方名
	// minecraft:player_combat_kill）：客户端收到后显示死亡界面。
	PlayPacketIDPlayerCombatKill = 0x42
)

// EncodePlayerCombatKill 编码 Player Combat Kill 包：
//
//	playerID: VarInt（要显示死亡界面的玩家实体 ID）
//	message:  Text Component（死亡消息，以网络 NBT String Tag 编码）
//
// 客户端只在收到本包后才显示“你死了”界面（原版
// ServerPlayer.die → ClientboundPlayerCombatKillPacket），
// 仅广播 System Chat 死亡消息不会触发该界面。
func EncodePlayerCombatKill(playerID int32, message string) []byte {
	msgLen := len(message)
	if msgLen > 0xFFFF {
		msgLen = 0xFFFF
	}
	size := 1 + varIntLen(playerID) + 3 + msgLen
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDPlayerCombatKill)
	packet = AppendVarInt(packet, playerID)
	return AppendNBTString(packet, message)
}

// 爆炸粒子类型 ID（客户端内置 Particle 注册表的固定编号）。
// 参考官方数据生成器：22 = explosion_emitter、23 = explosion。
const (
	ParticleExplosionEmitter = 22
	ParticleExplosion        = 23
)

// 爆炸音效（注册表引用使用 ID+1 的 Holder 语义）。
const soundEntityGenericExplode = 668

// EncodeExplosion 编码 Explode 包：
//
//	center:   f64 × 3
//	radius:   f32
//	blockCount: i32（破坏的方块数，仅用于统计）
//	playerKnockback: option<f64 × 3>（此处固定为 false：击退用 Set Entity Motion
//	                逐玩家发送，便于按距离计算）
//	particle:  VarInt（粒子类型 ID）
//	sound:     VarInt（音效 Holder，ID+1）
//	blockParticles: VarInt 数量（此处为 0：不发送方块碎片数据）
//
// 字段布局来自 1.21.11 官方协议（packet_explosion）。
func EncodeExplosion(x, y, z float64, radius float32, blockCount int32, particleID int32) []byte {
	if blockCount < 0 {
		blockCount = 0
	}
	size := 37 + varIntLen(particleID)
	packet := make([]byte, size)
	packet[0] = PlayPacketIDExplosion
	binary.BigEndian.PutUint64(packet[1:9], math.Float64bits(sanitizeFiniteFloat64(x)))
	binary.BigEndian.PutUint64(packet[9:17], math.Float64bits(sanitizeFiniteFloat64(y)))
	binary.BigEndian.PutUint64(packet[17:25], math.Float64bits(sanitizeFiniteFloat64(z)))
	binary.BigEndian.PutUint32(packet[25:29], math.Float32bits(sanitizeFiniteFloat32(radius)))
	binary.BigEndian.PutUint32(packet[29:33], uint32(blockCount))
	packet[33] = 0x00 // playerKnockback: 无
	tail := AppendVarInt(packet[34:34], particleID)
	tail = AppendVarInt(tail, soundEntityGenericExplode+1)
	tail = append(tail, 0x00) // blockParticles: 空数组
	return packet[:34+len(tail)]
}

// EncodeEntityVelocity 编码 Set Entity Motion 包（entityId + LpVec3 速度）。
func EncodeEntityVelocity(entityID int32, vx, vy, vz float64) []byte {
	if vx == 0 && vy == 0 && vz == 0 {
		size := 1 + varIntLen(entityID) + 1
		packet := make([]byte, 0, size)
		packet = append(packet, PlayPacketIDEntityVelocity)
		packet = AppendVarInt(packet, entityID)
		return append(packet, 0x00)
	}
	size := 1 + varIntLen(entityID) + 6
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDEntityVelocity)
	packet = AppendVarInt(packet, entityID)
	return appendLpVec3(packet, vx, vy, vz)
}

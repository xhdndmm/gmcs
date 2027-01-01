//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// PlayPacketIDStopSound 是 Stop Sound（官方名 minecraft:stop_sound）。
const PlayPacketIDStopSound = 0x75

// StopSound 编码 Stop Sound：flags bit0=带 source，bit1=带 sound。
// source 为 SoundSource 序号（0=master…10=ui），sound 为空表示全部声音。
func EncodeStopSound(source *int32, sound string) []byte {
	flags := byte(0)
	size := 2
	if source != nil {
		flags |= 1
		size += varIntLen(*source)
	}
	if sound != "" {
		flags |= 2
		size += varIntLen(int32(len(sound))) + len(sound)
	}
	packet := make([]byte, 0, size)
	packet = append(packet, PlayPacketIDStopSound, flags)
	if source != nil {
		packet = AppendVarInt(packet, *source)
	}
	if sound != "" {
		packet = appendString(packet, sound)
	}
	return packet
}

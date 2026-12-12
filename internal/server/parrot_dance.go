//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
)

// 鹦鹉跳舞：3 格内有正在播放的唱片机时鹦鹉进入跳舞状态（原版
// Parrot.DATA_DANCING / setRecordPlayingNearby），音乐停止或鹦鹉离开范围后
// 停止跳舞。元数据与原版 Allay 的 DATA_DANCING 一样只在状态变化时广播一次
// （见 parrotDancingUpdate），新生成与迟到跟踪的鹦鹉由 mobMetadataPackets
// 补发当前值。
//
// 已知近似：
//   - 跳舞判定只看唱片机的 has_record 方块状态，不建模歌曲自然结束（与
//     allayDancing 共用 jukeboxPlayingNear）；
//   - DATA_DANCING 的元数据索引按 1.21.11 Parrot 的父类字段计数推导为 18
//     （见 protocol.EntityMetadataParrotDancingIndex），未与真实客户端对拍；
//   - 原版鹦鹉跳舞时还有扇翅/摆动动画（客户端按该元数据自行播放），
//     服务端不需要额外的音效或粒子。

// parrotDancingMetadata 返回鹦鹉 DATA_DANCING 的 Set Entity Data 包。
func parrotDancingMetadata(id int32, dancing bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, protocol.EntityMetadataParrotDancingIndex, dancing)
}

// parrotDancing 报告鹦鹉是否正在跳舞：周围 mobDanceMusicRadius 格内有正在播放的
// 唱片机（has_record=true）。
func (s *Server) parrotDancing(m *mob) bool {
	return s.jukeboxPlayingNear(m.Dim, m.X, m.Y, m.Z, mobDanceMusicRadius)
}

// parrotDancingUpdate 比较鹦鹉当前跳舞状态与最近一次同步给客户端的状态；
// 变化时更新 m.ParrotDancing 并返回待广播的元数据包，否则返回 nil。
// 调用方必须持有 entityMu。
func (s *Server) parrotDancingUpdate(m *mob) []byte {
	if m == nil || m.Kind != mobParrot {
		return nil
	}
	dancing := s.parrotDancing(m)
	if dancing == m.ParrotDancing {
		return nil
	}
	m.ParrotDancing = dancing
	return parrotDancingMetadata(m.ID, dancing)
}

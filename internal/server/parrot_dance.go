//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// 鹦鹉跳舞：原版 1.21.11 的 Parrot 没有 DATA_DANCING 元数据字段。Parrot 的
// 元数据索引 18 是 TamableAnimal.DATA_OWNERUUID_ID（OPTIONAL_LIVING_ENTITY_REFERENCE），
// 19 才是 Parrot.DATA_VARIANT_ID；把布尔值写进索引 18 会让真实客户端按
// Optional<EntityReference> 解码失败并断线。跳舞动画完全由客户端按附近
// 正在播放的唱片机（has_record=true）本地驱动，服务端不需要同步状态。
//
// 已知近似：检测只看唱片机的 has_record 方块状态，不建模歌曲自然结束
// （与 allayDancing 共用 jukeboxPlayingNear）。

// parrotDancing 报告鹦鹉是否正在跳舞：周围 mobDanceMusicRadius 格内有正在播放的
// 唱片机（has_record=true）。服务端只用它判断跳舞条件，不下发任何元数据。
func (s *Server) parrotDancing(m *mob) bool {
	if s == nil || m == nil || m.Dead ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	return s.jukeboxPlayingNear(m.Dim, m.X, m.Y, m.Z, mobDanceMusicRadius)
}

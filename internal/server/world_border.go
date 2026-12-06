//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/protocol"

// worldBorderSnapshot 返回当前世界边界的中心与半边长。
func (s *Server) worldBorderSnapshot() (centerX, centerZ, half float64) {
	s.borderMu.RLock()
	defer s.borderMu.RUnlock()
	return s.borderCenterX, s.borderCenterZ, s.borderHalfSize
}

// setWorldBorder 更新世界边界并把客户端同步包返回给调用方广播。
func (s *Server) setWorldBorder(centerX, centerZ, size float64) []byte {
	half := size / 2
	s.borderMu.Lock()
	s.borderCenterX, s.borderCenterZ, s.borderHalfSize = centerX, centerZ, half
	s.borderMu.Unlock()
	if size <= 0 {
		return protocol.EncodeInitializeWorldBorder(centerX, centerZ, 0, 0, 0, 29999984, 5, 15)
	}
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, size, size, 0, 29999984, 5, 15)
}

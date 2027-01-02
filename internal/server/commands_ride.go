//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// handleRideCommand 实现 /ride <target> mount <vehicle> | dismount。
// 当前目标限定为玩家；mount 不要求鞍/距离，允许直接骑乘可骑乘生物或载具，
// 但目标或载具已有乘客时拒绝。
func (s *Server) handleRideCommand(player *session, source commandSource, argument string) {
	if s == nil || player == nil {
		return
	}
	var fieldBuf [4]string
	fields := r1910Fields(argument, fieldBuf[:])
	if len(fields) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/ride <目标> mount <载具> | /ride <目标> dismount"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, fields[0])
	if err != nil || len(targets) == 0 {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：需要玩家目标"))
		return
	}
	if r1910EqualFoldASCII(fields[1], "dismount") {
		if len(fields) != 2 {
			player.tryWrite(protocol.EncodeSystemChat("用法：/ride <目标> dismount"))
			return
		}
		count := 0
		for _, target := range targets {
			if target == nil || target.mountedVehicle.Load() == 0 {
				continue
			}
			s.dismountVehicle(target)
			count++
		}
		var buf [64]byte
		b := append(buf[:0], "已让 "...)
		b = strconv.AppendInt(b, int64(count), 10)
		b = append(b, " 名玩家下坐骑。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
		return
	}
	if !r1910EqualFoldASCII(fields[1], "mount") || len(fields) != 3 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/ride <目标> mount <载具>"))
		return
	}
	vehicles, err := s.resolveCommandEntitiesFrom(player, source, fields[2])
	if err != nil || len(vehicles) != 1 {
		player.tryWrite(protocol.EncodeSystemChat("载具必须是单个生物或载具实体"))
		return
	}
	vehicle := vehicles[0]
	count := 0
	var players []*session
	var passengerBuf [1]int32
	for _, target := range targets {
		if target == nil || !target.isJoined() || target.isDead() || target.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		if target.entityID == vehicle.id {
			player.tryWrite(protocol.EncodeSystemChat("实体不能骑乘自身"))
			continue
		}
		if target.mountedVehicle.Load() != 0 {
			player.tryWrite(protocol.EncodeSystemChat(target.name + " 已经在骑乘"))
			continue
		}
		if target.dimensionID() != vehicle.dim {
			player.tryWrite(protocol.EncodeSystemChat("目标与载具不在同一维度"))
			continue
		}
		switch vehicle.kind {
		case commandEntityMob:
			s.entityMu.Lock()
			m := s.mobs[vehicle.id]
			if m == nil || m != vehicle.mob || m.Dead || m.Passenger != nil || !isRideableMob(m.Kind) || m.ID == target.entityID || m.Dim != target.dimensionID() {
				s.entityMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("载具不可骑乘或已有乘客"))
				continue
			}
			if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) || !isFiniteFloat32(m.Yaw) {
				s.entityMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("载具坐标无效"))
				continue
			}
			m.Passenger = target
			target.mountedVehicle.Store(m.ID)
			target.vehicleInput.Store(0)
			target.resetMovementState()
			id, dim, x, y, z, yaw := m.ID, m.Dim, m.X, m.Y, m.Z, m.Yaw
			s.entityMu.Unlock()
			target.setPlayerPosition(x, y+mountedMobSeatHeightFor(m.Kind), z, yaw, target.pitchOrZero())
			passengerBuf[0] = target.entityID
			packet := protocol.EncodeSetPassengers(id, passengerBuf[:])
			target.tryWrite(packet)
			if players == nil {
				players = s.playerSnapshot()
			}
			s.broadcastToNearby(dim, packet, x, z, players)
			count++
		case commandEntityVehicle:
			s.entityMu.Lock()
			v := s.vehicles[vehicle.id]
			if v == nil || v != vehicle.vehicle || v.Passenger != nil || v.ID == target.entityID || v.Dim != target.dimensionID() {
				s.entityMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("载具不可骑乘或已有乘客"))
				continue
			}
			if !isFiniteFloat64(v.X) || !isFiniteFloat64(v.Y) || !isFiniteFloat64(v.Z) || !isFiniteFloat32(v.Yaw) {
				s.entityMu.Unlock()
				player.tryWrite(protocol.EncodeSystemChat("载具坐标无效"))
				continue
			}
			v.Passenger = target
			target.mountedVehicle.Store(v.ID)
			target.vehicleInput.Store(0)
			target.resetMovementState()
			id, dim, x, y, z, yaw := v.ID, v.Dim, v.X, v.Y, v.Z, v.Yaw
			s.entityMu.Unlock()
			target.setPlayerPosition(x, y+vehicleSeatHeight, z, yaw, target.pitchOrZero())
			passengerBuf[0] = target.entityID
			packet := protocol.EncodeSetPassengers(id, passengerBuf[:])
			target.tryWrite(packet)
			if players == nil {
				players = s.playerSnapshot()
			}
			s.broadcastToNearby(dim, packet, x, z, players)
			count++
		default:
			player.tryWrite(protocol.EncodeSystemChat("目标实体不是可骑乘生物或载具"))
		}
	}
	if len(targets) > 1 && count > 0 {
		var buf [64]byte
		b := append(buf[:0], "已让 "...)
		b = strconv.AppendInt(b, int64(count), 10)
		b = append(b, " 名玩家骑乘。"...)
		player.tryWrite(protocol.EncodeSystemChat(string(b)))
	}
}

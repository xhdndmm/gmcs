//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestWaypointTransmitRangeAttributeAndPacket 验证：
//  1. waypoint_transmit_range / waypoint_receive_range 属性默认 60000000、协议 ID 为 33/34；
//  2. 目标在收发范围内时生成 0x88 TrackedWaypoint 包（近距 Vec3i / 中距 Chunk / 远距 Azimuth）；
//  3. 超出 waypoint_transmit_range 或设为 0 时不再向观察者发送定位条包；
//  4. 图标颜色与样式配置随 0x88 包编码下发。
func TestWaypointTransmitRangeAttributeAndPacket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()

	observer := &session{server: srv, writer: io.Discard, name: "Observer", entityID: 601, uuid: [16]byte{61}}
	target := &session{server: srv, writer: io.Discard, name: "Target", entityID: 602, uuid: [16]byte{62}}
	observer.joined.Store(true)
	target.joined.Store(true)
	observer.setDimension(world.DimensionOverworld)
	target.setDimension(world.DimensionOverworld)
	observer.setPlayerPosition(0, 64, 0, 0, 0)
	target.setPlayerPosition(100, 70, 0, 0, 0)

	// 1) 属性默认值与协议 ID 映射
	if got := target.attributeValue(attrWaypointTransmitRange); got != 60000000 {
		t.Fatalf("default waypoint_transmit_range = %v, want 60000000", got)
	}
	if pid, ok := attributeProtocolID(attrWaypointTransmitRange); !ok || pid != protocol.AttributeRegistryWaypointTransmitRange {
		t.Fatalf("attributeProtocolID(waypoint_transmit_range) = (%d, %v), want (33, true)", pid, ok)
	}
	if id, ok := attributeIDFromName("waypoint_transmit_range"); !ok || id != attrWaypointTransmitRange {
		t.Fatalf("attributeIDFromName(waypoint_transmit_range) = (%d, %v)", id, ok)
	}

	// 2) 配置路径点颜色与样式，近距离 100 格发 Vec3i
	srv.waypointMu.Lock()
	if srv.waypointIcons == nil {
		srv.waypointIcons = make(map[[16]byte]waypointIconConfig)
	}
	srv.waypointIcons[target.uuid] = waypointIconConfig{HasColor: true, Color: 0x00AAFF, Style: "minecraft:bowtie"}
	srv.waypointMu.Unlock()

	pkt := srv.waypointPacketForObserver(observer, target, protocol.WaypointOpTrack)
	if pkt == nil {
		t.Fatal("expected waypoint packet within transmit range")
	}
	op, wp, err := protocol.DecodeTrackedWaypoint(pkt)
	if err != nil {
		t.Fatalf("DecodeTrackedWaypoint: %v", err)
	}
	if op != protocol.WaypointOpTrack || wp.Type != protocol.WaypointTypeVec3i || wp.X != 100 || wp.Y != 70 {
		t.Fatalf("unexpected near waypoint: op=%d wp=%+v", op, wp)
	}
	if !wp.Icon.HasColor || wp.Icon.Color != 0x00AAFF || wp.Icon.Style != "minecraft:bowtie" {
		t.Fatalf("unexpected waypoint icon: %+v", wp.Icon)
	}

	// 3) 中距离 500 格发 Chunk，远距离 2000 格发 Azimuth
	target.setPlayerPosition(500, 70, 0, 0, 0)
	if _, wpMid, err := protocol.DecodeTrackedWaypoint(srv.waypointPacketForObserver(observer, target, protocol.WaypointOpUpdate)); err != nil || wpMid.Type != protocol.WaypointTypeChunk || wpMid.ChunkX != 500>>4 {
		t.Fatalf("mid-range waypoint want Chunk, got err=%v wp=%+v", err, wpMid)
	}
	target.setPlayerPosition(2000, 70, 0, 0, 0)
	if _, wpFar, err := protocol.DecodeTrackedWaypoint(srv.waypointPacketForObserver(observer, target, protocol.WaypointOpUpdate)); err != nil || wpFar.Type != protocol.WaypointTypeAzimuth {
		t.Fatalf("far-range waypoint want Azimuth, got err=%v wp=%+v", err, wpFar)
	}

	// 4) 缩小 waypoint_transmit_range 到 50 格后超出范围不发送；设为 0 彻底关闭发射
	target.setAttributeBase(attrWaypointTransmitRange, 50)
	target.setPlayerPosition(100, 70, 0, 0, 0)
	if pkt := srv.waypointPacketForObserver(observer, target, protocol.WaypointOpUpdate); pkt != nil {
		t.Fatalf("expected nil packet beyond waypoint_transmit_range=50, got %d bytes", len(pkt))
	}
	target.setPlayerPosition(30, 70, 0, 0, 0)
	if pkt := srv.waypointPacketForObserver(observer, target, protocol.WaypointOpUpdate); pkt == nil {
		t.Fatal("expected packet within waypoint_transmit_range=50")
	}
	target.setAttributeBase(attrWaypointTransmitRange, 0)
	if pkt := srv.waypointPacketForObserver(observer, target, protocol.WaypointOpTrack); pkt != nil {
		t.Fatalf("expected nil packet when waypoint_transmit_range=0, got %d bytes", len(pkt))
	}
}

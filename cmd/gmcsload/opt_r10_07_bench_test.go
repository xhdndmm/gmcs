package main

import (
	"io"
	"net"
	"testing"
	"time"

	"gmcs/internal/protocol"
)

type discardConn struct{}

func (discardConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (discardConn) Write(p []byte) (int, error)      { return len(p), nil }
func (discardConn) Close() error                     { return nil }
func (discardConn) LocalAddr() net.Addr              { return nil }
func (discardConn) RemoteAddr() net.Addr             { return nil }
func (discardConn) SetDeadline(time.Time) error      { return nil }
func (discardConn) SetReadDeadline(time.Time) error  { return nil }
func (discardConn) SetWriteDeadline(time.Time) error { return nil }

func BenchmarkOptR1007_EncodeUnsignedChat(b *testing.B) {
	now := time.Unix(1700000000, 0)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		pkt := encodeUnsignedChat("gmcsload benchmark message", now)
		if len(pkt) == 0 {
			b.Fatal("empty packet")
		}
	}
}

func BenchmarkOptR1007_ParseRemoveEntities(b *testing.B) {
	ids := []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	packet := protocol.EncodeEntityDestroy(ids)
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		b.Fatal(err)
	}
	var dst []int32
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dst = parseRemoveEntitiesInto(dst[:0], packet, offset)
		if len(dst) != len(ids) {
			b.Fatalf("len=%d", len(dst))
		}
	}
}

func BenchmarkOptR1007_SendPosition(b *testing.B) {
	conn := discardConn{}
	m := newMovementState(true, 64, 2*time.Second, 42)
	m.setPosition(10, 64, -5, false)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		m.yaw = float32(i % 180)
		m.x += 0.05
		if err := m.sendPosition(conn, 1024); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1007_Tick(b *testing.B) {
	conn := discardConn{}
	m := newMovementState(true, 64, 2*time.Second, 7)
	m.setPosition(0, 64, 0, false)
	res := &clientResult{
		name: "bench",
	}
	sim := &clientRuntime{
		entities: map[int32]trackedEntity{
			1: {x: 1, y: 64, z: 0},
		},
		txBuf:  make([]byte, 0, 128),
		result: res,
	}
	cfg := clientConfig{
		moveInterval:    50 * time.Millisecond,
		speed:           4.0,
		tickEnd:         true,
		rotateInterval:  time.Nanosecond,
		swingInterval:   time.Nanosecond,
		attackInterval:  time.Nanosecond,
		chatInterval:    time.Nanosecond,
		chatMessage:     "gmcsload",
		commandInterval: time.Nanosecond,
		commandText:     "/list",
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sim.lastTick = time.Time{}
		sim.lastRotate = time.Time{}
		sim.lastSwing = time.Time{}
		sim.lastAttack = time.Time{}
		sim.lastChat = time.Time{}
		sim.lastCommand = time.Time{}
		sim.haveInput = false
		if err := sim.tick(conn, 1024, cfg, m); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkOptR1007_MovementStep(b *testing.B) {
	m := newMovementState(true, 64, 2*time.Second, 123)
	m.setPosition(0, 64, 0, false)
	base := time.Unix(0, 0)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		now := base.Add(time.Duration(i) * 50 * time.Millisecond)
		dx, dz := m.step(now, 0.2)
		m.x += dx
		m.z += dz
	}
}

func BenchmarkOptR1007_PacketStats(b *testing.B) {
	ids := []int32{
		protocol.PlayPacketIDChunkData,
		protocol.PlayPacketIDChunkBatchStart,
		protocol.PlayPacketIDChunkBatchFinished,
		protocol.PlayPacketIDKeepAlive,
		protocol.PlayPacketIDEntityPositionSync,
		protocol.PlayPacketIDEntityHeadRotation,
		protocol.PlayPacketIDAddEntity,
		protocol.PlayPacketIDPlayerInfoUpdate,
	}
	var res clientResult
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		res.recordPacket(ids[i&7], 128)
	}
}

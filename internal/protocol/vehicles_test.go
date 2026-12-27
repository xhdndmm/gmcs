//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestMoveVehicleRoundTrip 验证 Serverbound Move Vehicle：
// 3×float64 + 2×float32 + onGround 布尔。
func TestMoveVehicleRoundTrip(t *testing.T) {
	payload := AppendVarInt(nil, PlayServerboundPacketIDMoveVehicle)
	payload = AppendFloat64(payload, 12.5)
	payload = AppendFloat64(payload, 64.25)
	payload = AppendFloat64(payload, -3.5)
	payload = AppendFloat32(payload, 90)
	payload = AppendFloat32(payload, 10)
	payload = AppendBool(payload, true)
	got, err := ParseMoveVehicle(payload)
	if err != nil {
		t.Fatal(err)
	}
	if got.X != 12.5 || got.Y != 64.25 || got.Z != -3.5 || got.Yaw != 90 || got.Pitch != 10 || !got.OnGround {
		t.Fatalf("MoveVehicle round trip = %+v", got)
	}
}

func TestSetPassengersEncoding(t *testing.T) {
	payload := EncodeSetPassengers(42, []int32{7, 8})
	if payload[0] != PlayPacketIDSetPassengers {
		t.Fatalf("packet id = %d, want %d", payload[0], PlayPacketIDSetPassengers)
	}
}

func TestPaddleBoatRoundTrip(t *testing.T) {
	// 1.21.11 ServerboundPaddleBoatPacket 只有 left/right 两个布尔。
	payload := AppendVarInt(nil, PlayServerboundPacketIDPaddleBoat)
	payload = AppendBool(payload, true)
	payload = AppendBool(payload, false)
	left, right, err := ParsePaddleBoat(payload)
	if err != nil || !left || right {
		t.Fatalf("PaddleBoat = left=%v right=%v err=%v", left, right, err)
	}
	if _, _, err := ParsePaddleBoat(append(payload, 0x00)); err == nil {
		t.Fatal("paddle boat 尾部多余字节应返回错误")
	}
	if _, _, err := ParsePaddleBoat(payload[:len(payload)-1]); err == nil {
		t.Fatal("截断的 paddle boat 应返回错误")
	}
}

// TestMoveVehicleClientboundLayout 验证 Clientbound Move Vehicle 只有
// Vec3 + yRot/xRot，没有 onGround（onGround 只存在于 serverbound 方向）。
func TestMoveVehicleClientboundLayout(t *testing.T) {
	packet := EncodeMoveVehicle(12.5, 64.25, -3.5, 90, 10)
	want := 1 + 3*8 + 2*4
	if len(packet) != want {
		t.Fatalf("MoveVehicle 长度 = %d, want %d", len(packet), want)
	}
	_, offset, err := DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float64{12.5, 64.25, -3.5} {
		value, next, err := DecodeFloat64(packet, offset)
		if err != nil || value != want {
			t.Fatalf("普通坐标 %d = %v (err=%v), want %v", i, value, err, want)
		}
		offset = next
	}
	for i, want := range []float32{90, 10} {
		value, next, err := DecodeFloat32(packet, offset)
		if err != nil || value != want {
			t.Fatalf("朝向 %d = %v (err=%v), want %v", i, value, err, want)
		}
		offset = next
	}
	if offset != len(packet) {
		t.Fatalf("MoveVehicle 尾部多余字节 %d", len(packet)-offset)
	}
}

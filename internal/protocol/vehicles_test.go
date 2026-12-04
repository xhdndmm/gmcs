package protocol

import "testing"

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
	payload := AppendVarInt(nil, PlayServerboundPacketIDPaddleBoat)
	payload = AppendVarInt(payload, 42)
	payload = AppendBool(payload, true)
	payload = AppendBool(payload, false)
	id, left, right, err := ParsePaddleBoat(payload)
	if err != nil || id != 42 || !left || right {
		t.Fatalf("PaddleBoat = id=%d left=%v right=%v err=%v", id, left, right, err)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"math"
	"testing"
)

func TestTrackedWaypointRoundTrip(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	cases := []struct {
		name string
		op   WaypointOperation
		wp   TrackedWaypoint
	}{
		{
			name: "track_vec3i_colored",
			op:   WaypointOpTrack,
			wp: TrackedWaypoint{
				UUID: uuid,
				Icon: WaypointIcon{Style: "minecraft:bowtie", HasColor: true, Color: 0xFF55AA},
				Type: WaypointTypeVec3i,
				X:    128, Y: 72, Z: -45,
			},
		},
		{
			name: "update_chunk",
			op:   WaypointOpUpdate,
			wp: TrackedWaypoint{
				UUID:   uuid,
				Icon:   WaypointIcon{Style: "minecraft:default"},
				Type:   WaypointTypeChunk,
				ChunkX: 25, ChunkZ: -12,
			},
		},
		{
			name: "update_azimuth",
			op:   WaypointOpUpdate,
			wp: TrackedWaypoint{
				UUID:    uuid,
				Icon:    WaypointIcon{Style: "minecraft:default"},
				Type:    WaypointTypeAzimuth,
				Azimuth: 1.25,
			},
		},
		{
			name: "untrack_empty",
			op:   WaypointOpUntrack,
			wp: TrackedWaypoint{
				UUID: uuid,
				Icon: WaypointIcon{Style: "minecraft:default"},
				Type: WaypointTypeEmpty,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := EncodeTrackedWaypoint(tc.op, tc.wp)
			gotOp, gotWP, err := DecodeTrackedWaypoint(raw)
			if err != nil {
				t.Fatalf("DecodeTrackedWaypoint: %v", err)
			}
			if gotOp != tc.op {
				t.Fatalf("op = %d, want %d", gotOp, tc.op)
			}
			if gotWP.UUID != tc.wp.UUID || gotWP.Icon != tc.wp.Icon || gotWP.Type != tc.wp.Type {
				t.Fatalf("header mismatch: got %+v, want %+v", gotWP, tc.wp)
			}
			if gotWP.X != tc.wp.X || gotWP.Y != tc.wp.Y || gotWP.Z != tc.wp.Z ||
				gotWP.ChunkX != tc.wp.ChunkX || gotWP.ChunkZ != tc.wp.ChunkZ ||
				math.Abs(float64(gotWP.Azimuth-tc.wp.Azimuth)) > 1e-6 {
				t.Fatalf("payload mismatch: got %+v, want %+v", gotWP, tc.wp)
			}
		})
	}
}

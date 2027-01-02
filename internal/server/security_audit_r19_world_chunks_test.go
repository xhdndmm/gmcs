package server

import (
	"math"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/world"
)

func TestR19ApplyPlacedBlockEntityDataNilGuards(t *testing.T) {
	var nilServer *Server
	nilServer.applyPlacedBlockEntityData(nil, nil, world.DimensionOverworld, [3]int{0, 64, 0}, item.Stack{})
	s := &Server{}
	s.applyPlacedBlockEntityData(nil, nil, world.DimensionOverworld, [3]int{0, 64, 0}, item.Stack{})
}

func TestR19ApplyBlockEntityNBTFieldsPrivilegeGatingAndCaps(t *testing.T) {
	oversizedName := strings.Repeat("a", maxBlockEntityStoredNameLen+1)
	oversizedCmd := strings.Repeat("c", maxBlockEntityStoredCommandLen+1)

	root := mcnbt.Compound{
		"LootTable":         "minecraft:chests/simple_dungeon",
		"Command":           "say hi",
		"SuccessCount":      int32(5),
		"TrackOutput":       byte(1),
		"powered":           byte(1),
		"auto":              byte(1),
		"CookingTimes":      []int32{-10, 5, -1, 12},
		"CookingTotalTimes": []int32{-20, 200, -5, 100},
		"profile": mcnbt.Compound{
			"name": oversizedName,
			"properties": []any{
				mcnbt.Compound{
					"name":      "textures",
					"value":     oversizedName,
					"signature": oversizedName,
				},
				mcnbt.Compound{
					"name":      "textures",
					"value":     "ok-val",
					"signature": "ok-sig",
				},
			},
		},
		"front_text": mcnbt.Compound{
			"messages": []any{oversizedName, "hello"},
		},
	}

	var nonPriv world.BlockEntity
	applyBlockEntityNBTFieldsWithPrivilege(&nonPriv, root, false)
	if nonPriv.LootTable != "" || nonPriv.Command != "" || nonPriv.SuccessCount != 0 || nonPriv.TrackOutput || nonPriv.CommandBlockPowered || nonPriv.CommandBlockAuto {
		t.Fatalf("expected privileged fields blocked for non-privileged caller, got: %+v", nonPriv)
	}
	if nonPriv.CampfireCookProgress != [4]int32{0, 5, 0, 12} {
		t.Fatalf("unexpected CampfireCookProgress: %v", nonPriv.CampfireCookProgress)
	}
	if nonPriv.CampfireCookTotal != [4]int32{0, 200, 0, 100} {
		t.Fatalf("unexpected CampfireCookTotal: %v", nonPriv.CampfireCookTotal)
	}
	if nonPriv.ProfileName != "" {
		t.Fatalf("expected oversized ProfileName dropped, got len=%d", len(nonPriv.ProfileName))
	}
	if len(nonPriv.ProfileProperties) != 1 || nonPriv.ProfileProperties[0].Value != "ok-val" {
		t.Fatalf("expected oversized profile property dropped and valid kept, got: %+v", nonPriv.ProfileProperties)
	}
	if nonPriv.FrontText[0] != "" || nonPriv.FrontText[1] != "hello" {
		t.Fatalf("unexpected FrontText: %q", nonPriv.FrontText)
	}

	var priv world.BlockEntity
	applyBlockEntityNBTFieldsWithPrivilege(&priv, mcnbt.Compound{
		"LootTable": oversizedName,
		"Command":   oversizedCmd,
	}, true)
	if priv.LootTable != "" || priv.Command != "" {
		t.Fatalf("expected oversized LootTable/Command dropped even for privileged caller, got loot=%d cmd=%d", len(priv.LootTable), len(priv.Command))
	}
}

func TestR19PortalNilWorldAndBoundaryGuards(t *testing.T) {
	s := &Server{}
	if s.tryUseFlintAndSteel(nil, nil, 0, 64, 0, world.ObsidianBlock) {
		t.Fatal("expected tryUseFlintAndSteel to return false on nil world")
	}
	if s.tryPlaceEnderEye(nil, nil, 0, 64, 0, world.ObsidianBlock) {
		t.Fatal("expected tryPlaceEnderEye to return false on nil world")
	}
	// Should not panic on nil player or NaN/Inf coordinates.
	s.travelThroughNetherPortal(nil, 0, 64, 0, 0, 0)
	s.travelThroughEndGateway(nil, 0, 64, 0, 0, 0)
	s.travelThroughEndPortal(nil, math.NaN(), 64, 0, 0, 0)
	s.travelThroughEndPortal(nil, math.Inf(1), 64, 0, 0, 0)
}

func TestR19ChunkNilAndNonFiniteCoordGuards(t *testing.T) {
	var nilSess *session
	if err := nilSess.syncChunks(0, 0); err != nil {
		t.Fatalf("expected nil error on nil session syncChunks, got %v", err)
	}
	sess := &session{}
	if err := sess.syncChunks(0, 0); err != nil {
		t.Fatalf("expected nil error on nil server syncChunks, got %v", err)
	}
	// updateChunks must return cleanly on NaN/Inf without mutating center or panicking.
	sess.updateChunks(math.NaN(), 0)
	sess.updateChunks(0, math.Inf(-1))
	if sess.chunkCenter() != (world.ChunkPos{}) {
		t.Fatalf("expected chunkCenter unchanged, got %+v", sess.chunkCenter())
	}
}

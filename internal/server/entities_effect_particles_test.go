//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"io"
	"sort"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func decodeEffectParticlesMetadata(t *testing.T, pkt []byte) (entityID int32, colors []int32, ambient bool) {
	t.Helper()
	r := bytes.NewReader(pkt)
	pid, err := protocol.ReadVarInt(r)
	if err != nil || pid != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("unexpected packet ID (%#x, %v)", pid, err)
	}
	entityID, err = protocol.ReadVarInt(r)
	if err != nil {
		t.Fatalf("read entityID: %v", err)
	}
	idx10, err := r.ReadByte()
	if err != nil || idx10 != protocol.EntityMetadataLivingEffectParticlesIndex {
		t.Fatalf("index10 = (%d, %v), want %d", idx10, err, protocol.EntityMetadataLivingEffectParticlesIndex)
	}
	ser10, err := protocol.ReadVarInt(r)
	if err != nil || ser10 != protocol.EntityMetadataParticlesType {
		t.Fatalf("serializer10 = (%d, %v), want %d", ser10, err, protocol.EntityMetadataParticlesType)
	}
	count, err := protocol.ReadVarInt(r)
	if err != nil {
		t.Fatalf("read particle count: %v", err)
	}
	colors = make([]int32, 0, count)
	for i := int32(0); i < count; i++ {
		partID, err := protocol.ReadVarInt(r)
		if err != nil || partID != protocol.ParticleEntityEffect {
			t.Fatalf("particle[%d] id = (%d, %v), want %d", i, partID, err, protocol.ParticleEntityEffect)
		}
		var raw [4]byte
		if _, err := io.ReadFull(r, raw[:]); err != nil {
			t.Fatalf("particle[%d] argb read: %v", i, err)
		}
		colors = append(colors, int32(binary.BigEndian.Uint32(raw[:])))
	}
	idx11, err := r.ReadByte()
	if err != nil || idx11 != protocol.EntityMetadataLivingEffectAmbienceIndex {
		t.Fatalf("index11 = (%d, %v), want %d", idx11, err, protocol.EntityMetadataLivingEffectAmbienceIndex)
	}
	ser11, err := protocol.ReadVarInt(r)
	if err != nil || ser11 != 8 {
		t.Fatalf("serializer11 = (%d, %v), want 8", ser11, err)
	}
	ambByte, err := r.ReadByte()
	if err != nil {
		t.Fatalf("read ambient byte: %v", err)
	}
	ambient = ambByte != 0
	endMarker, err := r.ReadByte()
	if err != nil || endMarker != 0xFF || r.Len() != 0 {
		t.Fatalf("endMarker = (%#x, rem=%d, err=%v)", endMarker, r.Len(), err)
	}
	return entityID, colors, ambient
}

// TestAllStatusEffectParticlesMetadata 逐项验证全部注册状态效果的粒子颜色映射、
// 普通/环境 alpha（0xFF vs 0x26）、不可见效果过滤、多效果混合与非玩家生物同步。
func TestAllStatusEffectParticlesMetadata(t *testing.T) {
	if len(registry.MobEffectIDs) == 0 {
		t.Fatal("MobEffectIDs is empty")
	}
	names := make([]string, 0, len(registry.MobEffectIDs))
	for name := range registry.MobEffectIDs {
		names = append(names, name)
	}
	sort.Strings(names)

	for _, name := range names {
		id := registry.MobEffectIDs[name]
		rgb, ok := registry.MobEffectColors[id]
		if !ok {
			t.Errorf("status effect %q (id=%d) missing color in MobEffectColors", name, id)
			continue
		}
		// 1. 普通可见效果：alpha = 0xFF, ambient = false
		s := &session{entityID: 100 + id}
		s.applyEffectWithVisibility(id, 200, 0, false, true)
		eid, colors, amb := decodeEffectParticlesMetadata(t, s.effectParticlesMetadataPacket())
		wantOpaque := int32((uint32(0xFF) << 24) | (uint32(rgb) & 0x00FFFFFF))
		if eid != 100+id || len(colors) != 1 || colors[0] != wantOpaque || amb {
			t.Errorf("effect %q normal: got (eid=%d colors=%x amb=%v), want color=%x amb=false", name, eid, colors, amb, wantOpaque)
		}

		// 2. 环境可见效果：alpha = 0x26, ambient = true
		sAmb := &session{entityID: 200 + id}
		sAmb.applyEffectWithVisibility(id, 200, 0, true, true)
		_, ambColors, isAmb := decodeEffectParticlesMetadata(t, sAmb.effectParticlesMetadataPacket())
		wantAmb := int32((uint32(0x26) << 24) | (uint32(rgb) & 0x00FFFFFF))
		if len(ambColors) != 1 || ambColors[0] != wantAmb || !isAmb {
			t.Errorf("effect %q ambient: got (colors=%x amb=%v), want color=%x amb=true", name, ambColors, isAmb, wantAmb)
		}

		// 3. showParticles=false：不产出粒子，ambient=false
		sHidden := &session{entityID: 300 + id}
		sHidden.applyEffectWithVisibility(id, 200, 0, true, false)
		_, hiddenColors, hiddenAmb := decodeEffectParticlesMetadata(t, sHidden.effectParticlesMetadataPacket())
		if len(hiddenColors) != 0 || hiddenAmb {
			t.Errorf("effect %q hidden: got (colors=%x amb=%v), want empty/false", name, hiddenColors, hiddenAmb)
		}
	}

	// 4. 混合环境与普通效果 + 非玩家生物同步
	m := &mob{ID: 777}
	applyMobEffectInstance(&m.Effects, registry.MobEffectSpeed, 100, 0)
	m.Effects[registry.MobEffectSpeed].ambient = true
	m.Effects[registry.MobEffectSpeed].visible = true
	applyMobEffectInstance(&m.Effects, registry.MobEffectPoison, 100, 0)
	m.Effects[registry.MobEffectPoison].ambient = false
	m.Effects[registry.MobEffectPoison].visible = true
	eid, mixColors, mixAmb := decodeEffectParticlesMetadata(t, m.effectParticlesMetadataPacket())
	if eid != 777 || len(mixColors) != 2 || mixAmb {
		t.Fatalf("mob mixed effects: got (eid=%d len=%d amb=%v), want (777, 2, false)", eid, len(mixColors), mixAmb)
	}
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"bytes"
	"testing"
)

// TestBlockEntityRawComponentsRoundTrip 验证容器槽位中的原始数据组件负载
// （含潜影盒 minecraft:container / 收纳袋 bundle_contents 等容器类组件）
// 随区块负载完整往返（存储格式 v15），包括二进制零字节与嵌套槽位字节。
func TestBlockEntityRawComponentsRoundTrip(t *testing.T) {
	chunk := FlatGenerator{}.GenerateChunk(0, 0)
	containerPayload := []byte{0x00, 0x02, 0x01, 0x00, 0x03, 0x40, 0x00, 0xff}
	entity := BlockEntity{
		TypeID: 1,
		Items: []ContainerItem{
			{ItemID: 501, Count: 1, Components: []StoredComponent{
				{ID: 73, Data: containerPayload},
				{ID: 48, Data: []byte{0x01, 0x02, 0x03}},
			}},
			{ItemID: 1, Count: 64},
		},
	}
	chunk.SetBlockEntity(3, FlatGroundLevel+1, 4, entity)

	decoded, err := decodeChunkPayload(encodeChunkPayload(chunk))
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.BlockEntityAt(3, FlatGroundLevel+1, 4)
	if !ok {
		t.Fatal("方块实体丢失")
	}
	if len(got.Items) != 2 || len(got.Items[0].Components) != 2 {
		t.Fatalf("组件往返结果 = %+v, want 2 槽位且槽位 0 含 2 个组件", got.Items)
	}
	first := got.Items[0]
	if first.Components[0].ID != 73 || !bytes.Equal(first.Components[0].Data, containerPayload) {
		t.Fatalf("container 组件往返 = %+v, want payload %x", first.Components[0], containerPayload)
	}
	if first.Components[1].ID != 48 || !bytes.Equal(first.Components[1].Data, []byte{0x01, 0x02, 0x03}) {
		t.Fatalf("bundle_contents 组件往返 = %+v", first.Components[1])
	}
	if len(got.Items[1].Components) != 0 {
		t.Fatalf("普通槽位不应带组件：%+v", got.Items[1])
	}
}

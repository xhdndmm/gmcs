//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// TestBlockAtLoadedAndSetBlockLoadedDoNotGenerate 验证只读/只写“已加载”API
// 不会触发磁盘加载或地形生成；随机刻和 Tick 方块更新依赖这一保证。
func TestBlockAtLoadedAndSetBlockLoadedDoNotGenerate(t *testing.T) {
	instance, err := Open(t.TempDir(), FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.Close()
	if _, ok := instance.BlockAtLoaded(0, 100, 0); ok {
		t.Fatal("未加载区块的 BlockAtLoaded 应返回 ok=false")
	}
	if instance.SetBlockLoaded(0, 100, 0, StoneBlock) {
		t.Fatal("未加载区块的 SetBlockLoaded 应返回 false")
	}
	if instance.ChunkCount() != 0 {
		t.Fatalf("只读/只写已加载 API 不应创建区块，当前 %d", instance.ChunkCount())
	}
	if _, err := instance.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	if _, ok := instance.BlockAtLoaded(0, 100, 0); !ok {
		t.Fatal("加载后 BlockAtLoaded 应返回 ok=true")
	}
	if !instance.SetBlockLoaded(0, 100, 0, StoneBlock) {
		t.Fatal("加载后 SetBlockLoaded 应成功")
	}
}

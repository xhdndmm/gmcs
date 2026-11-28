//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// TestOreTuffMatchesOfficialSnapshot 用官方 1.21.11 服务端生成的参考世界
// （种子 4321，数据包只保留 minecraft:ore_tuff，carvers 为空，ore_veins 关闭）
// 对区块 (0,0) 的 tuff 位置做逐方块回归。
//
// 快照来自 tools/vancmp 对官方 r.0.0.mca 的 -block-out 导出，每个比特对应
// 一个方块（1 = tuff），按 (y, z, x) 顺序展开。
func TestOreTuffMatchesOfficialSnapshot(t *testing.T) {
	want, err := readDensitySnapshot("testdata/official_ore_tuff_4321_0_0.bin.gz")
	if err != nil {
		t.Fatalf("读取官方 tuff 快照失败：%v", err)
	}
	// 不能使用共享的 Load() 结果：其他测试会修改其中的噪声设置/地物表。
	data, err := loadFrom(dataFiles, DataFileName)
	if err != nil {
		t.Fatalf("加载数据失败：%v", err)
	}
	const feature = "minecraft:ore_tuff"
	for biome, raw := range data.BiomeFeatures {
		var steps [][]string
		if err := json.Unmarshal(raw, &steps); err != nil {
			t.Fatalf("解析群系 %s 地物失败：%v", biome, err)
		}
		for i := range steps {
			filtered := steps[i][:0]
			for _, name := range steps[i] {
				if strings.TrimPrefix(name, "minecraft:") == strings.TrimPrefix(feature, "minecraft:") {
					filtered = append(filtered, name)
				}
			}
			steps[i] = filtered
		}
		encoded, err := json.Marshal(steps)
		if err != nil {
			t.Fatalf("编码群系 %s 地物失败：%v", biome, err)
		}
		data.BiomeFeatures[biome] = encoded
	}
	data.BiomeCarvers = nil
	var noise map[string]any
	if err := json.Unmarshal(data.NoiseSettings["minecraft:overworld"], &noise); err != nil {
		t.Fatalf("解析 overworld 噪声设置失败：%v", err)
	}
	noise["ore_veins_enabled"] = false
	encoded, err := json.Marshal(noise)
	if err != nil {
		t.Fatalf("编码 overworld 噪声设置失败：%v", err)
	}
	data.NoiseSettings["minecraft:overworld"] = encoded

	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatalf("构造路由表失败：%v", err)
	}
	router.SetFeaturesEnabled(true)
	router.SetStructuresEnabled(false)
	chunk, err := router.GenerateChunk(0, 0)
	if err != nil {
		t.Fatalf("生成区块失败：%v", err)
	}
	setting := router.Setting()
	total, bad := 0, 0
	firstBad := ""
	for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				index := ((y - setting.MinY) * 256) + (z * 16) + x
				wantTuff := want[index/8]&(1<<(index%8)) != 0
				gotTuff := chunk.BlockAt(x, y, z).Name == "minecraft:tuff"
				total++
				if wantTuff != gotTuff {
					bad++
					if firstBad == "" {
						firstBad = fmt.Sprintf("(%d,%d,%d) 官方=%v gmcs=%v", x, y, z, wantTuff, gotTuff)
					}
				}
			}
		}
	}
	if bad != 0 {
		t.Fatalf("tuff 位置与官方不一致 %d / %d，首个差异 %s", bad, total, firstBad)
	}
}

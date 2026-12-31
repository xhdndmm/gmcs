//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
)

func TestPackFormat12111ConstantsAndValidation(t *testing.T) {
	if DataPackMinCompatMajor != 94 || DataPackMinCompatMinor != 0 {
		t.Fatalf("DataPackMinCompat = %d.%d, want 94.0", DataPackMinCompatMajor, DataPackMinCompatMinor)
	}
	if DataPackFormatMajor != 94 || DataPackFormatMinor != 1 {
		t.Fatalf("DataPackFormat = %d.%d, want 94.1", DataPackFormatMajor, DataPackFormatMinor)
	}
	if ResourcePackFormatMajor != 75 || ResourcePackFormatMinor != 0 {
		t.Fatalf("ResourcePackFormat = %d.%d, want 75.0", ResourcePackFormatMajor, ResourcePackFormatMinor)
	}

	// 1. 1.21.11 标准 min_format / max_format（数组与整数写法）。
	meta94Arr, err := ValidateDataPackMeta([]byte(`{"pack":{"min_format":[94,0],"max_format":[94,1],"description":"1.21.11 pack"}}`))
	if err != nil {
		t.Fatalf("ValidateDataPackMeta([94,0]..[94,1]): %v", err)
	}
	if !meta94Arr.IsCompatibleDataPack() {
		t.Fatalf("94.0..94.1 应兼容 1.21.11 数据包")
	}

	meta94Int, err := ValidateDataPackMeta([]byte(`{"pack":{"min_format":94,"max_format":94,"description":"int shorthand"}}`))
	if err != nil {
		t.Fatalf("ValidateDataPackMeta(94..94): %v", err)
	}
	if !meta94Int.IsCompatibleDataPack() {
		t.Fatalf("94..94 整数简写应兼容 1.21.11 数据包")
	}

	// 2. 裸写 pack_format: 94（缺少 min_format/max_format）应被拒绝（原版 1.21.9+ 规则）。
	if _, err := ValidateDataPackMeta([]byte(`{"pack":{"pack_format":94,"description":"legacy 94"}}`)); err == nil {
		t.Fatalf("裸写 pack_format: 94 应返回错误")
	}

	// 3. 旧版 pack_format: 81 允许解析（与参考世界数据包兼容说明一致）。
	meta81, err := ValidateDataPackMeta([]byte(`{"pack":{"pack_format":81,"description":"legacy 81"}}`))
	if err != nil {
		t.Fatalf("ValidateDataPackMeta(legacy 81): %v", err)
	}
	if meta81.PackFormat != 81 {
		t.Fatalf("legacy 81 PackFormat = %d, want 81", meta81.PackFormat)
	}

	// 4. 资源包 75.0 兼容校验。
	rpMeta, err := ParsePackMeta([]byte(`{"pack":{"min_format":[75,0],"max_format":[75,0],"description":"1.21.11 rp"}}`))
	if err != nil {
		t.Fatalf("ParsePackMeta(rp 75.0): %v", err)
	}
	if !rpMeta.IsCompatibleResourcePack() {
		t.Fatalf("资源包 75.0 应兼容 1.21.11")
	}
	rpOld, err := ParsePackMeta([]byte(`{"pack":{"min_format":74,"max_format":74,"description":"old rp"}}`))
	if err != nil {
		t.Fatalf("ParsePackMeta(rp 74): %v", err)
	}
	if rpOld.IsCompatibleResourcePack() {
		t.Fatalf("资源包 74 不应兼容 75.0")
	}

	// 5. DefaultDataPackMetaJSON 生成的 pack.mcmeta 必须通过校验并兼容 1.21.11。
	raw, err := DefaultDataPackMetaJSON("Test Pack")
	if err != nil {
		t.Fatalf("DefaultDataPackMetaJSON: %v", err)
	}
	genMeta, err := ValidateDataPackMeta(raw)
	if err != nil {
		t.Fatalf("ValidateDataPackMeta(DefaultDataPackMetaJSON): %v", err)
	}
	if !genMeta.IsCompatibleDataPack() || genMeta.Description != "Test Pack" {
		t.Fatalf("生成的 pack.mcmeta 不符合预期：%+v", genMeta)
	}
}

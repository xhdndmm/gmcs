//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// Minecraft 1.21.11 数据包与资源包格式版本常量（源自官方 1.21.11 version.json）。
// 自 1.21.9（数据包 82+ / 资源包 65+）起，pack.mcmeta 要求使用 min_format / max_format
// 声明主次版本（整数或 [major, minor]），仅写旧字段 pack_format 最高仅允许 81 / 64。
const (
	DataPackFormatMajor         = 94
	DataPackFormatMinor         = 1
	DataPackMinCompatMajor      = 94
	DataPackMinCompatMinor      = 0
	ResourcePackFormatMajor     = 75
	ResourcePackFormatMinor     = 0
	LegacyMaxDataPackFormat     = 81
	LegacyMaxResourcePackFormat = 64
)

// PackFormatVersion 表示数据包或资源包的主次版本号（major.minor）。
type PackFormatVersion struct {
	Major int
	Minor int
}

// Compare 比较两个版本号：小于返回 -1，相等返回 0，大于返回 1。
func (v PackFormatVersion) Compare(other PackFormatVersion) int {
	if v.Major != other.Major {
		if v.Major < other.Major {
			return -1
		}
		return 1
	}
	if v.Minor != other.Minor {
		if v.Minor < other.Minor {
			return -1
		}
		return 1
	}
	return 0
}

// String 返回 "major.minor" 形式的版本字符串。
func (v PackFormatVersion) String() string {
	var buf [48]byte
	b := strconv.AppendInt(buf[:0], int64(v.Major), 10)
	b = append(b, '.')
	b = strconv.AppendInt(b, int64(v.Minor), 10)
	return string(b)
}

// PackMeta 表示解析后的 pack.mcmeta 中 pack 段元数据。
type PackMeta struct {
	Description string
	PackFormat  int
	HasLegacy   bool
	MinFormat   PackFormatVersion
	MaxFormat   PackFormatVersion
	HasRange    bool
}

const (
	maxPackMetaBytes      = 64 * 1024
	maxPackDescriptionLen = 1024
	maxPackFormatVersion  = 999999
)

// ParsePackMeta 解析 pack.mcmeta 的 JSON 内容。
// 支持 1.21.9+ 的 min_format / max_format（整数或 [major, minor]）以及旧版 pack_format / supported_formats。
func ParsePackMeta(data []byte) (PackMeta, error) {
	if len(data) > maxPackMetaBytes {
		return PackMeta{}, fmt.Errorf("pack.mcmeta 大小超过上限（%d 字节）", maxPackMetaBytes)
	}
	var root struct {
		Pack *struct {
			Description      json.RawMessage `json:"description"`
			PackFormat       *int            `json:"pack_format"`
			MinFormat        json.RawMessage `json:"min_format"`
			MaxFormat        json.RawMessage `json:"max_format"`
			SupportedFormats json.RawMessage `json:"supported_formats"`
		} `json:"pack"`
	}
	if err := UnmarshalStrictJSON(data, &root); err != nil {
		return PackMeta{}, fmt.Errorf("解析 pack.mcmeta 失败：%w", err)
	}
	if root.Pack == nil {
		return PackMeta{}, fmt.Errorf("pack.mcmeta 缺少 pack 字段")
	}

	meta := PackMeta{
		Description: parsePackDescription(root.Pack.Description),
	}
	if root.Pack.PackFormat != nil {
		if *root.Pack.PackFormat < 0 || *root.Pack.PackFormat > maxPackFormatVersion {
			return PackMeta{}, fmt.Errorf("pack_format 超出有效范围：%d", *root.Pack.PackFormat)
		}
		meta.PackFormat = *root.Pack.PackFormat
		meta.HasLegacy = true
	}

	hasMin := len(root.Pack.MinFormat) > 0 && string(root.Pack.MinFormat) != "null"
	hasMax := len(root.Pack.MaxFormat) > 0 && string(root.Pack.MaxFormat) != "null"
	if hasMin || hasMax {
		if !hasMin || !hasMax {
			return PackMeta{}, fmt.Errorf("pack.mcmeta 必须同时提供 min_format 与 max_format")
		}
		minV, err := parsePackFormatVersion(root.Pack.MinFormat, false)
		if err != nil {
			return PackMeta{}, fmt.Errorf("无效的 min_format：%w", err)
		}
		maxV, err := parsePackFormatVersion(root.Pack.MaxFormat, true)
		if err != nil {
			return PackMeta{}, fmt.Errorf("无效的 max_format：%w", err)
		}
		if minV.Compare(maxV) > 0 {
			return PackMeta{}, fmt.Errorf("min_format (%s) 大于 max_format (%s)", minV, maxV)
		}
		meta.MinFormat = minV
		meta.MaxFormat = maxV
		meta.HasRange = true
		return meta, nil
	}

	if !meta.HasLegacy {
		return PackMeta{}, fmt.Errorf("pack.mcmeta 缺少 min_format/max_format 或 pack_format")
	}
	meta.MinFormat = PackFormatVersion{Major: meta.PackFormat, Minor: 0}
	meta.MaxFormat = PackFormatVersion{Major: meta.PackFormat, Minor: 0}
	if len(root.Pack.SupportedFormats) > 0 && string(root.Pack.SupportedFormats) != "null" {
		minF, maxF, err := parseSupportedFormats(root.Pack.SupportedFormats)
		if err != nil {
			return PackMeta{}, fmt.Errorf("无效的 supported_formats：%w", err)
		}
		meta.MinFormat = PackFormatVersion{Major: minF, Minor: 0}
		meta.MaxFormat = PackFormatVersion{Major: maxF, Minor: 0}
	}
	return meta, nil
}

// ValidateDataPackMeta 校验数据包 pack.mcmeta 是否符合 1.21.11 规范。
// 当仅提供旧字段 pack_format 且值超过 LegacyMaxDataPackFormat（81）时返回错误，
// 与原版 1.21.11 服务端拒绝裸写 pack_format: 94 的行为一致。
func ValidateDataPackMeta(data []byte) (PackMeta, error) {
	meta, err := ParsePackMeta(data)
	if err != nil {
		return PackMeta{}, err
	}
	if !meta.HasRange && meta.HasLegacy && meta.PackFormat > LegacyMaxDataPackFormat {
		return PackMeta{}, fmt.Errorf(
			"1.21.11 数据包格式 %d 必须使用 min_format/max_format，旧字段 pack_format 最高仅支持 %d",
			meta.PackFormat, LegacyMaxDataPackFormat,
		)
	}
	return meta, nil
}

// IsCompatibleDataPack 判断该 pack.mcmeta 声明的版本范围是否兼容 1.21.11 数据包（94.0–94.1）。
func (m PackMeta) IsCompatibleDataPack() bool {
	if !m.HasRange {
		// 仅使用旧字段 pack_format（<= 81）时，只有 supported_formats 覆盖到 94 才算新版本兼容，
		// 单独的 81 属于旧版兼容包（仍可被 1.21.11 宽容读取，但不属于 94.x 原生声明）。
		if m.PackFormat > LegacyMaxDataPackFormat {
			return false
		}
		targetMin := PackFormatVersion{Major: DataPackMinCompatMajor, Minor: DataPackMinCompatMinor}
		targetMax := PackFormatVersion{Major: DataPackFormatMajor, Minor: DataPackFormatMinor}
		return m.MinFormat.Compare(targetMax) <= 0 && m.MaxFormat.Compare(targetMin) >= 0
	}
	targetMin := PackFormatVersion{Major: DataPackMinCompatMajor, Minor: DataPackMinCompatMinor}
	targetMax := PackFormatVersion{Major: DataPackFormatMajor, Minor: DataPackFormatMinor}
	return m.MinFormat.Compare(targetMax) <= 0 && m.MaxFormat.Compare(targetMin) >= 0
}

// IsCompatibleResourcePack 判断该 pack.mcmeta 声明的版本范围是否兼容 1.21.11 资源包（75.0）。
func (m PackMeta) IsCompatibleResourcePack() bool {
	if !m.HasRange && m.HasLegacy && m.PackFormat > LegacyMaxResourcePackFormat {
		return false
	}
	target := PackFormatVersion{Major: ResourcePackFormatMajor, Minor: ResourcePackFormatMinor}
	return m.MinFormat.Compare(target) <= 0 && m.MaxFormat.Compare(target) >= 0
}

// DefaultDataPackMetaJSON 生成符合 1.21.11 规范（min_format 94.0 / max_format 94.1）的 pack.mcmeta JSON。
func DefaultDataPackMetaJSON(description string) ([]byte, error) {
	desc := strings.TrimSpace(description)
	if desc == "" {
		desc = "Custom Data Pack"
	}
	if len(desc) > maxPackDescriptionLen {
		desc = desc[:maxPackDescriptionLen]
	}
	payload := struct {
		Pack struct {
			MinFormat   [2]int `json:"min_format"`
			MaxFormat   [2]int `json:"max_format"`
			Description string `json:"description"`
		} `json:"pack"`
	}{}
	payload.Pack.MinFormat = [2]int{DataPackMinCompatMajor, DataPackMinCompatMinor}
	payload.Pack.MaxFormat = [2]int{DataPackFormatMajor, DataPackFormatMinor}
	payload.Pack.Description = desc
	out, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

func parsePackDescription(raw json.RawMessage) string {
	trimmed := r1809TrimJSONSpace(raw)
	if len(trimmed) == 0 {
		return ""
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err == nil {
			if len(s) > maxPackDescriptionLen {
				return s[:maxPackDescriptionLen]
			}
			return s
		}
		return ""
	}
	if trimmed[0] == '{' {
		var comp struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal(trimmed, &comp); err == nil {
			if len(comp.Text) > maxPackDescriptionLen {
				return comp.Text[:maxPackDescriptionLen]
			}
			return comp.Text
		}
	}
	return ""
}

// parsePackFormatVersion 解析单个整数（如 94）或二元组（如 [94, 0]）。
// 按原版规则，max_format 传单整数 M 时等价于 [M, 0x7fffffff]（覆盖 M 的全部次版本），
// min_format 传单整数 M 时等价于 [M, 0]。
func parsePackFormatVersion(raw json.RawMessage, isMax bool) (PackFormatVersion, error) {
	trimmed := r1809TrimJSONSpace(raw)
	if len(trimmed) > 0 {
		switch trimmed[0] {
		case '[':
			var arr []int
			if err := json.Unmarshal(trimmed, &arr); err == nil {
				if len(arr) == 1 {
					if arr[0] < 0 || arr[0] > maxPackFormatVersion {
						return PackFormatVersion{}, fmt.Errorf("版本号超出有效范围：%d", arr[0])
					}
					if isMax {
						return PackFormatVersion{Major: arr[0], Minor: 0x7fffffff}, nil
					}
					return PackFormatVersion{Major: arr[0], Minor: 0}, nil
				}
				if len(arr) == 2 {
					if arr[0] < 0 || arr[1] < 0 || arr[0] > maxPackFormatVersion || arr[1] > maxPackFormatVersion {
						return PackFormatVersion{}, fmt.Errorf("版本号超出有效范围：%v", arr)
					}
					return PackFormatVersion{Major: arr[0], Minor: arr[1]}, nil
				}
			}
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			var single int
			if err := json.Unmarshal(trimmed, &single); err == nil {
				if single < 0 || single > maxPackFormatVersion {
					return PackFormatVersion{}, fmt.Errorf("版本号超出有效范围：%d", single)
				}
				if isMax {
					return PackFormatVersion{Major: single, Minor: 0x7fffffff}, nil
				}
				return PackFormatVersion{Major: single, Minor: 0}, nil
			}
		}
	}
	return PackFormatVersion{}, fmt.Errorf("期望整数或 [major, minor]，实际为 %s", string(raw))
}

func parseSupportedFormats(raw json.RawMessage) (int, int, error) {
	trimmed := r1809TrimJSONSpace(raw)
	if len(trimmed) > 0 {
		switch trimmed[0] {
		case '[':
			var arr []int
			if err := json.Unmarshal(trimmed, &arr); err == nil && len(arr) == 2 {
				if arr[0] < 0 || arr[1] < 0 || arr[0] > maxPackFormatVersion || arr[1] > maxPackFormatVersion {
					return 0, 0, fmt.Errorf("supported_formats 超出有效范围：%v", arr)
				}
				if arr[0] > arr[1] {
					return 0, 0, fmt.Errorf("supported_formats 下限大于上限：%v", arr)
				}
				return arr[0], arr[1], nil
			}
		case '{':
			var obj struct {
				MinInclusive int `json:"min_inclusive"`
				MaxInclusive int `json:"max_inclusive"`
			}
			if err := json.Unmarshal(trimmed, &obj); err == nil && (obj.MinInclusive != 0 || obj.MaxInclusive != 0) {
				if obj.MinInclusive < 0 || obj.MaxInclusive < 0 || obj.MinInclusive > maxPackFormatVersion || obj.MaxInclusive > maxPackFormatVersion {
					return 0, 0, fmt.Errorf("supported_formats 超出有效范围：[%d, %d]", obj.MinInclusive, obj.MaxInclusive)
				}
				if obj.MinInclusive > obj.MaxInclusive {
					return 0, 0, fmt.Errorf("supported_formats min_inclusive > max_inclusive")
				}
				return obj.MinInclusive, obj.MaxInclusive, nil
			}
		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			var single int
			if err := json.Unmarshal(trimmed, &single); err == nil {
				if single < 0 || single > maxPackFormatVersion {
					return 0, 0, fmt.Errorf("supported_formats 超出有效范围：%d", single)
				}
				return single, single, nil
			}
		}
	}
	return 0, 0, fmt.Errorf("无法解析 supported_formats：%s", string(raw))
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// 本文件是 docs/TODO.md P1-1“审计 204 个 placed_feature：区分已执行/近似/
// 未验证”的逐项结论表与机检。数据里被群系引用的 placed_feature 数量由
// 内置数据现算（当前 204），不照抄 TODO 里的数字。
//
// 分类口径（本文件的定义，测试逐项机检）：
//   - executed：有明确的运行时分派路径，并且该 placed_feature 本身有参考。
//     参考可以是执行它的单地物测试、官方逐方块快照，或 docs 里记录的
//     单地物 vancmp 逐方块 0 残差。
//   - approximate：运行时存在，但与该 placed_feature 相关的已知差异有
//     docs 记录（单地物残差非 0、或近似清单）。note 必须引用 docs。
//   - unverified：运行时存在且家族 golden 通过，但没有该 placed_feature 的
//     单地物测试或逐方块参考。这是缺省分类：TestFeatureFamilyGolden 只证明
//     某个 configured_feature type 的运行时在代表性地物上写方块，不证明这个
//     placed_feature 的具体配置被验证过。
//
// evidence 令牌（机检）：
//   - test:<TestName>：包内单地物测试名；测试源码里必须出现该地物名。
//   - family-test:<TestName>：仅当该 kind 只有一个被引用地物时允许；测试
//     必须调用该 kind 的运行时函数（等价于该地物的形状/行为断言）。
//   - official-snapshot:<path>：官方逐方块快照文件（包目录相对路径）。
//   - vancmp-doc:<path>：docs 里记录的单地物 vancmp 参考（仓库根相对路径）。
//     docs 是历史记录且不在本测试的维护范围内，因此只校验文件存在。

type featureCoverageClass string

const (
	featureExecuted    featureCoverageClass = "executed"
	featureApproximate featureCoverageClass = "approximate"
	featureUnverified  featureCoverageClass = "unverified"
)

// featureCoverageEntry 是一条 placed_feature 审计结论。
type featureCoverageEntry struct {
	name     string
	class    featureCoverageClass
	evidence []string
	note     string
}

// docs/TODO_ARCHIVE.md §1.2 当前记录的口径：[x] 172 / [~] 32 / [ ] 0。
// 本审计把 executed 收紧到“有单地物或逐方块参考”，因此三个数字必然与
// docs 不同；对账结果只写进测试日志，docs 不在本任务的修改范围内。
const (
	todoRecordedExecuted    = 172
	todoRecordedApproximate = 32
	todoRecordedUnverified  = 0
)

// TestFeatureCoverageAudit 逐项校验覆盖表：数据里每个被群系引用的
// placed_feature 都有且只有一条结论，表里没有过期项，每条结论的运行时
// 分派、家族 golden 与 evidence 都能在代码/测试/数据里对上号。
func TestFeatureCoverageAudit(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	referenced := auditReferencedPlacedFeatures(router.features)
	referencedSet := make(map[string]struct{}, len(referenced))
	kindCount := make(map[string]int)
	for _, name := range referenced {
		referencedSet[name] = struct{}{}
		kindCount[router.features.placed[name].kind]++
	}

	sources, testFiles := auditPackageGoFiles(t)
	testBodies := auditTestFunctionBodies(t, testFiles)
	declared := auditPackageFunctionNames(t, sources)
	fieldDispatch := auditPlacedFeatureFieldDispatch(t, sources)
	extraDispatch := auditExtraFeatureKindDispatch(t, sources)
	golden := loadFeatureFamilyGolden(t)

	entries := featureCoverageTable()
	seen := make(map[string]struct{}, len(entries))
	var duplicates []string
	for _, entry := range entries {
		if _, ok := seen[entry.name]; ok {
			duplicates = append(duplicates, entry.name)
		}
		seen[entry.name] = struct{}{}
	}
	if len(duplicates) > 0 {
		t.Errorf("覆盖表有重复条目：%s", strings.Join(duplicates, ", "))
	}

	var missing, stale []string
	for _, name := range referenced {
		if _, ok := seen[name]; !ok {
			missing = append(missing, name)
		}
	}
	for _, entry := range entries {
		if _, ok := referencedSet[entry.name]; !ok {
			stale = append(stale, entry.name)
		}
	}
	if len(missing) > 0 {
		t.Errorf("覆盖表缺少 %d 个被群系引用的 placed_feature：%s", len(missing), strings.Join(missing, ", "))
	}
	if len(stale) > 0 {
		t.Errorf("覆盖表有 %d 个过期条目（已不被任何群系引用或已不在数据里）：%s", len(stale), strings.Join(stale, ", "))
	}

	counts := make(map[featureCoverageClass]int)
	var noRuntime, noDispatch, unsupportedPlacement, zeroGolden []string
	for _, entry := range entries {
		placed, ok := router.features.placed[entry.name]
		if !ok {
			t.Errorf("%s 不在实例化的 placed_feature 表里", entry.name)
			continue
		}
		if !placed.hasRuntime() {
			noRuntime = append(noRuntime, entry.name)
			continue
		}
		if !placed.supported {
			// applyPlacedFeatureFrom 遇到不支持的 placement modifier 会在该步
			// 直接返回，地物不会执行：和“没有运行时”等价，属于真实缺失。
			unsupportedPlacement = append(unsupportedPlacement, entry.name)
			continue
		}
		runtimeFn := auditPlacedFeatureRuntimeFunction(placed, fieldDispatch, extraDispatch)
		if runtimeFn == "" {
			// 有解析结果却在 placePlacedFeatureAt/placeExtra 的分派里找不到
			// 落点：运行时是空操作，属于真实缺失。
			noDispatch = append(noDispatch, entry.name)
			continue
		}
		if !declared[runtimeFn] {
			t.Errorf("%s 声称的运行时函数 %s 不在包内源码里", entry.name, runtimeFn)
		}
		baseline, hasBaseline := golden[placed.kind]
		if !hasBaseline {
			t.Errorf("%s 的家族 %s 没有 golden 基准（testdata/feature_family_golden.txt）", entry.name, placed.kind)
		}
		switch entry.class {
		case featureExecuted:
			if !hasBaseline || baseline.count == 0 {
				zeroGolden = append(zeroGolden, entry.name)
			}
			if len(entry.evidence) == 0 {
				t.Errorf("%s 归为 executed，但没有任何参考证据", entry.name)
			}
		case featureApproximate:
			if entry.note == "" {
				t.Errorf("%s 归为 approximate，但没有写近似原因", entry.name)
			}
			if !strings.Contains(entry.note, "docs/") {
				t.Errorf("%s 归为 approximate，但 note 没有引用 docs 记录：%q", entry.name, entry.note)
			}
		case featureUnverified:
			if entry.note == "" {
				t.Errorf("%s 归为 unverified，但没有写缺什么参考", entry.name)
			}
		default:
			t.Errorf("%s 的分类 %q 不是 executed/approximate/unverified", entry.name, entry.class)
			continue
		}
		auditCheckFeatureCoverageEvidence(t, entry, runtimeFn, kindCount[placed.kind] == 1, testBodies)
		counts[entry.class]++
	}
	if len(noRuntime) > 0 {
		t.Errorf("%d 个被引用地物没有运行时：%s", len(noRuntime), strings.Join(noRuntime, ", "))
	}
	if len(noDispatch) > 0 {
		t.Errorf("%d 个地物解析成功但运行时无分派落点：%s", len(noDispatch), strings.Join(noDispatch, ", "))
	}
	if len(unsupportedPlacement) > 0 {
		t.Errorf("%d 个地物的 placement modifier 不被支持（该地物不会执行）：%s",
			len(unsupportedPlacement), strings.Join(unsupportedPlacement, ", "))
	}
	if len(zeroGolden) > 0 {
		t.Errorf("%d 个地物归为 executed，但家族 golden 在固定地形下写入 0 个方块：%s",
			len(zeroGolden), strings.Join(zeroGolden, ", "))
	}

	unverifiedByKind := make(map[string]int)
	for _, entry := range entries {
		if entry.class != featureUnverified {
			continue
		}
		if placed, ok := router.features.placed[entry.name]; ok {
			unverifiedByKind[placed.kind]++
		}
	}
	kinds := make([]string, 0, len(unverifiedByKind))
	for kind := range unverifiedByKind {
		kinds = append(kinds, kind)
	}
	sort.Strings(kinds)
	kindSummary := make([]string, 0, len(kinds))
	for _, kind := range kinds {
		kindSummary = append(kindSummary, kind+":"+strconv.Itoa(unverifiedByKind[kind]))
	}
	var executedNames []string
	for _, entry := range entries {
		if entry.class == featureExecuted {
			executedNames = append(executedNames, strings.TrimPrefix(entry.name, "minecraft:"))
		}
	}
	t.Logf("placed_feature 审计：被群系引用 %d 个（executed %d / approximate %d / unverified %d）",
		len(referenced), counts[featureExecuted], counts[featureApproximate], counts[featureUnverified])
	t.Logf("docs/TODO.md 记录口径：[x] %d / [~] %d / [ ] %d；本审计要求单地物或逐方块参考，"+
		"executed 只占 %d，其余运行时-only 项按 unverified 记录（docs 未在本任务范围内修改）",
		todoRecordedExecuted, todoRecordedApproximate, todoRecordedUnverified, counts[featureExecuted])
	t.Logf("executed（%d）：%s", len(executedNames), strings.Join(executedNames, ", "))
	t.Logf("unverified 按 configured_feature type 分布：%s", strings.Join(kindSummary, " "))
	t.Logf("数据共 %d 个 placed_feature，其中 %d 个不被任何群系引用（不参与世界生成，不在审计范围内）",
		len(data.PlacedFeatures), len(data.PlacedFeatures)-len(referenced))
}

// featureCoverageTable 是逐项结论表；顺序为注册名排序，便于和测试失败
// 输出对账。修改生产代码改变地物运行时/golden 后必须同步这张表。
func featureCoverageTable() []featureCoverageEntry {
	return []featureCoverageEntry{
		{name: "minecraft:amethyst_geode", class: featureApproximate, evidence: []string{"test:TestGeodeExactPlacesLayers"}, note: "无官方单地物逐方块参考；TestGeodeExactPlacesLayers 只断言 smooth_basalt/calcite/amethyst_block 分层存在（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:bamboo", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:bamboo）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:bamboo_light", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:bamboo）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:bamboo_vegetation", class: featureApproximate, evidence: nil, note: "内嵌 trees_*/枯木 selector；树形近似同 trees_*（docs/worldgen-features-notes.md §9/§11），docs/TODO.md P1-1 近似清单未单列本条"},
		{name: "minecraft:basalt_blobs", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:netherrack_replace_blobs）；TestNetherrackReplaceBlobsUsesManhattanSphere 用手写配置只验证曼哈顿球形状"},
		{name: "minecraft:basalt_pillar", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:basalt_pillar）；无该下界地物的逐方块参考"},
		{name: "minecraft:birch_tall", class: featureApproximate, evidence: nil, note: "内嵌 trees_*/枯木 selector；树形近似同 trees_*（docs/worldgen-features-notes.md §9/§11），docs/TODO.md P1-1 近似清单未单列本条"},
		{name: "minecraft:blackstone_blobs", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:netherrack_replace_blobs）；TestNetherrackReplaceBlobsUsesManhattanSphere 用手写配置只验证曼哈顿球形状"},
		{name: "minecraft:blue_ice", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:blue_ice）；TestIcebergPlacesIceInWater 只执行 iceberg_packed，blue_ice 地物本身无单地物参考"},
		{name: "minecraft:brown_mushroom_nether", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:brown_mushroom_normal", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:brown_mushroom_old_growth", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:brown_mushroom_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:brown_mushroom_taiga", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:cave_vines", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:block_column，5 个方块基准）；无该 placed_feature 的单地物参考"},
		{name: "minecraft:chorus_plant", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:chorus_plant，7 个方块基准）；末地地物无单地物/逐方块参考"},
		{name: "minecraft:classic_vines_cave_feature", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:vines，1 个方块基准）；TestExtraFeatureRuntime 只断言运行时存在"},
		{name: "minecraft:crimson_forest_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:nether_forest_vegetation，4 个方块基准）；无该下界植被的逐方块参考"},
		{name: "minecraft:crimson_fungi", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:huge_fungus）；无该下界菌类的逐方块参考"},
		{name: "minecraft:dark_forest_vegetation", class: featureApproximate, evidence: nil, note: "内嵌 trees_*/枯木 selector；树形近似同 trees_*（docs/worldgen-features-notes.md §9/§11），docs/TODO.md P1-1 近似清单未单列本条"},
		{name: "minecraft:delta", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:delta_feature，固定地形下写入 0 个方块）；TestDeltaFeatureUsesHorizontalRimOffset 用手写配置只验证 rim 方向"},
		{name: "minecraft:desert_well", class: featureExecuted, evidence: []string{"test:TestExtraFeatureRuntime"}, note: "单地物测试执行数据配置并断言写入水方块（TestExtraFeatureRuntime）"},
		{name: "minecraft:disk_clay", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:disk）；无单地物测试或逐方块参考"},
		{name: "minecraft:disk_grass", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:disk）；无单地物测试或逐方块参考"},
		{name: "minecraft:disk_gravel", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:disk）；无单地物测试或逐方块参考"},
		{name: "minecraft:disk_sand", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:disk）；TestAdditionalFeatureParsers 只校验解析"},
		{name: "minecraft:dripstone_cluster", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:end_gateway_return", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:end_gateway，1 个方块基准）；末地地物无逐方块参考"},
		{name: "minecraft:end_island_decorated", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:end_island）；末地地物无单地物/逐方块参考"},
		{name: "minecraft:end_platform", class: featureExecuted, evidence: []string{"family-test:TestEndPlatformVanillaShape"}, note: "地物无配置；单测断言原版 5×5 黑曜石基座形状（TestEndPlatformVanillaShape，非官方逐方块参考）"},
		{name: "minecraft:end_spike", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考；TestEndSpikePlacementWritesPillarTop 只断言柱顶基岩/火（docs/TODO.md P1-1 近似清单）；家族 golden 在固定地形下写入 0 个方块"},
		{name: "minecraft:flower_cherry", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_default", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_flower_forest", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_forest_flowers", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:simple_random_selector）；该 placed_feature 无单地物测试"},
		{name: "minecraft:flower_meadow", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_pale_garden", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_plains", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:flower_warm", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:forest_flowers", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:simple_random_selector）；TestExtraFeatureRuntime 只断言运行时存在"},
		{name: "minecraft:forest_rock", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:forest_rock）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:fossil_lower", class: featureExecuted, evidence: []string{"test:TestFossilTemplatePlacement"}, note: "单地物测试用数据配置执行化石模板并断言骨骼/矿方块（TestFossilTemplatePlacement）"},
		{name: "minecraft:fossil_upper", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:fossil）；TestFossilTemplatePlacement 只覆盖 fossil_lower（diamonds 配置）"},
		{name: "minecraft:freeze_top_layer", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:freeze_top_layer，15 个方块基准）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:glow_lichen", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:multiface_growth，1 个方块基准）；TestKelpAndMultifaceParse 只校验解析"},
		{name: "minecraft:glowstone", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:glowstone_blob，1 个方块基准）；无该下界地物的逐方块参考"},
		{name: "minecraft:glowstone_extra", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:glowstone_blob，1 个方块基准）；无该下界地物的逐方块参考"},
		{name: "minecraft:ice_patch", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:disk）；无单地物测试或逐方块参考"},
		{name: "minecraft:ice_spike", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ice_spike，28 个方块基准）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:iceberg_blue", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:iceberg_packed", class: featureApproximate, evidence: []string{"test:TestIcebergPlacesIceInWater"}, note: "无官方逐方块参考；TestIcebergPlacesIceInWater 只断言水中生成了冰方块（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:kelp_cold", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:kelp，5 个方块基准）；TestKelpAndMultifaceParse 只校验解析"},
		{name: "minecraft:kelp_warm", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:kelp，5 个方块基准）；该 placed_feature 无单地物测试"},
		{name: "minecraft:lake_lava_surface", class: featureExecuted, evidence: []string{"test:TestLakeFeaturePlacesLava"}, note: "单地物测试用数据配置执行湖泊并断言岩浆（TestLakeFeaturePlacesLava）"},
		{name: "minecraft:lake_lava_underground", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:lake）；无单地物测试或逐方块参考"},
		{name: "minecraft:large_basalt_columns", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:basalt_columns）；无该下界地物的逐方块参考"},
		{name: "minecraft:large_dripstone", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考；TestLargeDripstoneDoesNotFloatInAir 用不带配置的调用只断言无支撑时不写入（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:lush_caves_ceiling_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:vegetation_patch）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:lush_caves_clay", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_boolean_selector）；内嵌 clay/azalea 无该 placed_feature 的参考"},
		{name: "minecraft:lush_caves_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:vegetation_patch）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:monster_room", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:monster_room_deep", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:mushroom_island_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_boolean_selector）；内嵌 huge mushroom 只有 TestNestedBiomeFeatureReferencesHaveRuntime/TestHugeMushroomAndCoralNestedFeatures 的家族级执行"},
		{name: "minecraft:nether_sprouts", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:nether_forest_vegetation，4 个方块基准）；无该下界植被的逐方块参考"},
		{name: "minecraft:ore_ancient_debris_large", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:scattered_ore，1 个方块基准）；远古残骸碎块无单地物/逐方块参考"},
		{name: "minecraft:ore_andesite_lower", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 27 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_andesite_upper", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_blackstone", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_clay", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_coal_lower", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 219 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_coal_upper", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_copper", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 129 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_copper_large", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_debris_small", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:scattered_ore，1 个方块基准）；远古残骸碎块无单地物/逐方块参考"},
		{name: "minecraft:ore_diamond", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_diamond_buried", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_diamond_large", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 76 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_diamond_medium", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_diorite_lower", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 27 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_diorite_upper", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_dirt", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 187 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_emerald", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_gold", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 19 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_gold_deltas", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_gold_extra", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_gold_lower", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_gold_nether", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_granite_lower", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 27 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_granite_upper", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_gravel", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 88 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_gravel_nether", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_infested", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_iron_middle", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 94 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_iron_small", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 97 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_iron_upper", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_lapis", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_lapis_buried", class: featureApproximate, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 仍有 31 残差（docs/worldgen-features-notes.md §4；OCEAN_FLOOR_WG 高度门槛放大基础地形残差）"},
		{name: "minecraft:ore_magma", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_quartz_deltas", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_quartz_nether", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_redstone", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_redstone_lower", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4，种子 4321，区块 (-4..3,-4..3)）；docs 记录无法自动复跑"},
		{name: "minecraft:ore_soul_sand", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:ore）；该矿石未列入 docs/worldgen-features-notes.md §4 单地物对拍清单，无逐方块参考"},
		{name: "minecraft:ore_tuff", class: featureExecuted, evidence: []string{"vancmp-doc:docs/worldgen-features-notes.md", "test:TestOreTuffMatchesOfficialSnapshot", "official-snapshot:testdata/official_ore_tuff_4321_0_0.bin.gz"}, note: "官方单地物 vancmp 逐方块 0 残差（docs/worldgen-features-notes.md §4）+ 官方 tuff 位图快照回归"},
		{name: "minecraft:pale_garden_flowers", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:pale_garden_vegetation", class: featureApproximate, evidence: nil, note: "内嵌 trees_*/枯木 selector；树形近似同 trees_*（docs/worldgen-features-notes.md §9/§11），docs/TODO.md P1-1 近似清单未单列本条"},
		{name: "minecraft:pale_moss_patch", class: featureExecuted, evidence: []string{"test:TestPaleMossDecoratorPlacesGroundPatch"}, note: "树木装饰器测试执行 configured pale_moss_patch 并断言 pale_moss_block（TestPaleMossDecoratorPlacesGroundPatch）"},
		{name: "minecraft:patch_berry_common", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_berry_rare", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_bush", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_cactus_decorated", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_cactus_desert", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_crimson_roots", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_dead_bush", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_dead_bush_2", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_dead_bush_badlands", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_dry_grass_badlands", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_dry_grass_desert", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_fire", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_firefly_bush_near_water", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_firefly_bush_near_water_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_firefly_bush_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_badlands", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_forest", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_jungle", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_meadow", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_normal", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_plain", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_savanna", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_taiga", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_grass_taiga_2", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_large_fern", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_leaf_litter", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_melon", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_melon_sparse", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_pumpkin", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_soul_fire", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_sugar_cane", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_sugar_cane_badlands", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_sugar_cane_desert", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_sugar_cane_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_sunflower", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_tall_grass", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_tall_grass_2", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:patch_waterlily", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:pointed_dripstone", class: featureApproximate, evidence: nil, note: "无官方单地物逐方块参考；TestExtraFeatureRuntime 只断言运行时存在（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:red_mushroom_nether", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:red_mushroom_normal", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:red_mushroom_old_growth", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:red_mushroom_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:red_mushroom_taiga", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:random_patch）；该 patch 无单地物测试或逐方块参考"},
		{name: "minecraft:rooted_azalea_tree", class: featureApproximate, evidence: []string{"test:TestRootSystemPlacesRootedDirtAndHangingRoots"}, note: "无官方逐方块参考；TestRootSystemPlacesRootedDirtAndHangingRoots 只断言 rooted_dirt/hanging_roots 存在（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:sculk_patch_deep_dark", class: featureApproximate, evidence: []string{"test:TestSculkPatchSpreadsAndCatalyst"}, note: "无官方逐方块参考；TestSculkPatchSpreadsAndCatalyst 只断言生成 sculk（docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:sculk_vein", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:multiface_growth，1 个方块基准）；该 placed_feature 无单地物测试"},
		{name: "minecraft:sea_pickle", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:sea_pickle，17 个方块基准）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:seagrass_cold", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_deep", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_deep_cold", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_deep_warm", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_normal", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_river", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_swamp", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:seagrass_warm", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:seagrass，1 个方块基准）；无逐 placed_feature 参考"},
		{name: "minecraft:small_basalt_columns", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:basalt_columns）；无该下界地物的逐方块参考"},
		{name: "minecraft:spore_blossom", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:simple_block）；无单地物测试或逐方块参考"},
		{name: "minecraft:spring_closed", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_closed_double", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_delta", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_lava", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_lava_frozen", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_open", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:spring_water", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:spring_feature，1 个方块基准）；无该泉地物的逐方块参考"},
		{name: "minecraft:trees_badlands", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_birch", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_birch_and_oak_leaf_litter", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_cherry", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_flower_forest", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_grove", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_jungle", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_mangrove", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_meadow", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_old_growth_pine_taiga", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_old_growth_spruce_taiga", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_plains", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_savanna", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_snowy", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_sparse_jungle", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_swamp", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_taiga", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_water", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_windswept_forest", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_windswept_hills", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:trees_windswept_savanna", class: featureApproximate, evidence: nil, note: "树形/树冠/跨区块 feature 合并顺序未逐方块对齐（docs/worldgen-features-notes.md §9/§11；docs/TODO.md P1-1 近似清单）"},
		{name: "minecraft:twisting_vines", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:twisting_vines）；无该下界地物的逐方块参考"},
		{name: "minecraft:underwater_magma", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:underwater_magma，4 个方块基准）；无该 placed_feature 的逐方块参考"},
		{name: "minecraft:vines", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:vines，1 个方块基准）；TestExtraFeatureRuntime 只断言运行时存在"},
		{name: "minecraft:void_start_platform", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:void_start_platform）；超平坦维度地物无逐方块参考"},
		{name: "minecraft:warm_ocean_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:simple_random_selector）；TestHugeMushroomAndCoralNestedFeatures 只做珊瑚家族级执行"},
		{name: "minecraft:warped_forest_vegetation", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:nether_forest_vegetation，4 个方块基准）；无该下界植被的逐方块参考"},
		{name: "minecraft:warped_fungi", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:huge_fungus）；无该下界菌类的逐方块参考"},
		{name: "minecraft:weeping_vines", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:weeping_vines，1 个方块基准）；无该下界地物的逐方块参考"},
		{name: "minecraft:wildflowers_birch_forest", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
		{name: "minecraft:wildflowers_meadow", class: featureUnverified, evidence: nil, note: "仅家族级 golden（minecraft:flower）；该花地物无单地物测试或逐方块参考"},
	}
}

// auditReferencedPlacedFeatures 返回被任一维度群系引用的 placed_feature
// （去重、排序）。群系引用是 placed_feature 唯一会真正执行的入口。
func auditReferencedPlacedFeatures(features *featureRegistry) []string {
	seen := make(map[string]struct{})
	for _, steps := range features.biomeFeatures {
		for _, names := range steps {
			for _, name := range names {
				seen[qualify(name)] = struct{}{}
			}
		}
	}
	result := make([]string, 0, len(seen))
	for name := range seen {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

// auditPackageGoFiles 读取当前包目录（go test 的工作目录）下的 Go 文件，
// 按是否测试文件分成两组：文件名 → 源码。
func auditPackageGoFiles(t *testing.T) (map[string]string, map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("读取包目录失败：%v", err)
	}
	sources := make(map[string]string)
	tests := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("读取 %s 失败：%v", name, err)
		}
		if strings.HasSuffix(name, "_test.go") {
			tests[name] = string(raw)
		} else {
			sources[name] = string(raw)
		}
	}
	return sources, tests
}

// auditTestFunctionBodies 返回包内每个 Test 函数的函数体源码，用函数名索引。
func auditTestFunctionBodies(t *testing.T, tests map[string]string) map[string]string {
	t.Helper()
	result := make(map[string]string)
	for name, src := range tests {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", name, err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
				continue
			}
			start := fset.Position(fn.Pos()).Offset
			end := fset.Position(fn.End()).Offset
			result[fn.Name.Name] = src[start:end]
		}
	}
	return result
}

// auditPackageFunctionNames 收集包内非测试源码声明的全部函数/方法名。
func auditPackageFunctionNames(t *testing.T, sources map[string]string) map[string]bool {
	t.Helper()
	result := make(map[string]bool)
	for name, src := range sources {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败：%v", name, err)
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name != nil {
				result[fn.Name.Name] = true
			}
		}
	}
	return result
}

// auditPlacedFeatureFieldDispatch 从 placePlacedFeatureAt 解析
// “placedFeature 字段 → 运行时函数名”的分派表，避免本测试自己抄一份
// 可能过期的映射。
func auditPlacedFeatureFieldDispatch(t *testing.T, sources map[string]string) map[string]string {
	t.Helper()
	src, ok := sources["features_part3.go"]
	if !ok {
		t.Fatalf("缺少 features_part3.go，无法解析 placePlacedFeatureAt")
	}
	body := auditFindFunctionBody(t, "features_part3.go", src, "placePlacedFeatureAt")
	switchStmt := auditSingleSwitch(t, "placePlacedFeatureAt", body)
	result := make(map[string]string)
	for _, stmt := range switchStmt.Body.List {
		clause, ok := stmt.(*ast.CaseClause)
		if !ok || len(clause.List) != 1 {
			t.Fatalf("placePlacedFeatureAt 的 case 结构已变化，需要更新审计解析")
		}
		binary, ok := clause.List[0].(*ast.BinaryExpr)
		if !ok || binary.Op != token.NEQ {
			t.Fatalf("placePlacedFeatureAt 的 case 不是 `placed.X != nil`，需要更新审计解析")
		}
		selector, ok := binary.X.(*ast.SelectorExpr)
		if !ok {
			t.Fatalf("placePlacedFeatureAt 的 case 左值不是字段选择，需要更新审计解析")
		}
		fnName := auditFirstCalledName(clause.Body)
		if fnName == "" {
			t.Fatalf("placePlacedFeatureAt 的 case %s 没有调用运行时函数", selector.Sel.Name)
		}
		result[selector.Sel.Name] = fnName
	}
	if len(result) == 0 {
		t.Fatalf("placePlacedFeatureAt 没有解析出任何分派")
	}
	return result
}

// auditExtraFeatureKindDispatch 从 placeExtra 解析 “configured_feature type →
// 运行时函数名” 的分派表。extra 地物如果解析成功但这里没有落点，放置会静默
// 变成空操作，因此必须机检。
func auditExtraFeatureKindDispatch(t *testing.T, sources map[string]string) map[string]string {
	t.Helper()
	src, ok := sources["features_extra.go"]
	if !ok {
		t.Fatalf("缺少 features_extra.go，无法解析 placeExtra")
	}
	body := auditFindFunctionBody(t, "features_extra.go", src, "placeExtra")
	switchStmt := auditSingleSwitch(t, "placeExtra", body)
	if switchStmt.Tag == nil {
		t.Fatalf("placeExtra 的 switch 不再以 feature.kind 为标签，需要更新审计解析")
	}
	result := make(map[string]string)
	for _, stmt := range switchStmt.Body.List {
		clause, ok := stmt.(*ast.CaseClause)
		if !ok || len(clause.List) == 0 {
			continue
		}
		fnName := auditFirstCalledName(clause.Body)
		if fnName == "" {
			continue
		}
		for _, expr := range clause.List {
			lit, ok := expr.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				continue
			}
			result[strings.Trim(lit.Value, "\"`")] = fnName
		}
	}
	if len(result) == 0 {
		t.Fatalf("placeExtra 没有解析出任何分派")
	}
	return result
}

// auditFindFunctionBody 返回指定函数的函数体。
func auditFindFunctionBody(t *testing.T, fileName, src, funcName string) *ast.BlockStmt {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, fileName, src, 0)
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", fileName, err)
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != funcName || fn.Body == nil {
			continue
		}
		return fn.Body
	}
	t.Fatalf("%s 里找不到函数 %s", fileName, funcName)
	return nil
}

// auditSingleSwitch 返回函数体第一个语句位置的 switch。
func auditSingleSwitch(t *testing.T, funcName string, body *ast.BlockStmt) *ast.SwitchStmt {
	t.Helper()
	for _, stmt := range body.List {
		if switchStmt, ok := stmt.(*ast.SwitchStmt); ok {
			return switchStmt
		}
	}
	t.Fatalf("%s 的函数体第一个语句不是 switch，需要更新审计解析", funcName)
	return nil
}

// auditFirstCalledName 返回语句列表里第一个 `x.Fn(...)` 调用的 Fn。
func auditFirstCalledName(stmts []ast.Stmt) string {
	for _, stmt := range stmts {
		exprStmt, ok := stmt.(*ast.ExprStmt)
		if !ok {
			continue
		}
		call, ok := exprStmt.X.(*ast.CallExpr)
		if !ok {
			continue
		}
		if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
			return selector.Sel.Name
		}
		if ident, ok := call.Fun.(*ast.Ident); ok {
			return ident.Name
		}
	}
	return ""
}

// auditPlacedFeatureRuntimeFunction 复刻 placePlacedFeatureAt 的字段顺序，
// 返回该 placed_feature 真正会走到的运行时函数名。
func auditPlacedFeatureRuntimeFunction(placed placedFeature, fieldDispatch, extraDispatch map[string]string) string {
	switch {
	case placed.ore != nil:
		return fieldDispatch["ore"]
	case placed.tree != nil:
		return fieldDispatch["tree"]
	case placed.selector != nil:
		return fieldDispatch["selector"]
	case placed.patch != nil:
		return fieldDispatch["patch"]
	case placed.simple != nil:
		return fieldDispatch["simple"]
	case placed.spring != nil:
		return fieldDispatch["spring"]
	case placed.seagrass != nil:
		return fieldDispatch["seagrass"]
	case placed.lake != nil:
		return fieldDispatch["lake"]
	case placed.vegetation != nil:
		return fieldDispatch["vegetation"]
	case placed.pile != nil:
		return fieldDispatch["pile"]
	case placed.disk != nil:
		return fieldDispatch["disk"]
	case placed.bamboo != nil:
		return fieldDispatch["bamboo"]
	case placed.kelp != nil:
		return fieldDispatch["kelp"]
	case placed.multiface != nil:
		return fieldDispatch["multiface"]
	case placed.fossil != nil:
		return fieldDispatch["fossil"]
	case placed.fallenTree != nil:
		return fieldDispatch["fallenTree"]
	case placed.geode != nil:
		return fieldDispatch["geode"]
	case placed.extra != nil:
		return extraDispatch[placed.extra.kind]
	}
	return ""
}

// auditCheckFeatureCoverageEvidence 校验一条结论的 evidence 令牌。
func auditCheckFeatureCoverageEvidence(t *testing.T, entry featureCoverageEntry, runtimeFn string,
	soleKind bool, testBodies map[string]string) {
	t.Helper()
	for _, token := range entry.evidence {
		kind, payload, ok := strings.Cut(token, ":")
		if !ok || payload == "" {
			t.Errorf("%s 的 evidence 令牌格式非法：%q", entry.name, token)
			continue
		}
		switch kind {
		case "test":
			body, ok := testBodies[payload]
			if !ok {
				t.Errorf("%s 引用的测试 %s 不存在", entry.name, payload)
				continue
			}
			if !auditMentionsPlacedFeature(body, entry.name) {
				t.Errorf("%s 引用的测试 %s 没有提到该地物名", entry.name, payload)
			}
		case "family-test":
			body, ok := testBodies[payload]
			if !ok {
				t.Errorf("%s 引用的测试 %s 不存在", entry.name, payload)
				continue
			}
			if !strings.Contains(body, runtimeFn+"(") {
				t.Errorf("%s 引用 %s 作为家族级证据，但该测试没有调用 %s", entry.name, payload, runtimeFn)
			}
			if !soleKind {
				t.Errorf("%s 用 family-test 证据，但同 kind 还有别的被引用地物，证据不足以指向本项",
					entry.name)
			}
		case "official-snapshot":
			if _, err := os.Stat(filepath.FromSlash(payload)); err != nil {
				t.Errorf("%s 引用的官方快照 %s 不可读：%v", entry.name, payload, err)
			}
		case "vancmp-doc":
			if _, err := os.Stat(filepath.Join("..", "..", "..", filepath.FromSlash(payload))); err != nil {
				t.Errorf("%s 引用的 docs 记录 %s 不可读：%v", entry.name, payload, err)
			}
		default:
			t.Errorf("%s 的 evidence 类型 %q 未知", entry.name, kind)
		}
	}
}

// auditMentionsPlacedFeature 判断测试源码里是否出现该 placed_feature 的
// 注册名（允许省略 minecraft: 前缀，仓库测试里两种写法都有）。
func auditMentionsPlacedFeature(body, name string) bool {
	if strings.Contains(body, name) {
		return true
	}
	return strings.Contains(body, strings.TrimPrefix(name, "minecraft:"))
}

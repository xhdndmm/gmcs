//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

func parsePlacementModifier(raw json.RawMessage) (placementModifier, error) {
	var encoded struct {
		Type          string          `json:"type"`
		Count         json.RawMessage `json:"count"`
		Chance        int             `json:"chance"`
		Height        json.RawMessage `json:"height"`
		Heightmap     string          `json:"heightmap"`
		Predicate     json.RawMessage `json:"predicate"`
		MaxWaterDepth int             `json:"max_water_depth"`
		Direction     string          `json:"direction_of_search"`
		MaxSteps      int             `json:"max_steps"`
		Target        json.RawMessage `json:"target_condition"`
		Allowed       json.RawMessage `json:"allowed_search_condition"`
		MinInclusive  *int            `json:"min_inclusive"`
		MaxInclusive  *int            `json:"max_inclusive"`
		XZSpread      json.RawMessage `json:"xz_spread"`
		YSpread       json.RawMessage `json:"y_spread"`
		NoiseToCount  int             `json:"noise_to_count_ratio"`
		NoiseFactor   float64         `json:"noise_factor"`
		NoiseOffset   float64         `json:"noise_offset"`
		NoiseLevel    float64         `json:"noise_level"`
		AboveNoise    int             `json:"above_noise"`
		BelowNoise    int             `json:"below_noise"`
		Positions     [][3]int        `json:"positions"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return placementModifier{}, err
	}
	modifier := placementModifier{kind: qualify(encoded.Type), supported: true}
	switch modifier.kind {
	case "minecraft:count":
		count, err := parseIntProvider(encoded.Count)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		modifier.count = count
	case "minecraft:rarity_filter":
		modifier.chance = encoded.Chance
	case "minecraft:height_range":
		height, err := parseFeatureHeightProvider(encoded.Height)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		modifier.height = height
	case "minecraft:heightmap":
		modifier.heightmap = encoded.Heightmap
	case "minecraft:surface_water_depth_filter":
		modifier.maxWaterDepth = encoded.MaxWaterDepth
	case "minecraft:block_predicate_filter":
		predicate, err := parseBlockPredicate(encoded.Predicate)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		modifier.predicate = predicate
	case "minecraft:in_square", "minecraft:biome":
		// 无参数。
	case "minecraft:environment_scan":
		modifier.direction = encoded.Direction
		modifier.maxSteps = encoded.MaxSteps
		if len(encoded.Target) != 0 {
			target, err := parseBlockPredicate(encoded.Target)
			if err != nil {
				modifier.supported = false
				return modifier, nil
			}
			modifier.predicate = target
		}
		if len(encoded.Allowed) != 0 {
			allowed, err := parseBlockPredicate(encoded.Allowed)
			if err != nil {
				modifier.supported = false
				return modifier, nil
			}
			modifier.allowed = allowed
		}
	case "minecraft:surface_relative_threshold_filter":
		modifier.heightmap = encoded.Heightmap
		modifier.thresholdMin = encoded.MinInclusive
		modifier.thresholdMax = encoded.MaxInclusive
	case "minecraft:noise_based_count":
		modifier.noiseToCountRatio = encoded.NoiseToCount
		modifier.noiseFactor = encoded.NoiseFactor
		modifier.noiseOffset = encoded.NoiseOffset
	case "minecraft:noise_threshold_count":
		modifier.noiseLevel = encoded.NoiseLevel
		modifier.aboveNoise = encoded.AboveNoise
		modifier.belowNoise = encoded.BelowNoise
	case "minecraft:count_on_every_layer":
		count, err := parseIntProvider(encoded.Count)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		modifier.count = count
	case "minecraft:fixed_placement":
		modifier.positions = encoded.Positions
	case "minecraft:random_offset":
		xz, err := parseIntProvider(encoded.XZSpread)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		y, err := parseIntProvider(encoded.YSpread)
		if err != nil {
			modifier.supported = false
			return modifier, nil
		}
		modifier.xzSpread = xz
		modifier.ySpread = y
	default:
		// 未实现 placement 的地物不执行，但保留数据以保持 feature index。
		modifier.supported = false
	}
	return modifier, nil
}

const maxFeatureParseDepth = 64

func parseBlockPredicate(raw json.RawMessage) (*blockPredicate, error) {
	return parseBlockPredicateDepth(raw, 0)
}

func parseBlockPredicateDepth(raw json.RawMessage, depth int) (*blockPredicate, error) {
	if depth > maxFeatureParseDepth {
		return nil, fmt.Errorf("block_predicate 嵌套深度超过上限 %d", maxFeatureParseDepth)
	}
	var encoded struct {
		Type       string            `json:"type"`
		State      json.RawMessage   `json:"state"`
		Tag        string            `json:"tag"`
		Blocks     json.RawMessage   `json:"blocks"`
		Fluids     json.RawMessage   `json:"fluids"`
		Offset     []int             `json:"offset"`
		Predicates []json.RawMessage `json:"predicates"`
		Predicate  json.RawMessage   `json:"predicate"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	predicate := &blockPredicate{kind: qualify(encoded.Type), tag: encoded.Tag}
	if len(encoded.Offset) == 3 {
		predicate.offset = [3]int{encoded.Offset[0], encoded.Offset[1], encoded.Offset[2]}
	}
	for _, child := range encoded.Predicates {
		parsed, err := parseBlockPredicateDepth(child, depth+1)
		if err != nil {
			return nil, err
		}
		predicate.children = append(predicate.children, parsed)
	}
	if len(encoded.Predicate) != 0 {
		child, err := parseBlockPredicateDepth(encoded.Predicate, depth+1)
		if err != nil {
			return nil, err
		}
		predicate.child = child
	}
	var single string
	if err := json.Unmarshal(encoded.Blocks, &single); err == nil {
		predicate.block = single
	} else {
		var many []string
		if err := json.Unmarshal(encoded.Blocks, &many); err == nil {
			predicate.blocks = many
		}
	}
	if len(encoded.State) != 0 {
		state, err := parseFeatureSurfaceBlock(encoded.State)
		if err != nil {
			return nil, err
		}
		predicate.state = state.Name
	}
	if len(encoded.Fluids) != 0 {
		var single string
		if err := json.Unmarshal(encoded.Fluids, &single); err == nil {
			predicate.fluids = []string{single}
		} else {
			var many []string
			if err := json.Unmarshal(encoded.Fluids, &many); err == nil {
				predicate.fluids = many
			}
		}
	}
	return predicate, nil
}

func parseSelectorConfiguration(raw json.RawMessage) (*selectorConfiguration, error) {
	var encoded struct {
		Default  json.RawMessage `json:"default"`
		Features []struct {
			Chance  float32         `json:"chance"`
			Feature json.RawMessage `json:"feature"`
		} `json:"features"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	configuration := &selectorConfiguration{}
	for _, entry := range encoded.Features {
		ref, err := parseFeatureRef(entry.Feature)
		if err != nil {
			return nil, err
		}
		configuration.entries = append(configuration.entries, selectorEntry{chance: entry.Chance, ref: ref})
	}
	if len(encoded.Default) != 0 {
		ref, err := parseFeatureRef(encoded.Default)
		if err != nil {
			return nil, err
		}
		configuration.defaultRef = ref
	}
	return configuration, nil
}

func parseFeatureRef(raw json.RawMessage) (*featureRef, error) {
	var name string
	if err := json.Unmarshal(raw, &name); err == nil {
		return &featureRef{name: qualify(name)}, nil
	}
	var encoded struct {
		Feature   json.RawMessage   `json:"feature"`
		Placement []json.RawMessage `json:"placement"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	ref := &featureRef{}
	var inlineName string
	if err := json.Unmarshal(encoded.Feature, &inlineName); err == nil {
		ref.name = qualify(inlineName)
	} else {
		ref.inline = encoded.Feature
	}
	for _, rawModifier := range encoded.Placement {
		modifier, err := parsePlacementModifier(rawModifier)
		if err != nil {
			return nil, err
		}
		ref.placements = append(ref.placements, modifier)
	}
	return ref, nil
}

func parsePatchConfiguration(raw json.RawMessage) (*patchConfiguration, error) {
	var encoded struct {
		Tries    int             `json:"tries"`
		XZSpread int             `json:"xz_spread"`
		YZSpread int             `json:"y_spread"`
		Feature  json.RawMessage `json:"feature"`
	}

	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	ref, err := parseFeatureRef(encoded.Feature)
	if err != nil {
		return nil, err
	}
	return &patchConfiguration{tries: encoded.Tries, xzSpread: encoded.XZSpread, yzSpread: encoded.YZSpread, feature: ref}, nil
}

func parseSimpleBlockConfiguration(raw json.RawMessage) (*simpleBlockConfiguration, error) {
	var encoded struct {
		ToPlace json.RawMessage `json:"to_place"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	provider, err := parseStateProvider(encoded.ToPlace)
	if err != nil {
		return nil, err
	}
	return &simpleBlockConfiguration{provider: provider}, nil
}

func parseStateProvider(raw json.RawMessage) (stateProvider, error) {
	return parseStateProviderDepth(raw, 0)
}

func parseStateProviderDepth(raw json.RawMessage, depth int) (stateProvider, error) {
	if depth > maxFeatureParseDepth {
		return stateProvider{}, fmt.Errorf("state_provider 嵌套深度超过上限 %d", maxFeatureParseDepth)
	}
	var encoded struct {
		Type     string          `json:"type"`
		State    json.RawMessage `json:"state"`
		Source   json.RawMessage `json:"source"`
		Property string          `json:"property"`
		Values   json.RawMessage `json:"values"`
		Entries  []struct {
			Data   json.RawMessage `json:"data"`
			Weight int             `json:"weight"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return stateProvider{}, err
	}
	var provider stateProvider
	kind := qualify(encoded.Type)
	switch kind {
	case "minecraft:simple_state_provider":
		state, err := parseFeatureSurfaceBlock(encoded.State)
		if err != nil {
			return stateProvider{}, err
		}
		provider.kind = "minecraft:simple_state_provider"
		provider.entries = []weightedState{{state: state, weight: 1}}
	case "minecraft:rotated_block_provider":
		state, err := parseFeatureSurfaceBlock(encoded.State)
		if err != nil {
			return stateProvider{}, err
		}
		provider.kind = "minecraft:rotated_block_provider"
		provider.entries = []weightedState{{state: state, weight: 1}}
	case "minecraft:weighted_state_provider":
		provider.kind = "minecraft:weighted_state_provider"
		provider.entries = make([]weightedState, 0, len(encoded.Entries))
		for _, entry := range encoded.Entries {
			state, err := parseFeatureSurfaceBlock(entry.Data)
			if err != nil {
				return stateProvider{}, err
			}
			provider.entries = append(provider.entries, weightedState{state: state, weight: entry.Weight})
		}
	case "minecraft:randomized_int_state_provider":
		source, err := parseStateProviderDepth(encoded.Source, depth+1)
		if err != nil {
			return stateProvider{}, err
		}
		values, err := parseIntProvider(encoded.Values)
		if err != nil {
			return stateProvider{}, err
		}
		provider = source
		provider.randomizedProperty = encoded.Property
		provider.randomizedValues = &values
	case "minecraft:noise_provider", "minecraft:dual_noise_provider":
		var noiseEncoded struct {
			Seed  int64 `json:"seed"`
			Noise struct {
				FirstOctave int       `json:"firstOctave"`
				Amplitudes  []float64 `json:"amplitudes"`
			} `json:"noise"`
			Scale     float32           `json:"scale"`
			States    []json.RawMessage `json:"states"`
			SlowNoise struct {
				FirstOctave int       `json:"firstOctave"`
				Amplitudes  []float64 `json:"amplitudes"`
			} `json:"slow_noise"`
			SlowScale float32         `json:"slow_scale"`
			Variety   json.RawMessage `json:"variety"`
		}
		if err := json.Unmarshal(raw, &noiseEncoded); err != nil {
			return stateProvider{}, err
		}
		provider.kind = kind
		provider.noiseScale = noiseEncoded.Scale
		provider.noise = NewNormalNoiseLegacySource(
			newLegacyRandom(noiseEncoded.Seed),
			noiseEncoded.Noise.FirstOctave,
			noiseEncoded.Noise.Amplitudes,
		)
		for _, rawState := range noiseEncoded.States {
			state, err := parseFeatureSurfaceBlock(rawState)
			if err != nil {
				return stateProvider{}, err
			}
			provider.entries = append(provider.entries, weightedState{state: state, weight: 1})
		}
		if provider.kind == "minecraft:dual_noise_provider" {
			provider.slowScale = noiseEncoded.SlowScale
			provider.varietyMin, provider.varietyMax = parseNoiseVarietyRange(noiseEncoded.Variety)
			provider.slowNoise = NewNormalNoiseLegacySource(
				newLegacyRandom(noiseEncoded.Seed),
				noiseEncoded.SlowNoise.FirstOctave,
				noiseEncoded.SlowNoise.Amplitudes,
			)
		}
	case "minecraft:noise_threshold_provider":
		var noiseEncoded struct {
			Seed  int64 `json:"seed"`
			Noise struct {
				FirstOctave int       `json:"firstOctave"`
				Amplitudes  []float64 `json:"amplitudes"`
			} `json:"noise"`
			Scale        float32           `json:"scale"`
			Threshold    float32           `json:"threshold"`
			HighChance   float32           `json:"high_chance"`
			DefaultState json.RawMessage   `json:"default_state"`
			LowStates    []json.RawMessage `json:"low_states"`
			HighStates   []json.RawMessage `json:"high_states"`
		}
		if err := json.Unmarshal(raw, &noiseEncoded); err != nil {
			return stateProvider{}, err
		}
		provider.kind = "minecraft:noise_threshold_provider"
		provider.noiseScale = noiseEncoded.Scale
		provider.noiseThreshold = noiseEncoded.Threshold
		provider.highChance = noiseEncoded.HighChance
		provider.noise = NewNormalNoiseLegacySource(
			newLegacyRandom(noiseEncoded.Seed),
			noiseEncoded.Noise.FirstOctave,
			noiseEncoded.Noise.Amplitudes,
		)
		var err error
		provider.defaultState, err = parseFeatureSurfaceBlock(noiseEncoded.DefaultState)
		if err != nil {
			return stateProvider{}, err
		}
		for _, rawState := range noiseEncoded.LowStates {
			state, err := parseFeatureSurfaceBlock(rawState)
			if err != nil {
				return stateProvider{}, err
			}
			provider.lowStates = append(provider.lowStates, state)
		}
		for _, rawState := range noiseEncoded.HighStates {
			state, err := parseFeatureSurfaceBlock(rawState)
			if err != nil {
				return stateProvider{}, err
			}
			provider.highStates = append(provider.highStates, state)
		}
	default:
		return stateProvider{}, fmt.Errorf("不支持的 state provider %q", encoded.Type)
	}
	return provider, nil
}

// parseNoiseVarietyRange 解析原版 InclusiveRange codec：对象 {min_inclusive,
// max_inclusive}、二元数组 [min,max] 或整数简写。缺失时返回原版范围 1..1。
func parseNoiseVarietyRange(raw json.RawMessage) (int, int) {
	if len(raw) == 0 {
		return 1, 1
	}
	var pair []int
	if json.Unmarshal(raw, &pair) == nil && len(pair) == 2 {
		return pair[0], pair[1]
	}
	var object struct {
		Min int `json:"min_inclusive"`
		Max int `json:"max_inclusive"`
	}
	if json.Unmarshal(raw, &object) == nil && (object.Min != 0 || object.Max != 0) {
		return object.Min, object.Max
	}
	var single int
	if json.Unmarshal(raw, &single) == nil {
		return single, single
	}
	return 1, 1
}

func parseFallenTreeConfiguration(raw json.RawMessage) (*fallenTreeConfiguration, error) {
	var encoded struct {
		TrunkProvider struct {
			State   json.RawMessage `json:"state"`
			Entries []struct {
				Data json.RawMessage `json:"data"`
			} `json:"entries"`
		} `json:"trunk_provider"`
		LogLength       json.RawMessage   `json:"log_length"`
		StumpDecorators []json.RawMessage `json:"stump_decorators"`
		LogDecorators   []json.RawMessage `json:"log_decorators"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	trunk, err := parseProviderFirstState(encoded.TrunkProvider.State, encoded.TrunkProvider.Entries)
	if err != nil {
		return nil, err
	}
	length, err := parseIntProvider(encoded.LogLength)
	if err != nil {
		return nil, err
	}
	return &fallenTreeConfiguration{
		trunk:           trunk,
		length:          length,
		stumpDecorators: parseTreeDecoratorList(encoded.StumpDecorators),
		logDecorators:   parseTreeDecoratorList(encoded.LogDecorators),
	}, nil
}

// parseTreeDecoratorList 解析倒木/树的装饰器列表。字段与树配置的
// decorators 相同；遇到未知/损坏条目时忽略该条，不影响倒木主体。
func parseTreeDecoratorList(raws []json.RawMessage) []treeDecorator {
	out := make([]treeDecorator, 0, len(raws))
	for _, raw := range raws {
		var encoded struct {
			Type                string          `json:"type"`
			Probability         float32         `json:"probability"`
			Tries               int             `json:"tries"`
			Radius              int             `json:"radius"`
			Height              int             `json:"height"`
			GroundProbability   float32         `json:"ground_probability"`
			LeavesProbability   float32         `json:"leaves_probability"`
			TrunkProbability    float32         `json:"trunk_probability"`
			BlockStateProvider  json.RawMessage `json:"block_state_provider"`
			BlockProvider       json.RawMessage `json:"block_provider"`
			Provider            json.RawMessage `json:"provider"`
			Directions          []string        `json:"directions"`
			ExclusionRadiusXZ   int             `json:"exclusion_radius_xz"`
			ExclusionRadiusY    int             `json:"exclusion_radius_y"`
			RequiredEmptyBlocks int             `json:"required_empty_blocks"`
		}
		if json.Unmarshal(raw, &encoded) != nil || encoded.Type == "" {
			continue
		}
		decorator := treeDecorator{
			kind:                qualify(encoded.Type),
			probability:         encoded.Probability,
			tries:               encoded.Tries,
			radius:              encoded.Radius,
			height:              encoded.Height,
			groundProbability:   encoded.GroundProbability,
			leavesProbability:   encoded.LeavesProbability,
			trunkProbability:    encoded.TrunkProbability,
			directions:          encoded.Directions,
			exclusionRadiusXZ:   encoded.ExclusionRadiusXZ,
			exclusionRadiusY:    encoded.ExclusionRadiusY,
			requiredEmptyBlocks: encoded.RequiredEmptyBlocks,
		}
		providerRaw := encoded.BlockStateProvider
		if len(providerRaw) == 0 {
			providerRaw = encoded.BlockProvider
		}
		if len(providerRaw) == 0 {
			providerRaw = encoded.Provider
		}
		if len(providerRaw) != 0 {
			if provider, err := parseStateProvider(providerRaw); err == nil {
				decorator.provider = &provider
			}
		}
		out = append(out, decorator)
	}
	return out
}

func parseFossilConfiguration(raw json.RawMessage) (*fossilConfiguration, error) {
	var encoded struct {
		FossilStructures  []string `json:"fossil_structures"`
		OverlayStructures []string `json:"overlay_structures"`
		FossilProcessors  string   `json:"fossil_processors"`
		OverlayProcessors string   `json:"overlay_processors"`
		MaxEmptyCorners   int      `json:"max_empty_corners_allowed"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	if len(encoded.FossilStructures) == 0 {
		return nil, fmt.Errorf("化石配置缺少 fossil_structures")
	}
	return &fossilConfiguration{
		fossilStructures:  encoded.FossilStructures,
		overlayStructures: encoded.OverlayStructures,
		fossilProcessors:  qualify(encoded.FossilProcessors),
		overlayProcessors: qualify(encoded.OverlayProcessors),
		maxEmptyCorners:   encoded.MaxEmptyCorners,
	}, nil
}

func parseMultifaceConfiguration(raw json.RawMessage) (*multifaceConfiguration, error) {
	var encoded struct {
		Block             string   `json:"block"`
		CanBePlacedOn     []string `json:"can_be_placed_on"`
		Ceiling           bool     `json:"can_place_on_ceiling"`
		Floor             bool     `json:"can_place_on_floor"`
		Wall              bool     `json:"can_place_on_wall"`
		ChanceOfSpreading float32  `json:"chance_of_spreading"`
		SearchRange       int      `json:"search_range"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(encoded.CanBePlacedOn))
	for _, name := range encoded.CanBePlacedOn {
		allowed[qualify(name)] = struct{}{}
	}
	return &multifaceConfiguration{
		block:             qualify(encoded.Block),
		canBePlacedOn:     allowed,
		ceiling:           encoded.Ceiling,
		floor:             encoded.Floor,
		wall:              encoded.Wall,
		chanceOfSpreading: encoded.ChanceOfSpreading,
		searchRange:       encoded.SearchRange,
	}, nil
}

func parseBambooConfiguration(raw json.RawMessage) (*bambooConfiguration, error) {
	var encoded struct {
		Probability float32 `json:"probability"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	return &bambooConfiguration{probability: encoded.Probability}, nil
}

func parseDiskConfiguration(raw json.RawMessage) (*diskConfiguration, error) {
	var encoded struct {
		StateProvider json.RawMessage `json:"state_provider"`
		Target        json.RawMessage `json:"target"`
		Radius        json.RawMessage `json:"radius"`
		HalfHeight    int             `json:"half_height"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	fallback, rules, err := parseRuleBasedStateProvider(encoded.StateProvider)
	if err != nil {
		return nil, err
	}
	target, err := parseBlockPredicate(encoded.Target)
	if err != nil {
		return nil, err
	}
	radius, err := parseIntProvider(encoded.Radius)
	if err != nil {
		return nil, err
	}
	return &diskConfiguration{fallback: fallback, rules: rules, target: target, radius: radius, halfHeight: encoded.HalfHeight}, nil
}

func parseRuleBasedStateProvider(raw json.RawMessage) (stateProvider, []diskRule, error) {
	var encoded struct {
		Fallback json.RawMessage `json:"fallback"`
		Rules    []struct {
			IfTrue json.RawMessage `json:"if_true"`
			Then   json.RawMessage `json:"then"`
		} `json:"rules"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return stateProvider{}, nil, err
	}
	fallback, err := parseStateProvider(encoded.Fallback)
	if err != nil {
		return stateProvider{}, nil, err
	}
	rules := make([]diskRule, 0, len(encoded.Rules))
	for _, entry := range encoded.Rules {
		predicate, err := parseBlockPredicate(entry.IfTrue)
		if err != nil {
			return stateProvider{}, nil, err
		}
		state, err := parseStateProvider(entry.Then)
		if err != nil {
			return stateProvider{}, nil, err
		}
		rules = append(rules, diskRule{predicate: predicate, state: state})
	}
	return fallback, rules, nil
}

func parsePileConfiguration(raw json.RawMessage) (*pileConfiguration, error) {
	var encoded struct {
		StateProvider json.RawMessage `json:"state_provider"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	provider, err := parseStateProvider(encoded.StateProvider)
	if err != nil {
		return nil, err
	}
	return &pileConfiguration{provider: provider}, nil
}

func parseVegetationPatchConfiguration(raw json.RawMessage) (*vegetationPatchConfiguration, error) {
	var encoded struct {
		Replaceable       string          `json:"replaceable"`
		GroundState       json.RawMessage `json:"ground_state"`
		VegetationFeature json.RawMessage `json:"vegetation_feature"`
		Surface           string          `json:"surface"`
		Depth             json.RawMessage `json:"depth"`
		ExtraBottom       float32         `json:"extra_bottom_block_chance"`
		VerticalRange     int             `json:"vertical_range"`
		VegetationChance  float32         `json:"vegetation_chance"`
		Radius            json.RawMessage `json:"xz_radius"`
		ExtraEdge         float32         `json:"extra_edge_column_chance"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	ground, err := parseStateProvider(encoded.GroundState)
	if err != nil {
		return nil, err
	}
	vegetation, err := parseFeatureRef(encoded.VegetationFeature)
	if err != nil {
		return nil, err
	}
	depth, err := parseIntProvider(encoded.Depth)
	if err != nil {
		return nil, err
	}
	radius, err := parseIntProvider(encoded.Radius)
	if err != nil {
		return nil, err
	}
	return &vegetationPatchConfiguration{
		replaceable:       qualify(encoded.Replaceable),
		ground:            ground,
		vegetation:        vegetation,
		surface:           encoded.Surface,
		depth:             depth,
		extraBottomChance: encoded.ExtraBottom,
		verticalRange:     encoded.VerticalRange,
		vegetationChance:  encoded.VegetationChance,
		radius:            radius,
		extraEdgeChance:   encoded.ExtraEdge,
	}, nil
}

func parseLakeConfiguration(raw json.RawMessage) (*lakeConfiguration, error) {
	var encoded struct {
		Fluid   json.RawMessage `json:"fluid"`
		Barrier json.RawMessage `json:"barrier"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	fluid, err := parseStateProvider(encoded.Fluid)
	if err != nil {
		return nil, err
	}
	barrier, err := parseStateProvider(encoded.Barrier)
	if err != nil {
		return nil, err
	}
	return &lakeConfiguration{fluid: fluid, barrier: barrier}, nil
}

func parseSeagrassConfiguration(raw json.RawMessage) (*seagrassConfiguration, error) {
	var encoded struct {
		Probability float32 `json:"probability"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	return &seagrassConfiguration{probability: encoded.Probability}, nil
}

func parseSpringConfiguration(raw json.RawMessage) (*springConfiguration, error) {
	var encoded struct {
		State              json.RawMessage `json:"state"`
		RequiresBlockBelow bool            `json:"requires_block_below"`
		RockCount          int             `json:"rock_count"`
		HoleCount          int             `json:"hole_count"`
		ValidBlocks        json.RawMessage `json:"valid_blocks"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	state, err := parseFeatureSurfaceBlock(encoded.State)
	if err != nil {
		return nil, err
	}
	valid := map[string]struct{}{}
	var names []string
	if err := json.Unmarshal(encoded.ValidBlocks, &names); err == nil {
		for _, name := range names {
			valid[qualify(name)] = struct{}{}
		}
	} else {
		var single string
		if err := json.Unmarshal(encoded.ValidBlocks, &single); err != nil {
			return nil, err
		}
		single = qualify(single)
		if strings.HasPrefix(single, "#") {
			valid[single] = struct{}{}
		} else {
			// spring_nether_closed/open 的 valid_blocks 是单个方块名，
			// 不是标签；此前统一加 # 导致所有邻居都不匹配。
			valid[single] = struct{}{}
		}
	}
	return &springConfiguration{state: state, requiresBelow: encoded.RequiresBlockBelow, rockCount: encoded.RockCount, holeCount: encoded.HoleCount, validBlocks: valid}, nil
}

func parseTreeConfiguration(raw json.RawMessage) (*treeConfiguration, error) {
	var encoded struct {
		TrunkProvider   json.RawMessage `json:"trunk_provider"`
		FoliageProvider json.RawMessage `json:"foliage_provider"`
		DirtProvider    json.RawMessage `json:"dirt_provider"`
		IgnoreVines     bool            `json:"ignore_vines"`
		ForceDirt       bool            `json:"force_dirt"`
		TrunkPlacer     struct {
			Type               string          `json:"type"`
			BaseHeight         int             `json:"base_height"`
			HeightRandA        int             `json:"height_rand_a"`
			HeightRandB        int             `json:"height_rand_b"`
			ExtraBranchSteps   json.RawMessage `json:"extra_branch_steps"`
			ExtraBranchLength  json.RawMessage `json:"extra_branch_length"`
			BranchProbability  float32         `json:"place_branch_per_log_probability"`
			BranchCount        json.RawMessage `json:"branch_count"`
			BranchHorizontal   json.RawMessage `json:"branch_horizontal_length"`
			BranchStartTop     json.RawMessage `json:"branch_start_offset_from_top"`
			BranchSecondStart  json.RawMessage `json:"second_branch_start_offset_from_top"`
			BranchEndTop       json.RawMessage `json:"branch_end_offset_from_top"`
			MinHeightForLeaves int             `json:"min_height_for_leaves"`
			BendLength         json.RawMessage `json:"bend_length"`
			CanGrowThrough     json.RawMessage `json:"can_grow_through"`
		} `json:"trunk_placer"`
		RootPlacer  json.RawMessage `json:"root_placer"`
		MinimumSize struct {
			Type             string `json:"type"`
			Limit            int    `json:"limit"`
			UpperLimit       int    `json:"upper_limit"`
			LowerSize        int    `json:"lower_size"`
			MiddleSize       int    `json:"middle_size"`
			UpperSize        int    `json:"upper_size"`
			MinClippedHeight *int   `json:"min_clipped_height"`
		} `json:"minimum_size"`
		Decorators []struct {
			Type                string          `json:"type"`
			Probability         float32         `json:"probability"`
			Tries               int             `json:"tries"`
			Radius              int             `json:"radius"`
			Height              int             `json:"height"`
			GroundProbability   float32         `json:"ground_probability"`
			LeavesProbability   float32         `json:"leaves_probability"`
			TrunkProbability    float32         `json:"trunk_probability"`
			BlockStateProvider  json.RawMessage `json:"block_state_provider"`
			BlockProvider       json.RawMessage `json:"block_provider"`
			Provider            json.RawMessage `json:"provider"`
			Directions          []string        `json:"directions"`
			ExclusionRadiusXZ   int             `json:"exclusion_radius_xz"`
			ExclusionRadiusY    int             `json:"exclusion_radius_y"`
			RequiredEmptyBlocks int             `json:"required_empty_blocks"`
		} `json:"decorators"`
		FoliagePlacer struct {
			Type                   string          `json:"type"`
			Radius                 json.RawMessage `json:"radius"`
			Height                 json.RawMessage `json:"height"`
			Offset                 json.RawMessage `json:"offset"`
			TrunkHeight            json.RawMessage `json:"trunk_height"`
			CrownHeight            json.RawMessage `json:"crown_height"`
			FoliageHeight          json.RawMessage `json:"foliage_height"`
			LeafPlacementAttempts  int             `json:"leaf_placement_attempts"`
			WideBottomLayerHole    float32         `json:"wide_bottom_layer_hole_chance"`
			CornerHole             float32         `json:"corner_hole_chance"`
			HangingLeaves          float32         `json:"hanging_leaves_chance"`
			HangingLeavesExtension float32         `json:"hanging_leaves_extension_chance"`
		} `json:"foliage_placer"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, nil
	}
	foliageType := qualify(encoded.FoliagePlacer.Type)
	trunkType := qualify(encoded.TrunkPlacer.Type)
	knownTrunk := trunkType == "minecraft:straight_trunk_placer" ||
		trunkType == "minecraft:dark_oak_trunk_placer" ||
		trunkType == "minecraft:forking_trunk_placer" ||
		trunkType == "minecraft:fancy_trunk_placer" ||
		trunkType == "minecraft:giant_trunk_placer" ||
		trunkType == "minecraft:mega_jungle_trunk_placer" ||
		trunkType == "minecraft:bending_trunk_placer" ||
		trunkType == "minecraft:upwards_branching_trunk_placer" ||
		trunkType == "minecraft:cherry_trunk_placer"
	if !knownTrunk || !strings.HasSuffix(foliageType, "_foliage_placer") {
		return nil, nil
	}
	trunkProvider, err := parseStateProvider(encoded.TrunkProvider)
	if err != nil {
		return nil, err
	}
	foliageProvider, err := parseStateProvider(encoded.FoliageProvider)
	if err != nil {
		return nil, err
	}
	dirtProvider, dirtErr := parseStateProvider(encoded.DirtProvider)
	if dirtErr != nil {
		dirtProvider = stateProvider{kind: "minecraft:simple_state_provider", entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:dirt"}, weight: 1}}}
	}
	trunk := stateProviderFirstState(trunkProvider)
	leaves := stateProviderFirstState(foliageProvider)
	dirt := stateProviderFirstState(dirtProvider)
	radius, err := parseIntProvider(encoded.FoliagePlacer.Radius)
	if err != nil {
		return nil, nil
	}
	var foliageHeight int
	var foliageHeightRandom intProvider
	if len(encoded.FoliagePlacer.Height) != 0 {
		if err := json.Unmarshal(encoded.FoliagePlacer.Height, &foliageHeight); err != nil {
			provider, providerErr := parseIntProvider(encoded.FoliagePlacer.Height)
			if providerErr != nil {
				return nil, nil
			}
			foliageHeightRandom = provider
		}
	}
	offset, err := parseOptionalIntProvider(encoded.FoliagePlacer.Offset, 0)
	if err != nil {
		return nil, nil
	}
	trunkHeight, err := parseOptionalIntProvider(encoded.FoliagePlacer.TrunkHeight, 0)
	if err != nil {
		return nil, nil
	}
	crownHeight, _ := parseOptionalIntProvider(encoded.FoliagePlacer.CrownHeight, 0)
	randomSpreadHeight, _ := parseOptionalIntProvider(encoded.FoliagePlacer.FoliageHeight, 0)
	branchStart, _ := parseOptionalIntProvider(encoded.TrunkPlacer.BranchStartTop, 0)
	branchSecond, _ := parseOptionalIntProvider(encoded.TrunkPlacer.BranchSecondStart, 0)
	branchEnd, _ := parseOptionalIntProvider(encoded.TrunkPlacer.BranchEndTop, 0)
	bendLength, _ := parseOptionalIntProvider(encoded.TrunkPlacer.BendLength, 0)
	if trunkType == "minecraft:cherry_trunk_placer" && len(encoded.TrunkPlacer.BranchSecondStart) == 0 {
		// 原版 CherryTrunkPlacer 的第二分支起点 = UniformInt.of(min, max-1)。
		// 旧实现误判 branchSecond.kind == ""：parseOptionalIntProvider 对缺省字段
		// 返回 kind=constant 而非空串，导致永远不派生，第二分支起点恒为 0 且
		// 少消耗一次随机数，樱桃树枝干与树冠大面积错位。
		branchSecond = branchStart
		if branchSecond.kind == "minecraft:uniform" && branchSecond.maximum > branchSecond.minimum {
			branchSecond.maximum--
		}
	}
	decorators := make([]treeDecorator, 0, len(encoded.Decorators))
	for _, rawDecorator := range encoded.Decorators {
		decorator := treeDecorator{
			kind:                qualify(rawDecorator.Type),
			probability:         rawDecorator.Probability,
			tries:               rawDecorator.Tries,
			radius:              rawDecorator.Radius,
			height:              rawDecorator.Height,
			groundProbability:   rawDecorator.GroundProbability,
			leavesProbability:   rawDecorator.LeavesProbability,
			trunkProbability:    rawDecorator.TrunkProbability,
			directions:          rawDecorator.Directions,
			exclusionRadiusXZ:   rawDecorator.ExclusionRadiusXZ,
			exclusionRadiusY:    rawDecorator.ExclusionRadiusY,
			requiredEmptyBlocks: rawDecorator.RequiredEmptyBlocks,
		}
		providerRaw := rawDecorator.BlockStateProvider
		if len(providerRaw) == 0 {
			providerRaw = rawDecorator.BlockProvider
		}
		if len(providerRaw) == 0 {
			providerRaw = rawDecorator.Provider
		}
		if len(providerRaw) != 0 {
			if provider, providerErr := parseStateProvider(providerRaw); providerErr == nil {
				decorator.provider = &provider
			}
		}
		decorators = append(decorators, decorator)
	}
	trunkGrowTag, trunkGrowList := parseBlockHolderSet(encoded.TrunkPlacer.CanGrowThrough)
	rootPlacer := parseMangroveRootPlacer(encoded.RootPlacer)
	return &treeConfiguration{
		trunk:                     trunk,
		leaves:                    leaves,
		trunkProvider:             trunkProvider,
		hasTrunkProvider:          true,
		foliageProvider:           foliageProvider,
		hasFoliageProvider:        true,
		dirtProvider:              dirtProvider,
		hasDirtProvider:           true,
		dirt:                      dirt,
		hasDirt:                   true,
		ignoreVines:               encoded.IgnoreVines,
		forceDirt:                 encoded.ForceDirt,
		minClippedHeightSet:       encoded.MinimumSize.MinClippedHeight != nil,
		baseHeight:                encoded.TrunkPlacer.BaseHeight,
		heightRandA:               encoded.TrunkPlacer.HeightRandA,
		heightRandB:               encoded.TrunkPlacer.HeightRandB,
		foliageType:               foliageType,
		foliageRadius:             radius,
		foliageOffset:             offset,
		foliageHeight:             foliageHeight,
		foliageTrunkHeight:        trunkHeight,
		trunkType:                 trunkType,
		twoLayers:                 encoded.MinimumSize.Type == "minecraft:two_layers_feature_size",
		threeLayers:               encoded.MinimumSize.Type == "minecraft:three_layers_feature_size",
		minimumSizeLimit:          encoded.MinimumSize.Limit,
		minimumLower:              encoded.MinimumSize.LowerSize,
		minimumMiddle:             encoded.MinimumSize.MiddleSize,
		minimumUpper:              encoded.MinimumSize.UpperSize,
		minimumUpperLimit:         encoded.MinimumSize.UpperLimit,
		minimumThreeLayers:        encoded.MinimumSize.Type == "minecraft:three_layers_feature_size",
		minClippedHeight:          intValueOrZero(encoded.MinimumSize.MinClippedHeight),
		extraBranchSteps:          parseOptionalIntProviderOrZero(encoded.TrunkPlacer.ExtraBranchSteps),
		extraBranchLength:         parseOptionalIntProviderOrZero(encoded.TrunkPlacer.ExtraBranchLength),
		branchProbability:         encoded.TrunkPlacer.BranchProbability,
		branchCount:               parseOptionalIntProviderOrZero(encoded.TrunkPlacer.BranchCount),
		branchHorizontal:          parseOptionalIntProviderOrZero(encoded.TrunkPlacer.BranchHorizontal),
		branchStartProvider:       branchStart,
		branchSecondStartProvider: branchSecond,
		branchEndProvider:         branchEnd,
		branchStartTop:            branchStart.constant,
		branchEndTop:              branchEnd.constant,
		minHeightForLeaves:        encoded.TrunkPlacer.MinHeightForLeaves,
		bendLength:                bendLength,
		crownHeight:               crownHeight,
		foliageHeightRandom:       foliageHeightRandom,
		randomSpreadHeight:        randomSpreadHeight,
		leafPlacementAttempts:     encoded.FoliagePlacer.LeafPlacementAttempts,
		cherryWideBottom:          encoded.FoliagePlacer.WideBottomLayerHole,
		cherryCorner:              encoded.FoliagePlacer.CornerHole,
		cherryHanging:             encoded.FoliagePlacer.HangingLeaves,
		cherryHangingExt:          encoded.FoliagePlacer.HangingLeavesExtension,
		trunkCanGrowThroughTag:    trunkGrowTag,
		trunkCanGrowThroughList:   trunkGrowList,
		rootPlacer:                rootPlacer,
		decorators:                decorators,
	}, nil
}

func parseBlockHolderSet(raw json.RawMessage) (tag string, list []string) {
	if len(raw) == 0 {
		return "", nil
	}
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		if strings.HasPrefix(single, "#") {
			return qualify(strings.TrimPrefix(single, "#")), nil
		}
		if single != "" {
			return "", []string{qualify(single)}
		}
		return "", nil
	}
	var items []string
	if err := json.Unmarshal(raw, &items); err == nil {
		list = make([]string, 0, len(items))
		for _, item := range items {
			if item != "" {
				list = append(list, qualify(item))
			}
		}
	}
	return "", list
}

func parseMangroveRootPlacer(raw json.RawMessage) *mangroveRootConfiguration {
	if len(raw) == 0 {
		return nil
	}
	var encoded struct {
		Type               string          `json:"type"`
		TrunkOffsetY       json.RawMessage `json:"trunk_offset_y"`
		RootProvider       json.RawMessage `json:"root_provider"`
		AboveRootPlacement *struct {
			Chance   float32         `json:"above_root_placement_chance"`
			Provider json.RawMessage `json:"above_root_provider"`
		} `json:"above_root_placement"`
		MangroveRootPlacement struct {
			CanGrowThrough     json.RawMessage `json:"can_grow_through"`
			MaxRootLength      int             `json:"max_root_length"`
			MaxRootWidth       int             `json:"max_root_width"`
			MuddyRootsIn       json.RawMessage `json:"muddy_roots_in"`
			MuddyRootsProvider json.RawMessage `json:"muddy_roots_provider"`
			RandomSkewChance   float32         `json:"random_skew_chance"`
		} `json:"mangrove_root_placement"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil
	}
	if qualify(encoded.Type) != "minecraft:mangrove_root_placer" {
		return nil
	}
	trunkOffset, err := parseOptionalIntProvider(encoded.TrunkOffsetY, 0)
	if err != nil {
		return nil
	}
	rootProv, err := parseStateProvider(encoded.RootProvider)
	if err != nil {
		return nil
	}
	muddyProv, _ := parseStateProvider(encoded.MangroveRootPlacement.MuddyRootsProvider)
	growTag, growList := parseBlockHolderSet(encoded.MangroveRootPlacement.CanGrowThrough)
	muddyTag, muddyList := parseBlockHolderSet(encoded.MangroveRootPlacement.MuddyRootsIn)
	cfg := &mangroveRootConfiguration{
		trunkOffsetY:       trunkOffset,
		rootProvider:       rootProv,
		canGrowThroughTag:  growTag,
		canGrowThroughList: growList,
		maxRootLength:      encoded.MangroveRootPlacement.MaxRootLength,
		maxRootWidth:       encoded.MangroveRootPlacement.MaxRootWidth,
		muddyRootsInTag:    muddyTag,
		muddyRootsInList:   muddyList,
		muddyRootsProvider: muddyProv,
		randomSkewChance:   encoded.MangroveRootPlacement.RandomSkewChance,
	}
	if encoded.AboveRootPlacement != nil {
		if aboveProv, aboveErr := parseStateProvider(encoded.AboveRootPlacement.Provider); aboveErr == nil {
			cfg.hasAboveRoot = true
			cfg.aboveRootChance = encoded.AboveRootPlacement.Chance
			cfg.aboveRootProvider = aboveProv
		}
	}
	return cfg
}

func parseOptionalIntProviderOrZero(raw json.RawMessage) intProvider {
	provider, err := parseOptionalIntProvider(raw, 0)
	if err != nil {
		return intProvider{kind: "constant"}
	}
	return provider
}

func intValueOrZero(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func stateProviderFirstState(provider stateProvider) SurfaceBlock {
	if len(provider.entries) > 0 {
		return provider.entries[0].state
	}
	if provider.defaultState.Name != "" {
		return provider.defaultState
	}
	return SurfaceBlock{}
}

func parseProviderFirstState(state json.RawMessage, entries []struct {
	Data json.RawMessage `json:"data"`
}) (SurfaceBlock, error) {
	if len(state) != 0 {
		return parseFeatureSurfaceBlock(state)
	}
	if len(entries) == 0 {
		return SurfaceBlock{}, fmt.Errorf("state provider 没有 state/entries")
	}
	return parseFeatureSurfaceBlock(entries[0].Data)
}

func parseOptionalIntProvider(raw json.RawMessage, fallback int) (intProvider, error) {
	if len(raw) == 0 {
		return intProvider{kind: "constant", constant: fallback}, nil
	}
	return parseIntProvider(raw)
}

var (
	minInclusiveBytes = []byte(`"min_inclusive"`)
	maxInclusiveBytes = []byte(`"max_inclusive"`)
)

func parseIntProvider(raw json.RawMessage) (intProvider, error) {
	return parseIntProviderDepth(raw, 0)
}

func parseIntProviderDepth(raw json.RawMessage, depth int) (intProvider, error) {
	if depth > maxFeatureParseDepth {
		return intProvider{}, fmt.Errorf("int_provider 嵌套深度超过上限 %d", maxFeatureParseDepth)
	}
	var constant int
	if err := json.Unmarshal(raw, &constant); err == nil {
		return intProvider{kind: "constant", constant: constant}, nil
	}
	var encoded struct {
		Type         string          `json:"type"`
		Minimum      int             `json:"min_inclusive"`
		Maximum      int             `json:"max_inclusive"`
		Source       json.RawMessage `json:"source"`
		Mean         float32         `json:"mean"`
		Deviation    float32         `json:"deviation"`
		Inner        int             `json:"inner"`
		Distribution []struct {
			Data   json.RawMessage `json:"data"`
			Weight int             `json:"weight"`
		} `json:"distribution"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return intProvider{}, err
	}
	if encoded.Type == "" && bytes.Contains(raw, minInclusiveBytes) && bytes.Contains(raw, maxInclusiveBytes) {
		// 原版 UniformInt（ccn）codec 直接编码 min_inclusive/max_inclusive，
		// 不带 type（如 CherryTrunkPlacer 的 branch_start_offset_from_top）。
		encoded.Type = "minecraft:uniform"
	}
	switch qualify(encoded.Type) {
	case "minecraft:uniform":
		return intProvider{kind: "minecraft:uniform", minimum: encoded.Minimum, maximum: encoded.Maximum}, nil
	case "minecraft:clamped":
		source, err := parseIntProviderDepth(encoded.Source, depth+1)
		if err != nil {
			return intProvider{}, err
		}
		return intProvider{kind: "minecraft:clamped", minimum: encoded.Minimum, maximum: encoded.Maximum, source: &source}, nil
	case "minecraft:biased_to_bottom":
		return intProvider{kind: "minecraft:biased_to_bottom", minimum: encoded.Minimum, maximum: encoded.Maximum}, nil
	case "minecraft:very_biased_to_bottom":
		return intProvider{kind: "minecraft:very_biased_to_bottom", minimum: encoded.Minimum, maximum: encoded.Maximum, inner: encoded.Inner}, nil
	case "minecraft:clamped_normal":
		return intProvider{kind: "minecraft:clamped_normal", minimum: encoded.Minimum, maximum: encoded.Maximum, mean: encoded.Mean, deviation: encoded.Deviation}, nil
	case "minecraft:weighted_list":
		provider := intProvider{kind: "minecraft:weighted_list"}
		for _, entry := range encoded.Distribution {
			parsed, err := parseIntProviderDepth(entry.Data, depth+1)
			if err != nil {
				return intProvider{}, err
			}
			provider.entries = append(provider.entries, weightedInt{weight: entry.Weight, provider: &parsed})
		}
		return provider, nil
	default:
		return intProvider{}, fmt.Errorf("不支持的 int provider %q", encoded.Type)
	}
}

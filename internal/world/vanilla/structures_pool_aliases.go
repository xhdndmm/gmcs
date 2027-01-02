//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "encoding/json"

// 本文件实现 1.21.11 JigsawStructure 的 pool_aliases。原版在
// StructurePoolAliases.resolve(random, bindings) 里把模板池别名映射成真实
// 池名，JigsawPlacement 的每个连接点先查映射再取模板池。trial_chambers 的
// spawner/contents/{ranged,slow_ranged,melee,small_melee} 不是独立 JSON 池，
// 而是这里声明的别名；不解析时刷怪笼连接点会被静默跳过。
//
// PoolAliasLookup.create 使用世界种子派生的独立位置随机流。起点位置使用
// 未经投影、命名锚点偏移和 ground level 调整的 start_height。

type poolAliasBinding struct {
	Type    string
	Alias   string
	Target  string
	Targets []poolAliasTarget
	Groups  []poolAliasGroup
}

type poolAliasTarget struct {
	Data   string
	Weight int
}

type poolAliasGroup struct {
	Bindings []poolAliasBinding
	Weight   int
}

type encodedPoolAliasBinding struct {
	Type    string                   `json:"type"`
	Alias   string                   `json:"alias"`
	Target  string                   `json:"target"`
	Targets []encodedPoolAliasTarget `json:"targets"`
	Groups  []encodedPoolAliasGroup  `json:"groups"`
}

type encodedPoolAliasTarget struct {
	Data   string `json:"data"`
	Weight int    `json:"weight"`
}

type encodedPoolAliasGroup struct {
	Data   []encodedPoolAliasBinding `json:"data"`
	Weight int                       `json:"weight"`
}

// parsePoolAliasBindings 解析 structure JSON 的 pool_aliases 字段。
// 空字段返回 nil；未知绑定类型保留在切片里，由解析阶段忽略。
func parsePoolAliasBindings(raw json.RawMessage) []poolAliasBinding {
	if len(raw) == 0 {
		return nil
	}
	var encoded []encodedPoolAliasBinding
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil
	}
	bindings := make([]poolAliasBinding, 0, len(encoded))
	for _, entry := range encoded {
		bindings = append(bindings, convertPoolAliasBinding(entry))
	}
	return bindings
}

func convertPoolAliasBinding(encoded encodedPoolAliasBinding) poolAliasBinding {
	binding := poolAliasBinding{
		Type:   qualify(encoded.Type),
		Alias:  qualify(encoded.Alias),
		Target: qualify(encoded.Target),
	}
	if len(encoded.Targets) > 0 {
		binding.Targets = make([]poolAliasTarget, 0, len(encoded.Targets))
		for _, target := range encoded.Targets {
			weight := target.Weight
			if weight == 0 {
				// WeightedList 的权重缺省为 1（与 parseTemplatePool 一致）。
				weight = 1
			}
			binding.Targets = append(binding.Targets, poolAliasTarget{
				Data:   qualify(target.Data),
				Weight: weight,
			})
		}
	}
	if len(encoded.Groups) > 0 {
		binding.Groups = make([]poolAliasGroup, 0, len(encoded.Groups))
		for _, group := range encoded.Groups {
			weight := group.Weight
			if weight == 0 {
				weight = 1
			}
			converted := poolAliasGroup{Weight: weight}
			if len(group.Data) > 0 {
				converted.Bindings = make([]poolAliasBinding, 0, len(group.Data))
				for _, nested := range group.Data {
					converted.Bindings = append(converted.Bindings, convertPoolAliasBinding(nested))
				}
			}
			binding.Groups = append(binding.Groups, converted)
		}
	}
	if binding.Type == "" {
		binding.Type = "minecraft:direct"
	}
	return binding
}

// resolveStructurePoolAliases 返回一次结构展开使用的别名映射。
// 没有 pool_aliases 的结构直接返回 nil，不消耗随机数。
func resolveStructurePoolAliases(def structureDefinition, random *legacyRandom) map[string]string {
	if len(def.PoolAliases) == 0 {
		return nil
	}
	aliases := make(map[string]string, len(def.PoolAliases))
	applyPoolAliasBindings(def.PoolAliases, aliases, random)
	return aliases
}

func structurePoolAliasesAt(def structureDefinition, seed int64, pos [3]int) map[string]string {
	if len(def.PoolAliases) == 0 {
		return nil
	}
	random := newLegacyRandom(seed).ForkPositional().At(pos[0], pos[1], pos[2])
	return resolveStructurePoolAliases(def, random)
}

func applyPoolAliasBindings(bindings []poolAliasBinding, aliases map[string]string, random *legacyRandom) {
	for i := range bindings {
		binding := &bindings[i]
		switch binding.Type {
		case "minecraft:direct":
			if binding.Alias == "" || binding.Target == "" {
				continue
			}
			aliases[binding.Alias] = binding.Target
		case "minecraft:random":
			if binding.Alias == "" || len(binding.Targets) == 0 {
				continue
			}
			index := poolAliasTargetWeightedIndex(random, binding.Targets)
			if index >= 0 {
				aliases[binding.Alias] = binding.Targets[index].Data
			}
		case "minecraft:random_group":
			if len(binding.Groups) == 0 {
				continue
			}
			index := poolAliasGroupWeightedIndex(random, binding.Groups)
			if index >= 0 {
				// random_group 的整组别名同时生效；trial_chambers 用它保证
				// ranged 与 slow_ranged 选中同一种骷髅变体。
				applyPoolAliasBindings(binding.Groups[index].Bindings, aliases, random)
			}
		}
	}
}

func poolAliasTargetWeightedIndex(random *legacyRandom, targets []poolAliasTarget) int {
	total := 0
	for i := range targets {
		if targets[i].Weight > 0 {
			total += targets[i].Weight
		}
	}
	if total <= 0 {
		return -1
	}
	roll := random.nextIntBounded(total)
	for index := range targets {
		w := targets[index].Weight
		if w <= 0 {
			continue
		}
		roll -= w
		if roll < 0 {
			return index
		}
	}
	return len(targets) - 1
}

func poolAliasGroupWeightedIndex(random *legacyRandom, groups []poolAliasGroup) int {
	total := 0
	for i := range groups {
		if groups[i].Weight > 0 {
			total += groups[i].Weight
		}
	}
	if total <= 0 {
		return -1
	}
	roll := random.nextIntBounded(total)
	for index := range groups {
		w := groups[index].Weight
		if w <= 0 {
			continue
		}
		roll -= w
		if roll < 0 {
			return index
		}
	}
	return len(groups) - 1
}

// poolAliasWeightedIndex 对应原版 WeightedList.getRandom：
// nextInt(totalWeight) 后按顺序扣减权重。无正权重时返回 -1。
func poolAliasWeightedIndex(random *legacyRandom, weights []int) int {
	total := 0
	for _, weight := range weights {
		if weight > 0 {
			total += weight
		}
	}
	if total <= 0 {
		return -1
	}
	roll := random.nextIntBounded(total)
	for index, weight := range weights {
		if weight <= 0 {
			continue
		}
		roll -= weight
		if roll < 0 {
			return index
		}
	}
	return len(weights) - 1
}

// resolvePoolAlias 把连接点的 pool 名替换成别名目标。原差别名一律返回原名。
func resolvePoolAlias(aliases map[string]string, name string) string {
	if len(aliases) == 0 {
		return name
	}
	// 数据里没有别名链；仍限制迭代次数，避免数据错误造成死循环。
	for depth := 0; depth < 8; depth++ {
		target, ok := aliases[name]
		if !ok || target == "" || target == name {
			break
		}
		name = target
	}
	return name
}

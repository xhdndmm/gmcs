//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"sync"
)

// mobGossipRecord 是 entities.json 中单条 gossip 的持久化形式，字段对应原版
// Gossips NBT 的 Target/Type/Value。
type mobGossipRecord struct {
	Target string `json:"target"`
	Type   string `json:"type"`
	Value  int    `json:"value"`
}

var r1908GossipTypeByIDMap = sync.OnceValue(func() map[string]gossipType {
	m := make(map[string]gossipType, int(gossipTypeCount))
	for typ := gossipType(0); typ < gossipTypeCount; typ++ {
		m[gossipTypes[typ].id] = typ
	}
	return m
})

func gossipTypeByID(id string) (gossipType, bool) {
	typ, ok := r1908GossipTypeByIDMap()[id]
	return typ, ok
}

const (
	maxVillagerGossipTargets  = 256
	maxVillagerGossipRecords  = maxVillagerGossipTargets * int(gossipTypeCount)
	maxVillagerGossipScan     = 4096
	maxVillagerGossipTargetID = 64
)

// storedVillagerGossips 把容器编码为稳定的有序记录切片，便于 JSON 对比与
// 跨重启恢复。低于丢弃阈值或目标为空的条目不会写入。
func storedVillagerGossips(g *gossipContainer) []mobGossipRecord {
	if g == nil || len(g.entries) == 0 {
		return nil
	}
	var targetsBuf [16]string
	var targets []string
	if len(g.entries) <= len(targetsBuf) {
		targets = targetsBuf[:0]
	} else {
		targets = make([]string, 0, len(g.entries))
	}
	for target := range g.entries {
		if target == "" || len(target) > maxVillagerGossipTargetID {
			continue
		}
		targets = append(targets, target)
	}
	slices.Sort(targets)
	var records []mobGossipRecord
	for _, target := range targets {
		if len(records) >= maxVillagerGossipRecords {
			break
		}
		entry := g.entries[target]
		if entry == nil {
			continue
		}
		for typ := gossipType(0); typ < gossipTypeCount; typ++ {
			if len(records) >= maxVillagerGossipRecords {
				break
			}
			value := entry.values[typ]
			if value < gossipDiscardThreshold {
				continue
			}
			info := gossipTypes[typ]
			if value > info.max {
				value = info.max
			}
			if records == nil {
				records = make([]mobGossipRecord, 0, len(targets))
			}
			records = append(records, mobGossipRecord{Target: target, Type: info.id, Value: value})
		}
	}
	return records
}

// loadVillagerGossips 从 entities.json 记录恢复 gossip 容器，跳过未知类型、
// 空目标与无效数值，限制最大扫描条数与目标数，并把数值钳制到对应类型上限。
func loadVillagerGossips(records []mobGossipRecord) gossipContainer {
	var g gossipContainer
	limit := len(records)
	if limit > maxVillagerGossipScan {
		limit = maxVillagerGossipScan
	}
	for _, record := range records[:limit] {
		if record.Target == "" || len(record.Target) > maxVillagerGossipTargetID || record.Value < gossipDiscardThreshold {
			continue
		}
		typ, ok := gossipTypeByID(record.Type)
		if !ok {
			continue
		}
		value := record.Value
		if max := gossipTypes[typ].max; value > max {
			value = max
		}
		if value < gossipDiscardThreshold {
			continue
		}
		if _, exists := g.entries[record.Target]; !exists && len(g.entries) >= maxVillagerGossipTargets {
			continue
		}
		entry := g.getOrCreate(record.Target)
		if entry == nil {
			continue
		}
		if value > entry.values[typ] {
			entry.values[typ] = value
		}
	}
	return g
}

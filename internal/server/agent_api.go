//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// VirtualAgent 是无需真实客户端 TCP/渲染接入的轻量级虚拟 AI Agent 会话状态。
type VirtualAgent struct {
	ID           string          `json:"id"`
	Dimension    world.Dimension `json:"dimension"`
	X            float64         `json:"x"`
	Y            float64         `json:"y"`
	Z            float64         `json:"z"`
	Yaw          float32         `json:"yaw"`
	Pitch        float32         `json:"pitch"`
	Health       float32         `json:"health"`
	Food         int32           `json:"food"`
	SelectedSlot int             `json:"selected_slot"`
	Hotbar       [9]string       `json:"hotbar"`
}

// AgentEntityObs 描述 Agent 观测范围内的周边生物实体状态。
type AgentEntityObs struct {
	ID       int32   `json:"id"`
	Type     string  `json:"type"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Z        float64 `json:"z"`
	Health   float32 `json:"health"`
	Distance float64 `json:"distance"`
}

// AgentObservation 是 Agent 在某一游戏刻的结构化局部观测（含局部体素网格与实体状态）。
type AgentObservation struct {
	AgentID        string           `json:"agent_id"`
	GameTick       int64            `json:"game_tick"`
	WorldAge       int64            `json:"world_age"`
	Dimension      string           `json:"dimension"`
	X              float64          `json:"x"`
	Y              float64          `json:"y"`
	Z              float64          `json:"z"`
	Yaw            float32          `json:"yaw"`
	Pitch          float32          `json:"pitch"`
	Health         float32          `json:"health"`
	Food           int32            `json:"food"`
	SelectedSlot   int              `json:"selected_slot"`
	Hotbar         [9]string        `json:"hotbar"`
	VoxelRadius    int              `json:"voxel_radius"`
	Voxels         []uint16         `json:"voxels"`
	NearbyEntities []AgentEntityObs `json:"nearby_entities"`
}

// AgentAction 描述一次原子 Agent 动作与可选的步进参数。
type AgentAction struct {
	Type           string  `json:"type"` // noop | move | look | dig | place | use | attack
	DX             float64 `json:"dx,omitempty"`
	DY             float64 `json:"dy,omitempty"`
	DZ             float64 `json:"dz,omitempty"`
	Yaw            float32 `json:"yaw,omitempty"`
	Pitch          float32 `json:"pitch,omitempty"`
	TargetX        int     `json:"target_x,omitempty"`
	TargetY        int     `json:"target_y,omitempty"`
	TargetZ        int     `json:"target_z,omitempty"`
	BlockState     uint16  `json:"block_state,omitempty"`
	BlockName      string  `json:"block_name,omitempty"`
	Slot           int     `json:"slot,omitempty"`
	TargetEntityID int32   `json:"target_entity_id,omitempty"`
	StepTicks      int     `json:"step_ticks,omitempty"`
	ObserveRadius  int     `json:"observe_radius,omitempty"`
}

// AgentStepResult 是执行一次原子动作后的反馈与最新观测。
type AgentStepResult struct {
	Success       bool             `json:"success"`
	Message       string           `json:"message,omitempty"`
	PreviousBlock uint16           `json:"previous_block,omitempty"`
	SteppedTicks  int              `json:"stepped_ticks"`
	Observation   AgentObservation `json:"observation"`
}

// SpawnAgent 注册或重置一个虚拟 Agent（无需网络客户端）。
func (s *Server) SpawnAgent(id string, x, y, z float64) *VirtualAgent {
	if id == "" {
		id = "agent-0"
	}
	agent := &VirtualAgent{
		ID:        id,
		Dimension: world.DimensionOverworld,
		X:         x,
		Y:         y,
		Z:         z,
		Health:    20,
		Food:      20,
		Hotbar:    [9]string{"minecraft:stone", "minecraft:dirt", "minecraft:oak_planks"},
	}
	s.agentMu.Lock()
	if s.agents == nil {
		s.agents = make(map[string]*VirtualAgent)
	}
	s.agents[id] = agent
	s.agentMu.Unlock()
	return agent
}

// GetAgent 返回指定虚拟 Agent 的状态副本。
func (s *Server) GetAgent(id string) (VirtualAgent, bool) {
	s.agentMu.RLock()
	a, ok := s.agents[id]
	var cp VirtualAgent
	if ok && a != nil {
		cp = *a
	}
	s.agentMu.RUnlock()
	return cp, ok
}

// RemoveAgent 注销指定虚拟 Agent。
func (s *Server) RemoveAgent(id string) {
	s.agentMu.Lock()
	delete(s.agents, id)
	s.agentMu.Unlock()
}

// ObserveAgent 读取指定 Agent 的状态、以脚部为中心的局部体素网格（半径 0..8）与 16 格内周边生物。
func (s *Server) ObserveAgent(id string, voxelRadius int) (AgentObservation, error) {
	agent, ok := s.GetAgent(id)
	if !ok {
		return AgentObservation{}, fmt.Errorf("agent %q 不存在", id)
	}
	if voxelRadius < 0 {
		voxelRadius = 0
	}
	if voxelRadius > 8 {
		voxelRadius = 8
	}

	side := 2*voxelRadius + 1
	voxels := make([]uint16, side*side*side)
	cx := int(math.Floor(agent.X))
	cy := int(math.Floor(agent.Y))
	cz := int(math.Floor(agent.Z))

	if w := s.worldFor(agent.Dimension); w != nil {
		idx := 0
		for dy := -voxelRadius; dy <= voxelRadius; dy++ {
			wy := cy + dy
			for dz := -voxelRadius; dz <= voxelRadius; dz++ {
				wz := cz + dz
				for dx := -voxelRadius; dx <= voxelRadius; dx++ {
					voxels[idx] = w.BlockAtNoLoad(cx+dx, wy, wz)
					idx++
				}
			}
		}
	}

	const entityRadiusSq = 16.0 * 16.0
	var nearby []AgentEntityObs
	s.entityMu.Lock()
	for entID, m := range s.mobs {
		if m == nil || m.Dim != agent.Dimension {
			continue
		}
		ddx, ddy, ddz := m.X-agent.X, m.Y-agent.Y, m.Z-agent.Z
		distSq := ddx*ddx + ddy*ddy + ddz*ddz
		if distSq <= entityRadiusSq {
			nearby = append(nearby, AgentEntityObs{
				ID:       entID,
				Type:     mobKinds[m.Kind].name,
				X:        m.X,
				Y:        m.Y,
				Z:        m.Z,
				Health:   m.Health,
				Distance: math.Sqrt(distSq),
			})
		}
	}
	s.entityMu.Unlock()
	if len(nearby) > 1 {
		sort.Slice(nearby, func(i, j int) bool { return nearby[i].ID < nearby[j].ID })
	}

	return AgentObservation{
		AgentID:        agent.ID,
		GameTick:       s.gameTicks.Load(),
		WorldAge:       s.worldAge.Load(),
		Dimension:      agent.Dimension.String(),
		X:              agent.X,
		Y:              agent.Y,
		Z:              agent.Z,
		Yaw:            agent.Yaw,
		Pitch:          agent.Pitch,
		Health:         agent.Health,
		Food:           agent.Food,
		SelectedSlot:   agent.SelectedSlot,
		Hotbar:         agent.Hotbar,
		VoxelRadius:    voxelRadius,
		Voxels:         voxels,
		NearbyEntities: nearby,
	}, nil
}

// ActAgent 执行一条原子 Agent 动作并按需推进 StepTicks 刻，返回执行结果与最新观测。
func (s *Server) ActAgent(id string, act AgentAction) (AgentStepResult, error) {
	s.agentMu.Lock()
	agent, ok := s.agents[id]
	if !ok || agent == nil {
		s.agentMu.Unlock()
		return AgentStepResult{}, fmt.Errorf("agent %q 不存在", id)
	}

	res := AgentStepResult{Success: true}
	switch act.Type {
	case "", "noop":
	case "move":
		agent.X += act.DX
		agent.Y += act.DY
		agent.Z += act.DZ
		if agent.Y < float64(world.WorldMinY) {
			agent.Y = float64(world.WorldMinY)
		}
		if maxY := float64(world.WorldMinY + world.WorldHeight - 1); agent.Y > maxY {
			agent.Y = maxY
		}
		if act.Yaw != 0 || act.Pitch != 0 {
			agent.Yaw = act.Yaw
			agent.Pitch = act.Pitch
		}
	case "look":
		agent.Yaw = act.Yaw
		agent.Pitch = act.Pitch
	case "use":
		if act.Slot < 0 || act.Slot >= len(agent.Hotbar) {
			res.Success = false
			res.Message = "slot 越界（需在 0..8）"
		} else {
			agent.SelectedSlot = act.Slot
		}
	case "dig":
		if !withinAgentReach(agent.X, agent.Y, agent.Z, float64(act.TargetX)+0.5, float64(act.TargetY)+0.5, float64(act.TargetZ)+0.5, 6.0) {
			res.Success = false
			res.Message = "目标方块超出挖掘距离（6 格）"
		} else if w := s.worldFor(agent.Dimension); w != nil {
			prev := w.BlockAtNoLoad(act.TargetX, act.TargetY, act.TargetZ)
			if prev == world.BedrockBlock {
				res.Success = false
				res.Message = "基岩不可挖掘"
			} else {
				res.PreviousBlock = prev
				w.SetBlock(act.TargetX, act.TargetY, act.TargetZ, world.AirBlock)
			}
		}
	case "place":
		if !withinAgentReach(agent.X, agent.Y, agent.Z, float64(act.TargetX)+0.5, float64(act.TargetY)+0.5, float64(act.TargetZ)+0.5, 6.0) {
			res.Success = false
			res.Message = "目标位置超出放置距离（6 格）"
		} else {
			state := act.BlockState
			if state == 0 && act.BlockName != "" {
				parsed, err := registry.BlockStateID(act.BlockName)
				if err != nil {
					res.Success = false
					res.Message = err.Error()
				} else {
					state = parsed
				}
			}
			if res.Success && state == 0 {
				blockName := agent.Hotbar[agent.SelectedSlot]
				if blockName != "" {
					if parsed, err := registry.BlockStateID(blockName); err == nil {
						state = parsed
					}
				}
			}
			if res.Success {
				if w := s.worldFor(agent.Dimension); w != nil {
					res.PreviousBlock = w.BlockAtNoLoad(act.TargetX, act.TargetY, act.TargetZ)
					w.SetBlock(act.TargetX, act.TargetY, act.TargetZ, state)
				}
			}
		}
	case "attack":
		ax, ay, az, dim := agent.X, agent.Y, agent.Z, agent.Dimension
		s.agentMu.Unlock()
		s.entityMu.Lock()
		m, exists := s.mobs[act.TargetEntityID]
		if !exists || m == nil || m.Dim != dim {
			res.Success = false
			res.Message = "目标实体不存在"
		} else if !withinAgentReach(ax, ay, az, m.X, m.Y, m.Z, 5.0) {
			res.Success = false
			res.Message = "目标实体超出攻击距离（5 格）"
		} else {
			m.Health -= 2.0
			if m.Health <= 0 {
				delete(s.mobs, act.TargetEntityID)
			}
		}
		s.entityMu.Unlock()
		goto afterAction
	default:
		res.Success = false
		res.Message = fmt.Sprintf("未知动作类型 %q", act.Type)
	}
	s.agentMu.Unlock()

afterAction:
	if act.StepTicks > 0 {
		res.SteppedTicks = s.Step(act.StepTicks)
	}
	obs, err := s.ObserveAgent(id, act.ObserveRadius)
	if err != nil {
		return AgentStepResult{}, err
	}
	res.Observation = obs
	return res, nil
}

func withinAgentReach(ax, ay, az, tx, ty, tz, maxDist float64) bool {
	dx, dy, dz := tx-ax, ty-ay, tz-az
	return dx*dx+dy*dy+dz*dz <= maxDist*maxDist
}

// AgentHTTPHandler 返回面向 AI Agent / 强化学习训练的轻量级 HTTP JSON 控制接口：
//   - POST /v1/agents                     创建虚拟 Agent
//   - GET  /v1/agents/{id}/observe        获取局部体素网格与周边实体观测
//   - POST /v1/agents/{id}/step           执行原子动作并步进指定游戏刻
//   - POST /v1/world/step                 全局推进 N 刻
//   - POST /v1/world/snapshot             保存零磁盘 I/O 内存快照
//   - POST /v1/world/restore              毫秒级回滚至指定内存快照
func (s *Server) AgentHTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/agents", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ID string  `json:"id"`
			X  float64 `json:"x"`
			Y  float64 `json:"y"`
			Z  float64 `json:"z"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		agent := s.SpawnAgent(req.ID, req.X, req.Y, req.Z)
		writeWebAdminJSON(w, http.StatusOK, agent)
	})

	mux.HandleFunc("/v1/agents/", func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimPrefix(r.URL.Path, "/v1/agents/")
		parts := strings.Split(trimmed, "/")
		if len(parts) != 2 || parts[0] == "" {
			http.NotFound(w, r)
			return
		}
		agentID, verb := parts[0], parts[1]
		switch verb {
		case "observe":
			if r.Method != http.MethodGet {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			radius := 2
			if raw := r.URL.Query().Get("radius"); raw != "" {
				if parsed, err := strconv.Atoi(raw); err == nil {
					radius = parsed
				}
			}
			obs, err := s.ObserveAgent(agentID, radius)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, obs)
		case "step":
			if r.Method != http.MethodPost {
				http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
				return
			}
			var act AgentAction
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&act); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}
			res, err := s.ActAgent(agentID, act)
			if err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
			writeWebAdminJSON(w, http.StatusOK, res)
		default:
			http.NotFound(w, r)
		}
	})

	mux.HandleFunc("/v1/world/step", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Ticks int `json:"ticks"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		ran := s.Step(req.Ticks)
		writeWebAdminJSON(w, http.StatusOK, map[string]any{
			"stepped_ticks": ran,
			"game_tick":     s.GameTick(),
			"world_age":     s.WorldAge(),
		})
	})

	mux.HandleFunc("/v1/world/snapshot", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		snap := s.SaveSnapshot()
		snapID := fmt.Sprintf("snap-%d", s.agentSnapSeq.Add(1))
		s.agentMu.Lock()
		if s.agentSnapshots == nil {
			s.agentSnapshots = make(map[string]*MemorySnapshot)
		}
		s.agentSnapshots[snapID] = snap
		s.agentMu.Unlock()
		writeWebAdminJSON(w, http.StatusOK, map[string]any{
			"snapshot_id": snapID,
			"game_tick":   snap.GameTicks,
		})
	})

	mux.HandleFunc("/v1/world/restore", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			SnapshotID string `json:"snapshot_id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		s.agentMu.RLock()
		snap := s.agentSnapshots[req.SnapshotID]
		s.agentMu.RUnlock()
		if snap == nil {
			http.Error(w, "snapshot not found", http.StatusNotFound)
			return
		}
		restored, err := s.RestoreSnapshot(snap)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeWebAdminJSON(w, http.StatusOK, map[string]any{
			"restored_chunks": restored,
			"game_tick":       s.GameTick(),
		})
	})

	return mux
}

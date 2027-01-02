//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var mobKindByNameCache = sync.OnceValue(func() map[string]mobKind {
	kindByName := make(map[string]mobKind, mobKindCount)
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		kindByName[mobKinds[kind].name] = kind
	}
	return kindByName
})

// 实体持久化：各维度世界目录下的 entities.json（生物、掉落物、箭矢、经验球、
// 载具、落方块、画、展示框与显示实体）。
//
// 说明：gmcs 的区块存储是自定义格式（不含实体），因此实体单独保存在
// 维度目录的 entities.json 中（主世界为世界目录，下界/末地为其子目录）；
// 文件采用“临时文件 + 重命名”的原子写入。恢复时保留类型、位置、朝向、
// 生命、物品堆叠与 UUID（实体 ID 重新分配）；掉落物的速度、存活时间与
// 拾取延迟同样保存（原版 `ItemEntity` 保存 Age/PickupDelay，速度属于
// 实体基础字段），箭矢的速度与伤害保存；经验球保存 Value/Count/Age/速度
// （原版 ExperienceOrb 保存 Age 与 Value）。

// entityFileName 是世界目录中实体数据的文件名。
const entityFileName = "entities.json"

// entityFilePath 返回维度实体数据的文件路径。
func (s *Server) entityFilePath(dim world.Dimension) string {
	dir := s.config.WorldDir
	if sub := world.DimensionDir(dim); sub != "" {
		dir = filepath.Join(dir, sub)
	}
	return filepath.Join(dir, entityFileName)
}

type entityFile struct {
	Mobs      []mobRecord             `json:"mobs"`
	Items     []itemRecord            `json:"items,omitempty"`
	Arrows    []arrowRecord           `json:"arrows,omitempty"`
	XPOrbs    []xpOrbRecord           `json:"xp_orbs,omitempty"`
	Vehicles  []vehicleRecord         `json:"vehicles,omitempty"`
	Falling   []fallingBlockRecord    `json:"falling_blocks,omitempty"`
	Paintings []paintingRecord        `json:"paintings,omitempty"`
	Crystals  []crystalRecord         `json:"end_crystals,omitempty"`
	Frames    []frameRecord           `json:"item_frames,omitempty"`
	Displays  []displayRecord         `json:"displays,omitempty"`
	AEClouds  []areaEffectCloudRecord `json:"area_effect_clouds,omitempty"`
}

// fallingBlockRecord 是一条持久化的下落实体。
type fallingBlockRecord struct {
	Block                 string  `json:"block"`
	UUID                  string  `json:"uuid"`
	X                     float64 `json:"x"`
	Y                     float64 `json:"y"`
	Z                     float64 `json:"z"`
	VelY                  float64 `json:"velY,omitempty"`
	AgeTicks              int     `json:"age_ticks,omitempty"`
	HurtEntities          bool    `json:"hurt_entities,omitempty"`
	FallDamagePerDistance float32 `json:"fall_damage_per_distance,omitempty"`
	FallDamageMax         float32 `json:"fall_damage_max,omitempty"`
}

// vehicleRecord 是一条持久化的船/矿车。Storage 只对箱子船/箱子矿车有值。
// VelX/VelY/VelZ 与 OnGround 对应原版实体 NBT 的 Motion/OnGround，
// 保证矿车载入后继续沿轨道滑行而不是突然停住。
type vehicleRecord struct {
	Item     string       `json:"item"`
	UUID     string       `json:"uuid"`
	X        float64      `json:"x"`
	Y        float64      `json:"y"`
	Z        float64      `json:"z"`
	Yaw      float32      `json:"yaw"`
	Pitch    float32      `json:"pitch"`
	VelX     float64      `json:"vel_x,omitempty"`
	VelY     float64      `json:"vel_y,omitempty"`
	VelZ     float64      `json:"vel_z,omitempty"`
	OnGround bool         `json:"on_ground,omitempty"`
	Fuel     int          `json:"fuel,omitempty"`
	PushX    float64      `json:"push_x,omitempty"`
	PushZ    float64      `json:"push_z,omitempty"`
	Storage  []playerItem `json:"storage,omitempty"`
}

// areaEffectCloudRecord 是一条持久化的独立区域云（/summon area_effect_cloud）。
type areaEffectCloudRecord struct {
	UUID          string         `json:"uuid"`
	X             float64        `json:"x"`
	Y             float64        `json:"y"`
	Z             float64        `json:"z"`
	Radius        float64        `json:"radius"`
	Age           int            `json:"age,omitempty"`
	Remaining     int            `json:"remaining"`
	OwnerID       int32          `json:"owner_id,omitempty"`
	Configured    bool           `json:"configured,omitempty"`
	MaxRadius     float64        `json:"max_radius,omitempty"`
	RadiusPerTick float64        `json:"radius_per_tick,omitempty"`
	WaitTicks     int            `json:"wait_ticks,omitempty"`
	ReapplyTicks  int            `json:"reapply_ticks,omitempty"`
	Damage        float64        `json:"damage,omitempty"`
	PotionScale   float64        `json:"potion_scale,omitempty"`
	SpawnParticle string         `json:"spawn_particle,omitempty"`
	ParticleColor int32          `json:"particle_color,omitempty"`
	ParticlePower float32        `json:"particle_power,omitempty"`
	ParticleScale float32        `json:"particle_scale,omitempty"`
	Harmless      bool           `json:"harmless,omitempty"`
	Effects       []effectRecord `json:"effects,omitempty"`
}

// crystalRecord 是一条持久化的末地水晶。X/Y/Z 为实体坐标；Passengers 是
// 通过 `/data modify entity ... Passengers set` 挂接的非玩家乘客。
type crystalRecord struct {
	UUID       string               `json:"uuid"`
	X          float64              `json:"x"`
	Y          float64              `json:"y"`
	Z          float64              `json:"z"`
	ShowBottom *bool                `json:"show_bottom,omitempty"`
	BeamTarget *[3]int              `json:"beam_target,omitempty"`
	Passengers []mobPassengerRecord `json:"passengers,omitempty"`
}

// paintingRecord 是一条持久化的画实体。X/Y/Z 是锚点方块中心，
// 原版对应的 block_pos；多格画的实体碰撞盒中心可由方向与变体还原。
type paintingRecord struct {
	UUID       string               `json:"uuid"`
	X          float64              `json:"x"`
	Y          float64              `json:"y"`
	Z          float64              `json:"z"`
	Direction  int                  `json:"direction"`
	Variant    string               `json:"variant"`
	Passengers []mobPassengerRecord `json:"passengers,omitempty"`
}

// frameRecord 是一条持久化的物品展示框。Item 为空表示空展示框；
// Glow 区分普通/发光展示框；Rotation 为 0–7。
type frameRecord struct {
	UUID         string               `json:"uuid"`
	X            float64              `json:"x"`
	Y            float64              `json:"y"`
	Z            float64              `json:"z"`
	Direction    int                  `json:"direction"`
	Rotation     int                  `json:"rotation,omitempty"`
	Glow         bool                 `json:"glow,omitempty"`
	Item         string               `json:"item,omitempty"`
	Potion       int32                `json:"potion,omitempty"`
	Damage       int32                `json:"damage,omitempty"`
	RepairCost   int32                `json:"repair_cost,omitempty"`
	CustomName   string               `json:"custom_name,omitempty"`
	Enchantments []storedEnchantment  `json:"enchantments,omitempty"`
	TrimPattern  string               `json:"trim_pattern,omitempty"`
	TrimMaterial string               `json:"trim_material,omitempty"`
	Components   []storedComponent    `json:"components,omitempty"`
	Passengers   []mobPassengerRecord `json:"passengers,omitempty"`
}

// displayRecord 保留 1.21.11 Display 家族的变换、插值和具体内容。
type displayRecord struct {
	Type                  string                   `json:"type"`
	UUID                  string                   `json:"uuid"`
	DisplayConfigured     bool                     `json:"display_configured,omitempty"`
	X                     float64                  `json:"x"`
	Y                     float64                  `json:"y"`
	Z                     float64                  `json:"z"`
	TeleportDuration      int32                    `json:"teleport_duration"`
	InterpolationDuration int32                    `json:"interpolation_duration"`
	StartInterpolation    int32                    `json:"start_interpolation"`
	Translation           [3]float32               `json:"translation"`
	Scale                 [3]float32               `json:"scale"`
	LeftRotation          [4]float32               `json:"left_rotation"`
	RightRotation         [4]float32               `json:"right_rotation"`
	Billboard             byte                     `json:"billboard"`
	Brightness            int32                    `json:"brightness"`
	ViewRange             float32                  `json:"view_range"`
	ShadowRadius          float32                  `json:"shadow_radius"`
	ShadowStrength        float32                  `json:"shadow_strength"`
	Width                 float32                  `json:"width"`
	Height                float32                  `json:"height"`
	GlowColorOverride     int32                    `json:"glow_color_override"`
	TextJSON              string                   `json:"text"`
	TextLineWidth         int32                    `json:"line_width"`
	TextBackground        int32                    `json:"background"`
	TextOpacity           byte                     `json:"text_opacity"`
	TextSeeThrough        byte                     `json:"see_through"`
	Item                  *playerItem              `json:"item,omitempty"`
	ItemDisplay           byte                     `json:"item_display"`
	Passengers            []mobPassengerRecord     `json:"passengers,omitempty"`
	BlockStateID          uint16                   `json:"block_state_id"`
	BlockState            string                   `json:"block_state"`
	BlockProperties       map[string]string        `json:"block_state_properties,omitempty"`
	InteractionResponse   bool                     `json:"response"`
	Attack                *interactionActionRecord `json:"attack,omitempty"`
	Interaction           *interactionActionRecord `json:"interaction,omitempty"`
	// present 记录旧 JSON 中实际出现的字段；旧版本没有 display_configured，
	// 不能仅凭零值判断字段是缺省还是用户显式设置为 0。
	present map[string]struct{}
}

type interactionActionRecord struct {
	Player    string `json:"player"`
	Timestamp int64  `json:"timestamp"`
}

var r1509RawFieldMapPool = sync.Pool{
	New: func() any {
		return make(map[string]json.RawMessage, 24)
	},
}

func (r *displayRecord) UnmarshalJSON(data []byte) error {
	type plain displayRecord
	var value plain
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	fields := r1509RawFieldMapPool.Get().(map[string]json.RawMessage)
	if err := json.Unmarshal(data, &fields); err != nil {
		clear(fields)
		r1509RawFieldMapPool.Put(fields)
		return err
	}
	*r = displayRecord(value)
	r.present = make(map[string]struct{}, len(fields))
	for key := range fields {
		r.present[key] = struct{}{}
	}
	clear(fields)
	r1509RawFieldMapPool.Put(fields)
	return nil
}

func (r displayRecord) hasField(key string) bool {
	_, ok := r.present[key]
	return ok
}

// xpOrbRecord 是一条持久化的经验球。Count 是合并后的可拾取次数
// （gmcs 的合并计数；原版每个经验球只有 Value）。
type xpOrbRecord struct {
	UUID     string  `json:"uuid"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Z        float64 `json:"z"`
	VelX     float64 `json:"velX,omitempty"`
	VelY     float64 `json:"velY,omitempty"`
	VelZ     float64 `json:"velZ,omitempty"`
	Value    int32   `json:"value"`
	Count    int32   `json:"count,omitempty"`
	AgeTicks int     `json:"ageTicks,omitempty"`
}

// arrowRecord 是一条持久化的箭矢（保留速度与伤害）。
type arrowRecord struct {
	UUID     string  `json:"uuid"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Z        float64 `json:"z"`
	VelX     float64 `json:"velX"`
	VelY     float64 `json:"velY"`
	VelZ     float64 `json:"velZ"`
	Damage   float32 `json:"damage"`
	AgeTicks int     `json:"ageTicks"`
	// Potion 是药箭的药水内容（0 = 普通箭；N > 0 表示药水 ID N-1）。
	Potion int32 `json:"potion,omitempty"`
}

// itemRecord 是一条持久化的掉落物（含速度/存活时间/拾取延迟；组件覆盖
// 与玩家物品栏的 playerItem 字段一致）。
type itemRecord struct {
	Item         string              `json:"item"`
	Count        int32               `json:"count"`
	UUID         string              `json:"uuid"`
	X            float64             `json:"x"`
	Y            float64             `json:"y"`
	Z            float64             `json:"z"`
	VelX         float64             `json:"velX,omitempty"`
	VelY         float64             `json:"velY,omitempty"`
	VelZ         float64             `json:"velZ,omitempty"`
	AgeTicks     int                 `json:"ageTicks,omitempty"`
	PickupDelay  int                 `json:"pickupDelay,omitempty"`
	Potion       int32               `json:"potion,omitempty"`
	Damage       int32               `json:"damage,omitempty"`
	RepairCost   int32               `json:"repair_cost,omitempty"`
	CustomName   string              `json:"custom_name,omitempty"`
	Enchantments []storedEnchantment `json:"enchantments,omitempty"`
	TrimPattern  string              `json:"trim_pattern,omitempty"`
	TrimMaterial string              `json:"trim_material,omitempty"`
	Components   []storedComponent   `json:"components,omitempty"`
}

// finiteFloat 报告浮点数是否为有限值（NaN/Inf 会破坏物理与协议编码）。
func finiteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

// finitePosition 报告坐标是否全部为有限值。
func finitePosition(x, y, z float64) bool {
	return finiteFloat(x) && finiteFloat(y) && finiteFloat(z)
}

func finiteFloat32Array3(value, fallback [3]float32) [3]float32 {
	for _, component := range value {
		if !finiteFloat(float64(component)) {
			return fallback
		}
	}
	return value
}

func finiteFloat32Array4(value, fallback [4]float32) [4]float32 {
	for _, component := range value {
		if !finiteFloat(float64(component)) {
			return fallback
		}
	}
	return value
}

// validStoredY 报告 Y 是否在合理世界范围内（留 64 格余量，兼容掉入虚空/高空的实体）。
func validStoredY(y float64) bool {
	return y >= float64(world.WorldMinY-64) && y <= float64(world.WorldMinY+world.WorldHeight+64)
}

// maxStoredHorizontal 是存档坐标允许的最大水平绝对值（原版世界边界上限
// 约 3000 万，额外留余量）。
const maxStoredHorizontal = 30_000_000.0

// validStoredPosition 同时校验有限性、水平范围与 Y 范围。
func validStoredPosition(x, y, z float64) bool {
	return finitePosition(x, y, z) && validStoredY(y) &&
		math.Abs(x) <= maxStoredHorizontal && math.Abs(z) <= maxStoredHorizontal
}

// storedVelocity 过滤存档中的非有限速度（NaN/Inf 会让物理与协议编码异常），
// 并对过大速度做限幅（正常玩法下远小于该值）。
func storedVelocity(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	const limit = 100
	if v > limit {
		return limit
	}
	if v < -limit {
		return -limit
	}
	return v
}

// storedDamage 过滤非有限/负伤害并限幅（异常存档不会产生秒杀或 NaN 伤害）。
func storedDamage(v float32) float32 {
	if !finiteFloat(float64(v)) || v < 0 {
		return 0
	}
	const limit = 1000
	if v > limit {
		return limit
	}
	return v
}

// clampStoredInt 把存档中的整数限制在 [min, max]。
func clampStoredInt(v, minValue, maxValue int) int {
	if v < minValue {
		return minValue
	}
	if v > maxValue {
		return maxValue
	}
	return v
}

// armorStandPoseRecord 是 ArmorStand NBT Pose 的 JSON 形式。ArmorStandRecord
// 只对盔甲架非 nil，旧存档缺少该字段时使用原版默认姿态。
type armorStandPoseRecord struct {
	Head     [3]float32 `json:"head"`
	Body     [3]float32 `json:"body"`
	LeftArm  [3]float32 `json:"left_arm"`
	RightArm [3]float32 `json:"right_arm"`
	LeftLeg  [3]float32 `json:"left_leg"`
	RightLeg [3]float32 `json:"right_leg"`
}

// armorStandRecord 对应 ArmorStand.addAdditionalSaveData 的专有字段。
type armorStandRecord struct {
	Invisible     bool                 `json:"invisible,omitempty"`
	Small         bool                 `json:"small,omitempty"`
	ShowArms      bool                 `json:"show_arms,omitempty"`
	NoBasePlate   bool                 `json:"no_base_plate,omitempty"`
	Marker        bool                 `json:"marker,omitempty"`
	DisabledSlots int32                `json:"disabled_slots,omitempty"`
	Pose          armorStandPoseRecord `json:"pose"`
}

type mobPassengerRecord struct {
	Type                string               `json:"type"`
	UUID                string               `json:"uuid"`
	X                   float64              `json:"x,omitempty"`
	Y                   float64              `json:"y,omitempty"`
	Z                   float64              `json:"z,omitempty"`
	Yaw                 float32              `json:"yaw,omitempty"`
	Pitch               float32              `json:"pitch,omitempty"`
	Health              float32              `json:"health,omitempty"`
	CustomName          string               `json:"custom_name,omitempty"`
	CustomNameVisible   bool                 `json:"custom_name_visible,omitempty"`
	NoAI                bool                 `json:"no_ai,omitempty"`
	PersistenceRequired bool                 `json:"persistence_required,omitempty"`
	Invulnerable        bool                 `json:"invulnerable,omitempty"`
	Glowing             bool                 `json:"glowing,omitempty"`
	MotionX             float64              `json:"motion_x,omitempty"`
	MotionY             float64              `json:"motion_y,omitempty"`
	MotionZ             float64              `json:"motion_z,omitempty"`
	Passengers          []mobPassengerRecord `json:"passengers,omitempty"`
	Equipment           []playerItem         `json:"equipment,omitempty"`
}

type mobRecord struct {
	Type   string  `json:"type"`
	UUID   string  `json:"uuid"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Z      float64 `json:"z"`
	Yaw    float32 `json:"yaw"`
	Pitch  float32 `json:"pitch"`
	Health float32 `json:"health"`
	// FireTicks 是剩余着火 tick（原版实体存档的 Fire 字段；0 时省略字段，
	// 旧存档不含该字段时按 0 恢复）。
	FireTicks int `json:"fire_ticks,omitempty"`
	// TicksFrozen 是累计细雪冻结 tick（原版实体存档的 TicksFrozen 字段，
	// 范围 0–mobFreezeTicksRequired；0 时省略字段，旧存档不含该字段时按 0 恢复）。
	TicksFrozen int `json:"ticks_frozen,omitempty"`
	// AirTicks 是生物剩余水下氧气（原版实体存档 Air 字段）；nil 表示旧存档未记录（按默认满值恢复）。
	AirTicks *int `json:"air_ticks,omitempty"`
	// Charged 是闪电充能苦力怕标记（只对 creeper 生效）。
	Charged bool `json:"charged,omitempty"`
	// Baby/AgeTicks 是幼年标记与剩余成长 tick（原版 AgeableMob 的 Age 字段
	// 取反；旧存档缺省为成年）。
	Baby     bool `json:"baby,omitempty"`
	AgeTicks int  `json:"age_ticks,omitempty"`
	// LoveTicks/BreedCooldown 是求偶与繁殖冷却（原版 InLove 与出生后的
	// 6000 tick 冷却）；旧存档缺省为 0。
	LoveTicks     int `json:"love_ticks,omitempty"`
	BreedCooldown int `json:"breed_cooldown,omitempty"`
	// EggTicks 是鸡的下蛋倒计时（原版 EggLayTime）。
	EggTicks int `json:"egg_ticks,omitempty"`
	// TadpoleAge 是蝌蚪的成长计时（原版 Tadpole.Age）。
	TadpoleAge int `json:"tadpole_age,omitempty"`
	// Trusting 是豹猫的信任标记（原版 Ocelot.Trusting）。
	Trusting bool `json:"trusting,omitempty"`
	// BatResting 是蝙蝠倒挂休息标记（原版 Bat.BatFlags bit0）。
	BatResting bool `json:"bat_resting,omitempty"`
	// Size 是岩浆怪/史莱姆体型（原版 Size）。
	Size int `json:"size,omitempty"`
	// HorseJumpStrength 是 AbstractHorse 的 jump_strength 属性（原版
	// horse 0.4–1.0、驴/骡 0.5、僵尸马 0.5–0.7）。旧存档缺少该字段时
	// 保持 0，由 horseJumpStrength 回退到种类基础值。
	HorseJumpStrength float64 `json:"horse_jump_strength,omitempty"`
	// Saddle 是可骑乘生物是否已装备鞍（原版 AbstractHorse/Strider/
	// Nautilus 的 SaddleItem；gmcs 用单个布尔值近似各装备槽）。
	Saddle bool `json:"saddle,omitempty"`
	// Chest/LlamaStrength/Storage 是箱子驴/骡/羊驼的箱子状态、羊驼强度
	// 与库存（与载具库存相同的 playerItem 槽位格式）。
	Chest         bool         `json:"chest,omitempty"`
	LlamaStrength int          `json:"llama_strength,omitempty"`
	Storage       []playerItem `json:"storage,omitempty"`
	// AllayHeld/AllayHeldTicks 是 Allay 携带中的物品与剩余投递 tick
	// （原版 Allay 的 Inventory NBT；旧存档缺少字段时按空手恢复）。
	AllayHeld      *playerItem `json:"allay_held,omitempty"`
	AllayHeldTicks int         `json:"allay_held_ticks,omitempty"`
	// DuplicationCooldown 是 Allay 复制后的剩余冷却 tick（原版
	// Allay.DuplicationCooldown NBT，DUPLICATION_COOLDOWN_TICKS=6000；
	// 旧存档缺少字段时按 0 恢复为可复制）。
	DuplicationCooldown int `json:"duplication_cooldown,omitempty"`
	// CopperHeld/CopperWeatherState/CopperWeatherAt/CopperWaxed 是铜傀儡的
	// 携带物品、氧化阶段、next_weather_age 与打蜡状态（原版 CopperGolem
	// NBT）；CopperWeatherAt 用指针区分“旧存档缺字段”和合法的 0（oxidized
	// 后的可转化状态）。
	CopperHeld         *playerItem `json:"copper_held,omitempty"`
	CopperWeatherState uint8       `json:"copper_weather_state,omitempty"`
	CopperWeatherAt    *int64      `json:"copper_weather_at,omitempty"`
	CopperWaxed        bool        `json:"copper_waxed,omitempty"`
	// Sheared 是羊是否已被剪毛。
	Sheared bool `json:"sheared,omitempty"`
	// CatCollarColor 是猫项圈颜色（DyeColor 序号 0–15）；nil 表示旧存档
	// 缺少该字段，恢复为原版默认红色。
	CatCollarColor *uint8 `json:"cat_collar_color,omitempty"`
	// ArmadilloState 是犰狳 DATA_STATE（0 idle、1 rolling、2 scared、
	// 3 unrolling）；0 时省略字段，旧存档按 idle 恢复。ArmadilloPeekTicks
	// 仅在 scared 状态下保存下一次 peek 的剩余 tick。
	ArmadilloState     uint8 `json:"armadillo_state,omitempty"`
	ArmadilloPeekTicks int   `json:"armadillo_peek_ticks,omitempty"`
	// CamelDashCooldown 是骆驼冲刺剩余冷却 tick（原版 Camel.dashCooldown）。
	CamelDashCooldown int `json:"camel_dash_cooldown,omitempty"`
	// FrogVariant 是青蛙变体（0 temperate、1 warm、2 cold）。
	FrogVariant uint8 `json:"frog_variant,omitempty"`
	// AxolotlVariant 是美西螈变体（0 lucy、1 wild、2 gold、3 cyan、4 blue）；
	// MooshroomVariant 是哞菇变体（0 red、1 brown）。
	AxolotlVariant   uint8 `json:"axolotl_variant,omitempty"`
	MooshroomVariant uint8 `json:"mooshroom_variant,omitempty"`
	// 1.21.11 物种变体（指针区分“未保存”与合法的 0 值）；旧存档缺省
	// 按各物种默认变体恢复（见 mob_variants.go）。
	CowVariant       *uint8 `json:"cow_variant,omitempty"`
	PigVariant       *uint8 `json:"pig_variant,omitempty"`
	ChickenVariant   *uint8 `json:"chicken_variant,omitempty"`
	CatVariant       *uint8 `json:"cat_variant,omitempty"`
	WolfVariant      *uint8 `json:"wolf_variant,omitempty"`
	WolfSoundVariant *uint8 `json:"wolf_sound_variant,omitempty"`
	RabbitVariant    *uint8 `json:"rabbit_variant,omitempty"`
	ParrotVariant    *uint8 `json:"parrot_variant,omitempty"`
	SheepColor       *uint8 `json:"sheep_color,omitempty"`
	// PandaVariant/PandaHiddenVariant 是熊猫主基因与隐藏基因（0–6）。
	// 旧存档缺少隐藏基因时按 normal(0) 恢复。
	PandaVariant       uint8 `json:"panda_variant,omitempty"`
	PandaHiddenVariant uint8 `json:"panda_hidden_variant,omitempty"`
	// CarriedBlockStateID 是末影人 DATA_CARRY_STATE 的方块状态全局 ID
	// （0=空手）；CarriedBlockState 保存方块名作为跨注册表版本的回退。
	CarriedBlockStateID uint16 `json:"carried_block_state_id,omitempty"`
	CarriedBlockState   string `json:"carried_block_state,omitempty"`
	// LifeTicks 是恼鬼等临时召唤生物的剩余寿命。
	LifeTicks int `json:"life_ticks,omitempty"`
	// RaidCaptain 是袭击队长标记；false 时省略字段，旧存档缺少该字段时
	// 按非队长恢复。
	RaidCaptain bool `json:"raid_captain,omitempty"`
	// PersistenceRequired 禁止按距离反弃用。
	PersistenceRequired bool `json:"persistence_required,omitempty"`
	NoAI                bool `json:"no_ai,omitempty"`
	Invulnerable        bool `json:"invulnerable,omitempty"`
	Glowing             bool `json:"glowing,omitempty"`
	// CustomName 是命名牌名称；空表示未命名。
	CustomName        string `json:"custom_name,omitempty"`
	CustomNameVisible bool   `json:"custom_name_visible,omitempty"`
	// LeashHolder 是牵引到的玩家 UUID（hex）。
	LeashHolder string `json:"leash_holder,omitempty"`
	// Tamed/Sitting/Owner 是可驯服生物的持久化状态。
	Tamed   bool   `json:"tamed,omitempty"`
	Sitting bool   `json:"sitting,omitempty"`
	Owner   string `json:"owner,omitempty"`
	// Equipment 是生物装备槽（协议顺序 0–5）。
	Equipment []playerItem `json:"equipment,omitempty"`
	// Motion 是 NBT Motion/龙翼击退等通用速度。
	MotionX float64 `json:"motion_x,omitempty"`
	MotionY float64 `json:"motion_y,omitempty"`
	MotionZ float64 `json:"motion_z,omitempty"`
	// Passengers 是非玩家乘客（模板 NBT Passengers 深层挂接）的递归快照。
	Passengers []mobPassengerRecord `json:"passengers,omitempty"`
	// ArmorStand 只对 minecraft:armor_stand 写入；nil 表示非盔甲架或旧存档。
	ArmorStand *armorStandRecord `json:"armor_stand,omitempty"`
	// Mannequin 的装饰状态；旧存档缺省时使用官方默认值。
	// MannequinHiddenLayers 是 hidden_layers 位掩码（bit=1 隐藏）；运行时
	// 的 MannequinLayers 保存它的反码（bit=1 显示），与同步元数据一致。
	MannequinConfigured        bool              `json:"mannequin_configured,omitempty"`
	MannequinHiddenLayers      byte              `json:"mannequin_hidden_layers,omitempty"`
	MannequinMainHand          byte              `json:"mannequin_main_hand,omitempty"`
	MannequinPose              byte              `json:"mannequin_pose,omitempty"`
	MannequinImmovable         bool              `json:"mannequin_immovable,omitempty"`
	MannequinDescription       string            `json:"mannequin_description,omitempty"`
	MannequinHideDesc          bool              `json:"mannequin_hide_description,omitempty"`
	MannequinProfileName       string            `json:"mannequin_profile_name,omitempty"`
	MannequinProfileUUID       string            `json:"mannequin_profile_uuid,omitempty"`
	MannequinProfileProperties []profileProperty `json:"mannequin_profile_properties,omitempty"`
	// 村民/流浪商人的交易报价与补货时间。
	Trades         []merchantOfferRecord `json:"trades,omitempty"`
	TradeXP        int32                 `json:"trade_xp,omitempty"`
	TradeLevel     int32                 `json:"trade_level,omitempty"`
	TradeRestockAt int64                 `json:"trade_restock_at,omitempty"`
	// Profession/JobSite 是村民职业（0 = 无业）与认领的工作站坐标；
	// 旧存档缺少字段时按无业/无工作站恢复。
	Profession uint8 `json:"profession,omitempty"`
	JobSite    []int `json:"job_site,omitempty"`
	// 村民 gossip 持久化（原版 Gossips / LastGossipDecayTime /
	// LastVillagerGossipTime 及旧摘要字段）；旧存档缺省为空。
	Gossips                  []mobGossipRecord `json:"gossips,omitempty"`
	LastGossipDecayTime      int64             `json:"last_gossip_decay_time,omitempty"`
	LastVillagerGossipTime   int64             `json:"last_villager_gossip_time,omitempty"`
	VillagerGossipName       string            `json:"villager_gossip_name,omitempty"`
	VillagerGossipReputation int               `json:"villager_gossip_reputation,omitempty"`
	VillagerGossipTicks      int               `json:"villager_gossip_ticks,omitempty"`
}

// merchantOfferRecord 是交易报价的 JSON 形式（物品名 + 数量，避免存档依赖 ID）。
type merchantOfferRecord struct {
	Buy             string  `json:"buy"`
	BuyCount        int32   `json:"buy_count"`
	Sell            string  `json:"sell"`
	SellCount       int32   `json:"sell_count"`
	BuyB            string  `json:"buy_b,omitempty"`
	BuyBCount       int32   `json:"buy_b_count,omitempty"`
	Uses            int32   `json:"uses,omitempty"`
	MaxUses         int32   `json:"max_uses"`
	XP              int32   `json:"xp,omitempty"`
	SpecialPrice    int32   `json:"special_price,omitempty"`
	Demand          int32   `json:"demand,omitempty"`
	PriceMultiplier float32 `json:"price_multiplier,omitempty"`
	// 动态报价的额外物品组件（附魔、药水、地图 ID、纹饰/原始组件）。
	BuyData  *merchantItemData `json:"buy_data,omitempty"`
	BuyBData *merchantItemData `json:"buy_b_data,omitempty"`
	SellData *merchantItemData `json:"sell_data,omitempty"`
}

// merchantItemData 保存报价物品除注册名/数量外的完整组件字段。
type merchantItemData struct {
	Potion       int32               `json:"potion,omitempty"`
	Damage       int32               `json:"damage,omitempty"`
	RepairCost   int32               `json:"repair_cost,omitempty"`
	CustomName   string              `json:"custom_name,omitempty"`
	Enchantments []storedEnchantment `json:"enchantments,omitempty"`
	TrimPattern  string              `json:"trim_pattern,omitempty"`
	TrimMaterial string              `json:"trim_material,omitempty"`
	Components   []storedComponent   `json:"components,omitempty"`
}

func storedMerchantItemData(stack item.Stack) *merchantItemData {
	if stack.PotionID == 0 && stack.Damage == 0 && stack.RepairCost == 0 &&
		stack.CustomName == "" && len(stack.Enchantments) == 0 &&
		stack.TrimPattern == "" && stack.TrimMaterial == "" && len(stack.Components) == 0 {
		return nil
	}
	return &merchantItemData{
		Potion: stack.PotionID, Damage: stack.Damage, RepairCost: stack.RepairCost,
		CustomName: stack.CustomName, Enchantments: storedEnchantments(stack.Enchantments),
		TrimPattern: stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
		Components: storedComponents(stack.Components),
	}
}

func applyMerchantItemData(stack *item.Stack, data *merchantItemData) {
	if stack == nil || data == nil {
		return
	}
	stack.PotionID = data.Potion
	stack.Damage = data.Damage
	stack.RepairCost = data.RepairCost
	stack.CustomName = data.CustomName
	stack.Enchantments = itemEnchantments(data.Enchantments)
	stack.TrimPattern = data.TrimPattern
	stack.TrimMaterial = data.TrimMaterial
	applyStoredComponents(stack, data.Components)
}

// storedMannequinHiddenLayers 把运行时的可见模型层掩码转回存档字段的
// hidden 位掩码；非 Mannequin 生物不写该字段。
func storedMannequinHiddenLayers(m *mob) byte {
	if m == nil || m.Kind != mobMannequin {
		return 0
	}
	return mannequinHiddenLayersFromVisible(m.MannequinLayers)
}

// storedMannequinDescription 按 Mannequin.addAdditionalSaveData 的规则保存
// 描述：隐藏描述时同步数据为空，只保存 hide_description；默认描述不写入。
// 读取时空缺会回退 Mannequin.DEFAULT_DESCRIPTION。
func storedMannequinDescription(m *mob) string {
	if m == nil || m.MannequinHideDesc || m.MannequinDescription == "entity.minecraft.mannequin.label" {
		return ""
	}
	return m.MannequinDescription
}

// storedArmorStand 返回盔甲架的持久化状态；其他生物返回 nil。
func storedArmorStand(m *mob) *armorStandRecord {
	if m == nil || m.Kind != mobArmorStand {
		return nil
	}
	return &armorStandRecord{
		Invisible:     m.ArmorStandInvisible,
		Small:         m.ArmorStandFlags&armorStandFlagSmall != 0,
		ShowArms:      m.ArmorStandFlags&armorStandFlagShowArms != 0,
		NoBasePlate:   m.ArmorStandFlags&armorStandFlagNoBasePlate != 0,
		Marker:        m.ArmorStandFlags&armorStandFlagMarker != 0,
		DisabledSlots: m.ArmorStandDisabledSlots,
		Pose: armorStandPoseRecord{
			Head:     m.ArmorStandPose[armorStandPoseHead],
			Body:     m.ArmorStandPose[armorStandPoseBody],
			LeftArm:  m.ArmorStandPose[armorStandPoseLeftArm],
			RightArm: m.ArmorStandPose[armorStandPoseRightArm],
			LeftLeg:  m.ArmorStandPose[armorStandPoseLeftLeg],
			RightLeg: m.ArmorStandPose[armorStandPoseRightLeg],
		},
	}
}

// storedMobEquipment 把生物装备槽转为持久化记录（空槽省略）。
func storedMobEquipment(m *mob) []playerItem {
	var items []playerItem
	for slot, stack := range m.Equipment {
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if items == nil {
			items = make([]playerItem, 0, len(m.Equipment)-slot)
		}
		items = append(items, playerItem{
			Slot: slot, Item: name, Count: 1, Potion: stack.PotionID,
			Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
			Enchantments: storedEnchantments(stack.Enchantments),
			TrimPattern:  stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
			Components: storedComponents(stack.Components),
		})
	}
	return items
}

// storedMobHeldItem 把 Allay/铜傀儡携带的单件物品转为存档记录；空物品或
// 未知物品返回 nil（该字段在 JSON 中省略）。槽位固定为 0，因为携带物品
// 只有一个逻辑槽。
func storedMobHeldItem(stack item.Stack) *playerItem {
	if stack.IsEmpty() {
		return nil
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return nil
	}
	return &playerItem{
		Slot: 0, Item: name, Count: stack.Count, Potion: stack.PotionID,
		Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
		Enchantments: storedEnchantments(stack.Enchantments),
		TrimPattern:  stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
		Components: storedComponents(stack.Components),
	}
}

const maxPassengerDepth = 16

func storedMobPassengers(passengers []*mob) []mobPassengerRecord {
	if len(passengers) == 0 {
		return nil
	}
	return storedMobPassengersDepth(passengers, 0, make(map[*mob]struct{}, len(passengers)))
}

func storedMobPassengersDepth(passengers []*mob, depth int, visited map[*mob]struct{}) []mobPassengerRecord {
	if len(passengers) == 0 || depth >= maxPassengerDepth {
		return nil
	}
	out := make([]mobPassengerRecord, 0, len(passengers))
	for _, m := range passengers {
		if m == nil || m.Dead {
			continue
		}
		if _, seen := visited[m]; seen {
			continue
		}
		visited[m] = struct{}{}
		out = append(out, mobPassengerRecord{
			Type: mobKinds[m.Kind].name, UUID: r1509FormatUUIDHex(m.UUID),
			X: m.X, Y: m.Y, Z: m.Z, Yaw: m.Yaw, Pitch: m.Pitch, Health: m.Health,
			CustomName: m.CustomName, CustomNameVisible: m.CustomNameVisible,
			NoAI: m.NoAI, PersistenceRequired: m.PersistenceRequired,
			Invulnerable: m.Invulnerable, Glowing: m.Glowing,
			MotionX: m.MotionX, MotionY: m.MotionY, MotionZ: m.MotionZ,
			Passengers: storedMobPassengersDepth(m.MobPassengers, depth+1, visited),
			Equipment:  storedMobEquipment(m),
		})
	}
	return out
}

func loadMobPassengerEquipment(entries []playerItem) [protocol.EquipmentSlotCount]item.Stack {
	var equipment [protocol.EquipmentSlotCount]item.Stack
	for _, stored := range entries {
		if stored.Slot < 0 || stored.Slot >= protocol.EquipmentSlotCount || stored.Count <= 0 {
			continue
		}
		stack, err := item.FromName(stored.Item, 1)
		if err != nil {
			continue
		}
		stack.Damage = stored.Damage
		stack.RepairCost = stored.RepairCost
		stack.PotionID = stored.Potion
		stack.CustomName = stored.CustomName
		stack.Enchantments = itemEnchantments(stored.Enchantments)
		applyStoredTrim(&stack, stored)
		applyStoredComponents(&stack, stored.Components)
		equipment[stored.Slot] = sanitizeStoredStack(stack)
	}
	return equipment
}

const (
	maxLoadedPassengersPerEntity = 32
	maxLoadedPassengersPerRoot   = 128
)

func (s *Server) restoreAttachedPassengersLocked(records []mobPassengerRecord, dim world.Dimension, parentID int32, kindByName map[string]mobKind) {
	if len(records) == 0 {
		return
	}
	if s.entityPassengers == nil {
		s.entityPassengers = make(map[int32][]*mob)
	}
	if len(records) > maxLoadedPassengersPerEntity {
		records = records[:maxLoadedPassengersPerEntity]
	}
	budget := maxLoadedPassengersPerRoot
	for i := range records {
		if budget <= 0 {
			break
		}
		child := s.restoreMobPassengerDepthLocked(&records[i], dim, kindByName, 0, &budget)
		if child == nil {
			continue
		}
		child.PassengerParentID = parentID
		s.entityPassengers[parentID] = append(s.entityPassengers[parentID], child)
	}
}

func (s *Server) detachAttachedPassengersLocked(parentID int32) {
	for _, child := range s.entityPassengers[parentID] {
		if child != nil {
			child.PassengerParentID = 0
		}
	}
	delete(s.entityPassengers, parentID)
}

func (s *Server) restoreMobPassengerLocked(record *mobPassengerRecord, dim world.Dimension, kindByName map[string]mobKind) *mob {
	budget := maxLoadedPassengersPerRoot
	return s.restoreMobPassengerDepthLocked(record, dim, kindByName, 0, &budget)
}

func (s *Server) restoreMobPassengerDepthLocked(record *mobPassengerRecord, dim world.Dimension, kindByName map[string]mobKind, depth int, budget *int) *mob {
	if record == nil || depth >= maxPassengerDepth || (budget != nil && *budget <= 0) {
		return nil
	}
	kind, ok := kindByName[record.Type]
	if !ok {
		return nil
	}
	typeID, ok := s.mobTypeIDs[kind]
	if !ok || !validStoredPosition(record.X, record.Y, record.Z) {
		return nil
	}
	if budget != nil {
		*budget--
	}
	uuid, err := parseMobUUID(record.UUID)
	if err != nil {
		uuid = newEntityUUID()
	}
	health := record.Health
	if !finiteFloat(float64(health)) || health <= 0 || health > mobKinds[kind].health {
		health = mobKinds[kind].health
	}
	yaw, pitch := record.Yaw, record.Pitch
	if !finiteFloat(float64(yaw)) {
		yaw = 0
	}
	if !finiteFloat(float64(pitch)) {
		pitch = 0
	}
	m := &mob{
		ID: s.entityIDs.Add(1), UUID: uuid, TypeID: typeID, Kind: kind, Dim: dim,
		X: record.X, Y: record.Y, Z: record.Z, Yaw: yaw, Pitch: pitch, Health: health,
		CustomName: record.CustomName, CustomNameVisible: record.CustomNameVisible,
		NoAI: record.NoAI, PersistenceRequired: record.PersistenceRequired,
		Invulnerable: record.Invulnerable, Glowing: record.Glowing,
		MotionX: storedVelocity(record.MotionX), MotionY: storedVelocity(record.MotionY), MotionZ: storedVelocity(record.MotionZ),
		Equipment: loadMobPassengerEquipment(record.Equipment),
	}
	s.mobs[m.ID] = m
	limit := len(record.Passengers)
	if limit > maxLoadedPassengersPerEntity {
		limit = maxLoadedPassengersPerEntity
	}
	for i := 0; i < limit; i++ {
		if budget != nil && *budget <= 0 {
			break
		}
		if child := s.restoreMobPassengerDepthLocked(&record.Passengers[i], dim, kindByName, depth+1, budget); child != nil {
			child.PassengerParentID = m.ID
			m.MobPassengers = append(m.MobPassengers, child)
		}
	}
	return m
}

func r1509LoadSingleStack(stored playerItem) item.Stack {
	if stored.Count <= 0 {
		return item.Empty()
	}
	stack, err := item.FromName(stored.Item, stored.Count)
	if err != nil {
		return item.Empty()
	}
	stack.PotionID = stored.Potion
	stack.Damage = stored.Damage
	stack.RepairCost = stored.RepairCost
	stack.CustomName = stored.CustomName
	stack.Enchantments = itemEnchantments(stored.Enchantments)
	applyStoredTrim(&stack, stored)
	applyStoredComponents(&stack, stored.Components)
	return sanitizeStoredStack(stack)
}

// loadMobHeldItem 恢复 storedMobHeldItem 写出的携带物品；缺字段/无效物品
// 返回空堆栈。
func loadMobHeldItem(stored *playerItem) item.Stack {
	if stored == nil {
		return item.Empty()
	}
	return r1509LoadSingleStack(*stored)
}

// storedMobJobSite 返回村民认领的工作站坐标；没有工作站时返回 nil
// （JSON 中省略 job_site 字段）。
func storedMobJobSite(m *mob) []int {
	if !m.HasJobSite {
		return nil
	}
	return []int{m.JobSite[0], m.JobSite[1], m.JobSite[2]}
}

// storedMerchantOffers 把报价转换为名称记录；未知物品的报价被跳过。
func storedMerchantOffers(offers []merchantOffer) []merchantOfferRecord {
	result := make([]merchantOfferRecord, 0, len(offers))
	for _, offer := range offers {
		buy, ok := registry.ItemName(offer.Buy.ItemID)
		if !ok {
			continue
		}
		sell, ok := registry.ItemName(offer.Sell.ItemID)
		if !ok {
			continue
		}
		record := merchantOfferRecord{
			Buy: buy, BuyCount: offer.Buy.Count, Sell: sell, SellCount: offer.Sell.Count,
			Uses: offer.Uses, MaxUses: offer.MaxUses, XP: offer.XP,
			SpecialPrice: offer.SpecialPrice, Demand: offer.Demand,
			PriceMultiplier: offer.PriceMultiplier,
			BuyData:         storedMerchantItemData(offer.Buy),
			SellData:        storedMerchantItemData(offer.Sell),
		}
		if offer.BuyB != nil {
			if name, ok := registry.ItemName(offer.BuyB.ItemID); ok {
				record.BuyB, record.BuyBCount = name, offer.BuyB.Count
				record.BuyBData = storedMerchantItemData(*offer.BuyB)
			}
		}
		result = append(result, record)
	}
	return result
}

// loadMerchantOffers 恢复报价；非法/未知物品记录跳过。
func loadMerchantOffers(records []merchantOfferRecord) []merchantOffer {
	const maxLoadedMerchantOffers = 64
	if len(records) > maxLoadedMerchantOffers {
		records = records[:maxLoadedMerchantOffers]
	}
	result := make([]merchantOffer, 0, len(records))
	for _, record := range records {
		buy, err := item.FromName(record.Buy, max(1, record.BuyCount))
		if err != nil {
			continue
		}
		sell, err := item.FromName(record.Sell, max(1, record.SellCount))
		if err != nil {
			continue
		}
		applyMerchantItemData(&buy, record.BuyData)
		applyMerchantItemData(&sell, record.SellData)
		priceMultiplier := record.PriceMultiplier
		if !finiteFloat(float64(priceMultiplier)) || priceMultiplier < 0 {
			priceMultiplier = 0
		}
		offer := merchantOffer{
			Buy: buy, Sell: sell,
			Uses: max(0, record.Uses), MaxUses: max(1, record.MaxUses), XP: max(0, record.XP),
			SpecialPrice: record.SpecialPrice, Demand: record.Demand,
			PriceMultiplier: priceMultiplier,
		}
		if record.BuyB != "" {
			if stack, err := item.FromName(record.BuyB, max(1, record.BuyBCount)); err == nil {
				applyMerchantItemData(&stack, record.BuyBData)
				offer.BuyB = &stack
			}
		}
		result = append(result, offer)
	}
	return result
}

func r1509FormatUUIDHex(uuid [16]byte) string {
	var buf [32]byte
	hex.Encode(buf[:], uuid[:])
	return string(buf[:])
}

func leashHolderHex(uuid [16]byte) string {
	if uuid == [16]byte{} {
		return ""
	}
	return r1509FormatUUIDHex(uuid)
}

// storedStackSlots 把容器库存转换为带槽位下标的持久化记录（空槽省略）。
// 箱子船/箱子矿车与箱子驴/骡/羊驼共用同一套组件序列化。
func storedStackSlots(stacks []item.Stack) []playerItem {
	var items []playerItem
	for slot, stack := range stacks {
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if items == nil {
			items = make([]playerItem, 0, len(stacks)-slot)
		}
		items = append(items, playerItem{
			Slot: slot, Item: name, Count: stack.Count, Potion: stack.PotionID,
			Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
			Enchantments: storedEnchantments(stack.Enchantments),
			TrimPattern:  stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
			Components: storedComponents(stack.Components),
		})
	}
	return items
}

// loadStackSlots 把持久化槽位记录恢复到指定格数的库存；越界槽位与无效
// 物品被跳过，保留 potion/伤害/附魔/纹饰/组件。
func loadStackSlots(records []playerItem, slots int) []item.Stack {
	stacks := make([]item.Stack, slots)
	for _, stored := range records {
		if stored.Slot < 0 || stored.Slot >= len(stacks) || stored.Count <= 0 {
			continue
		}
		stack, err := item.FromName(stored.Item, stored.Count)
		if err != nil {
			continue
		}
		stack.PotionID = stored.Potion
		stack.Damage = stored.Damage
		stack.RepairCost = stored.RepairCost
		stack.CustomName = stored.CustomName
		stack.Enchantments = itemEnchantments(stored.Enchantments)
		applyStoredTrim(&stack, stored)
		applyStoredComponents(&stack, stored.Components)
		stacks[stored.Slot] = sanitizeStoredStack(stack)
	}
	return stacks
}

var r1509EntityJSONBufPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 8192))
	},
}

// saveEntities 把全部维度中的生物、掉落物与箭矢写入各自目录（原子写入）。
func (s *Server) saveEntities() error {
	s.entitySaveMu.Lock()
	defer s.entitySaveMu.Unlock()
	type dimFile struct {
		dim       world.Dimension
		mobs      []mobRecord
		items     []itemRecord
		arrows    []arrowRecord
		xpOrbs    []xpOrbRecord
		vehicles  []vehicleRecord
		falling   []fallingBlockRecord
		paintings []paintingRecord
		crystals  []crystalRecord
		frames    []frameRecord
		displays  []displayRecord
		aeClouds  []areaEffectCloudRecord
	}
	files := make(map[world.Dimension]*dimFile, 3)
	get := func(dim world.Dimension) *dimFile {
		file := files[dim]
		if file == nil {
			file = &dimFile{dim: dim}
			files[dim] = file
		}
		return file
	}

	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil {
			continue
		}
		if m.PassengerParentID != 0 {
			if parent := s.mobs[m.PassengerParentID]; parent != nil && !parent.Dead {
				continue // 已递归保存到父实体 Passengers 字段
			}
			if _, tracked := s.entityPassengers[m.PassengerParentID]; tracked {
				if _, _, _, _, exists := s.attachedParentPositionLocked(m.PassengerParentID); exists {
					continue // 已保存到非生物父实体 Passengers 字段
				}
			}
		}
		if m.Dead {
			continue
		}
		file := get(m.Dim)
		record := mobRecord{
			Type:                       mobKinds[m.Kind].name,
			UUID:                       r1509FormatUUIDHex(m.UUID),
			X:                          m.X,
			Y:                          m.Y,
			Z:                          m.Z,
			Yaw:                        m.Yaw,
			Pitch:                      m.Pitch,
			Health:                     m.Health,
			FireTicks:                  m.FireTicks,
			TicksFrozen:                m.TicksFrozen,
			AirTicks:                   savedMobAirTicks(m),
			Charged:                    m.Charged,
			Baby:                       m.Baby,
			AgeTicks:                   m.AgeTicks,
			LoveTicks:                  m.LoveTicks,
			BreedCooldown:              m.BreedCooldown,
			EggTicks:                   m.EggTicks,
			TadpoleAge:                 m.TadpoleAge,
			Trusting:                   m.Trusting,
			BatResting:                 m.BatResting,
			Size:                       m.Size,
			HorseJumpStrength:          m.HorseJumpStrength,
			Saddle:                     m.Saddle,
			Chest:                      m.Chest,
			LlamaStrength:              m.LlamaStrength,
			Storage:                    storedStackSlots(m.Storage),
			Sheared:                    m.Sheared,
			FrogVariant:                m.FrogVariant,
			AxolotlVariant:             m.AxolotlVariant,
			MooshroomVariant:           m.MooshroomVariant,
			CowVariant:                 uint8Ptr(m.CowVariant),
			PigVariant:                 uint8Ptr(m.PigVariant),
			ChickenVariant:             uint8Ptr(m.ChickenVariant),
			CatVariant:                 uint8Ptr(m.CatVariant),
			WolfVariant:                uint8Ptr(m.WolfVariant),
			WolfSoundVariant:           uint8Ptr(m.WolfSoundVariant),
			RabbitVariant:              uint8Ptr(m.RabbitVariant),
			ParrotVariant:              uint8Ptr(m.ParrotVariant),
			SheepColor:                 uint8Ptr(m.SheepColor),
			PandaVariant:               m.PandaVariant,
			PandaHiddenVariant:         m.PandaHiddenVariant,
			CarriedBlockStateID:        m.CarriedBlock,
			CarriedBlockState:          endermanCarriedBlockName(m.CarriedBlock),
			LifeTicks:                  m.LifeTicks,
			RaidCaptain:                m.RaidCaptain,
			PersistenceRequired:        m.PersistenceRequired,
			NoAI:                       m.NoAI,
			Invulnerable:               m.Invulnerable,
			Glowing:                    m.Glowing,
			CustomName:                 m.CustomName,
			CustomNameVisible:          m.CustomNameVisible,
			LeashHolder:                leashHolderHex(m.LeashHolder),
			Tamed:                      m.Tamed,
			Sitting:                    m.Sitting,
			Owner:                      m.Owner,
			Equipment:                  storedMobEquipment(m),
			ArmorStand:                 storedArmorStand(m),
			MannequinConfigured:        true,
			MannequinHiddenLayers:      storedMannequinHiddenLayers(m),
			MannequinMainHand:          m.MannequinMainHand,
			MannequinPose:              m.MannequinPose,
			MannequinImmovable:         m.MannequinImmovable,
			MannequinDescription:       storedMannequinDescription(m),
			MannequinHideDesc:          m.MannequinHideDesc,
			MannequinProfileName:       m.MannequinProfileName,
			MannequinProfileUUID:       hex.EncodeToString(m.MannequinProfileUUID[:]),
			MannequinProfileProperties: append([]profileProperty(nil), m.mannequinProfileProperties()...),
			Trades:                     storedMerchantOffers(m.TradeOffers),
			TradeXP:                    m.TradeXP,
			TradeLevel:                 m.TradeLevel,
			TradeRestockAt:             m.TradeRestockAt,
			Profession:                 m.Profession,
			JobSite:                    storedMobJobSite(m),
		}
		switch m.Kind {
		case mobAllay:
			record.AllayHeld = storedMobHeldItem(m.AllayHeld)
			record.AllayHeldTicks = m.AllayHeldTicks
			record.DuplicationCooldown = m.DuplicationCooldown
		case mobCopperGolem:
			record.CopperHeld = storedMobHeldItem(m.CopperHeld)
			record.CopperWeatherState = m.CopperWeatherState
			weatherAt := m.CopperWeatherAt
			record.CopperWeatherAt = &weatherAt
			record.CopperWaxed = m.CopperWaxed
		case mobCat:
			color := m.CatCollarColor
			record.CatCollarColor = &color
		case mobArmadillo:
			record.ArmadilloState = uint8(m.ArmadilloState)
			record.ArmadilloPeekTicks = m.ArmadilloPeekTicks
		case mobCamel:
			record.CamelDashCooldown = m.CamelDashCooldown
		case mobVillager:
			record.Gossips = storedVillagerGossips(&m.Gossips)
			record.LastGossipDecayTime = m.LastGossipDecayTime
			record.LastVillagerGossipTime = m.LastVillagerGossipTime
			record.VillagerGossipName = m.VillagerGossipName
			record.VillagerGossipReputation = m.VillagerGossipReputation
			record.VillagerGossipTicks = m.VillagerGossipTicks
		}
		record.MotionX, record.MotionY, record.MotionZ = m.MotionX, m.MotionY, m.MotionZ
		record.Passengers = storedMobPassengers(m.MobPassengers)
		file.mobs = append(file.mobs, record)
	}
	for _, e := range s.items {
		name, ok := registry.ItemName(e.Stack.ItemID)
		if !ok {
			continue
		}
		file := get(e.Dim)
		file.items = append(file.items, itemRecord{
			Item:  name,
			Count: e.Stack.Count,
			UUID:  hex.EncodeToString(e.UUID[:]),
			X:     e.X,
			Y:     e.Y,
			Z:     e.Z,
			VelX:  e.VelX, VelY: e.VelY, VelZ: e.VelZ,
			AgeTicks:    e.AgeTicks,
			PickupDelay: e.PickupDelayTicks,
			Potion:      e.Stack.PotionID, Damage: e.Stack.Damage,
			RepairCost: e.Stack.RepairCost, CustomName: e.Stack.CustomName,
			Enchantments: storedEnchantments(e.Stack.Enchantments),
			TrimPattern:  e.Stack.TrimPattern, TrimMaterial: e.Stack.TrimMaterial,
			Components: storedComponents(e.Stack.Components),
		})
	}
	for _, a := range s.arrows {
		file := get(a.Dim)
		file.arrows = append(file.arrows, arrowRecord{
			UUID:     hex.EncodeToString(a.UUID[:]),
			X:        a.X,
			Y:        a.Y,
			Z:        a.Z,
			VelX:     a.VelX,
			VelY:     a.VelY,
			VelZ:     a.VelZ,
			Damage:   a.Damage,
			AgeTicks: a.AgeTicks,
			Potion:   a.PotionID,
		})
	}
	for _, o := range s.xpOrbs {
		file := get(o.Dim)
		file.xpOrbs = append(file.xpOrbs, xpOrbRecord{
			UUID:     hex.EncodeToString(o.UUID[:]),
			X:        o.X,
			Y:        o.Y,
			Z:        o.Z,
			VelX:     o.VelX,
			VelY:     o.VelY,
			VelZ:     o.VelZ,
			Value:    o.Value,
			Count:    o.Count,
			AgeTicks: o.AgeTicks,
		})
	}
	for _, f := range s.fallingBlocks {
		if f == nil {
			continue
		}
		name, ok := s.blockNameOf(f.State)
		if !ok {
			continue
		}
		file := get(f.Dim)
		file.falling = append(file.falling, fallingBlockRecord{
			Block: name, UUID: hex.EncodeToString(f.UUID[:]),
			X: f.X, Y: f.Y, Z: f.Z, VelY: f.VelY, AgeTicks: f.Age,
			HurtEntities:          f.HurtEntities,
			FallDamagePerDistance: f.FallDamagePerDistance,
			FallDamageMax:         f.FallDamageMax,
		})
	}
	for _, v := range s.vehicles {
		if v == nil {
			continue
		}
		file := get(v.Dim)
		record := vehicleRecord{
			Item: v.ItemName, UUID: hex.EncodeToString(v.UUID[:]),
			X: v.X, Y: v.Y, Z: v.Z, Yaw: v.Yaw, Pitch: v.Pitch,
			VelX: v.VelX, VelY: v.VelY, VelZ: v.VelZ, OnGround: v.OnGround,
			Fuel: v.Fuel, PushX: v.PushX, PushZ: v.PushZ,
		}
		if len(v.Storage) > 0 {
			record.Storage = storedStackSlots(v.Storage)
		}
		file.vehicles = append(file.vehicles, record)
	}
	for _, f := range s.frames {
		if f == nil {
			continue
		}
		record := frameRecord{
			UUID: hex.EncodeToString(f.UUID[:]), X: f.X, Y: f.Y, Z: f.Z,
			Direction: int(f.Direction), Rotation: f.Rotation & 7, Glow: f.Glow,
			Passengers: storedMobPassengers(s.entityPassengers[f.ID]),
		}
		if content := frameItemStack(f); !content.IsEmpty() {
			name, ok := registry.ItemName(content.ItemID)
			if !ok {
				continue
			}
			record.Item = name
			record.Potion = content.PotionID
			record.Damage = content.Damage
			record.RepairCost = content.RepairCost
			record.CustomName = content.CustomName
			record.Enchantments = storedEnchantments(content.Enchantments)
			record.TrimPattern = content.TrimPattern
			record.TrimMaterial = content.TrimMaterial
			record.Components = storedComponents(content.Components)
		}
		file := get(f.Dim)
		file.frames = append(file.frames, record)
	}
	for _, d := range s.displays {
		if d == nil {
			continue
		}
		record := displayRecord{
			Type: displayTypeName(d.Kind), UUID: hex.EncodeToString(d.UUID[:]),
			DisplayConfigured: true,
			Passengers:        storedMobPassengers(s.entityPassengers[d.ID]),
			X:                 d.X, Y: d.Y, Z: d.Z,
			TeleportDuration: d.TeleportDuration, InterpolationDuration: d.InterpolationDuration,
			StartInterpolation: d.StartInterpolation,
			Translation:        d.Translation, Scale: d.Scale,
			LeftRotation: d.LeftRotation, RightRotation: d.RightRotation,
			Billboard: d.Billboard, Brightness: d.Brightness,
			ViewRange: d.ViewRange, ShadowRadius: d.ShadowRadius, ShadowStrength: d.ShadowStrength,
			Width: d.Width, Height: d.Height, GlowColorOverride: d.GlowColorOverride,
			TextJSON: d.TextJSON, TextLineWidth: d.TextLineWidth,
			TextBackground: d.TextBackground, TextOpacity: d.TextOpacity,
			TextSeeThrough: d.TextSeeThrough,
			ItemDisplay:    d.ItemDisplay,
		}
		if d.Kind == displayInteraction {
			record.InteractionResponse = d.InteractionResponse
			if d.Attack != nil {
				record.Attack = &interactionActionRecord{
					Player:    hex.EncodeToString(d.Attack.PlayerUUID[:]),
					Timestamp: d.Attack.Timestamp,
				}
			}
			if d.Interaction != nil {
				record.Interaction = &interactionActionRecord{
					Player:    hex.EncodeToString(d.Interaction.PlayerUUID[:]),
					Timestamp: d.Interaction.Timestamp,
				}
			}
		}
		if !d.Item.IsEmpty() {
			if name, ok := registry.ItemName(d.Item.ItemID); ok {
				record.Item = &playerItem{
					Item: name, Count: d.Item.Count, Potion: d.Item.PotionID,
					Damage: d.Item.Damage, RepairCost: d.Item.RepairCost,
					CustomName:   d.Item.CustomName,
					Enchantments: storedEnchantments(d.Item.Enchantments),
					TrimPattern:  d.Item.TrimPattern, TrimMaterial: d.Item.TrimMaterial,
					Components: storedComponents(d.Item.Components),
				}
			}
		}
		if d.Kind == displayBlock {
			record.BlockStateID = d.BlockState
			if name, props, ok := registry.StateProps(d.BlockState); ok {
				record.BlockState = name
				record.BlockProperties = cloneProps(props)
			}
		}
		file := get(d.Dim)
		file.displays = append(file.displays, record)
	}
	for _, cloud := range s.areaEffectClouds {
		if cloud == nil {
			continue
		}
		record := areaEffectCloudRecord{
			UUID: hex.EncodeToString(cloud.UUID[:]), X: cloud.x, Y: cloud.y, Z: cloud.z,
			Radius: cloud.radius, Age: cloud.age, Remaining: cloud.remaining,
			OwnerID: cloud.ownerID, Configured: cloud.configured, MaxRadius: cloud.maxRadius,
			RadiusPerTick: cloud.radiusPerTick, WaitTicks: cloud.waitTicks,
			ReapplyTicks: cloud.reapplyTicks, Damage: cloud.damage, PotionScale: cloud.potionScale,
			SpawnParticle: cloud.spawnParticle, ParticleColor: cloud.particleColor, ParticlePower: cloud.particlePower, ParticleScale: cloud.particleScale, Harmless: cloud.harmless,
		}
		for _, effect := range cloud.effects {
			record.Effects = append(record.Effects, effectRecord{
				ID: effect.ID, Duration: effect.Duration, Amplifier: effect.Amplifier,
			})
		}
		file := get(cloud.dim)
		file.aeClouds = append(file.aeClouds, record)
	}
	for _, crystal := range s.dragonCrystals {
		if crystal == nil || crystal.Dead {
			continue
		}
		file := get(crystal.Dim)
		showBottom := !crystal.HideBottom
		var beamTarget *[3]int
		if crystal.BeamTarget != nil {
			bt := *crystal.BeamTarget
			beamTarget = &bt
		}
		file.crystals = append(file.crystals, crystalRecord{
			UUID: hex.EncodeToString(crystal.UUID[:]), X: crystal.X, Y: crystal.Y, Z: crystal.Z,
			ShowBottom: &showBottom,
			BeamTarget: beamTarget,
			Passengers: storedMobPassengers(s.entityPassengers[crystal.ID]),
		})
	}
	var variantNames []string
	if len(s.paintings) > 0 {
		variantNames = registry.SyncEntryNames("minecraft:painting_variant")
	}
	for _, p := range s.paintings {
		if p == nil {
			continue
		}
		variant := ""
		if p.Variant >= 0 && int(p.Variant) < len(variantNames) {
			variant = variantNames[p.Variant]
		}
		file := get(p.Dim)
		file.paintings = append(file.paintings, paintingRecord{
			UUID: hex.EncodeToString(p.UUID[:]), X: p.X, Y: p.Y, Z: p.Z,
			Direction: int(p.Direction), Variant: variant,
			Passengers: storedMobPassengers(s.entityPassengers[p.ID]),
		})
	}
	s.entityMu.Unlock()

	buf := r1509EntityJSONBufPool.Get().(*bytes.Buffer)
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	var firstErr error
	for _, file := range files {
		buf.Reset()
		err := enc.Encode(entityFile{Mobs: file.mobs, Items: file.items, Arrows: file.arrows, XPOrbs: file.xpOrbs, Vehicles: file.vehicles, Falling: file.falling, Paintings: file.paintings, Crystals: file.crystals, Frames: file.frames, Displays: file.displays, AEClouds: file.aeClouds})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		path := s.entityFilePath(file.dim)
		// 与 players.json 一致走 writeAtomicFile：临时文件先 fsync 再 rename。
		// 直接 os.WriteFile + rename 只保证名字替换的原子性，掉电/强制终止后
		// 可能出现“entities.json 存在但为空或被截断”的损坏存档。
		if err := writeAtomicFileWithBackup(path, buf.Bytes(), 0o644); err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("写入 %s：%w", path, err)
			}
		}
	}
	if buf.Cap() <= r1509MaxPooledJSONBufCap {
		r1509EntityJSONBufPool.Put(buf)
	}
	return firstErr
}

// loadEntitiesFor 从维度的实体文件恢复生物与掉落物。文件不存在时不做任何事；
// 未知类型与损坏的条目会被跳过（只记录警告）。
func (s *Server) loadEntitiesFor(dim world.Dimension) error {
	path := s.entityFilePath(dim)
	var file entityFile
	if _, err := loadJSONWithBackup(path, &file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	kindByName := mobKindByNameCache()

	restored := 0
	restoredItems := 0
	restoredArrows := 0
	restoredOrbs := 0
	restoredVehicles := 0
	restoredFalling := 0
	restoredPaintings := 0
	restoredCrystals := 0
	restoredFrames := 0
	restoredDisplays := 0
	restoredAEClouds := 0
	const (
		maxLoadedMobs          = 16384
		maxLoadedItems         = 16384
		maxLoadedArrows        = 8192
		maxLoadedXPOrbs        = 8192
		maxLoadedVehicles      = 4096
		maxLoadedFallingBlocks = 4096
		maxLoadedPaintings     = 4096
		maxLoadedCrystals      = 1024
		maxLoadedFrames        = 8192
		maxLoadedDisplays      = 8192
		maxLoadedAEClouds      = 2048
		maxLoadedCloudEffects  = 64
	)
	s.entityMu.Lock()
	for _, record := range file.Mobs {
		if restored >= maxLoadedMobs {
			break
		}
		kind, ok := kindByName[record.Type]
		if !ok {
			slog.Warn("跳过不支持的生物类型", "type", record.Type)
			continue
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			slog.Warn("跳过坐标无效的生物记录", "type", record.Type)
			continue
		}
		typeID, ok := s.mobTypeIDs[kind]
		if !ok {
			slog.Warn("生物类型注册表缺失，跳过", "type", record.Type)
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			slog.Warn("生物的 UUID 无效，重新生成", "uuid", record.UUID, "error", uuidErr)
			uuid = newEntityUUID()
		}
		stats := mobKinds[kind]
		size := 0
		maxHealth := stats.health
		if kind == mobWolf && record.Tamed {
			// 驯服狼的存档上限是 20；旧版本只能存 ≤8，仍保持原当前生命。
			maxHealth = wolfTamedMaxHealth
		}
		if kind == mobMagmaCube {
			size = clampStoredInt(record.Size, 1, 4)
			if size == 0 {
				size = 2
			}
			maxHealth = float32(size * size * 4)
		}
		if kind == mobSlime && record.Size > 0 {
			// 原版 Slime 的 Size 同样是实体 NBT 字段；Slime 最大生命为
			// size²（MagmaCube 才是 size²×4）。旧存档缺少 Size 时保持 0，
			// 与旧版本“不分裂”的行为一致。
			size = clampStoredInt(record.Size, 1, 4)
			maxHealth = float32(size * size)
		}
		health := record.Health
		if !finiteFloat(float64(health)) || health <= 0 || health > maxHealth {
			health = maxHealth
		}
		yaw, pitch := record.Yaw, record.Pitch
		if !finiteFloat(float64(yaw)) {
			yaw = 0
		}
		if !finiteFloat(float64(pitch)) {
			pitch = 0
		}
		m := &mob{
			ID:                s.entityIDs.Add(1),
			UUID:              uuid,
			TypeID:            typeID,
			Kind:              kind,
			Dim:               dim,
			X:                 record.X,
			Y:                 record.Y,
			Z:                 record.Z,
			Yaw:               yaw,
			Pitch:             pitch,
			Health:            health,
			Size:              size,
			CustomName:        record.CustomName,
			CustomNameVisible: record.CustomNameVisible,
		}
		if kind == mobAllay {
			m.AllayHeld = loadMobHeldItem(record.AllayHeld)
			if !m.AllayHeld.IsEmpty() {
				m.AllayHeldTicks = clampStoredInt(record.AllayHeldTicks, 0, allayDeliveryTicks)
			}
			m.DuplicationCooldown = clampStoredInt(record.DuplicationCooldown, 0, allayDuplicationCooldownTicks)
		}
		if kind == mobCopperGolem {
			m.CopperWeatherState = min(record.CopperWeatherState, copperGolemWeatherOxidized)
			m.CopperWaxed = record.CopperWaxed
			m.CopperWeatherAt = copperGolemWeatherAtUnset
			if record.CopperWeatherAt != nil {
				value := *record.CopperWeatherAt
				switch {
				case value == copperGolemWeatherAtWaxed:
					m.CopperWaxed = true
				case value == copperGolemWeatherAtUnset:
					m.CopperWeatherAt = copperGolemWeatherAtUnset
				case value >= 0:
					m.CopperWeatherAt = value
				}
			}
			// 打蜡与原版 next_weather_age=-2 必须一致：只保存 waxed=true 的
			// 旧/手写存档也按打蜡恢复，避免重载后继续氧化。
			if m.CopperWaxed {
				m.CopperWeatherAt = copperGolemWeatherAtWaxed
			} else if m.CopperWeatherAt == copperGolemWeatherAtWaxed {
				m.CopperWeatherAt = copperGolemWeatherAtUnset
			}
			m.CopperHeld = loadMobHeldItem(record.CopperHeld)
		}
		if raw := strings.TrimSpace(record.LeashHolder); raw != "" {
			if decoded, err := hex.DecodeString(raw); err == nil && len(decoded) == 16 {
				copy(m.LeashHolder[:], decoded)
			}
		}
		// 着火时长限幅（异常存档不会让生物永久燃烧）。
		m.FireTicks = clampStoredInt(record.FireTicks, 0, maxStoredFireTicks)
		// 冻结 tick 限幅到原版 getTicksRequiredToFreeze（0–140），越界存档
		// 不会让生物一载入就处于“完全冻结”的伤害结算状态。
		m.TicksFrozen = clampStoredInt(record.TicksFrozen, 0, mobFreezeTicksRequired)
		if record.AirTicks != nil {
			m.AirTicks = clampStoredInt(*record.AirTicks, -20, 4800)
			m.AirSynced = int32(m.AirTicks)
		}
		if kind == mobCreeper {
			m.Charged = record.Charged
		}
		if isHorseJumpMob(kind) && record.HorseJumpStrength > 0 &&
			finiteFloat(record.HorseJumpStrength) {
			// 原版 AbstractHorse 的 jump_strength 属性范围 0.4–1.0；
			// 越界存档夹到合法范围，0（缺字段）保留给 horseJumpStrength
			// 回退到种类基础值。
			m.HorseJumpStrength = min(max(record.HorseJumpStrength, 0.4), 1.0)
		}
		// 幼年标记只对可成长生物生效；成长计时缺省补满。
		if record.Baby && mobKinds[kind].ageable {
			m.Baby = true
			m.AgeTicks = clampStoredInt(record.AgeTicks, 1, mobBabyGrowTicks)
		}
		if mobKinds[kind].ageable && !m.Baby {
			m.LoveTicks = clampStoredInt(record.LoveTicks, 0, mobLoveTicks)
			m.BreedCooldown = clampStoredInt(record.BreedCooldown, 0, mobBreedCooldownTicks)
		}
		if kind == mobChicken {
			m.EggTicks = clampStoredInt(record.EggTicks, 1, mobChickenEggMaxTicks)
		}
		if kind == mobTadpole && record.TadpoleAge > 0 {
			m.TadpoleAge = clampStoredInt(record.TadpoleAge, 0, mobTadpoleGrowTicks)
		}
		if kind == mobOcelot {
			m.Trusting = record.Trusting
		}
		if kind == mobBat {
			m.BatResting = record.BatResting
		}
		if kind == mobPanda {
			m.PandaVariant = min(record.PandaVariant, 6)
			m.PandaHiddenVariant = min(record.PandaHiddenVariant, 6)
		}
		if kind == mobEnderman {
			if record.CarriedBlockStateID != 0 {
				if _, ok := registry.BlockNameByState(record.CarriedBlockStateID); ok {
					m.CarriedBlock = record.CarriedBlockStateID
				}
			}
			if m.CarriedBlock == 0 && record.CarriedBlockState != "" {
				if state, ok := registry.BlockStateIDs[record.CarriedBlockState]; ok {
					m.CarriedBlock = state
				}
			}
		}
		if kind == mobArmorStand {
			// 旧存档缺少 armor_stand 时使用 defineSynchedData 的默认 flags/姿态。
			m.ArmorStandPose = armorStandDefaultPose()
			if record.ArmorStand != nil {
				saved := record.ArmorStand
				m.ArmorStandInvisible = saved.Invisible
				m.ArmorStandDisabledSlots = saved.DisabledSlots
				m.ArmorStandFlags = 0
				if saved.Small {
					m.ArmorStandFlags |= armorStandFlagSmall
				}
				if saved.ShowArms {
					m.ArmorStandFlags |= armorStandFlagShowArms
				}
				if saved.NoBasePlate {
					m.ArmorStandFlags |= armorStandFlagNoBasePlate
				}
				if saved.Marker {
					m.ArmorStandFlags |= armorStandFlagMarker
				}
				m.ArmorStandPose = [6][3]float32{
					finiteFloat32Array3(saved.Pose.Head, [3]float32{}),
					finiteFloat32Array3(saved.Pose.Body, [3]float32{}),
					finiteFloat32Array3(saved.Pose.LeftArm, [3]float32{}),
					finiteFloat32Array3(saved.Pose.RightArm, [3]float32{}),
					finiteFloat32Array3(saved.Pose.LeftLeg, [3]float32{}),
					finiteFloat32Array3(saved.Pose.RightLeg, [3]float32{}),
				}
			}
		}
		if kind == mobMannequin {
			// 旧存档没有 mannequin_configured，保持官方默认值；新存档
			// 使用完整快照，因此全部隐藏、left hand、隐藏描述也能恢复。
			m.MannequinLayers = 0x7F
			m.MannequinMainHand = 1
			m.MannequinDescription = "entity.minecraft.mannequin.label"
			if record.MannequinConfigured {
				// 存档字段沿用 hidden_layers 位掩码，读取时取反为可见掩码。
				m.MannequinLayers = mannequinVisibleLayersFromHidden(record.MannequinHiddenLayers)
				m.MannequinMainHand = record.MannequinMainHand
				m.MannequinPose = record.MannequinPose
				m.MannequinImmovable = record.MannequinImmovable
				m.MannequinDescription = record.MannequinDescription
				m.MannequinHideDesc = record.MannequinHideDesc
				m.MannequinProfileName = record.MannequinProfileName
				m.setMannequinProfileProperties(sanitizeProfileProperties(record.MannequinProfileProperties))
				if decoded, err := parseMobUUID(record.MannequinProfileUUID); err == nil {
					m.MannequinProfileUUID = decoded
				}
			}
			m.normalizeMannequinState()
		}
		if kind == mobVex {
			m.LifeTicks = clampStoredInt(record.LifeTicks, 1, 1200)
		}
		m.RaidCaptain = record.RaidCaptain
		m.PersistenceRequired = record.PersistenceRequired
		m.NoAI = record.NoAI
		m.Invulnerable = record.Invulnerable
		m.Glowing = record.Glowing
		// 可驯服生物（狼/猫/鹦鹉/鹦鹉螺）的驯服归属：狼铠等 body 装备
		// 只能由主人取下，因此必须随存档恢复。箱子驴/骡/羊驼的 Tamed
		// 也决定箱子窗口是否可打开；马/骆驼等可骑乘生物在上鞍时会被
		// 标记为已驯服（gmcs 简化），同样需要恢复，否则重载后按野生的
		// 反弃用规则消失。
		if isTamableMob(kind) || mobHasChestKind(kind) || isRideableMob(kind) {
			m.Tamed = record.Tamed
		}
		if isTamableMob(kind) || mobHasChestKind(kind) {
			m.Sitting = record.Sitting
			m.Owner = record.Owner
		}
		if isRideableMob(kind) {
			// 原版鞍是 SADDLE 装备槽；gmcs 用 m.Saddle 近似。读取只对
			// 可骑乘类型恢复，避免损坏存档给普通生物设置鞍。
			m.Saddle = record.Saddle
		}
		if mobHasChestKind(kind) {
			m.Chest = record.Chest
			if kind == mobLlama || kind == mobTraderLlama {
				m.LlamaStrength = clampStoredInt(record.LlamaStrength, 1, 5)
			}
			if m.Chest {
				m.Storage = loadStackSlots(record.Storage, mobChestStorageSlots(m))
			}
		}
		if kind == mobSheep {
			m.Sheared = record.Sheared
		}
		if kind == mobCat {
			// 旧存档没有项圈字段时按原版默认红色恢复；异常值限幅到 0–15。
			m.CatCollarColor = catCollarDefaultColor
			if record.CatCollarColor != nil {
				m.CatCollarColor = min(*record.CatCollarColor, uint8(15))
			}
		}
		if kind == mobArmadillo {
			state := armadilloState(record.ArmadilloState)
			switch state {
			case armadilloRolling, armadilloScared, armadilloUnrolling:
			default:
				// 未知/损坏的状态编号按 idle 恢复。
				state = armadilloIdle
			}
			m.ArmadilloState = state
			// 原版只保存 Armadillo.State，不保存威胁记忆与动画计时。为了让
			// 重载后的蜷缩状态不会在下一帧因 danger=0 立即展开，这里用满额危险
			// 记忆近似恢复；unrolling 则保持 danger=0 以允许动画自然结束。
			switch state {
			case armadilloRolling, armadilloScared:
				m.ArmadilloDangerTicks = armadilloDangerMemoryTicks
			}
			if state == armadilloScared {
				m.ArmadilloPeekTicks = clampStoredInt(record.ArmadilloPeekTicks, 1,
					armadilloPeekBaseTicks+armadilloPeekRandomTicks)
			}
		}
		if kind == mobCamel {
			m.CamelDashCooldown = clampStoredInt(record.CamelDashCooldown, 0, camelDashCooldownTicks)
		}
		if kind == mobFrog {
			m.FrogVariant = min(record.FrogVariant, frogVariantCold)
		}
		if kind == mobAxolotl {
			m.AxolotlVariant = min(record.AxolotlVariant, axolotlVariantBlue)
		}
		if kind == mobMooshroom {
			m.MooshroomVariant = min(record.MooshroomVariant, uint8(1))
		}
		switch kind {
		case mobCow:
			m.CowVariant = cowVariantTemperate
			if record.CowVariant != nil && *record.CowVariant < cowVariantCount {
				m.CowVariant = *record.CowVariant
			}
		case mobPig:
			m.PigVariant = pigVariantTemperate
			if record.PigVariant != nil && *record.PigVariant < pigVariantCount {
				m.PigVariant = *record.PigVariant
			}
		case mobChicken:
			m.ChickenVariant = chickenVariantTemperate
			if record.ChickenVariant != nil && *record.ChickenVariant < chickenVariantCount {
				m.ChickenVariant = *record.ChickenVariant
			}
		case mobCat:
			m.CatVariant = catVariantBlack
			if record.CatVariant != nil && *record.CatVariant < catVariantCount {
				m.CatVariant = *record.CatVariant
			}
		case mobWolf:
			m.WolfVariant = wolfVariantPale
			if record.WolfVariant != nil && *record.WolfVariant < wolfVariantCount {
				m.WolfVariant = *record.WolfVariant
			}
			m.WolfSoundVariant = wolfSoundVariantClassic
			if record.WolfSoundVariant != nil && *record.WolfSoundVariant < wolfSoundVariantCount {
				m.WolfSoundVariant = *record.WolfSoundVariant
			}
		case mobRabbit:
			m.RabbitVariant = rabbitVariantBrown
			if record.RabbitVariant != nil && validRabbitVariant(*record.RabbitVariant) {
				m.RabbitVariant = *record.RabbitVariant
			}
		case mobParrot:
			m.ParrotVariant = parrotVariantRedBlue
			if record.ParrotVariant != nil && *record.ParrotVariant < parrotVariantCount {
				m.ParrotVariant = *record.ParrotVariant
			}
		case mobSheep:
			m.SheepColor = sheepColorWhite
			if record.SheepColor != nil && *record.SheepColor < sheepColorCount {
				m.SheepColor = *record.SheepColor
			}
		}
		for _, stored := range record.Equipment {
			if stored.Slot < 0 || stored.Slot >= protocol.EquipmentSlotCount || stored.Count <= 0 {
				continue
			}
			stack, err := item.FromName(stored.Item, 1)
			if err != nil {
				continue
			}
			stack.Damage = stored.Damage
			stack.RepairCost = stored.RepairCost
			// 原版装备槽保存完整 ItemStack：药水、名称、纹饰与数据组件
			// 与耐久/附魔一样属于物品内容，不能只恢复物品 ID。
			stack.PotionID = stored.Potion
			stack.CustomName = stored.CustomName
			stack.Enchantments = itemEnchantments(stored.Enchantments)
			applyStoredTrim(&stack, stored)
			applyStoredComponents(&stack, stored.Components)
			m.Equipment[stored.Slot] = sanitizeStoredStack(stack)
		}
		if kind == mobVillager || kind == mobWanderingTrader {
			m.TradeOffers = loadMerchantOffers(record.Trades)
			m.TradeXP = max(0, record.TradeXP)
			m.TradeLevel = max(0, record.TradeLevel)
			m.TradeRestockAt = record.TradeRestockAt
			if kind == mobVillager {
				// 未知职业编号（新版本存档/损坏数据）回退为无业。
				m.Profession = record.Profession
				if m.Profession > villagerProfessionNitwit {
					m.Profession = villagerProfessionUnemployed
				}
				if len(record.JobSite) == 3 {
					jobSite := [3]int{record.JobSite[0], record.JobSite[1], record.JobSite[2]}
					if validStoredPosition(float64(jobSite[0]), float64(jobSite[1]), float64(jobSite[2])) {
						m.JobSite = jobSite
						m.HasJobSite = true
					}
				}
				m.Gossips = loadVillagerGossips(record.Gossips)
				now := s.worldAge.Load()
				m.LastGossipDecayTime = record.LastGossipDecayTime
				if m.LastGossipDecayTime < 0 || m.LastGossipDecayTime > now {
					m.LastGossipDecayTime = now
				}
				m.LastVillagerGossipTime = record.LastVillagerGossipTime
				if m.LastVillagerGossipTime < 0 || m.LastVillagerGossipTime > now {
					m.LastVillagerGossipTime = now
				}
				m.VillagerGossipName = record.VillagerGossipName
				m.VillagerGossipTicks = clampStoredInt(record.VillagerGossipTicks, 0, 1200)
				syncVillagerGossipSummaryLocked(m, "")
			}
			if len(m.TradeOffers) == 0 {
				m.TradeOffers = generateMerchantOffersForLevel(kind, m.Profession, m.TradeLevel, nil)
			}
		}
		m.HeadYaw = m.Yaw
		m.MotionX, m.MotionY, m.MotionZ = storedVelocity(record.MotionX), storedVelocity(record.MotionY), storedVelocity(record.MotionZ)
		s.mobs[m.ID] = m
		if m.Kind == mobCreaking && !m.CreakingSpawnChecked {
			s.creakingRestorePending.Store(true)
		}
		for i := range record.Passengers {
			if child := s.restoreMobPassengerLocked(&record.Passengers[i], dim, kindByName); child != nil {
				child.PassengerParentID = m.ID
				m.MobPassengers = append(m.MobPassengers, child)
			}
		}
		restored++
	}
	for _, record := range file.Items {
		if restoredItems >= maxLoadedItems {
			break
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			slog.Warn("跳过坐标无效的掉落物记录", "item", record.Item)
			continue
		}
		stack, itemErr := item.FromName(record.Item, record.Count)
		if itemErr != nil {
			slog.Warn("跳过无效的掉落物记录", "item", record.Item, "error", itemErr)
			continue
		}
		stack.PotionID = record.Potion
		stack.Damage = record.Damage
		stack.RepairCost = record.RepairCost
		stack.CustomName = record.CustomName
		stack.Enchantments = itemEnchantments(record.Enchantments)
		if item.IsValidTrim(record.TrimPattern, record.TrimMaterial) {
			stack.TrimPattern = record.TrimPattern
			stack.TrimMaterial = record.TrimMaterial
		}
		applyStoredComponents(&stack, record.Components)
		stack = sanitizeStoredStack(stack)
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			slog.Warn("掉落物的 UUID 无效，重新生成", "uuid", record.UUID, "error", uuidErr)
			uuid = newEntityUUID()
		}
		e := &itemEntity{
			ID:               s.entityIDs.Add(1),
			UUID:             uuid,
			Stack:            stack,
			Dim:              dim,
			X:                record.X,
			Y:                record.Y,
			Z:                record.Z,
			VelX:             storedVelocity(record.VelX),
			VelY:             storedVelocity(record.VelY),
			VelZ:             storedVelocity(record.VelZ),
			AgeTicks:         clampStoredInt(record.AgeTicks, 0, itemDespawnTicks),
			PickupDelayTicks: clampStoredInt(record.PickupDelay, 0, itemPickupDelayPlayer),
		}
		s.items[e.ID] = e
		restoredItems++
	}
	for _, record := range file.Arrows {
		if !s.arrowsEnabled || restoredArrows >= maxLoadedArrows {
			break
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			slog.Warn("跳过坐标无效的箭矢记录")
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			slog.Warn("箭矢的 UUID 无效，重新生成", "uuid", record.UUID, "error", uuidErr)
			uuid = newEntityUUID()
		}
		a := &arrowEntity{
			ID:       s.entityIDs.Add(1),
			UUID:     uuid,
			Dim:      dim,
			X:        record.X,
			Y:        record.Y,
			Z:        record.Z,
			VelX:     storedVelocity(record.VelX),
			VelY:     storedVelocity(record.VelY),
			VelZ:     storedVelocity(record.VelZ),
			Damage:   storedDamage(record.Damage),
			AgeTicks: clampStoredInt(record.AgeTicks, 0, arrowLifetimeTicks),
			PotionID: max(0, record.Potion),
		}
		s.arrows[a.ID] = a
		restoredArrows++
	}
	for _, record := range file.Vehicles {
		if restoredVehicles >= maxLoadedVehicles {
			break
		}
		kind, ok := vehicleSpec(record.Item)
		if !ok {
			slog.Warn("跳过不支持的载具记录", "item", record.Item)
			continue
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			slog.Warn("跳过坐标无效的载具记录", "item", record.Item)
			continue
		}
		entityName := vehicleEntityName(record.Item)
		typeID, ok := s.vehicleTypeID(entityName)
		if !ok {
			slog.Warn("载具实体类型缺失，跳过", "type", entityName)
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			uuid = newEntityUUID()
		}
		yaw, pitch := record.Yaw, record.Pitch
		if !finiteFloat(float64(yaw)) {
			yaw = 0
		}
		if !finiteFloat(float64(pitch)) || pitch < -90 || pitch > 90 {
			pitch = 0
		}
		v := &vehicle{
			ID: s.entityIDs.Add(1), UUID: uuid, TypeID: typeID, Kind: kind,
			ItemName: record.Item, Dim: dim, X: record.X, Y: record.Y, Z: record.Z,
			Yaw: yaw, Pitch: pitch,
			VelX: storedVelocity(record.VelX), VelY: storedVelocity(record.VelY),
			VelZ: storedVelocity(record.VelZ), OnGround: record.OnGround,
			Fuel: clampStoredInt(record.Fuel, 0, furnaceMinecartMaxFuel),
		}
		if finiteFloat(record.PushX) && finiteFloat(record.PushZ) {
			v.PushX, v.PushZ = record.PushX, record.PushZ
		}
		if slots := vehicleTransferSlots(record.Item); slots > 0 {
			v.Storage = make([]item.Stack, slots)
			for _, stored := range record.Storage {
				if stored.Slot < 0 || stored.Slot >= len(v.Storage) || stored.Count <= 0 {
					continue
				}
				stack, err := item.FromName(stored.Item, stored.Count)
				if err != nil {
					continue
				}
				stack.PotionID = stored.Potion
				stack.Damage = stored.Damage
				stack.RepairCost = stored.RepairCost
				stack.CustomName = stored.CustomName
				stack.Enchantments = itemEnchantments(stored.Enchantments)
				applyStoredTrim(&stack, stored)
				applyStoredComponents(&stack, stored.Components)
				v.Storage[stored.Slot] = sanitizeStoredStack(stack)
			}
		}
		if s.vehicles == nil {
			s.vehicles = make(map[int32]*vehicle)
		}
		s.vehicles[v.ID] = v
		restoredVehicles++
	}
	for _, record := range file.AEClouds {
		if restoredAEClouds >= maxLoadedAEClouds {
			break
		}
		if !validStoredPosition(record.X, record.Y, record.Z) || record.Radius < 0 ||
			!finiteFloat(record.Radius) || !finiteFloat(record.RadiusPerTick) ||
			!finiteFloat(record.MaxRadius) || record.MaxRadius < 0 ||
			!finiteFloat(record.Damage) || record.Damage < 0 ||
			!finiteFloat(record.PotionScale) || record.PotionScale < 0 ||
			!finiteFloat(float64(record.ParticlePower)) || record.ParticlePower < 0 ||
			!finiteFloat(float64(record.ParticleScale)) || record.ParticleScale < 0 ||
			record.Remaining < 1 {
			continue
		}
		const maxAECloudRemaining = 2_400_000
		cloud := &dragonBreathCloud{
			UUID: newEntityUUID(), dim: dim, x: record.X, y: record.Y, z: record.Z,
			radius: record.Radius, age: max(record.Age, 0),
			remaining: clampStoredInt(int(record.Remaining), 1, maxAECloudRemaining),
			ownerID:   record.OwnerID, configured: record.Configured,
			maxRadius: record.MaxRadius, radiusPerTick: record.RadiusPerTick,
			waitTicks:    clampStoredInt(int(record.WaitTicks), 0, maxAECloudRemaining),
			reapplyTicks: clampStoredInt(int(record.ReapplyTicks), 1, maxAECloudRemaining),
			damage:       record.Damage, potionScale: record.PotionScale,
			spawnParticle: record.SpawnParticle, particleColor: record.ParticleColor, particlePower: record.ParticlePower, particleScale: record.ParticleScale, harmless: record.Harmless,
		}
		if cloud.spawnParticle == "" {
			cloud.spawnParticle = "minecraft:dragon_breath"
		}
		if uuid, uuidErr := parseMobUUID(record.UUID); uuidErr == nil {
			cloud.UUID = uuid
		}
		for _, effect := range record.Effects {
			if len(cloud.effects) >= maxLoadedCloudEffects {
				break
			}
			if effect.ID < 0 || effect.ID >= mobEffectCount {
				continue
			}
			cloud.effects = append(cloud.effects, registry.PotionEffect{
				ID:        effect.ID,
				Duration:  int32(clampStoredInt(int(effect.Duration), 1, 1_200_000)),
				Amplifier: int32(clampStoredInt(int(effect.Amplifier), 0, 255)),
			})
		}
		cloud.ID = s.entityIDs.Add(1)
		if s.areaEffectClouds == nil {
			s.areaEffectClouds = make([]*dragonBreathCloud, 0, 4)
		}
		s.areaEffectClouds = append(s.areaEffectClouds, cloud)
		restoredAEClouds++
	}
	for _, record := range file.Crystals {
		if restoredCrystals >= maxLoadedCrystals {
			break
		}
		if s.endCrystalTypeID == 0 || !validStoredPosition(record.X, record.Y, record.Z) {
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			uuid = newEntityUUID()
		}
		crystal := &endCrystal{
			ID: s.entityIDs.Add(1), UUID: uuid, Dim: dim,
			X: record.X, Y: record.Y, Z: record.Z,
		}
		if record.ShowBottom != nil {
			crystal.HideBottom = !*record.ShowBottom
		}
		if record.BeamTarget != nil {
			bt := *record.BeamTarget
			crystal.BeamTarget = &bt
		}
		s.dragonCrystals = append(s.dragonCrystals, crystal)
		s.restoreAttachedPassengersLocked(record.Passengers, dim, crystal.ID, kindByName)
		restoredCrystals++
	}
	for _, record := range file.Paintings {
		if restoredPaintings >= maxLoadedPaintings {
			break
		}
		if s.paintingTypeID == 0 || !validStoredPosition(record.X, record.Y, record.Z) {
			continue
		}
		variant, ok := registry.SyncEntryID("minecraft:painting_variant", record.Variant)
		// 画只允许水平朝向（HangingEntity 的 facing 必须是非垂直轴）。
		if !ok || record.Direction < 2 || record.Direction > 5 {
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			uuid = newEntityUUID()
		}
		p := &paintingEntity{
			ID: s.entityIDs.Add(1), UUID: uuid, Dim: dim, X: record.X, Y: record.Y, Z: record.Z,
			Direction: byte(record.Direction), Variant: variant,
		}
		if s.paintings == nil {
			s.paintings = make(map[int32]*paintingEntity)
		}
		s.paintings[p.ID] = p
		s.addPaintingChunkIndexLocked(p)
		s.restoreAttachedPassengersLocked(record.Passengers, dim, p.ID, kindByName)
		restoredPaintings++
	}
	for _, record := range file.Frames {
		if restoredFrames >= maxLoadedFrames {
			break
		}
		if s.itemFrameTypeID == 0 || !validStoredPosition(record.X, record.Y, record.Z) ||
			record.Direction < 0 || record.Direction > 5 || record.Rotation < 0 || record.Rotation > 7 {
			continue
		}
		var content item.Stack
		if record.Item != "" {
			content = r1509LoadSingleStack(playerItem{
				Item: record.Item, Count: 1, Potion: record.Potion,
				Damage: record.Damage, RepairCost: record.RepairCost,
				CustomName: record.CustomName, Enchantments: record.Enchantments,
				TrimPattern: record.TrimPattern, TrimMaterial: record.TrimMaterial,
				Components: record.Components,
			})
			if content.IsEmpty() {
				continue
			}
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			uuid = newEntityUUID()
		}
		f := &frameEntity{
			ID: s.entityIDs.Add(1), UUID: uuid, Dim: dim,
			X: record.X, Y: record.Y, Z: record.Z,
			Direction: byte(record.Direction), Glow: record.Glow,
			Rotation: record.Rotation,
		}
		setFrameItem(f, content)
		if s.frames == nil {
			s.frames = make(map[int32]*frameEntity)
		}
		s.frames[f.ID] = f
		s.restoreAttachedPassengersLocked(record.Passengers, dim, f.ID, kindByName)
		restoredFrames++
	}
	for _, record := range file.Displays {
		if restoredDisplays >= maxLoadedDisplays {
			break
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			continue
		}
		kind, ok := displayKindFromName(record.Type)
		if !ok || s.displayTypeID(kind) == 0 {
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			uuid = newEntityUUID()
		}
		d := newDisplayEntity(s.entityIDs.Add(1), uuid, dim, kind, record.X, record.Y, record.Z)
		configured := record.DisplayConfigured
		has := func(field string) bool { return configured || record.hasField(field) }
		if has("teleport_duration") {
			d.TeleportDuration = int32(clampStoredInt(int(record.TeleportDuration), 0, 59))
		}
		if has("interpolation_duration") {
			d.InterpolationDuration = int32(clampStoredInt(int(record.InterpolationDuration), 0, 1<<30))
		}
		if has("start_interpolation") {
			d.StartInterpolation = int32(clampStoredInt(int(record.StartInterpolation), 0, 1<<30))
		}
		if has("translation") {
			d.Translation = finiteFloat32Array3(record.Translation, [3]float32{})
		}
		if has("scale") {
			d.Scale = finiteFloat32Array3(record.Scale, [3]float32{1, 1, 1})
		}
		if has("left_rotation") {
			d.LeftRotation = finiteFloat32Array4(record.LeftRotation, [4]float32{0, 0, 0, 1})
		}
		if has("right_rotation") {
			d.RightRotation = finiteFloat32Array4(record.RightRotation, [4]float32{0, 0, 0, 1})
		}
		if record.Billboard <= 3 && has("billboard") {
			d.Billboard = record.Billboard
		}
		if has("brightness") {
			d.Brightness = record.Brightness
		}
		if has("view_range") && finiteFloat(float64(record.ViewRange)) && record.ViewRange > 0 {
			d.ViewRange = record.ViewRange
		}
		if has("shadow_radius") &&
			finiteFloat(float64(record.ShadowRadius)) && record.ShadowRadius >= 0 {
			d.ShadowRadius = record.ShadowRadius
		}
		if has("shadow_strength") &&
			finiteFloat(float64(record.ShadowStrength)) && record.ShadowStrength >= 0 {
			d.ShadowStrength = record.ShadowStrength
		}
		if kind == displayInteraction {
			if has("width") && finiteFloat(float64(record.Width)) && record.Width > 0 {
				d.Width = record.Width
			}
			if has("height") && finiteFloat(float64(record.Height)) && record.Height > 0 {
				d.Height = record.Height
			}
			if has("response") {
				d.InteractionResponse = record.InteractionResponse
			}
			d.Attack = restoredInteractionAction(record.Attack)
			d.Interaction = restoredInteractionAction(record.Interaction)
		} else {
			if has("width") && finiteFloat(float64(record.Width)) && record.Width >= 0 {
				d.Width = record.Width
			}
			if has("height") && finiteFloat(float64(record.Height)) && record.Height >= 0 {
				d.Height = record.Height
			}
		}
		if has("glow_color_override") {
			d.GlowColorOverride = record.GlowColorOverride
		}
		if has("text") {
			if len(record.TextJSON) <= maxDisplayTextJSONSize {
				if _, err := encodeTellrawComponent(record.TextJSON); err == nil {
					d.TextJSON = record.TextJSON
				}
			}
		}
		if has("line_width") {
			d.TextLineWidth = int32(clampStoredInt(int(record.TextLineWidth), 1, 1<<30))
		}
		if has("background") {
			d.TextBackground = record.TextBackground
		}
		if has("text_opacity") {
			d.TextOpacity = record.TextOpacity
		}
		if record.TextSeeThrough > 1 {
			d.TextSeeThrough = 0
		} else if has("see_through") {
			d.TextSeeThrough = record.TextSeeThrough
		}
		if record.Item != nil && !strings.EqualFold(record.Item.Item, "minecraft:air") && record.Item.Count > 0 {
			if stack, err := item.FromName(record.Item.Item, record.Item.Count); err == nil {
				stack.PotionID = record.Item.Potion
				stack.Damage = record.Item.Damage
				stack.RepairCost = record.Item.RepairCost
				stack.CustomName = record.Item.CustomName
				stack.Enchantments = itemEnchantments(record.Item.Enchantments)
				applyStoredTrim(&stack, *record.Item)
				applyStoredComponents(&stack, record.Item.Components)
				d.Item = sanitizeStoredStack(stack)
			}
		}
		if has("item_display") && record.ItemDisplay <= 3 {
			d.ItemDisplay = record.ItemDisplay
		}
		blockStateLoaded := false
		if record.BlockStateID != 0 {
			if _, ok := registry.BlockNameByState(record.BlockStateID); ok {
				d.BlockState = record.BlockStateID
				blockStateLoaded = true
			}
		}
		if !blockStateLoaded && record.BlockState != "" {
			props := record.BlockProperties
			if props == nil {
				props = map[string]string{}
			}
			if state, ok := registry.StateWithProps(record.BlockState, props); ok {
				d.BlockState = state
			}
		}
		if s.displays == nil {
			s.displays = make(map[int32]*displayEntity)
		}
		s.displays[d.ID] = d
		s.restoreAttachedPassengersLocked(record.Passengers, dim, d.ID, kindByName)
		restoredDisplays++
	}
	for _, record := range file.Falling {
		if restoredFalling >= maxLoadedFallingBlocks {
			break
		}
		if s.fallingTypeID == 0 || (!fallingBlockNames[record.Block] && record.Block != pointedDripstoneBlockName) {
			slog.Warn("跳过不支持的下落方块", "block", record.Block)
			continue
		}
		if !validStoredPosition(record.X, record.Y, record.Z) {
			slog.Warn("跳过坐标无效的下落方块记录", "block", record.Block)
			continue
		}
		state, ok := registry.BlockStateIDs[record.Block]
		if !ok {
			slog.Warn("下落方块状态缺失，跳过", "block", record.Block)
			continue
		}
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			slog.Warn("下落方块 UUID 无效，重新生成", "uuid", record.UUID, "error", uuidErr)
			uuid = newEntityUUID()
		}
		f := &fallingBlock{
			ID: s.entityIDs.Add(1), UUID: uuid, Dim: dim, State: state,
			X: record.X, Y: record.Y, Z: record.Z,
			VelY:                  storedVelocity(record.VelY),
			Age:                   clampStoredInt(record.AgeTicks, 0, 600),
			HurtEntities:          record.HurtEntities,
			FallDamagePerDistance: storedDamage(record.FallDamagePerDistance),
			FallDamageMax:         storedDamage(record.FallDamageMax),
		}
		s.fallingBlocks[f.ID] = f
		restoredFalling++
	}
	if s.xpOrbsEnabled {
		for _, record := range file.XPOrbs {
			if restoredOrbs >= maxLoadedXPOrbs {
				break
			}
			if !validStoredPosition(record.X, record.Y, record.Z) {
				slog.Warn("跳过坐标无效的经验球记录")
				continue
			}
			if record.Value <= 0 {
				slog.Warn("跳过数值无效的经验球记录", "value", record.Value)
				continue
			}
			uuid, uuidErr := parseMobUUID(record.UUID)
			if uuidErr != nil {
				slog.Warn("经验球的 UUID 无效，重新生成", "uuid", record.UUID, "error", uuidErr)
				uuid = newEntityUUID()
			}
			count := record.Count
			if count <= 0 {
				count = 1
			}
			o := &xpOrb{
				ID:       s.entityIDs.Add(1),
				UUID:     uuid,
				Dim:      dim,
				Value:    int32(clampStoredInt(int(record.Value), 1, 32767)),
				Count:    int32(clampStoredInt(int(count), 1, 100000)),
				X:        record.X,
				Y:        record.Y,
				Z:        record.Z,
				VelX:     storedVelocity(record.VelX),
				VelY:     storedVelocity(record.VelY),
				VelZ:     storedVelocity(record.VelZ),
				AgeTicks: clampStoredInt(record.AgeTicks, 0, xpOrbLifetime),
			}
			s.xpOrbs[o.ID] = o
			restoredOrbs++
		}
	}
	s.entityMu.Unlock()
	if restored > 0 {
		slog.Info("restored mobs from disk", "dimension", dim, "count", restored)
	}
	if restoredItems > 0 {
		slog.Info("restored items from disk", "dimension", dim, "count", restoredItems)
	}
	if restoredArrows > 0 {
		slog.Info("restored arrows from disk", "dimension", dim, "count", restoredArrows)
	}
	if restoredOrbs > 0 {
		slog.Info("restored experience orbs from disk", "dimension", dim, "count", restoredOrbs)
	}
	if restoredPaintings > 0 {
		slog.Info("restored paintings from disk", "dimension", dim, "count", restoredPaintings)
	}
	if restoredCrystals > 0 {
		slog.Info("restored end crystals from disk", "dimension", dim, "count", restoredCrystals)
	}
	if restoredAEClouds > 0 {
		slog.Info("restored area effect clouds from disk", "dimension", dim, "count", restoredAEClouds)
	}
	if restoredFrames > 0 {
		slog.Info("restored item frames from disk", "dimension", dim, "count", restoredFrames)
	}
	if restoredDisplays > 0 {
		slog.Info("restored displays from disk", "dimension", dim, "count", restoredDisplays)
	}
	if restoredVehicles > 0 {
		slog.Info("restored vehicles from disk", "dimension", dim, "count", restoredVehicles)
	}
	if restoredFalling > 0 {
		slog.Info("restored falling blocks from disk", "dimension", dim, "count", restoredFalling)
	}
	return nil
}

// parseMobUUID 解析十六进制（32 位）UUID 字符串。
func parseMobUUID(value string) ([16]byte, error) {
	var uuid [16]byte
	if len(value) != 32 {
		return uuid, fmt.Errorf("invalid UUID length %d", len(value))
	}
	var raw [32]byte
	copy(raw[:], value)
	if _, err := hex.Decode(uuid[:], raw[:]); err != nil {
		return uuid, err
	}
	return uuid, nil
}

func restoredInteractionAction(record *interactionActionRecord) *interactionAction {
	if record == nil {
		return nil
	}
	uuid, err := parseMobUUID(record.Player)
	if err != nil {
		return nil
	}
	return &interactionAction{PlayerUUID: uuid, Timestamp: record.Timestamp}
}

// entityAutosaveLoop 周期保存生物与掉落物数据；ctx 取消时退出。
func (s *Server) entityAutosaveLoop(ctx context.Context) {
	ticker := time.NewTicker(mobAutosaveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.savesOff.Load() {
				continue
			}
			if err := s.saveEntities(); err != nil {
				slog.Error("entity autosave failed", "error", err)
			}
		}
	}
}

func savedMobAirTicks(m *mob) *int {
	if m == nil {
		return nil
	}
	defaultAir := maxPlayerAir
	if m.Kind == mobDolphin {
		defaultAir = 4800
	}
	if m.AirTicks == defaultAir {
		return nil
	}
	v := m.AirTicks
	return &v
}

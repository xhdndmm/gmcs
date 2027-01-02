//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// displayKind 对应 1.21.11 Display 的三个具体实体。
type displayKind uint8

const (
	displayText displayKind = iota
	displayItem
	displayBlock
	displayMarker
	displayInteraction
)

// DisplayEntity 的元数据索引来自官方 1.21.11 Display.defineSynchedData
// 以及 ItemDisplay/TextDisplay/BlockDisplay 子类的注册顺序。
const (
	displayMetadataTeleportDuration      = 8
	displayMetadataInterpolationDuration = 9
	displayMetadataStartInterpolation    = 10
	displayMetadataTranslation           = 11
	displayMetadataScale                 = 12
	displayMetadataLeftRotation          = 13
	displayMetadataRightRotation         = 14
	displayMetadataBillboard             = 15
	displayMetadataBrightness            = 16
	displayMetadataViewRange             = 17
	displayMetadataShadowRadius          = 18
	displayMetadataShadowStrength        = 19
	displayMetadataWidth                 = 20
	displayMetadataHeight                = 21
	displayMetadataGlowColorOverride     = 22
	displayMetadataContent               = 23
	displayMetadataItemDisplay           = 24
	displayMetadataTextLineWidth         = 24
	displayMetadataTextBackground        = 25
	displayMetadataTextOpacity           = 26
	displayMetadataTextSeeThrough        = 27

	interactionMetadataWidth    = 8
	interactionMetadataHeight   = 9
	interactionMetadataResponse = 10

	displayMetadataVector3Type    = 35
	displayMetadataQuaternionType = 36

	maxDisplayTextJSONSize   = 32 << 10
	maxDisplayEntities       = 4096
	maxInteractionDimension  = 64.0
	maxDisplayViewRange      = 1024.0
	maxDisplayShadowRadius   = 64.0
	maxDisplayShadowStrength = 64.0
)

// displayEntity 是服务端只读状态实体；客户端负责实际插值和渲染。
type displayEntity struct {
	ID   int32
	UUID [16]byte
	Dim  world.Dimension
	Kind displayKind

	X, Y, Z float64

	TeleportDuration      int32
	InterpolationDuration int32
	StartInterpolation    int32
	Translation           [3]float32
	Scale                 [3]float32
	LeftRotation          [4]float32
	RightRotation         [4]float32
	Billboard             byte
	Brightness            int32
	ViewRange             float32
	ShadowRadius          float32
	ShadowStrength        float32
	Width                 float32
	Height                float32
	GlowColorOverride     int32

	// TextJSON 使用 1.21.11 网络组件 JSON；空值编码为空字符串组件。
	TextJSON       string
	TextLineWidth  int32
	TextBackground int32
	TextOpacity    byte
	TextSeeThrough byte

	Item        item.Stack
	ItemDisplay byte

	BlockState uint16

	InteractionResponse bool
	Attack              *interactionAction
	Interaction         *interactionAction
}

// interactionAction 对应原版 Interaction 保存的 attack/interaction 复合字段。
// 它不是客户端同步元数据；timestamp 使用服务端 worldAge，便于 /data 检查最近一次交互。
type interactionAction struct {
	PlayerUUID [16]byte
	Timestamp  int64
}

var (
	r1609StoneBlockState = sync.OnceValue(func() uint16 {
		return registry.BlockStateIDs["minecraft:stone"]
	})
	r1609EmptyNBTString = protocol.AppendNBTString(nil, "")
)

func newDisplayEntity(id int32, uuid [16]byte, dim world.Dimension, kind displayKind, x, y, z float64) *displayEntity {
	d := &displayEntity{
		ID:                id,
		UUID:              uuid,
		Dim:               dim,
		Kind:              kind,
		X:                 x,
		Y:                 y,
		Z:                 z,
		Scale:             [3]float32{1, 1, 1},
		LeftRotation:      [4]float32{0, 0, 0, 1},
		RightRotation:     [4]float32{0, 0, 0, 1},
		Brightness:        -1,
		ViewRange:         1,
		ShadowStrength:    1,
		GlowColorOverride: -1,
		TextLineWidth:     200,
		TextBackground:    0x40000000,
		TextOpacity:       0xFF,
		TextSeeThrough:    0,
		BlockState:        r1609StoneBlockState(),
	}
	if d.Kind == displayItem {
		d.Item = item.Empty()
	}
	if d.Kind == displayInteraction {
		d.Width = 1
		d.Height = 1
	}
	return d
}

func displayKindFromName(name string) (displayKind, bool) {
	switch name {
	case "minecraft:text_display", "text_display":
		return displayText, true
	case "minecraft:item_display", "item_display":
		return displayItem, true
	case "minecraft:block_display", "block_display":
		return displayBlock, true
	case "minecraft:marker", "marker":
		return displayMarker, true
	case "minecraft:interaction", "interaction":
		return displayInteraction, true
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	switch name {
	case "minecraft:text_display":
		return displayText, true
	case "minecraft:item_display":
		return displayItem, true
	case "minecraft:block_display":
		return displayBlock, true
	case "minecraft:marker":
		return displayMarker, true
	case "minecraft:interaction":
		return displayInteraction, true
	default:
		return 0, false
	}
}

func displayTypeName(kind displayKind) string {
	switch kind {
	case displayItem:
		return "minecraft:item_display"
	case displayBlock:
		return "minecraft:block_display"
	case displayMarker:
		return "minecraft:marker"
	case displayInteraction:
		return "minecraft:interaction"
	default:
		return "minecraft:text_display"
	}
}

func (s *Server) displayTypeID(kind displayKind) int32 {
	switch kind {
	case displayItem:
		return s.itemDisplayTypeID
	case displayBlock:
		return s.blockDisplayTypeID
	case displayMarker:
		return s.markerTypeID
	case displayInteraction:
		return s.interactionTypeID
	default:
		return s.textDisplayTypeID
	}
}

func (s *Server) spawnDisplay(dim world.Dimension, kind displayKind, x, y, z float64) *displayEntity {
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return nil
	}
	typeID := s.displayTypeID(kind)
	if typeID == 0 {
		return nil
	}
	d := newDisplayEntity(s.entityIDs.Add(1), newEntityUUID(), dim, kind, x, y, z)
	add := protocol.EncodeAddEntity(d.ID, d.UUID, typeID, x, y, z, 0, 0, 0, 0, 0)
	metadata := s.displayMetadataPacket(d)

	s.entityMu.Lock()
	if len(s.displays) >= maxDisplayEntities {
		s.entityMu.Unlock()
		return nil
	}
	if s.displays == nil {
		s.displays = make(map[int32]*displayEntity)
	}
	s.displays[d.ID] = d
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, d.ID)
	s.entityMu.Unlock()

	for _, player := range targets {
		player.tryWrite(add)
		if metadata != nil {
			player.tryWrite(metadata)
		}
	}
	return d
}

func (s *Server) displayPackets(d *displayEntity) [][]byte {
	if d == nil {
		return nil
	}
	typeID := s.displayTypeID(d.Kind)
	if typeID == 0 {
		return nil
	}
	capHint := 2
	if d.Kind == displayMarker {
		capHint = 1
	}
	packets := make([][]byte, 0, capHint)
	packets = append(packets, protocol.EncodeAddEntity(d.ID, d.UUID, typeID, d.X, d.Y, d.Z, 0, 0, 0, 0, 0))
	if metadata := s.displayMetadataPacket(d); metadata != nil {
		packets = append(packets, metadata)
	}
	return packets
}

func (s *Server) displayMetadataPacket(d *displayEntity) []byte {
	if d == nil || d.Kind == displayMarker {
		return nil
	}
	capHint := 128
	switch d.Kind {
	case displayInteraction:
		capHint = 24
	case displayBlock:
		capHint = 112
	case displayText:
		textLen := len(d.TextJSON)
		if textLen > maxDisplayTextJSONSize {
			textLen = maxDisplayTextJSONSize
		}
		capHint = 144 + textLen
	}
	packet := make([]byte, 0, capHint)
	packet = protocol.AppendVarInt(packet, int32(protocol.PlayPacketIDEntityMetadata))
	packet = protocol.AppendVarInt(packet, d.ID)
	if d.Kind == displayInteraction {
		appendDisplayMetadataFloat(&packet, interactionMetadataWidth, d.Width)
		appendDisplayMetadataFloat(&packet, interactionMetadataHeight, d.Height)
		appendDisplayMetadataEntry(&packet, interactionMetadataResponse, 8)
		if d.InteractionResponse {
			packet = append(packet, 1)
		} else {
			packet = append(packet, 0)
		}
		return append(packet, 0xFF)
	}
	appendDisplayMetadataInt(&packet, displayMetadataTeleportDuration, d.TeleportDuration)
	appendDisplayMetadataInt(&packet, displayMetadataInterpolationDuration, d.InterpolationDuration)
	appendDisplayMetadataInt(&packet, displayMetadataStartInterpolation, d.StartInterpolation)
	appendDisplayMetadataVector3(&packet, displayMetadataTranslation, d.Translation)
	appendDisplayMetadataVector3(&packet, displayMetadataScale, d.Scale)
	appendDisplayMetadataQuaternion(&packet, displayMetadataLeftRotation, d.LeftRotation)
	appendDisplayMetadataQuaternion(&packet, displayMetadataRightRotation, d.RightRotation)
	appendDisplayMetadataEntry(&packet, displayMetadataBillboard, 0)
	packet = append(packet, d.Billboard)
	appendDisplayMetadataInt(&packet, displayMetadataBrightness, d.Brightness)
	appendDisplayMetadataFloat(&packet, displayMetadataViewRange, d.ViewRange)
	appendDisplayMetadataFloat(&packet, displayMetadataShadowRadius, d.ShadowRadius)
	appendDisplayMetadataFloat(&packet, displayMetadataShadowStrength, d.ShadowStrength)
	appendDisplayMetadataFloat(&packet, displayMetadataWidth, d.Width)
	appendDisplayMetadataFloat(&packet, displayMetadataHeight, d.Height)
	appendDisplayMetadataInt(&packet, displayMetadataGlowColorOverride, d.GlowColorOverride)

	switch d.Kind {
	case displayText:
		var component []byte
		if d.TextJSON == "" {
			component = r1609EmptyNBTString
		} else {
			var err error
			component, err = encodeTellrawComponent(d.TextJSON)
			if err != nil {
				component = r1609EmptyNBTString
			}
		}
		appendDisplayMetadataEntry(&packet, displayMetadataContent, protocol.EntityMetadataComponentType)
		packet = append(packet, component...)
		appendDisplayMetadataInt(&packet, displayMetadataTextLineWidth, d.TextLineWidth)
		appendDisplayMetadataInt(&packet, displayMetadataTextBackground, d.TextBackground)
		appendDisplayMetadataEntry(&packet, displayMetadataTextOpacity, 0)
		packet = append(packet, d.TextOpacity)
		appendDisplayMetadataEntry(&packet, displayMetadataTextSeeThrough, 0)
		packet = append(packet, d.TextSeeThrough)
	case displayItem:
		appendDisplayMetadataEntry(&packet, displayMetadataContent, 7)
		packet = d.Item.AppendSlot(packet)
		appendDisplayMetadataEntry(&packet, displayMetadataItemDisplay, 0)
		packet = append(packet, d.ItemDisplay)
	case displayBlock:
		appendDisplayMetadataEntry(&packet, displayMetadataContent, 14)
		packet = protocol.AppendVarInt(packet, int32(d.BlockState))
	}
	return append(packet, 0xFF)
}

// interactionInReach 按实体碰撞盒做保守的服务端距离校验。客户端负责射线命中，
// 服务端仍需拒绝伪造的远距离目标 ID；宽度/高度直接来自官方 Interaction 元数据。
func interactionInReach(px, py, pz float64, d *displayEntity, limit float64) bool {
	if d == nil {
		return false
	}
	if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) ||
		!finiteFloat(d.X) || !finiteFloat(d.Y) || !finiteFloat(d.Z) {
		return false
	}
	width := float64(d.Width)
	height := float64(d.Height)
	if !finiteFloat(width) || !finiteFloat(height) {
		return false
	}
	if width <= 0 {
		width = 1
	} else if width > maxInteractionDimension {
		width = maxInteractionDimension
	}
	if height <= 0 {
		height = 1
	} else if height > maxInteractionDimension {
		height = maxInteractionDimension
	}
	maxHoriz := limit + width/2
	if maxHoriz < 0 {
		return false
	}
	dx, dz := px-d.X, pz-d.Z
	vertical := math.Abs(py - d.Y)
	return dx*dx+dz*dz <= maxHoriz*maxHoriz && vertical <= 3+height
}

// tryAttackInteraction 记录原版 Interaction.w(attack) 的玩家 UUID 与时间戳，
// 返回 true 表示目标确实是 Interaction，调用方不能再把它当作玩家/生物处理。
func (s *Server) tryAttackInteraction(player *session, targetID int32) bool {
	if player == nil || player.isDead() {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	dim := player.dimensionID()
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	d := s.displays[targetID]
	if d == nil || d.Kind != displayInteraction || d.Dim != dim ||
		!interactionInReach(px, py, pz, d, playerEntityInteractionRange(player)) {
		return false
	}
	d.Attack = &interactionAction{PlayerUUID: player.uuid, Timestamp: s.worldAge.Load()}
	return true
}

// tryUseInteraction 记录原版 Interaction.a(use) 的玩家 UUID 与时间戳。
// response 仅决定原版交互结果码，不会改变该记录或产生额外的客户端同步字段。
func (s *Server) tryUseInteraction(player *session, details protocol.InteractDetails) bool {
	if player == nil || player.isDead() {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	dim := player.dimensionID()
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	d := s.displays[details.TargetID]
	if d == nil || d.Kind != displayInteraction || d.Dim != dim ||
		!interactionInReach(px, py, pz, d, playerEntityInteractionRange(player)) {
		return false
	}
	d.Interaction = &interactionAction{PlayerUUID: player.uuid, Timestamp: s.worldAge.Load()}
	return true
}

func appendDisplayMetadataEntry(packet *[]byte, index byte, dataType int32) {
	*packet = append(*packet, index)
	*packet = protocol.AppendVarInt(*packet, dataType)
}

func appendDisplayMetadataInt(packet *[]byte, index byte, value int32) {
	appendDisplayMetadataEntry(packet, index, 1)
	*packet = protocol.AppendVarInt(*packet, value)
}

func appendDisplayMetadataFloat(packet *[]byte, index byte, value float32) {
	appendDisplayMetadataEntry(packet, index, 3)
	*packet = protocol.AppendFloat32(*packet, value)
}

func appendDisplayMetadataVector3(packet *[]byte, index byte, value [3]float32) {
	appendDisplayMetadataEntry(packet, index, displayMetadataVector3Type)
	b := *packet
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[0]))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[1]))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[2]))
	*packet = b
}

func appendDisplayMetadataQuaternion(packet *[]byte, index byte, value [4]float32) {
	appendDisplayMetadataEntry(packet, index, displayMetadataQuaternionType)
	b := *packet
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[0]))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[1]))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[2]))
	b = binary.BigEndian.AppendUint32(b, math.Float32bits(value[3]))
	*packet = b
}

func (s *Server) setDisplayCommandField(entity commandEntity, key, value, action string) error {
	if action != "set" {
		return fmt.Errorf("显示实体字段只支持 set")
	}
	key = strings.ToLower(strings.TrimSpace(key))
	s.entityMu.Lock()
	d := s.displays[entity.id]
	if d == nil || d != entity.display {
		s.entityMu.Unlock()
		return fmt.Errorf("实体已不存在")
	}
	if d.Kind == displayMarker {
		s.entityMu.Unlock()
		return fmt.Errorf("marker 没有显示实体字段")
	}
	if d.Kind == displayInteraction {
		if parent, child, nested := strings.Cut(key, "."); nested &&
			(parent == "attack" || parent == "interaction") {
			var action **interactionAction
			if parent == "attack" {
				action = &d.Attack
			} else {
				action = &d.Interaction
			}
			if *action == nil {
				*action = &interactionAction{}
			}
			switch child {
			case "player":
				parsed, err := parseSNBTUUID(value)
				if err != nil {
					s.entityMu.Unlock()
					return fmt.Errorf("%s.player 无效：%w", parent, err)
				}
				(*action).PlayerUUID = parsed
			case "timestamp":
				text := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(value), "l"), "L")
				parsed, err := strconv.ParseInt(text, 10, 64)
				if err != nil {
					s.entityMu.Unlock()
					return fmt.Errorf("%s.timestamp 无效：%s", parent, value)
				}
				(*action).Timestamp = parsed
			default:
				s.entityMu.Unlock()
				return fmt.Errorf("%s 不支持字段 %s", parent, child)
			}
			s.entityMu.Unlock()
			return nil
		}
		switch key {
		case "width":
			if err := setInteractionDimension(value, &d.Width); err != nil {
				s.entityMu.Unlock()
				return err
			}
		case "height":
			if err := setInteractionDimension(value, &d.Height); err != nil {
				s.entityMu.Unlock()
				return err
			}
		case "response":
			parsed, err := parseSNBTBool(value)
			if err != nil {
				s.entityMu.Unlock()
				return fmt.Errorf("response 只能是布尔值：%s", value)
			}
			d.InteractionResponse = parsed
		case "attack":
			action, err := parseInteractionAction(value)
			if err != nil {
				s.entityMu.Unlock()
				return err
			}
			d.Attack = action
		case "interaction":
			action, err := parseInteractionAction(value)
			if err != nil {
				s.entityMu.Unlock()
				return err
			}
			d.Interaction = action
		default:
			s.entityMu.Unlock()
			return fmt.Errorf("interaction 不支持字段 %s", key)
		}
		packet := s.displayMetadataPacket(d)
		dim, x, z := d.Dim, d.X, d.Z
		s.entityMu.Unlock()
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		return nil
	}
	setInt := func(target *int32, minimum, maximum int32) error {
		parsed, err := parseCommandInt32(value)
		if err != nil || parsed < minimum || parsed > maximum {
			return fmt.Errorf("%s 数值无效：%s", key, value)
		}
		*target = parsed
		return nil
	}
	setFloat := func(target *float32) error {
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 32)
		if err != nil || !finiteFloat(parsed) {
			return fmt.Errorf("%s 数值无效：%s", key, value)
		}
		*target = float32(parsed)
		return nil
	}
	var err error
	switch key {
	case "teleport_duration":
		if err = setInt(&d.TeleportDuration, 0, 59); err != nil {
			break
		}
	case "interpolation_duration":
		if err = setInt(&d.InterpolationDuration, 0, 1<<30); err != nil {
			break
		}
	case "start_interpolation":
		if err = setInt(&d.StartInterpolation, 0, 1<<30); err != nil {
			break
		}
	case "translation":
		var values []float64
		values, err = parseCommandFloatList(value, 3)
		if err == nil {
			v := [3]float32{float32(values[0]), float32(values[1]), float32(values[2])}
			if !finiteFloat(float64(v[0])) || !finiteFloat(float64(v[1])) || !finiteFloat(float64(v[2])) {
				err = fmt.Errorf("translation 数值溢出：%s", value)
			} else {
				d.Translation = v
			}
		}
	case "scale":
		var values []float64
		values, err = parseCommandFloatList(value, 3)
		if err == nil {
			v := [3]float32{float32(values[0]), float32(values[1]), float32(values[2])}
			if !finiteFloat(float64(v[0])) || !finiteFloat(float64(v[1])) || !finiteFloat(float64(v[2])) {
				err = fmt.Errorf("scale 数值溢出：%s", value)
			} else {
				d.Scale = v
			}
		}
	case "left_rotation", "right_rotation":
		var values []float64
		values, err = parseCommandFloatList(value, 4)
		if err == nil {
			rotation := [4]float32{float32(values[0]), float32(values[1]), float32(values[2]), float32(values[3])}
			if !finiteFloat(float64(rotation[0])) || !finiteFloat(float64(rotation[1])) ||
				!finiteFloat(float64(rotation[2])) || !finiteFloat(float64(rotation[3])) {
				err = fmt.Errorf("%s 数值溢出：%s", key, value)
			} else if key == "left_rotation" {
				d.LeftRotation = rotation
			} else {
				d.RightRotation = rotation
			}
		}
	case "billboard":
		parsed, parseErr := parseCommandUint8(value)
		if parseErr != nil || parsed > 3 {
			err = fmt.Errorf("billboard 数值无效：%s", value)
		} else {
			d.Billboard = parsed
		}
	case "brightness":
		err = setInt(&d.Brightness, -1, 1<<30)
	case "view_range":
		err = setFloat(&d.ViewRange)
		if err == nil && (d.ViewRange <= 0 || float64(d.ViewRange) > maxDisplayViewRange) {
			err = fmt.Errorf("view_range 必须在 (0, %.0f] 之间", maxDisplayViewRange)
		}
	case "shadow_radius":
		err = setFloat(&d.ShadowRadius)
		if err == nil && (d.ShadowRadius < 0 || float64(d.ShadowRadius) > maxDisplayShadowRadius) {
			err = fmt.Errorf("shadow_radius 必须在 [0, %.0f] 之间", maxDisplayShadowRadius)
		}
	case "shadow_strength":
		err = setFloat(&d.ShadowStrength)
		if err == nil && (d.ShadowStrength < 0 || float64(d.ShadowStrength) > maxDisplayShadowStrength) {
			err = fmt.Errorf("shadow_strength 必须在 [0, %.0f] 之间", maxDisplayShadowStrength)
		}
	case "width":
		err = setFloat(&d.Width)
		if err == nil && (!finiteFloat(float64(d.Width)) || d.Width < 0 || float64(d.Width) > maxInteractionDimension) {
			err = fmt.Errorf("width 必须在 0 到 %.0f 之间", maxInteractionDimension)
		}
	case "height":
		err = setFloat(&d.Height)
		if err == nil && (!finiteFloat(float64(d.Height)) || d.Height < 0 || float64(d.Height) > maxInteractionDimension) {
			err = fmt.Errorf("height 必须在 0 到 %.0f 之间", maxInteractionDimension)
		}
	case "glow_color_override":
		err = setInt(&d.GlowColorOverride, -1, 0xFFFFFF)
	case "text":
		if d.Kind != displayText {
			err = fmt.Errorf("该实体没有 text 字段")
			break
		}
		raw := strings.Trim(strings.TrimSpace(value), `"'`)
		if len(raw) > maxDisplayTextJSONSize {
			err = fmt.Errorf("text 组件过大")
			break
		}
		if !json.Valid([]byte(raw)) {
			encoded, marshalErr := json.Marshal(raw)
			if marshalErr != nil {
				err = marshalErr
				break
			}
			raw = string(encoded)
		}
		if _, err = encodeTellrawComponent(raw); err == nil {
			d.TextJSON = raw
		}
	case "line_width":
		err = setInt(&d.TextLineWidth, 1, 1<<30)
	case "background":
		err = setInt(&d.TextBackground, -0x80000000, 0x7FFFFFFF)
	case "text_opacity":
		parsed, parseErr := parseCommandInt(value)
		if parseErr != nil || parsed < -1 || parsed > 255 {
			err = fmt.Errorf("text_opacity 数值无效：%s", value)
		} else if parsed == -1 {
			d.TextOpacity = 255
		} else if value8, parseErr := parseCommandUint8(value); parseErr != nil {
			err = fmt.Errorf("text_opacity 数值无效：%s", value)
		} else {
			d.TextOpacity = value8
		}
	case "see_through":
		parsed, parseErr := parseCommandUint8(value)
		if parseErr != nil || parsed > 1 {
			err = fmt.Errorf("see_through 只能是 0/1")
		} else {
			d.TextSeeThrough = parsed
		}
	case "item":
		if d.Kind != displayItem {
			err = fmt.Errorf("该实体没有 item 字段")
			break
		}
		var entries []commandContainerItem
		entries, err = parseCommandContainerItems("[" + strings.TrimSpace(value) + "]")
		if err == nil {
			if len(entries) != 1 {
				err = fmt.Errorf("item 必须是单个物品 Compound")
			} else {
				d.Item = stackFromContainer(entries[0].Item)
			}
		}
	case "item_display":
		parsed, parseErr := parseCommandUint8(value)
		if parseErr != nil || parsed > 3 {
			err = fmt.Errorf("item_display 数值无效：%s", value)
		} else {
			d.ItemDisplay = parsed
		}
	case "block_state":
		if d.Kind != displayBlock {
			err = fmt.Errorf("该实体没有 block_state 字段")
			break
		}
		name := strings.Trim(strings.TrimSpace(value), `"'`)
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			err = fmt.Errorf("未知方块状态：%s", name)
		} else {
			d.BlockState = state
		}
	case "block_state_properties":
		if d.Kind != displayBlock {
			err = fmt.Errorf("该实体没有 block_state_properties 字段")
			break
		}
		name, props, ok := registry.StateProps(d.BlockState)
		if !ok {
			name, ok = registry.BlockNameByState(d.BlockState)
			if !ok {
				err = fmt.Errorf("当前方块状态无效")
				break
			}
			props = map[string]string{}
		}
		var values map[string]string
		values, err = parseSimpleSNBT(value)
		if err != nil {
			break
		}
		next := cloneProps(props)
		for property, raw := range values {
			next[property] = strings.Trim(strings.TrimSpace(raw), `"'`)
		}
		var state uint16
		state, ok = registry.StateWithProps(name, next)
		if !ok {
			err = fmt.Errorf("方块状态属性无效")
		} else {
			d.BlockState = state
		}
	default:
		err = fmt.Errorf("暂不支持的显示实体数据路径：%s", key)
	}
	if err != nil {
		s.entityMu.Unlock()
		return err
	}
	packet := s.displayMetadataPacket(d)
	dim, x, z := d.Dim, d.X, d.Z
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	return nil
}

func parseCommandInt32(value string) (int32, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(strings.TrimSuffix(value, "b"), "s")
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("整数无效：%s", value)
	}
	return int32(parsed), nil
}

// parseCommandUint8 直接按 8 位无符号整数解析，避免 Atoi 的 int 到 uint8
// 窄化；用于 billboard、text_opacity、pose 等离散字段。
func parseCommandUint8(value string) (uint8, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(strings.TrimSuffix(value, "b"), "s")
	parsed, err := strconv.ParseUint(value, 10, 8)
	if err != nil {
		return 0, fmt.Errorf("整数无效：%s", value)
	}
	return uint8(parsed), nil
}

func setInteractionDimension(value string, target *float32) error {
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(value, "f"), "F"), "d"), "D")
	parsed, err := strconv.ParseFloat(value, 32)
	if err != nil || !finiteFloat(parsed) || parsed <= 0 || parsed > maxInteractionDimension {
		return fmt.Errorf("interaction 尺寸必须在 (0, %.0f] 之间：%s", maxInteractionDimension, value)
	}
	*target = float32(parsed)
	return nil
}

func parseSNBTBool(value string) (bool, error) {
	value = strings.Trim(strings.ToLower(strings.TrimSpace(value)), `"'`)
	switch value {
	case "true", "1", "1b":
		return true, nil
	case "false", "0", "0b":
		return false, nil
	default:
		return false, fmt.Errorf("布尔值无效：%s", value)
	}
}

func parseInteractionAction(value string) (*interactionAction, error) {
	fields, err := parseSimpleSNBT(value)
	if err != nil {
		return nil, fmt.Errorf("Interaction 动作记录无效：%w", err)
	}
	playerRaw, ok := fields["player"]
	if !ok {
		return nil, fmt.Errorf("Interaction 动作记录缺少 player")
	}
	timestampRaw, ok := fields["timestamp"]
	if !ok {
		return nil, fmt.Errorf("Interaction 动作记录缺少 timestamp")
	}
	uuid, err := parseSNBTUUID(playerRaw)
	if err != nil {
		return nil, fmt.Errorf("Interaction player UUID 无效：%w", err)
	}
	timestampText := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSpace(timestampRaw), "l"), "L")
	timestamp, err := strconv.ParseInt(timestampText, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("Interaction timestamp 无效：%s", timestampRaw)
	}
	return &interactionAction{PlayerUUID: uuid, Timestamp: timestamp}, nil
}

func parseSNBTUUID(value string) ([16]byte, error) {
	var uuid [16]byte
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	if strings.HasPrefix(value, "[I;") && strings.HasSuffix(value, "]") {
		rest := value[3 : len(value)-1]
		for i := 0; i < 4; i++ {
			var part string
			if i < 3 {
				comma := strings.IndexByte(rest, ',')
				if comma < 0 {
					return uuid, fmt.Errorf("需要 4 个 int")
				}
				part = rest[:comma]
				rest = rest[comma+1:]
			} else {
				if strings.IndexByte(rest, ',') >= 0 {
					return uuid, fmt.Errorf("需要 4 个 int")
				}
				part = rest
			}
			number, err := strconv.ParseInt(strings.TrimSpace(part), 10, 64)
			if err != nil || number < math.MinInt32 || number > math.MaxUint32 {
				return uuid, fmt.Errorf("第 %d 个 int 无效", i)
			}
			binary.BigEndian.PutUint32(uuid[i*4:i*4+4], uint32(number))
		}
		return uuid, nil
	}
	var stripped [32]byte
	n := 0
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if ch == '-' {
			continue
		}
		if n >= 32 {
			return uuid, fmt.Errorf("UUID 长度必须是 32 或 36")
		}
		stripped[n] = ch
		n++
	}
	if n != 32 {
		return uuid, fmt.Errorf("UUID 长度必须是 32 或 36")
	}
	if _, err := hex.Decode(uuid[:], stripped[:]); err != nil {
		return uuid, err
	}
	return uuid, nil
}

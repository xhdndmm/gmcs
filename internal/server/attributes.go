//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "fmt"

// attributeID 标识玩家属性。属性 ID 是稳定的内部编号，后续的 /attribute
// 命令与 Update Attributes 包需要在协议层把这些编号映射到注册表名称。
type attributeID uint8

const (
	attrMaxHealth attributeID = iota
	attrMovementSpeed
	attrAttackDamage
	attrArmor
	attrArmorToughness
)

// attributeOperation 是原版 AttributeModifier.Operation 的三种修饰方式。
// 最终值按原版顺序结算：先累加 ADD，再乘 (1 + MULTIPLY_BASE 之和)，
// 最后乘 (1 + MULTIPLY_TOTAL 之和)。
type attributeOperation uint8

const (
	attributeAdd attributeOperation = iota
	attributeMultiplyBase
	attributeMultiplyTotal
)

// attributeModifier 是属性上的一个具名修饰符。
type attributeModifier struct {
	ID        string
	Name      string
	Amount    float64
	Operation attributeOperation
}

// attributeInstance 是一个属性的基础值与修饰符列表。
type attributeInstance struct {
	Base      float64
	Modifiers []attributeModifier
}

// attributeSet 是玩家的属性表。惰性创建：只访问 attributeInstanceLocked
// 涉及的属性才会分配，零值 session 也能直接使用默认值。
type attributeSet map[attributeID]*attributeInstance

// attributeDefaultBase 返回属性的原版基础值。未知属性按 0 处理。
func attributeDefaultBase(id attributeID) float64 {
	switch id {
	case attrMaxHealth:
		return float64(maxPlayerHealth)
	case attrMovementSpeed:
		return 0.1
	case attrAttackDamage:
		return 1
	default:
		return 0
	}
}

// attributeInstanceLocked 返回属性实例，按需用默认基础值创建。
// 调用方必须持有 stateMu。
func (s *session) attributeInstanceLocked(id attributeID) *attributeInstance {
	if s.attributes == nil {
		s.attributes = make(attributeSet, 5)
	}
	instance := s.attributes[id]
	if instance == nil {
		instance = &attributeInstance{Base: attributeDefaultBase(id)}
		s.attributes[id] = instance
	}
	return instance
}

// attributeValueLocked 返回属性的最终值（按原版顺序结算全部修饰符）。
// 调用方必须持有 stateMu。
//
// 最终值统一夹到 >= 0：原版所有玩家属性的 RangedAttribute 最小值都不低
// 于 0，负的基础值或修饰符不应产生负属性。max_health 另外夹到至少 1
// （原版 max_health 的下限），避免出现最大生命为 0、玩家立即死亡的
// 状态。movement_speed 只夹到 0，不额外给正的下限：原版允许 0 速度，
// 那是合法的“无法移动”，这里不做静默修正。
func (s *session) attributeValueLocked(id attributeID) float64 {
	instance := s.attributeInstanceLocked(id)
	add := 0.0
	multiplyBase := 0.0
	multiplyTotal := 0.0
	for _, modifier := range instance.Modifiers {
		switch modifier.Operation {
		case attributeAdd:
			add += modifier.Amount
		case attributeMultiplyBase:
			multiplyBase += modifier.Amount
		case attributeMultiplyTotal:
			multiplyTotal += modifier.Amount
		}
	}
	value := (instance.Base + add) * (1 + multiplyBase) * (1 + multiplyTotal)
	if id == attrMaxHealth && value < 1 {
		return 1
	}
	if value < 0 {
		return 0
	}
	return value
}

// attributeValue 返回属性的最终值（会加 stateMu）。
func (s *session) attributeValue(id attributeID) float64 {
	s.stateMu.Lock()
	value := s.attributeValueLocked(id)
	s.stateMu.Unlock()
	return value
}

// setAttributeBase 设置属性的基础值，并在最大生命下降时把当前生命夹到
// 新上限（提高上限不会自动治疗，与原版一致）。
func (s *session) setAttributeBase(id attributeID, base float64) {
	s.stateMu.Lock()
	s.attributeInstanceLocked(id).Base = base
	if id == attrMaxHealth {
		s.clampHealthLocked()
	}
	s.stateMu.Unlock()
}

// addAttributeModifier 添加属性修饰符；同 ID 的修饰符会被替换而不是叠加。
func (s *session) addAttributeModifier(id attributeID, modifier attributeModifier) error {
	if modifier.ID == "" {
		return fmt.Errorf("属性修饰符 ID 不能为空")
	}
	switch modifier.Operation {
	case attributeAdd, attributeMultiplyBase, attributeMultiplyTotal:
	default:
		return fmt.Errorf("属性修饰符 %q 的结算方式无效：%d", modifier.ID, modifier.Operation)
	}
	s.stateMu.Lock()
	instance := s.attributeInstanceLocked(id)
	replaced := false
	for i := range instance.Modifiers {
		if instance.Modifiers[i].ID == modifier.ID {
			instance.Modifiers[i] = modifier
			replaced = true
			break
		}
	}
	if !replaced {
		instance.Modifiers = append(instance.Modifiers, modifier)
	}
	if id == attrMaxHealth {
		s.clampHealthLocked()
	}
	s.stateMu.Unlock()
	return nil
}

// removeAttributeModifier 移除指定 ID 的属性修饰符，报告是否找到并移除。
func (s *session) removeAttributeModifier(id attributeID, modifierID string) bool {
	s.stateMu.Lock()
	instance := s.attributes[id]
	removed := false
	if instance != nil {
		for i := range instance.Modifiers {
			if instance.Modifiers[i].ID == modifierID {
				instance.Modifiers = append(instance.Modifiers[:i], instance.Modifiers[i+1:]...)
				removed = true
				break
			}
		}
	}
	if removed && id == attrMaxHealth {
		s.clampHealthLocked()
	}
	s.stateMu.Unlock()
	return removed
}

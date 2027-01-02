//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"

	"gmcs/internal/world"
)

// commandSource 是一次命令执行的坐标/朝向/维度上下文。
// 普通命令由执行者构造；/execute 可以替换位置、朝向、维度或执行者。
type commandSource struct {
	x, y, z    float64
	yaw, pitch float32
	dim        world.Dimension
	// actorEntity 是 /execute as 选中的非玩家执行实体；@s 在实体命令
	// 解析中优先返回它（玩家 actor 仍通过 sourceSession 处理）。
	actorEntity *commandEntity
	// funcDepth/funcExec 跨 /execute run function 透传递归深度与命令链预算，防止间接自递归绕过限制。
	funcDepth    int
	funcExec     *functionExecution
	executeDepth int
}

const maxCommandCoordAbs = 30_000_000.0

func commandSourceForSession(player *session) commandSource {
	if player == nil {
		return commandSource{}
	}
	x, y, z, yaw, pitch := player.playerPosition()
	return commandSource{x: x, y: y, z: z, yaw: yaw, pitch: pitch, dim: player.dimensionID()}
}

// parseCommandPosition 解析原版命令坐标：绝对坐标、~ 相对坐标与 ^ 局部坐标。
// 三个分量可以混用；局部坐标以来源脚部位置与 yaw/pitch 为基准。
func parseCommandPosition(player *session, xText, yText, zText string) (float64, float64, float64, error) {
	return parseCommandPositionFrom(commandSourceForSession(player), xText, yText, zText)
}

// parseCommandPositionFrom 使用指定命令来源解析坐标。
func parseCommandPositionFrom(source commandSource, xText, yText, zText string) (float64, float64, float64, error) {
	px, py, pz := source.x, source.y, source.z
	yaw, pitch := source.yaw, source.pitch
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) || !isFiniteFloat32(yaw) || !isFiniteFloat32(pitch) {
		return 0, 0, 0, fmt.Errorf("命令来源坐标无效")
	}
	var (
		basisComputed bool
		left          [3]float64
		up            [3]float64
		forward       [3]float64
	)
	texts := [3]string{xText, yText, zText}
	result := [3]float64{px, py, pz}
	for index, text := range texts {
		text = r1910TrimSpace(text)
		if text == "" {
			return 0, 0, 0, fmt.Errorf("空坐标")
		}
		switch text[0] {
		case '^':
			value, err := parseCoordinateNumber(text[1:])
			if err != nil {
				return 0, 0, 0, err
			}
			if !basisComputed {
				yawRad := float64(yaw) * math.Pi / 180
				pitchRad := float64(pitch) * math.Pi / 180
				sinYaw, cosYaw := math.Sincos(yawRad)
				sinPitch, cosPitch := math.Sincos(pitchRad)
				forward = [3]float64{
					-sinYaw * cosPitch,
					-sinPitch,
					cosYaw * cosPitch,
				}
				left = [3]float64{cosYaw, 0, sinYaw}
				up = [3]float64{
					forward[1]*left[2] - forward[2]*left[1],
					forward[2]*left[0] - forward[0]*left[2],
					forward[0]*left[1] - forward[1]*left[0],
				}
				basisComputed = true
			}
			var basis [3]float64
			switch index {
			case 0:
				basis = left
			case 1:
				basis = up
			default:
				basis = forward
			}
			result[0] += value * basis[0]
			result[1] += value * basis[1]
			result[2] += value * basis[2]
		case '~':
			value, err := parseCoordinateNumber(text[1:])
			if err != nil {
				return 0, 0, 0, err
			}
			result[index] += value
		default:
			value, err := r1910ParseTrimmedCoordinateNumber(text)
			if err != nil {
				return 0, 0, 0, err
			}
			result[index] = value
		}
	}
	for _, value := range result {
		if !isFiniteFloat64(value) {
			return 0, 0, 0, fmt.Errorf("坐标必须是有限数")
		}
		if math.Abs(value) > maxCommandCoordAbs {
			return 0, 0, 0, fmt.Errorf("坐标超出有效范围（±%.0f）", maxCommandCoordAbs)
		}
	}
	return result[0], result[1], result[2], nil
}

// parseCoordinateNumber 解析坐标数值；空字符串（裸 ~ / ^）按 0 处理。
func parseCoordinateNumber(text string) (float64, error) {
	return r1910ParseTrimmedCoordinateNumber(r1910TrimSpace(text))
}

func r1910ParseTrimmedCoordinateNumber(text string) (float64, error) {
	if text == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || !isFiniteFloat64(value) || math.Abs(value) > maxCommandCoordAbs*2 {
		return 0, fmt.Errorf("无法解析坐标 %q", text)
	}
	return value, nil
}

//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// parseCommandPosition 解析原版命令坐标：绝对坐标、~ 相对坐标与 ^ 局部坐标。
// 三个分量可以混用；局部坐标以玩家脚部位置与 yaw/pitch 为基准。
func parseCommandPosition(player *session, xText, yText, zText string) (float64, float64, float64, error) {
	px, py, pz, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	forward := [3]float64{
		-math.Sin(yawRad) * math.Cos(pitchRad),
		-math.Sin(pitchRad),
		math.Cos(yawRad) * math.Cos(pitchRad),
	}
	left := [3]float64{math.Cos(yawRad), 0, math.Sin(yawRad)}
	up := [3]float64{
		forward[1]*left[2] - forward[2]*left[1],
		forward[2]*left[0] - forward[0]*left[2],
		forward[0]*left[1] - forward[1]*left[0],
	}
	origin := [3]float64{px, py, pz}
	result := origin
	for index, text := range []string{xText, yText, zText} {
		text = strings.TrimSpace(text)
		if text == "" {
			return 0, 0, 0, fmt.Errorf("空坐标")
		}
		switch text[0] {
		case '^':
			value, err := parseCoordinateNumber(strings.TrimPrefix(text, "^"))
			if err != nil {
				return 0, 0, 0, err
			}
			basis := [][3]float64{left, up, forward}[index]
			result[0] += value * basis[0]
			result[1] += value * basis[1]
			result[2] += value * basis[2]
		case '~':
			value, err := parseCoordinateNumber(strings.TrimPrefix(text, "~"))
			if err != nil {
				return 0, 0, 0, err
			}
			result[index] += value
		default:
			value, err := parseCoordinateNumber(text)
			if err != nil {
				return 0, 0, 0, err
			}
			result[index] = value
		}
	}
	for _, value := range result {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0, 0, 0, fmt.Errorf("坐标必须是有限数")
		}
	}
	return result[0], result[1], result[2], nil
}

// parseCoordinateNumber 解析坐标数值；空字符串（裸 ~ / ^）按 0 处理。
func parseCoordinateNumber(text string) (float64, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, fmt.Errorf("无法解析坐标 %q", text)
	}
	return value, nil
}

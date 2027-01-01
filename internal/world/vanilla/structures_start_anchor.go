//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// jigsawStartAnchorOffset 返回模板内命名 jigsaw 方块在指定旋转下的局部坐标。
// 原版 JigsawPlacement.addPieces 在 start_jigsaw_name 存在时用它把起点模板
// 锚定到结构生成点：模板最小角 = 生成点 - anchor。1.21.11 内置数据里只有
// ancient_city 使用该字段（start_jigsaw_name = minecraft:city_anchor）。
//
// 这里只处理旋转，不处理 mirror：原版 JigsawPlacement 的起点片段同样只抽
// Rotation，没有镜像。
func jigsawStartAnchorOffset(template *structureTemplate, rotation templateRotation, name string) ([3]int, bool) {
	if template == nil || name == "" {
		return [3]int{}, false
	}
	return findJigsawStartAnchor(template.cachedJigsawBlocks(), rotation, name)
}

func findJigsawStartAnchor(jigsaws []jigsawBlock, rotation templateRotation, name string) ([3]int, bool) {
	if len(jigsaws) == 0 || name == "" {
		return [3]int{}, false
	}
	wanted := qualify(name)
	for i := range jigsaws {
		if jigsaws[i].Name != wanted {
			continue
		}
		return transformJigsawPos(jigsaws[i].Pos, rotation), true
	}
	return [3]int{}, false
}

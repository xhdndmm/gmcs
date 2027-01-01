//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

// 火焰可燃数值表（原版 FireBlock.setFlammable 的机械提取结果）。
//
// 数据来源：官方 1.21.11 服务端 jar（FireBlock，混淆类名 ecv）反汇编——
// 静态初始化中逐条调用 FireBlock.setFlammable(block, encouragement, flammability)，
// 方块字段名经官方 mappings 换算为方块名；共 206 个方块。
//
// 提取步骤（可复现）：
//
//	javap -c -p -cp <server.jar> ecv     # 静态初始化中的 (dzs.<field>, int, int) 调用序列
//	# 再用 official mappings 把 dzs.<field> 换算成方块名
//
// encouragement（鼓励值，原版 getBurnOdds）用于火焰蔓延判定：值越大越容易被引燃；
// flammability（燃烧速率，原版 getFlammability）用于火焰接触方块时的燃烧判定；
// 0 表示不可燃（未列出的方块一律不可燃）。含水（waterlogged=true）方块按原版返回 0。
type fireFlammableValues struct {
	encouragement int
	flammability  int
}

var fireFlammables = map[string]fireFlammableValues{
	"minecraft:acacia_fence":            {5, 20},
	"minecraft:acacia_fence_gate":       {5, 20},
	"minecraft:acacia_leaves":           {30, 60},
	"minecraft:acacia_log":              {5, 5},
	"minecraft:acacia_planks":           {5, 20},
	"minecraft:acacia_shelf":            {30, 20},
	"minecraft:acacia_slab":             {5, 20},
	"minecraft:acacia_stairs":           {5, 20},
	"minecraft:acacia_wood":             {5, 5},
	"minecraft:allium":                  {60, 100},
	"minecraft:azalea":                  {30, 60},
	"minecraft:azalea_leaves":           {30, 60},
	"minecraft:azure_bluet":             {60, 100},
	"minecraft:bamboo":                  {60, 60},
	"minecraft:bamboo_block":            {5, 5},
	"minecraft:bamboo_fence":            {5, 20},
	"minecraft:bamboo_fence_gate":       {5, 20},
	"minecraft:bamboo_mosaic":           {5, 20},
	"minecraft:bamboo_mosaic_slab":      {5, 20},
	"minecraft:bamboo_mosaic_stairs":    {5, 20},
	"minecraft:bamboo_planks":           {5, 20},
	"minecraft:bamboo_shelf":            {30, 20},
	"minecraft:bamboo_slab":             {5, 20},
	"minecraft:bamboo_stairs":           {5, 20},
	"minecraft:beehive":                 {5, 20},
	"minecraft:bee_nest":                {30, 20},
	"minecraft:big_dripleaf":            {60, 100},
	"minecraft:big_dripleaf_stem":       {60, 100},
	"minecraft:birch_fence":             {5, 20},
	"minecraft:birch_fence_gate":        {5, 20},
	"minecraft:birch_leaves":            {30, 60},
	"minecraft:birch_log":               {5, 5},
	"minecraft:birch_planks":            {5, 20},
	"minecraft:birch_shelf":             {30, 20},
	"minecraft:birch_slab":              {5, 20},
	"minecraft:birch_stairs":            {5, 20},
	"minecraft:birch_wood":              {5, 5},
	"minecraft:black_carpet":            {60, 20},
	"minecraft:black_wool":              {30, 60},
	"minecraft:blue_carpet":             {60, 20},
	"minecraft:blue_orchid":             {60, 100},
	"minecraft:blue_wool":               {30, 60},
	"minecraft:bookshelf":               {30, 20},
	"minecraft:brown_carpet":            {60, 20},
	"minecraft:brown_wool":              {30, 60},
	"minecraft:bush":                    {60, 100},
	"minecraft:cactus_flower":           {60, 100},
	"minecraft:cave_vines":              {15, 60},
	"minecraft:cave_vines_plant":        {15, 60},
	"minecraft:cherry_fence":            {5, 20},
	"minecraft:cherry_fence_gate":       {5, 20},
	"minecraft:cherry_leaves":           {30, 60},
	"minecraft:cherry_log":              {5, 5},
	"minecraft:cherry_planks":           {5, 20},
	"minecraft:cherry_shelf":            {30, 20},
	"minecraft:cherry_slab":             {5, 20},
	"minecraft:cherry_stairs":           {5, 20},
	"minecraft:cherry_wood":             {5, 5},
	"minecraft:closed_eyeblossom":       {60, 100},
	"minecraft:coal_block":              {5, 5},
	"minecraft:composter":               {5, 20},
	"minecraft:cornflower":              {60, 100},
	"minecraft:cyan_carpet":             {60, 20},
	"minecraft:cyan_wool":               {30, 60},
	"minecraft:dandelion":               {60, 100},
	"minecraft:dark_oak_fence":          {5, 20},
	"minecraft:dark_oak_fence_gate":     {5, 20},
	"minecraft:dark_oak_leaves":         {30, 60},
	"minecraft:dark_oak_log":            {5, 5},
	"minecraft:dark_oak_planks":         {5, 20},
	"minecraft:dark_oak_shelf":          {30, 20},
	"minecraft:dark_oak_slab":           {5, 20},
	"minecraft:dark_oak_stairs":         {5, 20},
	"minecraft:dark_oak_wood":           {5, 5},
	"minecraft:dead_bush":               {60, 100},
	"minecraft:dried_kelp_block":        {30, 60},
	"minecraft:fern":                    {60, 100},
	"minecraft:firefly_bush":            {60, 100},
	"minecraft:flowering_azalea":        {30, 60},
	"minecraft:flowering_azalea_leaves": {30, 60},
	"minecraft:glow_lichen":             {15, 100},
	"minecraft:gray_carpet":             {60, 20},
	"minecraft:gray_wool":               {30, 60},
	"minecraft:green_carpet":            {60, 20},
	"minecraft:green_wool":              {30, 60},
	"minecraft:hanging_roots":           {30, 60},
	"minecraft:hay_block":               {60, 20},
	"minecraft:jungle_fence":            {5, 20},
	"minecraft:jungle_fence_gate":       {5, 20},
	"minecraft:jungle_leaves":           {30, 60},
	"minecraft:jungle_log":              {5, 5},
	"minecraft:jungle_planks":           {5, 20},
	"minecraft:jungle_shelf":            {30, 20},
	"minecraft:jungle_slab":             {5, 20},
	"minecraft:jungle_stairs":           {5, 20},
	"minecraft:jungle_wood":             {5, 5},
	"minecraft:large_fern":              {60, 100},
	"minecraft:leaf_litter":             {60, 100},
	"minecraft:lectern":                 {30, 20},
	"minecraft:light_blue_carpet":       {60, 20},
	"minecraft:light_blue_wool":         {30, 60},
	"minecraft:light_gray_carpet":       {60, 20},
	"minecraft:light_gray_wool":         {30, 60},
	"minecraft:lilac":                   {60, 100},
	"minecraft:lily_of_the_valley":      {60, 100},
	"minecraft:lime_carpet":             {60, 20},
	"minecraft:lime_wool":               {30, 60},
	"minecraft:magenta_carpet":          {60, 20},
	"minecraft:magenta_wool":            {30, 60},
	"minecraft:mangrove_fence":          {5, 20},
	"minecraft:mangrove_fence_gate":     {5, 20},
	"minecraft:mangrove_leaves":         {30, 60},
	"minecraft:mangrove_log":            {5, 5},
	"minecraft:mangrove_planks":         {5, 20},
	"minecraft:mangrove_roots":          {5, 20},
	"minecraft:mangrove_shelf":          {30, 20},
	"minecraft:mangrove_slab":           {5, 20},
	"minecraft:mangrove_stairs":         {5, 20},
	"minecraft:mangrove_wood":           {5, 5},
	"minecraft:oak_fence":               {5, 20},
	"minecraft:oak_fence_gate":          {5, 20},
	"minecraft:oak_leaves":              {30, 60},
	"minecraft:oak_log":                 {5, 5},
	"minecraft:oak_planks":              {5, 20},
	"minecraft:oak_shelf":               {30, 20},
	"minecraft:oak_slab":                {5, 20},
	"minecraft:oak_stairs":              {5, 20},
	"minecraft:oak_wood":                {5, 5},
	"minecraft:open_eyeblossom":         {60, 100},
	"minecraft:orange_carpet":           {60, 20},
	"minecraft:orange_tulip":            {60, 100},
	"minecraft:orange_wool":             {30, 60},
	"minecraft:oxeye_daisy":             {60, 100},
	"minecraft:pale_hanging_moss":       {5, 100},
	"minecraft:pale_moss_block":         {5, 100},
	"minecraft:pale_moss_carpet":        {5, 100},
	"minecraft:pale_oak_fence":          {5, 20},
	"minecraft:pale_oak_fence_gate":     {5, 20},
	"minecraft:pale_oak_leaves":         {30, 60},
	"minecraft:pale_oak_log":            {5, 5},
	"minecraft:pale_oak_planks":         {5, 20},
	"minecraft:pale_oak_shelf":          {30, 20},
	"minecraft:pale_oak_slab":           {5, 20},
	"minecraft:pale_oak_stairs":         {5, 20},
	"minecraft:pale_oak_wood":           {5, 5},
	"minecraft:peony":                   {60, 100},
	"minecraft:pink_carpet":             {60, 20},
	"minecraft:pink_petals":             {60, 100},
	"minecraft:pink_tulip":              {60, 100},
	"minecraft:pink_wool":               {30, 60},
	"minecraft:pitcher_plant":           {60, 100},
	"minecraft:poppy":                   {60, 100},
	"minecraft:purple_carpet":           {60, 20},
	"minecraft:purple_wool":             {30, 60},
	"minecraft:red_carpet":              {60, 20},
	"minecraft:red_tulip":               {60, 100},
	"minecraft:red_wool":                {30, 60},
	"minecraft:rose_bush":               {60, 100},
	"minecraft:scaffolding":             {60, 60},
	"minecraft:short_dry_grass":         {60, 100},
	"minecraft:short_grass":             {60, 100},
	"minecraft:small_dripleaf":          {60, 100},
	"minecraft:spore_blossom":           {60, 100},
	"minecraft:spruce_fence":            {5, 20},
	"minecraft:spruce_fence_gate":       {5, 20},
	"minecraft:spruce_leaves":           {30, 60},
	"minecraft:spruce_log":              {5, 5},
	"minecraft:spruce_planks":           {5, 20},
	"minecraft:spruce_shelf":            {30, 20},
	"minecraft:spruce_slab":             {5, 20},
	"minecraft:spruce_stairs":           {5, 20},
	"minecraft:spruce_wood":             {5, 5},
	"minecraft:stripped_acacia_log":     {5, 5},
	"minecraft:stripped_acacia_wood":    {5, 5},
	"minecraft:stripped_bamboo_block":   {5, 5},
	"minecraft:stripped_birch_log":      {5, 5},
	"minecraft:stripped_birch_wood":     {5, 5},
	"minecraft:stripped_cherry_log":     {5, 5},
	"minecraft:stripped_cherry_wood":    {5, 5},
	"minecraft:stripped_dark_oak_log":   {5, 5},
	"minecraft:stripped_dark_oak_wood":  {5, 5},
	"minecraft:stripped_jungle_log":     {5, 5},
	"minecraft:stripped_jungle_wood":    {5, 5},
	"minecraft:stripped_mangrove_log":   {5, 5},
	"minecraft:stripped_mangrove_wood":  {5, 5},
	"minecraft:stripped_oak_log":        {5, 5},
	"minecraft:stripped_oak_wood":       {5, 5},
	"minecraft:stripped_pale_oak_log":   {5, 5},
	"minecraft:stripped_pale_oak_wood":  {5, 5},
	"minecraft:stripped_spruce_log":     {5, 5},
	"minecraft:stripped_spruce_wood":    {5, 5},
	"minecraft:sunflower":               {60, 100},
	"minecraft:sweet_berry_bush":        {60, 100},
	"minecraft:tall_dry_grass":          {60, 100},
	"minecraft:tall_grass":              {60, 100},
	"minecraft:target":                  {15, 20},
	"minecraft:tnt":                     {15, 100},
	"minecraft:torchflower":             {60, 100},
	"minecraft:vine":                    {15, 100},
	"minecraft:white_carpet":            {60, 20},
	"minecraft:white_tulip":             {60, 100},
	"minecraft:white_wool":              {30, 60},
	"minecraft:wildflowers":             {60, 100},
	"minecraft:wither_rose":             {60, 100},
	"minecraft:yellow_carpet":           {60, 20},
	"minecraft:yellow_wool":             {30, 60},
}

// FireFlammability 返回方块状态的火焰数值（原版 FireBlock.getBurnOdds 与
// getFlammability）：encouragement 是蔓延鼓励值（> 0 即“可燃”，0 表示不可燃），
// flammability 是接触火焰时的燃烧速率。未收录的方块与不可识别状态返回 0，0。
//
// 偏差：原版对水方块状态（waterlogged=true）返回 0，0；gmcs 不建模该属性
// （也不生成这类状态，见 block_states_generated.go 收录的方块），因此此处不特殊处理。
type fireFlammableEntry struct {
	encouragement uint8
	flammability  uint8
}

var fireFlammabilityByState [65536]fireFlammableEntry

func init() {
	for s := 0; s < 65536; s++ {
		name, ok := BlockNameByState(uint16(s))
		if !ok {
			continue
		}
		if values, ok := fireFlammables[name]; ok {
			fireFlammabilityByState[s] = fireFlammableEntry{
				encouragement: uint8(values.encouragement),
				flammability:  uint8(values.flammability),
			}
		}
	}
}

func FireFlammability(state uint16) (encouragement, flammability int) {
	entry := fireFlammabilityByState[state]
	return int(entry.encouragement), int(entry.flammability)
}

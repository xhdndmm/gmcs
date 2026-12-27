//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "sort"

type diskMonument struct {
	Direction fortDir             `json:"direction"`
	Box       [6]int              `json:"box"`
	Rooms     []diskMonumentRoom  `json:"rooms"`
	Children  []diskMonumentChild `json:"children"`
}

type diskMonumentRoom struct {
	ID        int     `json:"id"`
	Neighbors [6]int  `json:"neighbors"`
	Open      [6]bool `json:"open"`
}

type diskMonumentChild struct {
	Kind    string `json:"kind"`
	Box     [6]int `json:"box"`
	Room    int    `json:"room"`
	Variant int    `json:"variant"`
}

func monumentBoxArray(box fortBox) [6]int {
	return [6]int{box.minX, box.minY, box.minZ, box.maxX, box.maxY, box.maxZ}
}

func monumentBoxFromArray(box [6]int) fortBox {
	return fortBox{box[0], box[1], box[2], box[3], box[4], box[5]}
}

func snapshotMonument(layout *monumentLayout) *diskMonument {
	disk := &diskMonument{Direction: layout.dir, Box: monumentBoxArray(layout.box)}
	rooms := make(map[int]*monumentRoom)
	var visit func(*monumentRoom)
	visit = func(room *monumentRoom) {
		if room == nil || rooms[room.id] != nil {
			return
		}
		rooms[room.id] = room
		for _, other := range room.neighbors {
			visit(other)
		}
	}
	for _, child := range layout.children {
		visit(child.room)
		id := -1
		if child.room != nil {
			id = child.room.id
		}
		disk.Children = append(disk.Children, diskMonumentChild{Kind: child.kind, Box: monumentBoxArray(child.box), Room: id, Variant: child.variant})
	}
	ids := make([]int, 0, len(rooms))
	for id := range rooms {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		room := rooms[id]
		entry := diskMonumentRoom{ID: id, Open: room.open}
		for dir, other := range room.neighbors {
			entry.Neighbors[dir] = -1
			if other != nil {
				entry.Neighbors[dir] = other.id
			}
		}
		disk.Rooms = append(disk.Rooms, entry)
	}
	return disk
}

func restoreMonument(disk diskMonument) (*monumentLayout, bool) {
	if disk.Direction > fortWest || len(disk.Rooms) == 0 || len(disk.Children) < 5 {
		return nil, false
	}
	layout := &monumentLayout{dir: disk.Direction, box: monumentBoxFromArray(disk.Box)}
	rooms := make(map[int]*monumentRoom, len(disk.Rooms))
	for _, entry := range disk.Rooms {
		if rooms[entry.ID] != nil {
			return nil, false
		}
		rooms[entry.ID] = &monumentRoom{id: entry.ID, open: entry.Open}
	}
	for _, entry := range disk.Rooms {
		room := rooms[entry.ID]
		for dir, id := range entry.Neighbors {
			if id < 0 {
				continue
			}
			other := rooms[id]
			if other == nil {
				return nil, false
			}
			room.neighbors[dir] = other
		}
	}
	for _, entry := range disk.Children {
		switch entry.Kind {
		case "entranceRoom", "coreRoom", "doubleXYRoom", "doubleYZRoom", "doubleZRoom", "doubleXRoom", "doubleYRoom", "spongeRoom", "simpleRoom", "wingRoom", "penthouse":
		default:
			return nil, false
		}
		room := rooms[entry.Room]
		if entry.Room >= 0 && room == nil {
			return nil, false
		}
		layout.children = append(layout.children, monumentChild{kind: entry.Kind, box: monumentBoxFromArray(entry.Box), room: room, variant: entry.Variant})
	}
	return layout, true
}

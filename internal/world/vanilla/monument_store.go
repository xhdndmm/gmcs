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
	disk := &diskMonument{
		Direction: layout.dir,
		Box:       monumentBoxArray(layout.box),
		Children:  make([]diskMonumentChild, 0, len(layout.children)),
	}
	rooms := make(map[int]*monumentRoom, 52)
	stack := make([]*monumentRoom, 0, 52)
	for _, child := range layout.children {
		if child.room != nil {
			if rooms[child.room.id] == nil {
				rooms[child.room.id] = child.room
				stack = append(stack, child.room)
			}
			for len(stack) > 0 {
				cur := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for _, other := range cur.neighbors {
					if other != nil && rooms[other.id] == nil {
						rooms[other.id] = other
						stack = append(stack, other)
					}
				}
			}
		}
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
	disk.Rooms = make([]diskMonumentRoom, 0, len(ids))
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

const maxMonumentBoxSpan = 256

func validMonumentBox(box fortBox) bool {
	return int64(box.maxX)-int64(box.minX) >= 0 && int64(box.maxX)-int64(box.minX) <= maxMonumentBoxSpan &&
		int64(box.maxY)-int64(box.minY) >= 0 && int64(box.maxY)-int64(box.minY) <= maxMonumentBoxSpan &&
		int64(box.maxZ)-int64(box.minZ) >= 0 && int64(box.maxZ)-int64(box.minZ) <= maxMonumentBoxSpan
}

func monumentChildTopologyValid(kind string, room *monumentRoom) bool {
	switch kind {
	case "wingRoom", "penthouse":
		return true
	case "entranceRoom", "coreRoom", "spongeRoom", "simpleRoom":
		return room != nil
	case "doubleYRoom":
		return room != nil && room.neighbors[monumentUp] != nil
	case "doubleXRoom":
		return room != nil && room.neighbors[monumentEast] != nil
	case "doubleZRoom":
		return room != nil && room.neighbors[monumentNorth] != nil
	case "doubleXYRoom":
		if room == nil {
			return false
		}
		east := room.neighbors[monumentEast]
		return east != nil && room.neighbors[monumentUp] != nil && east.neighbors[monumentUp] != nil
	case "doubleYZRoom":
		if room == nil {
			return false
		}
		north := room.neighbors[monumentNorth]
		return north != nil && room.neighbors[monumentUp] != nil && north.neighbors[monumentUp] != nil
	default:
		return false
	}
}

func restoreMonument(disk diskMonument) (*monumentLayout, bool) {
	layoutBox := monumentBoxFromArray(disk.Box)
	if disk.Direction > fortWest || !validMonumentBox(layoutBox) || len(disk.Rooms) == 0 || len(disk.Children) < 5 {
		return nil, false
	}
	layout := &monumentLayout{
		dir:      disk.Direction,
		box:      layoutBox,
		children: make([]monumentChild, 0, len(disk.Children)),
	}
	rooms := make(map[int]*monumentRoom, len(disk.Rooms))
	for _, entry := range disk.Rooms {
		if entry.ID < 0 || rooms[entry.ID] != nil {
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
		box := monumentBoxFromArray(entry.Box)
		if !validMonumentBox(box) {
			return nil, false
		}
		var room *monumentRoom
		if entry.Room >= 0 {
			room = rooms[entry.Room]
			if room == nil {
				return nil, false
			}
		}
		if !monumentChildTopologyValid(entry.Kind, room) {
			return nil, false
		}
		layout.children = append(layout.children, monumentChild{kind: entry.Kind, box: box, room: room, variant: entry.Variant})
	}
	return layout, true
}

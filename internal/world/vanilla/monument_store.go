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

const r1902MonumentFastRoomLimit = 256

func snapshotMonument(layout *monumentLayout) *diskMonument {
	disk := &diskMonument{
		Direction: layout.dir,
		Box:       monumentBoxArray(layout.box),
		Children:  make([]diskMonumentChild, 0, len(layout.children)),
	}
	var fastRooms [r1902MonumentFastRoomLimit]*monumentRoom
	var rooms map[int]*monumentRoom
	var stackBuf [64]*monumentRoom
	stack := stackBuf[:0]
	roomCount := 0
	maxFastID := -1
	addRoom := func(rm *monumentRoom) {
		if rm.id >= 0 && rm.id < r1902MonumentFastRoomLimit {
			if fastRooms[rm.id] == nil {
				fastRooms[rm.id] = rm
				if rm.id > maxFastID {
					maxFastID = rm.id
				}
				roomCount++
				stack = append(stack, rm)
			}
			return
		}
		if rooms == nil {
			rooms = make(map[int]*monumentRoom, 16)
		}
		if rooms[rm.id] == nil {
			rooms[rm.id] = rm
			roomCount++
			stack = append(stack, rm)
		}
	}
	for _, child := range layout.children {
		id := -1
		if child.room != nil {
			id = child.room.id
			addRoom(child.room)
			for len(stack) > 0 {
				cur := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				for _, other := range cur.neighbors {
					if other != nil {
						addRoom(other)
					}
				}
			}
		}
		disk.Children = append(disk.Children, diskMonumentChild{Kind: child.kind, Box: monumentBoxArray(child.box), Room: id, Variant: child.variant})
	}
	disk.Rooms = make([]diskMonumentRoom, 0, roomCount)
	appendDiskRoom := func(room *monumentRoom) {
		entry := diskMonumentRoom{ID: room.id, Open: room.open}
		for dir, other := range room.neighbors {
			entry.Neighbors[dir] = -1
			if other != nil {
				entry.Neighbors[dir] = other.id
			}
		}
		disk.Rooms = append(disk.Rooms, entry)
	}
	if rooms == nil {
		for id := 0; id <= maxFastID; id++ {
			if room := fastRooms[id]; room != nil {
				appendDiskRoom(room)
			}
		}
		return disk
	}
	ids := make([]int, 0, roomCount)
	for id := 0; id <= maxFastID; id++ {
		if fastRooms[id] != nil {
			ids = append(ids, id)
		}
	}
	for id := range rooms {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		var room *monumentRoom
		if id >= 0 && id < r1902MonumentFastRoomLimit {
			room = fastRooms[id]
		} else {
			room = rooms[id]
		}
		appendDiskRoom(room)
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
	var fastRooms [r1902MonumentFastRoomLimit]*monumentRoom
	var rooms map[int]*monumentRoom
	for _, entry := range disk.Rooms {
		if entry.ID < 0 {
			return nil, false
		}
		if entry.ID < r1902MonumentFastRoomLimit {
			if fastRooms[entry.ID] != nil {
				return nil, false
			}
			fastRooms[entry.ID] = &monumentRoom{id: entry.ID, open: entry.Open}
			continue
		}
		if rooms == nil {
			rooms = make(map[int]*monumentRoom, len(disk.Rooms))
		}
		if rooms[entry.ID] != nil {
			return nil, false
		}
		rooms[entry.ID] = &monumentRoom{id: entry.ID, open: entry.Open}
	}
	lookupRoom := func(id int) *monumentRoom {
		if id >= 0 && id < r1902MonumentFastRoomLimit {
			return fastRooms[id]
		}
		if rooms != nil {
			return rooms[id]
		}
		return nil
	}
	for _, entry := range disk.Rooms {
		room := lookupRoom(entry.ID)
		for dir, id := range entry.Neighbors {
			if id < 0 {
				continue
			}
			other := lookupRoom(id)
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
			room = lookupRoom(entry.Room)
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

package vanilla

func r1802BlockEntrySafe(entries *[]internedBlock, id uint16) internedBlock {
	if entries != nil && int(id) < len(*entries) {
		return (*entries)[id]
	}
	if entries != nil && len(*entries) > 0 {
		return (*entries)[0]
	}
	return internedBlock{}
}

func (r *structureRuntime) r1504AppendShuffledPoolElements(dst []templatePoolElementDef, name string, random *legacyRandom) []templatePoolElementDef {
	return append(dst, r.shuffledPoolElements(name, random)...)
}

package positionmap

import "github.com/adely-rya/oram/utils"

type PositionMap struct {
	leaves []positionEntry
}

type positionEntry struct {
	index uint64
	leaf  uint64
	used  uint64
}

func New(capacity int) *PositionMap {
	return &PositionMap{
		leaves: make([]positionEntry, capacity),
	}
}

func (positionMap *PositionMap) Get(index uint64) (uint64, bool) {
	leaf, found := positionMap.getCT(index)
	return leaf, found == 1
}

func (positionMap *PositionMap) Set(index uint64, leaf uint64) {
	if !positionMap.SetOK(index, leaf) {
		panic("positionmap: capacity exceeded")
	}
}

func (positionMap *PositionMap) SetOK(index uint64, leaf uint64) bool {
	var exists uint64
	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]
		exists |= e.used & utils.CtEq64(e.index, index)
	}

	var inserted uint64
	var written uint64

	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]

		used := e.used
		match := used & utils.CtEq64(e.index, index)

		shouldUpdate := exists & match

		empty := used ^ 1
		shouldInsert := (exists ^ 1) & (inserted ^ 1) & empty

		write := shouldUpdate | shouldInsert

		e.index = utils.CtSelect64(write, index, e.index)
		e.leaf = utils.CtSelect64(write, leaf, e.leaf)
		e.used = utils.CtSelect64(shouldInsert, 1, e.used)

		inserted |= shouldInsert
		written |= write
	}

	return written == 1
}

func (positionMap *PositionMap) OnPath(
	blockID uint64,
	pathLeaf uint64,
	depth int,
	pathLen int,
) bool {
	if pathLen <= 0 || depth < 0 || depth >= pathLen {
		return false
	}

	blockLeaf, found := positionMap.getCT(blockID)

	height := pathLen - 1
	shift := uint(height - depth)

	prefixMatch := utils.CtEq64(blockLeaf>>shift, pathLeaf>>shift)
	isRoot := utils.CtEq64(uint64(depth), 0)

	onPath := isRoot | ((isRoot ^ 1) & prefixMatch)

	return (found & onPath) == 1
}

func (positionMap *PositionMap) getCT(index uint64) (uint64, uint64) {
	var leaf uint64
	var found uint64

	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]

		match := e.used & utils.CtEq64(e.index, index)

		leaf = utils.CtSelect64(match, e.leaf, leaf)
		found |= match
	}

	return leaf, found
}

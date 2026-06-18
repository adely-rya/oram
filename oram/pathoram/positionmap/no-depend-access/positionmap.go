package positionmap

import "github.com/adely-rya/oram/utils"

type PositionMap struct {
	leaves []positionEntry
}

type positionEntry struct {
	index uint64
	leaf  uint64
	used  int
}

func New(capacity int) *PositionMap {
	return &PositionMap{
		leaves: make([]positionEntry, capacity),
	}
}

func (positionMap *PositionMap) Get(index uint64) (uint64, int) {
	leaf, found := positionMap.getCT(index)
	return leaf, found
}

func (positionMap *PositionMap) Set(index uint64, leaf uint64) {
	if !positionMap.SetOK(index, leaf) {
		panic("positionmap: capacity exceeded")
	}
}

func (positionMap *PositionMap) SetOK(index uint64, leaf uint64) bool {
	var exists int
	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]
		exists |= e.used & utils.CtEqUint64(e.index, index)
	}

	var inserted int
	var written int

	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]

		used := e.used
		match := used & utils.CtEqUint64(e.index, index)

		shouldUpdate := exists & match

		empty := utils.CtNot(used)
		shouldInsert := utils.CtNot(exists) & utils.CtNot(inserted) & empty

		write := shouldUpdate | shouldInsert

		e.index = utils.CtSelect64(write, index, e.index)
		e.leaf = utils.CtSelect64(write, leaf, e.leaf)
		e.used = utils.CtSelectBit(shouldInsert, e.used, 1)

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
) int {
	if pathLen <= 0 || depth < 0 || depth >= pathLen {
		return 0
	}

	blockLeaf, found := positionMap.getCT(blockID)

	height := pathLen - 1
	shift := uint(height - depth)

	prefixMatch := utils.CtEqUint64(blockLeaf>>shift, pathLeaf>>shift)
	isRoot := utils.CtEqUint64(uint64(depth), 0)

	onPath := isRoot | (utils.CtNot(isRoot) & prefixMatch)

	return found & onPath
}

func (positionMap *PositionMap) getCT(index uint64) (uint64, int) {
	var leaf uint64
	var found int

	for i := range positionMap.leaves {
		e := &positionMap.leaves[i]

		match := e.used & utils.CtEqUint64(e.index, index)

		leaf = utils.CtSelect64(match, e.leaf, leaf)
		found |= match
	}

	return leaf, found
}

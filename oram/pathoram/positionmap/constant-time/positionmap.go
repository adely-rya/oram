package positionmap

type PositionMap struct {
	leaves map[uint64]uint64
}

func New() *PositionMap {
	return &PositionMap{
		leaves: make(map[uint64]uint64),
	}
}

func (positionMap *PositionMap) Get(index uint64) (uint64, int) {
	if positionMap.leaves == nil {
		return 0, 0
	}

	leaf, ok := positionMap.leaves[index]
	if ok {
		return leaf, 1
	}

	return 0, 0
}

func (positionMap *PositionMap) Set(index uint64, leaf uint64) {
	positionMap.leaves[index] = leaf
}

func (positionMap *PositionMap) OnPath(
	blockID uint64,
	pathLeaf uint64,
	depth int,
	pathLen int,
) int {
	blockLeaf, ok := positionMap.Get(blockID)
	if ok == 0 {
		return 0
	}
	if depth == 0 {
		return 1
	}

	height := pathLen - 1
	shift := uint(height - depth)
	if blockLeaf>>shift == pathLeaf>>shift {
		return 1
	}

	return 0
}

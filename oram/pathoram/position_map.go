package pathoram

type PositionMap struct {
	leaves map[uint64]uint64
}

func NewPositionMap() PositionMap {
	return PositionMap{
		leaves: make(map[uint64]uint64),
	}
}

func (positionMap *PositionMap) Get(index uint64) (uint64, bool) {
	if positionMap.leaves == nil {
		return 0, false
	}

	leaf, ok := positionMap.leaves[index]
	return leaf, ok
}

func (positionMap *PositionMap) Set(index uint64, leaf uint64) {
	positionMap.init()
	positionMap.leaves[index] = leaf
}

func (positionMap *PositionMap) OnPath(
	blockID uint64,
	pathLeaf uint64,
	depth int,
	pathLen int,
) bool {
	blockLeaf, ok := positionMap.Get(blockID)
	if !ok {
		return false
	}
	if depth == 0 {
		return true
	}

	height := pathLen - 1
	shift := uint(height - depth)
	return blockLeaf>>shift == pathLeaf>>shift
}

func (positionMap *PositionMap) init() {
	if positionMap.leaves == nil {
		positionMap.leaves = make(map[uint64]uint64)
	}
}

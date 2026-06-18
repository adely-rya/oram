package pathoram

type PositionMap interface {
	Get(index uint64) (uint64, int)
	Set(index uint64, leaf uint64)
	OnPath(
		blockID uint64,
		pathLeaf uint64,
		depth int,
		pathLen int) int
}

type NewPositionMap[T PositionMap] func() PositionMap

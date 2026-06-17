package pathoram

type Stash[T any] struct {
	blocks []Block[T]
}

func NewStash[T any]() Stash[T] {
	return Stash[T]{
		blocks: make([]Block[T], 0),
	}
}

func (stash *Stash[T]) AddPath(path []Bucket[T]) {
	for _, bucket := range path {
		for _, block := range bucket {
			if block.Valid {
				stash.Put(block)
			}
		}
	}
}

func (stash *Stash[T]) Get(index uint64) (T, bool) {
	var zero T

	if i := stash.index(index); i >= 0 {
		return stash.blocks[i].Data, true
	}

	return zero, false
}

func (stash *Stash[T]) Put(block Block[T]) {
	if i := stash.index(block.ID); i >= 0 {
		stash.blocks[i] = block
		return
	}

	stash.blocks = append(stash.blocks, block)
}

func (stash *Stash[T]) EvictToPath(
	leaf uint64,
	pathLen int,
	bucketSize int,
	positionMap *PositionMap,
) []Bucket[T] {
	path := make([]Bucket[T], pathLen)

	for depth := pathLen - 1; depth >= 0; depth-- {
		bucket := make(Bucket[T], 0, bucketSize)
		remaining := stash.blocks[:0]

		for _, block := range stash.blocks {
			if len(bucket) < bucketSize && positionMap.OnPath(block.ID, leaf, depth, pathLen) {
				bucket = append(bucket, block)
			} else {
				remaining = append(remaining, block)
			}
		}

		stash.blocks = remaining
		path[depth] = bucket
	}

	return path
}

func (stash *Stash[T]) index(blockID uint64) int {
	for i := range stash.blocks {
		if stash.blocks[i].Valid && stash.blocks[i].ID == blockID {
			return i
		}
	}

	return -1
}

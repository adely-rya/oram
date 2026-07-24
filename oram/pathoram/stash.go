package pathoram

import (
	"crypto/subtle"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/utils"
)

type Stash[T core.Selectable] struct {
	blocks []Block[T]
	leaves []uint64
	found  []int
}

func NewStash[T core.Selectable](maxBlocks uint64) Stash[T] {
	if maxBlocks <= 0 {
		panic("pathoram: maxBlocks must be positive")
	}

	return Stash[T]{
		blocks: make([]Block[T], maxBlocks),
		leaves: make([]uint64, maxBlocks),
		found:  make([]int, maxBlocks),
	}
}

func (stash *Stash[T]) Capacity() int {
	return len(stash.blocks)
}

func (stash *Stash[T]) AddPath(path []Bucket[T], bucketSize int) int {
	ok := 1

	for depth := 0; depth < len(path); depth++ {
		if len(path[depth]) != bucketSize {
			return 0
		}

		for slot := 0; slot < bucketSize; slot++ {
			ok = stash.Put(path[depth][slot]) & ok
		}
	}

	return ok
}

func (stash *Stash[T]) Get(index uint64) (T, int) {
	var out T
	found := 0

	for i := 0; i < len(stash.blocks); i++ {
		block := stash.blocks[i]

		match := block.Valid &
			utils.CtEqUint64(block.ID, index) &
			utils.CtNot(found)

		out = selectData(out, block.Data, match)
		found |= match
	}

	return out, found
}

func (stash *Stash[T]) Put(block Block[T]) int {
	exists := 0

	for i := 0; i < len(stash.blocks); i++ {
		current := stash.blocks[i]

		exists |= block.Valid &
			current.Valid &
			utils.CtEqUint64(current.ID, block.ID)
	}

	inserted := 0
	written := exists

	for i := 0; i < len(stash.blocks); i++ {
		current := stash.blocks[i]

		match := current.Valid & utils.CtEqUint64(current.ID, block.ID)
		update := exists & match

		free := utils.CtNot(current.Valid)
		take := block.Valid &
			utils.CtNot(exists) &
			utils.CtNot(inserted) &
			free

		write := update | take
		current = current.Select(block, write)
		stash.blocks[i] = current

		inserted |= take
		written |= write
	}

	return utils.CtNot(block.Valid) | written
}

func (stash *Stash[T]) EvictToPath(
	leaf uint64,
	pathLen int,
	bucketSize int,
	positionMap *PositionMap,
) ([]Bucket[T], error) {
	path := make([]Bucket[T], pathLen)
	blocks := make([]Block[T], pathLen*bucketSize)
	used := make([]int, bucketSize)

	for depth := 0; depth < pathLen; depth++ {
		start := depth * bucketSize
		path[depth] = blocks[start : start+bucketSize]
	}

	for i := 0; i < len(stash.blocks); i++ {
		entry, err := positionMap.ReadOrEmpty(stash.blocks[i].ID)
		if err != nil {
			return nil, err
		}

		stash.leaves[i], stash.found[i] = entry.Leaf, entry.Valid
	}

	for depth := pathLen - 1; depth >= 0; depth-- {
		shift := uint(pathLen - 1 - depth)
		isRoot := utils.CtEqUint64(uint64(depth), 0)

		for slot := 0; slot < bucketSize; slot++ {
			used[slot] = 0
		}

		for i := 0; i < len(stash.blocks); i++ {
			current := stash.blocks[i]

			blockLeaf := stash.leaves[i]
			prefixMatch := utils.CtEqUint64(blockLeaf>>shift, leaf>>shift)
			onPath := stash.found[i] & (isRoot | (utils.CtNot(isRoot) & prefixMatch))

			eligible := current.Valid & onPath
			placed := 0

			for slot := 0; slot < bucketSize; slot++ {
				free := utils.CtNot(used[slot])
				take := eligible & utils.CtNot(placed) & free

				path[depth][slot] = path[depth][slot].Select(current, take)

				used[slot] |= take
				placed |= take
			}

			current.Valid = subtle.ConstantTimeSelect(placed, 0, current.Valid)
			stash.blocks[i] = current
		}
	}

	return path, nil
}

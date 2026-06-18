package pathoram

import (
	"crypto/subtle"

	"github.com/adely-rya/oram/core"
	positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap"
	"github.com/adely-rya/oram/utils"
)

type Stash[T core.CTData] struct {
	blocks []Block[T]
}

func NewStash[T core.CTData](maxBlocks uint64) Stash[T] {
	if maxBlocks <= 0 {
		panic("pathoram: maxBlocks must be positive")
	}

	return Stash[T]{
		blocks: make([]Block[T], maxBlocks),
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

		out = out.Select(block.Data, match).(T)
		found |= match
	}

	return out, found
}

func (stash *Stash[T]) Put(block Block[T]) int {
	found := 0

	for i := 0; i < len(stash.blocks); i++ {
		cur := stash.blocks[i]

		match := block.Valid &
			cur.Valid &
			utils.CtEqUint64(cur.ID, block.ID)

		cur = *cur.Select(&block, match)
		stash.blocks[i] = cur
		found |= match
	}

	inserted := found

	for i := 0; i < len(stash.blocks); i++ {
		cur := stash.blocks[i]

		free := utils.CtNot(cur.Valid)
		take := block.Valid &
			utils.CtNot(inserted) &
			free

		cur = *cur.Select(&block, take)
		stash.blocks[i] = cur
		inserted |= take
	}

	return utils.CtNot(block.Valid) | inserted
}

func (stash *Stash[T]) EvictToPath(
	leaf uint64,
	pathLen int,
	bucketSize int,
	positionMap positionmap.PositionMap,
) []Bucket[T] {
	path := make([]Bucket[T], pathLen)

	for depth := 0; depth < pathLen; depth++ {
		path[depth] = make(Bucket[T], bucketSize)
	}

	for depth := pathLen - 1; depth >= 0; depth-- {
		used := make([]int, bucketSize)

		for i := 0; i < len(stash.blocks); i++ {
			cur := stash.blocks[i]

			onPath := positionMap.OnPath(
				cur.ID,
				leaf,
				depth,
				pathLen,
			)

			eligible := cur.Valid & onPath
			placed := 0

			for slot := 0; slot < bucketSize; slot++ {
				free := utils.CtNot(used[slot])
				take := eligible & utils.CtNot(placed) & free

				path[depth][slot] = *path[depth][slot].Select(&cur, take)

				used[slot] |= take
				placed |= take
			}

			cur.Valid = subtle.ConstantTimeSelect(placed, 0, cur.Valid)
			stash.blocks[i] = cur
		}
	}

	return path
}

func CtSelectBlock[T any](take int, oldValue Block[core.CTData], newValue Block[core.CTData]) Block[core.CTData] {
	if take == 1 {
		return newValue
	}
	return oldValue
}

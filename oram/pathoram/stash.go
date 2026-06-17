package pathoram

import (
	positionmap "github.com/adely-rya/oram/oram/pathoram/positionmap"
	"github.com/adely-rya/oram/utils"
)

type Stash[T any] struct {
	blocks []Block[T]
}

func NewStash[T any](maxBlocks uint64) Stash[T] {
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

func (stash *Stash[T]) AddPath(path []Bucket[T], bucketSize int) bool {
	ok := true

	for depth := 0; depth < len(path); depth++ {
		if len(path[depth]) != bucketSize {
			return false
		}

		for slot := 0; slot < bucketSize; slot++ {
			ok = stash.Put(path[depth][slot]) && ok
		}
	}

	return ok
}

func (stash *Stash[T]) Get(index uint64) (T, bool) {
	var out T
	found := 0

	for i := 0; i < len(stash.blocks); i++ {
		block := stash.blocks[i]

		match := utils.CtBool(block.Valid) &
			utils.CtEqUint64(block.ID, index) &
			utils.CtNot(found)

		out = utils.CtSelectValue(match, out, block.Data)
		found |= match
	}

	return out, found == 1
}

func (stash *Stash[T]) Put(block Block[T]) bool {
	blockValid := utils.CtBool(block.Valid)
	found := 0

	for i := 0; i < len(stash.blocks); i++ {
		cur := stash.blocks[i]

		match := blockValid &
			utils.CtBool(cur.Valid) &
			utils.CtEqUint64(cur.ID, block.ID)

		cur = CtSelectBlock(match, cur, block)
		stash.blocks[i] = cur
		found |= match
	}

	inserted := found

	for i := 0; i < len(stash.blocks); i++ {
		cur := stash.blocks[i]

		free := utils.CtNot(utils.CtBool(cur.Valid))
		take := blockValid &
			utils.CtNot(inserted) &
			free

		cur = CtSelectBlock(take, cur, block)
		stash.blocks[i] = cur
		inserted |= take
	}

	if blockValid == 0 {
		return true
	}

	return inserted == 1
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

			onPath := utils.CtBool(positionMap.OnPath(
				cur.ID,
				leaf,
				depth,
				pathLen,
			))

			eligible := utils.CtBool(cur.Valid) & onPath
			placed := 0

			for slot := 0; slot < bucketSize; slot++ {
				free := utils.CtNot(used[slot])
				take := eligible & utils.CtNot(placed) & free

				path[depth][slot] = CtSelectBlock(
					take,
					path[depth][slot],
					cur,
				)

				used[slot] |= take
				placed |= take
			}

			cur.Valid = utils.CtSelectBool(placed, cur.Valid, false)
			stash.blocks[i] = cur
		}
	}

	return path
}

func CtSelectBlock[T any](take int, oldValue Block[T], newValue Block[T]) Block[T] {
	if take == 1 {
		return newValue
	}
	return oldValue
}

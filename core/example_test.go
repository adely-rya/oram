package core_test

import (
	"fmt"

	"github.com/adely-rya/oram/core"
)

// An ORAM is written against core.Store (or core.IO[T]) only. Whether the
// records live in memory or in a file, and whether they are encrypted, is
// decided once, where the store is built.
func Example() {
	const n, size = 1024, 64

	// Development: plain memory.
	var s core.Store = core.NewMemory(n, size)

	// Evaluation: the same records, encrypted. Only these lines change.
	var key core.Key // in real use: random, from crypto/rand
	sealer, err := core.NewSealer(key, core.Nonce192)
	if err != nil {
		panic(err)
	}
	sealed, err := core.Seal(core.NewMemory(n, sealer.SealedRecordSize(size)), sealer, 1)
	if err != nil {
		panic(err)
	}
	s = sealed

	buf := make([]byte, s.RecordSize())
	copy(buf, "hello")
	_ = s.WriteAt(7, buf)
	_ = s.ReadAt(7, buf)
	fmt.Println(string(buf[:5]), s.RecordSize())
	// Output: hello 64
}

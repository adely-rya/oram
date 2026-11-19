package core_test

import (
	"encoding/binary"
	"errors"
	"testing"

	"github.com/adely-rya/oram/core"
)

// entry is a sample element type: a fixed 24-byte record.
type entry struct {
	ID, Leaf uint64
	Valid    bool
}

type entryCodec struct{}

func (entryCodec) Size() int { return 24 }

func (entryCodec) Encode(dst []byte, v *entry) {
	binary.LittleEndian.PutUint64(dst[0:], v.ID)
	binary.LittleEndian.PutUint64(dst[8:], v.Leaf)
	var b uint64
	if v.Valid {
		b = 1
	}
	binary.LittleEndian.PutUint64(dst[16:], b)
}

func (entryCodec) Decode(src []byte, v *entry) error {
	b := binary.LittleEndian.Uint64(src[16:])
	if b > 1 {
		return errors.New("entry: corrupt valid flag")
	}
	v.ID = binary.LittleEndian.Uint64(src[0:])
	v.Leaf = binary.LittleEndian.Uint64(src[8:])
	v.Valid = b == 1
	return nil
}

// The same typed code runs unchanged on a plain and on a sealed store:
// that is the point of the layering.
func TestIOOnPlainAndSealedStores(t *testing.T) {
	sealed, _ := newSealed(t, 10, entryCodec{}.Size(), newSealer(t, 1, core.Nonce192), 0)
	for name, s := range map[string]core.Store{
		"plain":  core.NewMemory(10, entryCodec{}.Size()),
		"sealed": sealed,
	} {
		io, err := core.NewIO[entry](s, entryCodec{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if io.Len() != 10 {
			t.Fatalf("%s: Len = %d, want 10", name, io.Len())
		}
		for i := uint64(0); i < 10; i++ {
			e := entry{ID: i * 3, Leaf: i * 5, Valid: i%2 == 0}
			if err := io.Write(i, &e); err != nil {
				t.Fatalf("%s: Write(%d): %v", name, i, err)
			}
		}
		for i := uint64(0); i < 10; i++ {
			var e entry
			if err := io.Read(i, &e); err != nil {
				t.Fatalf("%s: Read(%d): %v", name, i, err)
			}
			if want := (entry{ID: i * 3, Leaf: i * 5, Valid: i%2 == 0}); e != want {
				t.Fatalf("%s: Read(%d) = %+v, want %+v", name, i, e, want)
			}
		}
	}
}

// The codec must fill exactly one record; a mismatch is a wiring mistake.
func TestNewIORejectsSizeMismatch(t *testing.T) {
	if _, err := core.NewIO[entry](core.NewMemory(4, 23), entryCodec{}); err == nil {
		t.Fatal("NewIO accepted a 24-byte codec on 23-byte records")
	}
}

func TestIOPassesErrorsThrough(t *testing.T) {
	io, _ := core.NewIO[entry](core.NewMemory(2, 24), entryCodec{})
	var e entry
	if err := io.Read(2, &e); err == nil {
		t.Fatal("out-of-range Read succeeded")
	}
	if err := io.Write(2, &e); err == nil {
		t.Fatal("out-of-range Write succeeded")
	}
	sealed, _ := newSealed(t, 1, 24, newSealer(t, 1, core.Nonce192), 0)
	sio, _ := core.NewIO[entry](sealed, entryCodec{})
	if err := sio.Read(0, &e); err == nil {
		t.Fatal("reading a never-written sealed record through IO succeeded")
	}
	raw := core.NewMemory(1, 24)
	_ = raw.WriteAt(0, append(make([]byte, 16), 9, 0, 0, 0, 0, 0, 0, 0))
	rio, _ := core.NewIO[entry](raw, entryCodec{})
	if err := rio.Read(0, &e); err == nil {
		t.Fatal("a Decode error was not returned by Read")
	}
}

func TestIODoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("sync.Pool drops items under -race")
	}
	sealed, _ := newSealed(t, 4, 24, newSealer(t, 1, core.Nonce192), 0)
	io, _ := core.NewIO[entry](sealed, entryCodec{})
	e := entry{ID: 1, Leaf: 2, Valid: true}
	_ = io.Write(0, &e) // warm the buffer pools
	allocs := testing.AllocsPerRun(100, func() {
		_ = io.Write(0, &e)
		_ = io.Read(0, &e)
	})
	if allocs != 0 {
		t.Fatalf("%v allocations per typed write+read on a sealed store, want 0", allocs)
	}
}

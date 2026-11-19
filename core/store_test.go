package core_test

import (
	"bytes"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/core/storetest"
)

func TestMemoryContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
		return core.NewMemory(n, size)
	})
}

var fileCount atomic.Int64

func newFile(t *testing.T, n uint64, size int) *core.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "store"+strconv.FormatInt(fileCount.Add(1), 10))
	f, err := core.NewFile(path, n, size)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func TestFileContract(t *testing.T) {
	storetest.Run(t, func(t *testing.T, n uint64, size int) core.Store {
		return newFile(t, n, size)
	})
}

// A fresh Memory or File is all zeros; ORAMs may rely on that only for
// unencrypted stores.
func TestFreshPlainStoresAreZero(t *testing.T) {
	for name, s := range map[string]core.Store{
		"Memory": core.NewMemory(3, 10),
		"File":   newFile(t, 3, 10),
	} {
		buf := bytes.Repeat([]byte{0xff}, 10)
		for i := uint64(0); i < 3; i++ {
			if err := s.ReadAt(i, buf); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if !bytes.Equal(buf, make([]byte, 10)) {
				t.Fatalf("%s: fresh record %d is %x, want zeros", name, i, buf)
			}
		}
	}
}

func TestNewRejectsBadSizes(t *testing.T) {
	for _, c := range []struct {
		n    uint64
		size int
	}{{0, 8}, {8, 0}, {8, -1}, {1 << 62, 8}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("NewMemory(%d, %d) did not panic", c.n, c.size)
				}
			}()
			core.NewMemory(c.n, c.size)
		}()
		if _, err := core.NewFile(filepath.Join(t.TempDir(), "x"), c.n, c.size); err == nil {
			t.Errorf("NewFile(%d, %d) succeeded", c.n, c.size)
		}
	}
}

// The data written to a File survives reopening it.
func TestFilePersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "persist")
	f, err := core.NewFile(path, 4, 8)
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("abcdefgh")
	if err := f.WriteAt(2, want); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	g, err := core.NewFile(path, 4, 8)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	got := make([]byte, 8)
	if err := g.ReadAt(2, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("after reopening, record 2 = %q, want %q", got, want)
	}
}

func TestFill(t *testing.T) {
	s := core.NewMemory(5, 4)
	if err := core.Fill(s, []byte{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	for i := uint64(0); i < 5; i++ {
		if err := s.ReadAt(i, buf); err != nil || !bytes.Equal(buf, []byte{1, 2, 3, 4}) {
			t.Fatalf("record %d = %v, %v after Fill", i, buf, err)
		}
	}
	if err := core.Fill(s, []byte{1}); err == nil {
		t.Fatal("Fill with a value of the wrong size succeeded")
	}
}

// Plain stores read and write without allocating.
func TestPlainStoresDoNotAllocate(t *testing.T) {
	for name, s := range map[string]core.Store{
		"Memory": core.NewMemory(4, 64),
		"File":   newFile(t, 4, 64),
	} {
		buf := make([]byte, 64)
		allocs := testing.AllocsPerRun(100, func() {
			_ = s.WriteAt(1, buf)
			_ = s.ReadAt(1, buf)
		})
		if allocs != 0 {
			t.Errorf("%s: %v allocations per write+read, want 0", name, allocs)
		}
	}
}

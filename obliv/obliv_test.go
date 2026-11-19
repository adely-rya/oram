package obliv

import (
	"cmp"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/adely-rya/oram/ct"
	"github.com/adely-rya/oram/rng"
)

var _ ForkRand[*rng.Rand] = (*rng.Rand)(nil)

// recFuncs bundles the two functions the tests pass around, so that a test
// helper can hand both to whichever algorithm it runs.
type recFuncs struct {
	less Less[rec]
	swap CondSwap[rec]
}

// parConfig is one way of calling an algorithm. Small MinSpan values
// force the parallel code paths even on short inputs, which is where the
// boundary cases are.
type parConfig struct {
	name string
	opts []Option
}

var parConfigs = []parConfig{
	{"serial", nil},
	{"threads=1", []Option{Threads(1)}},
	{"threads=2/min=4", []Option{Threads(2), MinSpan(4)}},
	{"threads=3/min=4", []Option{Threads(3), MinSpan(4)}},
	{"threads=4/min=8", []Option{Threads(4), MinSpan(8)}},
	{"threads=8/min=16", []Option{Threads(8), MinSpan(16)}},
	{"threads=8/default", []Option{Threads(8)}},
}

var parSizes = func() []int {
	s := []int{}
	for n := 0; n <= 70; n++ {
		s = append(s, n)
	}
	return append(s, 127, 128, 129, 1000, 4096, 5000)
}()

// pairTestOpts is the parallel configuration used when comparing the set
// of touched pairs with the serial run.
var pairTestOpts = []Option{Threads(4), MinSpan(8)}

var pairTestSizes = []int{0, 1, 2, 3, 9, 64, 100, 257, 1000}

// pairRecorder collects the position pairs passed to CondSwap, possibly
// from many goroutines at once.
type pairRecorder struct {
	mu    sync.Mutex
	base  uintptr
	pairs [][2]int
}

func newPairRecorder(xs []rec) *pairRecorder {
	return &pairRecorder{base: uintptr(unsafe.Pointer(unsafe.SliceData(xs)))}
}

func (pr *pairRecorder) funcs() recFuncs {
	size := unsafe.Sizeof(rec{})
	pos := func(p *rec) int { return int((uintptr(unsafe.Pointer(p)) - pr.base) / size) }
	return recFuncs{
		less: recLess,
		swap: func(c ct.Bit, a, b *rec) {
			pr.mu.Lock()
			pr.pairs = append(pr.pairs, [2]int{pos(a), pos(b)})
			pr.mu.Unlock()
			recSwap(c, a, b)
		},
	}
}

// sorted returns the recorded pairs as a sorted multiset. Parallel runs
// touch pairs in a scheduler-dependent order, so they are compared this
// way.
func (pr *pairRecorder) sorted() [][2]int {
	out := slices.Clone(pr.pairs)
	slices.SortFunc(out, func(a, b [2]int) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	return out
}

// checkSamePairs runs serial once and parallel twice (on fresh inputs from
// mk) and fails unless all three touched the same multiset of pairs.
func checkSamePairs(t *testing.T, name string, n int, mk func() []rec,
	serial, parallel func(xs []rec, f recFuncs)) {
	t.Helper()
	run := func(f func(xs []rec, fs recFuncs)) [][2]int {
		xs := mk()
		pr := newPairRecorder(xs)
		f(xs, pr.funcs())
		return pr.sorted()
	}
	s, p1, p2 := run(serial), run(parallel), run(parallel)
	if !slices.Equal(s, p1) {
		t.Fatalf("%s n=%d: parallel run touched a different set of pairs from the serial run", name, n)
	}
	if !slices.Equal(p1, p2) {
		t.Fatalf("%s n=%d: parallel runs on different inputs touched different pairs", name, n)
	}
}

func benchThreads() []int { return []int{1, runtime.GOMAXPROCS(0)} }

// concurrencyProbe detects whether CondSwap ever runs on two goroutines at
// once. The first call waits (up to a timeout) inside CondSwap until a
// second call is in flight at the same time. A serial run can never
// produce that second concurrent call, so it times out.
type concurrencyProbe struct {
	inFlight atomic.Int32
	first    atomic.Bool
	met      chan struct{}
	once     sync.Once
}

func newConcurrencyProbe() *concurrencyProbe {
	return &concurrencyProbe{met: make(chan struct{})}
}

func (cp *concurrencyProbe) funcs() recFuncs {
	return recFuncs{
		less: recLess,
		swap: func(c ct.Bit, a, b *rec) {
			if cp.inFlight.Add(1) >= 2 {
				cp.once.Do(func() { close(cp.met) })
			}
			if cp.first.CompareAndSwap(false, true) {
				select {
				case <-cp.met:
				case <-time.After(2 * time.Second):
				}
			}
			recSwap(c, a, b)
			cp.inFlight.Add(-1)
		},
	}
}

func (cp *concurrencyProbe) sawConcurrency() bool {
	select {
	case <-cp.met:
		return true
	default:
		return false
	}
}

// The parallel tests above compare against the serial result, which a
// version that silently ignored Threads would also pass. This checks the
// work really is spread over goroutines.
func TestThreadsRunConcurrently(t *testing.T) {
	const n = 4096
	opts := []Option{Threads(4), MinSpan(64)}
	cases := map[string]func(f recFuncs){
		"Sort":    func(f recFuncs) { Sort(identity(n), f.less, f.swap, opts...) },
		"Compact": func(f recFuncs) { Compact(identity(n), make([]ct.Bit, n), f.swap, opts...) },
		"Shuffle": func(f recFuncs) { Shuffle(identity(n), f.swap, testRand(3), opts...) },
	}
	for name, run := range cases {
		cp := newConcurrencyProbe()
		run(cp.funcs())
		if !cp.sawConcurrency() {
			t.Errorf("%s with Threads(4): CondSwap never ran on two goroutines at once", name)
		}
	}
}

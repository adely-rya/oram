package par

import (
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// 各番号がちょうど 1 回ずつ呼ばれ、入れ子にしても全部終わること。
func checkRun(t *testing.T) {
	t.Helper()
	for _, n := range []int{0, 1, 2, 7, 64} {
		hits := make([]atomic.Int32, n)
		Run(n, func(w int) { hits[w].Add(1) })
		for w := range hits {
			if h := hits[w].Load(); h != 1 {
				t.Fatalf("n=%d: index %d ran %d times", n, w, h)
			}
		}
	}
	var leaves atomic.Int64
	var nest func(depth int)
	nest = func(depth int) {
		if depth == 0 {
			leaves.Add(1)
			return
		}
		Run(8, func(int) { nest(depth - 1) })
	}
	nest(3)
	if got := leaves.Load(); got != 8*8*8 {
		t.Fatalf("nested: %d leaves, want %d", got, 8*8*8)
	}
}

// allowedCPUs は呼んだスレッドがいま動いてよい CPU の並び(/proc/thread-self/status)。
func allowedCPUs(t *testing.T) []int {
	t.Helper()
	b, err := os.ReadFile("/proc/thread-self/status")
	if err != nil {
		t.Fatal(err)
	}
	for l := range strings.SplitSeq(string(b), "\n") {
		if v, ok := strings.CutPrefix(l, "Cpus_allowed_list:"); ok {
			cpus, err := ParseCPUList(v)
			if err != nil {
				t.Fatal(err)
			}
			return cpus
		}
	}
	t.Fatal("no Cpus_allowed_list")
	return nil
}

func TestRun(t *testing.T) { checkRun(t) }

// 役割を決めると、Run の中はバッチ用の CPU、外は残りの CPU で動く。CPU が 2 つ以上
// 要る(CPU 0 をバッチ、残りを rest にする)。
func TestRoles(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.NumCPU() < 2 {
		t.Skip("needs linux and 2 CPUs")
	}
	all := allowedCPUs(t)
	defer func() { current.Store(nil); _ = bindProcess(mustMask(t, all)); runtime.SetDefaultGOMAXPROCS() }()
	batch, rest := all[:1], all[1:]
	if err := SetRoles(batch, rest); err != nil {
		t.Fatal(err)
	}
	// 自動の更新で rest の数に縮まないこと(縮むとバッチが rest 個の P でしか動かない)。
	if got := runtime.GOMAXPROCS(0); got != len(all) {
		t.Fatalf("GOMAXPROCS %d after SetRoles, want %d", got, len(all))
	}
	checkRun(t)
	var wrong atomic.Int32
	Run(4, func(int) {
		if !slices.Equal(allowedCPUs(t), batch) {
			wrong.Add(1)
		}
	})
	if wrong.Load() != 0 {
		t.Fatalf("%d batch goroutines ran outside the batch CPUs", wrong.Load())
	}
	Pin(func() {
		if got := allowedCPUs(t); !slices.Equal(got, batch) {
			t.Errorf("inside Pin: %v, want %v", got, batch)
		}
	})
	runtime.LockOSThread()
	got := allowedCPUs(t)
	runtime.UnlockOSThread()
	if !slices.Equal(got, rest) {
		t.Fatalf("outside: %v, want %v", got, rest)
	}
}

func mustMask(t *testing.T, cpus []int) cpuMask {
	m, err := maskOf(cpus)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestParseCPUList(t *testing.T) {
	got, err := ParseCPUList("10-14, 0-4,3")
	if err != nil {
		t.Fatal(err)
	}
	if want := []int{0, 1, 2, 3, 4, 10, 11, 12, 13, 14}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, bad := range []string{"a", "3-1", "1-x"} {
		if _, err := ParseCPUList(bad); err == nil {
			t.Fatalf("%q parsed", bad)
		}
	}
}

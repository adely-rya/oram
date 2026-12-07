// Package par runs the parallel loops of the ORAM code. By default it just
// starts goroutines (what the code did before). After SetRoles, the goroutines
// that do batch work run on the batch CPUs and everything else (migration,
// network, GC) on the other CPUs, so the two never take each other's cores.
//
// par は ORAM の並列ループを回す。既定ではゴルーチンを立てるだけ(以前と同じ)。
// SetRoles の後は、バッチの仕事をするゴルーチンはバッチ用の CPU で、それ以外
// (移行・通信・GC)は残りの CPU で動くので、互いのコアを取り合わない。
package par

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// roles holds the CPU masks set by SetRoles; nil means no pinning.
type roles struct{ batch, rest cpuMask }

var current atomic.Pointer[roles]

// SetRoles binds the whole process to rest and makes Run and Pin move batch
// work onto batch. Call it once at startup, before any loop runs. The two
// lists should not overlap; on a machine with SMT, give one CPU per physical
// core in batch and leave its sibling out of both lists.
//
// SetRoles はプロセス全体を rest に縛り、Run と Pin がバッチの仕事を batch に
// 移すようにする。起動時に、ループが動く前に一度だけ呼ぶ。2 つの並びは重ねない
// こと。SMT のある機械では、batch には物理コアごとに CPU を 1 つ入れ、その相方は
// どちらにも入れない。
func SetRoles(batch, rest []int) error {
	b, err := maskOf(batch)
	if err != nil {
		return err
	}
	r, err := maskOf(rest)
	if err != nil {
		return err
	}
	// Go は既定で GOMAXPROCS をプロセスの CPU マスクに合わせて定期的に変える(Go 1.25 から)。
	// プロセスを rest に縛るとそれが rest の数まで縮み、バッチが rest 個の P でしか動かなくなる
	// (omvm で 20 → 2 になり、バッチが 3 倍遅くなった)。明示して自動の更新を止める。
	runtime.GOMAXPROCS(len(batch) + len(rest))
	if err := bindProcess(r); err != nil {
		return err
	}
	current.Store(&roles{b, r})
	return nil
}

// Pin runs f on the calling goroutine as batch work: the goroutine is locked
// to its OS thread, which is moved to the batch CPUs for the duration of f
// and back to the rest afterwards. Enter the batch with Pin, so that its
// serial parts also run on the batch CPUs; do not call it from inside f.
//
// Pin は f を呼んだゴルーチンでバッチの仕事として実行する: ゴルーチンを OS
// スレッドに固定し、f の間だけそのスレッドをバッチ用の CPU に移して、終わったら
// 戻す。バッチの直列の部分もバッチ用の CPU で動くよう、バッチには Pin で入る。
// f の中から呼ばないこと。
func Pin(f func()) {
	r := current.Load()
	if r == nil {
		f()
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	_ = bindThread(r.batch) // 失敗しても正しさは変わらない(縛れないだけ)
	defer bindThread(r.rest)
	f()
}

// Run calls f(0), …, f(n-1) concurrently and returns when all have
// returned. Without roles, f(0) runs on the caller and the others on new
// goroutines. With roles, every index gets its own goroutine that pins
// itself (Pin), and the caller only waits.
//
// Run は f(0)…f(n-1) を並行に呼び、全部が戻ってから戻る。役割が無ければ f(0) は
// 呼んだゴルーチンで、残りは新しいゴルーチンで動く。役割があれば番号ごとに
// ゴルーチンを立てて各自が Pin し、呼んだ側は待つだけ。
func Run(n int, f func(w int)) {
	if n <= 0 {
		return
	}
	var wg sync.WaitGroup
	if current.Load() == nil {
		for w := 1; w < n; w++ {
			wg.Go(func() { f(w) })
		}
		f(0)
	} else {
		for w := range n {
			wg.Go(func() { Pin(func() { f(w) }) })
		}
	}
	wg.Wait()
}

// Both runs f and g concurrently (Run with two indices).
//
// Both は f と g を並行に実行する(番号 2 つの Run)。
func Both(f, g func()) {
	Run(2, func(w int) {
		if w == 0 {
			f()
		} else {
			g()
		}
	})
}

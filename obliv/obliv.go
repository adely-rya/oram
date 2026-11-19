// Package obliv provides oblivious algorithms: their sequence of memory
// accesses depends only on public sizes, never on the data.
//
// Each algorithm works on any element type through the functions it needs,
// supplied by the caller: Sort takes a Less and a CondSwap, Compact and
// Shuffle only a CondSwap. Every algorithm runs serially by default and in
// parallel when given the Threads option:
//
//	obliv.Sort(xs, less, swap)                   // serial
//	obliv.Sort(xs, less, swap, obliv.Threads(8)) // parallel
//
// The parallel versions run exactly the same network of (conditional)
// swaps as the serial ones; they only run independent parts of it on
// different goroutines. Sort and Compact therefore produce exactly the
// serial result, and every algorithm touches the same set of position
// pairs as its serial version. What goroutines may change is the order in
// which those pairs are touched, which is decided by the scheduler, not by
// the data.
//
// Faster forms specialized to flat word arrays may be added later; the
// generic form then serves as their reference implementation in tests.
//
// obliv パッケージはオブリビアスなアルゴリズムを提供する。メモリアクセスの列は
// 公開された大きさだけで決まり、データには決して依存しない。
//
// どのアルゴリズムも、呼び出し側が渡す、そのアルゴリズムが必要とする関数だけを
// 通して任意の要素型に使える。Sort は Less と CondSwap を、Compact と Shuffle は
// CondSwap だけを受け取る。既定では逐次で動き、Threads オプションを渡すと並列で
// 動く(上の例)。
//
// 並列版は逐次版とまったく同じ(条件付き)入れ替えのネットワークを実行し、その
// うち独立な部分を別々のゴルーチンで走らせるだけである。そのため Sort と Compact
// は逐次版と完全に同じ結果を返し、どのアルゴリズムも逐次版と同じ位置のペアの
// 集合に触れる。ゴルーチンによって変わり得るのはペアに触れる順序だけで、それを
// 決めるのはスケジューラであってデータではない。
//
// 平坦なワード配列に特化した高速版は後で追加するかもしれない。そのときは汎用版が
// テストでの参照実装になる。
package obliv

import (
	"sync"

	"github.com/adely-rya/oram/ct"
)

// Less reports whether *a orders strictly before *b (1) or not (0). It is
// what Sort compares with.
//
// Like CondSwap, it must be constant-time: its running time and memory
// accesses must not depend on the element values. With the Threads option
// it is called concurrently on disjoint elements, so it must not share
// mutable state.
//
// Less は *a が *b より厳密に前に並ぶなら 1 を、そうでなければ 0 を返す。Sort が
// 比較に使う。
//
// CondSwap と同様に定数時間でなければならない。実行時間とメモリアクセスが要素の
// 値に依存してはならない。Threads オプション付きでは重ならない要素に対して並行に
// 呼ばれるので、書き換えられる状態を共有してはならない。
type Less[T any] func(a, b *T) ct.Bit

// CondSwap swaps *a and *b in place if c == 1 and leaves them unchanged if
// c == 0, in time and with memory accesses independent of c and of the
// values. Every algorithm here moves elements only through it.
//
// CondSwap は c == 1 なら *a と *b をその場で入れ替え、c == 0 ならそのままにする。
// 時間とメモリアクセスは c にも値にも依存してはならない。ここのアルゴリズムは、
// 要素をすべてこれを通して動かす。
type CondSwap[T any] func(c ct.Bit, a, b *T)

// LessUint64 is Less for uint64 elements.
//
// LessUint64 は uint64 の要素の Less。
func LessUint64(a, b *uint64) ct.Bit { return ct.Less(*a, *b) }

// SwapUint64 is CondSwap for uint64 elements.
//
// SwapUint64 は uint64 の要素の CondSwap。
func SwapUint64(c ct.Bit, a, b *uint64) {
	t := (*a ^ *b) & c.Mask()
	*a ^= t
	*b ^= t
}

// Rand is the randomness Shuffle needs.
//
// Rand は Shuffle が必要とする乱数。
type Rand interface {
	// Uint64N returns a random value in [0, n) in time independent of
	// the value drawn.
	// Uint64N は [0, n) の乱数を、引いた値によらない時間で返す。
	Uint64N(n uint64) uint64
	// Bit returns a random ct.Bit.
	// Bit はランダムな ct.Bit を返す。
	Bit() ct.Bit
}

// ForkRand is randomness that can also hand an independent generator to
// another goroutine. *rng.Rand satisfies ForkRand[*rng.Rand].
//
// ForkRand は、別のゴルーチンに独立した乱数生成器を渡すこともできる乱数。
// *rng.Rand は ForkRand[*rng.Rand] を満たす。
type ForkRand[R any] interface {
	Rand
	// Fork returns a new generator seeded from this one. Forking in a
	// fixed order keeps a seeded run reproducible even though the
	// children then run concurrently.
	// Fork はこの生成器から seed を取った新しい生成器を返す。決まった順序で
	// Fork すれば、子が並行に動いても、seed を固定した実行は再現できる。
	Fork() R
}

// DefaultMinSpan follows SONIC's default for elements of at most 128 bytes
// (sortshuffle/par/bitonic.hpp, bitonic_options_default). SONIC lowers or
// raises it for other element sizes; tune it with a benchmark.
//
// DefaultMinSpan は、要素が 128 バイト以下のときの SONIC の既定値に合わせている
// (sortshuffle/par/bitonic.hpp の bitonic_options_default)。SONIC は要素の
// 大きさに応じてこの値を上下させる。調整はベンチマークで行うこと。
const DefaultMinSpan = 2048

// Option configures one call of an algorithm.
//
// It takes and returns the configuration by value: passing a pointer to an
// unknown function would make the configuration escape to the heap, and
// the serial algorithms promise not to allocate.
//
// Option はアルゴリズムの1回の呼び出しを設定する。
//
// 設定は値で受け取って値で返す。正体の分からない関数にポインタを渡すと設定が
// ヒープに逃げてしまうが、逐次版のアルゴリズムはアロケーションしないことを
// 約束しているからである。
type Option func(config) config

type config struct {
	threads int
	minSpan int
}

// Threads spreads the work over n goroutines. n <= 1 runs serially (the
// default).
//
// Threads は仕事を n 個のゴルーチンに分ける。n <= 1 は逐次で動く(既定)。
func Threads(n int) Option {
	return func(c config) config {
		c.threads = n
		return c
	}
}

// MinSpan sets the smallest range worth splitting across goroutines;
// smaller ranges run serially, since starting a goroutine costs more than
// the work. n <= 0 means DefaultMinSpan. It has no effect without Threads.
//
// MinSpan は、ゴルーチンに分ける価値のある最小の範囲を設定する。それより小さい
// 範囲は逐次で動かす(ゴルーチンを起動するコストの方が仕事より大きいため)。
// n <= 0 は DefaultMinSpan を意味する。Threads が無ければ効果はない。
func MinSpan(n int) Option {
	return func(c config) config {
		c.minSpan = n
		return c
	}
}

func newConfig(opts []Option) config {
	c := config{threads: 1, minSpan: DefaultMinSpan}
	for _, opt := range opts {
		c = opt(c)
	}
	if c.minSpan <= 0 {
		c.minSpan = DefaultMinSpan
	}
	return c
}

func (c config) parallel() bool { return c.threads > 1 }

// splitThreads divides a thread budget between two independent subtasks,
// as SONIC's split_threads does.
//
// splitThreads は、スレッドの予算を2つの独立な部分仕事に分ける(SONIC の
// split_threads と同じ)。
func splitThreads(threads int) (left, right int) {
	left = threads / 2
	right = threads - left
	if left < 1 {
		left = 1
	}
	return left, right
}

// both runs f on the current goroutine and g on a new one, and returns
// when both are done.
//
// both は f を現在のゴルーチンで、g を新しいゴルーチンで実行し、両方が終わって
// から戻る。
func both(f, g func()) {
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		g()
	}()
	f()
	wg.Wait()
}

// forRange calls body(i) for every i in [lo, hi). When the range is long
// enough it is cut into one contiguous chunk per thread. The iterations
// must be independent of each other.
//
// forRange は [lo, hi) のすべての i について body(i) を呼ぶ。範囲が十分長ければ、
// スレッドごとに1つの連続した塊に分ける。各反復は互いに独立でなければならない。
func forRange(lo, hi, threads, minSpan int, body func(i int)) {
	n := hi - lo
	if threads <= 1 || n < minSpan {
		for i := lo; i < hi; i++ {
			body(i)
		}
		return
	}
	chunk := (n + threads - 1) / threads
	var wg sync.WaitGroup
	for start := lo; start < hi; start += chunk {
		end := min(start+chunk, hi)
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := start; i < end; i++ {
				body(i)
			}
		}()
	}
	wg.Wait()
}

// Package ballsbins bounds the load of balls thrown into bins: the
// smallest capacity that no bin exceeds except with probability 2^-lambda.
//
// Several oblivious algorithms size a fixed-capacity buffer this way, so
// that the capacity depends only on public counts and overflowing it is
// negligible: Snoopy's load balancer pads every subORAM batch to
// MaxLoad(requests, subORAMs, lambda), and SONIC caps the number of blocks
// one eviction round routes from the global stash to a subtree with it.
//
// ballsbins パッケージは、玉を箱に投げたときの1つの箱の玉の数の上限を与える。
// どの箱も確率 2^-lambda でしか超えない最小の容量である。
//
// いくつかのオブリビアスなアルゴリズムが、固定容量のバッファの大きさをこれで
// 決める。容量が公開された個数だけで決まり、あふれる確率が無視できるように
// するためである。Snoopy の LB は各 subORAM へのバッチを
// MaxLoad(要求の数, subORAM の数, lambda) 件に埋め、SONIC は退避1ラウンドで
// グローバル stash から1つの部分木へ送るブロック数の上限にこれを使う。
package ballsbins

import (
	"fmt"
	"math"
)

// MaxLoad returns a bound on the number of balls that land in any one bin
// when balls balls are thrown uniformly and independently into bins bins:
// the probability that some bin receives more is at most 2^-lambda. It
// never exceeds balls.
//
// It is Theorem 3 of Snoopy (Dauterman et al., SOSP'21), the same formula
// as SONIC's balls_and_bins_integer (zingoram/analysis.hpp) and Snoopy's
// GetPaddedReqsPerSuboram (load_balancer/host/host.cpp):
//
//	μ = balls/bins,  γ = ln(bins · 2^lambda)
//	MaxLoad = min(balls, ⌈μ · exp(W0(e^-1 · (γ/μ − 1)) + 1)⌉)
//
// where W0 is the principal branch of the Lambert W function. The balls
// must really be independent and uniform: callers make them so by
// deduplicating keys and mapping them with a secret PRF.
//
// MaxLoad は、balls 個の玉を bins 個の箱に一様かつ独立に投げたとき、どの箱の
// 玉の数もこれを超える確率が 2^-lambda 以下になる上限を返す。balls を超える
// ことはない。
//
// Snoopy(Dauterman ほか、SOSP'21)の Theorem 3 で、SONIC の
// balls_and_bins_integer(zingoram/analysis.hpp)や Snoopy の
// GetPaddedReqsPerSuboram(load_balancer/host/host.cpp)と同じ式(上)。
// W0 は Lambert W 関数の主枝。玉は本当に独立で一様でなければならない。
// 呼び出し側は、キーの重複を除き、秘密の PRF で写すことでそうする。
func MaxLoad(balls, bins, lambda uint64) (uint64, error) {
	b, err := bound(balls, bins, lambda)
	if err != nil {
		return 0, err
	}
	return uint64(math.Ceil(b)), nil
}

// bound is MaxLoad before rounding up (SONIC's balls_and_bins). The
// operations are in the same order as the C++ so that floating-point
// rounding matches its golden values.
//
// bound は切り上げる前の MaxLoad(SONIC の balls_and_bins)。浮動小数点の丸めを
// C++ の正解値と揃えるため、演算の順序を C++ と同じにしてある。
func bound(balls, bins, lambda uint64) (float64, error) {
	if bins == 0 || lambda == 0 {
		return 0, fmt.Errorf("ballsbins: need positive bins and lambda, got %d and %d", bins, lambda)
	}
	// No balls: the formula divides 0 by 0 (γ/μ with μ = 0) and yields NaN.
	// 玉が無い: 式は γ/μ で 0 で割って NaN になる。
	if balls == 0 {
		return 0, nil
	}
	r, s, l := float64(balls), float64(bins), float64(lambda)
	mu := r / s
	gamma := -math.Log(1.0 / (s * math.Pow(2.0, l)))
	// bins·2^lambda must be a finite float64; otherwise the formula yields
	// NaN, which converts to an implementation-dependent integer (2^63 on
	// amd64). The C++ order of operations is kept for its golden values.
	// bins·2^lambda は有限の float64 でなければならない。そうでないと式が NaN
	// になり、整数への変換が実装依存になる(amd64 では 2^63)。正解値と合わせる
	// ため、演算の順序は C++ のままにしてある。
	if math.IsInf(gamma, 0) {
		return 0, fmt.Errorf("ballsbins: bins·2^lambda overflows float64 (bins=%d, lambda=%d)", bins, lambda)
	}
	inner := gamma/mu - 1.0
	w := lambertW0(math.Exp(-1.0) * inner)
	return math.Min(r, mu*math.Exp(w+1.0)), nil
}

// lambertW0 returns the principal branch W0(x) of the Lambert W function:
// the w >= -1 with w·e^w = x. x must be >= -1/e, which bound's argument
// always is.
//
// SONIC's C++ uses Veberic's implementation (GPL v3). To keep that license
// out, this is not a port but a standard Halley iteration; it is checked
// against the C++ golden values (testdata/balls_golden.txt).
//
// lambertW0 は Lambert W 関数の主枝 W0(x)、つまり w·e^w = x を満たす w >= -1 を
// 返す。x >= -1/e であること(bound の引数は常に満たす)。
//
// SONIC の C++ は Veberic の実装(GPL v3)を使っているが、ライセンスを持ち込まない
// よう移植せず、標準的な Halley 法で独自に解いている。正しさは C++ が出した
// 正解値(testdata/balls_golden.txt)と照合して確かめる。
func lambertW0(x float64) float64 {
	const invE = 1 / math.E
	switch {
	case x == 0:
		return 0
	case x <= -invE:
		// The branch point; also catches x a rounding error below -1/e.
		// 分岐点。浮動小数点の誤差で -1/e をわずかに下回った場合もここに含める。
		return -1
	}

	// Initial guess: a series near the branch point, log1p for small x,
	// the asymptotic expansion for large x.
	// 初期値: 分岐点の近くは級数展開、小さい x は log1p、大きい x は漸近展開。
	var w float64
	switch {
	case x < -0.25:
		p := math.Sqrt(2 * (math.E*x + 1))
		w = -1 + p - p*p/3 + 11.0/72*p*p*p
	case x < 3:
		w = math.Log1p(x)
	default:
		lx := math.Log(x)
		w = lx - math.Log(lx)
	}

	// Halley's method on f(w) = w·e^w − x, which converges cubically.
	// Halley 法: f(w) = w·e^w − x の根を3次収束で求める。
	for range 100 {
		ew := math.Exp(w)
		f := w*ew - x
		wp1 := w + 1
		step := f / (ew*wp1 - (w+2)*f/(2*wp1))
		w -= step
		if math.Abs(step) <= 1e-15*(1+math.Abs(w)) {
			break
		}
	}
	return w
}

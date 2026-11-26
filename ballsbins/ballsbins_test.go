package ballsbins

import (
	"bufio"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// MaxLoad and bound match SONIC's C++ balls_and_bins_integer and
// balls_and_bins on 810 inputs (made by testdata/balls_golden.cpp). The
// Lambert W is our own, so this is the check against the C++.
//
// MaxLoad と bound は SONIC の C++ の balls_and_bins_integer・balls_and_bins と
// 810 件で一致する(testdata/balls_golden.cpp で作った値)。Lambert W は独自実装
// なので、ここが C++ との照合になる。
func TestMatchesSONICCpp(t *testing.T) {
	f, err := os.Open("testdata/balls_golden.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		balls, bins, lambda := parseUint(t, fields[1]), parseUint(t, fields[2]), parseUint(t, fields[3])
		wantReal, err := strconv.ParseFloat(fields[4], 64)
		if err != nil {
			t.Fatal(err)
		}
		wantInt := parseUint(t, fields[5])
		got, err := bound(balls, bins, lambda)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(got-wantReal) > 1e-9*math.Max(1, wantReal) {
			t.Errorf("bound(%d, %d, %d) = %.17g, C++ gives %.17g", balls, bins, lambda, got, wantReal)
		}
		if gotInt, _ := MaxLoad(balls, bins, lambda); gotInt != wantInt {
			t.Errorf("MaxLoad(%d, %d, %d) = %d, C++ gives %d", balls, bins, lambda, gotInt, wantInt)
		}
		n++
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no golden values read")
	}
}

func parseUint(t *testing.T, s string) uint64 {
	t.Helper()
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// lambertW0 satisfies w·e^w = x near the branch point, near 0 and for
// large x.
//
// lambertW0 は w·e^w = x を満たす。分岐点の近く、0 の近く、大きい値で確かめる。
func TestLambertW0(t *testing.T) {
	for _, x := range []float64{-1 / math.E, -0.3678, -0.36, -0.3, -0.25, -0.1, -1e-9, 0, 1e-9, 0.04, 0.5, 1, math.E, 3, 10, 1e3, 1e8, 1e20} {
		w := lambertW0(x)
		if w < -1 || math.Abs(w*math.Exp(w)-x) > 1e-12*math.Max(1, math.Abs(x)) {
			t.Errorf("lambertW0(%g) = %g, w·e^w = %g", x, w, w*math.Exp(w))
		}
	}
	if got := lambertW0(math.E); math.Abs(got-1) > 1e-15 {
		t.Errorf("lambertW0(e) = %.17g, want 1", got)
	}
}

// Zero bins or a zero lambda are rejected.
//
// 箱が 0 個、または lambda が 0 なら拒否する。
func TestRejectsBadArguments(t *testing.T) {
	if _, err := MaxLoad(10, 0, 128); err == nil {
		t.Error("accepted 0 bins")
	}
	if _, err := MaxLoad(10, 4, 0); err == nil {
		t.Error("accepted lambda 0")
	}
}

// The bound solves the equation it is derived from: with x = bound/μ, the
// union bound bins · (e^(x-1) / x^x)^μ over the Chernoff tail equals
// 2^-lambda. This checks the Lambert W step independently of the C++.
//
// 上限は導出元の等式を解いている: x = bound/μ のとき、Chernoff の裾の上界
// (e^(x-1) / x^x)^μ に箱の数を掛けた和集合上界が 2^-lambda に等しい。C++ とは
// 独立に Lambert W の段を確かめる。
func TestSolvesChernoffUnionBound(t *testing.T) {
	for _, balls := range []uint64{16, 100, 1000, 4096, 65536, 1 << 20} {
		for _, bins := range []uint64{2, 4, 16, 64, 256} {
			for _, lambda := range []uint64{40, 80, 128} {
				b, err := bound(balls, bins, lambda)
				if err != nil {
					t.Fatal(err)
				}
				if b >= float64(balls) {
					continue // capped by min(balls, ·) / min(balls, ·) で頭打ち
				}
				mu := float64(balls) / float64(bins)
				x := b / mu
				logUnion := math.Log(float64(bins)) + mu*((x-1)-x*math.Log(x))
				target := -float64(lambda) * math.Ln2
				if math.Abs(logUnion-target) > 1e-9*math.Abs(target) {
					t.Errorf("balls=%d bins=%d lambda=%d: log(union bound) = %g, want %g", balls, bins, lambda, logUnion, target)
				}
			}
		}
	}
}

// With a small lambda the bound can be tested by simulation: the fullest
// bin exceeds MaxLoad in at most about a 2^-lambda fraction of trials.
//
// lambda が小さければシミュレーションで確かめられる: 最も多い箱が MaxLoad を
// 超えるのは、試行のおよそ 2^-lambda の割合以下。
func TestSimulation(t *testing.T) {
	const lambda, trials = 7, 5000
	r := rand.New(rand.NewPCG(1, 2))
	for _, c := range []struct{ balls, bins uint64 }{{1000, 10}, {4096, 64}, {200, 50}} {
		limit, err := MaxLoad(c.balls, c.bins, lambda)
		if err != nil {
			t.Fatal(err)
		}
		counts := make([]uint64, c.bins)
		over := 0
		for range trials {
			clear(counts)
			fullest := uint64(0)
			for range c.balls {
				i := r.Uint64N(c.bins)
				counts[i]++
				fullest = max(fullest, counts[i])
			}
			if fullest > limit {
				over++
			}
		}
		if allowed := trials>>lambda + 5; over > allowed {
			t.Errorf("balls=%d bins=%d: fullest bin exceeded MaxLoad=%d in %d of %d trials, allowed %d",
				c.balls, c.bins, limit, over, trials, allowed)
		}
	}
}

// Edge cases: no balls gives 0, a single bin holds every ball, and a
// bins·2^lambda too large for float64 is rejected instead of yielding NaN.
//
// 端の値: 玉が無ければ 0、箱が1つなら全部の玉、float64 に収まらない
// bins·2^lambda は NaN を返さずに拒否する。
func TestEdges(t *testing.T) {
	for _, c := range []struct{ balls, bins, lambda, want uint64 }{
		{0, 4, 128, 0},
		{5, 1, 128, 5},
		{1, 1000, 128, 1},
		{10, 4, 1000, 10},
	} {
		got, err := MaxLoad(c.balls, c.bins, c.lambda)
		if err != nil || got != c.want {
			t.Errorf("MaxLoad(%d, %d, %d) = %d, %v; want %d", c.balls, c.bins, c.lambda, got, err, c.want)
		}
	}
	// 4·2^1023 overflows float64 although 2^1023 does not.
	// 2^1023 は有限だが 4·2^1023 は float64 からあふれる。
	for _, lambda := range []uint64{1023, 1100} {
		if _, err := MaxLoad(10, 4, lambda); err == nil {
			t.Errorf("accepted lambda %d with 4 bins", lambda)
		}
	}
}

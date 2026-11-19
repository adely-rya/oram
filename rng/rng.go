// Package rng provides a fast cryptographically secure random number
// generator for use inside oblivious algorithms.
//
// Reading crypto/rand for every value is a system call or a locked
// global generator per draw, which dominated the old implementation's
// profile. Rand instead draws a seed from crypto/rand once and expands
// it with ChaCha8 (math/rand/v2), which is cryptographically strong.
//
// A Rand is not safe for concurrent use: give each goroutine its own.
//
// rng パッケージは、オブリビアスなアルゴリズムの中で使う、高速で暗号論的に
// 安全な乱数生成器を提供する。
//
// 値を1つ引くたびに crypto/rand を読むと、1回ごとにシステムコールか、ロック付きの
// 大域的な生成器を通ることになり、旧実装のプロファイルではこれが支配的だった。
// Rand は代わりに crypto/rand から seed を1回だけ取り、それを ChaCha8
// (math/rand/v2。暗号論的に強い)で引き延ばす。
//
// Rand は並行に使ってはならない。ゴルーチンごとに1つずつ持たせること。
package rng

import (
	crand "crypto/rand"
	"math/bits"
	"math/rand/v2"

	"github.com/adely-rya/oram/ct"
)

// Rand is a ChaCha8 stream generator.
//
// Rand は ChaCha8 のストリーム生成器。
type Rand struct {
	stream *rand.ChaCha8
}

// New returns a generator seeded from the operating system.
// crypto/rand.Read never fails (since Go 1.24 it aborts the program
// instead), so there is no error to return.
//
// New は OS から seed を取った生成器を返す。
// crypto/rand.Read は失敗しない(Go 1.24 以降は失敗する代わりにプログラムを
// 止める)ので、返すエラーは無い。
func New() *Rand {
	var seed [32]byte
	crand.Read(seed[:])
	return NewSeeded(seed)
}

// NewSeeded returns a generator with a fixed seed, for reproducible tests
// and benchmarks. Never use a fixed seed in production.
//
// NewSeeded は固定の seed を持つ生成器を返す。再現可能なテストとベンチマーク
// 用。本番では決して固定の seed を使わないこと。
func NewSeeded(seed [32]byte) *Rand {
	return &Rand{stream: rand.NewChaCha8(seed)}
}

// Uint64 returns a uniformly random 64-bit value.
//
// Uint64 は一様ランダムな 64 ビットの値を返す。
func (r *Rand) Uint64() uint64 {
	return r.stream.Uint64()
}

// Uint64N returns a random value in [0, n). n must be public and nonzero.
//
// It takes the high 64 bits of a 128-bit product instead of rejecting
// out-of-range draws, so it always does the same work. The price is a bias
// of at most n/2^64 per value, which is negligible for ORAM-sized n. For
// n a power of two it is exactly uniform.
//
// Uint64N は [0, n) の乱数を返す。n は公開値で、0 であってはならない。
//
// 範囲外の値を引き直す(棄却する)代わりに、128 ビットの積の上位 64 ビットを
// 取るので、常に同じ仕事をする。代償は値1つあたり最大 n/2^64 の偏りで、ORAM で
// 使う大きさの n なら無視できる。n が2の冪なら完全に一様である。
func (r *Rand) Uint64N(n uint64) uint64 {
	if n == 0 {
		panic("rng: Uint64N(0)")
	}
	hi, _ := bits.Mul64(r.stream.Uint64(), n)
	return hi
}

// Bit returns a uniformly random ct.Bit.
//
// Bit は一様ランダムな ct.Bit を返す。
func (r *Rand) Bit() ct.Bit {
	return ct.Bit(r.stream.Uint64() >> 63)
}

// Fork returns a new generator seeded from this one, to hand to another
// goroutine (a Rand itself must not be shared). Forking from a seeded
// generator in a fixed order gives reproducible children.
//
// Fork は、この生成器から seed を取った新しい生成器を返す。別のゴルーチンに
// 渡すためのもの(Rand そのものは共有してはならない)。seed を固定した生成器から
// 決まった順序で Fork すれば、子も再現可能になる。
func (r *Rand) Fork() *Rand {
	var seed [32]byte
	r.stream.Read(seed[:])
	return NewSeeded(seed)
}

// Read fills p with random bytes.
//
// Read は p をランダムなバイトで埋める。
func (r *Rand) Read(p []byte) {
	r.stream.Read(p)
}

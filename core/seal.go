package core

import (
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"

	"golang.org/x/crypto/chacha20poly1305"
)

// Key is a 256-bit sealing key.
//
// Key は 256 ビットの暗号鍵。
type Key [chacha20poly1305.KeySize]byte

// NonceSize selects the AEAD by the length of its random nonce.
//
// NonceSize は、ランダムな nonce の長さによって AEAD を選ぶ。
type NonceSize int

const (
	// Nonce192 selects XChaCha20-Poly1305. Random 192-bit nonces do not
	// collide in practice, so a key can seal any number of records.
	//
	// Nonce192 は XChaCha20-Poly1305 を選ぶ。192 ビットの乱数 nonce は実用上
	// 衝突しないので、1つの鍵で何個のレコードでも暗号化できる。
	Nonce192 NonceSize = chacha20poly1305.NonceSizeX

	// Nonce96 selects ChaCha20-Poly1305, 12 bytes smaller per record.
	// Random 96-bit nonces may be used at most 2^32 times under one key
	// (NIST SP 800-38D §8.3); beyond that a collision, which breaks both
	// confidentiality and integrity, is no longer negligible. A Sealer
	// enforces the limit.
	//
	// Nonce96 は ChaCha20-Poly1305 を選ぶ。1レコードあたり 12 バイト小さい。
	// 96 ビットの乱数 nonce は、1つの鍵で高々 2^32 回までしか使えない
	// (NIST SP 800-38D §8.3)。それを超えると、機密性と完全性の両方を壊す衝突が
	// 無視できなくなる。この上限は Sealer が強制する。
	Nonce96 NonceSize = chacha20poly1305.NonceSize
)

// nonce96Budget is the number of seals allowed under one key with Nonce96.
//
// nonce96Budget は、Nonce96 で1つの鍵が暗号化してよい回数。
const nonce96Budget = 1 << 32

// Overhead returns how many bytes sealing adds to a record: the nonce and
// a 16-byte authentication tag.
//
// Overhead は、暗号化でレコードに加わるバイト数(nonce と 16 バイトの認証タグ)
// を返す。
func (n NonceSize) Overhead() int { return int(n) + chacha20poly1305.Overhead }

var (
	// ErrAuth reports a record whose ciphertext failed authentication: it
	// was tampered with, moved from another record or store, sealed under
	// another key, or never written.
	//
	// ErrAuth は、暗号文の認証に失敗したレコードを表す。改ざんされた、別の
	// レコードや別の Store から移された、別の鍵で暗号化された、または一度も
	// 書かれていない、のいずれか。
	ErrAuth = errors.New("core: record failed authentication")

	// ErrNonceBudget reports that a Nonce96 key has sealed as many records
	// as it safely can; seal under a fresh key instead.
	//
	// ErrNonceBudget は、Nonce96 の鍵が安全に暗号化できる回数を使い切ったことを
	// 表す。新しい鍵で暗号化すること。
	ErrNonceBudget = errors.New("core: the key's nonce budget is exhausted")
)

// Sealer is one key and its AEAD. Every store sealed under the same key
// must share one Sealer: nonce collisions are a property of the key, so
// the Nonce96 budget has to count the seals of all those stores together.
//
// Sealer は1つの鍵とその AEAD。同じ鍵で暗号化するすべての Store は、1つの
// Sealer を共有しなければならない。nonce の衝突は鍵ごとの性質なので、Nonce96 の
// 上限はそれらの Store の暗号化の回数を合算して数える必要がある。
type Sealer struct {
	aead   cipher.AEAD
	nonce  NonceSize
	budget uint64 // seals allowed under this key; 0 means unlimited / この鍵で許す回数。0 は無制限
	used   atomic.Uint64
}

// NewSealer returns a Sealer for key using the AEAD selected by nonce.
//
// NewSealer は、nonce で選んだ AEAD を使う、key の Sealer を返す。
func NewSealer(key Key, nonce NonceSize) (*Sealer, error) {
	var (
		aead   cipher.AEAD
		budget uint64
		err    error
	)
	switch nonce {
	case Nonce192:
		aead, err = chacha20poly1305.NewX(key[:])
	case Nonce96:
		aead, err = chacha20poly1305.New(key[:])
		budget = nonce96Budget
	default:
		return nil, fmt.Errorf("core: unsupported nonce size %d bytes", nonce)
	}
	if err != nil {
		return nil, err
	}
	return &Sealer{aead: aead, nonce: nonce, budget: budget}, nil
}

// NonceSize returns the nonce size the Sealer was made with.
//
// NonceSize は、Sealer を作ったときの nonce の長さを返す。
func (s *Sealer) NonceSize() NonceSize { return s.nonce }

// SealedRecordSize returns the inner record size needed to seal plain bytes.
//
// SealedRecordSize は、plain バイトを暗号化するのに必要な内側のレコードの大きさを
// 返す。
func (s *Sealer) SealedRecordSize(plain int) int { return plain + s.NonceSize().Overhead() }

// spendNonce counts one seal against the key's budget.
//
// spendNonce は、鍵の上限に対して暗号化1回分を数える。
func (s *Sealer) spendNonce() error {
	if s.budget == 0 {
		return nil
	}
	if s.used.Add(1) > s.budget {
		return ErrNonceBudget
	}
	return nil
}

// Sealed encrypts and authenticates every record of an inner store. It and
// Sealer are the only place in the library that does cryptography.
//
//   - Every write draws a fresh random nonce, so writing the same value
//     twice gives different ciphertexts (a confidential VM's memory
//     encryption is deterministic per address and would otherwise show
//     that a record did not change).
//   - The additional data is (domain, record index), so a ciphertext only
//     opens in the record and store it was written to.
//   - Not detected: replacing a record with an older ciphertext of the same
//     record (rollback). The threat model is semi-honest.
//
// Sealed は、内側の Store のすべてのレコードを暗号化し認証する。Sealed と
// Sealer が、このライブラリで暗号を扱う唯一の場所である。
//
//   - 書き込みのたびに新しい乱数の nonce を引くので、同じ値を2回書いても暗号文は
//     変わる(CVM のメモリ暗号化はアドレスごとに決定的なので、そうしないと
//     レコードが変わっていないことが見えてしまう)。
//   - 追加データ(AAD)は (domain, レコード番号) なので、暗号文は書かれた
//     レコードと Store でしか開けない。
//   - 検知しないもの:同じレコードの古い暗号文への差し戻し(ロールバック)。
//     脅威モデルは semi-honest である。
type Sealed struct {
	inner  Store
	sealer *Sealer
	domain uint64
	// bufs holds scratch buffers of inner.RecordSize()+aadSize bytes: an
	// inner record, then the additional data. Pooling them keeps reads and
	// writes allocation-free and safe to run concurrently.
	// bufs は inner.RecordSize()+aadSize バイトの作業用バッファ(内側のレコード、
	// 続いて追加データ)を持つ。使い回すことで、読み書きがアロケーションせず、
	// 並行に実行しても安全になる。
	bufs sync.Pool
}

// aadSize is the length of the additional data: domain and record index,
// 8 bytes each.
//
// aadSize は追加データの長さ。domain とレコード番号、それぞれ 8 バイト。
const aadSize = 16

// Seal wraps inner so that its records hold sealed plaintexts, each
// sealer.NonceSize().Overhead() bytes shorter than an inner record. An inner
// record is laid out as nonce || ciphertext || tag. domain separates
// stores that share a key (for example a tree's data and its metadata).
//
// Seal は inner を包み、そのレコードに暗号化した平文を入れる。平文は内側の
// レコードより sealer.NonceSize().Overhead() バイト短い。内側のレコードの並びは
// nonce || 暗号文 || タグ。domain は、鍵を共有する Store どうし(たとえば木の
// データとそのメタデータ)を区別する。
func Seal(inner Store, sealer *Sealer, domain uint64) (*Sealed, error) {
	if inner.RecordSize() <= sealer.NonceSize().Overhead() {
		return nil, fmt.Errorf("core: inner records of %d bytes leave no room for plaintext (overhead %d)",
			inner.RecordSize(), sealer.NonceSize().Overhead())
	}
	s := &Sealed{inner: inner, sealer: sealer, domain: domain}
	bufSize := inner.RecordSize() + aadSize
	s.bufs.New = func() any {
		b := make([]byte, bufSize)
		return &b
	}
	return s, nil
}

func (s *Sealed) Len() uint64     { return s.inner.Len() }
func (s *Sealed) RecordSize() int { return s.inner.RecordSize() - s.sealer.NonceSize().Overhead() }

// Raw returns the store holding the ciphertext.
//
// Raw は暗号文を保持している Store を返す。
func (s *Sealed) Raw() Store { return s.inner }

// scratch borrows a pooled buffer and splits it into room for one inner
// record and the additional data for record i. The additional data lives
// in the pooled buffer too: a local array passed through the cipher.AEAD
// interface would escape to the heap on every call.
//
// scratch はプールからバッファを借り、内側のレコード1つ分の領域と、レコード i の
// 追加データに分ける。追加データもプールのバッファに置くのは、ローカルの配列を
// cipher.AEAD インターフェース越しに渡すと、呼ぶたびにヒープに逃げるからである。
func (s *Sealed) scratch(i uint64) (buf *[]byte, record, aad []byte) {
	buf = s.bufs.Get().(*[]byte)
	n := s.inner.RecordSize()
	record, aad = (*buf)[:n], (*buf)[n:n+aadSize]
	binary.LittleEndian.PutUint64(aad[0:8], s.domain)
	binary.LittleEndian.PutUint64(aad[8:16], i)
	return buf, record, aad
}

// WriteAt seals src under a fresh nonce and stores it in record i.
//
// WriteAt は src を新しい nonce で暗号化し、レコード i に書く。
func (s *Sealed) WriteAt(i uint64, src []byte) error {
	if err := checkAccess(s, i, src); err != nil {
		return err
	}
	if err := s.sealer.spendNonce(); err != nil {
		return err
	}
	buf, record, aad := s.scratch(i)
	defer s.bufs.Put(buf)
	nonceSize := int(s.sealer.nonce)
	nonce := record[:nonceSize]
	rand.Read(nonce) // never fails (since Go 1.24 it aborts the program instead) / 失敗しない(Go 1.24 以降は失敗する代わりにプログラムを止める)
	// Seal appends ciphertext||tag right after the nonce; record has exactly
	// the capacity for it, so nothing is allocated.
	// Seal は nonce の直後に 暗号文||タグ を追記する。record にはちょうどその
	// 容量があるので、何も確保されない。
	s.sealer.aead.Seal(record[nonceSize:nonceSize], nonce, src, aad)
	return s.inner.WriteAt(i, record)
}

// ReadAt opens record i into dst. On error the contents of dst are
// unspecified.
//
// ReadAt はレコード i を復号して dst に入れる。エラーのときの dst の中身は不定。
func (s *Sealed) ReadAt(i uint64, dst []byte) error {
	if err := checkAccess(s, i, dst); err != nil {
		return err
	}
	buf, record, aad := s.scratch(i)
	defer s.bufs.Put(buf)
	if err := s.inner.ReadAt(i, record); err != nil {
		return err
	}
	nonceSize := int(s.sealer.nonce)
	nonce, sealed := record[:nonceSize], record[nonceSize:]
	if _, err := s.sealer.aead.Open(dst[:0], nonce, sealed, aad); err != nil {
		return fmt.Errorf("%w: record %d", ErrAuth, i)
	}
	return nil
}

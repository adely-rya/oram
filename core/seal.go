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
type Key [chacha20poly1305.KeySize]byte

// NonceSize selects the AEAD by the length of its random nonce.
type NonceSize int

const (
	// Nonce192 selects XChaCha20-Poly1305. Random 192-bit nonces do not
	// collide in practice, so a key can seal any number of records.
	Nonce192 NonceSize = chacha20poly1305.NonceSizeX

	// Nonce96 selects ChaCha20-Poly1305, 12 bytes smaller per record.
	// Random 96-bit nonces may be used at most 2^32 times under one key
	// (NIST SP 800-38D §8.3); beyond that a collision, which breaks both
	// confidentiality and integrity, is no longer negligible. A Sealer
	// enforces the limit.
	Nonce96 NonceSize = chacha20poly1305.NonceSize
)

// nonce96Budget is the number of seals allowed under one key with Nonce96.
const nonce96Budget = 1 << 32

// Overhead returns how many bytes sealing adds to a record: the nonce and
// a 16-byte authentication tag.
func (n NonceSize) Overhead() int { return int(n) + chacha20poly1305.Overhead }

var (
	// ErrAuth reports a record whose ciphertext failed authentication: it
	// was tampered with, moved from another record or store, sealed under
	// another key, or never written.
	ErrAuth = errors.New("core: record failed authentication")

	// ErrNonceBudget reports that a Nonce96 key has sealed as many records
	// as it safely can; seal under a fresh key instead.
	ErrNonceBudget = errors.New("core: the key's nonce budget is exhausted")
)

// Sealer is one key and its AEAD. Every store sealed under the same key
// must share one Sealer: nonce collisions are a property of the key, so
// the Nonce96 budget has to count the seals of all those stores together.
type Sealer struct {
	aead   cipher.AEAD
	nonce  NonceSize
	budget uint64 // seals allowed under this key; 0 means unlimited
	used   atomic.Uint64
}

// NewSealer returns a Sealer for key using the AEAD selected by nonce.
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
func (s *Sealer) NonceSize() NonceSize { return s.nonce }

// SealedRecordSize returns the inner record size needed to seal plain bytes.
func (s *Sealer) SealedRecordSize(plain int) int { return plain + s.NonceSize().Overhead() }

// spendNonce counts one seal against the key's budget.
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
type Sealed struct {
	inner  Store
	sealer *Sealer
	domain uint64
	// bufs holds scratch buffers of inner.RecordSize()+aadSize bytes: an
	// inner record, then the additional data. Pooling them keeps reads and
	// writes allocation-free and safe to run concurrently.
	bufs sync.Pool
}

// aadSize is the length of the additional data: domain and record index,
// 8 bytes each.
const aadSize = 16

// Seal wraps inner so that its records hold sealed plaintexts, each
// sealer.NonceSize().Overhead() bytes shorter than an inner record. An inner
// record is laid out as nonce || ciphertext || tag. domain separates
// stores that share a key (for example a tree's data and its metadata).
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
func (s *Sealed) Raw() Store { return s.inner }

// scratch borrows a pooled buffer and splits it into room for one inner
// record and the additional data for record i. The additional data lives
// in the pooled buffer too: a local array passed through the cipher.AEAD
// interface would escape to the heap on every call.
func (s *Sealed) scratch(i uint64) (buf *[]byte, record, aad []byte) {
	buf = s.bufs.Get().(*[]byte)
	n := s.inner.RecordSize()
	record, aad = (*buf)[:n], (*buf)[n:n+aadSize]
	binary.LittleEndian.PutUint64(aad[0:8], s.domain)
	binary.LittleEndian.PutUint64(aad[8:16], i)
	return buf, record, aad
}

// WriteAt seals src under a fresh nonce and stores it in record i.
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
	rand.Read(nonce) // never fails (since Go 1.24 it aborts the program instead)
	// Seal appends ciphertext||tag right after the nonce; record has exactly
	// the capacity for it, so nothing is allocated.
	s.sealer.aead.Seal(record[nonceSize:nonceSize], nonce, src, aad)
	return s.inner.WriteAt(i, record)
}

// ReadAt opens record i into dst. On error the contents of dst are
// unspecified.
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

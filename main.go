package oram

import (
	"crypto/rand"
	"fmt"

	"github.com/adely-rya/oram/core"
	"github.com/adely-rya/oram/security/encrypt"
	encryptcore "github.com/adely-rya/oram/security/encrypt/core"
	"github.com/adely-rya/oram/storage"
)

// DefaultFileIO creates an encrypted, fixed-size file-backed IO.
// Call Init before the first read from a newly-created file.
func DefaultFileIO[V encryptcore.Encryptable](
	fileName string,
	size uint64,
) (*encrypt.EncryptIO[
	V,
	encrypt.Ciphertext[V],
	*storage.FileStorage[encrypt.Ciphertext[V]],
], error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("oram: generate encryption key: %w", err)
	}

	fileStorage, err := storage.NewFileStorage[encrypt.Ciphertext[V]](
		fileName,
		size,
	)
	if err != nil {
		return nil, fmt.Errorf("oram: initialize encrypted file: %w", err)
	}

	enc, err := encrypt.NewEncryption[V, encrypt.Ciphertext[V]](key)
	if err != nil {
		_ = fileStorage.Close()
		return nil, err
	}

	return encrypt.New(fileStorage, enc), nil
}

// DefaultMemoryIO creates an in-memory IO with size zero-valued entries.
func DefaultMemoryIO[V any](size uint64) (core.IO[V], error) {
	return storage.NewMemoryStorage[V](size), nil
}

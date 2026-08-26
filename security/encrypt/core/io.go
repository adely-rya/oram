package core

import "github.com/XXXX-1/oram/core"

type EncryptIO[T Encryptable] interface {
	core.IO[T]
}

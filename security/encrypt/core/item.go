package core

import "github.com/XXXX-1/oram/core"

type Encryptable interface {
	core.Serializable
	// ContentSize returns the fixed size of the serialized plaintext.
	ContentSize() uint64
}

package core

import "fmt"

// Window is a Store that shows records first .. first+n-1 of another store
// as records 0 .. n-1. A tree-based ORAM gives each bucket a window onto
// the records that hold it, so a bucket owns where its data is stored
// while the data itself stays in the shared store.
//
// Indices are translated before the inner store is called, so a window
// onto a Sealed store authenticates each record under its index in the
// whole store; copying the window's records as ciphertext therefore needs
// a window onto the Sealed store's Raw store at the same position.
type Window struct {
	inner Store
	first uint64
	n     uint64
}

// NewWindow returns the window onto records first .. first+n-1 of inner. The
// range must be non-empty and lie inside inner.
func NewWindow(inner Store, first, n uint64) (*Window, error) {
	if n == 0 || first >= inner.Len() || n > inner.Len()-first {
		return nil, fmt.Errorf("core: window [%d, %d+%d) outside a store of %d records", first, first, n, inner.Len())
	}
	return &Window{inner: inner, first: first, n: n}, nil
}

func (w *Window) Len() uint64     { return w.n }
func (w *Window) RecordSize() int { return w.inner.RecordSize() }

// ReadAt reads record i of the window, record first+i of the inner store.
func (w *Window) ReadAt(i uint64, dst []byte) error {
	if err := checkAccess(w, i, dst); err != nil {
		return err
	}
	return w.inner.ReadAt(w.first+i, dst)
}

// WriteAt writes record i of the window, record first+i of the inner store.
func (w *Window) WriteAt(i uint64, src []byte) error {
	if err := checkAccess(w, i, src); err != nil {
		return err
	}
	return w.inner.WriteAt(w.first+i, src)
}

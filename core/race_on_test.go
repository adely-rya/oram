//go:build race

package core_test

// raceEnabled reports a -race build. The race detector makes sync.Pool drop
// items on purpose, so allocation counts are meaningless under it.
const raceEnabled = true

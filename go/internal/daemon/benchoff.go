//go:build !bench

package daemon

import "github.com/handline/handline/go/internal/holepunch"

// BenchPunch is a real machine's hole-punch settings: only a bench build limits them.
func BenchPunch(string) holepunch.Settings { return holepunch.Settings{} }

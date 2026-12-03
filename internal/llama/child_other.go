//go:build !windows

package llama

import (
	"os"
	"os/exec"
)

// ownChild has nothing to do here: macOS has no way to tie a child's life to
// its parent without cgo. proofbridge stops llama-server on every exit path
// it controls, and a terminal's SIGHUP reaches llama-server too.
func ownChild(*exec.Cmd) (func(), error) { return func() {}, nil }

// interrupt asks p to stop, like Ctrl+C.
func interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }

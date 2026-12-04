package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/tuanvumaihuynh/inbie/internal/socket"
)

// exitCoreRunning is what `server run` exits with when another core serves the socket, so
// that whoever started it can use that one.
const exitCoreRunning = 3

func main() {
	err := newRootCommand().Execute()
	if err == nil {
		return
	}

	fmt.Fprintf(os.Stderr, "inbie: %v\n", err)

	if errors.Is(err, socket.ErrCoreRunning) {
		os.Exit(exitCoreRunning)
	}

	os.Exit(1)
}

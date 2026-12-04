package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

func main() {
	if err := newRootCommand().Execute(); err != nil {
		printCommandError(os.Stderr, err)
		os.Exit(1)
	}
}

func printCommandError(out io.Writer, err error) {
	var message commandError
	if errors.As(err, &message) {
		fmt.Fprintln(out, message)
		return
	}

	fmt.Fprintf(out, "inbie: %v\n", err)
}

//go:build !windows

package main

import (
	"context"
	"fmt"
	"log"
	"os"
)

func contextBackground() context.Context { return context.Background() }

func fatal(message string) {
	log.Print(message)
	fmt.Fprintln(os.Stderr, message)
	os.Exit(1)
}

//go:build windows

package main

import (
	"context"
	"log"
	"os"
	"syscall"
	"unsafe"
)

func contextBackground() context.Context { return context.Background() }

// fatal shows the problem in a dialog: the program has no console on Windows.
func fatal(message string) {
	log.Print(message)
	title, _ := syscall.UTF16PtrFromString("RunExecAi")
	text, _ := syscall.UTF16PtrFromString(message)
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10)
	os.Exit(1)
}

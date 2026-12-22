package main

import (
	"os"

	"golang.org/x/sys/windows"
)

const attachParentProcess = ^uintptr(0)

func attachConsole() {
	attach := windows.NewLazySystemDLL("kernel32.dll").NewProc("AttachConsole")
	if r, _, _ := attach.Call(attachParentProcess); r == 0 {
		return
	}
	reopen(&os.Stdout, windows.STD_OUTPUT_HANDLE, "/dev/stdout")
	reopen(&os.Stderr, windows.STD_ERROR_HANDLE, "/dev/stderr")
}

func reopen(f **os.File, std uint32, name string) {
	if h, err := windows.GetStdHandle(std); err == nil && h != 0 && h != windows.InvalidHandle {
		if *f == nil || (*f).Fd() != uintptr(h) {
			*f = os.NewFile(uintptr(h), name)
		}
		return
	}
	if con, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		*f = con
	}
}

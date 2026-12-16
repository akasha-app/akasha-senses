package main

import "syscall"

func syscallUmask() int     { return syscall.Umask(0077) }
func restoreUmask(mask int) { syscall.Umask(mask) }

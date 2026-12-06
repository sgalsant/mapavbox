//go:build !windows

package main

import "os"

func isElevated() (bool, bool) { return os.Geteuid() == 0, true }

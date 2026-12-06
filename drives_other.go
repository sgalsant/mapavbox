//go:build !windows

package main

func fixedDrives() []string { return []string{"/"} }

//go:build !windows

package main

func fixedDrives() []string { return []string{"/"} }

func userDrives() []string { return []string{"/"} }

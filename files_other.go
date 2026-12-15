//go:build !windows

package main

func isHiddenFile(string) bool { return false }

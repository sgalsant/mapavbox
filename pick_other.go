//go:build !windows

package main

const nativePicker = false

func pickNative(folder bool, title, start string, exts []string, what string) (string, bool, error) {
	return "", false, nil
}

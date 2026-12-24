//go:build !darwin && !linux

package editor

import "os"

func copyAttributes(string, *os.File) error { return nil }

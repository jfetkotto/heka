//go:build !darwin && !linux

package disk

import "os"

func copyAttributes(string, *os.File) error { return nil }

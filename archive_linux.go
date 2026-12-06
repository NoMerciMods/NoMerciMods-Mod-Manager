package main

import "fmt"

func decodeArchive(src, dst string) error {
	return fmt.Errorf("RAR and 7z decoding uses the Windows system archive reader")
}

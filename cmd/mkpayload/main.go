// Command mkpayload compresses Forge.exe into the installer's embedded payload.
//
//	go run ./cmd/mkpayload Forge.exe cmd/setup/payload/Forge.exe.gz
package main

import (
	"compress/gzip"
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: mkpayload <Forge.exe> <out.gz>")
		os.Exit(2)
	}
	in, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	out, err := os.Create(os.Args[2])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	zw, _ := gzip.NewWriterLevel(out, gzip.BestCompression)
	zw.Write(in)
	if zw.Close() != nil || out.Close() != nil {
		fmt.Fprintln(os.Stderr, "could not write", os.Args[2])
		os.Exit(1)
	}
}

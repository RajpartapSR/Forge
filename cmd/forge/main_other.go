//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("Forge for Windows: build with GOOS=windows. For a screenshot preview run cmd/preview.")
}

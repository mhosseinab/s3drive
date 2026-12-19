//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("S3Drive is a Windows application. Use GOOS=windows GOARCH=amd64 to build it.")
}

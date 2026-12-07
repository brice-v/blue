package main

import (
	"os"

	"blue/cmd"
)

func main() {
	if err := cmd.Run(os.Args...); err != nil {
		os.Exit(1)
	}
}

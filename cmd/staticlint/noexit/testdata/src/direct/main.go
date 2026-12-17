package main

import "os"

func main() {
	os.Exit(1) // want "direct call to os.Exit in main.main is forbidden"
	if true {
		(os.Exit)(2) // want "direct call to os.Exit in main.main is forbidden"
	}
	defer os.Exit(3) // want "direct call to os.Exit in main.main is forbidden"
	go os.Exit(4)    // want "direct call to os.Exit in main.main is forbidden"
}
func helper() { os.Exit(5) }

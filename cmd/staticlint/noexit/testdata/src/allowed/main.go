package main

import "os"

type closer struct{}

func (closer) Exit(int) {}
func (closer) main()    { os.Exit(1) }
func helper()           { os.Exit(1) }
func main() {
	func() { os.Exit(0) }()
	exit := os.Exit
	exit(0)
	os := closer{}
	os.Exit(1)
	func() { helper() }()
}
func deferred() { defer os.Exit(0) }

package main

import "fmt"

// verbose: -v 옵션이 있을 때만 true
var verbose bool

func vPrintf(format string, args ...interface{}) {
	if !verbose {
		return
	}
	fmt.Printf(format, args...)
}

func vPrintln(args ...interface{}) {
	if !verbose {
		return
	}
	fmt.Println(args...)
}


// Package io is the I/O row of the stress grid (TRG0303).
// Markers as in ../clock; a false-alarm: line marks a report that is wrong.
package io

import (
	"bytes"
	"fmt"
	stdio "io"
	"net/url"
	"os"
	"runtime"
	"strings"
)

// grid: environment
//
//tribrach:pure
func Region() string {
	return os.Getenv("REGION") // want "TRG0303 Region uses os.Getenv"
}

// grid: environment (clean twin)
//
//tribrach:pure
func RegionGiven(env map[string]string) string { return env["REGION"] }

// grid: printing
//
//tribrach:pure
func Shout(s string) string {
	fmt.Println(s) // want "TRG0303 Shout uses fmt.Println"
	return strings.ToUpper(s)
}

// grid: formatting (clean twin)
//
//tribrach:pure
func Label(n int) string { return fmt.Sprintf("#%d", n) }

// grid: formatting into a buffer
//
//tribrach:pure
func LabelBuf(n int) string {
	var b bytes.Buffer
	// false-alarm: writing to a local buffer touches nothing outside
	fmt.Fprintf(&b, "#%d", n) // want "TRG0303 LabelBuf uses fmt.Fprintf"
	return b.String()
}

// grid: string builder (clean twin)
//
//tribrach:pure
func LabelBuilder(n int) string {
	var b strings.Builder
	b.WriteString("#")
	b.WriteString(fmt.Sprint(n))
	return b.String()
}

// grid: parsing a URL
//
//tribrach:pure
func Host(raw string) string {
	// false-alarm: url.Parse is pure, but everything under net/ is listed
	u, err := url.Parse(raw) // want "TRG0303 Host uses net/url.Parse"
	if err != nil {
		return ""
	}
	return u.Host
}

// grid: process facts
//
//tribrach:pure
func Workers() int {
	return runtime.NumCPU() * 2 // gap: runtime facts differ by machine
}

// grid: command-line arguments
//
//tribrach:pure
func First() string {
	return os.Args[0] // want "TRG0304 First uses the package variable os.Args"
}

// grid: reader parameter
//
// Reading from an io.Reader is a call through an interface: trusted here,
// checked where Head is called.
//
//tribrach:pure
func Head(r stdio.Reader) byte { // want Head:"pure"
	b := make([]byte, 1)
	r.Read(b) // trusted: the reader is checked where Head is called
	return b[0]
}

// grid: reader parameter, at the call site
func HeadOfStdin() byte {
	return Head(os.Stdin) // want "TRG0303 Head is pure, but is passed \\*os.File \\(its Read method\\), which uses \\(\\*os.File\\).Read"
}

// grid: reader parameter, at the call site (clean twin)
func HeadOf(s string) byte { return Head(strings.NewReader(s)) }

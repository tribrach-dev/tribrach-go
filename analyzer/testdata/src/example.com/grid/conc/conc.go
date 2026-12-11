// Package conc is the concurrency row of the stress grid (TRG0305).
// Markers as in ../clock.
package conc

import (
	"context"
	"sync"
)

// grid: goroutine
//
//tribrach:pure
func Spawn(n int) int {
	go func() {}() // want "TRG0305 Spawn uses a goroutine"
	return n
}

// grid: channel receive
//
//tribrach:pure
func Next(ch chan int) int {
	return <-ch // want "TRG0305 Next uses a channel receive"
}

// grid: channel value (clean twin)
//
//tribrach:pure
func Cap(ch chan int) int { return cap(ch) }

// grid: wait group
//
//tribrach:pure
func Wait(wg *sync.WaitGroup) int {
	wg.Wait() // want "TRG0305 Wait uses \\(\\*sync.WaitGroup\\).Wait"
	return 0
}

// grid: context
//
// ctx.Done() is a call through an interface: trusted inside, and a
// context's concrete type is rarely known at a call site.
//
//tribrach:pure
func Cancelled(ctx context.Context) bool { // want Cancelled:"pure"
	select { // want "TRG0305 Cancelled uses select"
	case <-ctx.Done(): // want "TRG0305 Cancelled uses a channel receive"
		return true
	default:
		return false
	}
}

// grid: context deadline
//
//tribrach:pure
func HasDeadline(ctx context.Context) bool { // want HasDeadline:"pure"
	_, ok := ctx.Deadline() // trusted: an interface method; the context's type isn't known
	return ok
}

// grid: context, at the call site
func HasDeadlineNow() bool {
	return HasDeadline(context.Background()) // trusted: context.Background returns an interface
}

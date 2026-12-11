// Package maporder is the map-order row of the stress grid (TRG0306).
// Markers as in ../clock; a false-alarm: line marks a report that is wrong.
package maporder

import (
	"fmt"
	"maps"
	"slices"
	"sort"
)

// grid: range over a map
//
//tribrach:pure
func First(m map[string]int) string {
	for k := range m { // want "TRG0306 First uses iteration over a map"
		return k
	}
	return ""
}

// grid: range over a map, order-free result
//
// Summing doesn't depend on order, but the analyzer can't tell.
//
//tribrach:pure
func Sum(m map[string]int) int {
	n := 0
	// false-alarm: the result doesn't depend on the order
	for _, v := range m { // want "TRG0306 Sum uses iteration over a map"
		n += v
	}
	return n
}

// grid: range over maps.Keys
//
//tribrach:pure
func FirstKey(m map[string]int) string {
	for k := range maps.Keys(m) { // gap: an iterator over a map has no order either
		return k
	}
	return ""
}

// grid: sorted keys (clean twin)
//
//tribrach:pure
func FirstSorted(m map[string]int) string {
	keys := slices.Sorted(maps.Keys(m))
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

// grid: map order inside a helper
//
//tribrach:pure
func FirstVia(m map[string]int) string {
	return anyKey(m) // want "TRG0307 FirstVia uses example.com/grid/maporder.anyKey"
}

func anyKey(m map[string]int) string {
	for k := range m {
		return k
	}
	return ""
}

// grid: sort.Strings after collecting keys (clean twin)
//
//tribrach:pure
func Keys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	// false-alarm: the keys are sorted before they're used
	for k := range m { // want "TRG0306 Keys uses iteration over a map"
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// grid: printing a map
//
// fmt prints maps in sorted key order, so this is deterministic.
//
//tribrach:pure
func Show(m map[string]int) string { return fmt.Sprint(m) }

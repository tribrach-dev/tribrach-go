// Package quietdoor has an exemption that excuses nothing; by default
// tribrach-vet doesn't fail on it.
package quietdoor

// Health is exempt from a rule it never touches.
//
//tribrach:exempt Access.visible
func Health() bool {
	return true
}

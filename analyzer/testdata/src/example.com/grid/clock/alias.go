package clock

import t "time"

// grid: aliased import
//
//tribrach:pure
func OpenAliased(b Booking) bool {
	return t.Now().Before(b.Ends) // want "TRG0301 OpenAliased uses time.Now"
}

// grid: dot import is not used: Go discourages it and gofmt keeps it rare.

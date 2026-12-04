package shells

import (
	"example.com/ledgerk"
	"example.com/ledgerstore"
)

// Deferred unlock: lock, read, decide, write, then unlock on return.
func Post(s *ledgerstore.Store, key string, amount int64) int64 {
	unlock := s.Lock(key)
	defer unlock()
	seen := s.Seen(key)
	got := ledgerk.Decide(seen, amount)
	if !seen {
		s.Record(key, got)
	}
	return got
}

// An unlock step called explicitly, after the write.
func PostExplicit(s *ledgerstore.Store, key string, amount int64) int64 {
	s.Lock(key)
	seen := s.Seen(key)
	got := ledgerk.Decide(seen, amount)
	s.Record(key, got)
	s.Unlock(key)
	return got
}

// Reads before locking: two copies both see nothing.
func PostReadFirst(s *ledgerstore.Store, key string, amount int64) int64 {
	seen := s.Seen(key) // want `TRG1101 PostReadFirst's read step comes before its lock step`
	unlock := s.Lock(key)
	defer unlock()
	got := ledgerk.Decide(seen, amount)
	s.Record(key, got)
	return got
}

// No lock at all.
func PostUnlocked(s *ledgerstore.Store, key string, amount int64) int64 {
	seen := s.Seen(key)
	got := ledgerk.Decide(seen, amount) // want `TRG1102 PostUnlocked calls ledgerk.Decide with no lock step`
	s.Record(key, got)
	return got
}

// Unlocks before recording: a second copy can read before the write lands.
func PostEarlyUnlock(s *ledgerstore.Store, key string, amount int64) int64 {
	unlock := s.Lock(key)
	seen := s.Seen(key)
	unlock() // want `TRG1101 PostEarlyUnlock's unlock step comes before its write step`
	got := ledgerk.Decide(seen, amount)
	s.Record(key, got)
	return got
}

// Functions that never call a kernel aren't shells.
func Peek(s *ledgerstore.Store, key string) bool { return s.Seen(key) }

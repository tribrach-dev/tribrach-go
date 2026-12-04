package ledgerstore

type Store struct{ seen map[string]bool }

// Lock takes the key's lock and returns the function that releases it.
//
//tribrach:step lock
func (s *Store) Lock(key string) func() { return func() {} } // want Lock:"step lock"

//tribrach:step read
func (s *Store) Seen(key string) bool { return s.seen[key] } // want Seen:"step read"

//tribrach:step write
func (s *Store) Record(key string, amount int64) { s.seen[key] = true } // want Record:"step write"

//tribrach:step unlock
func (s *Store) Unlock(key string) {} // want Unlock:"step unlock"

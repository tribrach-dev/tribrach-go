module github.com/tribrach-dev/tribrach-go/store/postgres

go 1.24.0

toolchain go1.24.7

require (
	github.com/jackc/pgx/v5 v5.7.2
	github.com/tribrach-dev/tribrach-go v0.0.0
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	golang.org/x/crypto v0.31.0 // indirect
	golang.org/x/text v0.21.0 // indirect
)

// The runner is built from this repository, alongside the storeplan
// package it drives.
replace github.com/tribrach-dev/tribrach-go => ../..

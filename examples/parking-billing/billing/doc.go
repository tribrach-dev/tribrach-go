// Package billing is core's billing.charge.decide kernel printed as Go.
// decide.gen.go is generated; don't edit it.
package billing

//go:generate go tool tribrach-go kernel -pkg billing -o decide.gen.go ../core/kernels/billing.charge.decide.json

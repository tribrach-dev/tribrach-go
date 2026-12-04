// Package bank is the bank's side of billing.charge: a shell around the
// printed kernel (package billing). The shell owns the state (accounts,
// earlier requests, locks); the decision is core's, proved in Lean.
package bank

import (
	"fmt"
	"sync"

	"example.com/parking-billing/billing"
)

// Account is what the bank knows about one agreement's card.
type Account struct {
	Mandate  billing.Mandate
	Approves bool
}

// Bank answers charge requests. Safe for concurrent use.
type Bank struct {
	mu       sync.Mutex
	accounts map[string]Account
	done     map[string]billing.Earlier // by renewal id
	locks    map[string]*sync.Mutex
	next     int
	charges  int
}

func New(accounts map[string]Account) *Bank {
	return &Bank{accounts: accounts, done: map[string]billing.Earlier{}, locks: map[string]*sync.Mutex{}, next: 501}
}

// Charge answers one request: lock the renewal id, read the earlier request,
// decide, record the answer when it is new, unlock. tribrach-vet checks this
// order against the kernel's (Billing.Kernel.lockedRenewal).
func (b *Bank) Charge(q billing.ChargeRequest) billing.ChargeResponse {
	unlock := b.lock(q.RenewalId)
	defer unlock()
	earlier := b.earlier(q.RenewalId)
	r := billing.Decide(b.state(q.AgreementId), earlier, q)
	if earlier == nil {
		b.record(q, r)
	}
	return r
}

// Charges is how many cards have been charged.
func (b *Bank) Charges() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.charges
}

//tribrach:step lock
func (b *Bank) lock(renewalID string) func() {
	b.mu.Lock()
	l, ok := b.locks[renewalID]
	if !ok {
		l = &sync.Mutex{}
		b.locks[renewalID] = l
	}
	b.mu.Unlock()
	l.Lock()
	return l.Unlock
}

//tribrach:step read
func (b *Bank) earlier(renewalID string) *billing.Earlier {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e, ok := b.done[renewalID]; ok {
		return &e
	}
	return nil
}

// state is the bank as the kernel sees it: the account and the id the next
// charge gets.
func (b *Bank) state(agreementID string) billing.Bank {
	b.mu.Lock()
	defer b.mu.Unlock()
	a, ok := b.accounts[agreementID]
	if !ok {
		a = Account{Mandate: billing.MandateCancelled}
	}
	return billing.Bank{Mandate: a.Mandate, Approves: a.Approves, NextId: fmt.Sprintf("ch-%d", b.next)}
}

//tribrach:step write
func (b *Bank) record(q billing.ChargeRequest, r billing.ChargeResponse) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.done[q.RenewalId] = billing.Earlier{Request: q, Response: r}
	if r.Tag() == "charged" {
		b.charges++
		b.next++
	}
}

package bank

import (
	"sync"
	"testing"

	"example.com/parking-billing/billing"
)

func request(amount int64) billing.ChargeRequest {
	return billing.ChargeRequest{AgreementId: "agr-1001", RenewalId: "agr-1001-2026-12", Amount: amount, Currency: "CAD", MandateId: "mdt-77"}
}

func newBank() *Bank {
	return New(map[string]Account{"agr-1001": {Mandate: billing.MandateActive, Approves: true}})
}

// The race core's search found for "look up, then decide", run for real:
// many copies of one request at once charge the card once, and every copy
// gets the first charge back.
func TestConcurrentRetriesChargeOnce(t *testing.T) {
	b := newBank()
	var wg sync.WaitGroup
	answers := make([]billing.ChargeResponse, 50)
	for i := range answers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			answers[i] = b.Charge(request(4500))
		}()
	}
	wg.Wait()
	if b.Charges() != 1 {
		t.Fatalf("charged %d times, want 1", b.Charges())
	}
	for _, a := range answers {
		if a != (billing.ChargeResponseCharged{ChargeId: "ch-501", Amount: 4500}) {
			t.Fatalf("a copy got %#v, want the first charge", a)
		}
	}
}

func TestReusedRenewalIDIsRefused(t *testing.T) {
	b := newBank()
	b.Charge(request(4500))
	if got := b.Charge(request(9000)); got != (billing.ChargeResponseRefused{Reason: "renewal id already used"}) {
		t.Fatalf("got %#v", got)
	}
}

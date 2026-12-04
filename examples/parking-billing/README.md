# Parking billing

The bank's side of core's `examples/parking-subscriptions`
(`billing.charge`), with the decision printed from Lean instead of written
by hand.

| Directory | What |
| --- | --- |
| `core/` | core's `exported/kernels/billing.charge.decide.json` (`tribrach.kernel.v1`), vendored at `core/CORE_REV`. CI checks it matches. |
| `billing/` | `decide.gen.go`, printed by `go generate` (`tribrach-go kernel`). Don't edit it. |
| `bank/` | the shell: accounts, earlier requests and a lock per renewal id, around `billing.Decide` |

## What is proved, checked and tested

- **Proved in core:** `Billing.Kernel.body_is_decide`, the kernel means the
  same as the Lean decision for every input, and
  `charge_is_lookup_then_decide`, the decision plus the lookup is the
  bank's contract.
- **Tested here:** the printed `Decide` gives the model's answer in all 72
  exported cases (`billing`). A bank that skips the lookup fails 61 of them,
  as core's `#guard` says.
- **Checked at build time:** `go vet` with `tribrach-vet` checks that
  `Bank.Charge` calls its steps (functions marked `//tribrach:step`) around
  `Decide` in the order the kernel exports: lock the renewal id, read the
  earlier request, decide, write, unlock. Core's interleaving search
  (`Billing.Kernel.lockedRenewal`) shows that order has no race, and that
  looking up before locking charges a retry twice. Moving the read above
  the lock fails the build:

  ```
  bank/bank.go:37:13: TRG1101 Charge's read step comes before its lock step: the shell order for Decide is lock, read, decide, write, unlock (checked by Billing.Kernel.lockedRenewal); fix: call the steps in that order
  ```

- **Tested under load:** 50 copies of one request at once charge the card
  once, and each gets the first charge back (`bank`, run with `-race`).

The check reads the order of the first call to each step in the source,
not every path through the function, and it trusts that a function marked
`//tribrach:step lock` really takes the lock. Those functions are the
small, reviewed part of the shell.

## Updating to a new core

```sh
cp ../../../tribrach/examples/parking-subscriptions/exported/kernels/*.json core/kernels/
git -C ../../../tribrach rev-parse HEAD > core/CORE_REV
go generate ./...
```

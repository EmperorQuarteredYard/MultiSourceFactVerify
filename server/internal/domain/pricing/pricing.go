// Package pricing is the single source of the credit price per item and rigor
// (09 §2.1). Prices come from configuration so a campaign can be priced without
// a code change, but every consumer must read them from here — the billing
// transaction, the balance endpoint, and the orchestrator's pre-check cannot be
// allowed to disagree.
package pricing

import (
	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
)

// Table holds the price in credits for one item at each rigor.
type Table struct {
	Full int `json:"full"`
	Norm int `json:"norm"`
	Lite int `json:"lite"`
}

// Default reproduces the reviewed price table (09 §2.1).
func Default() Table { return Table{Full: 5, Norm: 4, Lite: 2} }

// Price returns the price for a rigor. Unknown rigor values bill as full, which
// is the most expensive tier: a malformed value must never under-bill.
func (t Table) Price(rigor string) int {
	switch rigor {
	case enum.RigorLite:
		if t.Lite > 0 {
			return t.Lite
		}
	case enum.RigorNorm:
		if t.Norm > 0 {
			return t.Norm
		}
	case enum.RigorFull:
		if t.Full > 0 {
			return t.Full
		}
	}
	if t.Full > 0 {
		return t.Full
	}
	return Default().Full
}

// Valid reports whether every tier is a positive amount.
func (t Table) Valid() bool { return t.Full > 0 && t.Norm > 0 && t.Lite > 0 }

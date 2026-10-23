package pricing

import (
	"testing"

	"github.com/EmperorQuarteredYard/MultiSourceFactVerify/server/internal/domain/enum"
)

func TestDefaultPrices(t *testing.T) {
	d := Default()
	cases := map[string]int{enum.RigorFull: 5, enum.RigorNorm: 4, enum.RigorLite: 2}
	for rigor, want := range cases {
		if got := d.Price(rigor); got != want {
			t.Errorf("Price(%q) = %d, want %d", rigor, got, want)
		}
	}
}

func TestConfiguredPricesOverride(t *testing.T) {
	table := Table{Full: 8, Norm: 6, Lite: 3}
	if got := table.Price(enum.RigorNorm); got != 6 {
		t.Errorf("Price(norm) = %d, want 6", got)
	}
}

// TestUnknownRigorBillsFull prevents a malformed rigor from under-billing.
func TestUnknownRigorBillsFull(t *testing.T) {
	table := Table{Full: 7, Norm: 4, Lite: 2}
	for _, rigor := range []string{"", "FULL", "unknown"} {
		if got := table.Price(rigor); got != 7 {
			t.Errorf("Price(%q) = %d, want 7 (full)", rigor, got)
		}
	}
}

// TestZeroTierFallsBack keeps a partially-configured table from billing zero.
func TestZeroTierFallsBack(t *testing.T) {
	table := Table{}
	if got := table.Price(enum.RigorLite); got != Default().Full {
		t.Errorf("Price(lite) = %d, want %d", got, Default().Full)
	}
}

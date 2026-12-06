package market

import "testing"

func TestUniverse(t *testing.T) {
	u, err := NewUniverse()
	if err != nil {
		t.Fatal(err)
	}
	if got := u.SP500Count(); got < 500 {
		t.Fatalf("unexpected S&P count %d", got)
	}
	if inst, ok := u.Lookup("AAPL"); !ok || inst.Name == "" || inst.Sector == "" {
		t.Fatalf("AAPL lookup failed: %+v ok=%v", inst, ok)
	}
	if !u.IsSP500("MSFT") {
		t.Fatal("MSFT should be in the S&P 500")
	}
	if u.IsSP500("MSTR") {
		t.Fatal("MSTR should not be in the S&P 500")
	}
	if inst, ok := u.Lookup("SPY"); !ok || !inst.Index {
		t.Fatalf("SPY metadata missing: %+v ok=%v", inst, ok)
	}
	if len(u.Focus()) < 30 {
		t.Fatalf("focus universe too small: %d", len(u.Focus()))
	}
	foundNVDA := false
	for _, inst := range u.Focus() {
		if inst.Symbol == "NVDA" {
			foundNVDA = true
			break
		}
	}
	if !foundNVDA {
		t.Fatal("focus universe should include NVDA")
	}
	hits := u.SearchLocal("NV", 5)
	if len(hits) == 0 {
		t.Fatal("expected local search hits")
	}
	found := false
	for _, hit := range hits {
		if hit.Symbol == "NVDA" {
			found = true
		}
	}
	if !found {
		t.Fatalf("NVDA missing from search: %+v", hits)
	}
}

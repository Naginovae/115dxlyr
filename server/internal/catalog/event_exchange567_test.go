package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestEventExchangeActualPVF567(t *testing.T) {
	path := os.Getenv("DNF_TEST_EVENT_EXCHANGE_567")
	if path == "" {
		t.Skip("source-backed current shop DB not supplied")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportEventExchange567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Offers[DestinyExchangeShop567]) != 7 || len(r.Offers[PrimevalExchangeSeria567]) != 8 || len(r.Offers[PrimevalExchangeTown567]) != 8 || len(r.Offers[PrimevalEmptyShop567]) != 0 {
		t.Fatal("unexpected rows")
	}
	o, ok := r.Offer(DestinyExchangeShop567, 400001876, 0, 490043850)
	if !ok || o.Currency != DestinyExchangeCoin567 || o.Cost != 15 || o.Limit != 5 || !o.Weekly || r.Ready(o.Template) {
		t.Fatal(o, ok)
	}
	p, ok := r.Offer(PrimevalExchangeTown567, 400001890, 0, 490044371)
	if !ok || p.Currency != PrimevalExchangeCoin567 || p.Cost != 20 || p.Limit != 2 || !p.Weekly {
		t.Fatal(p, ok)
	}
	if _, ok = r.Offer(PrimevalEmptyShop567, 400001180, 0, 490044371); ok {
		t.Fatal("empty merchant granted goods")
	}
}

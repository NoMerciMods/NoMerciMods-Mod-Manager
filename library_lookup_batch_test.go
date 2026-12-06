package main

import "testing"

func TestStartupLibraryBatchOnce(t *testing.T) {
	a := Mod{Name: "Alpha", Rel: "alpha"}
	b := Mod{Name: "Beta", Rel: "beta"}
	var batch libraryStartupBatch
	batch.begin([]Mod{a, b, a}, gbReceipts{})
	for _, want := range []string{"alpha", "beta"} {
		item, ok := batch.next()
		if !ok || item.mod.Rel != want {
			t.Fatalf("wrong startup item %+v", item)
		}
	}
	batch.begin([]Mod{a}, gbReceipts{})
	if _, ok := batch.next(); ok {
		t.Fatal("startup checks repeated")
	}
}
func TestStartupLibraryBatchStopsOnFailure(t *testing.T) {
	var batch libraryStartupBatch
	batch.begin([]Mod{{Name: "A", Rel: "a"}, {Name: "B", Rel: "b"}}, gbReceipts{})
	batch.next()
	batch.stop()
	batch.begin([]Mod{{Name: "C", Rel: "c"}}, gbReceipts{})
	if _, ok := batch.next(); ok {
		t.Fatal("failure restarted batch")
	}
}

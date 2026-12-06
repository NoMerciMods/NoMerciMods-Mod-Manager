package main

import "testing"

func TestGBCatalogCacheIsolation(t *testing.T) {
	var c gbCatalogCache
	k := gbCatalogKey{"Newest", 1, "abc"}
	original := []gbMod{{ID: 1, Name: "Example", Files: []gbFile{{URL: "https://files.gamebanana.com/a.zip"}}}}
	c.put(k, original)
	if len(original[0].Files) != 1 {
		t.Fatal("mutated live result")
	}
	rows, ok := c.get(k)
	if !ok || len(rows) != 1 || rows[0].Name != "Example" || len(rows[0].Files) != 0 {
		t.Fatalf("%+v %t", rows, ok)
	}
	rows[0].Name = "changed"
	rows, _ = c.get(k)
	if rows[0].Name != "Example" {
		t.Fatal("mutated cache")
	}
	for _, other := range []gbCatalogKey{{"Newest", 2, "abc"}, {"MostLiked", 1, "abc"}, {"Newest", 1, "def"}} {
		if _, ok = c.get(other); ok {
			t.Fatal("wrong catalog key")
		}
	}
	for i := 2; i <= 17; i++ {
		c.put(gbCatalogKey{"Newest", i, "abc"}, original)
	}
	if _, ok = c.get(k); ok {
		t.Fatal("cache did not evict")
	}
	if len(c.pages) != 16 {
		t.Fatal("cache size")
	}
}

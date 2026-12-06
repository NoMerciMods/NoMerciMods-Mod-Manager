package main

import (
	"net/http"
	"testing"
)

func TestControllerSlotSelection(t *testing.T) {
	for _, c := range []struct {
		name      string
		preferred int
		auto      bool
		mask      uint
		want      int
		connected bool
	}{
		{"single on slot 3", 0, true, 4, 2, true}, {"keep working", 3, true, 9, 3, true}, {"reconnect", 2, true, 1, 0, true}, {"manual no fallback", 1, false, 1, 1, false}, {"none", 2, true, 0, 2, false}, {"manual connected", 1, false, 2, 1, true}, {"invalid", 9, true, 1, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := chooseControllerSlot(c.preferred, c.auto, func(i int) bool { return c.mask&(1<<uint(i)) != 0 })
			if got != c.want || ok != c.connected {
				t.Fatalf("got %d %t want %d %t", got, ok, c.want, c.connected)
			}
		})
	}
}
func TestReleaseDownloadRedirect(t *testing.T) {
	for _, c := range []struct {
		url     string
		allowed bool
	}{
		{"https://gamebanana.com/dl/1", true}, {"https://files.gamebanana.com/mods/a.zip", true}, {"http://files.gamebanana.com/a.zip", false}, {"https://gamebanana.com.evil.example/a.zip", false}, {"https://user@gamebanana.com/a.zip", false}, {"https://evil.example/a.zip", false},
	} {
		t.Run(c.url, func(t *testing.T) {
			r, e := http.NewRequest("GET", c.url, nil)
			if e != nil {
				t.Fatal(e)
			}
			if (gbDownloadRedirect(r, nil) == nil) != c.allowed {
				t.Fatal("unexpected redirect result")
			}
			if gbDownloadRedirect(r, make([]*http.Request, 8)) == nil {
				t.Fatal("redirect loop permitted")
			}
		})
	}
}

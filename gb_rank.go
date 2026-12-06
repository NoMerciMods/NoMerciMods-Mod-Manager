package main

import (
	"fmt"
	"sort"
)

func rankValue(m gbMod, kind string) (int, bool) {
	switch kind {
	case "MostLiked":
		return m.Likes, true
	case "MostViewed":
		return m.Views, true
	case "MostDownloaded":
		if n := m.downloadCount(); n != nil {
			return *n, true
		}
	}
	return 0, false
}
func rankOrdered(rows []gbMod, kind string) bool {
	var last int
	has := false
	for _, m := range rows {
		n, ok := rankValue(m, kind)
		if !ok {
			continue
		}
		if has && n > last {
			return false
		}
		last = n
		has = true
	}
	return true
}
func rankCatalog(rows []gbMod, kind string) []gbMod {
	out := append([]gbMod(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		a, ok := rankValue(out[i], kind)
		b, bok := rankValue(out[j], kind)
		if ok != bok {
			return ok
		}
		if a != b {
			return a > b
		}
		return out[i].ID > out[j].ID
	})
	return out
}

// Fetch a bounded full catalog before local ranking. Never pretend a partial
// newest-page sample is the global ranking. Return a clear error if too large.
func gbFetchRanked(kind string, page int, q string) ([]gbMod, error) {
	rows, err := gbFetch(kind, page, q)
	if kind == "Newest" || gbTransportFailure(err) || (err == nil && rankOrdered(rows, kind)) {
		return rows, err
	}
	var catalog []gbMod
	seen := map[int]bool{}
	for i := 1; i <= 20; i++ {
		r, e := gbFetch("Newest", i, q)
		if e != nil {
			return nil, fmt.Errorf("Ranked catalog unavailable: %w", e)
		}
		newCount := 0
		for _, m := range r {
			if m.ID > 0 && !seen[m.ID] {
				seen[m.ID] = true
				catalog = append(catalog, m)
				newCount++
			}
		}
		if len(r) < 20 {
			catalog = rankCatalog(catalog, kind)
			start := (page - 1) * 20
			if start >= len(catalog) || start < 0 {
				return nil, nil
			}
			return catalog[start:min(start+20, len(catalog))], nil
		}
		if newCount == 0 {
			break
		}
	}
	return nil, fmt.Errorf("GameBanana ranking could not be verified. Try Newest or a narrower search.")
}

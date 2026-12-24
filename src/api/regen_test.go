package main

import "testing"

// Save imports label Bulgarian players BGR while other exports use BUL; both need a face.
func TestGetRegenFileInfoBulgarianCodes(t *testing.T) {
	original := regenImageCache
	t.Cleanup(func() { regenImageCache = original })
	regenImageCache = map[string][]string{"YugoGreek": {"a.png", "b.png", "c.png"}}

	for _, code := range []string{"BGR", "BUL"} {
		region, filename, ok := getRegenFileInfo("2002999001", code)
		if !ok || region != "YugoGreek" || filename == "" {
			t.Errorf("getRegenFileInfo(%q) = %q, %q, %v; want a YugoGreek image", code, region, filename, ok)
		}
	}
}

// A nation we can name but not map to a folder silently loses its regen faces.
func TestEveryNationHasRegenRegion(t *testing.T) {
	for code, country := range FifaCountryCodes {
		if _, ok := fifaToRegenRegion[code]; !ok {
			t.Errorf("%s (%s) has no regen region", code, country)
		}
	}
}

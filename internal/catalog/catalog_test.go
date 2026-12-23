package catalog

import (
	"slices"
	"testing"
)

func TestSeasonMarkersAreRemoved(t *testing.T) {
	for _, name := range []string{"氷の城壁", "氷の城壁(第2期)", "氷の城壁 Season2", "氷の城壁 2nd season", "氷の城壁Ⅱ", "氷の城壁 II", "氷の城壁(第2期)第2クール"} {
		if got := Base(name); got != "氷の城壁" {
			t.Errorf("Base(%q) = %q", name, got)
		}
	}
	for name, want := range map[string]string{"百妖譜 第3期京師篇": "百妖譜", "HAWAII": "HAWAII", "XIII機関": "XIII機関"} {
		if got := Base(name); got != want {
			t.Errorf("Base(%q) = %q", name, got)
		}
	}
}

func TestRelatedSharesABaseNameOrAKeyword(t *testing.T) {
	keys := SeriesKeys("試験物語,wikipedia:x")
	if !slices.Equal(keys, []string{"試験物語"}) {
		t.Fatal(keys)
	}
	names := SeriesNames("外伝", keys)
	if !Related("試験物語(第2期)", "", names, keys) || Related("試験物語ではない別作品", "", names, keys) || !Related("別", "a,試験物語", names, keys) {
		t.Fatal(names)
	}
}

func TestNationalBroadcastsAreMarked(t *testing.T) {
	affiliations := map[int32]string{1: "NHK Eテレ", 5: "TBS系 (JNN)", 50: "TBS系 (JNN)", 51: "TBS系 (JNN)"}
	var list []Airing
	for _, ch := range []int32{1, 5, 50, 51, 99} {
		list = append(list, Airing{1, ch, "a"})
	}
	list = append(list, Airing{2, 5, "a"}, Airing{2, 50, "a"})
	want := []string{"NHK Eテレ", "TBS系 (JNN)", "TBS系 (JNN)", "TBS系 (JNN)", "", "", ""}
	if got := Relays(list, affiliations); !slices.Equal(got, want) {
		t.Fatal(got)
	}
}

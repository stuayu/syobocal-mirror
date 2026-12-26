package epg

import "testing"

func TestMatch(t *testing.T) {
	x := Index{}
	x.Add(1, "葬送のフリーレン", "フリーレン")
	x.Add(2, "葬送のフリーレン(第2期)")
	x.Add(3, "夜桜さんちの大作戦")
	x.Add(4, "MIX")
	x.Add(5, "ゴースト2")
	x.Add(6, "仮面ライダー")
	for name, want := range map[string]int32{
		"アニメ 葬送のフリーレン #3「街」[字]":   1,
		"葬送のフリーレン(第2期) 第1話":       2,
		"日5「夜桜さんちの大作戦」 #51[字][デ]": 3,
		"MIX":                4,
		"MIXED MARTIAL ARTS": 0,
		"ゴースト20 第1話":         0,
		"冬のアニメまとめPR 注目の4番組":      0,
		"おじゃる丸「葬送のフリーレンを語る長い題名」": 0,
	} {
		if got, _ := x.Match(name); got != want {
			t.Errorf("%q: got %d want %d", name, got, want)
		}
	}
}

func TestMatchStopsAtBoundaries(t *testing.T) {
	x := Index{}
	x.Add(1, "葬送のフリーレン")
	x.Add(2, "仮面ライダー")
	for name, want := range map[string]int32{
		"仮面ライダーV3 #33":   0,
		"仮面ライダーマイス 第16話": 0,
		"仮面ライダー 第1話":     2,
		"葬送のフリーレン第3話":    1,
	} {
		if got, _ := x.Match(name); got != want {
			t.Errorf("%q: got %d want %d", name, got, want)
		}
	}
}

func TestMatchSkipsPromos(t *testing.T) {
	x := Index{}
	x.Add(1, "劇場版 テスト作品")
	if _, ok := x.Match("アニメ「劇場版 テスト作品」 5分PR[字]"); ok {
		t.Error("番宣を本編にしない")
	}
	if _, ok := x.Match("アニメ「劇場版 テスト作品」[字]"); !ok {
		t.Error("本編は当てる")
	}
}

func TestIndexPrefersTheSeasonOnAir(t *testing.T) {
	x := NewIndex([]Title{{Tid: 1, Name: "テスト作品", Airings: 4}, {Tid: 2, Name: "テスト作品(第2期)", Airings: 1},
		{Tid: 3, Name: "テスト作品(第2期)第2クール", Airings: 40}})
	for _, name := range []string{"テスト作品", "テスト作品 第2期"} {
		if tid, _ := x.Match(name); tid != 3 {
			t.Error(name, tid)
		}
	}
}

func TestIndexPrefersAnnict(t *testing.T) {
	x := NewIndex([]Title{{Tid: 1, Name: "テスト作品", Airings: 40}, {Tid: 2, Name: "テスト作品(第2期)", Airings: 1, Annict: 3}})
	if tid, _ := x.Match("テスト作品"); tid != 2 {
		t.Error(tid)
	}
}

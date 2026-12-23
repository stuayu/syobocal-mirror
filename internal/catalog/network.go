// Package catalog は作品と放送の見せ方の判定 (系列・シリーズ・区分) をまとめる。
package catalog

// 系列局で同時に流れる番組の判定。本家に局の無い地方局へ割り当てるのに使う (推定)。
var national = map[string]bool{"NHK総合": true, "NHK Eテレ": true}
var none = map[string]bool{"": true, "独立系": true, "未分類": true}

// 民放は、同じ系列の局が同じ時刻に何局以上あれば全国ネットとみなすか。
const networkStations = 3

// Airing は判定に使う放送の要素。
type Airing struct {
	TID, ChID int32
	Start     string
}

// Relays は各放送が全国ネットなら系列名、そうでなければ空を返す。
func Relays(list []Airing, affiliations map[int32]string) []string {
	type group struct {
		tid         int32
		start, name string
	}
	channels := map[group]map[int32]bool{}
	key := func(a Airing) group { return group{a.TID, a.Start, affiliations[a.ChID]} }
	for _, a := range list {
		k := key(a)
		if channels[k] == nil {
			channels[k] = map[int32]bool{}
		}
		channels[k][a.ChID] = true
	}
	out := make([]string, len(list))
	for i, a := range list {
		k := key(a)
		if !none[k.name] && (national[k.name] || len(channels[k]) >= networkStations) {
			out[i] = k.name
		}
	}
	return out
}

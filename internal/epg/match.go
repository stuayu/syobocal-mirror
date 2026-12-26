package epg

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// 番組表の番組名と作品名の照合。放送中の作品だけを候補にして、取り違えを減らす。

// 前方一致を認める作品名の最短の長さ。短い名前は全体が一致したときだけ。
const minPrefix = 4

var (
	marks  = regexp.MustCompile(`\[[^\]]{1,4}\]|【[^】]*】|<[^>]*>|≪[^≫]*≫`)
	lead   = regexp.MustCompile(`(?i)^(tvアニメ|テレビアニメ|新アニメ|アニメ)[\s:★☆・/]*`)
	quoted = regexp.MustCompile(`[「『]([^」』]+)[」』]`)
	// 作品名を掲げた番宣。本編の放送ではない。
	promo = regexp.MustCompile(`[0-9]+分(間)?PR|番宣|PR(番組|スポット)`)
)

func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, strings.ToLower(norm.NFKC.String(s)))
}

// Index は作品名から TID を引く。同じ名前の作品が複数あるときは、後に登録された (新しい) 方を使う。
type Index map[string]int32

// Add は作品の呼び名を足す。
func (x Index) Add(tid int32, names ...string) {
	for _, name := range names {
		if n := fold(name); utf8.RuneCountInString(n) >= 2 && tid > x[n] {
			x[n] = tid
		}
	}
}

// Title は照合の候補にする作品と、前後の期間の放送数。
type Title struct {
	Tid         int32
	Name, Short string
	Airings     int32 // 本家の放送数。
	Annict      int32 // Annict の放送予定の数。
}

// より放送中らしいか。Annict の予定を優先し、同じなら本家の放送数で決める。
func (t Title) over(o Title) bool {
	return t.Annict > o.Annict || (t.Annict == o.Annict && t.Airings > o.Airings)
}

// NewIndex は候補の作品から索引を作る。期の表記が無い番組名は、同じシリーズでAnnict に予定のある期、次に放送の多い期に当てる
// (番組表は「作品名」だけのことが多い。放送中の期が放送数も多い)。
func NewIndex(titles []Title) Index {
	x := Index{}
	for _, t := range titles {
		x.Add(t.Tid, t.Name, t.Short)
	}
	for _, t := range titles {
		best := t
		name := norm.NFKC.String(t.Name)
		for _, o := range titles {
			other := norm.NFKC.String(o.Name)
			// 「作品(第2期)」は、その「第2クール」もまとめて比べる。
			later := strings.HasPrefix(other, name+"(第") || (strings.Contains(name, "(第") && strings.HasPrefix(other, name+"第"))
			if later && o.over(best) {
				best = o
			}
		}
		if best.Tid != t.Tid {
			for _, name := range []string{t.Name, t.Short} {
				if n := fold(name); x[n] == t.Tid {
					x[n] = best.Tid
				}
			}
		}
	}
	return x
}

// longest は text の先頭に一致する、いちばん長い作品名を返す。
// 前方一致は区切りの位置だけで認める (「仮面ライダーV3」を「仮面ライダー」に当てない)。
func (x Index) longest(text string) (int32, bool) {
	n := fold(text)
	if tid, ok := x[n]; ok {
		return tid, true
	}
	original := []rune(norm.NFKC.String(text))
	var folded []rune
	var at []int // folded の各文字の、original での位置。
	for i, r := range original {
		for _, f := range fold(string(r)) {
			folded = append(folded, f)
			at = append(at, i)
		}
	}
	for i := len(folded) - 1; i >= minPrefix; i-- {
		next := original[at[i-1]+1]
		if (unicode.IsLetter(next) || unicode.IsNumber(next)) && next != '第' {
			continue
		}
		if tid, ok := x[string(folded[:i])]; ok {
			return tid, true
		}
	}
	return 0, false
}

// Match は番組名に当たる作品を返す。
func (x Index) Match(name string) (int32, bool) {
	if promo.MatchString(norm.NFKC.String(name)) {
		return 0, false
	}
	text := strings.TrimSpace(marks.ReplaceAllString(norm.NFKC.String(name), " "))
	text = lead.ReplaceAllString(text, "")
	if tid, ok := x.longest(text); ok {
		return tid, true
	}
	// 「日5『作品名』」のように、枠の名前の後ろに作品名がある形。
	if m := quoted.FindStringSubmatchIndex(text); m != nil && utf8.RuneCountInString(text[:m[0]]) <= 12 {
		// 括弧の中は各話の題名のことが多いので、作品名と全体が一致したときだけ。
		tid, ok := x[fold(text[m[2]:m[3]])]
		return tid, ok
	}
	return 0, false
}

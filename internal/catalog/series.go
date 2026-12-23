package catalog

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// 本家にはシリーズの項目が無いので、作品名から期の表記を除いた名前と、キーワードで関連作品を探す。
var (
	season = regexp.MustCompile(`(?i)[\s　]*(?:` +
		`[(（](?:第?\d+(?:期|シリーズ|クール)|\d{4}|\d|2nd[ ]?クール)[)）]|` +
		`第\d+(?:期|シリーズ|クール|章)|` +
		`(?:\d+(?:st|nd|rd|th)[ ]?season)|season[ ]?\d+|` +
		`[ⅡⅢⅣⅤⅥ]+)`)
	roman = regexp.MustCompile(`(?i)III|II|IV`)
)

func letter(r rune) bool { return r < utf8.RuneSelf && unicode.IsLetter(r) }

// romanStart は前後が英字でないローマ数字 (II, III, IV) の開始位置。無ければ -1。
func romanStart(name string) int {
	for offset := 0; offset < len(name); {
		m := roman.FindStringIndex(name[offset:])
		if m == nil {
			return -1
		}
		from, to := offset+m[0], offset+m[1]
		before, _ := utf8.DecodeLastRuneInString(name[:from])
		after, _ := utf8.DecodeRuneInString(name[to:])
		if (from == 0 || !letter(before)) && (to == len(name) || !letter(after)) {
			return len(strings.TrimRight(name[:from], " \t\r\n\f\v　"))
		}
		offset = from + 1
	}
	return -1
}

// Base は期の表記から後ろを除いた作品名。
func Base(name string) string {
	end := len(name)
	if m := season.FindStringIndex(name); m != nil {
		end = m[0]
	}
	if i := romanStart(name); i >= 0 && i < end {
		end = i
	}
	return strings.Trim(name[:end], " \t\r\n\f\v")
}

// SeriesKeys は関連作品を探すためのキーワード。
func SeriesKeys(keywords string) []string {
	var keys []string
	for _, k := range strings.Split(keywords, ",") {
		k = strings.TrimSpace(k)
		if k != "" && !strings.HasPrefix(k, "wikipedia:") && len(keys) < 5 {
			keys = append(keys, k)
		}
	}
	return keys
}

// SeriesNames は前方一致で探す名前。
func SeriesNames(title string, keys []string) []string {
	var names []string
	for _, n := range append([]string{Base(title)}, keys...) {
		if utf8.RuneCountInString(n) >= 2 && !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	return names
}

// Related は候補が同じシリーズかを返す。
func Related(title, keywords string, names, keys []string) bool {
	if slices.Contains(names, Base(title)) {
		return true
	}
	return slices.ContainsFunc(strings.Split(keywords, ","), func(k string) bool { return slices.Contains(keys, k) })
}

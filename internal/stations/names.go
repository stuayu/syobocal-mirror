// Package stations は放送局の情報 (放送波の局情報と、公開されている局名・ロゴ) を扱う。
package stations

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var spaces = regexp.MustCompile(`[\s\p{Zs}・]`)

// Normalize は全角半角・空白・中黒の違いと、主チャンネルを表す末尾の "1" を無視する形にする。
func Normalize(name string) string {
	s := spaces.ReplaceAllString(strings.ToLower(norm.NFKC.String(name)), "")
	r := []rune(s)
	if n := len(r); n >= 2 && r[n-1] == '1' && !unicode.IsDigit(r[n-2]) {
		return string(r[:n-1])
	}
	return s
}

// DisplayName は放送波の全角の局名を整える。地上波の主チャンネルの "1" は外す。
func DisplayName(kind, name string) string {
	r := []rune(norm.NFKC.String(name))
	if kind != "GR" {
		return string(r)
	}
	for i := range r {
		if r[i] != '1' || i == 0 {
			continue
		}
		atEnd := i == len(r)-1 || r[i+1] == '・'
		plain := !unicode.IsDigit(r[i-1]) && !unicode.IsSpace(r[i-1])
		afterTele := i >= 2 && r[i-2] == 'テ' && r[i-1] == 'レ' && i+1 < len(r) && !unicode.IsDigit(r[i+1])
		if (plain && atEnd) || afterTele {
			return string(r[:i]) + string(r[i+1:])
		}
	}
	return string(r)
}

// Number は表に出すチャンネル番号 (地上波はリモコン番号、衛星は service ID)。
func Number(kind string, remoteKey *int32, serviceID int32) *int32 {
	if kind == "GR" {
		return remoteKey
	}
	return &serviceID
}

// Satellite は衛星の区分と局の種類。
var Satellite = map[string][]string{"bs": {"BS", "BS4K"}, "cs": {"CS"}}

// Area は局の属する区分 (bs / cs か地域 ID)。
func Area(kind string, region *string) *string {
	for id, kinds := range Satellite {
		for _, k := range kinds {
			if k == kind {
				return &id
			}
		}
	}
	return region
}

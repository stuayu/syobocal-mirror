package syobocal

import (
	"regexp"
	"strconv"
	"strings"
)

var subTitleLine = regexp.MustCompile(`^\*(\d+)\*(.*)$`)

// Episode はサブタイトルの 1 話。
type Episode struct {
	Count    int    `json:"count"`
	Subtitle string `json:"subtitle"`
}

// Episodes は "*01*サブタイトル" の行を読む。同じ話数は後の行を採る (並びは最初に現れた順)。
func Episodes(text string) []Episode {
	var list []Episode
	at := map[int]int{}
	for _, line := range strings.Split(text, "\n") {
		m := subTitleLine.FindStringSubmatch(strings.Trim(line, " \t\n\v\f\r\x00"))
		if m == nil {
			continue
		}
		count, err := strconv.Atoi(m[1])
		if err != nil {
			continue
		}
		if i, ok := at[count]; ok {
			list[i].Subtitle = m[2]
			continue
		}
		at[count] = len(list)
		list = append(list, Episode{count, m[2]})
	}
	return list
}

// Subtitle は話数のサブタイトル。無ければ false。
func Subtitle(list []Episode, count *int32) (string, bool) {
	if count == nil {
		return "", false
	}
	for _, e := range list {
		if e.Count == int(*count) {
			return e.Subtitle, true
		}
	}
	return "", false
}

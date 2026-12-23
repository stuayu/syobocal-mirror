// Package jst は日本時間の書式と放送日の計算をまとめる。DB の時刻は UTC。
package jst

import "time"

// Zone は日本時間。夏時間は無いので固定でよい。
var Zone = time.FixedZone("JST", 9*3600)

// DayStart は放送上の 1 日の始まり (5:00 から翌 4:59)。
const DayStart = 5

// Today は放送日で数えた今日 (0:00 JST) を返す。
func Today(now time.Time) time.Time {
	t := now.In(Zone).Add(-DayStart * time.Hour)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, Zone)
}

// BroadcastRange は放送日の範囲を UTC で返す。
func BroadcastRange(date time.Time, days int) (time.Time, time.Time) {
	from := time.Date(date.Year(), date.Month(), date.Day(), DayStart, 0, 0, 0, Zone)
	return from.UTC(), from.AddDate(0, 0, days).UTC()
}

// ParseDate は YYYY-MM-DD を読む。1950〜2100 年だけを受け付ける。
func ParseDate(text string) (time.Time, bool) {
	t, err := time.ParseInLocation(time.DateOnly, text, Zone)
	if err != nil || t.Year() < 1950 || t.Year() > 2100 {
		return time.Time{}, false
	}
	return t, true
}

// ISO は JSON で返す時刻の書式。
func ISO(t time.Time) string { return t.In(Zone).Format("2006-01-02T15:04:05-07:00") }

// ISOPtr は値が無ければ nil を返す。
func ISOPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := ISO(*t)
	return &s
}

// Parse は本家の "YYYY-MM-DD HH:MM:SS" を読む。
func Parse(value string) *time.Time {
	t, err := time.ParseInLocation(time.DateTime, value, Zone)
	if err != nil || t.Year() == 0 {
		return nil
	}
	u := t.UTC()
	return &u
}

// Format は本家の書式。値が無ければ空。
func Format(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.In(Zone).Format(time.DateTime)
}

// Compact は本家への問い合わせに使う "YYYYMMDD_HHMMSS"。
func Compact(t time.Time) string { return t.In(Zone).Format("20060102_150405") }

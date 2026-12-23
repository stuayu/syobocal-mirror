package server

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// 画面専用の経路。公開 API には含めない。

const perPage = 50

// searchTitles は作品の一覧と検索。?q= / ?year=&season= / ?page= だけを読む。
func (s *server) searchTitles(w http.ResponseWriter, r *http.Request) {
	query, _ := url.ParseQuery(r.URL.RawQuery)
	text := strings.TrimSpace(strings.ReplaceAll(strings.ToValidUTF8(query.Get("q"), ""), "\x00", ""))
	if utf8.RuneCountInString(text) > 100 {
		text = string([]rune(text)[:100])
	}
	year, _ := strconv.Atoi(query.Get("year"))
	quarter, _ := strconv.Atoi(query.Get("season"))
	page, _ := strconv.Atoi(query.Get("page"))
	page = min(max(page, 1), 1000)
	params := db.SearchTitlesParams{Low: 1, High: 12, RowLimit: perPage + 1, RowOffset: int32((page - 1) * perPage)}
	if text != "" {
		pattern := syobocal.Like(text)
		params.Pattern = &pattern
	}
	if year >= 1900 && year <= 2100 && quarter >= 1 && quarter <= 4 {
		y := int32(year)
		params.Year, params.Low, params.High = &y, int32((quarter-1)*3+1), int32(quarter*3)
	} else {
		year, quarter = 0, 0
	}
	maxAge, shared := 5*minute, hour
	if text != "" {
		maxAge, shared = minute, 10*minute
	}
	key := "search " + url.Values{"q": {text}, "y": {strconv.Itoa(year)}, "s": {strconv.Itoa(quarter)}, "p": {strconv.Itoa(page)}}.Encode()
	s.json(w, r, maxAge, shared, key, func(ctx context.Context) (any, error) {
		rows, err := s.q.SearchTitles(ctx, params)
		if err != nil {
			return nil, err
		}
		list := []object{}
		for _, t := range rows[:min(len(rows), perPage)] {
			list = append(list, object{"tid": t.Tid, "title": t.Title, "first_year": t.FirstYear, "first_month": t.FirstMonth})
		}
		return object{"titles": list, "more": len(rows) > perPage}, nil
	})
}

type slot struct {
	PID     string `json:"pid"`
	TID     int32  `json:"tid"`
	Title   string `json:"title"`
	Cat     *int32 `json:"cat"`
	Station int64  `json:"station"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Flag    int    `json:"flag"`
	Offset  int    `json:"offset"`
}

// areaSlots は地方局の放送予定 (Annict) を、表示する地域と日の分だけ返す。
func (s *server) areaSlots(w http.ResponseWriter, r *http.Request) {
	date, ok := jst.ParseDate(chi.URLParam(r, "date"))
	area := chi.URLParam(r, "area")
	if !ok || !validArea(area) {
		notFoundJSON(w)
		return
	}
	s.json(w, r, 5*minute, 5*minute, "slots "+area+" "+date.Format(time.DateOnly), func(ctx context.Context) (any, error) {
		list, err := s.q.ListStations(ctx)
		if err != nil {
			return nil, err
		}
		type service struct{ network, service int32 }
		local := map[service]int64{}
		for _, st := range list {
			if inArea(st, area) {
				local[service{st.NetworkID, st.ServiceID}] = st.ID
			}
		}
		// Annict が地方局を把握している作品。系列からの推定はしない。
		keys, err := s.q.SlotKeys(ctx)
		if err != nil {
			return nil, err
		}
		known := []int32{}
		seen := map[int32]bool{}
		for _, k := range keys {
			if _, ok := local[service{k.NetworkID, k.ServiceID}]; ok && !seen[k.Tid] {
				seen[k.Tid] = true
				known = append(known, k.Tid)
			}
		}
		from, to := jst.BroadcastRange(date, 1)
		rows, err := s.q.SlotsBetween(ctx, db.SlotsBetweenParams{Low: from, High: to})
		if err != nil {
			return nil, err
		}
		tids := []int32{}
		for _, row := range rows {
			tids = append(tids, row.Tid)
		}
		titles, err := s.q.TitlesByIDs(ctx, tids)
		if err != nil {
			return nil, err
		}
		byTID := map[int32]db.Title{}
		for _, t := range titles {
			byTID[t.Tid] = t
		}
		lengths, err := s.q.ShortestLengths(ctx, tids)
		if err != nil {
			return nil, err
		}
		length := map[int32]time.Duration{}
		for _, l := range lengths {
			length[l.Tid] = time.Duration(l.Seconds) * time.Second
		}
		programs := []slot{}
		for _, row := range rows {
			station, ok := local[service{row.NetworkID, row.ServiceID}]
			title, has := byTID[row.Tid]
			if !ok || !has {
				continue
			}
			d := length[row.Tid]
			if d <= 0 {
				d = 30 * time.Minute
			}
			flag := 0
			if row.Rebroadcast {
				flag = 8
			}
			programs = append(programs, slot{"a" + strconv.FormatInt(row.ID, 10), row.Tid, title.Title, title.Cat, station,
				jst.ISO(row.StTime), jst.ISO(row.StTime.Add(d)), flag, 0})
		}
		return object{"programs": programs, "known_tids": known}, nil
	})
}

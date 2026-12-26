package server

import (
	"context"
	"net/http"
	"net/url"
	"slices"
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
	Source  string `json:"source"`
}

// 同じ放送とみなす開始時刻のずれ。同じ作品ならこの幅で、作品が違っても局と時刻がほぼ同じなら同じ放送。
const (
	sameBroadcast = 30 * time.Minute
	sameStart     = 5 * time.Minute
)

type taken struct {
	tid   int32
	at    time.Time
	index int
}

func near(list []time.Time, at time.Time, within time.Duration) bool {
	return slices.ContainsFunc(list, func(t time.Time) bool { return t.Sub(at).Abs() < within })
}

// areaSlots は地方局などの放送予定 (番組表と Annict) を、表示する地域と日の分だけ返す。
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
			// all は地上波の全局 (「すべて」の画面で、同時に放送する局を数える)。
			if inArea(st, area) || (area == "all" && st.Kind == "GR") {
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
		// 全局のときは、どの地域の局を Annict が把握しているかを返す。
		knownAreas := map[int32][]string{}
		if area == "all" {
			regions := map[service]string{}
			for _, st := range list {
				if st.RegionID != nil {
					regions[service{st.NetworkID, st.ServiceID}] = *st.RegionID
				}
			}
			for _, k := range keys {
				id := service{k.NetworkID, k.ServiceID}
				if region, ok := regions[id]; ok && local[id] != 0 && !slices.Contains(knownAreas[k.Tid], region) {
					knownAreas[k.Tid] = append(knownAreas[k.Tid], region)
				}
			}
			known = []int32{}
		}
		from, to := jst.BroadcastRange(date, 1)
		// 本家の局に予定がある分と、番組表にある分は二重に出さない。
		channelOf := map[int64]int32{}
		for _, st := range list {
			if st.ChID != nil {
				channelOf[st.ID] = *st.ChID
			}
		}
		listed, err := s.q.ProgramKeysBetween(ctx, db.ProgramKeysBetweenParams{Low: from.Add(-sameBroadcast), High: to.Add(sameBroadcast)})
		if err != nil {
			return nil, err
		}
		type broadcast struct {
			ch  int32
			tid int32
		}
		upstream := map[broadcast][]time.Time{}
		upstreamAt := map[int32][]time.Time{}
		for _, p := range listed {
			upstreamAt[p.ChID] = append(upstreamAt[p.ChID], p.StTime)
			upstream[broadcast{p.ChID, p.Tid}] = append(upstream[broadcast{p.ChID, p.Tid}], p.StTime)
		}
		guide, err := s.q.EPGSlotsBetween(ctx, db.EPGSlotsBetweenParams{Low: from, High: to})
		if err != nil {
			return nil, err
		}
		rows, err := s.q.SlotsBetween(ctx, db.SlotsBetweenParams{Low: from, High: to})
		if err != nil {
			return nil, err
		}
		tids := []int32{}
		for _, row := range guide {
			tids = append(tids, row.Tid)
		}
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
		used := map[int64][]taken{}
		add := func(id, source string, network, sid, tid int32, start, end time.Time, flag int) {
			station, ok := local[service{network, sid}]
			title, has := byTID[tid]
			if !ok || !has {
				return
			}
			if ch, ok := channelOf[station]; ok && (near(upstream[broadcast{ch, tid}], start, sameBroadcast) || near(upstreamAt[ch], start, sameStart)) {
				return
			}
			for _, t := range used[station] {
				gap := t.at.Sub(start).Abs()
				if gap < sameStart || (t.tid == tid && gap < sameBroadcast) {
					// 作品は先に入れた Annict を採り、時刻は実際の放送に合う番組表のものにする。
					if kept := &programs[t.index]; source == "epg" && kept.Source == "annict" {
						kept.Start, kept.End = jst.ISO(start), jst.ISO(end)
					}
					return
				}
			}
			used[station] = append(used[station], taken{tid, start, len(programs)})
			programs = append(programs, slot{id, tid, title.Title, title.Cat, station, jst.ISO(start), jst.ISO(end), flag, 0, source})
		}
		// Annict は作品の指定が正確なので、先に入れて優先する。
		for _, row := range rows {
			d := length[row.Tid]
			if d <= 0 {
				d = 30 * time.Minute
			}
			flag := 0
			if row.Rebroadcast {
				flag = 8
			}
			add("a"+strconv.FormatInt(row.ID, 10), "annict", row.NetworkID, row.ServiceID, row.Tid, row.StTime, row.StTime.Add(d), flag)
		}
		for _, row := range guide {
			add("e"+strconv.FormatInt(row.ID, 10), "epg", row.NetworkID, row.ServiceID, row.Tid, row.StTime, row.EdTime, 0)
		}
		// 番組表でその日の分かっている局には、系列からの推定をしない。
		services, err := s.q.EPGServices(ctx)
		if err != nil {
			return nil, err
		}
		covered := []int64{}
		for _, c := range services {
			if id, ok := local[service{c.NetworkID, c.ServiceID}]; ok && !c.Until.Before(to) && to.After(time.Now()) {
				covered = append(covered, id)
			}
		}
		return object{"programs": programs, "known_tids": known, "covered": covered, "known_areas": knownAreas}, nil
	})
}

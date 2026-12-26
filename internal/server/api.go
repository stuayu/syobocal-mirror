package server

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/stuayu/syobocal-mirror/internal/catalog"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

// キャッシュ前提の JSON API。URL はパスだけで一意に決まり、問い合わせ文字列は受け付けない。

// chunkSize は作品を TID で分ける大きさ。変わった区分だけを取り直せるようにする。
const chunkSize = 500

const (
	minute = time.Minute
	hour   = time.Hour
	day    = 24 * time.Hour
)

var endpoints = []string{
	"meta.json", "master.json", "channels.json", "stations.json", "titles.json", "titles/chunks.json", "titles/chunks/{chunk}.json", "titles/chunks/{chunk}/details.json",
	"titles/{tid}.json", "titles/{tid}/programs.json", "seasons.json", "seasons/{year}/{season}.json", "days/{date}.json",
	"weeks/{monday}.json", "areas/{area}/days/{date}.json", "channels/{ch_id}/days/{date}.json",
	"channels/{ch_id}/weeks/{monday}.json", "updates/{date}.json",
}

type object = map[string]any

func (s *server) apiRoutes(r chi.Router) {
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			// ?_=123 のような指定でキャッシュを外されないよう、DB に触る前に正規の URL へ送る。
			if req.URL.RawQuery != "" {
				moved(w)
				http.Redirect(w, req, req.URL.Path, http.StatusMovedPermanently)
				return
			}
			next.ServeHTTP(w, req)
		})
	})
	r.NotFound(func(w http.ResponseWriter, _ *http.Request) { notFoundJSON(w) })
	r.Get("/index.json", s.static(hour, day, func(context.Context) (any, error) {
		list := make([]string, len(endpoints))
		for i, e := range endpoints {
			list[i] = "/api/v1/" + e
		}
		return object{"endpoints": list}, nil
	}))
	r.Get("/meta.json", s.static(minute, minute, s.meta))
	r.Get("/titles.json", s.static(minute, hour, s.titleIndex))
	r.Get("/titles/chunks.json", s.static(minute, 10*minute, s.titleChunks))
	r.Get("/titles/chunks/{chunk}.json", s.titleChunk)
	r.Get("/titles/chunks/{chunk}/details.json", s.titleDetails)
	r.Get("/titles/{tid}.json", s.title)
	r.Get("/titles/{tid}/programs.json", s.titlePrograms)
	r.Get("/seasons.json", s.static(minute, 6*hour, s.seasons))
	r.Get("/seasons/{year}/{season}.json", s.season)
	r.Get("/channels.json", s.static(minute, 6*hour, s.channels))
	r.Get("/stations.json", s.static(minute, 6*hour, s.stationList))
	r.Get("/master.json", s.static(5*minute, hour, s.master))
	r.Get("/days/{date}.json", s.day)
	r.Get("/channels/{ch_id}/days/{date}.json", s.day)
	r.Get("/weeks/{date}.json", s.week)
	r.Get("/channels/{ch_id}/weeks/{date}.json", s.week)
	r.Get("/areas/{area}/days/{date}.json", s.areaDay)
	r.Get("/updates/{date}.json", s.updates)
}

func (s *server) static(maxAge, shared time.Duration, make func(context.Context) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.json(w, r, maxAge, shared, r.URL.Path, make) }
}

// number は桁数を限った数字の経路引数。
func number(r *http.Request, name string, digits int) (int32, bool) {
	text := chi.URLParam(r, name)
	if len(text) == 0 || len(text) > digits || strings.Trim(text, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(text, 10, 32)
	return int32(n), err == nil
}

func found[T any](v T, err error) (*T, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &v, err
}

func (s *server) meta(ctx context.Context) (any, error) {
	done, err := syobocal.State(ctx, s.q, "full_done")
	return object{"updated_at": s.updatedAt(ctx), "full_sync_done": done != ""}, err
}

func (s *server) titleIndex(ctx context.Context) (any, error) {
	rows, err := s.q.TitleIndex(ctx)
	list := make([]object, len(rows))
	for i, t := range rows {
		list[i] = object{"tid": t.Tid, "title": t.Title, "short_title": t.ShortTitle, "yomi": t.TitleYomi,
			"first_year": t.FirstYear, "last_update": jst.ISOPtr(t.LastUpdate)}
	}
	return object{"titles": list}, err
}

func (s *server) titleChunks(ctx context.Context) (any, error) {
	rows, err := s.q.TitleChunks(ctx, chunkSize)
	list := make([]object, len(rows))
	for i, c := range rows {
		var at *time.Time
		if !c.LastUpdate.IsZero() {
			at = &c.LastUpdate
		}
		list[i] = object{"chunk": c.Chunk, "count": c.Count, "last_update": jst.ISOPtr(at)}
	}
	return object{"size": chunkSize, "chunks": list}, err
}

// summary は作品の要約。
type summary struct {
	TID        int32   `json:"tid"`
	Title      string  `json:"title"`
	Yomi       string  `json:"yomi"`
	Category   *int32  `json:"category"`
	FirstYear  *int32  `json:"first_year"`
	FirstMonth *int32  `json:"first_month"`
	LastUpdate *string `json:"last_update"`
}

func summaries[T ~struct {
	Tid        int32
	Title      string
	TitleYomi  string
	Cat        *int32
	FirstYear  *int32
	FirstMonth *int32
	LastUpdate *time.Time
}](rows []T) []summary {
	list := make([]summary, len(rows))
	for i, r := range rows {
		t := struct {
			Tid        int32
			Title      string
			TitleYomi  string
			Cat        *int32
			FirstYear  *int32
			FirstMonth *int32
			LastUpdate *time.Time
		}(r)
		list[i] = summary{t.Tid, t.Title, t.TitleYomi, t.Cat, t.FirstYear, t.FirstMonth, jst.ISOPtr(t.LastUpdate)}
	}
	return list
}

func (s *server) titleChunk(w http.ResponseWriter, r *http.Request) {
	chunk, ok := number(r, "chunk", 5)
	if !ok {
		notFoundJSON(w)
		return
	}
	s.json(w, r, minute, hour, r.URL.Path, func(ctx context.Context) (any, error) {
		rows, err := s.q.SummariesByRange(ctx, db.SummariesByRangeParams{Low: chunk * chunkSize, High: (chunk + 1) * chunkSize})
		if err != nil || len(rows) == 0 {
			return nil, err
		}
		return object{"chunk": chunk, "titles": summaries(rows)}, nil
	})
}

// titleDetail は作品辞書を作るための項目。長い comment は含めない。
type titleDetail struct {
	summary
	ShortTitle string             `json:"short_title"`
	En         string             `json:"en"`
	Keywords   string             `json:"keywords"`
	Subtitles  []syobocal.Episode `json:"subtitles"`
}

func (s *server) titleDetails(w http.ResponseWriter, r *http.Request) {
	chunk, ok := number(r, "chunk", 5)
	if !ok {
		notFoundJSON(w)
		return
	}
	// 区分の一覧と同じ鮮度にする。古い内容が残ると、利用側が変更を取りこぼす。
	s.json(w, r, minute, 10*minute, r.URL.Path, func(ctx context.Context) (any, error) {
		tids := make([]int32, chunkSize)
		for i := range tids {
			tids[i] = chunk*chunkSize + int32(i)
		}
		rows, err := s.q.TitlesByIDs(ctx, tids)
		if err != nil || len(rows) == 0 {
			return nil, err
		}
		slices.SortFunc(rows, func(a, b db.Title) int { return cmp.Compare(a.Tid, b.Tid) })
		list := make([]titleDetail, len(rows))
		for i, t := range rows {
			episodes := syobocal.Episodes(t.SubTitles)
			if episodes == nil {
				episodes = []syobocal.Episode{}
			}
			list[i] = titleDetail{summary{t.Tid, t.Title, t.TitleYomi, t.Cat, t.FirstYear, t.FirstMonth, jst.ISOPtr(t.LastUpdate)},
				t.ShortTitle, t.TitleEn, t.Keywords, episodes}
		}
		return object{"chunk": chunk, "titles": list}, nil
	})
}

func (s *server) seasons(ctx context.Context) (any, error) {
	rows, err := s.q.Seasons(ctx)
	list := make([]object, len(rows))
	for i, c := range rows {
		list[i] = object{"year": c.Year, "season": c.Season, "count": c.Count}
	}
	return object{"seasons": list}, err
}

func (s *server) season(w http.ResponseWriter, r *http.Request) {
	year, ok1 := number(r, "year", 4)
	quarter, ok2 := number(r, "season", 1)
	if !ok1 || !ok2 || len(chi.URLParam(r, "year")) != 4 || quarter < 1 || quarter > 4 {
		notFoundJSON(w)
		return
	}
	shared := hour
	if int(year) < jst.Today(time.Now()).Year() {
		shared = day
	}
	s.json(w, r, minute, shared, r.URL.Path, func(ctx context.Context) (any, error) {
		rows, err := s.q.SummariesBySeason(ctx, db.SummariesBySeasonParams{Year: year, Low: (quarter-1)*3 + 1, High: quarter * 3})
		if err != nil || len(rows) == 0 {
			return nil, err
		}
		return object{"year": year, "season": quarter, "titles": summaries(rows)}, nil
	})
}

func (s *server) title(w http.ResponseWriter, r *http.Request) {
	tid, ok := number(r, "tid", 9)
	if !ok {
		notFoundJSON(w)
		return
	}
	s.json(w, r, minute, hour, r.URL.Path, func(ctx context.Context) (any, error) {
		t, err := found(s.q.GetTitle(ctx, tid))
		if t == nil || err != nil {
			return nil, err
		}
		annictID, err := found(s.q.AnnictID(ctx, tid))
		if err != nil {
			return nil, err
		}
		related, err := s.related(ctx, *t)
		if err != nil {
			return nil, err
		}
		episodes := syobocal.Episodes(t.SubTitles)
		if episodes == nil {
			episodes = []syobocal.Episode{}
		}
		return object{
			"tid": t.Tid, "title": t.Title, "short_title": t.ShortTitle, "yomi": t.TitleYomi, "en": t.TitleEn, "category": t.Cat,
			"first_year": t.FirstYear, "first_month": t.FirstMonth, "first_end_year": t.FirstEndYear, "first_end_month": t.FirstEndMonth,
			"first_channel": t.FirstCh, "keywords": t.Keywords, "comment": t.Comment, "subtitles": episodes, "annict_id": annictID,
			"related": related, "rank": t.UserPointRank, "last_update": jst.ISOPtr(t.LastUpdate),
		}, nil
	})
}

const relatedLimit = 30

func (s *server) related(ctx context.Context, t db.Title) ([]object, error) {
	keys := catalog.SeriesKeys(t.Keywords)
	names := catalog.SeriesNames(t.Title, keys)
	list := []object{}
	if len(names) == 0 {
		return list, nil
	}
	patterns := make([]string, len(names))
	for i, n := range names {
		patterns[i] = syobocal.EscapeLike(n) + "%"
	}
	if keys == nil {
		keys = []string{}
	}
	rows, err := s.q.RelatedCandidates(ctx, db.RelatedCandidatesParams{Tid: t.Tid, Patterns: patterns, Keys: keys})
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(o db.RelatedCandidatesRow) bool { return !catalog.Related(o.Title, o.Keywords, names, keys) })
	or := func(v *int32, fallback int32) int32 {
		if v == nil {
			return fallback
		}
		return *v
	}
	slices.SortFunc(rows, func(a, b db.RelatedCandidatesRow) int {
		return cmp.Or(cmp.Compare(or(a.FirstYear, 9999), or(b.FirstYear, 9999)), cmp.Compare(or(a.FirstMonth, 13), or(b.FirstMonth, 13)), cmp.Compare(a.Tid, b.Tid))
	})
	for _, o := range rows[:min(len(rows), relatedLimit)] {
		list = append(list, object{"tid": o.Tid, "title": o.Title, "first_year": o.FirstYear, "first_month": o.FirstMonth})
	}
	return list, nil
}

// program は放送 1 件の JSON。
type program struct {
	PID        int64   `json:"pid"`
	TID        int32   `json:"tid"`
	Title      *string `json:"title"`
	ChID       int32   `json:"ch_id"`
	Start      string  `json:"start"`
	End        string  `json:"end"`
	Count      *int32  `json:"count"`
	Subtitle   *string `json:"subtitle"`
	Comment    string  `json:"comment"`
	Flag       *int32  `json:"flag"`
	Offset     int32   `json:"offset"`
	Cat        *int32  `json:"cat"`
	Relay      string  `json:"relay,omitempty"`
	Revision   *int32  `json:"revision"`
	LastUpdate *string `json:"last_update"`
}

// updated は更新分の放送。削除の印を足す。
type updated struct {
	program
	Deleted bool `json:"deleted"`
}

func (s *server) programs(ctx context.Context, rows []db.Program) ([]program, error) {
	tids := make([]int32, 0, len(rows))
	for _, p := range rows {
		tids = append(tids, p.Tid)
	}
	slices.Sort(tids)
	titles, err := s.q.TitlesByIDs(ctx, slices.Compact(tids))
	if err != nil {
		return nil, err
	}
	type info struct {
		title    db.Title
		episodes []syobocal.Episode
	}
	byTID := map[int32]info{}
	for _, t := range titles {
		byTID[t.Tid] = info{t, syobocal.Episodes(t.SubTitles)}
	}
	list := make([]program, len(rows))
	for i, p := range rows {
		item := program{PID: p.Pid, TID: p.Tid, ChID: p.ChID, Start: jst.ISO(p.StTime), End: jst.ISO(p.EdTime), Count: p.EpCount,
			Comment: p.ProgComment, Flag: p.Flag, Revision: p.Revision, LastUpdate: jst.ISOPtr(p.LastUpdate)}
		if p.StOffset != nil {
			item.Offset = *p.StOffset
		}
		if sub := p.SubTitle; strings.TrimSpace(sub) != "" {
			item.Subtitle = &sub
		}
		if t, ok := byTID[p.Tid]; ok {
			item.Title, item.Cat = &t.title.Title, t.title.Cat
			if item.Subtitle == nil {
				if sub, ok := syobocal.Subtitle(t.episodes, p.EpCount); ok {
					item.Subtitle = &sub
				}
			}
		}
		list[i] = item
	}
	return list, nil
}

// markRelays は全国ネットの番組に系列名を付ける。
func (s *server) markRelays(ctx context.Context, list []program) error {
	channels, err := s.q.AllChannels(ctx)
	if err != nil {
		return err
	}
	affiliations := map[int32]string{}
	for _, c := range channels {
		if c.Affiliation != nil {
			affiliations[c.ChID] = *c.Affiliation
		}
	}
	airings := make([]catalog.Airing, len(list))
	for i, p := range list {
		airings[i] = catalog.Airing{TID: p.TID, ChID: p.ChID, Start: p.Start}
	}
	for i, relay := range catalog.Relays(airings, affiliations) {
		list[i].Relay = relay
	}
	return nil
}

func (s *server) titlePrograms(w http.ResponseWriter, r *http.Request) {
	tid, ok := number(r, "tid", 9)
	if !ok {
		notFoundJSON(w)
		return
	}
	s.json(w, r, minute, 10*minute, r.URL.Path, func(ctx context.Context) (any, error) {
		t, err := found(s.q.GetTitle(ctx, tid))
		if t == nil || err != nil {
			return nil, err
		}
		rows, err := s.q.ProgramsByTitle(ctx, tid)
		if err != nil {
			return nil, err
		}
		list, err := s.programs(ctx, rows)
		if err != nil {
			return nil, err
		}
		return object{"tid": tid, "programs": list}, s.markRelays(ctx, list)
	})
}

// span は放送日から days 日分の放送。ch が nil なら全局。
func (s *server) span(ctx context.Context, date time.Time, days int, ch *int32) ([]program, error) {
	from, to := jst.BroadcastRange(date, days)
	rows, err := s.q.ProgramsBetween(ctx, db.ProgramsBetweenParams{Low: from, High: to, ChID: ch})
	if err != nil {
		return nil, err
	}
	list, err := s.programs(ctx, rows)
	if err != nil {
		return nil, err
	}
	return list, s.markRelays(ctx, list)
}

// 過去の日はほぼ変わらないので、端末にも長く持たせる。
func ages(past bool) (time.Duration, time.Duration) {
	if past {
		return day, day
	}
	return 5 * minute, 5 * minute
}

func channelParam(w http.ResponseWriter, r *http.Request) (*int32, bool) {
	if chi.URLParam(r, "ch_id") == "" {
		return nil, true
	}
	n, ok := number(r, "ch_id", 9)
	if !ok {
		notFoundJSON(w)
	}
	return &n, ok
}

func (s *server) day(w http.ResponseWriter, r *http.Request) {
	date, ok := jst.ParseDate(chi.URLParam(r, "date"))
	if !ok {
		notFoundJSON(w)
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	maxAge, shared := ages(date.Before(jst.Today(time.Now())))
	s.json(w, r, maxAge, shared, r.URL.Path, func(ctx context.Context) (any, error) {
		list, err := s.span(ctx, date, 1, ch)
		return object{"date": date.Format(time.DateOnly), "programs": list}, err
	})
}

func (s *server) week(w http.ResponseWriter, r *http.Request) {
	date, ok := jst.ParseDate(chi.URLParam(r, "date"))
	if !ok {
		notFoundJSON(w)
		return
	}
	// 同じ週のキャッシュが分かれないよう、月曜の URL へ送る。
	if monday := date.AddDate(0, 0, -((int(date.Weekday()) + 6) % 7)); !monday.Equal(date) {
		moved(w)
		http.Redirect(w, r, strings.Replace(r.URL.Path, date.Format(time.DateOnly), monday.Format(time.DateOnly), 1), http.StatusMovedPermanently)
		return
	}
	ch, ok := channelParam(w, r)
	if !ok {
		return
	}
	maxAge, shared := ages(date.AddDate(0, 0, 6).Before(jst.Today(time.Now())))
	s.json(w, r, maxAge, shared, r.URL.Path, func(ctx context.Context) (any, error) {
		list, err := s.span(ctx, date, 7, ch)
		return object{"from": date.Format(time.DateOnly), "days": 7, "programs": list}, err
	})
}

// areaDay は本家に局のある放送だけを返す。系列の推定や Annict の予定は含めない。
func (s *server) areaDay(w http.ResponseWriter, r *http.Request) {
	date, ok := jst.ParseDate(chi.URLParam(r, "date"))
	area := chi.URLParam(r, "area")
	if !ok || !validArea(area) {
		notFoundJSON(w)
		return
	}
	maxAge, shared := ages(date.Before(jst.Today(time.Now())))
	s.json(w, r, maxAge, shared, r.URL.Path, func(ctx context.Context) (any, error) {
		ids, err := s.areaChannels(ctx, area)
		if err != nil || len(ids) == 0 {
			return nil, err
		}
		// 全国ネットの判定は全局を見て行うので、絞り込みは後にする。
		list, err := s.span(ctx, date, 1, nil)
		list = slices.DeleteFunc(list, func(p program) bool { return !ids[p.ChID] })
		return object{"date": date.Format(time.DateOnly), "area": area, "programs": list}, err
	})
}

func validArea(area string) bool {
	return len(area) >= 2 && len(area) <= 30 && strings.Trim(area, "abcdefghijklmnopqrstuvwxyz_") == ""
}

func (s *server) areaChannels(ctx context.Context, area string) (map[int32]bool, error) {
	ids := map[int32]bool{}
	for _, c := range categories {
		if c.id == area {
			list, err := s.categoryChannels(ctx, c)
			for _, id := range list {
				ids[id] = true
			}
			return ids, err
		}
	}
	list, err := s.q.ListStations(ctx)
	for _, st := range list {
		if st.ChID != nil && inArea(st, area) {
			ids[*st.ChID] = true
		}
	}
	return ids, err
}

func inArea(st db.ListStationsRow, area string) bool {
	if kinds, ok := stations.Satellite[area]; ok {
		return slices.Contains(kinds, st.Kind)
	}
	return st.Kind == "GR" && st.RegionID != nil && *st.RegionID == area
}

// updates はその日 (JST の暦日) に更新された作品と放送。手元の写しを差分で更新するためのもの。
func (s *server) updates(w http.ResponseWriter, r *http.Request) {
	date, ok := jst.ParseDate(chi.URLParam(r, "date"))
	if !ok {
		notFoundJSON(w)
		return
	}
	now := time.Now().In(jst.Zone)
	past := date.Before(time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, jst.Zone))
	maxAge, shared := minute, 5*minute
	if past {
		maxAge, shared = hour, day
	}
	s.json(w, r, maxAge, shared, r.URL.Path, func(ctx context.Context) (any, error) {
		low, high := date.UTC(), date.AddDate(0, 0, 1).Add(-time.Microsecond).UTC()
		titles, err := s.q.SummariesByUpdate(ctx, db.SummariesByUpdateParams{Low: low, High: high})
		if err != nil {
			return nil, err
		}
		rows, err := s.q.ProgramsByUpdate(ctx, db.ProgramsByUpdateParams{Low: low, High: high})
		if err != nil {
			return nil, err
		}
		list, err := s.programs(ctx, rows)
		changes := make([]updated, len(list))
		for i, p := range list {
			changes[i] = updated{p, rows[i].Deleted != nil && *rows[i].Deleted != 0}
		}
		return object{"date": date.Format(time.DateOnly), "titles": summaries(titles), "programs": changes}, err
	})
}

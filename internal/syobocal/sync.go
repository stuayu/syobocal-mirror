package syobocal

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
)

const (
	limit      = 5000
	titleBatch = 100
	progBatch  = 20
)

var historyStart = time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)

// Sync は本家から DB への取り込み。
type Sync struct {
	Client *Client
	Q      *db.Queries
	Now    func() time.Time
	// AfterChannels は本家の局を上書きした直後に呼ぶ (放送波の情報で空欄を埋め直す)。
	AfterChannels func(context.Context) error
}

// State は sync_states の値。無ければ空。
func State(ctx context.Context, q *db.Queries, key string) (string, error) {
	v, err := q.GetState(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// SetState は sync_states に書く。
func SetState(ctx context.Context, q *db.Queries, key string, value any) error {
	return q.SetState(ctx, db.SetStateParams{Key: key, Value: fmt.Sprint(value)})
}

func (s *Sync) state(ctx context.Context, key string) (int64, error) {
	v, err := State(ctx, s.Q, key)
	n, _ := strconv.ParseInt(v, 10, 64)
	return n, err
}

func (s *Sync) touch(ctx context.Context) error {
	return SetState(ctx, s.Q, "data_time", s.Now().Unix())
}

// Full は全件の取り込み。中断しても sync_states の進捗から再開する。
func (s *Sync) Full(ctx context.Context) error {
	started, err := s.state(ctx, "full_started")
	if err != nil {
		return err
	}
	if started == 0 {
		started = s.Now().Unix()
		if err := SetState(ctx, s.Q, "full_started", started); err != nil {
			return err
		}
	}
	if err := s.Channels(ctx); err != nil {
		return err
	}
	items, err := s.Client.Lookup(ctx, Titles, url.Values{"TID": {"*"}, "Fields": {"TID"}})
	if err != nil {
		return err
	}
	tids := ids(items, "TID")
	steps := []struct {
		key, label string
		size       int
		run        func(context.Context, []int) error
	}{
		{"full_title_tid", "titles", titleBatch, s.titles},
		{"full_prog_tid", "programs", progBatch, s.programsByTID},
	}
	for _, step := range steps {
		done, err := s.state(ctx, step.key)
		if err != nil {
			return err
		}
		rest := tids[:0:0]
		for _, t := range tids {
			if int64(t) > done {
				rest = append(rest, t)
			}
		}
		for batch := range slices.Chunk(rest, step.size) {
			if err := step.run(ctx, batch); err != nil {
				return err
			}
			last := batch[len(batch)-1]
			if err := errors.Join(SetState(ctx, s.Q, step.key, last), s.touch(ctx)); err != nil {
				return err
			}
			slog.Info("full sync", "kind", step.label, "tid", last)
		}
	}
	return errors.Join(SetState(ctx, s.Q, "incremental_since", started), SetState(ctx, s.Q, "full_done", s.Now().Unix()))
}

// Incremental は LastUpdate の差分を取り込む。
func (s *Sync) Incremental(ctx context.Context) error {
	started := s.Now()
	at, err := s.state(ctx, "incremental_since")
	if err != nil {
		return err
	}
	since := time.Unix(at-600, 0)
	changed, err := s.Client.Lookup(ctx, Titles, url.Values{"TID": {"*"}, "LastUpdate": {jst.Compact(since) + "-"}})
	if err != nil {
		return err
	}
	tids := ids(changed, "TID")
	for batch := range slices.Chunk(tids, titleBatch) {
		if err := s.titles(ctx, batch); err != nil {
			return err
		}
	}
	items, err := s.bisect(ctx, since, started.AddDate(0, 0, 1), func(a, b time.Time) url.Values {
		return url.Values{"LastUpdate": {period(a, b)}}
	})
	if err != nil {
		return err
	}
	saved, err := SavePrograms(ctx, s.Q, items)
	if err != nil {
		return err
	}
	if err := SetState(ctx, s.Q, "incremental_since", started.Unix()); err != nil {
		return err
	}
	if len(tids) > 0 || len(saved) > 0 {
		return s.touch(ctx)
	}
	return nil
}

// Daily は前後の期間を丸ごと取り直す (サブタイトル修正などは LastUpdate に現れない)。
func (s *Sync) Daily(ctx context.Context) error {
	if err := s.Channels(ctx); err != nil {
		return err
	}
	now := s.Now()
	if err := s.window(ctx, now.AddDate(0, 0, -14), now.AddDate(0, 0, 60)); err != nil {
		return err
	}
	return errors.Join(SetState(ctx, s.Q, "daily_done", s.Now().Unix()), s.touch(ctx))
}

// Channels は局と局グループを取り込む。
func (s *Sync) Channels(ctx context.Context) error {
	for _, step := range []struct {
		table Table
		save  func(context.Context, *db.Queries, []Item) error
	}{{Groups, SaveGroups}, {Channels, SaveChannels}} {
		items, err := s.Client.Lookup(ctx, step.table, nil)
		if err != nil {
			return err
		}
		if err := step.save(ctx, s.Q, items); err != nil {
			return err
		}
	}
	if s.AfterChannels != nil {
		return s.AfterChannels(ctx)
	}
	return nil
}

func (s *Sync) titles(ctx context.Context, tids []int) error {
	items, err := s.Client.Lookup(ctx, Titles, url.Values{"TID": {join(tids)}})
	if err != nil {
		return err
	}
	return SaveTitles(ctx, s.Q, items)
}

func (s *Sync) programsByTID(ctx context.Context, tids []int) error {
	items, err := s.Client.Lookup(ctx, Programs, url.Values{"TID": {join(tids)}})
	if err != nil {
		return err
	}
	if len(items) >= limit {
		if len(tids) > 1 {
			for half := range slices.Chunk(tids, (len(tids)+1)/2) {
				if err := s.programsByTID(ctx, half); err != nil {
					return err
				}
			}
			return nil
		}
		items, err = s.bisect(ctx, historyStart, s.Now().AddDate(2, 0, 0), func(a, b time.Time) url.Values {
			return url.Values{"TID": {join(tids)}, "Range": {period(a, b)}}
		})
		if err != nil {
			return err
		}
	}
	_, err = SavePrograms(ctx, s.Q, items)
	return err
}

func (s *Sync) window(ctx context.Context, from, to time.Time) error {
	items, err := s.bisect(ctx, from, to, func(a, b time.Time) url.Values { return url.Values{"Range": {period(a, b)}} })
	if err != nil {
		return err
	}
	pids, err := SavePrograms(ctx, s.Q, items)
	if err != nil || len(pids) == 0 {
		return err
	}
	return s.Q.DeleteVanishedPrograms(ctx, db.DeleteVanishedProgramsParams{Low: from.UTC(), High: to.UTC(), Pids: pids})
}

// bisect は上限の件数に達した期間を半分に分けて取り直す。
func (s *Sync) bisect(ctx context.Context, from, to time.Time, query func(a, b time.Time) url.Values) ([]Item, error) {
	items, err := s.Client.Lookup(ctx, Programs, query(from, to))
	if err != nil || len(items) < limit {
		return items, err
	}
	if to.Sub(from) < 2*time.Minute {
		return nil, fmt.Errorf("期間を分割しても %d 件を超えます", limit)
	}
	middle := time.Unix((from.Unix()+to.Unix())/2, 0)
	a, err := s.bisect(ctx, from, middle, query)
	if err != nil {
		return nil, err
	}
	b, err := s.bisect(ctx, middle, to, query)
	return append(a, b...), err
}

func period(a, b time.Time) string { return jst.Compact(a) + "-" + jst.Compact(b) }

func ids(items []Item, key string) []int {
	var list []int
	for _, item := range items {
		if n, err := strconv.Atoi(item[key]); err == nil {
			list = append(list, n)
		}
	}
	slices.Sort(list)
	return list
}

func join(list []int) string {
	parts := make([]string, len(list))
	for i, n := range list {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

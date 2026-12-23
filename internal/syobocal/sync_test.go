package syobocal_test

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

type fields = map[string]string

func document(root, list, item string, items []fields) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<%s><Result><Code>200</Code></Result><%s>", root, list)
	for _, fields := range items {
		fmt.Fprintf(&b, "<%s>", item)
		for name, value := range fields {
			fmt.Fprintf(&b, "<%s>", name)
			xml.EscapeText(&b, []byte(value))
			fmt.Fprintf(&b, "</%s>", name)
		}
		fmt.Fprintf(&b, "</%s>", item)
	}
	fmt.Fprintf(&b, "</%s></%s>", list, root)
	return b.String()
}

// source は本家の代わり。answer が返す項目を、要求された形式で返す。
func source(t *testing.T, q *db.Queries, answer func(url.Values) []fields) *syobocal.Sync {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		for _, table := range syobocal.Tables {
			if table.Command == query.Get("Command") {
				fmt.Fprint(w, document(table.Root, table.List, table.Item, answer(query)))
			}
		}
	}))
	t.Cleanup(server.Close)
	c, err := syobocal.NewClient("test/1.0", time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Endpoint = server.URL
	c.Sleep = func(context.Context, time.Duration) error { return nil }
	return &syobocal.Sync{Client: c, Q: q, Now: time.Now}
}

func prog(pid, tid int, at string) fields {
	return fields{"PID": fmt.Sprint(pid), "TID": fmt.Sprint(tid), "ChID": "1", "StTime": at, "EdTime": at}
}

const day = "2026-01-01 00:00:00"

func ordinary(query url.Values) []fields {
	switch query.Get("Command") {
	case "TitleLookup":
		if query.Get("TID") == "*" {
			return []fields{{"TID": "2"}, {"TID": "1"}}
		}
		var list []fields
		for _, tid := range strings.Split(query.Get("TID"), ",") {
			list = append(list, fields{"TID": tid, "Title": "t" + tid})
		}
		return list
	case "ProgLookup":
		return []fields{prog(10, 1, day)}
	}
	return nil
}

func TestFullSyncStoresEverythingAndRecordsProgress(t *testing.T) {
	pool := testutil.DB(t)
	if err := source(t, db.New(pool), ordinary).Full(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Value[string](t, pool, "SELECT string_agg(tid::text, ',' ORDER BY tid) FROM titles"); got != "1,2" {
		t.Fatal(got)
	}
	testutil.Value[string](t, pool, "SELECT value FROM sync_states WHERE key = 'full_done'")
	testutil.Value[string](t, pool, "SELECT value FROM sync_states WHERE key = 'incremental_since'")
}

func TestFullSyncResumesAfterTheSavedTID(t *testing.T) {
	pool := testutil.DB(t)
	q := db.New(pool)
	if err := syobocal.SetState(context.Background(), q, "full_title_tid", 1); err != nil {
		t.Fatal(err)
	}
	if err := source(t, q, ordinary).Full(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Value[string](t, pool, "SELECT string_agg(tid::text, ',') FROM titles"); got != "2" {
		t.Fatal(got)
	}
}

func TestFullSyncSplitsBatchesAtTheLimit(t *testing.T) {
	pool := testutil.DB(t)
	sync := source(t, db.New(pool), func(query url.Values) []fields {
		if query.Get("Command") == "TitleLookup" {
			if query.Get("TID") == "*" {
				return []fields{{"TID": "1"}, {"TID": "2"}, {"TID": "3"}}
			}
			return []fields{{"TID": "1", "Title": "t"}}
		}
		tid := query.Get("TID")
		if strings.Contains(tid, ",") {
			list := make([]fields, 5000)
			for i := range list {
				list[i] = prog(1, 1, day)
			}
			return list
		}
		var n int
		fmt.Sscan(tid, &n)
		if n == 0 {
			return nil
		}
		return []fields{prog(n, n, day)}
	})
	if err := sync.Full(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := testutil.Value[string](t, pool, "SELECT string_agg(pid::text, ',' ORDER BY pid) FROM programs"); got != "1,2,3" {
		t.Fatal(got)
	}
}

func TestDailyRemovesVanishedProgramsOnlyAfterANonEmptyFetch(t *testing.T) {
	pool := testutil.DB(t)
	ctx, q := context.Background(), db.New(pool)
	now := time.Now().UTC()
	at := jst.Format(&now)
	var items []syobocal.Item
	for _, p := range []fields{prog(1, 1, at), prog(2, 1, at)} {
		items = append(items, syobocal.Item(p))
	}
	if _, err := syobocal.SavePrograms(ctx, q, items); err != nil {
		t.Fatal(err)
	}
	count := func() int64 { return testutil.Value[int64](t, pool, "SELECT count(*) FROM programs") }
	if err := source(t, q, func(url.Values) []fields { return nil }).Daily(ctx); err != nil || count() != 2 {
		t.Fatal(count(), err)
	}
	one := func(query url.Values) []fields {
		if query.Get("Command") == "ProgLookup" {
			return []fields{prog(1, 1, at)}
		}
		return nil
	}
	if err := source(t, q, one).Daily(ctx); err != nil || count() != 1 {
		t.Fatal(count(), err)
	}
}

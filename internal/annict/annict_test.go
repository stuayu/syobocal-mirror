package annict_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/annict"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

type fake []annict.Work

func (f fake) Works(context.Context, []int32, string) ([]annict.Work, error) { return f, nil }

func TestMappingIsReplacedAndBrokenDataRefused(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	body := []byte(`[{"syobocal_tid":1,"annict_id":10},{"syobocal_tid":2},{"annict_id":3}]`)
	if n, err := annict.ImportARM(ctx, pool, body, 1); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := annict.ImportARM(ctx, pool, []byte("[]"), annict.Minimum); err == nil {
		t.Fatal("no error")
	}
	if got := testutil.Value[int64](t, pool, "SELECT count(*) FROM annict_works"); got != 1 {
		t.Fatal(got)
	}
}

func TestOnlyLocalStationsInsideTheWindowAreStored(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	for _, sql := range []string{
		"INSERT INTO titles (tid, title) VALUES (1, '試験')",
		"INSERT INTO programs (pid, tid, ch_id, st_time, ed_time) VALUES (1, 1, 9001, '2030-01-01 03:00', '2030-01-01 03:15')",
		"INSERT INTO annict_works (tid, annict_id) VALUES (1, 10)",
		"INSERT INTO stations (network_id, service_id, kind, name, region_id) VALUES (100, 200, 'GR', 'ＡＢＣテスト放送１', 'akita')",
	} {
		testutil.Exec(t, pool, sql)
	}
	var work fake
	node := func(at, name string) map[string]any {
		return map[string]any{"startedAt": at, "rebroadcast": false, "channel": map[string]any{"name": name, "published": true}}
	}
	data, _ := json.Marshal([]any{map[string]any{"annictId": 10, "programs": map[string]any{"nodes": []any{
		node("2030-01-02T03:00:00Z", "ABCテスト放送"), node("2030-01-02T03:00:00Z", "別の局"), node("2029-01-01T00:00:00Z", "ABCテスト放送"),
	}}}})
	if err := json.Unmarshal(data, &work); err != nil {
		t.Fatal(err)
	}
	if n, err := annict.Run(ctx, pool, work, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)); n != 1 || err != nil {
		t.Fatal(n, err)
	}
}

func TestNamesWithCallSignsMatchBroadcastNames(t *testing.T) {
	for name, want := range map[string]string{"TUFテレビユー福島": "テレビユー福島", "IBC岩手放送": "ibcテレビ", "TUYテレビユー山形": "tuy"} {
		if !slices.Contains(annict.Names(name), want) {
			t.Error(name, annict.Names(name))
		}
	}
	if !slices.Equal(annict.Names("TBS"), []string{"tbs"}) || slices.Contains(annict.Names("ABCテレビ"), "テレビ") {
		t.Error(annict.Names("TBS"), annict.Names("ABCテレビ"))
	}
}

package epg

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

func TestRunKeepsAiringAndBacksOff(t *testing.T) {
	pool := testutil.DB(t)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	testutil.Exec(t, pool, "INSERT INTO titles (tid, title, short_title) VALUES (1, 'テスト作品の物語', '')")
	testutil.Exec(t, pool, "INSERT INTO programs (pid, tid, ch_id, st_time, ed_time) VALUES (1, 1, 1, $1, $1)", now)
	testutil.Exec(t, pool, "INSERT INTO stations (network_id, service_id, kind, name) VALUES (10, 20, 'GR', '局')")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintf(w, `[{"channel":{"networkId":10,"serviceId":20},"programs":[{"name":"テスト作品の物語","startAt":%d,"endAt":%d,"genre1":7}]}]`,
			now.Add(-10*time.Minute).UnixMilli(), now.Add(20*time.Minute).UnixMilli())
	}))
	defer server.Close()

	// 放送中の番組は初回でも入り、取り直しても増えない。
	for range 2 {
		if _, err := Run(ctx, pool, []string{server.URL}, now); err != nil {
			t.Fatal(err)
		}
	}
	if n := testutil.Value[int64](t, pool, "SELECT count(*) FROM epg_slots"); n != 1 {
		t.Fatal("slots", n)
	}

	// 全部失敗したら、すぐには繰り返さず 1 時間後にやり直す。
	if _, err := Run(ctx, pool, []string{"http://127.0.0.1:1"}, now); err == nil {
		t.Fatal("no error")
	}
	for after, want := range map[time.Duration]bool{time.Minute: false, 61 * time.Minute: true} {
		if due, err := Due(ctx, db.New(pool), now.Add(after)); err != nil || due != want {
			t.Error(after, due, err)
		}
	}
}

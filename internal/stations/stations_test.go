package stations_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/stations"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

const png = "\x89PNG\r\n\x1a\nlogo"

type m = map[string]any

func write(t *testing.T, path string, value any) {
	t.Helper()
	data, ok := value.([]byte)
	if !ok {
		var err error
		if data, err = json.Marshal(value); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (*pgxpool.Pool, *stations.Loader, func()) {
	pool := testutil.DB(t)
	testutil.Load(t, pool)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "logos"), 0o700); err != nil {
		t.Fatal(err)
	}
	gr := func(network, service int, name string, key int) m {
		return m{"kind": "GR", "region_id": "kanto", "region_name": "関東", "region_order": 8, "network_id": network, "service_id": service, "name": name, "remote_key": key}
	}
	write(t, filepath.Join(dir, "stations.json"), []m{gr(32391, 23608, "ＴＯＫＹＯ　ＭＸ１", 9), gr(1, 2, "未登録テレビ", 12)})
	write(t, filepath.Join(dir, "jikkyo_channels.json"), []m{{"network_id": 15, "service_id": "0x0002", "channel_name": "公開テレビ"}})
	write(t, filepath.Join(dir, "logos", "NID32391-SID23608.png"), []byte(png))
	write(t, filepath.Join(dir, "logos", "NID1-SID2.png"), []byte("<svg onload=alert(1)>"))
	loader := &stations.Loader{Pool: pool, Dir: dir, PublicDir: dir}
	load := func() {
		if _, err := loader.Load(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	load()
	return pool, loader, load
}

func TestStationsAreMatchedSupplementedAndKeptOnResync(t *testing.T) {
	pool, _, load := setup(t)
	text := func(sql string) string { return testutil.Value[string](t, pool, sql) }
	if got := text("SELECT string_agg(coalesce(ch_id::text, '-'), ',' ORDER BY remote_key) FROM stations"); got[:3] != "19," {
		t.Fatal(got)
	}
	if got := text("SELECT count(*)::text FROM stations WHERE logo IS NOT NULL"); got != "1" {
		t.Fatal("non PNG logo was accepted", got)
	}
	if got := text("SELECT concat_ws(' ', network_id, service_id, region_id) FROM channels WHERE ch_id = 19"); got != "32391 23608 kanto" {
		t.Fatal(got)
	}
	added := "SELECT concat_ws(' ', ch_id >= 1000000, name, iepg_name, ch_number) FROM channels WHERE source = 'broadcast'"
	if got := text(added); got != "t 公開テレビ 公開テレビ 12" {
		t.Fatal(got)
	}
	// 本家の値は残し、空欄だけを埋める。
	if got := text("SELECT iepg_name FROM channels WHERE ch_id = 19"); got != "ＭＸテレビ" {
		t.Fatal(got)
	}
	id := text("SELECT ch_id::text FROM channels WHERE source = 'broadcast'")
	testutil.Exec(t, pool, "UPDATE channels SET iepg_name = '', ch_number = 0 WHERE ch_id = 19")
	load()
	load()
	if got := text("SELECT concat_ws(' ', iepg_name, ch_number) FROM channels WHERE ch_id = 19"); got != "TOKYO MX 9" {
		t.Fatal(got)
	}
	if got := text("SELECT ch_id::text FROM channels WHERE source = 'broadcast'"); got != id {
		t.Fatal(got, id)
	}
}

func TestOnlyPublishedNamesAreShown(t *testing.T) {
	pool, loader, load := setup(t)
	if got := testutil.Value[bool](t, pool, "SELECT bool_or(name = '未登録テレビ') FROM stations"); got {
		t.Fatal("broadcast name is exposed")
	}
	write(t, filepath.Join(loader.PublicDir, "jikkyo_channels.json"), []m{})
	load()
	got := testutil.Value[string](t, pool, "SELECT concat_ws(' ', (SELECT string_agg(ch_id::text, ',') FROM stations), (SELECT count(*) FROM channels WHERE source = 'broadcast'))")
	if got != "19 0" {
		t.Fatal(got)
	}
}

func TestSubChannelsUseTheMainLogo(t *testing.T) {
	pool, loader, load := setup(t)
	var list, names []m
	for _, sid := range []int{141, 142, 151} {
		list = append(list, m{"kind": "BS", "network_id": 4, "service_id": sid, "name": fmt.Sprint(sid)})
		names = append(names, m{"network_id": 4, "service_id": sid, "channel_name": fmt.Sprint("BS", sid)})
	}
	write(t, filepath.Join(loader.Dir, "stations.json"), list)
	write(t, filepath.Join(loader.PublicDir, "jikkyo_channels.json"), names)
	write(t, filepath.Join(loader.PublicDir, "logos", "NID4-SID141.png"), []byte(png))
	load()
	got := testutil.Value[bool](t, pool, `SELECT (SELECT logo_digest FROM stations WHERE service_id = 141) = (SELECT logo_digest FROM stations WHERE service_id = 142)
		AND (SELECT logo_digest FROM stations WHERE service_id = 151) IS NULL`)
	if !got {
		t.Fatal("logo fallback")
	}
}

func TestBroadcastNamesAreTidied(t *testing.T) {
	for raw, want := range map[string]string{"ＴＯＫＹＯ　ＭＸ１": "TOKYO MX", "ＮＨＫ総合１・東京": "NHK総合・東京", "ＮＨＫＥテレ１東京": "NHKEテレ東京", "ＢＳ１１": "BS11"} {
		if got := stations.DisplayName("GR", raw); got != want {
			t.Error(raw, got)
		}
	}
}

func TestExportPicksVideoServicesOnce(t *testing.T) {
	channels := []m{
		{"type": 1, "channelType": "GR", "networkId": 1, "serviceId": 11, "name": "sub"},
		{"type": 1, "channelType": "GR", "networkId": 1, "serviceId": 10, "name": "main", "region": m{"id": "kanto", "name": "関東", "order": 8}},
		{"type": 192, "channelType": "GR", "networkId": 2, "serviceId": 20, "name": "data"},
		{"type": 1, "channelType": "BS", "networkId": 4, "serviceId": 141, "name": "a"},
		{"type": 1, "channelType": "BS", "networkId": 4, "serviceId": 142, "name": "b"},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { json.NewEncoder(w).Encode(channels) }))
	defer server.Close()
	dir := t.TempDir()
	if n, err := stations.Export(context.Background(), dir, []string{server.URL, server.URL}); n != 3 || err != nil {
		t.Fatal(n, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "stations.json"))
	if err != nil || strings.Contains(string(data), "sub") || !strings.Contains(string(data), `"region_id": "kanto"`) {
		t.Fatal(string(data), err)
	}
}

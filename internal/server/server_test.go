package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/config"
	"github.com/stuayu/syobocal-mirror/internal/server"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

var dist = fstest.MapFS{
	"index.html":      {Data: []byte(`<!DOCTYPE html><head><title>番組暦</title></head><noscript></noscript><div id="root" data-default-area="__DEFAULT_AREA__"></div>`)},
	"sw.js":           {Data: []byte(`const VERSION = '__VERSION__'; const ASSETS = "__ASSETS__";`)},
	"assets/app-a.js": {Data: []byte("x")},
}

type app struct {
	t       *testing.T
	handler http.Handler
	pool    *pgxpool.Pool
}

func start(t *testing.T, cfg config.Config) app {
	t.Helper()
	pool := testutil.DB(t)
	testutil.Load(t, pool)
	handler, err := server.New(cfg, pool, dist)
	if err != nil {
		t.Fatal(err)
	}
	return app{t, handler, pool}
}

func (a app) get(path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return w
}

func (a app) expect(path string, status int) *httptest.ResponseRecorder {
	a.t.Helper()
	w := a.get(path)
	if w.Code != status {
		a.t.Fatalf("%s: %d %s", path, w.Code, w.Body)
	}
	return w
}

// data は JSON の list の各要素の key を返す。
func (a app) data(path, list, key string) []any {
	a.t.Helper()
	var body map[string][]map[string]any
	var all map[string]json.RawMessage
	if err := json.Unmarshal(a.expect(path, 200).Body.Bytes(), &all); err != nil {
		a.t.Fatal(err)
	}
	body = map[string][]map[string]any{}
	var items []map[string]any
	if err := json.Unmarshal(all[list], &items); err != nil {
		a.t.Fatal(err)
	}
	body[list] = items
	var values []any
	for _, item := range body[list] {
		values = append(values, item[key])
	}
	return values
}

var paths = []string{"/", "/week/2004-05-15", "/week/2004-05-15/time", "/schedule/2004-05-15", "/schedule/2004-05-15/list", "/schedule/2004-05-15/groups/6/list",
	"/titles", "/titles/1", "/titles/season/2003/1", "/channels", "/channels/1/2004-05-15", "/about",
	"/api/v1/index.json", "/api/v1/meta.json", "/api/v1/titles.json", "/api/v1/titles/1.json", "/api/v1/titles/1/programs.json", "/api/v1/channels.json",
	"/api/v1/days/2004-05-15.json", "/api/v1/channels/20/days/2004-05-15.json", "/api/v1/stations.json", "/api/v1/master.json", "/api/v1/titles/chunks.json",
	"/api/v1/titles/chunks/0.json", "/api/v1/titles/chunks/0/details.json", "/api/v1/seasons.json", "/api/v1/weeks/2004-05-10.json", "/api/v1/channels/20/weeks/2004-05-10.json",
	"/api/v1/updates/2004-05-15.json", "/ui/titles.json?q=%E9%AD%94", "/ui/areas/kanto/days/2004-05-15.json", "/db.php?Command=ProgLookup&TID=1"}

func TestRepeatedRequestsDoNotReachTheDatabase(t *testing.T) {
	a := start(t, config.Config{ShowLogos: true})
	first := map[string]*httptest.ResponseRecorder{}
	for _, path := range paths {
		w := a.expect(path, 200)
		if !strings.Contains(w.Header().Get("Cloudflare-CDN-Cache-Control"), "stale-if-error=604800") || strings.Contains(w.Header().Get("Cache-Control"), "s-maxage") || w.Header().Get("Set-Cookie") != "" || (w.Header().Get("X-Robots-Tag") == "noindex") != (strings.HasPrefix(path, "/api/") || strings.HasPrefix(path, "/db") || strings.HasPrefix(path, "/ui/")) {
			t.Fatal(path, w.Header())
		}
		first[path] = w
	}
	a.pool.Close()
	for _, path := range paths {
		if w := a.expect(path, 200); w.Body.String() != first[path].Body.String() {
			t.Fatal(path, "changed")
		}
		if w := a.get(path, "If-None-Match", first[path].Header().Get("ETag")); w.Code != http.StatusNotModified {
			t.Fatal(path, w.Code)
		}
	}
	// 余分な引数があっても、DB に触らずに応える。
	a.expect("/db.php?Command=ProgLookup&TID=1&_=123", 200)
	if w := a.expect("/api/v1/titles.json?_=123", http.StatusMovedPermanently); w.Header().Get("Location") != "/api/v1/titles.json" {
		t.Fatal(w.Header())
	}
}

func TestCompatKeepsTheShapeAndRefusesBadInput(t *testing.T) {
	a := start(t, config.Config{})
	for query, want := range map[string]string{
		"Command=ProgLookup&TID=1&Count=1":                         "<Count>1</Count>",
		"Command=ProgLookup&Range=20040520_000000-20040530_000000": "<PID>15791</PID>",
		"Command=ProgLookup&StTime=-20040520_000000":               "<PID>15014</PID>",
		"Command=TitleLookup&Title=%E9%AD%94%E6%B3%95":             "<Code>200</Code>",
		"Command=TitleLookup&TID=999999":                           "<Code>404</Code>",
	} {
		if body := a.expect("/db.php?"+query, 200).Body.String(); !strings.Contains(body, want) {
			t.Error(query, body)
		}
	}
	if body := a.expect("/db.php?Command=TitleLookup&TID=*", 200).Body.String(); strings.Contains(body, "<Title>") {
		t.Error("TID=* must list only TID")
	}
	for _, query := range []string{"", "Command=Nope", "Command=TitleLookup", "Command=ProgLookup&TID=1;drop", "Command=ProgLookup&TID=%zz",
		"Command=ProgLookup&Range=20040101_000000-", "Command=ProgLookup&StTime=20049999_000000-", "Command=ChLookup&Fields=password", "Command[]=ChLookup"} {
		w := a.expect("/db.php?"+query, 200)
		if !strings.Contains(w.Body.String(), "<Code>400</Code>") || w.Header().Get("Cache-Control") != "no-store" {
			t.Error(query, w.Body)
		}
	}
}

func TestChunksSeasonsWeeksAreasAndUpdates(t *testing.T) {
	a := start(t, config.Config{})
	testutil.Exec(t, a.pool, "INSERT INTO channel_groups (ch_gid, name) VALUES (900, 'ラジオ 試験')")
	testutil.Exec(t, a.pool, `INSERT INTO channels (ch_id, name, ch_gid) SELECT ch_id, '試験局', 900 FROM programs WHERE pid = 15014
		ON CONFLICT (ch_id) DO UPDATE SET ch_gid = 900`)
	testutil.Exec(t, a.pool, "UPDATE programs SET deleted = 1 WHERE pid = 15014")
	date := func(expr, from string) string {
		return testutil.Value[string](t, a.pool, "SELECT to_char("+expr+", 'YYYY-MM-DD') FROM "+from)
	}
	air := "st_time + interval '4 hours'"
	broadcast := date(air, "programs WHERE pid = 15014")
	updated := date("last_update + interval '9 hours'", "programs WHERE pid = 15014")
	if !slices.Contains(a.data("/api/v1/titles/chunks/0.json", "titles", "tid"), any(float64(1))) {
		t.Error("chunk")
	}
	redirect := a.expect("/api/v1/weeks/2004-05-15.json", http.StatusMovedPermanently)
	if redirect.Header().Get("Location") != "/api/v1/weeks/2004-05-10.json" {
		t.Error(redirect.Header())
	}
	a.expect("/api/v1/areas/radio/days/"+broadcast+".json", 200)
	i := slices.Index(a.data("/api/v1/updates/"+updated+".json", "programs", "pid"), any(float64(15014)))
	if i < 0 || a.data("/api/v1/updates/"+updated+".json", "programs", "deleted")[i] != true {
		t.Error("deleted program is not reported")
	}
	if w := a.expect("/api/v1/titles/1.json", 200); w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("CORS")
	}
	if w := a.expect("/ui/areas/radio/days/2004-05-15.json", 200); w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("slots must not be shared across origins")
	}
	for _, path := range []string{"/api/v1/titles/999.json", "/api/v1/days/2004-13-01.json", "/api/v1/nope", "/api/v1/titles/chunks/99.json", "/api/v1/titles/chunks/99/details.json",
		"/api/v1/seasons/1951/1.json", "/api/v1/areas/nowhere/days/2004-05-15.json", "/schedule/2004-13-40", "/nope"} {
		a.expect(path, 404)
	}
}

func TestContentKeepsItsETagAcrossSyncs(t *testing.T) {
	a := start(t, config.Config{})
	tag := a.expect("/api/v1/titles/1.json", 200).Header().Get("ETag")
	testutil.Exec(t, a.pool, "UPDATE sync_states SET value = '1772323200' WHERE key = 'data_time'")
	handler, err := server.New(config.Config{}, a.pool, dist)
	if err != nil {
		t.Fatal(err)
	}
	a.handler = handler
	if w := a.get("/api/v1/titles/1.json", "If-None-Match", tag); w.Code != http.StatusNotModified {
		t.Fatal(w.Code)
	}
}

func TestShellWorkerHeadersAndRateLimit(t *testing.T) {
	a := start(t, config.Config{DefaultArea: `"><script>`, RateLimit: 3, TrustCF: true})
	body := a.expect("/", 200).Body.String()
	if strings.Contains(body, "<script>") || strings.Contains(body, "__DEFAULT_AREA__") {
		t.Error(body)
	}
	if w := a.expect("/sw.js", 200); w.Header().Get("Cache-Control") != "no-cache" || !strings.Contains(w.Body.String(), "/assets/app-a.js") {
		t.Error(w.Body)
	}
	if w := a.expect("/robots.txt", 200); !strings.Contains(w.Body.String(), "Disallow: /db\n") || strings.Contains(w.Body.String(), "Sitemap") {
		t.Error(w.Body)
	}
	limited := a.get("/about")
	if limited.Code != http.StatusTooManyRequests || limited.Header().Get("Retry-After") != "60" {
		t.Error(limited.Code, limited.Header())
	}
	if w := a.get("/about", "CF-Connecting-IP", "203.0.113.9"); w.Code != 200 {
		t.Error(w.Code)
	}
	a.expect("/up", 200)
	a.expect("/assets/app-a.js", 200)
}

func TestLogosAreServedByContentHashAndCanBeTurnedOff(t *testing.T) {
	a := start(t, config.Config{ShowLogos: true})
	digest := "0123456789abcdef0123"
	testutil.Exec(t, a.pool, "INSERT INTO stations (network_id, service_id, kind, name, ch_id, logo, logo_digest) VALUES (1, 2, 'BS', 'x', 19, $1, $2)",
		[]byte("\x89PNG logo"), digest)
	w := a.expect("/logos/"+digest+".png", 200)
	if !strings.Contains(w.Header().Get("Cache-Control"), "immutable") || w.Body.String() != "\x89PNG logo" {
		t.Error(w.Header())
	}
	a.expect("/logos/ffffffffffffffffffff.png", 404)
	off, err := server.New(config.Config{}, a.pool, dist)
	if err != nil {
		t.Fatal(err)
	}
	a.handler = off
	a.expect("/logos/"+digest+".png", 404)
	if body := a.expect("/api/v1/master.json", 200).Body.String(); strings.Contains(body, "/logos/") {
		t.Error(body)
	}
}

// 期間の索引のために足した条件が、Range の結果を変えないこと。
func TestRangeKeepsItsBoundaries(t *testing.T) {
	a := start(t, config.Config{})
	testutil.Exec(t, a.pool, `INSERT INTO programs (pid, tid, ch_id, st_time, ed_time) VALUES
		(1, 1, 1, '2030-01-01 00:00', '2030-01-01 00:00'), (2, 1, 1, '2030-01-02 00:00', '2030-01-02 00:00'),
		(3, 1, 1, '2029-12-31 23:30', '2030-01-01 00:00'), (4, 1, 1, '2030-01-02 00:00', '2030-01-02 00:30'),
		(5, 1, 1, '2030-01-01 12:00', '2030-01-01 11:00'), (6, 1, 1, '2029-01-01', '2031-01-01')`)
	// 上の時刻は日本時間のつもりで書いたので、保存する UTC に直す。
	testutil.Exec(t, a.pool, "UPDATE programs SET st_time = st_time - interval '9 hours', ed_time = ed_time - interval '9 hours' WHERE pid <= 6")
	for period, want := range map[string]string{
		"20300101_000000-20300102_000000": "6,5",
		"20300102_000000-20300101_000000": "6",
		"20300101_000000-20300101_000000": "6",
	} {
		body := a.expect("/db.php?Command=ProgLookup&Range="+period, 200).Body.String()
		var got []string
		for _, m := range regexp.MustCompile(`<PID>(\d+)</PID>`).FindAllStringSubmatch(body, -1) {
			got = append(got, m[1])
		}
		if strings.Join(got, ",") != want {
			t.Error(period, got)
		}
	}
}

func TestListsCarryWhatClientsSearchAndMapWith(t *testing.T) {
	a := start(t, config.Config{})
	if body := a.expect("/api/v1/titles.json", 200).Body.String(); !strings.Contains(body, `"short_title"`) ||
		!strings.Contains(body, `"yomi"`) || !strings.Contains(body, `"first_year"`) {
		t.Fatal(body)
	}
	if body := a.expect("/api/v1/stations.json", 200).Body.String(); strings.Contains(body, `"network_id"`) &&
		!strings.Contains(body, `"recent_broadcasts"`) {
		t.Fatal(body)
	}
}

// 番組表と Annict が別の作品を指していても、同じ局の同じ時刻は 1 件にする。作品は Annict、時刻は番組表。
func TestAreaSlotsMergeTheSameBroadcast(t *testing.T) {
	a := start(t, config.Config{})
	testutil.Exec(t, a.pool, "INSERT INTO titles (tid, title) VALUES (900001, '作品'), (900002, '作品(第2期)')")
	testutil.Exec(t, a.pool, "INSERT INTO stations (network_id, service_id, kind, name, region_id) VALUES (1, 2, 'GR', '局', 'fukushima')")
	testutil.Exec(t, a.pool, "INSERT INTO epg_slots (tid, network_id, service_id, st_time, ed_time) VALUES (900001, 1, 2, '2030-01-01 08:02', '2030-01-01 08:30')")
	testutil.Exec(t, a.pool, "INSERT INTO annict_slots (tid, network_id, service_id, st_time) VALUES (900002, 1, 2, '2030-01-01 08:00')")
	got := a.data("/ui/areas/fukushima/days/2030-01-01.json", "programs", "tid")
	at := a.data("/ui/areas/fukushima/days/2030-01-01.json", "programs", "start")
	if len(got) != 1 || got[0] != float64(900002) || at[0] != "2030-01-01T17:02:00+09:00" {
		t.Error(got, at)
	}
	all := a.expect("/ui/areas/all/days/2030-01-01.json", 200).Body.String()
	if !strings.Contains(all, `"known_areas":{"900002":["fukushima"]}`) || !strings.Contains(all, `"known_tids":[]`) {
		t.Error(all)
	}
}

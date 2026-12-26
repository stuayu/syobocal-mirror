package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/config"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/jst"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

type server struct {
	cfg   config.Config
	pool  *pgxpool.Pool
	q     *db.Queries
	cache *cache
	dist  fs.FS

	mu     sync.Mutex
	at     time.Time
	stamp  int64
	shell  []byte
	worker []byte
}

// New は全ての経路を持つ handler を返す。limit が 0 以下なら制限しない。
func New(cfg config.Config, pool *pgxpool.Pool, dist fs.FS) (http.Handler, error) {
	s := &server{cfg: cfg, pool: pool, q: db.New(pool), cache: newCache(128 << 20), dist: dist}
	if err := s.loadShell(); err != nil {
		return nil, err
	}
	r := chi.NewRouter()
	r.Use(middleware.Recoverer, middleware.GetHead, security)
	if cfg.RateLimit > 0 {
		r.Use(s.rateLimit())
	}
	r.Get("/up", s.up)
	r.Get("/robots.txt", s.robots)
	r.Get("/sitemap.xml", s.sitemap)
	r.Get("/sw.js", s.serviceWorker)
	r.Get("/assets/*", s.asset)
	r.Get("/logos/{file}", s.logo)
	r.Get("/db.php", s.compat)
	r.Get("/db", s.compat)
	r.Route("/api/v1", s.apiRoutes)
	r.Get("/ui/titles.json", s.searchTitles)
	r.Get("/ui/areas/{area}/days/{date}.json", s.areaSlots)
	r.NotFound(s.page)
	return r, nil
}

// security は Cookie を使わない前提のヘッダを付ける。
func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// cloudflareinsights は Cloudflare Web Analytics の計測タグと送信先。
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' https://static.cloudflareinsights.com; "+
			"connect-src 'self' https://cloudflareinsights.com; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		// データの応答は検索結果に載せない。画面は HTML の側で決める。
		for _, prefix := range []string{"/api/", "/db", "/ui/", "/up"} {
			if strings.HasPrefix(r.URL.Path, prefix) {
				h.Set("X-Robots-Tag", "noindex")
			}
		}
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

// rateLimit は接続元ごとの制限。CF-Connecting-IP は、外から直接つながらない構成のときだけ信用する。
func (s *server) rateLimit() func(http.Handler) http.Handler {
	limiter := httprate.Limit(s.cfg.RateLimit, time.Minute, httprate.WithKeyFuncs(func(r *http.Request) (string, error) {
		if s.cfg.TrustCF {
			if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
				return ip, nil
			}
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		return host, err
	}), httprate.WithLimitHandler(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
	}))
	return func(next http.Handler) http.Handler {
		limited := limiter(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/up" || strings.HasPrefix(r.URL.Path, "/assets/") || strings.HasPrefix(r.URL.Path, "/logos/") {
				next.ServeHTTP(w, r)
				return
			}
			limited.ServeHTTP(w, r)
		})
	}
}

// dataTime はデータが変わった時刻 (10 秒だけ覚える)。キャッシュの鍵に含める。
func (s *server) dataTime(ctx context.Context) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.at) > 10*time.Second {
		value, err := syobocal.State(ctx, s.q, "data_time")
		if err == nil {
			s.stamp, _ = strconv.ParseInt(value, 10, 64)
			s.at = time.Now()
		}
	}
	return s.stamp
}

func (s *server) updatedAt(ctx context.Context) *string {
	stamp := s.dataTime(ctx)
	if stamp == 0 {
		return nil
	}
	v := jst.ISO(time.Unix(stamp, 0))
	return &v
}

// Cloudflare は s-maxage があると stale-if-error を無視するので、エッジ向けは専用のヘッダで指定する。
const edgeHeader = "Cloudflare-CDN-Cache-Control"

// keepStale は自宅サーバが止まっている間、エッジが古い内容を返してよい期間。
const keepStale = 7 * 24 * time.Hour

func cacheControl(w http.ResponseWriter, maxAge, shared time.Duration) {
	w.Header().Set("Cache-Control", fmt.Sprintf("public, max-age=%d, stale-while-revalidate=%d, stale-if-error=86400",
		int(maxAge.Seconds()), int(shared.Seconds())))
	w.Header().Set(edgeHeader, fmt.Sprintf("public, max-age=%d, stale-while-revalidate=%d, stale-if-error=%d",
		int(shared.Seconds()), int(shared.Seconds()), int(keepStale.Seconds())))
}

// missing は「無い」という応答。作られたらすぐ見えるよう、短くだけ持たせる。
func missing(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "public, max-age=0")
	w.Header().Set(edgeHeader, "public, max-age=60")
}

// moved は正規の URL への転送を長く持たせる。
func moved(w http.ResponseWriter) { cacheControl(w, 24*time.Hour, 24*time.Hour) }

// write は内容から作った ETag を付けて返す。同じ内容なら 304。
func write(w http.ResponseWriter, r *http.Request, contentType string, status int, body []byte) {
	sum := sha256.Sum256(body)
	tag := `W/"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", tag)
	w.Header().Set("Content-Type", contentType)
	for _, candidate := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimPrefix(strings.TrimSpace(candidate), "W/") == strings.TrimPrefix(tag, "W/") {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.WriteHeader(status)
	w.Write(body)
}

func (s *server) fail(w http.ResponseWriter, err error) {
	slog.Error("request failed", "error", err)
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "Internal Server Error", http.StatusInternalServerError)
}

func notFoundJSON(w http.ResponseWriter) {
	missing(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	w.Write([]byte(`{"error":"not found"}`))
}

// json は make の結果をプロセス内に覚えて返す。nil なら 404。
func (s *server) json(w http.ResponseWriter, r *http.Request, maxAge, shared time.Duration, key string, make func(context.Context) (any, error)) {
	ctx := context.WithoutCancel(r.Context())
	res, err := s.cache.fetch(fmt.Sprintf("%d %s", s.dataTime(ctx), key), min(shared, time.Hour), func() (response, error) {
		value, err := make(ctx)
		if err != nil || value == nil {
			return response{status: http.StatusNotFound}, err
		}
		body, err := json.Marshal(value)
		return response{http.StatusOK, body}, err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if res.status != http.StatusOK {
		notFoundJSON(w)
		return
	}
	cacheControl(w, maxAge, shared)
	write(w, r, "application/json; charset=utf-8", http.StatusOK, res.body)
}

func (s *server) up(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if err := s.pool.Ping(r.Context()); err != nil {
		s.fail(w, err)
		return
	}
	fmt.Fprint(w, "ok")
}

func (s *server) logo(w http.ResponseWriter, r *http.Request) {
	digest, ok := strings.CutSuffix(chi.URLParam(r, "file"), ".png")
	if !ok || !s.cfg.ShowLogos || len(digest) != 20 || strings.Trim(digest, "0123456789abcdef") != "" {
		s.notFoundPage(w, r)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	res, err := s.cache.fetch("logo "+digest, 24*time.Hour, func() (response, error) {
		logos, err := s.pool.Query(ctx, "SELECT logo FROM stations WHERE logo_digest = $1 UNION ALL SELECT logo FROM channel_logos WHERE logo_digest = $1 LIMIT 1", digest)
		if err != nil {
			return response{}, err
		}
		defer logos.Close()
		var data []byte
		if logos.Next() {
			err = logos.Scan(&data)
		}
		return response{http.StatusOK, data}, err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	if len(res.body) == 0 {
		s.notFoundPage(w, r)
		return
	}
	// URL が内容のハッシュなので、期限なしでキャッシュできる。
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Disposition", "inline")
	write(w, r, "image/png", http.StatusOK, res.body)
}

func (s *server) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if info, err := fs.Stat(s.dist, name); err != nil || info.IsDir() {
		s.notFoundPage(w, r)
		return
	}
	// ファイル名に内容のハッシュが入る (Vite)。
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFileFS(w, r, s.dist, name)
}

func (s *server) loadShell() error {
	index, err := fs.ReadFile(s.dist, "index.html")
	if err != nil {
		return fmt.Errorf("web/dist がありません (npm run build): %w", err)
	}
	s.shell = []byte(strings.ReplaceAll(string(index), "__DEFAULT_AREA__", html.EscapeString(s.cfg.DefaultArea)))
	if source, err := fs.ReadFile(s.dist, "sw.js"); err == nil {
		sum := sha256.Sum256(s.shell)
		var assets []string
		entries, err := fs.ReadDir(s.dist, "assets")
		if err != nil {
			return err
		}
		for _, e := range entries {
			assets = append(assets, "/assets/"+e.Name())
		}
		list, err := json.Marshal(assets)
		if err != nil {
			return err
		}
		s.worker = []byte(strings.NewReplacer("__VERSION__", hex.EncodeToString(sum[:6]), `"__ASSETS__"`, string(list)).Replace(string(source)))
	}
	return nil
}

func (s *server) serviceWorker(w http.ResponseWriter, r *http.Request) {
	if s.worker == nil {
		s.notFoundPage(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	write(w, r, "text/javascript; charset=utf-8", http.StatusOK, s.worker)
}

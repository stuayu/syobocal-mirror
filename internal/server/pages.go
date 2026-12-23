package server

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/jst"
)

// 画面の URL。HTML は検索向けの情報だけが違い、表示はブラウザ側で行う。
var (
	schedulePage = regexp.MustCompile(`^/(?:week/(\d{4}-\d\d-\d\d)(?:/areas/[a-z_]{2,30})?(?:/time)?|` +
		`schedule/(\d{4}-\d\d-\d\d)(?:/areas/[a-z_]{2,30}|/groups/\d+)?(?:/list)?|channels/\d+/(\d{4}-\d\d-\d\d))?$`)
	otherPage = regexp.MustCompile(`^/(?:titles(?:/\d+|/season/\d{4}/[1-4])?|channels|about)$`)
)

func validPage(path string) bool {
	if otherPage.MatchString(path) {
		return true
	}
	m := schedulePage.FindStringSubmatch(path)
	if m == nil {
		return false
	}
	for _, date := range m[1:] {
		if _, ok := jst.ParseDate(date); date != "" && !ok {
			return false
		}
	}
	return true
}

func (s *server) page(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if !validPage(r.URL.Path) {
		s.notFoundPage(w, r)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	res, err := s.cache.fetch(fmt.Sprintf("%d page %s", s.dataTime(ctx), r.URL.Path), time.Hour, func() (response, error) {
		m, found, err := s.pageMeta(ctx, r.URL.Path)
		if err != nil || !found {
			return response{status: http.StatusNotFound}, err
		}
		return response{http.StatusOK, s.render(r.URL.Path, m)}, nil
	})
	// DB が使えないときはエラーにして、エッジに保存してある内容を返させる。
	if err != nil {
		s.fail(w, err)
		return
	}
	if res.status != http.StatusOK {
		s.notFoundPage(w, r)
		return
	}
	cacheControl(w, 5*time.Minute, 5*time.Minute)
	write(w, r, "text/html; charset=utf-8", http.StatusOK, res.body)
}

func (s *server) notFoundPage(w http.ResponseWriter, r *http.Request) {
	missing(w)
	write(w, r, "text/html; charset=utf-8", http.StatusNotFound, s.render(r.URL.Path, meta{title: "ページがありません", description: siteSummary}))
}

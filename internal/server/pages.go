package server

import (
	"net/http"
	"regexp"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/jst"
)

// 画面の URL。どれも同じ中身の HTML を返し、表示はブラウザ側で行う。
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
	cacheControl(w, 5*time.Minute, 5*time.Minute)
	write(w, r, "text/html; charset=utf-8", http.StatusOK, s.shell)
}

func (s *server) notFoundPage(w http.ResponseWriter, r *http.Request) {
	missing(w)
	write(w, r, "text/html; charset=utf-8", http.StatusNotFound, s.shell)
}

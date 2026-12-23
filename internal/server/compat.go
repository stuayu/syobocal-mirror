package server

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

func (s *server) compat(w http.ResponseWriter, r *http.Request) {
	// 知らない引数はキャッシュの鍵に含めない (?_=123 で DB まで届かせない)。
	// 解析できない組を黙って捨てると条件が消えて全件になるので、要求ごと断る。";" は値の一部として扱う。
	all, err := url.ParseQuery(strings.ReplaceAll(r.URL.RawQuery, ";", "%3B"))
	if err != nil {
		all = url.Values{"Command": {"invalid query"}}
	}
	query := url.Values{}
	for name, values := range all {
		if slices.Contains(syobocal.Params, name) {
			query[name] = values
		}
	}
	shared := time.Hour
	if query.Get("Command") == "ProgLookup" {
		shared = 5 * time.Minute
	}
	ctx := context.WithoutCancel(r.Context())
	res, err := s.cache.fetch(fmt.Sprintf("%d db %s", s.dataTime(ctx), query.Encode()), 5*time.Minute, func() (response, error) {
		code, body, err := syobocal.Compat(ctx, s.q, query)
		return response{code, []byte(body)}, err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	const xmlType = "application/xml; charset=utf-8"
	// 本家と同じく HTTP は 200 で、結果は XML の Code に入る。
	if res.status == 400 {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", xmlType)
		w.Write(res.body)
		return
	}
	cacheControl(w, time.Minute, shared)
	write(w, r, xmlType, http.StatusOK, res.body)
}

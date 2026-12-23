package server

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	siteName     = "番組暦"
	siteSummary  = "テレビ・ラジオ・ネット配信の放送予定と、作品のサブタイトル・放送局を調べられる番組表。しょぼいカレンダーの非公式ミラー。"
	titleElement = "<title>番組暦</title>"
	noscript     = "<noscript>"
)

var seasonNames = [...]string{"冬", "春", "夏", "秋"}

// meta は、検索エンジンと共有先に見せる画面ごとの情報。
type meta struct {
	title, description string
	index              bool
	data               map[string]any // JSON-LD
}

// pageMeta は画面の情報を返す。作品が無ければ found は false。
func (s *server) pageMeta(ctx context.Context, path string) (m meta, found bool, err error) {
	m = meta{description: siteSummary, index: true}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case path == "/":
		m.data = map[string]any{"@context": "https://schema.org", "@type": "WebSite", "name": siteName, "description": siteSummary}
		if s.cfg.SiteURL != "" {
			m.data["url"] = s.cfg.SiteURL + "/"
		}
	case path == "/titles":
		m.title, m.description = "作品一覧", "放送された作品をタイトルや放送年から探せます。"
	case path == "/channels":
		m.title, m.description = "放送局一覧", "地上波・BS・CS・ネット・ラジオの放送局と、いま放送中の番組。"
	case path == "/about":
		m.title = "このサイトについて"
	case len(parts) == 4 && parts[0] == "titles" && parts[1] == "season":
		season, _ := strconv.Atoi(parts[3])
		m.title = parts[2] + "年" + seasonNames[season-1] + "の作品"
		m.description = m.title + "の一覧。放送予定とサブタイトルを確認できます。"
	case len(parts) == 2 && parts[0] == "titles":
		tid, convErr := strconv.ParseInt(parts[1], 10, 32)
		if convErr != nil {
			return m, false, nil
		}
		t, queryErr := s.q.GetTitle(ctx, int32(tid))
		if errors.Is(queryErr, pgx.ErrNoRows) {
			return m, false, nil
		}
		if queryErr != nil {
			return m, false, queryErr
		}
		m.title = t.Title
		started := ""
		if t.FirstYear != nil {
			started = fmt.Sprintf(" %d年", *t.FirstYear)
			if t.FirstMonth != nil {
				started += fmt.Sprintf("%d月", *t.FirstMonth)
			}
			started += "開始。"
		}
		m.description = "「" + m.title + "」の放送予定・放送局・サブタイトル一覧。" + started
		m.data = map[string]any{"@context": "https://schema.org", "@type": "CreativeWork", "name": m.title, "description": m.description}
		if t.TitleEn != "" {
			m.data["alternateName"] = t.TitleEn
		}
	default:
		// 日付ごとの放送表は際限なく作れるので、検索結果には載せずリンクだけ辿らせる。
		m.title, m.index = "放送表", false
	}
	return m, true, nil
}

// render は共通の HTML に画面ごとの情報を差し込む。
func (s *server) render(path string, m meta) []byte {
	title := siteName
	if m.title != "" {
		title = m.title + " | " + siteName
	}
	if utf8.RuneCountInString(m.description) > 160 {
		m.description = string([]rune(m.description)[:159]) + "…"
	}
	e := html.EscapeString
	var head strings.Builder
	fmt.Fprintf(&head, "<title>%s</title>\n  <meta name=\"description\" content=\"%s\">", e(title), e(m.description))
	if !m.index {
		head.WriteString("\n  <meta name=\"robots\" content=\"noindex, follow\">")
	}
	fmt.Fprintf(&head, "\n  <meta property=\"og:type\" content=\"website\">\n  <meta property=\"og:site_name\" content=\"%s\">\n  <meta property=\"og:title\" content=\"%s\">\n  <meta property=\"og:description\" content=\"%s\">\n  <meta name=\"twitter:card\" content=\"summary\">",
		siteName, e(title), e(m.description))
	if s.cfg.SiteURL != "" && m.index {
		url := e(s.cfg.SiteURL + path)
		fmt.Fprintf(&head, "\n  <link rel=\"canonical\" href=\"%s\">\n  <meta property=\"og:url\" content=\"%s\">", url, url)
	}
	if m.data != nil {
		// json.Marshal は < > & を逃がすので、script の中に置ける。
		if body, err := json.Marshal(m.data); err == nil {
			fmt.Fprintf(&head, "\n  <script type=\"application/ld+json\">%s</script>", body)
		}
	}
	page := strings.Replace(string(s.shell), titleElement, head.String(), 1)
	// JavaScript を動かさない巡回にも、見出しと説明は読めるようにする。
	text := fmt.Sprintf("<noscript><h1>%s</h1><p>%s</p><p><a href=\"/titles\">作品一覧</a> <a href=\"/channels\">放送局一覧</a></p></noscript>\n  <noscript>",
		e(title), e(m.description))
	return []byte(strings.Replace(page, noscript, text, 1))
}

func (s *server) robots(w http.ResponseWriter, r *http.Request) {
	// 画面の描画に要る /api/v1 と /ui は読ませる (結果には X-Robots-Tag で載せない)。
	body := "User-agent: *\nDisallow: /db\n"
	if s.cfg.SiteURL != "" {
		body += "Sitemap: " + s.cfg.SiteURL + "/sitemap.xml\n"
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	write(w, r, "text/plain; charset=utf-8", http.StatusOK, []byte(body))
}

type sitemapURL struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod,omitempty"`
}

func (s *server) sitemap(w http.ResponseWriter, r *http.Request) {
	if s.cfg.SiteURL == "" {
		s.notFoundPage(w, r)
		return
	}
	ctx := context.WithoutCancel(r.Context())
	res, err := s.cache.fetch(fmt.Sprintf("%d sitemap", s.dataTime(ctx)), time.Hour, func() (response, error) {
		titles, err := s.q.TitleIndex(ctx)
		if err != nil {
			return response{}, err
		}
		seasons, err := s.q.Seasons(ctx)
		if err != nil {
			return response{}, err
		}
		var urls []sitemapURL
		add := func(path, modified string) {
			// 1 つのサイトマップに書けるのは 5 万件まで。
			if len(urls) < 50000 {
				urls = append(urls, sitemapURL{s.cfg.SiteURL + path, modified})
			}
		}
		for _, path := range []string{"/", "/titles", "/channels", "/about"} {
			add(path, "")
		}
		for _, v := range seasons {
			add(fmt.Sprintf("/titles/season/%d/%d", v.Year, v.Season), "")
		}
		for _, t := range titles {
			modified := ""
			if t.LastUpdate != nil {
				modified = t.LastUpdate.Format("2006-01-02")
			}
			add(fmt.Sprintf("/titles/%d", t.Tid), modified)
		}
		body, err := xml.Marshal(struct {
			XMLName xml.Name     `xml:"http://www.sitemaps.org/schemas/sitemap/0.9 urlset"`
			URLs    []sitemapURL `xml:"url"`
		}{URLs: urls})
		return response{http.StatusOK, append([]byte(xml.Header), body...)}, err
	})
	if err != nil {
		s.fail(w, err)
		return
	}
	cacheControl(w, time.Hour, 6*time.Hour)
	write(w, r, "application/xml; charset=utf-8", http.StatusOK, res.body)
}

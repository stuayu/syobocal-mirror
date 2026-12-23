package server_test

import (
	"strings"
	"testing"

	"github.com/stuayu/syobocal-mirror/internal/config"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

func TestPagesAreDescribedForSearchEngines(t *testing.T) {
	a := start(t, config.Config{SiteURL: "https://example.com"})
	testutil.Exec(t, a.pool, `UPDATE titles SET title = '<b>"x"&</b>' WHERE tid = 1`)
	body := a.expect("/titles/1", 200).Body.String()
	for _, want := range []string{"<title>&lt;b&gt;&#34;x&#34;&amp;&lt;/b&gt; | 番組暦</title>", `<link rel="canonical" href="https://example.com/titles/1">`,
		`"@type":"CreativeWork"`, `name="description"`} {
		if !strings.Contains(body, want) {
			t.Error(want, body)
		}
	}
	if strings.Contains(body, "<b>") || strings.Contains(body, "noindex") {
		t.Error(body)
	}
	if body := a.expect("/schedule/2004-05-15", 200).Body.String(); !strings.Contains(body, "noindex, follow") || strings.Contains(body, "canonical") {
		t.Error(body)
	}
	if body := a.expect("/titles/999999", 404).Body.String(); !strings.Contains(body, "noindex") {
		t.Error(body)
	}
	a.expect("/titles/99999999999", 404)
	sitemap := a.expect("/sitemap.xml", 200).Body.String()
	for _, want := range []string{"<loc>https://example.com/titles/1</loc>", "<loc>https://example.com/channels</loc>", "/titles/season/"} {
		if !strings.Contains(sitemap, want) {
			t.Error(want)
		}
	}
	if !strings.Contains(a.expect("/robots.txt", 200).Body.String(), "Sitemap: https://example.com/sitemap.xml") {
		t.Error("robots")
	}
}

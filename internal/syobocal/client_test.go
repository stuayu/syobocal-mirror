package syobocal_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/stuayu/syobocal-mirror/internal/syobocal"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

type reply struct {
	status     int
	retryAfter string
	body       []byte
}

// client は本家の代わりに、順に replies を返すサーバを使う (最後の 1 件は繰り返す)。
func client(t *testing.T, sleeps *[]time.Duration, requests *int, replies ...reply) *syobocal.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.UserAgent() != "test/1.0" {
			t.Errorf("User-Agent = %q", r.UserAgent())
		}
		*requests++
		next := replies[min(*requests, len(replies))-1]
		if next.retryAfter != "" {
			w.Header().Set("Retry-After", next.retryAfter)
		}
		w.WriteHeader(next.status)
		w.Write(next.body)
	}))
	t.Cleanup(server.Close)
	c, err := syobocal.NewClient("test/1.0", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c.Endpoint = server.URL
	c.Sleep = func(_ context.Context, d time.Duration) error { *sleeps = append(*sleeps, d); return nil }
	return c
}

func TestUserAgentIsRequired(t *testing.T) {
	if _, err := syobocal.NewClient(" ", time.Second); err == nil {
		t.Fatal("no error")
	}
}

func TestRequestsAreSpaced(t *testing.T) {
	var sleeps []time.Duration
	var requests int
	c := client(t, &sleeps, &requests, reply{200, "", testutil.Fixture("ch")})
	for range 2 {
		items, err := c.Lookup(context.Background(), syobocal.Channels, nil)
		if err != nil || len(items) != 2 {
			t.Fatal(len(items), err)
		}
	}
	if len(sleeps) != 1 || sleeps[0] <= 4*time.Second || sleeps[0] > 5*time.Second {
		t.Fatal(sleeps)
	}
}

func TestRetryAfterIsHonoured(t *testing.T) {
	var sleeps []time.Duration
	var requests int
	c := client(t, &sleeps, &requests, reply{429, "77", nil}, reply{200, "", testutil.Fixture("chg")})
	items, err := c.Lookup(context.Background(), syobocal.Groups, nil)
	if err != nil || len(items) == 0 || !slices.Contains(sleeps, 77*time.Second) {
		t.Fatal(len(items), err, sleeps)
	}
}

func TestGivesUpAfterRepeatedServerErrors(t *testing.T) {
	var sleeps []time.Duration
	var requests int
	c := client(t, &sleeps, &requests, reply{503, "", nil})
	if _, err := c.Lookup(context.Background(), syobocal.Groups, nil); err == nil || requests != 5 {
		t.Fatal(requests, err)
	}
}

func TestUnexpectedResponsesAreErrors(t *testing.T) {
	if items, err := syobocal.Parse(syobocal.Titles, testutil.Fixture("nf")); err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
	for _, body := range []string{"<html><body>maintenance</body></html>", "Bad Request",
		"<ChGroupLookupResponse><Result><Code>500</Code></Result></ChGroupLookupResponse>", "<ChGroupLookupResponse></ChGroupLookupResponse>"} {
		if _, err := syobocal.Parse(syobocal.Groups, []byte(body)); err == nil {
			t.Error("no error:", body)
		}
	}
}

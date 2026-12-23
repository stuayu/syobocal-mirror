// Package syobocal は本家 (cal.syoboi.jp) の db.php の取得、取り込み、互換の応答を扱う。
package syobocal

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Endpoint は本家の API。
const Endpoint = "https://cal.syoboi.jp/db.php"

const maxAttempts = 5

// Item は XML の 1 件 (要素名 => 本文)。
type Item map[string]string

// Client は本家を呼ぶ唯一の場所。直列・最小間隔・429 の尊重をここで守る。
type Client struct {
	UserAgent string
	Interval  time.Duration
	Endpoint  string
	HTTP      *http.Client
	// Sleep はテストで差し替える。
	Sleep func(context.Context, time.Duration) error

	mu       sync.Mutex
	finished time.Time
}

// NewClient は User-Agent が無ければ失敗する。間隔は 1 秒未満にできない。
func NewClient(userAgent string, interval time.Duration) (*Client, error) {
	if strings.TrimSpace(userAgent) == "" {
		return nil, errors.New("SYNC_USER_AGENT が未設定です")
	}
	return &Client{
		UserAgent: userAgent, Interval: max(interval, time.Second), Endpoint: Endpoint,
		HTTP: &http.Client{Timeout: 3 * time.Minute}, Sleep: SleepContext,
	}, nil
}

// SleepContext は中断できる sleep。
func SleepContext(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// Lookup は table の形式として検証した項目を返す。
func (c *Client) Lookup(ctx context.Context, table Table, params url.Values) ([]Item, error) {
	query := url.Values{"Command": {table.Command}}
	for k, v := range params {
		query[k] = v
	}
	body, err := c.fetch(ctx, query.Encode())
	if err != nil {
		return nil, err
	}
	return Parse(table, body)
}

func (c *Client) fetch(ctx context.Context, query string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for attempt := 1; ; attempt++ {
		if !c.finished.IsZero() {
			if wait := c.Interval - time.Since(c.finished); wait > 0 {
				if err := c.Sleep(ctx, wait); err != nil {
					return nil, err
				}
			}
		}
		status, retryAfter, body, err := c.request(ctx, query)
		c.finished = time.Now()
		if status == http.StatusOK && err == nil {
			return body, nil
		}
		retryable := status == 0 || err != nil || status == http.StatusTooManyRequests || status >= 500
		if !retryable || attempt >= maxAttempts || ctx.Err() != nil {
			return nil, fmt.Errorf("HTTP %d (%s): %w", status, query, errors.Join(err, ctx.Err(), errors.New("取得に失敗しました")))
		}
		wait := time.Duration(10*(1<<attempt)+rand.IntN(10)) * time.Second
		if status == http.StatusTooManyRequests {
			wait = parseRetryAfter(retryAfter)
		}
		if err := c.Sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (c *Client) request(ctx context.Context, query string) (int, string, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint+"?"+query, nil)
	if err != nil {
		return 0, "", nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	res, err := c.HTTP.Do(req)
	if err != nil {
		return 0, "", nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 256<<20))
	return res.StatusCode, res.Header.Get("Retry-After"), body, err
}

func parseRetryAfter(value string) time.Duration {
	const fallback = 10 * time.Minute
	if n, err := strconv.Atoi(value); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil {
		return max(time.Until(t), time.Minute)
	}
	return fallback
}

type node struct {
	XMLName  xml.Name
	Text     string `xml:",chardata"`
	Children []node `xml:",any"`
}

func (n *node) child(name string) *node {
	for i := range n.Children {
		if n.Children[i].XMLName.Local == name {
			return &n.Children[i]
		}
	}
	return nil
}

// Parse は形式の違う応答 (HTML など) を「0 件」と取り違えない。
func Parse(table Table, body []byte) ([]Item, error) {
	var root node
	if err := xml.Unmarshal(body, &root); err != nil {
		return nil, fmt.Errorf("XML を解析できません (%s)", table.Command)
	}
	if root.XMLName.Local != table.Root {
		return nil, fmt.Errorf("想定外の応答です (%s)", table.Command)
	}
	code := ""
	if result := root.child("Result"); result != nil {
		if c := result.child("Code"); c != nil {
			code = c.Text
		}
	}
	switch code {
	case "404":
		return nil, nil
	case "200", "":
	default:
		return nil, fmt.Errorf("Result/Code %s (%s)", code, table.Command)
	}
	var items []Item
	if list := root.child(table.List); list != nil {
		for _, child := range list.Children {
			if child.XMLName.Local != table.Item {
				continue
			}
			item := Item{}
			for _, field := range child.Children {
				item[field.XMLName.Local] = field.Text
			}
			items = append(items, item)
		}
	}
	if len(items) == 0 && code == "" {
		return nil, fmt.Errorf("Result/Code がありません (%s)", table.Command)
	}
	return items, nil
}

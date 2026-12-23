// Package testutil はテスト用の DB と、本家の実応答のサンプルを用意する。
package testutil

import (
	"context"
	"embed"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/syobocal"
)

//go:embed testdata/*.xml
var testdata embed.FS

// Fixture は本家の応答のサンプル (title, prog, ch, chg, nf)。
func Fixture(name string) []byte {
	body, err := testdata.ReadFile("testdata/" + name + ".xml")
	if err != nil {
		panic(err)
	}
	return body
}

// DB はテストごとに空のデータベースを作る。TEST_DATABASE_URL (作成権限のある接続先) が無ければ飛ばす。
func DB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	base := os.Getenv("TEST_DATABASE_URL")
	if base == "" {
		t.Skip("TEST_DATABASE_URL がありません")
	}
	ctx := context.Background()
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("goyomi_test_%d", rand.Uint64())
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	target.Path = name
	pool, err := db.Open(ctx, target.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Close()
		if _, err := admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Error(err)
		}
		admin.Close(ctx)
	})
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

// Items はサンプルを table の形式で読む。
func Items(t *testing.T, table syobocal.Table, name string) []syobocal.Item {
	t.Helper()
	items, err := syobocal.Parse(table, Fixture(name))
	if err != nil {
		t.Fatal(err)
	}
	return items
}

// Load はサンプルを取り込む。
func Load(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx, q := context.Background(), db.New(pool)
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(syobocal.SaveTitles(ctx, q, Items(t, syobocal.Titles, "title")))
	_, err := syobocal.SavePrograms(ctx, q, Items(t, syobocal.Programs, "prog"))
	must(err)
	must(syobocal.SaveChannels(ctx, q, Items(t, syobocal.Channels, "ch")))
	must(syobocal.SaveGroups(ctx, q, Items(t, syobocal.Groups, "chg")))
	must(syobocal.SetState(ctx, q, "data_time", 1767225600))
}

// Exec は前提を作る SQL を実行する。
func Exec(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// Value は 1 行 1 列を読む。
func Value[T any](t *testing.T, pool *pgxpool.Pool, sql string, args ...any) T {
	t.Helper()
	var v T
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return v
}

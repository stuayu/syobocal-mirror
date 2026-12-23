package db_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stuayu/syobocal-mirror/internal/db"
	"github.com/stuayu/syobocal-mirror/internal/testutil"
)

func TestRolesAreLimited(t *testing.T) {
	admin := testutil.DB(t)
	ctx := context.Background()
	suffix := rand.Uint32()
	roles := []db.Role{{Name: fmt.Sprintf("t_web_%d", suffix), Password: "a'b\\c"}, {Name: fmt.Sprintf("t_sync_%d", suffix), Password: "x", Writer: true}}
	t.Cleanup(func() {
		for _, r := range roles {
			testutil.Exec(t, admin, "DROP OWNED BY "+r.Name)
			testutil.Exec(t, admin, "DROP ROLE "+r.Name)
		}
	})
	for range 2 {
		if err := db.EnsureRoles(ctx, admin, roles); err != nil {
			t.Fatal(err)
		}
	}
	as := func(r db.Role) *pgxpool.Pool {
		cfg := admin.Config()
		cfg.ConnConfig.User, cfg.ConnConfig.Password = r.Name, r.Password
		pool, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		if err := db.Ready(ctx, pool); err != nil {
			t.Fatal(err)
		}
		return pool
	}
	web, sync := as(roles[0]), as(roles[1])
	allowed := func(pool *pgxpool.Pool, sql string, want bool) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); (err == nil) != want {
			t.Errorf("%s: %v", sql, err)
		}
	}
	allowed(web, "SELECT * FROM titles", true)
	allowed(web, "INSERT INTO titles (tid) VALUES (1)", false)
	// 読み取り専用の設定を外しても、権限が無いので書けない。
	allowed(web, "SET default_transaction_read_only = off; DELETE FROM titles", false)
	allowed(web, "CREATE TABLE x (i int)", false)
	allowed(sync, "INSERT INTO annict_slots (tid, network_id, service_id, st_time) VALUES (1, 1, 1, now())", true)
	allowed(sync, "DELETE FROM annict_slots", true)
	allowed(sync, "DELETE FROM goose_db_version", false)
	allowed(sync, "DROP TABLE titles", false)
	allowed(sync, "CREATE TABLE x (i int)", false)
	if got := testutil.Value[string](t, web, "SHOW statement_timeout"); got != "5s" {
		t.Error(got)
	}
}

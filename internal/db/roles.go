package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Role は公開する側のプロセスが使う、権限を絞った DB の利用者。
type Role struct {
	Name, Password string
	// Writer は取り込み用。false は読み取りだけ。
	Writer bool
}

// EnsureRoles は利用者を作り (あれば更新し)、表の権限を与える。管理者の接続で、マイグレーションの後に呼ぶ。
func EnsureRoles(ctx context.Context, pool *pgxpool.Pool, roles []Role) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	// 設定を変えた接続は束に戻さない。
	c := conn.Hijack()
	defer c.Close(ctx)

	exec := func(statements ...string) error {
		for _, sql := range statements {
			if _, err := c.Exec(ctx, sql); err != nil {
				return err
			}
		}
		return nil
	}
	var database string
	if err := c.QueryRow(ctx, "SELECT current_database()").Scan(&database); err != nil {
		return err
	}
	// 失敗した文はパスワードを含むので、サーバのログに残さない。
	if err := exec("SET log_min_error_statement = panic", "REVOKE CREATE ON SCHEMA public FROM PUBLIC",
		"REVOKE TEMPORARY ON DATABASE "+pgx.Identifier{database}.Sanitize()+" FROM PUBLIC"); err != nil {
		return err
	}
	for _, role := range roles {
		if role.Password == "" {
			return fmt.Errorf("%s のパスワードがありません", role.Name)
		}
		name := pgx.Identifier{role.Name}.Sanitize()
		var exists bool
		if err := c.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", role.Name).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if err := exec("CREATE ROLE " + name); err != nil {
				return err
			}
		}
		connections, rights := 20, "SELECT"
		settings := map[string]string{"default_transaction_read_only": "on", "statement_timeout": "5s", "idle_in_transaction_session_timeout": "10s"}
		if role.Writer {
			connections, rights = 10, "SELECT, INSERT, UPDATE, DELETE"
			settings = map[string]string{"statement_timeout": "10min", "idle_in_transaction_session_timeout": "10min"}
		}
		var alter string
		if err := c.QueryRow(ctx, "SELECT format('ALTER ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS CONNECTION LIMIT "+
			strconv.Itoa(connections)+" PASSWORD %L', $1::text, $2::text)", role.Name, role.Password).Scan(&alter); err != nil {
			return err
		}
		if _, err := c.Exec(ctx, alter); err != nil {
			return errors.New(role.Name + " を設定できません: " + strings.ReplaceAll(err.Error(), role.Password, "***"))
		}
		statements := []string{
			"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + name,
			"GRANT USAGE ON SCHEMA public TO " + name,
			"GRANT " + rights + " ON ALL TABLES IN SCHEMA public TO " + name,
		}
		if role.Writer {
			statements = append(statements, "GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO "+name,
				"REVOKE INSERT, UPDATE, DELETE ON goose_db_version FROM "+name)
		}
		for key, value := range settings {
			statements = append(statements, "ALTER ROLE "+name+" SET "+key+" = '"+value+"'")
		}
		if err := exec(statements...); err != nil {
			return err
		}
	}
	return nil
}

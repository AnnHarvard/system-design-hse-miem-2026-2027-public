package main

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestI9DetectsInconsistentGroup(t *testing.T) {
	if testing.Short() {
		t.Skip("нужен PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	pg, err := tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.BasicWaitStrategies())
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Terminate(context.Background())
	url, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	var query string
	for _, inv := range invariants {
		if inv.id == "I9" {
			query = inv.sql
		}
	}
	if query == "" {
		t.Fatal("I9 отсутствует")
	}
	// Компактная фикстура проверяет тот же SQL, что запускает make invariants.
	_, err = conn.Exec(ctx, `/* test.fixture */
 CREATE TEMP TABLE hold_groups(id int PRIMARY KEY, n int, user_id int, event_id int);
 CREATE TEMP TABLE holds(id int, group_id int, user_id int, event_id int, status text, expires_at int);
 INSERT INTO hold_groups VALUES (1,2,7,3);
 INSERT INTO holds VALUES (1,1,7,3,'released',100),(2,1,7,3,'released',100)`)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		change string
		want   int
	}{
		{"SELECT 1", 0},
		{"UPDATE holds SET status='confirmed' WHERE id=1", 1},
		{"UPDATE holds SET user_id=8", 1},
		{"UPDATE holds SET event_id=2", 1},
		{"UPDATE holds SET expires_at=99 WHERE id=1", 1},
		{"DELETE FROM holds WHERE id=1", 1},
		{"DELETE FROM holds", 1},
	} {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, "/* test.change */ "+tc.change); err != nil {
			t.Fatal(err)
		}
		var got int
		if err = tx.QueryRow(ctx, "/* test.i9 */ "+query).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("%s: нарушений %d, ожидалось %d", tc.change, got, tc.want)
		}
		if err = tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

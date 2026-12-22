// Package testdb подготавливает отдельную БД PostgreSQL для интеграционных тестов.
package testdb

import (
	"os"
	"testing"
	"time"

	"lingoway/internal/config"
	"lingoway/internal/database"

	"gorm.io/gorm"
)

// Open запускает миграции и возвращает транзакцию, которая откатится после
// теста. Все сервисы теста должны использовать именно этот экземпляр GORM.
// Без явного адреса тестовой БД рабочее окружение приложения не читается.
func Open(t testing.TB) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("LINGOWAY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set LINGOWAY_TEST_DATABASE_URL to an empty PostgreSQL test database")
	}
	db, err := database.Open(t.Context(), config.Config{
		DatabaseURL: dsn,
		Database: config.DatabaseConfig{
			MaxOpenConns: 2, MaxIdleConns: 1,
			ConnMaxLifetime: time.Minute, ConnectTimeout: 5 * time.Second,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })

	tx := db.Begin()
	if tx.Error != nil {
		t.Fatal(tx.Error)
	}
	t.Cleanup(func() {
		if err := tx.Rollback().Error; err != nil {
			t.Errorf("rollback test database: %v", err)
		}
	})
	// Migrate получает pg_advisory_xact_lock до изменения схемы. Во вложенной
	// транзакции PostgreSQL удерживает эту блокировку до внешнего Rollback,
	// поэтому пакеты go test ./... могут пользоваться одной тестовой БД.
	if err := database.Migrate(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	return tx
}

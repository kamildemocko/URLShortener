package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"
	"urlshortener/internal/repo"

	_ "modernc.org/sqlite"
)

type sqliteRepository struct {
	DB *sql.DB
}

func InitSqliteDB(dsn string) (repo.Repository, error) {
	log.Println("connecting to DB")

	if err := os.MkdirAll(filepath.Dir(dsn), 0755); err != nil {
		log.Fatal(err)
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

	if err := db.Ping(); err != nil {
		return nil, err
	}

	db.SetConnMaxLifetime(5 * time.Minute)

	repo := &sqliteRepository{
		DB: db,
	}

	return repo, nil
}

func (pr *sqliteRepository) CreateTable() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	queryTableExists := `
		SELECT EXISTS (
		  SELECT 1
		  FROM sqlite_schema
		  WHERE type = 'table'
		    AND name = 'keys'
		) AS keys_exists;`

	queryTable := `
		CREATE TABLE IF NOT EXISTS keys (
		id INTEGER PRIMARY KEY,
		timestamp TEXT,
		ip TEXT,
		url TEXT,
		key TEXT,
		CONSTRAINT unique_key UNIQUE (key)
		);`

	queryIndex := `
		CREATE INDEX idx_keys_key ON keys(key)`

	var tableExists repo.QueryTableExists
	pr.DB.QueryRowContext(ctx, queryTableExists).Scan(&tableExists.Exists)
	if tableExists.Exists {
		return nil
	}

	tx, err := pr.DB.Begin()
	if err != nil {
		return err
	}

	if _, err = tx.ExecContext(ctx, queryTable); err != nil {
		tx.Rollback()
		return err
	}

	if _, err = tx.ExecContext(ctx, queryIndex); err != nil {
		tx.Rollback()
		return err
	}

	if err = tx.Commit(); err != nil {
		return err
	}

	return nil
}

func (pr *sqliteRepository) GetUrlByKey(key string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query := `
		SELECT * FROM keys
		WHERE key = $1;`

	row := pr.DB.QueryRowContext(ctx, query, key)

	var data repo.QueryKeyEntry
	if err := row.Scan(
		&data.Id,
		&data.Timestamp,
		&data.Ip,
		&data.Url,
		&data.Key,
	); err != nil {
		return "", err
	}

	return data.Url, nil
}

func (pr *sqliteRepository) SetKey(date time.Time, ip string, url string, key string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query := `
		INSERT INTO keys (timestamp, ip, url, key)
		VALUES ($1, $2, $3, $4);`

	_, err := pr.DB.ExecContext(ctx, query, date, ip, url, key)
	if err != nil {
		fmt.Println(err)
		return err
	}

	return nil
}

func (pr *sqliteRepository) GetSavedCount() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query := `
		SELECT COUNT(*) FROM keys;`

	row := pr.DB.QueryRowContext(ctx, query)

	var count int
	if err := row.Scan(&count); err != nil {
		return -1, err
	}

	return count, nil
}

func (pr *sqliteRepository) KeyExists(key string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	query := `
		SELECT COUNT(*) FROM keys WHERE "key" = $1;`

	row := pr.DB.QueryRowContext(ctx, query, key)

	var count int
	if err := row.Scan(&count); err != nil {
		return false, err
	}

	if count == 0 {
		return false, nil
	}
	return true, nil
}

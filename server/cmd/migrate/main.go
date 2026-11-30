package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"backend/internal/config"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() (err error) {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down" && os.Args[1] != "status") {
		return errors.New("usage: go run ./cmd/migrate [up|down|status]")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}

	db, err := sql.Open("pgx", cfg.Database.URL)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close database: %w", closeErr))
		}
	}()

	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	var migrationErr error
	switch os.Args[1] {
	case "up":
		migrationErr = goose.Up(db, "db/migrations")
	case "down":
		migrationErr = goose.Down(db, "db/migrations")
	case "status":
		migrationErr = goose.Status(db, "db/migrations")
	}
	if migrationErr != nil {
		return migrationErr
	}
	fmt.Printf("migrations %s completed\n", os.Args[1])
	return nil
}

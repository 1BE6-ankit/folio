// Command migrate applies Folio's embedded schema migrations.
//
//	migrate up             apply all pending migrations
//	migrate down [N]       roll back N migrations (default 1)
//	migrate version        print the current version
//	migrate force V        mark version V as clean (after fixing a failed migration)
//
// DATABASE_URL selects the database.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"

	"github.com/folio/folio/services/api/internal/db"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is not set")
	}
	if len(args) == 0 {
		return errors.New("usage: migrate up | down [N] | version | force V")
	}
	m, err := db.NewMigrator(dsn)
	if err != nil {
		return err
	}
	defer m.Close()

	switch args[0] {
	case "up":
		err = m.Up()
	case "down":
		n := 1
		if len(args) > 1 {
			if n, err = strconv.Atoi(args[1]); err != nil || n < 1 {
				return fmt.Errorf("down: invalid step count %q", args[1])
			}
		}
		err = m.Steps(-n)
	case "version":
	case "force":
		if len(args) < 2 {
			return errors.New("force: version required")
		}
		v, convErr := strconv.Atoi(args[1])
		if convErr != nil {
			return fmt.Errorf("force: invalid version %q", args[1])
		}
		err = m.Force(v)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return err
	}
	v, dirty, verr := m.Version()
	switch {
	case errors.Is(verr, migrate.ErrNilVersion):
		fmt.Println("version: none")
	case verr != nil:
		return verr
	default:
		fmt.Printf("version: %d dirty: %t\n", v, dirty)
	}
	return nil
}

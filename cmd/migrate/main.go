package main

import (
	"fmt"
	"os"

	"pep-po-tool/internal/config"
	"pep-po-tool/internal/db"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: migrate <up|down|version>")
		os.Exit(1)
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}

	migURL := cfg.MigrationDatabaseURL()
	cmd := os.Args[1]
	switch cmd {
	case "up":
		if err := db.RunMigrations(migURL); err != nil {
			fmt.Fprintf(os.Stderr, "migration up failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("migrations applied successfully")
	case "down":
		if err := db.RollbackOne(migURL); err != nil {
			fmt.Fprintf(os.Stderr, "migration down failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("rolled back one migration")
	case "version":
		v, dirty, err := db.MigrationVersion(migURL)
		if err != nil {
			fmt.Fprintf(os.Stderr, "migration version failed: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("version=%d dirty=%v\n", v, dirty)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (expected up|down|version)\n", cmd)
		os.Exit(1)
	}
}

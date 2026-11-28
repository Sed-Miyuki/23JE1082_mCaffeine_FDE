package main

import (
	"context"
	"fmt"
	"os"

	"pep-po-tool/internal/config"
	"pep-po-tool/internal/db"
	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/repository/postgres"
	"pep-po-tool/internal/service"
)

type seedUserSpec struct {
	Username   string
	Email      string
	Password   string
	IsCreator  bool
	IsApprover bool
}

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	if cfg.DatabaseURL == "" && cfg.DatabaseURLUnpooled == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(1)
	}

	ctx := context.Background()
	if err := db.RunMigrations(cfg.MigrationDatabaseURL()); err != nil {
		fmt.Fprintf(os.Stderr, "migrations error: %v\n", err)
		os.Exit(1)
	}

	poolURL := cfg.DatabaseURL
	if poolURL == "" {
		poolURL = cfg.DatabaseURLUnpooled
	}
	pool, err := db.NewPool(ctx, poolURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "db pool error: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	userRepo := postgres.NewUserRepo(pool)

	specs := []seedUserSpec{
		{Username: "creator1", Email: "creator1@pepbrands.local", Password: "Creator1@123", IsCreator: true, IsApprover: false},
		{Username: "creator2", Email: "creator2@pepbrands.local", Password: "Creator2@123", IsCreator: true, IsApprover: false},
		{Username: "approver1", Email: "approver1@pepbrands.local", Password: "Approver1@123", IsCreator: false, IsApprover: true},
		{Username: "lead1", Email: "lead1@pepbrands.local", Password: "Lead1@123", IsCreator: true, IsApprover: true},
	}

	for _, sp := range specs {
		hash, err := service.HashPassword(sp.Password)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hash error for %s: %v\n", sp.Username, err)
			os.Exit(1)
		}
		u, err := userRepo.Upsert(ctx, domain.User{
			Username:     sp.Username,
			Email:        sp.Email,
			PasswordHash: hash,
			IsCreator:    sp.IsCreator,
			IsApprover:   sp.IsApprover,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "upsert error for %s: %v\n", sp.Username, err)
			os.Exit(1)
		}
		fmt.Printf("seeded user %-10s id=%s creator=%v approver=%v\n", u.Username, u.ID, u.IsCreator, u.IsApprover)
	}
}

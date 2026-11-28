package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"pep-po-tool/internal/config"
	"pep-po-tool/internal/db"
	"pep-po-tool/internal/domain"
	"pep-po-tool/internal/repository/postgres"
	"pep-po-tool/internal/service"
	"pep-po-tool/internal/storage"
)

type seedUserSpec struct {
	Username   string
	Email      string
	Password   string
	IsCreator  bool
	IsApprover bool
}

func main() {
	reset := flag.Bool("reset", false, "Delete all POs, action history, refresh tokens, and stored PDFs before re-seeding users")
	flag.Parse()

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

	if *reset {
		var objStorage service.ObjectStorage
		if cfg.IsS3Configured() {
			s3Client, s3Err := storage.NewS3Storage(cfg.AWSEndpointURLS3, cfg.AWSRegion, cfg.AWSAccessKeyID, cfg.AWSSecretAccessKey, cfg.S3Bucket)
			if s3Err == nil {
				objStorage = s3Client
			}
		} else if cfg.SupabaseURL != "" && cfg.SupabaseServiceKey != "" {
			objStorage = storage.NewSupabaseStorage(cfg.SupabaseURL, cfg.SupabaseServiceKey, cfg.SupabaseBucket)
		}

		if objStorage != nil && objStorage.IsConfigured() {
			rows, qErr := pool.Query(ctx, `SELECT pdf_storage_key FROM purchase_orders WHERE pdf_storage_key <> '' AND pdf_storage_key <> 'manual-entry'`)
			if qErr == nil {
				var keys []string
				for rows.Next() {
					var k string
					if err := rows.Scan(&k); err == nil {
						keys = append(keys, k)
					}
				}
				rows.Close()
				for _, k := range keys {
					if delErr := objStorage.DeletePDF(ctx, k); delErr != nil {
						fmt.Fprintf(os.Stderr, "warn: failed to delete storage key %s: %v\n", k, delErr)
					} else {
						fmt.Printf("deleted object %s\n", k)
					}
				}
			}
		}

		if _, err := pool.Exec(ctx, `TRUNCATE TABLE po_action_history, po_line_items, purchase_orders, refresh_tokens RESTART IDENTITY CASCADE`); err != nil {
			fmt.Fprintf(os.Stderr, "reset truncate error: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("reset complete: cleared all POs, line items, history, and refresh tokens")
	}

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

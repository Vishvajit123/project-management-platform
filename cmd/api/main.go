package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	platformcfg "project-management-platform/internal/platform/config"
	platformdb "project-management-platform/internal/platform/db"
	"project-management-platform/internal/repository/postgres"
	"project-management-platform/internal/service"
	httptransport "project-management-platform/internal/transport/http"
	"project-management-platform/internal/transport/http/handler"
	transportws "project-management-platform/internal/transport/websocket"
)

func main() {
	cfg := platformcfg.Load()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbPool, err := platformdb.NewPool(ctx, cfg.DBURL)
	if err != nil {
		log.Fatalf("db connect failed: %v", err)
	}
	defer dbPool.Close()
	if err := runInitMigration(context.Background(), dbPool, "migrations/001_init.sql"); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	if err := runInitMigration(context.Background(), dbPool, "migrations/002_issues_version.sql"); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	if err := runInitMigration(context.Background(), dbPool, "migrations/003_users.sql"); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	if err := runInitMigration(context.Background(), dbPool, "migrations/004_issue_hierarchy_and_comments.sql"); err != nil {
		log.Fatalf("migration failed: %v", err)
	}
	if err := runInitMigration(context.Background(), dbPool, "migrations/005_watchers_notifications.sql"); err != nil {
		log.Fatalf("migration failed: %v", err)
	}

	hub := transportws.NewHub()
	repo := postgres.New(dbPool)
	svc := service.New(repo, hub)
	authSvc := service.NewAuth(repo, cfg.JWTSecret)
	h := handler.New(svc, authSvc)
	router := httptransport.NewRouter(h, hub, authSvc)

	log.Printf("server running on :%s", cfg.Port)
	if err := http.ListenAndServe(":"+cfg.Port, router); err != nil {
		log.Fatal(err)
	}
}

func runInitMigration(ctx context.Context, dbPool *pgxpool.Pool, path string) error {
	sqlBytes, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	_, err = dbPool.Exec(ctx, string(sqlBytes))
	return err
}

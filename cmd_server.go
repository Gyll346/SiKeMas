//go:build !desktop && !bindings

package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	loadEnvFile(".env")

	db, err := openDB()
	if err != nil {
		log.Fatalf("gagal membuka koneksi database: %v", err)
	}
	defer db.Close()

	sqliteMode := isSQLiteDriver(os.Getenv("DB_DRIVER"))
	if err := ensureSchema(db, sqliteMode); err != nil {
		log.Fatalf("gagal menyiapkan skema database: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	backupDir := envOrDefault("BACKUP_DIR", "backups")
	intervalHours, _ := strconv.Atoi(envOrDefault("BACKUP_INTERVAL_HOURS", "24"))
	if backupDir != "" && intervalHours > 0 {
		startAutoBackup(ctx, db, sqliteMode, backupDir, time.Duration(intervalHours)*time.Hour)
	}

	srv := newAppServer(db, sqliteMode)
	host := envOrDefault("APP_HOST", "127.0.0.1")
	port := envOrDefault("APP_PORT", "8080")
	if strings.TrimSpace(os.Getenv("PORT")) != "" && strings.TrimSpace(os.Getenv("APP_PORT")) == "" {
		port = os.Getenv("PORT")
	}
	httpSrv := &http.Server{
		Addr:              host + ":" + port,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("SiKeMas berjalan di http://%s:%s", host, port)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server berhenti: %v", err)
	}
}

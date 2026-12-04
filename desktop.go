//go:build desktop || bindings

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// DesktopApp manages desktop lifecycle hooks and native Save File dialogs for Wails.
type DesktopApp struct {
	ctx        context.Context
	dataDir    string
	ready      chan struct{}
	handler    http.Handler
	initErr    error
	db         *sql.DB
	cancelFunc context.CancelFunc
}

func (a *DesktopApp) startup(ctx context.Context) {
	a.ctx = ctx
	defer close(a.ready)

	_ = os.MkdirAll(a.dataDir, 0o755)
	loadEnvFile(filepath.Join(a.dataDir, ".env"))
	loadEnvFile(".env")

	if strings.TrimSpace(os.Getenv("DB_DRIVER")) == "" {
		_ = os.Setenv("DB_DRIVER", "sqlite")
	}
	if strings.TrimSpace(os.Getenv("SQLITE_PATH")) == "" {
		_ = os.Setenv("SQLITE_PATH", filepath.Join(a.dataDir, "sikemas.db"))
	}

	db, err := openDB()
	if err != nil {
		a.initErr = err
		log.Printf("gagal membuka database desktop: %v", err)
		return
	}
	sqliteMode := isSQLiteDriver(os.Getenv("DB_DRIVER"))
	if err := ensureSchema(db, sqliteMode); err != nil {
		_ = db.Close()
		a.initErr = err
		log.Printf("gagal menyiapkan skema database desktop: %v", err)
		return
	}

	bctx, cancel := context.WithCancel(context.Background())
	a.db = db
	a.cancelFunc = cancel

	backupDir := envOrDefault("BACKUP_DIR", filepath.Join(a.dataDir, "backups"))
	intervalHours, _ := strconv.Atoi(envOrDefault("BACKUP_INTERVAL_HOURS", "24"))
	if backupDir != "" && intervalHours > 0 {
		startAutoBackup(bctx, db, sqliteMode, backupDir, time.Duration(intervalHours)*time.Hour)
	}

	srv := newAppServer(db, sqliteMode)
	a.handler = desktopCookieMiddleware(filepath.Join(a.dataDir, ".desktop_session"), srv.routes())
}

func (a *DesktopApp) shutdown(_ context.Context) {
	if a.cancelFunc != nil {
		a.cancelFunc()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// SaveCSV prompts the Windows Save File dialog and writes exported CSV bytes to disk.
func (a *DesktopApp) SaveCSV(filename, content string) (bool, error) {
	if strings.TrimSpace(filename) == "" {
		filename = "sikemas-mutasi.csv"
	}
	target, err := wailsruntime.SaveFileDialog(a.ctx, wailsruntime.SaveDialogOptions{
		DefaultFilename: filename,
		Title:           "Simpan Laporan CSV SiKeMas",
		Filters: []wailsruntime.FileFilter{
			{DisplayName: "CSV (*.csv)", Pattern: "*.csv"},
		},
	})
	if err != nil || target == "" {
		return false, err
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		return false, err
	}
	return true, nil
}

func desktopDataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(base) == "" {
		return "."
	}
	return filepath.Join(base, "SiKeMas")
}

// desktopCookieMiddleware maintains the HttpOnly session cookie in Go memory/disk
// because WebView2 synthetic AssetServer responses omit browser Set-Cookie storage.
func desktopCookieMiddleware(sessionFile string, next http.Handler) http.Handler {
	var mu sync.RWMutex
	var cachedToken string
	if raw, err := os.ReadFile(sessionFile); err == nil {
		cachedToken = strings.TrimSpace(string(raw))
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "" {
			r.Host = "wails.localhost"
		}
		if _, err := r.Cookie(sessionCookieName); err != nil {
			mu.RLock()
			tok := cachedToken
			mu.RUnlock()
			if tok != "" {
				r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: tok})
			}
		}

		next.ServeHTTP(w, r)

		for _, raw := range w.Header().Values("Set-Cookie") {
			resp := http.Response{Header: http.Header{"Set-Cookie": {raw}}}
			for _, c := range resp.Cookies() {
				if c.Name != sessionCookieName {
					continue
				}
				mu.Lock()
				if c.Value == "" || c.MaxAge < 0 {
					cachedToken = ""
					_ = os.Remove(sessionFile)
				} else {
					cachedToken = c.Value
					_ = os.WriteFile(sessionFile, []byte(c.Value), 0o600)
				}
				mu.Unlock()
			}
		}
	})
}

func main() {
	app := &DesktopApp{
		dataDir: desktopDataDir(),
		ready:   make(chan struct{}),
	}

	err := wails.Run(&options.App{
		Title:     "SiKeMas",
		Width:     1180,
		Height:    760,
		MinWidth:  420,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				<-app.ready
				if app.initErr != nil {
					writeJSONError(w, http.StatusInternalServerError, "Gagal memulai database desktop lokal.")
					return
				}
				app.handler.ServeHTTP(w, r)
			}),
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind:       []any{app},
	})
	if err != nil {
		log.Fatalf("aplikasi desktop berhenti dengan galat: %v", err)
	}
}

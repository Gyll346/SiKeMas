package main

import (
	"bufio"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "github.com/go-sql-driver/mysql"
)

//go:embed web/*
var webFS embed.FS

type JenisTransaksi string

const (
	JenisModalAwal JenisTransaksi = "modal_awal"
	JenisMasuk     JenisTransaksi = "masuk"
	JenisKeluar    JenisTransaksi = "keluar"
)

type Transaksi struct {
	ID             int64          `json:"id"`
	Jenis          JenisTransaksi `json:"jenis"`
	Nominal        int64          `json:"nominal"`
	Keterangan     string         `json:"keterangan"`
	Tanggal        string         `json:"tanggal"`
	SaldoSetelah   int64          `json:"saldo_setelah"`
	DibuatPada     time.Time      `json:"dibuat_pada"`
	DiperbaruiPada time.Time      `json:"diperbarui_pada"`
}

type RingkasanKas struct {
	SaldoSaatIni    int64 `json:"saldo_saat_ini"`
	TotalModalAwal  int64 `json:"total_modal_awal"`
	TotalMasuk      int64 `json:"total_masuk"`
	TotalKeluar     int64 `json:"total_keluar"`
	JumlahTransaksi int   `json:"jumlah_transaksi"`
}

type TransaksiListResponse struct {
	Ringkasan RingkasanKas `json:"ringkasan"`
	Items     []Transaksi  `json:"items"`
}

type transaksiInput struct {
	Jenis      JenisTransaksi `json:"jenis"`
	Nominal    int64          `json:"nominal"`
	Keterangan string         `json:"keterangan"`
	Tanggal    string         `json:"tanggal"`
}

type appServer struct {
	db *sql.DB
}

func main() {
	loadEnvFile(".env")

	db, err := openDB()
	if err != nil {
		log.Fatalf("gagal membuka koneksi database: %v", err)
	}
	defer db.Close()

	if err := ensureSchema(db); err != nil {
		log.Fatalf("gagal menyiapkan skema database: %v", err)
	}

	srv := &appServer{db: db}
	mux := srv.routes()

	port := envOrDefault("APP_PORT", "8080")
	addr := ":" + port
	log.Printf("SiKeMas berjalan di http://localhost:%s", port)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatalf("server berhenti: %v", err)
	}
}

func (s *appServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/transaksi", s.handleListTransaksi)
	mux.HandleFunc("POST /api/transaksi", s.handleCreateTransaksi)
	mux.HandleFunc("PUT /api/transaksi/{id}", s.handleUpdateTransaksi)
	mux.HandleFunc("DELETE /api/transaksi/{id}", s.handleDeleteTransaksi)

	webSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("gagal memuat aset web: %v", err)
	}
	fileServer := http.FileServer(http.FS(webSub))
	mux.Handle("GET /", noCacheStatic(fileServer))
	return mux
}

func noCacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *appServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		writeJSONError(w, http.StatusServiceUnavailable, "Database tidak terjangkau: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *appServer) handleListTransaksi(w http.ResponseWriter, r *http.Request) {
	filterJenis := strings.TrimSpace(r.URL.Query().Get("jenis"))
	if filterJenis != "" && filterJenis != "semua" && !validJenis(JenisTransaksi(filterJenis)) {
		writeJSONError(w, http.StatusBadRequest, "Filter jenis tidak valid.")
		return
	}
	keyword := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	all, summary, err := s.fetchLedger(ctx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca data transaksi.")
		return
	}

	filtered := make([]Transaksi, 0, len(all))
	for i := len(all) - 1; i >= 0; i-- {
		item := all[i]
		if filterJenis != "" && filterJenis != "semua" && string(item.Jenis) != filterJenis {
			continue
		}
		if keyword != "" && !strings.Contains(strings.ToLower(item.Keterangan), keyword) {
			continue
		}
		filtered = append(filtered, item)
	}

	writeJSON(w, http.StatusOK, TransaksiListResponse{
		Ringkasan: summary,
		Items:     filtered,
	})
}

func (s *appServer) handleCreateTransaksi(w http.ResponseWriter, r *http.Request) {
	in, err := parseAndValidateInput(w, r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memulai transaksi database.")
		return
	}
	defer tx.Rollback()

	// ponytail: single-ledger row lock; switch to per-account lock if multi-kas is added
	rows, err := lockLedgerRows(ctx, tx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal mengunci buku kas.")
		return
	}

	saldo := sumSaldo(rows)
	nextSaldo := saldo + delta(in.Jenis, in.Nominal)
	if nextSaldo < 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Saldo tidak mencukupi. Tersedia Rp %s, pengeluaran diminta Rp %s.",
			formatRupiah(saldo), formatRupiah(in.Nominal),
		))
		return
	}

	res, err := tx.ExecContext(
		ctx,
		`INSERT INTO transaksi (jenis, nominal, keterangan, tanggal) VALUES (?, ?, ?, ?)`,
		in.Jenis, in.Nominal, in.Keterangan, in.Tanggal,
	)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyimpan transaksi ke database.")
		return
	}
	id, err := res.LastInsertId()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca ID transaksi baru.")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyelesaikan penyimpanan transaksi.")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":      id,
		"message": "Transaksi berhasil dicatat.",
	})
}

func (s *appServer) handleUpdateTransaksi(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "ID transaksi tidak valid.")
		return
	}

	in, err := parseAndValidateInput(w, r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memulai transaksi database.")
		return
	}
	defer tx.Rollback()

	rows, err := lockLedgerRows(ctx, tx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca data untuk pembaruan.")
		return
	}

	target, found := findRow(rows, id)
	if !found {
		writeJSONError(w, http.StatusNotFound, "Transaksi tidak ditemukan.")
		return
	}

	nextSaldo := sumSaldo(rows) - delta(target.jenis, target.nominal) + delta(in.Jenis, in.Nominal)
	if nextSaldo < 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Perubahan ditolak karena total saldo akan menjadi negatif (Rp %s).",
			formatRupiah(nextSaldo),
		))
		return
	}

	if _, err := tx.ExecContext(
		ctx,
		`UPDATE transaksi SET jenis = ?, nominal = ?, keterangan = ?, tanggal = ? WHERE id = ?`,
		in.Jenis, in.Nominal, in.Keterangan, in.Tanggal, id,
	); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memperbarui transaksi.")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan transaksi.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      id,
		"message": "Transaksi berhasil diperbarui.",
	})
}

func (s *appServer) handleDeleteTransaksi(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "ID transaksi tidak valid.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memulai transaksi database.")
		return
	}
	defer tx.Rollback()

	rows, err := lockLedgerRows(ctx, tx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca data untuk penghapusan.")
		return
	}

	target, found := findRow(rows, id)
	if !found {
		writeJSONError(w, http.StatusNotFound, "Transaksi tidak ditemukan.")
		return
	}

	nextSaldo := sumSaldo(rows) - delta(target.jenis, target.nominal)
	if nextSaldo < 0 {
		writeJSONError(w, http.StatusUnprocessableEntity, fmt.Sprintf(
			"Transaksi tidak dapat dihapus karena saldo akan menjadi negatif (Rp %s).",
			formatRupiah(nextSaldo),
		))
		return
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM transaksi WHERE id = ?`, id); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menghapus transaksi.")
		return
	}

	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyelesaikan penghapusan.")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"id":      id,
		"message": "Transaksi berhasil dihapus.",
	})
}

func (s *appServer) fetchLedger(ctx context.Context) ([]Transaksi, RingkasanKas, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, jenis, nominal, keterangan, tanggal, dibuat_pada, diperbarui_pada
		FROM transaksi
		ORDER BY tanggal ASC, id ASC
	`)
	if err != nil {
		return nil, RingkasanKas{}, err
	}
	defer rows.Close()

	var items []Transaksi
	var summary RingkasanKas

	for rows.Next() {
		var t Transaksi
		var jenisStr string
		var tanggalTime time.Time
		if err := rows.Scan(
			&t.ID,
			&jenisStr,
			&t.Nominal,
			&t.Keterangan,
			&tanggalTime,
			&t.DibuatPada,
			&t.DiperbaruiPada,
		); err != nil {
			return nil, RingkasanKas{}, err
		}
		t.Jenis = JenisTransaksi(jenisStr)
		t.Tanggal = tanggalTime.Format("2006-01-02")

		switch t.Jenis {
		case JenisModalAwal:
			summary.TotalModalAwal += t.Nominal
		case JenisMasuk:
			summary.TotalMasuk += t.Nominal
		case JenisKeluar:
			summary.TotalKeluar += t.Nominal
		}
		summary.SaldoSaatIni += delta(t.Jenis, t.Nominal)
		summary.JumlahTransaksi++
		t.SaldoSetelah = summary.SaldoSaatIni
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, RingkasanKas{}, err
	}
	return items, summary, nil
}

type ledgerRow struct {
	id      int64
	jenis   JenisTransaksi
	nominal int64
}

func lockLedgerRows(ctx context.Context, tx *sql.Tx) ([]ledgerRow, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, jenis, nominal FROM transaksi FOR UPDATE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ledgerRow
	for rows.Next() {
		var r ledgerRow
		var jenisStr string
		if err := rows.Scan(&r.id, &jenisStr, &r.nominal); err != nil {
			return nil, err
		}
		r.jenis = JenisTransaksi(jenisStr)
		out = append(out, r)
	}
	return out, rows.Err()
}

func findRow(rows []ledgerRow, id int64) (ledgerRow, bool) {
	for _, r := range rows {
		if r.id == id {
			return r, true
		}
	}
	return ledgerRow{}, false
}

func sumSaldo(rows []ledgerRow) int64 {
	var total int64
	for _, r := range rows {
		total += delta(r.jenis, r.nominal)
	}
	return total
}

func delta(jenis JenisTransaksi, nominal int64) int64 {
	if jenis == JenisKeluar {
		return -nominal
	}
	return nominal
}

func parseAndValidateInput(w http.ResponseWriter, r *http.Request) (transaksiInput, error) {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var in transaksiInput
	if err := dec.Decode(&in); err != nil {
		return transaksiInput{}, errors.New("Format data JSON tidak valid.")
	}

	if !validJenis(in.Jenis) {
		return transaksiInput{}, errors.New("Jenis transaksi harus modal_awal, masuk, atau keluar.")
	}
	if in.Nominal <= 0 {
		return transaksiInput{}, errors.New("Nominal uang harus lebih besar dari 0.")
	}

	in.Keterangan = strings.TrimSpace(in.Keterangan)
	if in.Keterangan == "" {
		switch in.Jenis {
		case JenisKeluar:
			return transaksiInput{}, errors.New("Alasan menggunakan uang wajib diisi.")
		case JenisMasuk:
			return transaksiInput{}, errors.New("Sumber asal uang wajib diisi.")
		default:
			return transaksiInput{}, errors.New("Keterangan modal awal wajib diisi.")
		}
	}
	if utf8.RuneCountInString(in.Keterangan) > 255 {
		return transaksiInput{}, errors.New("Keterangan maksimal 255 karakter.")
	}

	in.Tanggal = strings.TrimSpace(in.Tanggal)
	if in.Tanggal == "" {
		in.Tanggal = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", in.Tanggal); err != nil {
		return transaksiInput{}, errors.New("Format tanggal harus YYYY-MM-DD.")
	}

	return in, nil
}

func validJenis(j JenisTransaksi) bool {
	return j == JenisModalAwal || j == JenisMasuk || j == JenisKeluar
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func formatRupiah(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
		if len(s) > rem {
			b.WriteByte('.')
		}
	}
	for i := rem; i < len(s); i += 3 {
		if i > rem {
			b.WriteByte('.')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}

func openDB() (*sql.DB, error) {
	host := envOrDefault("DB_HOST", "127.0.0.1")
	port := envOrDefault("DB_PORT", "3306")
	user := envOrDefault("DB_USER", "sikemas")
	pass := envOrDefault("DB_PASS", "sikemas123")
	name := envOrDefault("DB_NAME", "sikemas")

	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?parseTime=true&loc=Local&charset=utf8mb4", user, pass, host, port, name)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func ensureSchema(db *sql.DB) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS transaksi (
			id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
			jenis ENUM('modal_awal', 'masuk', 'keluar') NOT NULL,
			nominal BIGINT NOT NULL,
			keterangan VARCHAR(255) NOT NULL,
			tanggal DATE NOT NULL,
			dibuat_pada TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			diperbarui_pada TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			PRIMARY KEY (id),
			INDEX idx_transaksi_tanggal_id (tanggal, id),
			CONSTRAINT chk_transaksi_nominal CHECK (nominal > 0)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`)
	return err
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if k != "" && os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
	if err := sc.Err(); err != nil {
		log.Printf("gagal membaca %s: %v", path, err)
	}
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

package main

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "github.com/go-sql-driver/mysql"
	_ "modernc.org/sqlite"
)

//go:embed web/*
var webFS embed.FS

type JenisTransaksi string

const (
	JenisModalAwal JenisTransaksi = "modal_awal"
	JenisMasuk     JenisTransaksi = "masuk"
	JenisKeluar    JenisTransaksi = "keluar"
)

const sessionCookieName = "sikemas_session"

type contextKey string

const userContextKey contextKey = "auth_user"

type AuthUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type AkunKas struct {
	ID    int64  `json:"id"`
	Nama  string `json:"nama"`
	Saldo int64  `json:"saldo"`
}

type Transaksi struct {
	ID           int64          `json:"id"`
	AkunID       int64          `json:"akun_id"`
	AkunNama     string         `json:"akun_nama"`
	Jenis        JenisTransaksi `json:"jenis"`
	Nominal      int64          `json:"nominal"`
	Keterangan   string         `json:"keterangan"`
	Tanggal      string         `json:"tanggal"`
	SaldoSetelah int64          `json:"saldo_setelah"`
}

type RingkasanKas struct {
	SaldoSaatIni    int64     `json:"saldo_saat_ini"`
	TotalModalAwal  int64     `json:"total_modal_awal"`
	TotalMasuk      int64     `json:"total_masuk"`
	TotalKeluar     int64     `json:"total_keluar"`
	JumlahTransaksi int       `json:"jumlah_transaksi"`
	Akun            []AkunKas `json:"akun"`
}

type RekapPeriode struct {
	TotalModalAwal int64 `json:"total_modal_awal"`
	TotalMasuk     int64 `json:"total_masuk"`
	TotalKeluar    int64 `json:"total_keluar"`
	SelisihBersih  int64 `json:"selisih_bersih"`
	TotalCocok     int   `json:"total_cocok"`
}

type TransaksiListResponse struct {
	Ringkasan    RingkasanKas `json:"ringkasan"`
	RekapPeriode RekapPeriode `json:"rekap_periode"`
	Items        []Transaksi  `json:"items"`
	HasMore      bool         `json:"has_more"`
}

type transaksiInput struct {
	AkunID     int64          `json:"akun_id"`
	Jenis      JenisTransaksi `json:"jenis"`
	Nominal    int64          `json:"nominal"`
	Keterangan string         `json:"keterangan"`
	Tanggal    string         `json:"tanggal"`
}

type transferInput struct {
	DariAkunID int64  `json:"dari_akun_id"`
	KeAkunID   int64  `json:"ke_akun_id"`
	Nominal    int64  `json:"nominal"`
	Tanggal    string `json:"tanggal"`
	Keterangan string `json:"keterangan"`
}

type ledgerFilter struct {
	AkunID int64
	Jenis  string
	Dari   string
	Sampai string
	Query  string
	Limit  int
	Offset int
}

type appServer struct {
	db       *sql.DB
	isSQLite bool
	limiter  *rateLimiter
}

func newAppServer(db *sql.DB, isSQLite ...bool) *appServer {
	sqliteMode := len(isSQLite) > 0 && isSQLite[0]
	return &appServer{
		db:       db,
		isSQLite: sqliteMode,
		limiter:  newRateLimiter(5, time.Minute),
	}
}

func (s *appServer) forUpdate() string {
	if s != nil && s.isSQLite {
		return ""
	}
	return " FOR UPDATE"
}

func isSQLiteDriver(driver string) bool {
	d := strings.ToLower(strings.TrimSpace(driver))
	return d == "sqlite" || d == "sqlite3"
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "duplicate") || strings.Contains(msg, "unique constraint")
}

type sqlDate struct {
	str string
}

func (d *sqlDate) Scan(src any) error {
	switch v := src.(type) {
	case time.Time:
		d.str = v.Format("2006-01-02")
	case string:
		d.str = strings.TrimSpace(v)
		if len(d.str) >= 10 {
			d.str = d.str[:10]
		}
	case []byte:
		d.str = strings.TrimSpace(string(v))
		if len(d.str) >= 10 {
			d.str = d.str[:10]
		}
	case nil:
		d.str = ""
	default:
		return fmt.Errorf("format tanggal tidak didukung: %T", src)
	}
	return nil
}

func (s *appServer) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)

	mux.HandleFunc("GET /api/me", s.requireAuth(s.handleMe))
	mux.HandleFunc("PUT /api/me", s.requireAuth(s.handleUpdateMe))
	mux.HandleFunc("GET /api/akun", s.requireAuth(s.handleListAkun))
	mux.HandleFunc("POST /api/akun", s.requireAuth(s.handleCreateAkun))
	mux.HandleFunc("DELETE /api/akun/{id}", s.requireAuth(s.handleDeleteAkun))
	mux.HandleFunc("GET /api/transaksi", s.requireAuth(s.handleListTransaksi))
	mux.HandleFunc("GET /api/transaksi/export", s.requireAuth(s.handleExportCSV))
	mux.HandleFunc("POST /api/transaksi", s.requireAuth(s.handleCreateTransaksi))
	mux.HandleFunc("POST /api/transfer", s.requireAuth(s.handleTransfer))
	mux.HandleFunc("PUT /api/transaksi/{id}", s.requireAuth(s.handleUpdateTransaksi))
	mux.HandleFunc("DELETE /api/transaksi/{id}", s.requireAuth(s.handleDeleteTransaksi))
	mux.HandleFunc("POST /api/transaksi/bulk-delete", s.requireAuth(s.handleBulkDeleteTransaksi))
	mux.HandleFunc("GET /api/backup", s.requireAuth(s.handleDownloadBackup))

	webSub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatalf("gagal memuat aset web: %v", err)
	}
	fileServer := http.FileServer(http.FS(webSub))
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	}))
	return securityMiddleware(mux)
}

func securityMiddleware(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", csp)

		switch r.Method {
		case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
			if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" && sfs != "same-origin" && sfs != "none" {
				writeJSONError(w, http.StatusForbidden, "Permintaan lintas situs ditolak.")
				return
			}
			if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
				u, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(u.Host, r.Host) {
					writeJSONError(w, http.StatusForbidden, "Asal permintaan tidak diizinkan.")
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *appServer) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.db.PingContext(ctx); err != nil {
		log.Printf("healthcheck gagal: %v", err)
		writeJSONError(w, http.StatusServiceUnavailable, "Database tidak terjangkau.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *appServer) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookieName)
		if err != nil || strings.TrimSpace(c.Value) == "" {
			writeJSONError(w, http.StatusUnauthorized, "Silakan masuk terlebih dahulu.")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()

		var user AuthUser
		err = s.db.QueryRowContext(ctx, `
			SELECT p.id, p.username
			FROM sesi s
			JOIN pengguna p ON p.id = s.pengguna_id
			WHERE s.token = ? AND s.kedaluwarsa > ?
		`, hashToken(c.Value), time.Now().UTC().Format("2006-01-02 15:04:05")).Scan(&user.ID, &user.Username)
		if err != nil {
			writeJSONError(w, http.StatusUnauthorized, "Sesi tidak valid atau sudah berakhir.")
			return
		}

		ctxWithUser := context.WithValue(r.Context(), userContextKey, user)
		next(w, r.WithContext(ctxWithUser))
	}
}

func (s *appServer) handleLogin(w http.ResponseWriter, r *http.Request) {
	limitKey := "login:" + clientIP(r)
	if !s.limiter.allow(limitKey) {
		writeJSONError(w, http.StatusTooManyRequests, "Terlalu banyak percobaan login gagal. Coba lagi dalam 1 menit.")
		return
	}

	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" || in.Password == "" {
		writeJSONError(w, http.StatusBadRequest, "Username dan password wajib diisi.")
		return
	}
	if len(in.Password) > 128 {
		s.limiter.recordFailure(limitKey)
		writeJSONError(w, http.StatusUnauthorized, "Username atau password salah.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var userID int64
	var storedHash string
	err := s.db.QueryRowContext(ctx, `SELECT id, password_hash FROM pengguna WHERE username = ?`, in.Username).Scan(&userID, &storedHash)
	if err != nil || !verifyPassword(in.Password, storedHash) {
		s.limiter.recordFailure(limitKey)
		writeJSONError(w, http.StatusUnauthorized, "Username atau password salah.")
		return
	}

	token, err := randomHex(32)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membuat sesi login.")
		return
	}

	nowUTC := time.Now().UTC()
	_, _ = s.db.ExecContext(ctx, `DELETE FROM sesi WHERE kedaluwarsa <= ?`, nowUTC.Format("2006-01-02 15:04:05"))
	expiry := nowUTC.Add(7 * 24 * time.Hour)
	if _, err := s.db.ExecContext(ctx, `INSERT INTO sesi (token, pengguna_id, kedaluwarsa) VALUES (?, ?, ?)`, hashToken(token), userID, expiry.Format("2006-01-02 15:04:05")); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyimpan sesi login.")
		return
	}

	s.limiter.reset(limitKey)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiry,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, AuthUser{ID: userID, Username: in.Username})
}

func (s *appServer) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		_, _ = s.db.ExecContext(ctx, `DELETE FROM sesi WHERE token = ?`, hashToken(c.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]string{"message": "Berhasil keluar."})
}

func (s *appServer) handleMe(w http.ResponseWriter, r *http.Request) {
	user, _ := r.Context().Value(userContextKey).(AuthUser)
	writeJSON(w, http.StatusOK, user)
}

func (s *appServer) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	user, _ := r.Context().Value(userContextKey).(AuthUser)
	limitKey := "me:" + clientIP(r)
	if !s.limiter.allow(limitKey) {
		writeJSONError(w, http.StatusTooManyRequests, "Terlalu banyak percobaan password salah. Coba lagi dalam 1 menit.")
		return
	}

	var in struct {
		Username     string `json:"username"`
		PasswordLama string `json:"password_lama"`
		PasswordBaru string `json:"password_baru"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" {
		in.Username = user.Username
	}
	if utf8.RuneCountInString(in.Username) < 3 || utf8.RuneCountInString(in.Username) > 60 {
		writeJSONError(w, http.StatusBadRequest, "Nama pengguna harus 3 sampai 60 karakter.")
		return
	}
	if in.PasswordLama == "" {
		writeJSONError(w, http.StatusBadRequest, "Password saat ini wajib diisi untuk menyimpan perubahan.")
		return
	}
	if len(in.PasswordLama) > 128 {
		s.limiter.recordFailure(limitKey)
		writeJSONError(w, http.StatusUnauthorized, "Password saat ini salah.")
		return
	}
	if in.PasswordBaru != "" && (len(in.PasswordBaru) < 6 || len(in.PasswordBaru) > 128) {
		writeJSONError(w, http.StatusBadRequest, "Password baru minimal 6 karakter.")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	var storedHash string
	if err := s.db.QueryRowContext(ctx, `SELECT password_hash FROM pengguna WHERE id = ?`, user.ID).Scan(&storedHash); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memeriksa akun pengguna.")
		return
	}
	if !verifyPassword(in.PasswordLama, storedHash) {
		s.limiter.recordFailure(limitKey)
		writeJSONError(w, http.StatusUnauthorized, "Password saat ini salah.")
		return
	}

	nextHash := storedHash
	if in.PasswordBaru != "" {
		h, err := hashPassword(in.PasswordBaru)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "Gagal memproses password baru.")
			return
		}
		nextHash = h
	}

	if _, err := s.db.ExecContext(ctx, `UPDATE pengguna SET username = ?, password_hash = ? WHERE id = ?`, in.Username, nextHash, user.ID); err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "Nama pengguna sudah digunakan.")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyimpan perubahan akun.")
		return
	}

	s.limiter.reset(limitKey)
	if in.PasswordBaru != "" {
		if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
			_, _ = s.db.ExecContext(ctx, `DELETE FROM sesi WHERE pengguna_id = ? AND token <> ?`, user.ID, hashToken(c.Value))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id":       user.ID,
		"username": in.Username,
		"message":  "Akun pengguna berhasil diperbarui.",
	})
}

func (s *appServer) handleListAkun(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	summary, err := s.fetchSummary(ctx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca daftar akun kas.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": summary.Akun})
}

func (s *appServer) handleCreateAkun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Nama string `json:"nama"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	in.Nama = strings.TrimSpace(in.Nama)
	if in.Nama == "" || utf8.RuneCountInString(in.Nama) > 80 {
		writeJSONError(w, http.StatusBadRequest, "Nama akun kas wajib diisi (maksimal 80 karakter).")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	res, err := s.db.ExecContext(ctx, `INSERT INTO akun_kas (nama) VALUES (?)`, in.Nama)
	if err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "Nama akun kas sudah ada.")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "Gagal menambahkan akun kas.")
		return
	}
	id, _ := res.LastInsertId()
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":      id,
		"nama":    in.Nama,
		"message": "Akun kas berhasil ditambahkan.",
	})
}

func (s *appServer) handleDeleteAkun(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "ID akun kas tidak valid.")
		return
	}

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		var nama string
		err := tx.QueryRowContext(ctx, `SELECT nama FROM akun_kas WHERE id = ?`+s.forUpdate(), id).Scan(&nama)
		if errors.Is(err, sql.ErrNoRows) {
			return http.StatusNotFound, nil, errors.New("Akun kas tidak ditemukan.")
		}
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memeriksa akun kas.")
		}

		var totalAkun int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM akun_kas`+s.forUpdate()).Scan(&totalAkun); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memeriksa jumlah akun kas.")
		}
		if totalAkun <= 1 {
			return http.StatusUnprocessableEntity, nil, errors.New("Minimal harus ada 1 akun kas aktif.")
		}

		var txCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM transaksi WHERE akun_id = ?`+s.forUpdate(), id).Scan(&txCount); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memeriksa riwayat transaksi akun.")
		}
		if txCount > 0 {
			return http.StatusConflict, nil, fmt.Errorf(
				`Akun "%s" masih memiliki %d transaksi. Hapus atau pindahkan transaksinya terlebih dahulu.`,
				nama, txCount,
			)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM akun_kas WHERE id = ?`, id); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghapus akun kas.")
		}

		return http.StatusOK, map[string]any{
			"id":      id,
			"message": fmt.Sprintf(`Akun kas "%s" berhasil dihapus.`, nama),
		}, nil
	})
}

func (s *appServer) handleListTransaksi(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	summary, err := s.fetchSummary(ctx)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca ringkasan kas.")
		return
	}

	recap, err := s.fetchPeriodRecap(ctx, f)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca rekap periode.")
		return
	}

	items, hasMore, err := s.fetchTransactionsPage(ctx, f)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membaca daftar transaksi.")
		return
	}

	writeJSON(w, http.StatusOK, TransaksiListResponse{
		Ringkasan:    summary,
		RekapPeriode: recap,
		Items:        items,
		HasMore:      hasMore,
	})
}

func (s *appServer) handleExportCSV(w http.ResponseWriter, r *http.Request) {
	f, err := parseFilter(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	whereSQL, args := buildFilterWhere(f)
	query := `
		SELECT id, akun_nama, jenis, nominal, keterangan, tanggal, saldo_setelah
		FROM (
			SELECT
				t.id, t.akun_id, a.nama AS akun_nama, t.jenis, t.nominal, t.keterangan, t.tanggal,
				SUM(CASE WHEN t.jenis = 'keluar' THEN -t.nominal ELSE t.nominal END)
					OVER (PARTITION BY t.akun_id ORDER BY t.tanggal ASC, t.id ASC) AS saldo_setelah
			FROM transaksi t
			JOIN akun_kas a ON a.id = t.akun_id
		) ledger
	` + whereSQL + ` ORDER BY tanggal ASC, id ASC`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal mengekspor data transaksi.")
		return
	}
	defer rows.Close()

	filename := fmt.Sprintf("sikemas-mutasi-%s.csv", time.Now().Format("20060102"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))

	_, _ = w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"ID", "Tanggal", "Akun", "Jenis", "Nominal", "Saldo Setelah Akun", "Keterangan"})

	for rows.Next() {
		var id, nominal, saldoSetelah int64
		var akunNama, jenis, ket string
		var tgl sqlDate
		if err := rows.Scan(&id, &akunNama, &jenis, &nominal, &ket, &tgl, &saldoSetelah); err != nil {
			log.Printf("gagal memindai baris ekspor csv: %v", err)
			break
		}
		_ = cw.Write([]string{
			strconv.FormatInt(id, 10),
			tgl.str,
			sanitizeCSVCell(akunNama),
			jenis,
			strconv.FormatInt(nominal, 10),
			strconv.FormatInt(saldoSetelah, 10),
			sanitizeCSVCell(ket),
		})
	}
	if err := rows.Err(); err != nil {
		log.Printf("gagal menyelesaikan iterasi ekspor csv: %v", err)
	}
	cw.Flush()
}

func (s *appServer) handleCreateTransaksi(w http.ResponseWriter, r *http.Request) {
	in, err := parseAndValidateInput(w, r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		akunMap, err := s.lockAccounts(ctx, tx, in.AkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci akun kas.")
		}
		namaAkun, ok := akunMap[in.AkunID]
		if !ok {
			return http.StatusBadRequest, nil, errors.New("Akun kas tidak ditemukan.")
		}

		balances, err := s.fetchLockedAccountBalances(ctx, tx, in.AkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memeriksa saldo akun.")
		}
		saldo := balances[in.AkunID]
		if saldo+delta(in.Jenis, in.Nominal) < 0 {
			return http.StatusUnprocessableEntity, nil, fmt.Errorf(
				"Saldo akun %s tidak mencukupi. Tersedia Rp %d, pengeluaran diminta Rp %d.",
				namaAkun, saldo, in.Nominal,
			)
		}

		res, err := tx.ExecContext(
			ctx,
			`INSERT INTO transaksi (akun_id, jenis, nominal, keterangan, tanggal) VALUES (?, ?, ?, ?, ?)`,
			in.AkunID, in.Jenis, in.Nominal, in.Keterangan, in.Tanggal,
		)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menyimpan transaksi ke database.")
		}
		id, _ := res.LastInsertId()
		return http.StatusCreated, map[string]any{
			"id":      id,
			"message": "Transaksi berhasil dicatat.",
		}, nil
	})
}

func (s *appServer) handleTransfer(w http.ResponseWriter, r *http.Request) {
	var in transferInput
	if err := decodeJSONBody(w, r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.DariAkunID <= 0 || in.KeAkunID <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Akun asal dan akun tujuan wajib dipilih.")
		return
	}
	if in.DariAkunID == in.KeAkunID {
		writeJSONError(w, http.StatusBadRequest, "Akun asal dan akun tujuan tidak boleh sama.")
		return
	}
	if in.Nominal <= 0 {
		writeJSONError(w, http.StatusBadRequest, "Nominal transfer harus lebih besar dari 0.")
		return
	}
	in.Tanggal = normalizeTanggal(in.Tanggal)
	if in.Tanggal == "" {
		writeJSONError(w, http.StatusBadRequest, "Format tanggal harus YYYY-MM-DD.")
		return
	}
	in.Keterangan = strings.TrimSpace(in.Keterangan)
	if utf8.RuneCountInString(in.Keterangan) > 180 {
		writeJSONError(w, http.StatusBadRequest, "Catatan transfer maksimal 180 karakter.")
		return
	}

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		akunMap, err := s.lockAccounts(ctx, tx, in.DariAkunID, in.KeAkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci akun kas.")
		}
		dariNama, okDari := akunMap[in.DariAkunID]
		keNama, okKe := akunMap[in.KeAkunID]
		if !okDari || !okKe {
			return http.StatusBadRequest, nil, errors.New("Akun asal atau tujuan tidak ditemukan.")
		}

		balances, err := s.fetchLockedAccountBalances(ctx, tx, in.DariAkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memeriksa saldo akun asal.")
		}
		saldoDari := balances[in.DariAkunID]
		if saldoDari-in.Nominal < 0 {
			return http.StatusUnprocessableEntity, nil, fmt.Errorf(
				"Saldo akun %s tidak mencukupi untuk transfer. Tersedia Rp %d, diminta Rp %d.",
				dariNama, saldoDari, in.Nominal,
			)
		}

		suffix := ""
		if in.Keterangan != "" {
			suffix = ": " + in.Keterangan
		}
		ketKeluar := "Transfer ke " + keNama + suffix
		ketMasuk := "Transfer dari " + dariNama + suffix

		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO transaksi (akun_id, jenis, nominal, keterangan, tanggal) VALUES (?, 'keluar', ?, ?, ?)`,
			in.DariAkunID, in.Nominal, ketKeluar, in.Tanggal,
		); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mencatat transfer keluar.")
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO transaksi (akun_id, jenis, nominal, keterangan, tanggal) VALUES (?, 'masuk', ?, ?, ?)`,
			in.KeAkunID, in.Nominal, ketMasuk, in.Tanggal,
		); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mencatat transfer masuk.")
		}

		return http.StatusCreated, map[string]any{
			"message": fmt.Sprintf("Transfer dari %s ke %s berhasil dicatat.", dariNama, keNama),
		}, nil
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

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		var oldAkunID, oldNominal int64
		var oldJenisStr string
		err := tx.QueryRowContext(ctx, `SELECT akun_id, jenis, nominal FROM transaksi WHERE id = ?`, id).Scan(&oldAkunID, &oldJenisStr, &oldNominal)
		if errors.Is(err, sql.ErrNoRows) {
			return http.StatusNotFound, nil, errors.New("Transaksi tidak ditemukan.")
		}
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal membaca transaksi.")
		}

		akunMap, err := s.lockAccounts(ctx, tx, oldAkunID, in.AkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci akun kas.")
		}
		if _, ok := akunMap[in.AkunID]; !ok {
			return http.StatusBadRequest, nil, errors.New("Akun kas tidak ditemukan.")
		}

		err = tx.QueryRowContext(ctx, `SELECT akun_id, jenis, nominal FROM transaksi WHERE id = ?`+s.forUpdate(), id).Scan(&oldAkunID, &oldJenisStr, &oldNominal)
		if errors.Is(err, sql.ErrNoRows) {
			return http.StatusNotFound, nil, errors.New("Transaksi tidak ditemukan.")
		}
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci transaksi.")
		}

		balances, err := s.fetchLockedAccountBalances(ctx, tx, oldAkunID, in.AkunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghitung saldo akun.")
		}
		balances[oldAkunID] -= delta(JenisTransaksi(oldJenisStr), oldNominal)
		balances[in.AkunID] += delta(in.Jenis, in.Nominal)

		for akunID, nextSaldo := range balances {
			if nextSaldo < 0 {
				return http.StatusUnprocessableEntity, nil, fmt.Errorf(
					"Perubahan ditolak karena saldo akun %s akan menjadi negatif (Rp %d).",
					akunMap[akunID], nextSaldo,
				)
			}
		}

		if _, err := tx.ExecContext(
			ctx,
			`UPDATE transaksi SET akun_id = ?, jenis = ?, nominal = ?, keterangan = ?, tanggal = ? WHERE id = ?`,
			in.AkunID, in.Jenis, in.Nominal, in.Keterangan, in.Tanggal, id,
		); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal memperbarui transaksi.")
		}

		return http.StatusOK, map[string]any{
			"id":      id,
			"message": "Transaksi berhasil diperbarui.",
		}, nil
	})
}

func (s *appServer) handleDeleteTransaksi(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r.PathValue("id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "ID transaksi tidak valid.")
		return
	}

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		var akunID, nominal int64
		var jenisStr string
		err := tx.QueryRowContext(ctx, `SELECT akun_id, jenis, nominal FROM transaksi WHERE id = ?`, id).Scan(&akunID, &jenisStr, &nominal)
		if errors.Is(err, sql.ErrNoRows) {
			return http.StatusNotFound, nil, errors.New("Transaksi tidak ditemukan.")
		}
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal membaca transaksi.")
		}

		akunMap, err := s.lockAccounts(ctx, tx, akunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci akun kas.")
		}

		err = tx.QueryRowContext(ctx, `SELECT akun_id, jenis, nominal FROM transaksi WHERE id = ?`+s.forUpdate(), id).Scan(&akunID, &jenisStr, &nominal)
		if errors.Is(err, sql.ErrNoRows) {
			return http.StatusNotFound, nil, errors.New("Transaksi tidak ditemukan.")
		}
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci transaksi.")
		}

		balances, err := s.fetchLockedAccountBalances(ctx, tx, akunID)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghitung saldo akun.")
		}
		nextSaldo := balances[akunID] - delta(JenisTransaksi(jenisStr), nominal)
		if nextSaldo < 0 {
			return http.StatusUnprocessableEntity, nil, fmt.Errorf(
				"Transaksi tidak dapat dihapus karena saldo akun %s akan menjadi negatif (Rp %d).",
				akunMap[akunID], nextSaldo,
			)
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM transaksi WHERE id = ?`, id); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghapus transaksi.")
		}

		return http.StatusOK, map[string]any{
			"id":      id,
			"message": "Transaksi berhasil dihapus.",
		}, nil
	})
}

func (s *appServer) handleBulkDeleteTransaksi(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
	}
	if err := decodeJSONBody(w, r, &in); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	ids := uniqueSortedIDs(in.IDs...)
	if len(ids) == 0 {
		writeJSONError(w, http.StatusBadRequest, "Pilih minimal 1 transaksi untuk dihapus.")
		return
	}
	if len(ids) > 500 {
		writeJSONError(w, http.StatusBadRequest, "Maksimal 500 transaksi dapat dihapus sekaligus.")
		return
	}

	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	readTargets := func(ctx context.Context, tx *sql.Tx, suffix string) (map[int64]int64, []int64, int, error) {
		rows, err := tx.QueryContext(ctx, `SELECT akun_id, jenis, nominal FROM transaksi WHERE id IN (`+placeholders+`)`+suffix, args...)
		if err != nil {
			return nil, nil, 0, err
		}
		defer rows.Close()
		deltas := make(map[int64]int64)
		var akunIDs []int64
		count := 0
		for rows.Next() {
			var akunID, nominal int64
			var jenisStr string
			if err := rows.Scan(&akunID, &jenisStr, &nominal); err != nil {
				return nil, nil, 0, err
			}
			deltas[akunID] += delta(JenisTransaksi(jenisStr), nominal)
			akunIDs = append(akunIDs, akunID)
			count++
		}
		return deltas, uniqueSortedIDs(akunIDs...), count, rows.Err()
	}

	s.withLedgerTx(w, r, func(ctx context.Context, tx *sql.Tx) (int, any, error) {
		_, akunIDs, count, err := readTargets(ctx, tx, "")
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal membaca transaksi terpilih.")
		}
		if count == 0 {
			return http.StatusNotFound, nil, errors.New("Transaksi terpilih tidak ditemukan.")
		}

		akunMap, err := s.lockAccounts(ctx, tx, akunIDs...)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci akun kas.")
		}
		deltas, lockedAkunIDs, count, err := readTargets(ctx, tx, s.forUpdate())
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal mengunci transaksi terpilih.")
		}
		if count == 0 {
			return http.StatusNotFound, nil, errors.New("Transaksi terpilih tidak ditemukan.")
		}

		balances, err := s.fetchLockedAccountBalances(ctx, tx, lockedAkunIDs...)
		if err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghitung saldo akun.")
		}
		for akunID, removedDelta := range deltas {
			nextSaldo := balances[akunID] - removedDelta
			if nextSaldo < 0 {
				return http.StatusUnprocessableEntity, nil, fmt.Errorf(
					"Transaksi terpilih tidak dapat dihapus karena saldo akun %s akan menjadi negatif (Rp %d).",
					akunMap[akunID], nextSaldo,
				)
			}
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM transaksi WHERE id IN (`+placeholders+`)`, args...); err != nil {
			return http.StatusInternalServerError, nil, errors.New("Gagal menghapus transaksi terpilih.")
		}
		return http.StatusOK, map[string]any{
			"deleted": count,
			"message": fmt.Sprintf("%d transaksi berhasil dihapus.", count),
		}, nil
	})
}

func (s *appServer) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	sqlDump, err := dumpDatabaseSQL(ctx, s.db, s.isSQLite)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal membuat backup database.")
		return
	}

	filename := fmt.Sprintf("sikemas-backup-%s.sql", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/sql; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	_, _ = w.Write([]byte(sqlDump))
}

func (s *appServer) withLedgerTx(
	w http.ResponseWriter,
	r *http.Request,
	fn func(ctx context.Context, tx *sql.Tx) (int, any, error),
) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal memulai transaksi database.")
		return
	}
	defer tx.Rollback()

	status, payload, fnErr := fn(ctx, tx)
	if fnErr != nil {
		writeJSONError(w, status, fnErr.Error())
		return
	}
	if err := tx.Commit(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "Gagal menyelesaikan transaksi database.")
		return
	}
	writeJSON(w, status, payload)
}

func (s *appServer) fetchSummary(ctx context.Context) (RingkasanKas, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.id, a.nama,
			COALESCE(SUM(CASE WHEN t.jenis = 'keluar' THEN -t.nominal ELSE t.nominal END), 0) AS saldo,
			COALESCE(SUM(CASE WHEN t.jenis = 'modal_awal' THEN t.nominal ELSE 0 END), 0) AS total_modal,
			COALESCE(SUM(CASE WHEN t.jenis = 'masuk' THEN t.nominal ELSE 0 END), 0) AS total_masuk,
			COALESCE(SUM(CASE WHEN t.jenis = 'keluar' THEN t.nominal ELSE 0 END), 0) AS total_keluar,
			COUNT(t.id) AS jumlah
		FROM akun_kas a
		LEFT JOIN transaksi t ON t.akun_id = a.id
		GROUP BY a.id, a.nama
		ORDER BY a.id ASC
	`)
	if err != nil {
		return RingkasanKas{}, err
	}
	defer rows.Close()

	var summary RingkasanKas
	summary.Akun = make([]AkunKas, 0)
	for rows.Next() {
		var ak AkunKas
		var modal, masuk, keluar int64
		var count int
		if err := rows.Scan(&ak.ID, &ak.Nama, &ak.Saldo, &modal, &masuk, &keluar, &count); err != nil {
			return RingkasanKas{}, err
		}
		summary.Akun = append(summary.Akun, ak)
		summary.SaldoSaatIni += ak.Saldo
		summary.TotalModalAwal += modal
		summary.TotalMasuk += masuk
		summary.TotalKeluar += keluar
		summary.JumlahTransaksi += count
	}
	return summary, rows.Err()
}

func (s *appServer) fetchPeriodRecap(ctx context.Context, f ledgerFilter) (RekapPeriode, error) {
	whereSQL, args := buildFilterWhere(f)
	var recap RekapPeriode
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN jenis = 'modal_awal' THEN nominal ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN jenis = 'masuk' THEN nominal ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN jenis = 'keluar' THEN nominal ELSE 0 END), 0)
		FROM transaksi
	`+whereSQL, args...).Scan(&recap.TotalCocok, &recap.TotalModalAwal, &recap.TotalMasuk, &recap.TotalKeluar)
	if err != nil {
		return RekapPeriode{}, err
	}
	recap.SelisihBersih = recap.TotalModalAwal + recap.TotalMasuk - recap.TotalKeluar
	return recap, nil
}

func (s *appServer) fetchTransactionsPage(ctx context.Context, f ledgerFilter) ([]Transaksi, bool, error) {
	whereSQL, args := buildFilterWhere(f)
	args = append(args, f.Limit+1, f.Offset)

	query := `
		SELECT id, akun_id, akun_nama, jenis, nominal, keterangan, tanggal, saldo_setelah
		FROM (
			SELECT
				t.id, t.akun_id, a.nama AS akun_nama, t.jenis, t.nominal, t.keterangan, t.tanggal,
				SUM(CASE WHEN t.jenis = 'keluar' THEN -t.nominal ELSE t.nominal END)
					OVER (PARTITION BY t.akun_id ORDER BY t.tanggal ASC, t.id ASC) AS saldo_setelah
			FROM transaksi t
			JOIN akun_kas a ON a.id = t.akun_id
		) ledger
	` + whereSQL + ` ORDER BY tanggal DESC, id DESC LIMIT ? OFFSET ?`

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	items := make([]Transaksi, 0, f.Limit)
	for rows.Next() {
		var t Transaksi
		var jenisStr string
		var tgl sqlDate
		if err := rows.Scan(&t.ID, &t.AkunID, &t.AkunNama, &jenisStr, &t.Nominal, &t.Keterangan, &tgl, &t.SaldoSetelah); err != nil {
			return nil, false, err
		}
		t.Jenis = JenisTransaksi(jenisStr)
		t.Tanggal = tgl.str
		items = append(items, t)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	hasMore := len(items) > f.Limit
	if hasMore {
		items = items[:f.Limit]
	}
	return items, hasMore, nil
}

func parseFilter(r *http.Request) (ledgerFilter, error) {
	q := r.URL.Query()
	var f ledgerFilter

	if rawAkun := strings.TrimSpace(q.Get("akun_id")); rawAkun != "" && rawAkun != "semua" {
		id, err := parseID(rawAkun)
		if err != nil {
			return ledgerFilter{}, errors.New("Filter akun tidak valid.")
		}
		f.AkunID = id
	}

	f.Jenis = strings.TrimSpace(q.Get("jenis"))
	if f.Jenis != "" && f.Jenis != "semua" && !validJenis(JenisTransaksi(f.Jenis)) {
		return ledgerFilter{}, errors.New("Filter jenis tidak valid.")
	}

	f.Dari = strings.TrimSpace(q.Get("dari"))
	if f.Dari != "" {
		if _, err := time.Parse("2006-01-02", f.Dari); err != nil {
			return ledgerFilter{}, errors.New("Format tanggal 'dari' harus YYYY-MM-DD.")
		}
	}

	f.Sampai = strings.TrimSpace(q.Get("sampai"))
	if f.Sampai != "" {
		if _, err := time.Parse("2006-01-02", f.Sampai); err != nil {
			return ledgerFilter{}, errors.New("Format tanggal 'sampai' harus YYYY-MM-DD.")
		}
	}

	f.Query = strings.TrimSpace(q.Get("q"))
	f.Limit = 25
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 || v > 200 {
			return ledgerFilter{}, errors.New("Parameter limit harus antara 1 dan 200.")
		}
		f.Limit = v
	}

	if rawOffset := strings.TrimSpace(q.Get("offset")); rawOffset != "" {
		v, err := strconv.Atoi(rawOffset)
		if err != nil || v < 0 {
			return ledgerFilter{}, errors.New("Parameter offset tidak valid.")
		}
		f.Offset = v
	}
	return f, nil
}

func buildFilterWhere(f ledgerFilter) (string, []any) {
	var conds []string
	var args []any

	if f.AkunID > 0 {
		conds = append(conds, "akun_id = ?")
		args = append(args, f.AkunID)
	}
	if f.Jenis != "" && f.Jenis != "semua" {
		conds = append(conds, "jenis = ?")
		args = append(args, f.Jenis)
	}
	if f.Dari != "" {
		conds = append(conds, "tanggal >= ?")
		args = append(args, f.Dari)
	}
	if f.Sampai != "" {
		conds = append(conds, "tanggal <= ?")
		args = append(args, f.Sampai)
	}
	if f.Query != "" {
		conds = append(conds, "keterangan LIKE ? ESCAPE '!'")
		args = append(args, escapeLike(f.Query))
	}

	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func escapeLike(s string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return "%" + r.Replace(s) + "%"
}

func uniqueSortedIDs(ids ...int64) []int64 {
	var out []int64
	for _, id := range ids {
		if id > 0 && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

func (s *appServer) lockAccounts(ctx context.Context, tx *sql.Tx, akunIDs ...int64) (map[int64]string, error) {
	ids := uniqueSortedIDs(akunIDs...)
	if len(ids) == 0 {
		return map[int64]string{}, nil
	}

	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := tx.QueryContext(ctx, `SELECT id, nama FROM akun_kas WHERE id IN (`+placeholders+`) ORDER BY id ASC`+s.forUpdate(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[int64]string, len(ids))
	for rows.Next() {
		var id int64
		var nama string
		if err := rows.Scan(&id, &nama); err != nil {
			return nil, err
		}
		out[id] = nama
	}
	return out, rows.Err()
}

func (s *appServer) fetchLockedAccountBalances(ctx context.Context, tx *sql.Tx, akunIDs ...int64) (map[int64]int64, error) {
	ids := uniqueSortedIDs(akunIDs...)
	out := make(map[int64]int64, len(ids))
	if len(ids) == 0 {
		return out, nil
	}

	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT akun_id, COALESCE(SUM(CASE WHEN jenis = 'keluar' THEN -nominal ELSE nominal END), 0)
		FROM transaksi
		WHERE akun_id IN (`+placeholders+`)
		GROUP BY akun_id`+s.forUpdate(), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var akunID, saldo int64
		if err := rows.Scan(&akunID, &saldo); err != nil {
			return nil, err
		}
		out[akunID] = saldo
	}
	return out, rows.Err()
}

func delta(jenis JenisTransaksi, nominal int64) int64 {
	if jenis == JenisKeluar {
		return -nominal
	}
	return nominal
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errors.New("Format data JSON tidak valid.")
	}
	return nil
}

func parseAndValidateInput(w http.ResponseWriter, r *http.Request) (transaksiInput, error) {
	var in transaksiInput
	if err := decodeJSONBody(w, r, &in); err != nil {
		return transaksiInput{}, err
	}

	if in.AkunID == 0 {
		in.AkunID = 1
	}
	if in.AkunID < 0 {
		return transaksiInput{}, errors.New("Akun kas tidak valid.")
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

	in.Tanggal = normalizeTanggal(in.Tanggal)
	if in.Tanggal == "" {
		return transaksiInput{}, errors.New("Format tanggal harus YYYY-MM-DD.")
	}
	return in, nil
}

func normalizeTanggal(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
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

func sanitizeCSVCell(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	dk, err := pbkdf2.Key(sha256.New, password, salt, 100000, 32)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(salt) + "$" + hex.EncodeToString(dk), nil
}

func verifyPassword(password, stored string) bool {
	saltHex, hashHex, ok := strings.Cut(stored, "$")
	if !ok {
		return false
	}
	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	want, err := hex.DecodeString(hashHex)
	if err != nil {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, password, salt, 100000, len(want))
	if err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(got, want) == 1
}

func randomHex(numBytes int) (string, error) {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func isHTTPS(r *http.Request) bool {
	if envOrDefault("COOKIE_SECURE", "") == "true" {
		return true
	}
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || host == "" {
		return r.RemoteAddr
	}
	return host
}

type rateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newRateLimiter(max int, window time.Duration) *rateLimiter {
	return &rateLimiter{
		max:    max,
		window: window,
		hits:   make(map[string][]time.Time),
	}
}

func (l *rateLimiter) pruneLocked(key string, cutoff time.Time) []time.Time {
	prev := l.hits[key]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) == 0 {
		delete(l.hits, key)
		return nil
	}
	l.hits[key] = kept
	return kept
}

func (l *rateLimiter) allow(key string) bool {
	if l == nil {
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.pruneLocked(key, time.Now().Add(-l.window))) < l.max
}

func (l *rateLimiter) recordFailure(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cutoff := now.Add(-l.window)
	if len(l.hits) > 512 {
		for k := range l.hits {
			l.pruneLocked(k, cutoff)
		}
	}
	l.hits[key] = append(l.pruneLocked(key, cutoff), now)
}

func (l *rateLimiter) reset(key string) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

func dumpDatabaseSQL(ctx context.Context, db *sql.DB, sqliteFlag ...bool) (string, error) {
	sqliteMode := (len(sqliteFlag) > 0 && sqliteFlag[0]) || isSQLiteDriver(os.Getenv("DB_DRIVER"))
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var b strings.Builder
	if sqliteMode {
		b.WriteString("-- SiKeMas SQLite Backup: ")
		b.WriteString(time.Now().Format(time.RFC3339))
		b.WriteString("\nPRAGMA foreign_keys=OFF;\nBEGIN TRANSACTION;\n\n")
		for _, stmt := range sqliteSchemaTableStmts() {
			b.WriteString(stmt)
			b.WriteString(";\n")
		}
		b.WriteByte('\n')
	} else {
		b.WriteString("-- SiKeMas SQL Backup: ")
		b.WriteString(time.Now().Format(time.RFC3339))
		b.WriteString("\nSET FOREIGN_KEY_CHECKS=0;\n\n")
		b.WriteString(`CREATE TABLE IF NOT EXISTS akun_kas (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  nama VARCHAR(80) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_akun_nama (nama)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
`)
		b.WriteString(`CREATE TABLE IF NOT EXISTS transaksi (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  akun_id BIGINT UNSIGNED NOT NULL DEFAULT 1,
  jenis ENUM('modal_awal', 'masuk', 'keluar') NOT NULL,
  nominal BIGINT NOT NULL,
  keterangan VARCHAR(255) NOT NULL,
  tanggal DATE NOT NULL,
  PRIMARY KEY (id),
  INDEX idx_transaksi_akun_tanggal_id (akun_id, tanggal, id),
  INDEX idx_transaksi_tanggal_id (tanggal, id),
  CONSTRAINT chk_transaksi_nominal CHECK (nominal > 0),
  CONSTRAINT fk_transaksi_akun FOREIGN KEY (akun_id) REFERENCES akun_kas(id) ON UPDATE CASCADE ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
`)
	}

	esc := sqlEscape
	if sqliteMode {
		esc = sqliteEscape
	}

	akunRows, err := tx.QueryContext(ctx, `SELECT id, nama FROM akun_kas ORDER BY id ASC`)
	if err != nil {
		return "", err
	}
	for akunRows.Next() {
		var id int64
		var nama string
		if err := akunRows.Scan(&id, &nama); err != nil {
			akunRows.Close()
			return "", err
		}
		if sqliteMode {
			fmt.Fprintf(&b, "INSERT INTO akun_kas (id, nama) VALUES (%d, '%s') ON CONFLICT(id) DO UPDATE SET nama=excluded.nama;\n", id, esc(nama))
		} else {
			fmt.Fprintf(&b, "INSERT INTO akun_kas (id, nama) VALUES (%d, '%s') ON DUPLICATE KEY UPDATE nama=VALUES(nama);\n", id, esc(nama))
		}
	}
	if err := akunRows.Err(); err != nil {
		akunRows.Close()
		return "", err
	}
	akunRows.Close()

	txRows, err := tx.QueryContext(ctx, `SELECT id, akun_id, jenis, nominal, keterangan, tanggal FROM transaksi ORDER BY id ASC`)
	if err != nil {
		return "", err
	}
	for txRows.Next() {
		var id, akunID, nominal int64
		var jenis, ket string
		var tgl sqlDate
		if err := txRows.Scan(&id, &akunID, &jenis, &nominal, &ket, &tgl); err != nil {
			txRows.Close()
			return "", err
		}
		if sqliteMode {
			fmt.Fprintf(
				&b,
				"INSERT INTO transaksi (id, akun_id, jenis, nominal, keterangan, tanggal) VALUES (%d, %d, '%s', %d, '%s', '%s') ON CONFLICT(id) DO UPDATE SET akun_id=excluded.akun_id, jenis=excluded.jenis, nominal=excluded.nominal, keterangan=excluded.keterangan, tanggal=excluded.tanggal;\n",
				id, akunID, esc(jenis), nominal, esc(ket), tgl.str,
			)
		} else {
			fmt.Fprintf(
				&b,
				"INSERT INTO transaksi (id, akun_id, jenis, nominal, keterangan, tanggal) VALUES (%d, %d, '%s', %d, '%s', '%s') ON DUPLICATE KEY UPDATE akun_id=VALUES(akun_id), jenis=VALUES(jenis), nominal=VALUES(nominal), keterangan=VALUES(keterangan), tanggal=VALUES(tanggal);\n",
				id, akunID, esc(jenis), nominal, esc(ket), tgl.str,
			)
		}
	}
	if err := txRows.Err(); err != nil {
		txRows.Close()
		return "", err
	}
	txRows.Close()

	if sqliteMode {
		b.WriteString("\nCOMMIT;\nPRAGMA foreign_keys=ON;\n")
	} else {
		b.WriteString("\nSET FOREIGN_KEY_CHECKS=1;\n")
	}
	return b.String(), nil
}

func sqlEscape(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `'`, `\'`, "\n", `\n`, "\r", `\r`, "\x00", `\0`)
	return r.Replace(s)
}

func sqliteEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\x00", ""), `'`, `''`)
}

func runBackupOnce(ctx context.Context, db *sql.DB, sqliteMode bool, dir string, keepCount int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dump, err := dumpDatabaseSQL(ctx, db, sqliteMode)
	if err != nil {
		return err
	}
	outPath := filepath.Join(dir, fmt.Sprintf("sikemas-%s.sql", time.Now().Format("20060102-150405")))
	if err := os.WriteFile(outPath, []byte(dump), 0o600); err != nil {
		return err
	}

	matches, err := filepath.Glob(filepath.Join(dir, "sikemas-*.sql"))
	if err == nil && len(matches) > keepCount {
		sort.Strings(matches)
		for _, old := range matches[:len(matches)-keepCount] {
			_ = os.Remove(old)
		}
	}
	return nil
}

func startAutoBackup(ctx context.Context, db *sql.DB, sqliteMode bool, dir string, interval time.Duration) {
	todayPattern := filepath.Join(dir, "sikemas-"+time.Now().Format("20060102")+"-*.sql")
	if existing, _ := filepath.Glob(todayPattern); len(existing) == 0 {
		bctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		if err := runBackupOnce(bctx, db, sqliteMode, dir, 14); err != nil {
			log.Printf("gagal membuat backup awal: %v", err)
		}
		cancel()
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				bctx, cancel := context.WithTimeout(ctx, 10*time.Second)
				if err := runBackupOnce(bctx, db, sqliteMode, dir, 14); err != nil {
					log.Printf("gagal membuat backup berkala: %v", err)
				}
				cancel()
			}
		}
	}()
}

func openDB() (*sql.DB, error) {
	if isSQLiteDriver(os.Getenv("DB_DRIVER")) {
		dbPath := envOrDefault("SQLITE_PATH", "sikemas.db")
		if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, err
			}
		}
		db, err := sql.Open("sqlite", dbPath)
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for _, pragma := range []string{
			`PRAGMA foreign_keys = ON`,
			`PRAGMA busy_timeout = 5000`,
			`PRAGMA journal_mode = WAL`,
		} {
			if _, err := db.ExecContext(ctx, pragma); err != nil {
				db.Close()
				return nil, err
			}
		}
		if err := db.PingContext(ctx); err != nil {
			db.Close()
			return nil, err
		}
		return db, nil
	}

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

func sqliteSchemaTableStmts() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS akun_kas (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			nama TEXT NOT NULL UNIQUE
		)`,
		`CREATE TABLE IF NOT EXISTS transaksi (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			akun_id INTEGER NOT NULL DEFAULT 1,
			jenis TEXT NOT NULL CHECK (jenis IN ('modal_awal', 'masuk', 'keluar')),
			nominal INTEGER NOT NULL CHECK (nominal > 0),
			keterangan TEXT NOT NULL,
			tanggal TEXT NOT NULL,
			FOREIGN KEY (akun_id) REFERENCES akun_kas(id) ON UPDATE CASCADE ON DELETE RESTRICT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_transaksi_akun_tanggal_id ON transaksi (akun_id, tanggal, id)`,
		`CREATE INDEX IF NOT EXISTS idx_transaksi_tanggal_id ON transaksi (tanggal, id)`,
	}
}

func ensureSchema(db *sql.DB, sqliteFlag ...bool) error {
	sqliteMode := (len(sqliteFlag) > 0 && sqliteFlag[0]) || isSQLiteDriver(os.Getenv("DB_DRIVER"))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var stmts []string
	if sqliteMode {
		stmts = append(sqliteSchemaTableStmts(),
			`CREATE TABLE IF NOT EXISTS pengguna (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				username TEXT NOT NULL UNIQUE,
				password_hash TEXT NOT NULL
			)`,
			`CREATE TABLE IF NOT EXISTS sesi (
				token TEXT PRIMARY KEY,
				pengguna_id INTEGER NOT NULL,
				kedaluwarsa TEXT NOT NULL,
				FOREIGN KEY (pengguna_id) REFERENCES pengguna(id) ON DELETE CASCADE
			)`,
			`CREATE INDEX IF NOT EXISTS idx_sesi_kedaluwarsa ON sesi (kedaluwarsa)`,
		)
	} else {
		stmts = []string{
			`CREATE TABLE IF NOT EXISTS akun_kas (
				id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
				nama VARCHAR(80) NOT NULL,
				PRIMARY KEY (id),
				UNIQUE KEY uq_akun_nama (nama)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS transaksi (
				id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
				akun_id BIGINT UNSIGNED NOT NULL DEFAULT 1,
				jenis ENUM('modal_awal', 'masuk', 'keluar') NOT NULL,
				nominal BIGINT NOT NULL,
				keterangan VARCHAR(255) NOT NULL,
				tanggal DATE NOT NULL,
				PRIMARY KEY (id),
				INDEX idx_transaksi_akun_tanggal_id (akun_id, tanggal, id),
				INDEX idx_transaksi_tanggal_id (tanggal, id),
				CONSTRAINT chk_transaksi_nominal CHECK (nominal > 0),
				CONSTRAINT fk_transaksi_akun FOREIGN KEY (akun_id) REFERENCES akun_kas(id) ON UPDATE CASCADE ON DELETE RESTRICT
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS pengguna (
				id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
				username VARCHAR(60) NOT NULL,
				password_hash VARCHAR(255) NOT NULL,
				PRIMARY KEY (id),
				UNIQUE KEY uq_pengguna_username (username)
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
			`CREATE TABLE IF NOT EXISTS sesi (
				token VARCHAR(64) NOT NULL,
				pengguna_id BIGINT UNSIGNED NOT NULL,
				kedaluwarsa DATETIME NOT NULL,
				PRIMARY KEY (token),
				INDEX idx_sesi_kedaluwarsa (kedaluwarsa),
				CONSTRAINT fk_sesi_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna(id) ON DELETE CASCADE
			) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		}
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return err
		}
	}

	var akunCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM akun_kas`).Scan(&akunCount); err != nil {
		return err
	}
	if akunCount == 0 {
		if _, err := db.ExecContext(ctx, `INSERT INTO akun_kas (id, nama) VALUES (1, 'Kas Tunai'), (2, 'Rekening Bank')`); err != nil {
			return err
		}
	}

	if !sqliteMode {
		// Migrasi aman untuk tabel transaksi versi awal yang belum memiliki kolom akun_id
		var hasAkunID int
		if err := db.QueryRowContext(ctx, `
			SELECT COUNT(*)
			FROM information_schema.COLUMNS
			WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'transaksi' AND COLUMN_NAME = 'akun_id'
		`).Scan(&hasAkunID); err != nil {
			return err
		}
		if hasAkunID == 0 {
			if _, err := db.ExecContext(ctx, `
				ALTER TABLE transaksi
				ADD COLUMN akun_id BIGINT UNSIGNED NOT NULL DEFAULT 1 AFTER id,
				ADD INDEX idx_transaksi_akun_tanggal_id (akun_id, tanggal, id),
				ADD CONSTRAINT fk_transaksi_akun FOREIGN KEY (akun_id) REFERENCES akun_kas(id) ON UPDATE CASCADE ON DELETE RESTRICT
			`); err != nil {
				return err
			}
		}
	}

	var userCount int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pengguna`).Scan(&userCount); err != nil {
		return err
	}
	if userCount == 0 {
		hash, err := hashPassword(envOrDefault("AUTH_PASS", "sikemas123"))
		if err != nil {
			return err
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO pengguna (username, password_hash) VALUES (?, ?)`, envOrDefault("AUTH_USER", "admin"), hash); err != nil {
			return err
		}
	}
	return nil
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func loadEnvFile(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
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
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

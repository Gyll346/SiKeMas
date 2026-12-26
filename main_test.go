package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestValidationPasswordAndCSV(t *testing.T) {
	hash, err := hashPassword("rahasia123")
	if err != nil {
		t.Fatalf("hashPassword gagal: %v", err)
	}
	if !verifyPassword("rahasia123", hash) || verifyPassword("salah", hash) {
		t.Fatal("verifikasi password PBKDF2 tidak sesuai")
	}

	if sanitizeCSVCell("=SUM(A1:A2)") != "'=SUM(A1:A2)" {
		t.Fatal("formula CSV seharusnya dinetralkan")
	}

	req := httptest.NewRequest(http.MethodPost, "/api/transaksi", bytes.NewBufferString(`{"jenis":"keluar","nominal":5000,"keterangan":"   ","tanggal":"2026-11-30"}`))
	rec := httptest.NewRecorder()
	if _, err := parseAndValidateInput(rec, req); err == nil {
		t.Fatal("expected error when keterangan is blank for keluar")
	}

	reqOk := httptest.NewRequest(http.MethodPost, "/api/transaksi", bytes.NewBufferString(`{"akun_id":2,"jenis":"masuk","nominal":100000,"keterangan":"Tambahan modal pemilik","tanggal":"2026-11-30"}`))
	in, err := parseAndValidateInput(rec, reqOk)
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if in.AkunID != 2 || in.Nominal != 100000 || in.Jenis != JenisMasuk {
		t.Fatalf("unexpected parsed input: %+v", in)
	}
}

func TestSecurityHeadersCSRFRateLimiterAndTokenHash(t *testing.T) {
	if hashToken("abc") == "abc" || len(hashToken("abc")) != 64 {
		t.Fatal("hashToken harus menghasilkan SHA-256 hex 64 karakter")
	}

	lim := newRateLimiter(2, time.Minute)
	if !lim.allow("ip1") {
		t.Fatal("percobaan awal seharusnya diizinkan")
	}
	lim.recordFailure("ip1")
	lim.recordFailure("ip1")
	if lim.allow("ip1") {
		t.Fatal("percobaan melebihi batas seharusnya diblokir")
	}
	lim.reset("ip1")
	if !lim.allow("ip1") {
		t.Fatal("reset limiter gagal")
	}

	h := newAppServer(nil).routes()

	reqGet := httptest.NewRequest(http.MethodGet, "/login", nil)
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Header().Get("X-Frame-Options") != "DENY" ||
		recGet.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(recGet.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Fatalf("security headers belum lengkap: %+v", recGet.Header())
	}

	reqCSRF := httptest.NewRequest(http.MethodPost, "/api/login", bytes.NewBufferString(`{"username":"admin","password":"x"}`))
	reqCSRF.Host = "127.0.0.1:8080"
	reqCSRF.Header.Set("Origin", "https://evil.example")
	recCSRF := httptest.NewRecorder()
	h.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-origin POST harus ditolak 403, dapat %d", recCSRF.Code)
	}
}

func TestEndToEndWithIsolatedMariaDB(t *testing.T) {
	loadEnvFile(".env")
	testDB := strings.TrimSpace(os.Getenv("SIKEMAS_TEST_DB"))
	if testDB == "" {
		t.Skip("lewati test DB destruktif; set SIKEMAS_TEST_DB=sikemas_test agar database utama tidak terhapus")
	}
	if testDB == envOrDefault("DB_NAME", "sikemas") {
		t.Fatalf("SIKEMAS_TEST_DB tidak boleh sama dengan database utama (%s)", testDB)
	}
	t.Setenv("DB_DRIVER", "mysql")
	t.Setenv("DB_NAME", testDB)

	db, err := openDB()
	if err != nil {
		t.Fatalf("MariaDB harus aktif untuk test CRUD: %v", err)
	}
	defer db.Close()

	if err := ensureSchema(db, false); err != nil {
		t.Fatalf("ensureSchema gagal: %v", err)
	}
	clean := func() {
		_, _ = db.Exec(`DELETE FROM transaksi`)
		_, _ = db.Exec(`DELETE FROM sesi`)
		_, _ = db.Exec(`DELETE FROM akun_kas WHERE id > 2`)
	}
	clean()
	defer clean()

	runEndToEndSuite(t, db, false)
}

func TestEndToEndWithSQLite(t *testing.T) {
	t.Setenv("DB_DRIVER", "sqlite")
	t.Setenv("SQLITE_PATH", filepath.Join(t.TempDir(), "sikemas-test.db"))

	db, err := openDB()
	if err != nil {
		t.Fatalf("gagal membuka SQLite test DB: %v", err)
	}
	defer db.Close()

	if err := ensureSchema(db, true); err != nil {
		t.Fatalf("ensureSchema SQLite gagal: %v", err)
	}

	runEndToEndSuite(t, db, true)
}

func runEndToEndSuite(t *testing.T, db *sql.DB, sqliteMode bool) {
	t.Helper()
	srv := newAppServer(db, sqliteMode)
	h := srv.routes()

	// 1. Belum login harus ditolak (401)
	rUnauth := httptest.NewRequest(http.MethodGet, "/api/transaksi", nil)
	recUnauth := httptest.NewRecorder()
	h.ServeHTTP(recUnauth, rUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", recUnauth.Code)
	}

	// 2. Login sebagai admin
	loginBody := bytes.NewBufferString(`{"username":"admin","password":"sikemas123"}`)
	rLogin := httptest.NewRequest(http.MethodPost, "/api/login", loginBody)
	recLogin := httptest.NewRecorder()
	h.ServeHTTP(recLogin, rLogin)
	if recLogin.Code != http.StatusOK {
		t.Fatalf("login expected 200, got %d: %s", recLogin.Code, recLogin.Body.String())
	}
	cookies := recLogin.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after login")
	}
	var storedTokenCount int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sesi WHERE token = ?`, cookies[0].Value).Scan(&storedTokenCount); err != nil || storedTokenCount != 0 {
		t.Fatalf("token sesi mentah tidak boleh tersimpan di DB (count=%d err=%v)", storedTokenCount, err)
	}

	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 3. Modal awal 1.000.000 di Kas Tunai (akun_id = 1)
	r1 := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"akun_id":    1,
		"jenis":      "modal_awal",
		"nominal":    1000000,
		"keterangan": "Modal awal kas toko",
		"tanggal":    "2026-11-29",
	})
	if r1.Code != http.StatusCreated {
		t.Fatalf("POST modal_awal expected 201, got %d: %s", r1.Code, r1.Body.String())
	}

	// 4. Transfer 400.000 dari Kas Tunai (1) ke Rekening Bank (2)
	rTrf := doJSON(http.MethodPost, "/api/transfer", map[string]any{
		"dari_akun_id": 1,
		"ke_akun_id":   2,
		"nominal":      400000,
		"tanggal":      "2026-11-30",
		"keterangan":   "Setor tunai ke bank",
	})
	if rTrf.Code != http.StatusCreated {
		t.Fatalf("POST transfer expected 201, got %d: %s", rTrf.Code, rTrf.Body.String())
	}

	// 5. Pengeluaran di Kas Tunai melebihi sisa 600.000 harus ditolak (422)
	rOver := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"akun_id":    1,
		"jenis":      "keluar",
		"nominal":    700000,
		"keterangan": "Tes over per akun",
		"tanggal":    "2026-11-30",
	})
	if rOver.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for per-account overdraft, got %d: %s", rOver.Code, rOver.Body.String())
	}

	// 6. Pengeluaran sah 150.000 di Rekening Bank (2)
	rOut := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"akun_id":    2,
		"jenis":      "keluar",
		"nominal":    150000,
		"keterangan": "Bayar tagihan internet",
		"tanggal":    "2026-11-30",
	})
	if rOut.Code != http.StatusCreated {
		t.Fatalf("POST keluar bank expected 201, got %d: %s", rOut.Code, rOut.Body.String())
	}
	var createdOut struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rOut.Body.Bytes(), &createdOut)

	// 7. Filter tanggal 2026-11-30..2026-11-30 + pagination limit=2
	rList := doJSON(http.MethodGet, "/api/transaksi?dari=2026-11-30&sampai=2026-11-30&limit=2&offset=0", nil)
	if rList.Code != http.StatusOK {
		t.Fatalf("GET filtered list expected 200, got %d", rList.Code)
	}
	var listResp TransaksiListResponse
	if err := json.Unmarshal(rList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list error: %v", err)
	}
	if len(listResp.Items) != 2 || !listResp.HasMore || listResp.RekapPeriode.TotalCocok != 3 {
		t.Fatalf("unexpected pagination/recap: len=%d hasMore=%v recap=%+v", len(listResp.Items), listResp.HasMore, listResp.RekapPeriode)
	}
	// Total saldo: 1.000.000 - 150.000 = 850.000 (Kas Tunai 600.000, Rekening Bank 250.000)
	if listResp.Ringkasan.SaldoSaatIni != 850000 || listResp.Ringkasan.Akun[0].Saldo != 600000 || listResp.Ringkasan.Akun[1].Saldo != 250000 {
		t.Fatalf("unexpected ringkasan/akun balances: %+v", listResp.Ringkasan)
	}

	// 8. Ekspor CSV dan Backup SQL
	rCsv := doJSON(http.MethodGet, "/api/transaksi/export?akun_id=2", nil)
	if rCsv.Code != http.StatusOK || !strings.Contains(rCsv.Body.String(), "Bayar tagihan internet") {
		t.Fatalf("CSV export failed: code=%d body=%s", rCsv.Code, rCsv.Body.String())
	}
	rBackup := doJSON(http.MethodGet, "/api/backup", nil)
	if rBackup.Code != http.StatusOK || !strings.Contains(rBackup.Body.String(), "INSERT INTO transaksi") {
		t.Fatalf("SQL backup failed: code=%d", rBackup.Code)
	}

	// 9. Update & Delete
	rPut := doJSON(http.MethodPut, "/api/transaksi/"+strconv.FormatInt(createdOut.ID, 10), map[string]any{
		"akun_id":    2,
		"jenis":      "keluar",
		"nominal":    100000,
		"keterangan": "Bayar internet paket hemat",
		"tanggal":    "2026-11-30",
	})
	if rPut.Code != http.StatusOK {
		t.Fatalf("PUT expected 200, got %d: %s", rPut.Code, rPut.Body.String())
	}
	rDel := doJSON(http.MethodDelete, "/api/transaksi/"+strconv.FormatInt(createdOut.ID, 10), nil)
	if rDel.Code != http.StatusOK {
		t.Fatalf("DELETE expected 200, got %d", rDel.Code)
	}

	// 9b. Hapus massal atomik: gagal jika menyisakan saldo negatif, berhasil jika modal+keluar dihapus bersama
	rBulkModal := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"akun_id":    2,
		"jenis":      "modal_awal",
		"nominal":    200000,
		"keterangan": "Modal uji massal",
		"tanggal":    "2026-12-26",
	})
	var bm struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rBulkModal.Body.Bytes(), &bm)
	rBulkOut := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"akun_id":    2,
		"jenis":      "keluar",
		"nominal":    500000,
		"keterangan": "Keluar uji massal",
		"tanggal":    "2026-12-26",
	})
	var bo struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rBulkOut.Body.Bytes(), &bo)
	rBulkFail := doJSON(http.MethodPost, "/api/transaksi/bulk-delete", map[string]any{"ids": []int64{bm.ID}})
	if rBulkFail.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bulk delete overdraft expected 422, got %d: %s", rBulkFail.Code, rBulkFail.Body.String())
	}
	rBulkOk := doJSON(http.MethodPost, "/api/transaksi/bulk-delete", map[string]any{"ids": []int64{bm.ID, bo.ID}})
	if rBulkOk.Code != http.StatusOK {
		t.Fatalf("bulk delete pair expected 200, got %d: %s", rBulkOk.Code, rBulkOk.Body.String())
	}

	// 10. Tambah dan hapus akun kas (akun bertransaksi ditolak 409, akun kosong berhasil 200)
	rDelBusyAkun := doJSON(http.MethodDelete, "/api/akun/2", nil)
	if rDelBusyAkun.Code != http.StatusConflict {
		t.Fatalf("expected 409 deleting account with transactions, got %d: %s", rDelBusyAkun.Code, rDelBusyAkun.Body.String())
	}
	rAkunNew := doJSON(http.MethodPost, "/api/akun", map[string]any{"nama": "Dompet E-Wallet"})
	if rAkunNew.Code != http.StatusCreated {
		t.Fatalf("POST akun expected 201, got %d: %s", rAkunNew.Code, rAkunNew.Body.String())
	}
	var createdAkun struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(rAkunNew.Body.Bytes(), &createdAkun)
	rDelAkun := doJSON(http.MethodDelete, "/api/akun/"+strconv.FormatInt(createdAkun.ID, 10), nil)
	if rDelAkun.Code != http.StatusOK {
		t.Fatalf("DELETE empty akun expected 200, got %d: %s", rDelAkun.Code, rDelAkun.Body.String())
	}

	// 11. Ganti nama pengguna & password lewat PUT /api/me
	rBadPass := doJSON(http.MethodPut, "/api/me", map[string]any{
		"username":      "kasir_baru",
		"password_lama": "salah123",
	})
	if rBadPass.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong current password, got %d", rBadPass.Code)
	}
	rUpdateName := doJSON(http.MethodPut, "/api/me", map[string]any{
		"username":      "kasir_baru",
		"password_lama": "sikemas123",
	})
	if rUpdateName.Code != http.StatusOK {
		t.Fatalf("PUT /api/me rename expected 200, got %d: %s", rUpdateName.Code, rUpdateName.Body.String())
	}
	rUpdateBoth := doJSON(http.MethodPut, "/api/me", map[string]any{
		"username":      "admin",
		"password_lama": "sikemas123",
		"password_baru": "barupass123",
	})
	if rUpdateBoth.Code != http.StatusOK {
		t.Fatalf("PUT /api/me update both expected 200, got %d: %s", rUpdateBoth.Code, rUpdateBoth.Body.String())
	}
	rRestorePass := doJSON(http.MethodPut, "/api/me", map[string]any{
		"username":      "admin",
		"password_lama": "barupass123",
		"password_baru": "sikemas123",
	})
	if rRestorePass.Code != http.StatusOK {
		t.Fatalf("restore default admin password expected 200, got %d: %s", rRestorePass.Code, rRestorePass.Body.String())
	}

	// 12. Rate limit login setelah 5 kegagalan beruntun (429)
	for i := 0; i < 5; i++ {
		rFail := doJSON(http.MethodPost, "/api/login", map[string]any{"username": "admin", "password": "salah"})
		if rFail.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 on attempt %d, got %d", i+1, rFail.Code)
		}
	}
	rBlocked := doJSON(http.MethodPost, "/api/login", map[string]any{"username": "admin", "password": "salah"})
	if rBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after 5 failed logins, got %d", rBlocked.Code)
	}
}

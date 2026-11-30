package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestValidationAndBalanceMath(t *testing.T) {
	if formatRupiah(1500000) != "1.500.000" {
		t.Fatalf("unexpected formatRupiah: %s", formatRupiah(1500000))
	}

	req := httptest.NewRequest(http.MethodPost, "/api/transaksi", bytes.NewBufferString(`{"jenis":"keluar","nominal":5000,"keterangan":"   ","tanggal":"2026-11-28"}`))
	rec := httptest.NewRecorder()
	if _, err := parseAndValidateInput(rec, req); err == nil {
		t.Fatal("expected error when keterangan is blank for keluar")
	}

	reqOk := httptest.NewRequest(http.MethodPost, "/api/transaksi", bytes.NewBufferString(`{"jenis":"masuk","nominal":100000,"keterangan":"Tambahan modal pemilik","tanggal":"2026-11-28"}`))
	in, err := parseAndValidateInput(rec, reqOk)
	if err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}
	if in.Nominal != 100000 || in.Jenis != JenisMasuk {
		t.Fatalf("unexpected parsed input: %+v", in)
	}
}

func TestEndToEndCRUDWithMariaDB(t *testing.T) {
	loadEnvFile(".env")
	testDB := strings.TrimSpace(os.Getenv("SIKEMAS_TEST_DB"))
	if testDB == "" {
		t.Skip("lewati test DB destruktif; set SIKEMAS_TEST_DB=sikemas_test agar database utama tidak terhapus")
	}
	if testDB == envOrDefault("DB_NAME", "sikemas") {
		t.Fatalf("SIKEMAS_TEST_DB tidak boleh sama dengan database utama (%s)", testDB)
	}
	t.Setenv("DB_NAME", testDB)

	db, err := openDB()
	if err != nil {
		t.Fatalf("MariaDB harus aktif untuk test CRUD: %v", err)
	}
	defer db.Close()

	if err := ensureSchema(db); err != nil {
		t.Fatalf("ensureSchema gagal: %v", err)
	}
	if _, err := db.Exec(`DELETE FROM transaksi`); err != nil {
		t.Fatalf("gagal membersihkan tabel transaksi untuk test: %v", err)
	}
	defer func() {
		_, _ = db.Exec(`DELETE FROM transaksi`)
	}()

	srv := &appServer{db: db}
	h := srv.routes()

	doJSON := func(method, path string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 1. Input Modal Awal 1.000.000
	r1 := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"jenis":      "modal_awal",
		"nominal":    1000000,
		"keterangan": "Modal awal kas toko",
		"tanggal":    "2026-11-28",
	})
	if r1.Code != http.StatusCreated {
		t.Fatalf("POST modal_awal expected 201, got %d: %s", r1.Code, r1.Body.String())
	}

	// 2. Pengeluaran melebihi saldo harus ditolak (422)
	rOver := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"jenis":      "keluar",
		"nominal":    1200000,
		"keterangan": "Pembelian alat",
		"tanggal":    "2026-11-28",
	})
	if rOver.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for overdraft, got %d: %s", rOver.Code, rOver.Body.String())
	}

	// 3. Keluarkan uang 350.000 dengan alasan
	r2 := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"jenis":      "keluar",
		"nominal":    350000,
		"keterangan": "Beli bahan baku kemasan",
		"tanggal":    "2026-11-28",
	})
	if r2.Code != http.StatusCreated {
		t.Fatalf("POST keluar expected 201, got %d: %s", r2.Code, r2.Body.String())
	}
	var created2 struct {
		ID int64 `json:"id"`
	}
	_ = json.Unmarshal(r2.Body.Bytes(), &created2)

	// 4. Tambah saldo 250.000 dengan sumber asal uang
	r3 := doJSON(http.MethodPost, "/api/transaksi", map[string]any{
		"jenis":      "masuk",
		"nominal":    250000,
		"keterangan": "Penjualan tunai sore",
		"tanggal":    "2026-11-28",
	})
	if r3.Code != http.StatusCreated {
		t.Fatalf("POST masuk expected 201, got %d: %s", r3.Code, r3.Body.String())
	}

	// 5. Update transaksi keluar dari 350.000 -> 400.000
	rPut := doJSON(http.MethodPut, "/api/transaksi/"+strconv.FormatInt(created2.ID, 10), map[string]any{
		"jenis":      "keluar",
		"nominal":    400000,
		"keterangan": "Beli bahan baku kemasan dan lakban",
		"tanggal":    "2026-11-28",
	})
	if rPut.Code != http.StatusOK {
		t.Fatalf("PUT expected 200, got %d: %s", rPut.Code, rPut.Body.String())
	}

	// 6. Read & cek saldo: 1.000.000 - 400.000 + 250.000 = 850.000
	rList := doJSON(http.MethodGet, "/api/transaksi", nil)
	if rList.Code != http.StatusOK {
		t.Fatalf("GET expected 200, got %d", rList.Code)
	}
	var listResp TransaksiListResponse
	if err := json.Unmarshal(rList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list error: %v", err)
	}
	if listResp.Ringkasan.SaldoSaatIni != 850000 || listResp.Ringkasan.JumlahTransaksi != 3 {
		t.Fatalf("unexpected ringkasan: %+v", listResp.Ringkasan)
	}

	// 7. Delete transaksi keluar, saldo jadi 1.250.000
	rDel := doJSON(http.MethodDelete, "/api/transaksi/"+strconv.FormatInt(created2.ID, 10), nil)
	if rDel.Code != http.StatusOK {
		t.Fatalf("DELETE expected 200, got %d: %s", rDel.Code, rDel.Body.String())
	}

	rAfterDel := doJSON(http.MethodGet, "/api/transaksi", nil)
	_ = json.Unmarshal(rAfterDel.Body.Bytes(), &listResp)
	if listResp.Ringkasan.SaldoSaatIni != 1250000 || listResp.Ringkasan.JumlahTransaksi != 2 {
		t.Fatalf("unexpected ringkasan after delete: %+v", listResp.Ringkasan)
	}
}

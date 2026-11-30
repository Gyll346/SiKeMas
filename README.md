# SiKeMas

Aplikasi CRUD pencatatan keluar masuk uang kas berbasis **Go** (dijalankan di server lokal), **MariaDB**, dan **phpMyAdmin** (dijalankan melalui Docker).

## Fitur Utama

- **Autentikasi Session/Cookie:** login menggunakan akun default (`admin` / `sikemas123`) serta fitur **Ubah Akun** untuk mengganti nama pengguna dan password dari UI.
- **Multi-Akun Kas & Transfer:** pisahkan saldo antara **Kas Tunai**, **Rekening Bank**, atau akun kas tambahan lain, serta transfer saldo antar akun secara atomik.
- **Pencatatan Kas:** input **Modal Awal**, **Tambah Saldo** (dengan sumber asal uang), dan **Keluarkan Uang** (dengan alasan penggunaan dan proteksi agar saldo akun tidak negatif).
- **Filter Rentang Tanggal, Pencarian & Rekap Periode:** filter berdasarkan akun, jenis, kata kunci, dan rentang tanggal (`dari` hingga `sampai`) beserta rekap masuk/keluar/neto periode.
- **Pagination & Ekspor CSV:** tabel riwayat dimuat bertahap (`LIMIT/OFFSET`) dengan tombol muat lebih banyak dan ekspor hasil filter ke file `.csv`.
- **Backup Otomatis & Manual:** server Go membuat snapshot SQL harian ke folder `backups/` secara berkala, tersedia tombol **Unduh Backup** di aplikasi, serta skrip `scripts/backup.ps1` berbasis `mariadb-dump`.

## Menjalankan Aplikasi

1. Jalankan MariaDB dan phpMyAdmin melalui Docker:

```bash
docker compose up -d
```

2. Jalankan server Go di lokal:

```bash
go run .
```

3. Akses aplikasi di `http://localhost:8080` dan masuk dengan akun default:
   - Username: `admin`
   - Password: `sikemas123`

4. (Opsional) Menjalankan backup `mariadb-dump` manual atau lewat Task Scheduler:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\backup.ps1
```

## Menjalankan Pengujian

Pengujian unit berjalan aman tanpa menyentuh database utama:

```bash
go test -v ./...
```

Untuk menjalankan pengujian integrasi penuh terhadap MariaDB pada database terpisah (`sikemas_test`), pastikan container `sikemas-mariadb` aktif lalu jalankan:

```powershell
$env:SIKEMAS_TEST_DB="sikemas_test"; go test -v ./...
```

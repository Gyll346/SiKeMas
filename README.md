# SiKeMas

Aplikasi CRUD pencatatan keluar masuk uang kas berbasis **Go** (server lokal + **MariaDB** via Docker, atau mode **Desktop Windows offline** dengan **Wails + SQLite**), serta tersedia sebagai aplikasi **Android APK offline**.

- **Unduh APK Android (Versi saat ini: `v1.2.0`):** [Download dari GitHub Releases](https://github.com/Gyll346/SiKeMas/releases/latest) (file `SiKeMas-v1.2.0.apk`)
- **Unduh Desktop Windows (`.exe` offline, Versi `v1.2.0`):** file `SiKeMas-v1.2.0.exe` (via **GitHub Releases**), langsung berjalan tanpa Docker/MariaDB (database SQLite disimpan di `%AppData%\SiKeMas\sikemas.db`).

## Fitur Utama

- **Autentikasi Session/Cookie:** login menggunakan akun default (`admin` / `sikemas123`) serta fitur **Ubah Akun** untuk mengganti nama pengguna dan password dari UI.
- **Multi-Akun Kas & Transfer:** pisahkan saldo antara **Kas Tunai**, **Rekening Bank**, atau akun kas tambahan lain, serta transfer saldo antar akun secara atomik.
- **Pencatatan Kas:** input **Modal Awal**, **Tambah Saldo** (dengan sumber asal uang), dan **Keluarkan Uang** (dengan alasan penggunaan dan proteksi agar saldo akun tidak negatif).
- **Filter Rentang Tanggal, Pencarian & Rekap Periode:** filter berdasarkan akun, jenis, kata kunci, dan rentang tanggal (`dari` hingga `sampai`) beserta rekap masuk/keluar/neto periode.
- **Pagination & Ekspor CSV:** tabel riwayat memakai pagination bernomor halaman (`10` baris per halaman via `LIMIT/OFFSET`) serta ekspor hasil filter ke file `.csv`.
- **Backup Otomatis & Manual:** server Go membuat snapshot SQL harian ke folder `backups/` secara berkala, serta tersedia skrip `scripts/backup.ps1` berbasis `mariadb-dump` (endpoint `GET /api/backup` tetap tersedia untuk developer).

## Menjalankan Aplikasi

1. Jalankan MariaDB dan phpMyAdmin melalui Docker:

```bash
docker compose up -d
```

2. Jalankan server Go di lokal:

```bash
go run .
```

3. Akses aplikasi lokal di `http://127.0.0.1:8080` (atau `http://localhost:8080`) dan masuk dengan akun default:
   - Username: `admin`
   - Password: `sikemas123` (segera ubah lewat menu **Ubah Akun** setelah login)
   - Untuk phpMyAdmin (`http://127.0.0.1:8081`), login dengan user DB `sikemas` / `sikemas123` (atau atur kredensial khusus lewat file `.env`).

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

## Build Aplikasi Android (APK Offline)

Antarmuka di folder `web/` juga dibungkus menggunakan Capacitor agar dapat berjalan 100% offline di Android (data disimpan di IndexedDB perangkat, ekspor CSV memakai penyimpanan/bagikan Android) tanpa mengganggu server Go lokal.

```powershell
npx.cmd cap sync android
.\android\gradlew.bat -p android assembleRelease --no-daemon
```

File hasil build berada di `android\app\build\outputs\apk\release\app-release.apk` (dan salinan rilis di `dist-apk\SiKeMas-v1.2.0.apk`, ter-ignore dari Git agar riwayat repo tetap ringan). Untuk membagikan versi terbaru, unggah file `.apk` tersebut ke **GitHub Releases** pada tag rilis (misalnya `v1.2.0`).

**Penting untuk update versi:** simpan file `android\sikemas-release.keystore` dan `android\keystore.properties` (tidak ikut ter-commit di git). Saat merilis pembaruan berikutnya, naikkan `versionCode` dan `versionName` di `android\app\build.gradle` lalu sign dengan keystore yang sama agar data kas pengguna tidak hilang saat menimpa `.apk` lama.

## Build Aplikasi Desktop Windows (Wails + SQLite Offline)

Mode desktop memakai **Wails v2** + **SQLite** pure-Go (`modernc.org/sqlite`) sehingga langsung berjalan offline di Windows tanpa Docker maupun MariaDB:

```powershell
wails build -s -clean
```

File hasil build berada di `build\bin\SiKeMas.exe` (salinan rilis di `dist-desktop\SiKeMas-v1.2.0.exe`). Data kas desktop dan backup otomatis tersimpan terpisah di `%AppData%\SiKeMas\` sehingga tetap aman saat meng-update file `.exe`.

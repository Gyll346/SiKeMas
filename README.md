# SiKeMas

Aplikasi CRUD pencatatan keluar masuk uang kas berbasis **Go** (dijalankan di server lokal), **MariaDB**, dan **phpMyAdmin** (dijalankan melalui Docker).

## Fitur Utama

- Input **Modal Awal** kas.
- Catat **Uang Keluar** dengan alasan penggunaan uang.
- Catat **Tambah Saldo (Uang Masuk)** dengan keterangan asal uang.
- Lihat ringkasan saldo saat ini, total modal awal, total masuk, total keluar, dan saldo berjalan per transaksi.
- Filter jenis transaksi, pencarian keterangan, ubah (`PUT`), dan hapus (`DELETE`) transaksi dengan proteksi agar saldo tidak menjadi negatif.

## Menjalankan Aplikasi

1. Jalankan MariaDB dan phpMyAdmin melalui Docker:

```bash
docker compose up -d
```

2. Jalankan server Go di lokal:

```bash
go run .
```

3. Akses aplikasi:

- Aplikasi SiKeMas: `http://localhost:8080`
- phpMyAdmin: `http://localhost:8081` (database `sikemas`, user `sikemas`, password `sikemas123`)

## Menjalankan Pengujian

Pastikan container `sikemas-mariadb` aktif lalu jalankan:

```bash
go test -v ./...
```

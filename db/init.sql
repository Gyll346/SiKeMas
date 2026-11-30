CREATE DATABASE IF NOT EXISTS sikemas
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

CREATE DATABASE IF NOT EXISTS sikemas_test
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

GRANT ALL PRIVILEGES ON sikemas_test.* TO 'sikemas'@'%';

USE sikemas;

CREATE TABLE IF NOT EXISTS akun_kas (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  nama VARCHAR(80) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_akun_nama (nama)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO akun_kas (id, nama) VALUES
  (1, 'Kas Tunai'),
  (2, 'Rekening Bank');

CREATE TABLE IF NOT EXISTS transaksi (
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
  CONSTRAINT fk_transaksi_akun FOREIGN KEY (akun_id) REFERENCES akun_kas(id)
    ON UPDATE CASCADE ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS pengguna (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  username VARCHAR(60) NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_pengguna_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sesi (
  token VARCHAR(64) NOT NULL,
  pengguna_id BIGINT UNSIGNED NOT NULL,
  kedaluwarsa DATETIME NOT NULL,
  PRIMARY KEY (token),
  INDEX idx_sesi_kedaluwarsa (kedaluwarsa),
  CONSTRAINT fk_sesi_pengguna FOREIGN KEY (pengguna_id) REFERENCES pengguna(id)
    ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

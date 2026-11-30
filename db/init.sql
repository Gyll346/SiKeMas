CREATE DATABASE IF NOT EXISTS sikemas
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

CREATE DATABASE IF NOT EXISTS sikemas_test
  CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

GRANT ALL PRIVILEGES ON sikemas_test.* TO 'sikemas'@'%';

USE sikemas;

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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

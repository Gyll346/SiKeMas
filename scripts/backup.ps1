param(
  [string]$BackupDir = "backups",
  [int]$KeepCount = 14
)

$ErrorActionPreference = "Stop"
if (-not (Test-Path $BackupDir)) {
  New-Item -ItemType Directory -Path $BackupDir | Out-Null
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$outFile = Join-Path $BackupDir "sikemas-$stamp.sql"

docker exec sikemas-mariadb mariadb-dump --single-transaction -usikemas -psikemas123 sikemas | Set-Content -Path $outFile -Encoding UTF8

Get-ChildItem -Path $BackupDir -Filter "sikemas-*.sql" |
  Sort-Object LastWriteTime -Descending |
  Select-Object -Skip $KeepCount |
  Remove-Item -Force

Write-Output "Backup tersimpan: $outFile"

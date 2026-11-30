param(
  [string]$BackupDir = "backups",
  [int]$KeepCount = 14
)

$ErrorActionPreference = "Stop"

$cfg = @{
  DB_USER = "sikemas"
  DB_PASS = "sikemas123"
  DB_NAME = "sikemas"
}
if (Test-Path ".env") {
  Get-Content ".env" | ForEach-Object {
    $line = $_.Trim()
    if ($line -and -not $line.StartsWith("#") -and $line.Contains("=")) {
      $k, $v = $line.Split("=", 2)
      $k = $k.Trim()
      $v = $v.Trim().Trim('"', "'")
      if ($cfg.ContainsKey($k) -and $v) { $cfg[$k] = $v }
    }
  }
}

if (-not (Test-Path $BackupDir)) {
  New-Item -ItemType Directory -Path $BackupDir | Out-Null
}

$stamp = Get-Date -Format "yyyyMMdd-HHmmss"
$outFile = Join-Path $BackupDir "sikemas-$stamp.sql"

docker exec -e ("MYSQL_PWD=" + $cfg.DB_PASS) sikemas-mariadb mariadb-dump --single-transaction -u $cfg.DB_USER $cfg.DB_NAME | Set-Content -Path $outFile -Encoding UTF8

Get-ChildItem -Path $BackupDir -Filter "sikemas-*.sql" |
  Sort-Object LastWriteTime -Descending |
  Select-Object -Skip $KeepCount |
  Remove-Item -Force

Write-Output "Backup tersimpan: $outFile"

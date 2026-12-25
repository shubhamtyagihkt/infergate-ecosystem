# Downloads the infergate launcher for Windows, verifies it and runs it.
# Arguments are passed on to the launcher.
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$base = 'https://github.com/shubhamtyagihkt/infergate-ecosystem/releases/latest/download'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "infergate_windows_$arch.exe"
Invoke-WebRequest -UseBasicParsing "$base/$asset" -OutFile infergate.exe
Invoke-WebRequest -UseBasicParsing "$base/SHA256SUMS" -OutFile SHA256SUMS
$line = Get-Content SHA256SUMS | Where-Object { ($_ -split '\s+')[1] -eq $asset }
Remove-Item SHA256SUMS
if (-not $line -or (Get-FileHash infergate.exe -Algorithm SHA256).Hash -ne ($line -split '\s+')[0]) {
    Remove-Item infergate.exe
    throw "checksum mismatch for $asset"
}
.\infergate.exe @args

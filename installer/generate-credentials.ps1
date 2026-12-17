param(
    [Parameter(Mandatory = $true)][string]$AppDir
)

$ErrorActionPreference = "Stop"

$envPath = Join-Path $AppDir ".env"
if (Test-Path $envPath) {
    exit 0
}

$rng = [System.Security.Cryptography.RNGCryptoServiceProvider]::new()

$passwordBytes = New-Object byte[] 18
$rng.GetBytes($passwordBytes)
$password = [Convert]::ToBase64String($passwordBytes) -replace '[^a-zA-Z0-9]', ''

$jwtBytes = New-Object byte[] 32
$rng.GetBytes($jwtBytes)
$jwtSecret = -join ($jwtBytes | ForEach-Object { $_.ToString("x2") })

@"
WHISDOM_ADMIN_EMAIL=admin@whisdom.local
WHISDOM_ADMIN_PASSWORD=$password
WHISDOM_JWT_SECRET=$jwtSecret
"@ | Set-Content -Encoding ascii -Path $envPath

@"
Whisdom login
-------------
URL:      http://127.0.0.1:8081/
Email:    admin@whisdom.local
Password: $password

These stay the same every time you start Whisdom (stored in the .env file
next to whisdom-server.exe in this folder). Keep this file, or the .env
file, somewhere safe.
"@ | Set-Content -Encoding ascii -Path (Join-Path $AppDir "README-first-run.txt")

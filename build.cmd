@echo off
rem Builds Forge.exe and Forge-Setup.exe (needs Go 1.24+; dependencies are vendored).
rem Optional signing: set FORGE_PFX=path\to\certificate.pfx and FORGE_PFX_PASSWORD=...
rem (needs signtool from the Windows SDK on PATH).
setlocal
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
set FLAGS=-trimpath -mod=vendor -ldflags "-H windowsgui -s -w"

go build %FLAGS% -o Forge.exe .\cmd\forge || exit /b 1
if defined FORGE_PFX signtool sign /f "%FORGE_PFX%" /p "%FORGE_PFX_PASSWORD%" /fd sha256 /tr http://timestamp.digicert.com /td sha256 /d "Forge" Forge.exe || exit /b 1

set GOOS=
set GOARCH=
go run -mod=vendor .\cmd\mkpayload Forge.exe cmd\setup\payload\Forge.exe.gz || exit /b 1
set GOOS=windows
set GOARCH=amd64
go build %FLAGS% -o Forge-Setup.exe .\cmd\setup || exit /b 1
if defined FORGE_PFX signtool sign /f "%FORGE_PFX%" /p "%FORGE_PFX_PASSWORD%" /fd sha256 /tr http://timestamp.digicert.com /td sha256 /d "Forge Setup" Forge-Setup.exe || exit /b 1

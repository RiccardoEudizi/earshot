# Builds the Windows app with the cgo dependencies (sherpa-onnx, malgo, llama.cpp).
# Run it on Windows from the project root, in PowerShell:
#
#   .\scripts\build-windows.ps1
#
# Prerequisites:
#   - Go 1.27.3 or later
#   - MSYS2 with the UCRT64 toolchain (pacman -S mingw-w64-ucrt-x86_64-gcc)
#
# The sherpa, llama.cpp and CrispASR DLLs ship in resources/ and are copied
# next to the executable by mygo build, so the app runs without a separate
# runtime install.

$ErrorActionPreference = "Stop"

$msys = "C:\msys64\ucrt64\bin"
if (-not (Test-Path $msys)) {
    throw "MSYS2 UCRT64 not found at $msys. Install it, or edit this script."
}

$env:CGO_ENABLED = "1"
$env:PATH = "$msys;$env:PATH"
$env:CC  = Join-Path $msys "gcc.exe"
$env:CXX = Join-Path $msys "g++.exe"
$env:AR  = Join-Path $msys "ar.exe"

Write-Host "Building Earshot for Windows (cgo enabled)..."
go tool mygo build -platform windows/amd64 @args

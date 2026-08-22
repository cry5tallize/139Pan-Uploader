param(
    [ValidateSet("Windows", "Linux", "All")]
    [string]$Target = "All",
    [string]$OutputDirectory = "release",
    [switch]$SkipInstall,
    [switch]$SkipUPX
)

$ErrorActionPreference = "Stop"
[Console]::OutputEncoding = [System.Text.UTF8Encoding]::new($false)

$root = $PSScriptRoot
$web = Join-Path $root "web"
$releaseDirectory = Join-Path $root $OutputDirectory

function Write-Stage {
    param([string]$Message)
    Write-Host "`n========== $Message ==========" -ForegroundColor Cyan
}

function Write-Info {
    param([string]$Message)
    Write-Host "[信息] $Message" -ForegroundColor DarkGray
}

function Invoke-Checked {
    param(
        [string]$Command,
        [string[]]$Arguments
    )

    Write-Info "执行：$Command $($Arguments -join ' ')"
    & $Command @Arguments | Out-Host
    if ($LASTEXITCODE -ne 0) {
        throw "命令 $Command 执行失败，退出码：$LASTEXITCODE"
    }
}

function Format-FileSize {
    param([long]$Bytes)
    if ($Bytes -ge 1MB) {
        return "{0:N2} MiB" -f ($Bytes / 1MB)
    }
    return "{0:N2} KiB" -f ($Bytes / 1KB)
}

function Build-GoTarget {
    param(
        [string]$GOOS,
        [string]$OutputName,
        [string]$DisplayName
    )

    $outputPath = Join-Path $releaseDirectory $OutputName
    Write-Stage "编译 $DisplayName 产物"
    Write-Info "目标平台：$GOOS/amd64"
    Write-Info "输出文件：$outputPath"

    if (Test-Path -LiteralPath $outputPath) {
        Write-Info "删除旧产物"
        Remove-Item -LiteralPath $outputPath -Force
    }

    $previousGOOS = $env:GOOS
    $previousGOARCH = $env:GOARCH
    $previousCGO = $env:CGO_ENABLED
    try {
        $env:GOOS = $GOOS
        $env:GOARCH = "amd64"
        $env:CGO_ENABLED = "0"
        Invoke-Checked -Command "go" -Arguments @(
            "build",
            "-tags", "embedweb",
            "-trimpath",
            "-ldflags=-s -w",
            "-o", $outputPath,
            "."
        )
    }
    finally {
        $env:GOOS = $previousGOOS
        $env:GOARCH = $previousGOARCH
        $env:CGO_ENABLED = $previousCGO
    }

    $beforeSize = (Get-Item -LiteralPath $outputPath).Length
    Write-Info "Go 编译完成，文件大小：$(Format-FileSize $beforeSize)"

    if ($SkipUPX) {
        Write-Info "已跳过 UPX 压缩"
        return $outputPath
    }

    Write-Stage "使用 UPX -9 压缩 $DisplayName 产物"
    Invoke-Checked -Command "upx" -Arguments @("-9", $outputPath)
    $afterSize = (Get-Item -LiteralPath $outputPath).Length
    $savedPercent = if ($beforeSize -gt 0) {
        [math]::Round((1 - $afterSize / $beforeSize) * 100, 1)
    }
    else {
        0
    }
    Write-Info "压缩完成：$(Format-FileSize $beforeSize) -> $(Format-FileSize $afterSize)，减少 $savedPercent%"
    return $outputPath
}

Write-Stage "检查编译环境"
foreach ($command in @("pnpm", "go")) {
    if (-not (Get-Command $command -ErrorAction SilentlyContinue)) {
        throw "未在 PATH 中找到 $command"
    }
}
if (-not $SkipUPX -and -not (Get-Command "upx" -ErrorAction SilentlyContinue)) {
    throw "未在 PATH 中找到 upx。请安装 UPX，或使用 -SkipUPX 跳过压缩"
}
Write-Info "目标平台：$Target"
Write-Info "发布目录：$releaseDirectory"

Write-Stage "准备前端依赖"
Push-Location $web
try {
    if ($SkipInstall) {
        Write-Info "已跳过 pnpm install"
    }
    else {
        Invoke-Checked -Command "pnpm" -Arguments @("install", "--frozen-lockfile")
    }

    Write-Stage "编译前端生产产物"
    Invoke-Checked -Command "pnpm" -Arguments @("run", "build")
}
finally {
    Pop-Location
}

if (-not (Test-Path -LiteralPath $releaseDirectory)) {
    New-Item -ItemType Directory -Path $releaseDirectory | Out-Null
}

# 统一 Windows 发布文件名，避免用户继续启动目录中遗留的旧产物。
$legacyWindowsOutput = Join-Path $releaseDirectory "139Pan-Manager-windows-amd64.exe"
if (Test-Path -LiteralPath $legacyWindowsOutput) {
    Write-Info "删除旧 Windows 产物：$legacyWindowsOutput"
    Remove-Item -LiteralPath $legacyWindowsOutput -Force
}

$artifacts = @()
Push-Location $root
try {
    if ($Target -eq "Windows" -or $Target -eq "All") {
        $artifacts += Build-GoTarget -GOOS "windows" -OutputName "139Pan-Manager.exe" -DisplayName "Windows"
    }
    if ($Target -eq "Linux" -or $Target -eq "All") {
        $artifacts += Build-GoTarget -GOOS "linux" -OutputName "139Pan-Manager-linux-amd64" -DisplayName "Linux"
    }
}
finally {
    Pop-Location
}

Write-Stage "全部编译完成"
foreach ($artifact in $artifacts) {
    $size = (Get-Item -LiteralPath $artifact).Length
    Write-Host "[产物] $artifact ($(Format-FileSize $size))" -ForegroundColor Green
}

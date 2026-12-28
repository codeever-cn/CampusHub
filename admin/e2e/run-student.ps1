#requires -Version 7.4
# 在新进程执行，配置和演示凭据仅在本次运行中有效。
param(
    [string] $HBuilderX = $env:HBUILDERX_HOME,
    [ValidateSet('chrome','msedge')] [string] $Browser = 'chrome'
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\..')).Path
if (!$HBuilderX) { throw '请通过 -HBuilderX 或 HBUILDERX_HOME 指定 HBuilderX 安装目录' }
foreach ($tool in 'node','go','initdb','pg_ctl','createdb') {
    Get-Command $tool -CommandType Application | Out-Null
}
$env:HX_APP_ROOT = (Resolve-Path -LiteralPath $HBuilderX).Path
$env:UNI_HBUILDERX_PLUGINS = Join-Path $env:HX_APP_ROOT 'plugins'
$env:UNI_CLI_CONTEXT = Join-Path $env:UNI_HBUILDERX_PLUGINS 'uniapp-cli-vite'
$cli = Join-Path $env:UNI_CLI_CONTEXT 'node_modules\@dcloudio\vite-plugin-uni\bin\uni.js'
if (!(Test-Path -LiteralPath $cli)) { throw '请检查 HBuilderX 的 uniapp-cli-vite 插件' }
if ([Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains 8080) {
    throw '8080 端口已有服务。未连接该服务，请在端口空闲时复测'
}
$env:UNI_INPUT_DIR = Join-Path $root 'app'
$env:UNI_OUTPUT_DIR = Join-Path $env:UNI_INPUT_DIR 'unpackage\dist\build\h5'
$env:UNI_APP_X = 'true'
$env:UNI_APP_X_VAPOR = 'true'
$env:UNI_APP_X_DOM2_DYNAMIC = 'true'
$env:UNI_APP_X_VAPOR_DEFAULT_SCRIPT_LANG = 'ts'
Push-Location -LiteralPath $root
try {
    node $cli build -p h5
} finally { Pop-Location }

# 临时 PostgreSQL 只监听回环地址。独立随机凭据，绝不回退到 go/campushub.local。
$work = [IO.Directory]::CreateTempSubdirectory('campushub-student-').FullName
$cluster = Join-Path $work 'database'
$running = $false
$api = $null
Push-Location -LiteralPath (Join-Path $root 'go')
try {
    $exe = Join-Path $work 'campushub-test.exe'
    go build -o $exe .
    $env:PGHOST = '127.0.0.1'
    $env:PGPORT = '56591'
    $env:PGUSER = 'demo_runner'
    $env:PGPASSWORD = [guid]::NewGuid().ToString('N')
    $passwordFile = Join-Path $work 'init.tmp'
    try {
        Set-Content -LiteralPath $passwordFile -Value $env:PGPASSWORD -Encoding ascii
        initdb -D $cluster -U $env:PGUSER -A scram-sha-256 --pwfile=$passwordFile -E UTF8 --locale=C | Out-Null
    } finally { Remove-Item -LiteralPath $passwordFile -ErrorAction SilentlyContinue }
    pg_ctl -D $cluster -o "-h 127.0.0.1 -p $env:PGPORT" -l (Join-Path $work 'postgres.log') -w start
    $running = $true
    createdb campushub_test
    $env:CAMPUSHUB_DSN = "host=127.0.0.1 port=$env:PGPORT user=demo_runner dbname=campushub_test sslmode=disable"
    $env:CAMPUSHUB_SCHOOL = 'demo'
    $env:CAMPUSHUB_ROSTER_KEY = [guid]::NewGuid().ToString('N')
    $env:CAMPUSHUB_ADMIN = 'reviewer'
    $env:CAMPUSHUB_ADMIN_PASSWORD = [guid]::NewGuid().ToString('N')
    & $exe migrate
    & $exe create-admin
    & $exe grant-roster
    & $exe grant-restriction
    & $exe grant-promotion
    $demoPassword = $env:CAMPUSHUB_ADMIN_PASSWORD
    $env:CAMPUSHUB_ADMIN_PASSWORD = $null
    $api = Start-Process -FilePath $exe -PassThru -WindowStyle Hidden
    $env:CAMPUSHUB_ROSTER_KEY = $null
    $env:PGPASSWORD = $null
    $ready = $false
    for ($attempt = 0; $attempt -lt 50; $attempt++) {
        if ($api.HasExited) { throw '隔离测试服务未启动' }
        try {
            $check = Invoke-WebRequest 'http://127.0.0.1:8080/api/v2/me' -SkipHttpErrorCheck -TimeoutSec 2 -NoProxy
            if ($check.StatusCode -eq 401) { $ready = $true; break }
        } catch [System.Net.Http.HttpRequestException] {}
        Start-Sleep -Milliseconds 100
    }
    if (!$ready -or $api.HasExited) { throw '隔离测试服务未就绪' }
    $env:CAMPUSHUB_E2E_PASSWORD = $demoPassword
    $env:CAMPUSHUB_E2E_BROWSER = $Browser
    Set-Location -LiteralPath $PSScriptRoot
    node student.mjs
    Write-Host "学生端截图位于 app/unpackage/dist/student-checks/$Browser/"
} finally {
    Pop-Location
    if ($api -and !$api.HasExited) {
        Stop-Process -InputObject $api
        $api.WaitForExit()
    }
    if ($running) { pg_ctl -D $cluster -m fast -w stop }
    # 只清理本次由系统创建、路径未变且已经停库的临时目录。
    $actual = (Resolve-Path -LiteralPath $work).Path
    if ($actual -eq $work -and !(Test-Path -LiteralPath (Join-Path $cluster 'postmaster.pid'))) {
        Remove-Item -LiteralPath $actual -Recurse -Force
    }
}

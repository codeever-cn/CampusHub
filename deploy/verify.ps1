#requires -Version 7.4
# 使用真实 Windows 发布包和私有 PostgreSQL 实例，不接触开发库。
param(
    [Parameter(Mandatory)][string]$Package,
    [ValidateSet('chrome','msedge')][string]$Browser='chrome',
    [ValidateRange(1024,65535)][int]$DbPort=56903,
    [ValidateRange(1024,65535)][int]$WebPort=18903
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$root=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$dir=(Resolve-Path -LiteralPath $Package).Path
$exe=(Resolve-Path -LiteralPath (Join-Path $dir 'campushub.exe')).Path
foreach($app in 'node','psql','pg_dump','pg_restore','createdb','pg_ctl','initdb'){Get-Command $app -CommandType Application|Out-Null}
$ports=[Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port
if(($ports -contains $DbPort) -or ($ports -contains $WebPort) -or $WebPort -eq $DbPort){throw '端口已占用或相同，请选择其他测试端口'}
foreach($item in Get-ChildItem Env: | Where-Object Name -Match '^(CAMPUSHUB_|PG[A-Z])'){
    [Environment]::SetEnvironmentVariable($item.Name,$null,'Process')
}
$env:PGHOST='127.0.0.1'
$env:PGUSER='release_runner'
$env:PGPORT="$DbPort"
$env:PGPASSWORD=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$env:CAMPUSHUB_LISTEN="127.0.0.1:$WebPort"
$env:CAMPUSHUB_E2E_API="http://127.0.0.1:$WebPort"
$env:CAMPUSHUB_SCHOOL='demo'
$env:CAMPUSHUB_ROSTER_KEY=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
$database='campushub_package_test'
$restore='campushub_restore_package_test'
$env:CAMPUSHUB_DSN="host=127.0.0.1 port=$DbPort user=release_runner dbname=$database sslmode=disable"
$work=[IO.Directory]::CreateTempSubdirectory('campushub-verify-').FullName
$cluster=Join-Path $work 'db'
$log=Join-Path $work 'api.log'
$api=$null
$running=$false
function Start-VerificationDatabase {
    pg_ctl -D $cluster -o "-h 127.0.0.1 -p $DbPort" -l (Join-Path $work 'pg.log') -w start
}
function Assert-HttpStatus([string]$Path,[int]$Status){
    $r=Invoke-WebRequest ($env:CAMPUSHUB_E2E_API+$Path) -SkipHttpErrorCheck -TimeoutSec 6 -NoProxy
    if($r.StatusCode -ne $Status -or !$r.Headers['X-Request-ID']){throw "请求 $Path 返回异常"}
}
Push-Location -LiteralPath (Join-Path $root 'admin')
try {
    $passwordFile=Join-Path $work 'pg.tmp'
    Set-Content -LiteralPath $passwordFile -Value $env:PGPASSWORD -Encoding ascii
    initdb -D $cluster -U $env:PGUSER -A scram-sha-256 --pwfile=$passwordFile -E UTF8 --locale=C|Out-Null
    Remove-Item -LiteralPath $passwordFile
    Start-VerificationDatabase
    $running=$true
    createdb -w $database
    & $exe version
    & $exe migrate
    & $exe migrate
    $temp=[guid]::NewGuid().ToString('N')+'Ab1'
    $env:CAMPUSHUB_ADMIN_PASSWORD=$temp
    $env:CAMPUSHUB_ADMIN='wtc'
    & $exe create-school-admin
    $env:CAMPUSHUB_ADMIN='reviewer'
    & $exe create-admin
    foreach($grant in 'grant-roster','grant-restriction','grant-catalog','grant-promotion'){& $exe $grant}
    $env:CAMPUSHUB_ADMIN_PASSWORD=$null
    & $exe check
    $api=Start-Process -FilePath $exe -WorkingDirectory $dir -WindowStyle Hidden -PassThru -RedirectStandardError $log
    for($i=0;$i -lt 60;$i++){
        if($api.HasExited){throw '测试服务启动失败'}
        try {Assert-HttpStatus '/readyz' 200;break} catch [System.Net.Http.HttpRequestException]{Start-Sleep -Milliseconds 150}
    }
    if ($api.HasExited -or (Get-NetTCPConnection -State Listen -LocalPort $WebPort).OwningProcess -ne $api.Id){throw '测试端口不属于本次进程'}
    Assert-HttpStatus '/api/v1/login' 404
    Assert-HttpStatus '/api/v2/me?probe=private-example' 401
    Assert-HttpStatus '/campushub.local' 404
    $env:CAMPUSHUB_E2E_PASSWORD=$temp
    $env:CAMPUSHUB_E2E_BUNDLE='1'
    $env:CAMPUSHUB_E2E_BROWSER=$Browser
    $env:CAMPUSHUB_E2E_CATALOG='1'
    $env:CAMPUSHUB_E2E_CONSOLE='1'
    node e2e/managers.mjs
    node e2e/student.mjs
    $env:CAMPUSHUB_E2E_PASSWORD=$null
    pg_ctl -D $cluster -m fast -w stop
    $running=$false
    Assert-HttpStatus '/healthz' 200
    Assert-HttpStatus '/readyz' 503
    Start-VerificationDatabase
    $running=$true
    Assert-HttpStatus '/readyz' 200
    $dump=Join-Path $work 'verify.dump'
    $dbScript=Join-Path $dir 'database.ps1'
    & $dbScript backup $database $dump
    & $dbScript restore $restore $dump
    $check=@'
select md5(concat(
 (select jsonb_agg(a order by id) from accounts a),
 (select jsonb_agg(r order by roster_id) from roster r),
 (select jsonb_agg(o order by id) from orders o),
 (select jsonb_agg(l order by id) from ledger l),
 (select jsonb_agg(g order by account_id,permission) from account_grants g)))
'@
    $before=psql -X -w -At -v ON_ERROR_STOP=1 -d $database -c $check
    $after=psql -X -w -At -v ON_ERROR_STOP=1 -d $restore -c $check
    if(!$before -or $before -cne $after){throw '恢复数据与原库不一致'}
    $env:CAMPUSHUB_DSN=$env:CAMPUSHUB_DSN.Replace("dbname=$database ","dbname=$restore ")
    & $exe check
    $records=Get-Content -LiteralPath $log -Raw
    foreach($marker in @('000000200001','1380000000','Bearer ','/api/v2/','private-example',$temp,$env:PGPASSWORD,$env:CAMPUSHUB_ROSTER_KEY)){
        if ($records.Contains($marker)){throw '日志包含敏感测试字段'}
    }
    Write-Output '发布包网页、权限、断库恢复、备份还原及日志样例验证通过。'
}finally{
    Pop-Location
    if($api -and !$api.HasExited){
        Stop-Process -InputObject $api
        $api.WaitForExit()
    }
    if($running){pg_ctl -D $cluster -m fast -w stop}
    $actual=Get-Item -LiteralPath $work
    if($actual.FullName -eq $work -and !$actual.LinkType -and $actual.Name.StartsWith('campushub-verify-') -and !(Test-Path -LiteralPath (Join-Path $cluster 'postmaster.pid'))){
        Remove-Item -LiteralPath $actual.FullName -Recurse -Force
    }
}

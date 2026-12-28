#requires -Version 7.4
# 仅用于同机的专用空库。既有库请使用 start.ps1 -ConfigFile，不要重新生成名册密钥。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidatePattern('^[a-z][a-z0-9_]{0,62}$')][string]$Database,
    [Parameter(Mandatory)][ValidatePattern('^[a-z][a-z0-9_]{0,62}$')][string]$DbUser,
    [ValidateRange(1,65535)][int]$DbPort=5432,
    [ValidatePattern('^[a-zA-Z0-9_-]{1,32}$')][string]$Admin='wtc',
    [string]$ConfigDir=(Join-Path $env:LOCALAPPDATA 'CampusHub/service')
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
if (!$IsWindows){throw '仅限 Windows'}
$exe=Join-Path $PSScriptRoot 'campushub.exe'
if(!(Test-Path -LiteralPath $exe -PathType Leaf)){throw '缺少同目录下的 campushub.exe'}
if (Test-Path -LiteralPath $ConfigDir){throw '配置目录已存在，拒绝覆盖。已有部署请直接启动'}
if ($env:CAMPUSHUB_DSN -or $env:CAMPUSHUB_ROSTER_KEY -or $env:CAMPUSHUB_SCHOOL){throw '请在没有旧数据库环境变量的新终端运行'}
if ($env:PGSERVICE -or $env:PGHOSTADDR -or $env:PGOPTIONS){throw '请在没有 PostgreSQL 连接覆盖设置的新终端运行'}
$env:PGHOST='127.0.0.1'
$env:PGUSER=$DbUser
$env:PGPORT="$DbPort"
$env:PGDATABASE=$Database
$env:PGSSLMODE='disable'
try {
    if(!$env:PGPASSWORD){$env:PGPASSWORD=Read-Host '输入本机 PostgreSQL 专用账号的密码' -MaskInput}
    $empty=psql -X -w -At -v ON_ERROR_STOP=1 -c "select current_database() where not exists (select from pg_class c join pg_namespace n on n.oid=c.relnamespace where n.nspname='public' and c.relkind in ('r','p','v','m','f')) and current_schema()='public' and current_setting('is_superuser')='off'"
    if($empty -cne $Database){throw '需要空的 public 架构和非超级用户的数据库账号'}
    if(!$env:CAMPUSHUB_ADMIN_PASSWORD){$env:CAMPUSHUB_ADMIN_PASSWORD=Read-Host '设置校级管理员临时密码，至少 8 位，含大小写字母和数字' -MaskInput}
    $password=$env:CAMPUSHUB_ADMIN_PASSWORD
    if($password -cnotmatch '[A-Z]' -or $password -cnotmatch '[a-z]' -or $password -notmatch '[0-9]' -or $password.Length -lt 8 -or [Text.Encoding]::UTF8.GetByteCount($password) -gt 72){throw '临时密码格式不符合要求'}
    $dir=New-Item -Path $ConfigDir -ItemType Directory
    $acl=Get-Acl -LiteralPath $dir.FullName
    $acl.SetAccessRuleProtection($true,$false)
    $owner=[Security.Principal.WindowsIdentity]::GetCurrent().User
    $acl.SetAccessRule([Security.AccessControl.FileSystemAccessRule]::new($owner,'FullControl','ContainerInherit,ObjectInherit','None','Allow'))
    Set-Acl -LiteralPath $dir.FullName -AclObject $acl
    $escaped=$env:PGPASSWORD.Replace('\','\\').Replace("'","\'")
    $env:CAMPUSHUB_CONFIG=Join-Path $dir.FullName 'campushub.local'
    $settings=@{
        dsn="host=127.0.0.1 port=$DbPort dbname=$Database user=$DbUser password='$escaped' sslmode=disable connect_timeout=5"
        school='demo'
        rosterKey=[Convert]::ToHexString([Security.Cryptography.RandomNumberGenerator]::GetBytes(32))
    }
    $settings|ConvertTo-Json|Set-Content -LiteralPath $env:CAMPUSHUB_CONFIG -Encoding utf8NoBOM
    $env:PGPASSWORD=$null
    & $exe migrate
    $env:CAMPUSHUB_ADMIN=$Admin
    & $exe create-school-admin
    $env:CAMPUSHUB_ADMIN_PASSWORD=$null
    & $exe check
    Write-Output "已创建校级管理员 $Admin。请单独保管配置文件和数据库备份。"
}finally{
    $env:PGPASSWORD=$null
    $env:CAMPUSHUB_ADMIN_PASSWORD=$null
}

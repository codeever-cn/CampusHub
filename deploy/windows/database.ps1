#requires -Version 7.4
# 使用 PostgreSQL 原生连接设置和密码文件，不从项目目录读取口令。
[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('backup','restore')][string]$Action,
    [Parameter(Mandatory)][ValidatePattern('^[a-z][a-z0-9_]{0,62}$')][string]$Database,
    [Parameter(Mandatory)][string]$File
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$dump=[IO.Path]::GetFullPath($File,$PWD.Path)
if (![IO.Path]::GetFileName($dump).EndsWith('.dump')){throw '请使用 .dump 扩展名'}
$sum="$dump.sha256"
if ($Action -eq 'backup') {
    if((Test-Path -LiteralPath $dump) -or (Test-Path -LiteralPath $sum)){throw '目标已存在，请更换文件名'}
    $source=psql -X -w -At -v ON_ERROR_STOP=1 -d $Database -c 'select current_database() from schema_migrations having count(*)>0'
    if ($source -cne $Database) {throw '未识别出目标同窗集数据库'}
    $temp="$dump.$([guid]::NewGuid().ToString('N')).tmp"
    pg_dump -w -Fc --no-owner --no-privileges --dbname $Database --file $temp
    $list=pg_restore --list $temp
    foreach($table in 'roster','accounts','schema_migrations','ledger'){
        if (!(($list -join ' ').Contains("TABLE DATA public $table "))){throw "备份缺少数据表 $table"}
    }
    [IO.File]::Move($temp,$dump)
    $digest=(Get-FileHash -LiteralPath $dump -Algorithm SHA256).Hash
    [IO.File]::WriteAllText($sum,$digest)
    Write-Output "备份已校验 $dump"
} else {
    if ($Database -cnotmatch '^campushub_restore_[a-z0-9_]+$'){throw '仅可恢复到新库 campushub_restore_…'}
    $digest=(Get-FileHash -LiteralPath $dump -Algorithm SHA256).Hash
    if ($digest -ine [IO.File]::ReadAllText($sum).Trim()){throw '备份校验和不符'}
    # 创建失败立即停止，杜绝写入已存在的库。禁止 --clean 和 --create。
    createdb -w --template template0 --encoding UTF8 $Database
    pg_restore -w --exit-on-error --single-transaction --no-owner --no-privileges --dbname $Database $dump
    psql -X -w -v ON_ERROR_STOP=1 -d $Database -c 'select current_database(),max(version) as schema,(select count(*) from accounts) as accounts,(select count(*) from roster) as roster,(select count(*) from orders) as orders,(select count(*) from ledger) as entries from schema_migrations'
}

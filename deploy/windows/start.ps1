#requires -Version 7.4
[CmdletBinding()]
param(
    [string]$ConfigFile=(Join-Path $env:LOCALAPPDATA 'CampusHub/service/campushub.local'),
    [ValidateRange(1,65535)][int]$Port=18080,
    [switch]$CheckOnly
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$exe=Join-Path $PSScriptRoot 'campushub.exe'
if(!(Test-Path -LiteralPath $ConfigFile -PathType Leaf)){throw '找不到指定配置，请先初始化新库或通过 -ConfigFile 指向原配置文件'}
$env:CAMPUSHUB_CONFIG=(Resolve-Path -LiteralPath $ConfigFile).Path
$env:CAMPUSHUB_LISTEN="127.0.0.1:$Port"
$env:CAMPUSHUB_ADMIN_PASSWORD=$null
& $exe check
if ($CheckOnly){return}
if([Net.NetworkInformation.IPGlobalProperties]::GetIPGlobalProperties().GetActiveTcpListeners().Port -contains $Port){
    throw "端口 $Port 已占用。请检查服务是否已启动，或通过 -Port 指定空闲端口。"
}
$protocol=if($env:CAMPUSHUB_TLS_CERT){'https'}else{'http'}
$origin="$protocol`://127.0.0.1:$Port"
Write-Output "学生端 $origin/    管理端 $origin/admin/"
Write-Output '请保持窗口开启，按 Ctrl+C 停止。钱包仅使用模拟金额。首次核验请按学校名册填写资料并自设密码。'
& $exe

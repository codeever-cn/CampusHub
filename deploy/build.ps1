#requires -Version 7.4
# 在新的 PowerShell 进程中执行。只打包网页产物与二进制，配置和数据库均不进入发布目录。
param(
    [string]$HBuilderX=$env:HBUILDERX_HOME,
    [ValidatePattern('^[0-9a-zA-Z][A-Za-z0-9._-]{0,48}$')][string]$Version=(Get-Date -Format 'yyyyMMdd-HHmmss')
)
$ErrorActionPreference='Stop'
$PSNativeCommandUseErrorActionPreference=$true
$root=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$stage=Join-Path $root 'go/dist'
$out=Join-Path $root "dist/releases/$Version"
if ((Test-Path -LiteralPath $stage) -or (Test-Path -LiteralPath $out)) { throw '构建目录或版本已存在，请核对 go/dist 并选用新的版本号' }
foreach ($tool in 'node','npm','go','tar'){ Get-Command $tool -CommandType Application | Out-Null }
if (!$HBuilderX){throw '请通过 -HBuilderX 或 HBUILDERX_HOME 指定 HBuilderX'}
$env:HX_APP_ROOT=(Resolve-Path -LiteralPath $HBuilderX).Path
$env:UNI_HBUILDERX_PLUGINS=Join-Path $env:HX_APP_ROOT 'plugins'
$env:UNI_CLI_CONTEXT=Join-Path $env:UNI_HBUILDERX_PLUGINS 'uniapp-cli-vite'
$cli=Join-Path $env:UNI_CLI_CONTEXT 'node_modules/@dcloudio/vite-plugin-uni/bin/uni.js'
if (!(Test-Path -LiteralPath $cli)){throw '缺少 HBuilderX 的 uniapp-cli-vite 插件'}
Push-Location -LiteralPath (Join-Path $root 'admin')
try {
    if (!(Test-Path -LiteralPath 'node_modules/.bin/vite.cmd')){npm ci}
    npm run build -- --base=/admin/
} finally {Pop-Location}
$env:UNI_INPUT_DIR=Join-Path $root 'app'
$env:UNI_OUTPUT_DIR=Join-Path $env:UNI_INPUT_DIR 'unpackage/dist/build/h5'
$env:UNI_APP_X='true'
$env:UNI_APP_X_VAPOR='true'
$env:UNI_APP_X_DOM2_DYNAMIC='true'
$env:UNI_APP_X_VAPOR_DEFAULT_SCRIPT_LANG='ts'
Push-Location -LiteralPath $root
try {node $cli build -p h5} finally {Pop-Location}
$apps=@{student=$env:UNI_OUTPUT_DIR;admin=(Join-Path $root 'admin/dist')}
$staging=New-Item -ItemType Directory -Path $stage
try {
    foreach($app in $apps.Keys) {
        $from=$apps[$app]
        $index=Join-Path $from 'index.html'
        $prefix=if($app -eq 'admin'){'/admin/assets/'}else{'/assets/'}
        if(!(Get-Content -LiteralPath $index -Raw -Encoding utf8).Contains($prefix)){throw "网页资源路径无效 $app"}
        foreach($file in Get-ChildItem -LiteralPath $from -File -Recurse -Force){
            $rel=[IO.Path]::GetRelativePath($from,$file.FullName).Replace('\','/')
            if($rel -ne 'index.html' -and $rel -notmatch '^(assets|static)/[a-zA-Z0-9_./-]+\.(js|css|png|jpg|svg|woff2)$'){throw "遇到非发布文件 $rel"}
            if($file.LinkType -or $rel.Contains('/.')){throw "拒绝打包隐藏文件或链接 $rel"}
            $dest=Join-Path $stage "$app/$rel"
            [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($dest))|Out-Null
            Copy-Item -LiteralPath $file.FullName -Destination $dest
        }
    }
    Push-Location -LiteralPath (Join-Path $root 'go')
    try {
        $env:CGO_ENABLED='0'
        $env:GOARCH='amd64'
        $env:GOOS='windows'
        go test -tags bundle -count=1 . ./internal/config
        foreach ($os in 'windows','linux') {
            $env:GOOS=$os
            $dir=Join-Path $out "$os-amd64"
            New-Item -ItemType Directory -Path $dir|Out-Null
            $name=if($os -eq 'windows'){'campushub.exe'}else{'campushub'}
            go build -tags bundle -buildvcs=false -trimpath -ldflags "-s -w -X main.version=$Version" -o (Join-Path $dir $name) .
        }
    } finally {Pop-Location}
} finally {
    # 只清理由本次构建新建且未被替换的暂存目录。
    $actual=Get-Item -LiteralPath $stage -Force
    if($actual.FullName -eq $staging.FullName -and $actual.FullName -eq (Join-Path $root 'go/dist') -and !$actual.LinkType){
        Remove-Item -LiteralPath $actual.FullName -Recurse -Force
    }
}
& (Join-Path $out 'windows-amd64/campushub.exe') version
$artifacts=@{
    windows=@('start.ps1','initialize.ps1','database.ps1')
    linux=@('install.sh','campushub.service','database.sh')
}
$hashes=foreach($os in 'windows','linux'){
    $dir=Join-Path $out "$os-amd64"
    Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'README.md') -Destination $dir
    foreach($item in $artifacts[$os]){
        $source=Get-Item -LiteralPath (Join-Path $PSScriptRoot "$os/$item")
        if($source.LinkType -or $source.PSIsContainer){throw "脚本路径无效 $item"}
        if($os -eq 'linux'){
            $content=[IO.File]::ReadAllText($source.FullName).Replace("`r`n","`n")
            [IO.File]::WriteAllText((Join-Path $dir $item),$content)
        }else{
            Copy-Item -LiteralPath $source.FullName -Destination $dir
        }
    }
    if($os -eq 'windows'){
        $archive=Join-Path $out "CampusHub-$Version-$os-amd64.zip"
        Compress-Archive -LiteralPath $dir -DestinationPath $archive
    }else{
        $archive=Join-Path $out "CampusHub-$Version-$os-amd64.tar.gz"
        tar -czf $archive -C $out linux-amd64
    }
    $files=tar -tf $archive | Where-Object { $_ -notmatch '/$' }
    $expected=Get-ChildItem -File -LiteralPath $dir | ForEach-Object { "$os-amd64/$($_.Name)" }
    if($files.Count -ne 5 -or (Compare-Object $expected $files -CaseSensitive)){throw '归档清单不符'}
    (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()+'  '+[IO.Path]::GetFileName($archive)
}
[IO.File]::WriteAllText((Join-Path $out 'SHA256SUMS'),($hashes -join "`n")+"`n")
Write-Output $out

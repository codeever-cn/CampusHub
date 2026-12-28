# 同窗集独立部署

适用于 Windows x64 和 Debian / Ubuntu x86_64 单机试运行。程序内置学生网页、Vue 管理端及 Go 接口，运行时需要 PostgreSQL，两个网页无需 Node、Vite 或 HBuilderX。当前数据库版本为 030，校区、账号、订单和账本共用一个数据库。一次只在同一个库上运行一个实例。

**学生核验与运行范围**　学生通过名册三项核验并自设密码。掌握他人完整三项资料的人可能抢先注册，启用真实名册前请评估风险。先在隔离环境用虚构名册验收。启用真实名册前，校方需核实冒名注册处置流程、账号找回渠道、昵称公开范围、身份信息留存和查阅授权，准备 HTTPS、受控访问和加密备份。钱包仅用模拟金额。包内不含名册、口令、证书或数据库。通过可信渠道取得发布包和 SHA256SUMS，校验一致后再解压。

## Windows 快速使用

使用 PowerShell 7.4 或更高版本。解压 ZIP 后进入 `windows-amd64` 文件夹。校验文件时可在解压前用 `Get-FileHash .\CampusHub-版本号-windows-amd64.zip -Algorithm SHA256` 对照清单。

**已有数据库和原配置**　保留原学校代码和密钥，替换下面的配置路径。先检查版本和密钥是否匹配，再启动。已有库无需初始化。若其他服务正在访问同一库，先正常停止。

```powershell
pwsh -NoProfile -File .\start.ps1 -ConfigFile 'D:\CampusHub\go\campushub.local' -CheckOnly
pwsh -NoProfile -File .\start.ps1 -ConfigFile 'D:\CampusHub\go\campushub.local'
```

**新装**　先启动本机 PostgreSQL，将客户端的 bin 目录加入 PATH。以下管理命令仅供创建全新环境，使用数据库管理账号执行，按提示设置独立口令。账号和库名必须未被使用。若出现错误请先排查，勿在已有业务库上重试初始化。

```powershell
createuser -h 127.0.0.1 -U postgres -P --no-superuser --no-createdb --no-createrole campushub
createdb -h 127.0.0.1 -U postgres -O campushub -T template0 -E UTF8 campushub
pwsh -NoProfile -File .\initialize.ps1 -Database campushub -DbUser campushub
pwsh -NoProfile -File .\start.ps1
```

按提示输入数据库专用账号口令和自行设置的校级管理员临时密码。初始化脚本检查空库和非超级用户，建立仅当前用户可访问的目录，配置写在 `%LOCALAPPDATA%\CampusHub\service\campushub.local`。非默认数据库端口可加 `-DbPort`。保留该文件，不要放到网站目录或 Git 中。以后只需运行启动脚本。若服务端口占用，在启动命令后加 `-Port 18081`，两个页面一起切换。保持 PowerShell 窗口开启，按 Ctrl+C 正常停止。

## Linux 首次安装

目标主机需要 systemd、Bash、OpenSSL、curl 和已启动的本机 PostgreSQL 服务及客户端。系统账号 postgres 能通过默认套接字管理该实例，服务用户能通过同名 peer 认证。安装前确认默认实例、5432 端口及 `/var/run/postgresql` 套接字，清除会覆盖目标库的 PG 环境变量。把 Linux 包和校验清单放在同一目录。下面的命令在该目录仅有一个 Linux 发行包时使用。

```bash
sha256sum --ignore-missing -c SHA256SUMS
tar -xzf CampusHub-*-linux-amd64.tar.gz
cd linux-amd64
sudo bash install.sh
sudo systemctl status campushub
curl -fsS http://127.0.0.1:18080/readyz
```

脚本仅用于新装，交互设置 wtc 密码，创建专用系统用户、数据库角色和数据库，安装到 `/opt/campushub`，配置保存在 `/etc/campushub`，注册开机服务。不会复用同名账号、目录或数据库。若中途失败先确认已创建的资源和日志，保留已写入的配置。查看日志用 `sudo journalctl -u campushub -n 100 --no-pager`，停启使用 `sudo systemctl stop campushub` 和 `sudo systemctl start campushub`。暂时远程验证可在本机执行 `ssh -N -L 18080:127.0.0.1:18080 user@server`，替换为实际主机和账号。

## 启动后检查

| 入口 | 预期 |
| --- | --- |
| http://127.0.0.1:18080/ | 学生登录或核验页面 |
| http://127.0.0.1:18080/admin/ | 校方管理端，新装账号 wtc，首次必须修改密码 |
| GET /healthz | 200 和 `{"status":"ok"}`，用于进程存活检测 |
| GET /readyz | 200 和 `{"status":"ready"}`，断库、版本或学校密钥校验异常返回 503 和 `{"status":"unavailable"}` |

探针允许 GET 和 HEAD，无需登录，无状态变更，其他方法返回 405。就绪检查有 2 秒预算。数据库故障时保留进程，恢复连接后复查。持续 503 时检查数据库可达性和配置，核对 `campushub version`、`campushub check`。前者展示版本及网页状态，后者读取实际部署配置并检查依赖，不会执行迁移。服务启动后每 30 秒扫描到期订单。Ctrl+C 或 SIGTERM 触发停机，最多等待 25 秒处理在途请求。

新装后先配置校区、楼栋及授权。建议在专用测试库演练注册、领券、下单、结算和备份还原。正式接入前还需完成目标主机压测、真机测试和告警联调。

## 管理员个人资料

在右上角点击头像可修改密码、昵称和头像。显示名称默认取登录账号名，管理等级由学校授权确定。可选择校园头像，也可上传不超过 5 MB 的 JPG、PNG 或 WebP 图片。昵称和头像保存在当前管理员名下，改密后请用原账号和新密码重新登录。此功能沿用 030 数据库。

## 基础数据维护

在「基础数据」选择聊天过滤词、楼栋或技能标签。校级管理员及获授「校内配置」的普通管理员都能新增、停用、恢复和删除。删除前核对条目并填写理由。已关联楼栋和标签也可删除，历史引用保留。删除后无法在列表直接恢复，临时暂停请选择停用。再次新增原有关联的楼栋须匹配原校区、区域、编码和名称，其他地点请使用新编码。校区本身仍只允许校级管理员删除，已有历史关联时禁止删除。

## 学生注册与核验

1. 校级管理员或获授「名册导入」的管理员在「新生账号导入」使用 Excel 模板导入。手工新增学生需要校级管理员或同时获授「账号管理」和「名册导入」的管理员。
2. 学生在「新生注册」填写姓名、学号、证件号并自设密码。密码至少 8 位、最多 72 个 UTF-8 字节，含大小写字母和数字，不可使用原身份证尾号密码格式。已改密学生的身份信息若被更正，请在「旧账号核验」另填原密码并设置不同的新密码。完成后直接用学号和新密码登录。已绑定的账号不能重复注册。
3. 旧版未完成首次改密的学生从「新生注册」重新核验并设密。保留账号和历史。改过密码的学生和管理员正常登录。首次昵称沿用姓名，注册页有公开范围提示，登录后可修改。

## 删除和恢复

新操作由校级管理员或获授对应模块的普通管理员执行。升级前核对现有授权，尤其是「订单管理」和「名册导入」。工作台和数据大屏展示统计，角色页面展示授权，操作日志和原始资金流水始终只读。

| 页面 | 操作范围 |
| --- | --- |
| 新生账号导入 | 在近期导入记录删除批次。仅移走未绑定且没有对应学生账号的名册。保留已绑定、待重核和单独删除的记录。恢复时从批次回收站选择原批次，已单独处理过的名册保持现状 |
| 订单管理、申诉处理 | 已完成、已取消和已过期订单可以移入回收站。申诉在「已结案」列表中删除。学生订单、裁定、统计和关联订单不随之改变 |
| 钱包核查 | 订单结束后可回收已登记结论。历史差异须在发现后登记结论，再移入差异回收站。不会修改余额 |
| 轮播图和优惠券 | 两个页面共用投放记录。删除即下架，停止新领取，已领券在原有效期内继续有效。恢复后按需重新上架 |
| 发布内容审核 | 在各标签页管理对应回收站。尚未结束的跑腿和已锁定的商品须先处理。技能卡沿用校方下架规则，待接预约取消解冻，已接预约继续履约。恢复管理记录不会自动公开或解除限制 |
| 发布页配置 | 删除自定义配置后使用默认文案。可从版本记录载入并重新发布。清除草稿只影响当前浏览器标签页 |

删除和恢复均需填写理由。操作前核对对象编号和影响范围，避免在理由中填写个人资料。账号管理、管理员账号、校区管理和基础数据继续使用各自原有权限与关联规则。

## 配置与网络

优先指定 `CAMPUSHUB_CONFIG` 为受限 JSON 文件的绝对路径，字段为 `dsn`、`school`、`rosterKey`。另可同时提供 `CAMPUSHUB_DSN`、`CAMPUSHUB_SCHOOL`、`CAMPUSHUB_ROSTER_KEY` 三个环境变量。禁止两种配置混用。未指定配置文件或 DSN 时开发模式读取工作目录的 `campushub.local`。新装默认学校代码 demo，随机生成 32 字节名册密钥并转为十六进制。不得为旧库重新生成密钥。

| 环境变量 | 意义 |
| --- | --- |
| CAMPUSHUB_LISTEN | 裸程序默认 127.0.0.1:8080，随包脚本改为 127.0.0.1:18080。非回环地址必须直接启用 TLS |
| CAMPUSHUB_TLS_CERT、CAMPUSHUB_TLS_KEY | 成对指定证书链和私钥文件，证书应匹配访问域名。服务校验证书时间和密钥配对，最低 TLS 1.2。换证后重启 |
| CAMPUSHUB_DB_MAX_OPEN | 连接池上限 1 到 500，默认 25，需为数据库维护及其他服务保留余量 |
| CAMPUSHUB_TRUSTED_PROXY | 默认不采信来访 IP 请求头。仅在网关独占到后端的连接入口并覆盖 X-Real-IP 时设置为该网关的单个 IP |

Linux 可在 `/etc/campushub/runtime.env` 配置上述运行参数，再重启服务。Windows 自定义监听地址时在独立进程中指定环境变量，直接运行 `campushub.exe`。对外服务先准备有效域名证书、HTTPS、网络访问控制和日志留存策略。代理后端只绑定回环地址，不暴露 PostgreSQL 和内部端口。保持两个页面与接口同源，转发时保留 Host 和路径。以下为已有 HTTPS 站点的 Nginx 片段，证书及来源限制由网关配置。

```nginx
location / {
    client_max_body_size 6m;
    proxy_set_header Host $http_host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For "";
    proxy_pass http://127.0.0.1:18080;
    access_log off;
}
```

故障排查通过响应头 X-Request-ID 对应服务端 request_id。请求日志保留分类、状态和耗时，关注 5xx、429、慢请求和到期扫描失败。设置探针、磁盘、备份超时和证书到期告警，限制日志访问。网关不要记录查询参数、令牌、请求体或学生身份字段。

## 备份、恢复和升级

备份前确认目标实例、学校和账号，使用受限目录，另行加密保管配置、密钥和备份。仅从可信备份恢复。数据库工具使用 PGHOST、PGPORT、PGUSER 和已有的 PostgreSQL 密码文件或本机 peer 认证，不从应用配置提取口令。准备与服务器匹配的 pg_dump、pg_restore、psql、createdb。以下演练命令中的目录需提前创建，并替换示例库名和文件名。还原使用独立、可建库的演练角色及新实例，保留原库不动。

```powershell
$env:PGHOST='127.0.0.1'
$env:PGPORT='5432'
$env:PGUSER='campushub'
pwsh -NoProfile -File .\database.ps1 backup campushub D:\Backups\before.dump
# 改用隔离实例及其还原角色
$env:PGPORT='55432'
$env:PGUSER='restore_operator'
pwsh -NoProfile -File .\database.ps1 restore campushub_restore_trial D:\Backups\before.dump
```

```bash
# 首次备份前创建受限目录。及时将备份转移到独立存储。
sudo install -d -o campushub -g campushub -m 0700 /var/backups/campushub
sudo -u campushub bash /opt/campushub/database.sh backup campushub /var/backups/campushub/before.dump
# 将 dump 与对应的 .sha256 安全复制到隔离环境，切换到有建库权限的还原账号后执行
bash database.sh restore campushub_restore_trial /srv/restore/before.dump
```

脚本核对关键表目录并生成 SHA256，拒绝覆盖备份。还原先核对校验和，仅创建此前不存在的 `campushub_restore_` 前缀库，再在单一事务中恢复，失败时可能留下空库。备份不含 PostgreSQL 角色、对象原属主和权限。还原对象归还原角色所有，接管前按需配置应用角色和权限。使用原学校代码、原密钥与隔离库的 DSN 做 `check`，核对账户、名册、订单、冻结额、流水及登录流程。

升级前先在还原副本执行新版 `campushub migrate` 并核对结果。正式切换时停止写入、重新备份，保留旧程序、服务配置和原密钥。对指定目标库执行已验证的迁移，运行 `check`，启动新程序并复查探针与登录。027 升至 028 会注销未改密学生会话，解除这些学生的名册绑定并停用其原口令。028 升至 029 新增聊天过滤词、技能标签、楼栋删除时间，并扩展删除审计约束，原有数据保持原状态。029 升至 030 会建立管理回收站与批次关联，撤销仍有效的学生激活码并保留历史。原账号、名册、订单、资金记录和审计日志保留。升级后同时替换学生端、管理端和 API，旧客户端仍发送 activationCode 字段时注册会失败。Linux 替换程序时保留 root:campushub 与 0750 权限，不要重跑安装脚本。回退时先停写，保存切换后的增量数据，再将旧备份还原到新库，配回旧程序与原密钥，核对差异并处理新增交易后再切换。禁止直接覆盖现有库。

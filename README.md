# 同窗集（CampusHub）

[需求 V0.4](docs/superpowers/specs/2026-12-17-campushub-requirements-design.md) · [详细设计](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md) · [实施记录](docs/superpowers/plans/2026-12-17-campushub-project-plan.md)

## 独立发布包

[安装、启动和备份还原](deploy/README.md) · [验收记录](docs/acceptance.md)

学生网页、管理端与 API 可以共用一个 Go 进程。已有 030 库在仓库根目录运行下列命令。先停止访问同一库的旧服务，保留 `go/campushub.local` 原值。启动后访问 [学生端](http://127.0.0.1:18080/) 和 [管理端](http://127.0.0.1:18080/admin/)，按 Ctrl+C 停止。新装请按部署说明准备 PostgreSQL 专用空库。

```powershell
pwsh -NoProfile -File dist/releases/2026.12.21-rc2/windows-amd64/start.ps1 -ConfigFile go/campushub.local
```

**从源码构建**　在 Windows x64 上准备 PowerShell 7.4+、Go、Node、npm、tar、带 uniapp-cli-vite 的 HBuilderX。以下命令在仓库根目录运行，替换工具路径。构建目录和版本号不得重复，`dist/releases/` 下的产物不进入版本库。只运行发布包时无需安装构建工具。

```powershell
$version = Get-Date -Format 'yyyyMMdd-HHmmss'
pwsh -NoProfile -File deploy/build.ps1 -HBuilderX D:\apps\HBuilderX -Version $version
pwsh -NoProfile -File deploy/verify.ps1 -Package "dist/releases/$version/windows-amd64" -Browser chrome
```

验证脚本需要 PostgreSQL 命令行工具、管理端测试依赖和 Chrome 或 Edge（`-Browser msedge`）。它另建临时实例，默认数据库端口 56903 和网页端口 18903，覆盖迁移、权限、跨端交易、断库恢复及备份还原。临时库结束后清理。检查 SHA256SUMS 后再分发，配置和测试数据单独保管。

## 本地演示

本阶段提供校级管理员名册导入、学生注册及旧生绑定、核验时自设密码、身份摘要、个人资料、校区与楼栋选择、跑腿与技能交易、订单会话、申诉裁定、信用评价和模拟钱包。演示仅使用虚构资料。真实使用前校方需核实冒名注册处置渠道、账号找回和资料留存流程。

### Go 服务

使用 Go 1.27、PostgreSQL。先准备专用空库和有建表权限的账号。以下命令在项目根目录的 PowerShell 7 中执行，数据库示例账号需替换成本机账号。密码可用 PostgreSQL 密码文件提供。名册密钥请单独生成并妥善保存，至少 32 字节，重启时使用原值。切勿提交密钥和名册文件。

```powershell
Set-Location go
$env:CAMPUSHUB_DSN = 'host=127.0.0.1 port=5432 user=campushub dbname=campushub sslmode=disable'
$env:CAMPUSHUB_SCHOOL = 'demo'
$env:CAMPUSHUB_ROSTER_KEY = Read-Host '输入固定的随机名册密钥' -MaskInput
go run . migrate
$env:CAMPUSHUB_ADMIN = 'wtc'
$env:CAMPUSHUB_ADMIN_PASSWORD = Read-Host '设置校级管理员临时密码' -MaskInput
try { go run . create-school-admin } finally { Remove-Item Env:CAMPUSHUB_ADMIN_PASSWORD }
go run .
```

- 首次初始化或升级时运行 migrate。001 初始化学校 demo 及旧身份表，002 增加账号状态和授权，003 建立名册与批次并注销旧会话。004 增加校区、楼栋和个人资料，005 增加技能卡基础字段与收藏。版本记录保存在 schema_migrations，重复执行已完成的迁移不会注销新会话。迁移使用事务锁，出错整体回滚。
- 存量库升级前停止写入，用 pg_dump -Fc 备份，在独立空库用 pg_restore --exit-on-error 恢复后试迁移。核对原账号 ID、申请记录和管理员登录再切换。失败时切回原版本和备份，已有新写入须保全增量后再对账。不要直接执行单个迁移 SQL。
- 每个学校只初始化一个校级管理员。临时密码至少 8 位，含大小写字母和数字，最多 72 个 UTF-8 字节。首次登录强制改密。已有同名账号或本校已有校级管理员时创建失败，不覆盖密码。日常启动只需配置 DSN、学校、密钥并在 go/ 下执行 go run .。学校由部署配置确定，开发服务默认监听 127.0.0.1:8080。
- 名册保存校内学号、姓名、性别、入学年份、院系及班级。电话和身份证号使用分别派生的 AES-GCM 密钥加密。身份核验继续使用 HMAC-SHA-256 证件摘要和身份组合摘要，密钥版本为 1。批次记录操作账号、学校、时间、行数与文件内容摘要。启动时检查迁移版本、学校及已导入批次的密钥校验值。拒绝启动时先确认库与学校配置，检查迁移记录并恢复导入时使用的原密钥，不要重置校验值。未实现自动换钥，丢失密钥后将无法核验旧名册或解密电话、身份证号，请与数据库备份分开保管。

### 在本机重复启动

已完成迁移后，可在 `go/` 下运行 `go run .`。GoLand 运行配置的工作目录也设为项目的 `go/`。配置来源二选一。

- 显式设置了非空的 `CAMPUSHUB_DSN` 时，学校与名册密钥也从环境变量获取。此时不会读取本机文件。
- 未设置 DSN 时，从当前工作目录读取 UTF-8 JSON 文件 `campushub.local`。服务、迁移和授权命令使用同一规则。文件仅接受下列三个字段，示例中的名册密钥占位文字须替换。已有名册的库必须使用原密钥。文件已被 Git 忽略，含私有配置，请与数据库备份分开保管。

```json
{
  "dsn": "host=127.0.0.1 port=5432 user=campushub dbname=campushub sslmode=disable",
  "school": "demo",
  "rosterKey": "<本库固定的随机密钥>"
}
```

启动后未携带会话访问 `GET http://127.0.0.1:8080/api/v2/me`，应返回 401 和 `invalid_session`。启动服务不会自动迁移、创建管理员或授予权限。

### 本机同时运行学生端和管理端

先启动一次 Go 服务，再按任意顺序启动两个网页。更新配置后请停止原来的两个前端开发服务并重新运行。

| 服务 | 启动方式 | 本机地址 |
| --- | --- | --- |
| Go 后端 | 在 `go/` 执行 `go run .` | `http://127.0.0.1:8080` |
| 学生端网页 | 用 HBuilderX 打开 `app/`，选择「运行到浏览器」 | [学生登录](http://127.0.0.1:5173/) |
| Vue 管理端 | 首次在 `admin/` 执行 `npm ci`，再执行 `npm run dev` | [管理员登录](http://127.0.0.1:5174/) |

`app/vite.config.js` 和 `admin/vite.config.js` 分别固定网页端口为 5173 和 5174。端口被占用时启动会报错，请检查是否重复启动了同一个前端。两端都将同源的 `/api` 请求转发到本机 8080。单独托管网页时也需配置同源的 `/api` 转发。独立发布包已内置两个网页和 API。Android 仍按下文使用 USB 端口转发。

三个服务运行时，可在 `admin/` 执行 `npm run test:ports`。测试使用本机 Chrome 检查两个登录页、表单请求地址和未登录接口响应。表单请求会被测试拦截，无需真实账号。

### Vue 3 管理端

依赖为 Vue 3、Vite 及 Vue 编译插件，playwright-core 仅为浏览器回归测试使用。使用已验证的 Node 26.13.1 与 npm 11.20.0 或兼容环境。

点击右上角头像可以修改密码、头像、昵称或退出登录。名称默认使用登录账号，保存昵称后立即同步到工作台和角色页。修改密码会注销本人的全部会话。已使用 030 数据库的开发环境只需重新运行后端并重新登录管理端，无需迁移。

新版管理端使用[校级管理原型](docs/superpowers/specs/campushub-ui/admin/index.html)的白底深绿布局。登录后按授权显示菜单。工作台展示今日运营情况，数据大屏支持全屏、历史日期和近七日趋势。地图按公共区域汇总，标记位置仅作示意。订单支持按编号、标题、类型和状态查询、导出已加载列表并联查配送单。操作日志仅展示管理动作摘要。

**升级须知**　新版 Go 服务需要 030 迁移。030 增加管理回收站及批次操作关联，撤销未核销的学生激活码，保留签发历史、现有密码及业务数据。029 给楼栋、过滤词、技能标签增加删除时间并扩展删除审计，不会自动删除条目或注销会话。028 仅对仍用初始密码的学生停用原密码、注销会话并解除名册绑定，原账号及交易历史保留，从新生注册重新核验并设密。已改密学生和管理员无须重新核验。按上方流程先备份、在独立副本试迁移，核对通过后在目标库执行 `go run . migrate`。023 增加管理员层级、停用状态、版本号和操作记录。保留原管理员账号、密码和业务授权，旧管理员归为普通管理员，仅注销旧管理员会话。迁移本身不创建账号或自动增权。仅在首次部署且本校没有校级管理员时，单独执行上方校级账号初始化步骤，再重启新版 Go 服务。024 增加名册编号、资料版本、学籍字段和修改记录，保留三列旧名册及核验方式。旧记录首次编辑须补齐八项，迁移不会自动删除测试数据。025 增加身份证号密文及查阅事件表。旧摘要无法还原号码，尚未补录的记录不提供完整查看，可由授权人员核对原资料后补录。026 为原校区增加初始版本 1，并允许校区变更写入基础数据日志。原校区、楼栋及账号均保留，重复迁移不改变数据。027 新增未绑定学生名册和普通管理员的回收站状态，扩展名册、管理员及校区操作日志。027 本身不删除记录、不注销会话。恢复时先停写并备份升级后的数据，再将升级前备份还原到独立库，配回原名册密钥和旧版服务，验证后切回。

**管理员账号**　校级管理员登录后进入「平台管理 → 管理员账号」，创建普通管理员、分配或收回业务权限、停用、启用、重置密码、删除和恢复普通管理员。校级管理员拥有下表全部业务权限。普通管理员可按岗位组合授权，不能再授权。未分配权限的账号仅能查看工作台和自身角色。轮播和优惠券共用活动运营权限，校区基础数据与发布页共用校内配置权限。权限变更、重置密码和停用都会注销目标账号的会话。可在「角色与权限」修改自己的密码。 删除会注销全部会话。管理员回收站保留账号名和原授权，恢复时沿用删除前的启停状态。校级管理员不可删除。

原有 `create-admin` 和下表授权命令保留给本地部署及隔离测试，创建普通管理员。使用时在 `go/` 设置目标库、学校和 `CAMPUSHUB_ADMIN`。角色与权限页显示本次登录获得的权限。命令行授权后重新登录刷新菜单，接口每次独立校验。

| 管理端入口 | 授权命令 |
| --- | --- |
| 工作台统计与数据大屏 | `go run . grant-statistics` |
| 新生账号导入、导入历史 | `go run . grant-roster` |
| 账号管理、限制与解除 | `go run . grant-restriction` |
| 订单管理和订单详情 | `go run . grant-orders` |
| 申诉处理 | `go run . grant-resolver` |
| 发布内容审核 | `go run . grant-moderation` |
| 校区管理、基础数据、发布页配置 | `go run . grant-catalog` |
| 轮播图管理、优惠券管理 | `go run . grant-promotion` |
| 钱包核查 | `go run . grant-audit` |
| 操作日志 | `go run . grant-logs` |

发布页配置支持跑腿、技能、闲置和校园墙。保存草稿仅写入本标签页。提交理由并确认发布后，学生下次打开对应页面时读取新版本。可载入历史文案再发布。管理端不接受外部封面地址，轮播使用两端内置校园插画。详见[接口与数据口径](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md#admin-console)。

**新生账号导入**支持 [XLSX 模板](docs/superpowers/specs/campushub-ui/admin/学生名册模板.xlsx) 和 [XLS 模板](docs/superpowers/specs/campushub-ui/admin/学生名册模板.xls)。登录管理端下载任一模板，填写第一个工作表，选择文件后先预检再确认。每批最多 10,000 人，Excel 文件不超过 5 MB。一个年级的 7,000 至 8,000 人可一次导入，表头和空行不计入人数。以下是虚构示例。

| 入学年份 | 学号 | 姓名 | 性别 | 身份证号 | 电话号码 | 院系 | 班级 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 2026 | 0001 | 演示甲 | 男 | 00000020000101001X | 13800000001 | 计算机学院 | 软件一班 |

模板的录入区已设为文本。八列必填，入学年份为四位数，性别填男或女，电话填 11 位手机号或带区号的座机，姓名、院系、班级各不超过 64 个字符。学号、身份证号、电话请从原始资料按文本粘贴，保留前导零。若身份证号曾按数值保存，请对照原始资料重新输入。不要使用公式、跨行内容或额外数据列。忽略空白行，预检报告保留 Excel 行号。错误清单以 XLSX 下载，仅含行号和原因。

管理端按需加载 SheetJS CE 0.20.3（`xlsx`）读取工作簿、生成模板和错误清单。依赖和安装源已锁定在 `admin/package-lock.json`。工作簿在本地解析，向原导入接口发送八列文本，仅名册导入接口的 JSON 请求上限为 5 MiB。升级后请重启 Go 服务，刷新管理端并重新下载模板。旧三列文件无法直接导入。

**查看和修改**　校级管理员或同时拥有账号管理和名册导入权限的普通管理员，可从导入结果或近期批次进入“账号管理”。未注册的学生显示“待核验”，核验后列表只保留一行。通过“详情”查看完整学号和电话，“编辑”可修改八项，填写修改理由后保存。身份证号默认显示前六位和后四位。点击“查看完整号码”后可核对原号，查看会记入操作日志。可点击“隐藏号码”，30 秒后或窗口失焦时自动隐藏。编辑时新身份证号留空保留原号。仅有账号管理权限时，只能查看已有登录账号和执行限制操作。

**单个新增与删除**　在「账号管理 → 新增学生」填写同样的八项资料及原因，保存为单人批次，学生仍需自行核验。只有校级管理员可删除和恢复名册，已绑定或正在重新核验的账号保留限制入口。删除后移入回收站，无法注册、编辑或查阅证件。回收站中学号和证件号仍占用，误删请恢复。再次提交原 Excel 批次仅返回原批次编号，不会恢复学生。

更改已核验学生的姓名、学号或身份证号会立即注销其登录。学生在“旧账号核验”填写更新后的三项和原密码，自设新密码。账号编号、历史记录和原昵称保留。仅改其他五项不会影响已登录学生。

### uni-app x 学生端

学生端使用白底、深绿按钮和武职校园线描。登录页分别进入新生注册和旧账号核验。点击首页右上角直接展开校区列表，“＋ 发布”可发布跑腿或进入技能服务。“我的”可按状态查看订单、管理资料和优惠券。点账单行查看余额变化。插画与预设头像保存在 `app/static/campus/`，图标位于 `app/static/icons/`。闲置商品按标题显示带标记的分类示意图，商品成色与描述以卖家填写内容为准。

大厅、个人订单、会话与钱包流水的列表查询使用已完成核验的学生会话，携带 `Authorization: Bearer <token>`。会话失效返回 401，无权访问返回 403。重复读取只获取最新数据，不产生新订单、扣款或已读回执。列表新增字段不涉及数据库迁移。重新编译并启动 Go 服务后再联调学生端。

在 HBuilderX 打开 app/，按 manifest.json 的 Vapor、bytecode、TypeScript 配置运行 Android。测试设备连接开发机并启用 USB 调试后，用 adb reverse tcp:8080 tcp:8080 将设备本地端口转发到服务。地址定义在 app/common/auth.ts，避免将真实学生数据发送到演示接口。

**鸿蒙模拟器联调**　在 DevEco Studio 中启动模拟器，确认电脑上的 [Go 就绪检查](http://127.0.0.1:8080/readyz) 返回 `ready`。鸿蒙学生端访问的 `127.0.0.1` 指向模拟器自身，需要用 DevEco Studio 自带的 `hdc` 把模拟器的 8080 转发到电脑。以下命令在 PowerShell 中执行，按安装位置调整路径，并将 `-t` 后的设备地址换成第一条查询列出的目标。

```powershell
$hdc = 'D:\apps\DevEco Studio\sdk\default\openharmony\toolchains\hdc.exe'
& $hdc list targets
& $hdc -t 127.0.0.1:5555 rport tcp:8080 tcp:8080
& $hdc -t 127.0.0.1:5555 fport ls
```

确认目标设备一行显示 `tcp:8080 tcp:8080` 和 `[Reverse]` 后，即可在原页面重试。模拟器重启或重新连接后若提示“连接失败”，先查 `fport ls`，缺少这条映射时再运行 `rport`。保持 Go 监听本机回环地址即可。

导入名册后，学生在「新生注册」填写姓名、学号、身份证号并自设密码。旧账号重核还需输入原密码。核验后直接用学号和新密码登录。令牌仅保存在内存。请同步更新两个网页与 API，旧版签发接口返回 404，注册接口拒绝额外字段。掌握全部三项身份资料的人可能抢先注册他人未绑定的账号，启用真实名册前请评估此风险。

登录后在首页右上角从本校启用的校区中选择，切换时同步刷新轮播和接单大厅。首页不请求定位，不显示区域或楼栋选项。发布跑腿时在所选校区选择取送楼栋。个人中心可编辑昵称、预设头像、简介、技能标签及常用楼栋，查看和取消收藏，修改密码或退出。消息可查看订单会话与站内通知，技能服务从接单大厅进入，可发布、筛选、收藏和预约。圈子支持吐槽、闲置发布、作者撤下和见面、自提或平台配送交易。

## 身份接口

当前启动入口只挂载 /api/v2。旧版 /api/v1 人工审核保留历史测试，不能通过运行服务提交旧注册或审批。POST 使用 application/json，除登录、注册外使用 Authorization: Bearer <token>。客户端不得提交学校或角色。常规请求体最大 8192 字节。

| 方法和路径 | 参数与权限 | 成功与重复行为 |
| --- | --- | --- |
| POST /admin/login | 管理员账号 number、password | 200，返回 token、expiresAt、role、adminId、schoolAdmin、canManageAdmins、mustChangePassword 和业务授权标记。已完成首次改密的管理员同时收到 adminProfile。停用账号与凭据错误统一为 401。待改密时只允许改密或退出 |
| POST /admin/profile | 本校管理员 Bearer 会话，提交 `{"nickname":"校园服务台"}` 或 `{"avatar":"book"}` | 200，返回本人资料，如 `{"nickname":"校园服务台","avatar":"book"}`。每次只更新一个字段，重复设置同值不新增记录。400 输入错误，401 会话失效，403 非管理员、跨校或待改密。详见[管理员资料接口](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md#管理员本人资料) |
| GET /admin/managers | 校级管理员 Bearer 会话 | 200，默认不含已删除账号。加 `?deleted=true` 仅查回收站，额外返回 deletedAt。列表含本校管理员编号、管理账号、角色标记、停用与改密状态、授权、版本、创建时间 |
| POST /admin/managers | 校级管理员 Bearer 会话及 Idempotency-Key | 200，返回 id 和 version。新增、分配权限、停用、启用、重置、删除、恢复均记录操作者和原因。请求示例见[管理端接口](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md#管理员账号与授权) |
| POST /admin/roster/imports | 具 roster.import 的本校管理员，csv 为浏览器从 Excel 转换的 UTF-8 文本，preview 为预检开关 | 200，预检返回 count，确认返回 batchId 字符串及 count；同校相同规范化内容按原顺序重传返回原批次。冲突整批拒绝 |
| GET /admin/roster/:id | 学生名册编号，需账号管理和名册导入双权限 | 200，返回七项资料、maskedIdNumber、verified 和名册 version，不返回 idNumber |
| POST /admin/roster/:id/document | 同上，传详情中的 `{"version":1}` | 200，仅返回 idNumber，禁止缓存，每次成功查阅记一次日志。无密文或跨校 404，版本过期 409 |
| POST /admin/roster/:id | 同上，另传 Idempotency-Key、名册 version、修改理由及学生资料 | 200，返回 version 和 reverify。示例与冲突处理见[学生资料维护](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md#学生资料维护) |
| POST /admin/roster | 账号管理及名册导入双权限，八项资料、reason 和 Idempotency-Key | 200，返回 rosterId、batchId 和 version。学号或证件重复返回 409 |
| POST /admin/roster/:id/status | 仅校级管理员，Idempotency-Key、action、version、reason | 200，返回 rosterId 和新版本。仅未绑定名册可 delete 或 restore，示例见[学生资料维护](docs/superpowers/specs/2026-12-17-campushub-detailed-design.md#学生资料维护) |
| POST /register | `{"name":"演示甲","number":"0001","idNumber":"00000020000101001X","newPassword":"ExampleDemo123"}`，旧生重核另传 previousPassword | 201 `{"verified":true,"mustChangePassword":false}`。首次核验以姓名初始化昵称，保留旧资料。重复注册、身份或密码不符统一 400 identity_mismatch。响应丢失后先尝试新密码登录，若尚未核验再重试 |
| POST /login | 学生 number、password | 200，会话结构同管理登录，有效期 24 小时。未核验学生不能登录 |
| POST /password/change | 学生或管理员 Bearer 会话，提交 currentPassword、newPassword | 204，至少 8 字符且最多 72 个 UTF-8 字节，含大写、小写和数字，不同于当前密码。清除全部会话，旧令牌重试返回 401 |
| GET /me | 当前会话 | 200，返回 role、verified、restricted、canImport，已核验学生另返回 profile，重复读取不改变状态 |
| PATCH /me | 已核验且已改密的学生。示例 `{"nickname":"小甲","avatar":"leaf","bio":"爱摄影","tags":["摄影"],"buildingCode":"east-library"}` | 200，返回更新后的资料及 buildingName、buildingEnabled。未传字段保持原值，空楼栋编码清除选择。非法字段、异校或新选已停用楼栋返回 400 |
| GET /campuses | 同上，无请求体 | 200，items 列出本校启用校区、中心点、匹配半径和可选楼栋。无需提交用户坐标 |
| GET /favorites | 同上，无请求体 | 200，示例 `{"items":[{"skillId":"1","title":"摄影","available":true}]}`。已下架项隐藏标题 |
| POST /favorites | 同上，示例 `{"skillId":"1","saved":true}` | 200，返回 saved。false 表示取消，重复请求不重复写入。新增目标不存在、已下架或异校返回 404 |
| POST /logout | 当前会话 | 204，注销当前会话，重复请求返回 401 |

预检请求与结果示例。确认时把 preview 改成 false，服务端再次校验。

```json
{"csv":"入学年份,学号,姓名,性别,身份证号,电话号码,院系,班级\n2026,0001,演示甲,男,00000020000101001X,13800000001,计算机学院,软件一班","preview":true}
```

```json
{"count":1}
```

失败示例为 {"code":"duplicate_row","line":3}。400 包括 invalid_input（含请求超过 5 MiB）、invalid_header、invalid_row、invalid_year、invalid_gender、invalid_phone、invalid_department、invalid_class、duplicate_row、too_many_rows。超过 10,000 人时，too_many_rows 指向第一条超额记录在原表中的行号。401 为 invalid_credentials 或 invalid_session。403 为 forbidden 或 password_change_required。404 not_found 不区分异校和不存在。409 roster_conflict 不覆盖已有名册。注册和登录按接口限制每分钟每账号 15 次、每直连来源 120 次，超限返回 429 rate_limited。服务异常返回 500 internal_error。错误不回显证件号。

## 管理回收站（/api/v2）

使用本校管理员 Bearer 会话。删除与恢复需要对应模块权限，校级管理员拥有全部模块权限。写请求带 `Idempotency-Key`，相同账号、操作、请求号和参数重放原结果，换参返回 409。恢复时使用列表返回的删除编号，旧编号不能恢复后续删除。只读接口可重复查询。具体影响见[删除和恢复](deploy/README.md#删除和恢复)。

| kind | targetId | 授权 |
| --- | --- | --- |
| batch | 导入批次编号 | roster.import |
| order | 已结束订单编号 | orders.read |
| case | 已结案申诉编号 | case.resolve |
| audit、finding | 核查结论编号、历史差异对应的订单编号 | wallet.audit |
| campaign | 轮播或优惠券活动编号 | promotion.manage |
| post、skill、errand | 帖子、技能卡、已结束的跑腿编号 | content.moderate |

- `POST /admin/recycle` 删除示例为 `{"action":"delete","kind":"campaign","targetId":"12","version":3,"reason":"活动结束"}`。campaign、post、skill、errand 必须传当前版本，其余不传。成功返回 200 和 `{"removalId":"7","affected":1}`。批次的 affected 为实际影响的名册行数，可为零。
- `GET /admin/recycle?kind=campaign` 返回 200 和 `{"items":[{"removalId":"7","targetId":"12","affected":1,"actorId":"1","reason":"活动结束","deletedAt":"2026-12-21T08:00:00Z"}]}`。按删除编号倒序，每页最多 50 条，下一页可传 `before=7`。
- `POST /admin/recycle` 恢复示例为 `{"action":"restore","kind":"campaign","targetId":"12","removalId":"7","reason":"恢复管理记录"}`。返回同删除，恢复不改变交易状态。批次删除期间，重导相同批次返回 409，应先检查批次回收站。
- `GET /admin/closed-cases` 需要 case.resolve，返回 200 和 `{"items":[{"id":"5","orderId":"8","title":"图书取件","decision":"complete","resolvedAt":"2026-12-21T07:00:00Z"}]}`，按申诉编号倒序，支持 before，每页最多 50 条。钱包核查的差异列表额外返回 canDelete，服务端提交时重新检查。
- `POST /admin/publish/reset` 需要 catalog.manage，示例为 `{"kind":"errand","version":3,"reason":"恢复默认标题"}`，返回 200 和 `{"version":4}`。kind 可取 errand、skill、talk、item。历史保留新版本，学生端不再返回该项自定义配置。
- 理由为 1 至 200 字。无效参数返回 400，未登录返回 401，权限不足返回 403，目标不存在或跨校返回 404，状态不符、版本变化、重复删除或失效的恢复编号返回 409。失败不写入业务变更。

## 模拟钱包（D06 当前范围）

006 迁移创建钱包、资金来源、账单和幂等记录。学生完成核验后，从“我的 → 模拟钱包与账单”进入。所有金额均为整数模拟分，界面显示两位小数。模拟金额，仅供演示。没有真实资金收付。

| 接口（/api/v2） | 请求 | 返回 |
| --- | --- | --- |
| GET /wallet | 本人 Bearer 会话 | 200，availableFen 可用余额、topupFen 可用充值款、withdrawableFen 可提收入、frozenFen 冻结和 retryScope 重试范围 |
| POST /wallet/topups | 同上，另带 Idempotency-Key，请求体示例 `{"amountFen":2000}` | 201，示例 `{"fundId":"1","entryId":"1","availableFen":2000}`。充值不增加可提收入 |
| GET /wallet/entries | 可选 kind=topup、before=上一页最后流水编号 | 200，items 每页最多 30 项，按流水编号倒序，含 id、fundId、kind、deltaFen、beforeFen、afterFen、createdAt。收入可带 business，示例 `{"kind":"income","business":"skill","deltaFen":1200}`（节选）。skill 为技能收入，sale 为闲置售款，errand 为跑腿及配送收入。未分类时显示“收入” |

请求号使用 1–96 位英文字母、数字、短横线或下划线。同账号同动作同号同金额重放原结果，改金额返回 409 idempotency_conflict。无效金额、缺少请求号或非法分页参数返回 400，失效会话 401，未改密或无权限 403。事务失败不保留余额和流水变更。

学生端以服务端返回的账号范围为键，仅暂存未确认钱包操作的编号和金额，不保存令牌。断网或响应不确定时先查账单，再按原编号重试；重新登录同一账号也可恢复。不要在确认前清除本机数据。操作类型及原单编号编码在请求号中。

### 来源、冻结和支出

007 迁移按订单记录冻结来源和账单冻结变化。按本轮继续执行的方案，先用充值款，再用已结算收入，同类按创建时间和编号分摊。解冻恢复原来源，收入可再次消费。提现与退回沿用充值的鉴权、请求号和重放规则。

- POST /wallet/withdrawals 接收 `{"amountFen":300}`，只从未冻结收入模拟提现。
- POST /wallet/refunds 接收 `{"topupId":"1","amountFen":200}`，允许部分退回。充值流水的 refundableFen 为当前可退上限，选择非本人充值单返回 404。
- 成功返回 201，结构同充值，跨多个收入来源时返回最后一笔分录及最终可用余额。超额返回 422 insufficient_balance。账单 kind 支持 topup、withdrawal、refund、freeze、release、income、settlement。orderId 关联订单，frozenDeltaFen 表示冻结变化。

## 跑腿接口（/api/v2）

008 迁移增加订单、跑腿详情、状态事件和核查记录。仅限已核验且完成改密的本校学生。写请求沿用 Idempotency-Key，同号同参数返回原结果，换参数返回 409。学生端从首页进入大厅或发布，在“我的 → 我的订单”处理履约。

| 请求 | 参数 | 返回及限制 |
| --- | --- | --- |
| POST /errands | 示例见下方，截止时间换为未来时间 | 201，示例 `{"id":"1","state":"open","version":1}`。余额不足返回 422 和 shortfallFen，事务回滚 |
| GET /hall | campus、building、category、search、minFen、maxFen、sort。默认按截止时间，asc、desc 按报酬，type 按类别 | 200，items 最多 50 条。只返回可接摘要，隐藏交接说明。类别 pickup、buy、other、delivery、skill。`GET /hall?category=errand` 合并前四类，仍返回具体类别，例如 `{"category":"pickup","title":"图书馆取书","amountFen":800}`（节选）。大厅不接受非空 state，误传返回 400。技能的 deadline 表示最近可约开始时间，金额为购买价格，id 为技能卡编号 |
| GET /orders | 可选 id、before（上一页末条编号）、state。状态可选 open、active、submitted、completed、cancelling、cancelled、expired、disputed，其他非空值返回 400 | 200，仅返回本人参与订单及交付信息。先筛选再按编号倒序取最多 50 条。例如 `GET /orders?state=active` 的列表项含 `{"id":"9","state":"active"}`（节选） |
| GET /orders/1/timeline | 学生 Bearer 会话。首次不传参数，向前翻页传上一页末条版本，例如 before=3 | 200，示例 `{"items":[{"version":1,"state":"open","kind":"open","byMe":true,"createdAt":"2026-12-18T10:00:00Z"}]}`。版本倒序，每页最多 50 条。重复读取不改变状态 |
| POST /orders/{id}/actions | 示例 `{"action":"submit","version":2,"note":"已交付"}` | 200，返回 id、state、version。越权 403，不可见 404，版本或状态冲突 409 |

```json
{"title":"取书","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"虚构交接点","deadline":"2027-01-01T12:00:00+08:00","amountFen":800}
```

接单 accept 不重复扣款，接单人 submit 后由发布者 confirm，全额结算。未接单 cancel 直接取消。履约中 cancel 发起协商，对方 agree 或 reject，发起方可 withdraw。服务启动及随后每 30 秒检查过期订单，每批最多 100 笔，未接单过期释放原冻结。冻结明细合计与应付不符时回滚并记录核查。使用优惠券时按下方“校区轮播、优惠券与平台模拟补贴”处理。发单请求号仅在当前发布页保留，退出后如结果不明，请先核对我的订单。

学生可从“我的订单 → 查看订单进度”查看本人参与订单的时间线。before=0 表示第一页。非法编号或游标返回 400，失效会话 401，角色不符 403，无关或不存在的订单 404。取货、改约等同一状态下的操作按本人收到的事件展示，旧记录缺少事件类型时显示订单状态。

扫描任务同时检查履约和待确认阶段。演示环境暂按最新进度满 24 小时发送站内提醒，技能履约按双方已生效的约定结束时间计算。履约提醒为 `overdue`，待确认为 `confirmation_due`。同一订单版本每人最多一条，关联配送待确认时买家只收到主单提醒。提醒不结算、不解冻、不扣分，申诉中暂停。

## 消息与跑腿申诉（/api/v2）

009 新增消息、已读游标、校级过滤词与站内通知。已接单的历史订单直接以订单编号作为会话编号，不补造历史消息和通知。010 在原订单状态中加入 disputed，新增案件和补充材料表，原订单状态不变。升级与恢复沿用上文整库备份和 migrate 流程，出现新交易后须先核对增量。以下接口使用 Bearer 会话，学生须完成核验和改密。

| 接口 | 示例 | 返回及重试 |
| --- | --- | --- |
| GET /conversations | 无参数 | 200，仅返回本人参与的会话。示例 `{"items":[{"id":"1","title":"图书馆取书","nickname":"小林","avatar":"leaf","updatedAt":"2026-12-19T10:26:00+08:00","lastText":"已到图书馆","unread":1}]}`。昵称和预设头像取自对方公开资料，未设置时使用“同学”和 leaf。时间为最近消息时间，还没有消息时为订单创建时间 |
| GET /conversations/1/messages | 默认最近 50 条，after=2 增量或 before=3 向前翻页 | 200，items 按编号升序，两个游标不可同时为正 |
| POST /conversations/1/messages | `{"clientMsgId":"m2","text":"已送达"}` | 201，返回 id、mine、text、createdAt。同一发送人重发同号同内容返回原消息，改内容或订单返回 409 |
| POST /conversations/1/read | `{"messageId":"2"}` | 200，ok 为 true，重复或更旧的编号不回退 |
| GET /notifications | 可选 before=30 | 200，items 含 id、kind、target、targetId、read、createdAt，unread 为本人未读总数 |
| POST /notifications/1/read | `{}` | 200，返回已读通知，重复打开不重复扣减。订单和账单分别用 GET /orders?id=1 与 GET /wallet/entries?id=1 定位 |

空文本、超过 500 字或命中过滤词返回 400。无效会话 401，管理员进入学生会话 403，非参与人或他人的通知 404。学生端在聊天页内保留失败消息的请求编号，离开后请先核对历史。

### 申诉处理

在 go/ 下指定 CAMPUSHUB_SCHOOL 和 CAMPUSHUB_ADMIN，运行 `go run . grant-resolver` 为已有普通管理员授予 case.resolve。重新登录后显示订单申诉入口。名册与裁定分别授权，每次请求均复核权限。

| 接口 | 请求示例 | 响应 |
| --- | --- | --- |
| POST /orders/1/actions | `{"action":"appeal","version":3,"note":"送达地点有争议","evidenceId":"2"}` | 200，`{"id":"1","state":"disputed","version":4}`。可选证据限本单消息 |
| POST /orders/1/actions | `{"action":"supplement","version":4,"note":"已由同学签收"}` | 200，原案追加说明，可附 evidenceId。订单版本升至 5 |
| GET /admin/cases | 无参数 | 200，items 最多 100 件本校待裁定案件，含 id、orderId、version、reason、指定 evidence、statements 和 amountFen，无完整私聊 |
| POST /admin/cases/1/resolve | `{"version":5,"decision":"complete","responsibility":"none","reason":"双方确认签收"}` | 200，`{"id":"1","state":"completed","version":6}`。当事人通过 GET /orders?id=1 查看最近一次申诉的 caseId、decision、responsibility、explanation |

订单双方可在进行中、待确认或取消协商中申诉。申诉关闭未决取消申请，暂停结算和解冻。continue 恢复原履约阶段，cancel 按来源解冻，complete 全额结算。责任选项 none、payer、provider、both 分别代表无责任方、发布者、接单人、双方，责任方在裁定取消时扣分。技能申诉只支持继续或取消。

申诉、补充、裁定都需 Idempotency-Key。同一操作重试返回原结果，换参数、版本过旧或重复裁定返回 409。无效证据或缺少依据返回 400，无裁定权限返回 403，不可见案件返回 404。新增材料后须刷新再裁定。

## 校内数据维护（/api/v2）

011 迁移为既有楼栋增加版本，保留原启用状态。已有过滤词以启用状态保留，版本从 1 开始。新增 catalog_log 与业务变更在同一事务写入，升级及恢复遵循上文整库备份流程。

指定本校管理员后在 go/ 运行 `go run . grant-catalog`，重新登录管理端进入“校区管理”或“基础数据”。GET 和 POST /admin/catalog 都要求管理员 Bearer 会话及独立的 catalog.manage 权限。学校取自服务端。GET 的 campuses 仅含已启用校区，items 包括本校所有未删除的校区、楼栋、标签、过滤词（含已停用），history 为最近 50 条变更，记录操作人内部编号、对象、时间、原因、变更前后状态。POST 返回变更后的条目和新版 version。

| 操作 | POST /admin/catalog 请求体示例 |
| --- | --- |
| 新增校区 | `{"kind":"campus","code":"north","name":"北校区","enabled":true,"version":0,"reason":"新校区开放"}` |
| 编辑校区名称 | `{"kind":"campus","code":"north","name":"北湖校区","enabled":true,"version":1,"reason":"统一名称"}` |
| 停用校区 | `{"kind":"campus","code":"north","name":"北湖校区","enabled":false,"version":2,"reason":"场地维护"}` |
| 新增过滤词 | `{"kind":"word","name":"演示词","enabled":true,"reason":"测试过滤"}` |
| 新增楼栋 | `{"kind":"building","code":"east-lab","campus":"east","area":"教学区","name":"实验楼","enabled":true,"reason":"新楼开放"}` |
| 停用楼栋 | `{"kind":"building","code":"east-lab","enabled":false,"version":1,"reason":"维修"}` |
| 停用过滤词 | `{"kind":"word","name":"演示词","enabled":false,"version":1,"reason":"结束测试"}` |

恢复时传当前版本和 enabled=true。新增名称上限 64 字，理由必填且不超过 500 字。POST 请求头 Idempotency-Key 使用 1 至 32 位字母、数字、下划线或短横线。同号同内容返回原结果，同号换参数、重复条目或旧版本返回 409。格式错误返回 400，登录失效返回 401，权限不足返回 403。停用楼栋不改写历史名称，过滤词仅对后续聊天发送生效。

**删除基础数据**　校级管理员和获授「校内配置」的普通管理员可以在「基础数据」删除启用或停用的条目，关联订单、技能卡、商品和学生资料不会被级联删除。打开对应分类，点击行尾「删除」，核对名称及影响，填写删除理由后确认。临时隐藏请使用停用，可在原列表恢复。

`POST /api/v2/admin/catalog/delete` 要求本校 Bearer 会话、catalog.manage 和 Idempotency-Key。target 对楼栋传编码，其他条目传原名，version 取当前列表版本。以下为三类独立请求示例。

| 条目 | 请求体 |
| --- | --- |
| 聊天过滤词 | `{"kind":"word","target":"演示词","version":1,"reason":"不再过滤"}` |
| 楼栋 | `{"kind":"building","target":"east-lab","version":2,"reason":"场地撤销"}` |
| 技能标签 | `{"kind":"tag","target":"人像摄影","version":1,"reason":"合并分类"}` |

成功响应为 200，例如 `{"kind":"building","target":"east-lab","deleted":true}`。相同请求号和内容只执行一次并重放回执，同号异参或版本过期返回 409。无效类型、理由、请求号或版本返回 400，未登录 401，未授权 403，异校、不存在或已删除的条目用新请求号提交返回 404。不得通过该接口删除校区。

删除后，基础数据列表和学生端新选择均移除该条目，过滤词不再拦截消息，最近变更与操作日志保留。新增同名词条、标签或原楼栋时版本递增。未被引用的楼栋删除后释放编码。历史关联楼栋使用原编码再新增时必须与原校区、区域、名称一致，避免改写历史。恢复数据库时用迁移前备份另建副本，配回旧版服务和原密钥核对，避免直接覆盖现库。

校区编码为 1 至 32 位英文字母、数字、下划线或短横线，创建后保持不变。同校名称不可重复。新增成功返回 `{"kind":"campus","name":"北校区","code":"north","campus":"","area":"","enabled":true,"version":1}`。在“基础数据 → 楼栋”添加该校区的可选楼栋。停用后学生端下次打开首页或展开下拉菜单时移除该选项，校区与楼栋关联仍保留。

仅校级管理员可用 `POST /admin/campuses/north/delete` 删除无关联校区，需携带 Bearer 会话、Idempotency-Key 及 `{"version":1,"reason":"移除误建校区"}`。成功返回 200 和 `{"code":"north","deleted":true}`。此操作不可撤销。楼栋、闲置商品或活动仍有关联时返回 409 campus_in_use，含已停用、下架或过期记录。可改用停用。同号重试返回原回执，版本过期或同号换参为 409，参数错误为 400，登录失效为 401，越权为 403，不存在或跨校为 404。

## 账号限制和跑腿管理（/api/v2）

012 迁移保留原 restricted_until，为已有账号设置限制版本 1，新增 restriction_log 和 moderation_log，不补写既往操作。升级前备份，恢复沿用上文整库还原与增量对账步骤。只对目标管理员执行所需授权命令，重新登录后显示对应菜单。每次请求均复核管理员 Bearer 会话、学校和权限。

| 在 go/ 下执行 | 权限 | 范围 |
| --- | --- | --- |
| `go run . grant-restriction` | account.restrict | 查看本校学生内部编号、昵称、限制状态和最近操作，限制或提前解除 |
| `go run . grant-moderation` | content.moderate | 检索本校跑腿与技能卡、下架、解除技能卡上架限制或发起跑腿核查，不授予裁定权限 |

| 接口 | 请求示例 | 成功响应 |
| --- | --- | --- |
| GET /admin/restrictions | 可选学生编号 id、关键词 q、状态 status、批次 batch 及上一页末行的 cursor 作为 before | 200，每页最多 50 人。双权限可查批次及待核验学生，未注册行含 rosterId，无账号 id。列表 version 仅用于账号限制，rosterVersion 用于删除和恢复。仅校级管理员可用 `status=deleted` 查询回收站 |
| POST /admin/restrictions | `{"id":"2","version":1,"until":"2027-01-01T12:00:00+08:00","reason":"违规发布"}` | 200，返回学生状态与新版本。until 须在未来。提前解除改传 `{"id":"2","version":2,"lift":true,"reason":"核查结束"}` |
| GET /admin/moderations | 可选 id、category、state、before，如 `?category=pickup&state=active` | 200，items 含订单编号、类型、标题、金额、参与人内部编号、状态、版本和最近处置，不含交接说明和聊天 |
| POST /admin/moderations | `{"id":"1","version":1,"reason":"违规发布"}` | 200，示例 `{"id":"1","state":"cancelled","version":2}`。已接单转 disputed，案件标为 schoolReview |

两张列表均按编号倒序，每页最多 50 条。POST 传 Idempotency-Key，建议 32 位随机字母数字，同号同内容返回原结果。操作理由 1 至 500 字。格式错误 400，未登录 401，无权限 403，目标不可见 404，版本冲突、请求号换参或状态不允许 409。

账号受限期间禁止发单和接单，发布者的待接订单暂不公开，原冻结与截止时间保留。已有履约、申诉及本人钱包操作可继续。下架待接单按原来源解冻，已接未结算订单暂停履约并保留冻结。协商取消中的订单关闭取消申请，裁定继续时回到协商前的履约阶段。已完成、已取消、过期或核查中的订单拒绝再次下架。操作记录和业务变更同事务提交。

## 技能与信用（/api/v2）

013 新增校级技能标签、卡片详情与时段。demo 初始化摄影、编程、设计和语言学习。原个人标签保留，移除后只能选本校启用标签。原收藏和技能卡编号不变，缺少详情或时段的历史卡须补齐后才进入大厅。014 新增信用事件、评价和分数，初始 80 分，不追溯迁移前的完成奖励。015 新增预约快照、改约版本与跨业务查询视图。016 保留已有卡片的上下架状态，默认未锁定，新建校方处置日志。升级按上文备份、整库恢复演练和 migrate 流程执行。发生新订单后先保存增量并核对冻结、结算与信用记录。

校方在“基础数据”维护技能标签，POST /admin/catalog 使用 `{"kind":"tag","name":"人像摄影","enabled":true,"reason":"开设服务"}`。名称最多 12 字，停用及恢复沿用过滤词的版本规则。

“技能管理”沿用 content.moderate 权限。GET /admin/skills 接受 id、tag、state（active 或 hidden）和 before，返回本校 items 及最近处置。POST /admin/skills 需 Idempotency-Key，示例 `{"id":"1","version":1,"reason":"违规内容"}`。成功返回 `{"id":"1","version":2,"active":false,"locked":true}`，同时取消待接预约并解冻。解除时提交 `{"id":"1","version":2,"release":true,"reason":"复核通过"}`。解除后版本递增，仍保持下架。提供方须用最新版本编辑并主动上架。锁定期间提供方写入返回 403，自行下架不锁定。两种下架均保留已接订单。

学生接口使用本人 Bearer 会话，要求已核验并完成首次改密。写入传 Idempotency-Key，使用 1 至 96 位字母、数字、短横线或下划线。服务、预约、订单动作与评价分别去重。同号同参数返回原结果，换参返回 409。示例时间应换成实际未来时段。

| 接口 | 参数 | 成功响应 |
| --- | --- | --- |
| GET /skill-tags | 无 | 200，items 为可用标签名称数组 |
| GET /skills | 可选 id、campus、building、area、tag、search、minFen、maxFen、minCredit、at、before。mine=true 查看本人所有卡片 | 200，items 最多 50 条，含卡片版本、服务详情、未来 slots、信用分、mine 与 saved。at 传带时区的 RFC3339 时间 |
| POST /skills | 下方示例。编辑加 id、version，下架只传 `{"id":"1","version":1,"hide":true}` | 新建 201，编辑或下架 200，示例 `{"id":"1","version":1,"active":true}` |
| POST /bookings | `{"skillId":"1","version":1,"start":"2027-01-02T14:00:00+08:00"}` | 201，示例 `{"id":"9","version":1,"state":"open"}`。按服务端原价冻结，当前无券 |
| POST /orders/9/actions | action 与 version。提供方 accept 或 decline，买家接单前 cancel | 200，返回 id、state 和新版本。接单不扣款，提交及买家确认沿用 submit、confirm |
| POST /orders/9/reviews | `{"stars":5,"text":"准时交付"}`，文本选填，最多 500 字 | 201，示例 `{"id":"1"}`。完成后 168 小时内双方各一次，接收人由服务端确定 |
| GET /credit | 可选事件 id、分页 before | 200，score 与本人最近 50 条 items，含订单号、变动前后分值、规则版本、时间及收到的评价 |

```json
{
  "title": "校园写真",
  "content": "拍摄一小时，交付精修照片",
  "priceFen": 1200,
  "tag": "摄影",
  "building": "east-library",
  "slots": [{"start":"2027-01-02T14:00:00+08:00","end":"2027-01-02T15:00:00+08:00"}]
}
```

当前以预约开始时间为接单截止时间。接单前撤回、拒绝、过期及下架均按原来源解冻，下架不改变已接订单。接单与改约生效都校验双方时段，允许首尾相接。进行中可提交 `{"action":"reschedule","version":2,"start":"2027-01-02T16:00:00+08:00","end":"2027-01-02T17:00:00+08:00"}`，对方以新版本 approve 生效，任一方 dismiss 保留原时段。改约通知可定位订单。

非法输入返回 400，登录失效 401，自购或权限不足 403，不可见订单 404，旧版本、时段冲突或重复评价 409，余额不足 422 并返回 shortfallFen。技能和跑腿完成后双方各加 1 分，收到 4–5 星加 1 分、3 星不变、1–2 星减 1 分。仅违规取消且经裁定的责任方减 5 分。分数限制在 0 至 100，评价不影响账款。

## 校园墙与闲置交易（/api/v2）

017 新增帖子、下架记录、线下交易快照，扩展订单标题视图。见面与自提直接进入履约，订单截止时间允许为空，历史订单保持不变，待接订单仍强制要求截止时间。升级和恢复沿用前述整库备份及增量对账流程。

学生须使用本校核验并改密后的 Bearer 会话。校方需独立的 content.moderate 权限。写请求均传 Idempotency-Key（1 至 96 位字母、数字、短横线或下划线）。同号同参数返回原结果，换参冲突。学生从“圈子”选择吐槽或闲置，作者可切换“我的发布”查看撤下记录。下单后从“我的订单”进入聊天和交付。

| 接口 | 请求示例 | 成功响应 |
| --- | --- | --- |
| GET /posts | 可选 kind=talk 或 item、campus、id、mine、before、state | 200，items 按编号倒序，最多 50 条。公开列表仅显示本校可见内容 |
| POST /posts | `{"kind":"talk","body":"今天的晚霞很好看"}` | 201，返回 id、version、visible，不创建订单 |
| POST /posts | `{"kind":"item","title":"旧教材","body":"无缺页","condition":"九成新","priceFen":3000,"campus":"east","meet":true,"pickup":true}` | 201，见面、自提、平台配送可多选。下单后 stock 由 available 变为 reserved |
| POST /posts/1/hide | `{"version":1}` | 200，仅作者可撤下，本操作不取消已有交易 |
| POST /sales | `{"itemId":"2","version":1,"deliveryMode":"pickup"}`，见面使用 meet | 201，示例 `{"orderId":"9","version":1,"state":"active","goodsFen":3000,"deliveryFen":0,"discountFen":0,"frozenFen":3000}` |
| GET /admin/posts | 可选 id、kind、before、state（visible、hidden、available、reserved 或 sold） | 200，items 包括本校帖子和处置信息 |
| POST /admin/posts | `{"id":"2","version":2,"reason":"需核实物品描述"}` | 200，返回 id、version、visible。未完成交易保留冻结并进入申诉，已有案件则追加材料 |

卖家提交交付说明后由买家确认收货，货款全额结算为卖家可提现模拟收入，库存记为 sold。见面和自提均无运费、无配送单。订单沿用 POST /orders/{id}/actions 的 submit、confirm、cancel、agree、reject、withdraw、appeal 与 supplement。取消须双方协商同意或申诉裁定，单方申请不会解冻。校方只可裁定继续或取消。取消后释放库存并按来源恢复资金，已撤下物品保持隐藏。完成后按统一规则评价和记分。

非法输入或未开放的交付方式返回 400，无效会话 401，自购或越权 403，跨校或目标不可见 404，抢购失败、旧版本或请求号冲突 409，余额不足 422 并返回 shortfallFen。配送流程见下节。

## 关联配送（/api/v2）

018 给 posts 增加可选取货楼栋，存量物品不自动开通配送。新增 deliveries，扩展案件的会话证据约束和退货裁定字段，旧案证据仍关联原订单。升级前整库备份，失败回滚迁移事务。已产生新交易时先停写并保存增量，按上述恢复和对账流程处理，禁止单删配送或流水。

沿用前述鉴权和请求号。卖家发布闲置时指定 `"origin":"east-library"` 即可支持配送。买家在同校区选择收货楼栋，填交接说明、自定运费及接单截止时间。以下为无券示例，实际使用时改为未来时间。

```json
{"itemId":"2","version":1,"deliveryMode":"errand","deliveryFen":475,"destination":"east-canteen","instructions":"食堂门口见","deadline":"2030-01-01T12:00:00+08:00"}
```

`POST /sales` 返回 201，示例为 `{"orderId":"9","deliveryId":"10","version":1,"state":"active","goodsFen":3000,"deliveryFen":475,"discountFen":0,"frozenFen":3475}`。只冻结闲置单。非配送订单禁止携带配送参数。楼栋无效、跨校区、运费非正或截止时间无效返回 400。

- `GET /hall?category=delivery` 不向买卖双方展示本单，不公开详细交接说明。配送员向 `POST /orders/10/actions` 依次提交 `{"action":"accept","version":1}`、`{"action":"pickup","version":2}`、`{"action":"submit","version":3,"note":"已交接"}`。买家向闲置单提交 `POST /orders/9/actions`，正文 `{"action":"confirm","version":4}`，返回 200 和 `{"id":"9","state":"completed","version":5}`。两单每步同时递增版本，重试沿用原请求号。买卖双方接关联单或子单单独退款返回 403，跳过取货或版本已变返回 409。
- `GET /orders` 买家查两单，卖家在闲置单查看 deliveryState、origin 和 picked，配送员只看配送。无人接单到期自动取消两单。取货前由买卖双方在闲置单协商取消并通知配送员，取货后只可申诉。校方下架自动暂停两单。根单和配送会话的证据分别校验，不能引用另一会话的消息。
- 校方须具备 case.resolve 才能通过 `POST /admin/cases/{id}/resolve` 裁定。取货后取消示例为 `{"version":4,"decision":"cancel","responsibility":"none","reason":"已核实退货","returned":true,"freight":"pay"}`。pay 全付运费给配送员，refund 全退买家，缺任一确认返回 400。退回货款按原来源解冻。courier 表示配送员责任，both 表示买卖双方。禁止直接裁定完成。

## 校级运营统计（/api/v2，P1）

需单独授予 `statistics.read`。在 `go/` 目录选定目标库与学校，将 `CAMPUSHUB_ADMIN` 设为目标管理员账号，运行 `go run . grant-statistics`，重新登录后从“数据大屏”进入。重复授权不增加记录，统计权限不包含裁定、查账或名册访问。

使用管理员 Bearer 会话请求 `GET /api/v2/admin/statistics?date=2025-12-18`。省略日期时查询北京时间今天。成功返回 200，示例为 `{"date":"2025-12-18","verified":3,"errands":2,"skills":1,"deliveries":1,"openCases":1}`。只读查询可重复执行，每次重新核验权限。日期无效、晚于今天、参数重复或指定其他参数返回 400，失效会话 401，无权限 403。

范围为当前管理员所属学校的全部校区。按北京时间自然日统计，含当日零点，不含次日零点。新增认证按学生核验时间计数。按完成事件中的订单编号去重，独立跑腿、付费技能和闲置配送分别计数，取消不计完成。未办结申诉按当日结束时仍未结案的订单去重，含此前积压，今天统计至查询时刻。

## 回归测试

### 学生端浏览器联调

在 Windows 上使用 PowerShell 7.4 以上版本、Node、Go、PostgreSQL 命令行工具、HBuilderX 的 uniapp-cli-vite 插件和已安装的 Chrome 或 Edge。复用管理端锁文件中的 playwright-core。项目根目录执行以下命令，HBuilderX 路径按实际安装位置填写。

```powershell
Set-Location admin
npm ci
$env:HBUILDERX_HOME = 'D:\apps\HBuilderX'
npm run test:student
npm run test:student -- -Browser msedge
```

两条测试命令分别执行，需留出本机 8080、56591 端口。脚本重新编译学生端 Web 页面，在临时目录构建 Go 服务、初始化独立 PostgreSQL 实例并迁移，生成临时管理员，仅授予名册与活动权限。已有 8080 服务时直接退出，不会停止它。脚本不使用本机开发库，正常结束后关闭测试服务并清理本次临时目录。

测试以三个浏览器会话操作虚构学生账号。页面资源从本次 Web 构建读取，接口访问测试服务。测试拦截对外资源，分别验证充值、发布跑腿、聊天、交付确认和闲置下单的响应丢失重试。每次先由服务端实际处理请求，再丢弃响应，重试须使用相同编号和请求内容。学生端已关闭框架外部统计，校内运营统计仍由 Go 接口提供。

本地截图输出到 `app/unpackage/dist/student-checks/chrome/` 或 `msedge/`，同一浏览器再次执行时覆盖对应图片，未纳入 Git。浏览器视口和联网状态仅用于页面验证，Android 安装、校区切换及真实弱网另需设备联调。详见[验收记录](docs/acceptance.md)。

### 服务端与管理端

在 `go/` 下另配一个数据库名以 `_test` 结尾的专用测试库。使用键值式连接串，测试账号需有建 schema 权限。每个集成测试单独建 schema 并在结束时清理。未配置测试库时只运行单元测试，不能据此判定接口验收通过。

```powershell
$env:CAMPUSHUB_TEST_DSN = 'host=127.0.0.1 port=5432 user=campushub dbname=campushub_test sslmode=disable'
go test -count=1 -v ./...
go vet ./...
go build ./...
```

在 `admin/` 执行 `npm ci`、`npm test` 和 `npm run build`。浏览器回归需本机 Chrome、Edge，管理端测试使用 5187 端口。完整联调前通过 HBuilderX 构建学生端 Web 至 `app/unpackage/dist/build/h5/`。以下命令在 `go/` 执行，沿用上方专用测试库。每次新建虚构账号并动态分配测试服务端口，无需停止本机 8080 服务。

```powershell
$env:CAMPUSHUB_TEST_BROWSER = '1'
try {
    go test ./internal/identity -run TestConsoleBrowser -count=1 -v -timeout 6m
} finally {
    Remove-Item Env:CAMPUSHUB_TEST_BROWSER
}
```

只验证管理端可改用 `-run TestConsoleBrowser/roster`。设置 `CAMPUSHUB_E2E_SHOTS` 为本机已有目录可保存管理端虚构数据截图。独立运行 `npm run test:e2e` 仍需自行指定全新隔离服务和虚构管理员口令，不能指向开发数据。

## 校区轮播、优惠券与平台模拟补贴（/api/v2）

019 新增 campaigns、campaign_events、coupons、subsidies。旧订单不补券，按原价核对。升级前备份，失败回滚。已有核销时，按前述整库恢复与增量对账流程同时核对订单、冻结、券和补贴。本机开发库升级与隔离库复测分别记录在[验收记录](docs/acceptance.md)。

设置学校和管理员环境变量后在 go 目录执行 `go run . grant-promotion`，重新登录管理端可见“轮播图管理”和“优惠券管理”。仅本校具备 promotion.manage 权限的管理员可维护和查询。发行后保留原期限、金额和范围。下架不再展示或新发，已领券按原期限使用。所有写操作均须带 Idempotency-Key，重复提交同号同参数返回原结果，同号换参返回 409。预览无须请求号。

| 接口 | 示例与行为 |
| --- | --- |
| POST /admin/banners | `{"title":"开学福利","campus":"east","body":"校内教材活动","scope":"sale","thresholdFen":2000,"valueFen":400,"quota":100,"perUser":1,"position":0,"start":"2026-12-01T00:00:00+08:00","end":"2030-01-01T00:00:00+08:00","reason":"开学活动"}` 返回 201 和 `{"id":"3","version":1}`。范围可选 all、sale、skill、errand。activity 表示校园活动，省略门槛、面额和限额 |
| GET /admin/banners、POST /admin/banners/3 | 列表含 items、campuses。提交 `{"version":1,"enabled":false,"position":10,"reason":"结束展示"}` 调整顺序或上下架，返回 200 和新版本。按 position 升序、编号降序展示 |
| GET /banners?campus=east、GET /banners?id=3 | 学生查看有效轮播或活动详情。返回 items，含有效期、范围、claimed 已领总量和 mine 本人已领数 |
| POST /coupons/3/claim、GET /coupons | 已核验且未受限的学生提交 `{}`，201 返回券实例 `{"id":"8"}`。在“我的优惠券”查询 available、used、expired 状态。领取上限按历史发行数计算 |
| POST /quotes | 闲置 `{"kind":"sale","id":"2","version":1,"deliveryFen":500}`，技能 `{"kind":"skill","id":"3","version":1}`，跑腿 `{"kind":"errand","pickup":"east-library","amountFen":1000}`。200 返回 quoteId、grossFen、deliveryFen、discountFen、payableFen，命中优惠时另含 couponId 和 end |
| POST /sales、/bookings、/errands | 在上述示例正文中追加原样返回的 quoteId。无可用券兼容旧端按原价下单。个人订单可查 discountFen、payableFen。接单大厅仍展示原价 |
| GET /admin/subsidies?orderId=9 | 200 返回 items，含 campaignId、couponId、claimedAt、orderId、amountFen、reversal、createdAt。reversal 为 true 表示冲销。省略编号查看最近 100 条领券与核销记录 |

同校区且范围匹配的券按实际抵扣从大到小排序，同额按先到期、再按券编号升序自动选一张。门槛和抵扣均排除运费。可抵扣部分至少实付 1 分。报价不占券，提交时服务端重算。30.00 元教材加 5.00 元配送减 4.00 元券，实付 31.00 元。买家确认后卖家收 30.00 元，配送员收 5.00 元。取消或退货只退实付，平台撤销补贴，仍有效的券恢复，过期券失效。若裁定全付运费，则退 26.00 元并付配送员 5.00 元。

参数错误 400，会话失效 401，权限不足 403，报价已变更 409 quote_changed，重新预览并确认。领券冲突 409 分别为 claim_limit、coupon_exhausted 和 campaign_unavailable。余额不足 422 返回实付差额。失败不会留下冻结或核销。

## 钱包核查与大厅性能（/api/v2）

020 新增 wallet_audits 与流水、冻结来源索引，沿用 reconciliation_cases 保留既有差异。021 新增待接单截止时间索引，拆分大厅的跑腿、技能查询视图。升级沿用前述备份和恢复流程，原有订单、余额和流水不变。按截止时间展示时，先按相同条件在两类业务中各取前 50 条，再按截止时间升序、编号降序、类型升序取全局前 50 条。

指定学校与管理员账号后在 go 目录执行 `go run . grant-audit`，重新登录可见“钱包核查”。校内 wallet.audit 权限按次检查，核查操作不授予申诉裁定权。建议使用独立核查账号。金额均为模拟分，仅供演示。

| 方法 | 请求与返回 |
| --- | --- |
| GET /admin/reconciliations | 仅列本校最近 100 条已登记差异。示例为 `{"items":[{"orderId":"9","detectedAt":"2026-12-18T12:00:00Z"}]}` |
| GET /admin/reconciliations?orderId=10 | 输入根单或配送单。200 示例节选为 `{"orderId":"9","deliveryId":"10","version":5,"state":"completed","grossFen":3500,"discountFen":400,"reversedFen":0,"paidFen":3100,"frozenFen":0,"incomeFen":3500,"consistent":true}`。另含本单分录 lines、相关来源汇总 sources 和最近 50 条结论 notes。每次核查留痕，同一订单的差异记录去重 |
| POST /admin/reconciliations | 附 Idempotency-Key，传 `{"orderId":"9","version":5,"conclusion":"已复核货款、运费及补贴"}`，201 返回 id、version、conclusion、createdAt。结论只追加，使用根单当前版本，不写入姓名或证件信息。重复提交原请求返回原结果 |

仅在指定订单核查时重算涉及的资金来源。比对所有关联流水、未释放冻结、当前分摊、交易原价、补贴、冲销和收款分配。发现差异登记供复核，不自动调账。金额、账号等非约定写入字段返回 400，失效会话 401，无权 403，跨校或不存在 404，版本或请求号冲突 409。验证范围和环境见[验收记录](docs/acceptance.md)。

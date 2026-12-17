# 同窗集（CampusHub）

校园跑腿与技能互换毕业设计。当前可运行的是 Go 后端的学生账号与校园认证流程，对应需求规格说明书 V0.2 的 U01、U02 和 A01 中的身份审核。学生端 `app/` 仍为 uni-app x 模板，`admin/` 尚未接入。后续钱包只使用模拟金额，不接入真实支付。

## 本地启动

使用 Go 1.27 和 PostgreSQL。以下命令在项目根目录的 PowerShell 7 中执行。先准备一个专用空库 `campushub` 和有权建表的本地数据库账号。把示例连接中的用户名替换为自己的账号，数据库密码可通过 PostgreSQL 密码文件提供。配置仅用于本机演示。

```powershell
Set-Location go
$env:CAMPUSHUB_DSN = 'host=127.0.0.1 port=5432 user=campushub dbname=campushub sslmode=disable'
go run . migrate
$env:CAMPUSHUB_SCHOOL = 'demo'
$env:CAMPUSHUB_ADMIN = 'reviewer'
$env:CAMPUSHUB_ADMIN_PASSWORD = Read-Host '输入演示管理员密码' -MaskInput
try { go run . create-admin } finally { Remove-Item Env:CAMPUSHUB_ADMIN_PASSWORD }
go run .
```

- `migrate` 仅在新库执行一次。程序在事务中导入 `internal/identity/schema.sql`，创建学校、账号、会话、申请表和演示学校 `demo`。失败则整体回滚。已有业务库请先备份并使用单独的新库试运行，回退时切回原库。脚本不覆盖旧表，也不迁移存量数据。
- 管理账号由本机命令创建，重复执行不会重置密码。以后启动只需设置连接并在 `go/` 下执行 `go run .`。服务仅监听本机，按 Ctrl+C 退出。
- Gin 提供路由，GORM 和 PostgreSQL 驱动处理持久化与事务，pgx 识别约束错误。密码使用 bcrypt 散列，会话令牌仅保存 SHA-256 摘要。

## 身份接口

基础地址为 `http://127.0.0.1:8080/api/v1`。有请求体时使用 `Content-Type: application/json`，只接受单个 JSON 对象，大小上限为 8 KiB。登录后发送 `Authorization: Bearer <token>`。下表内的账号、密码和姓名均为虚构示例。

当前实现暂定学校代码、学号和管理员账号使用 1 至 32 位英文字母、数字、下划线或短横线，区分大小写。密码至少 8 个字符，最多 72 个 UTF-8 字节。姓名必填，最长 64 个字符。审核理由最长 200 个字符。会话有效期暂定 24 小时。

| 方法与路径 | 权限及请求示例 | 成功结果和重复请求行为 |
| --- | --- | --- |
| POST /register | 公开，`{"school":"demo","number":"S0001","password":"demo-password"}` | 201，`{"role":"student","status":"unsubmitted"}`，同校重复学号返回 409 |
| POST /login | 公开，字段同注册 | 200，`{"role":"student","status":"pending","token":"<token>","expiresAt":"2026-12-18T08:00:00Z"}`，每次成功创建独立会话 |
| POST /admin/login | 公开，`{"school":"demo","number":"reviewer","password":"<创建时设置的密码>"}` | 200，返回 admin 角色、token、expiresAt，每次成功创建独立会话 |
| GET /me | 已登录，无请求体 | 200，示例 `{"role":"student","status":"rejected","reason":"姓名需修正"}`，重复查询返回最新结果。管理员仅返回角色 |
| POST /applications | 学生，`{"name":"演示甲","number":"S0001"}`，学号须与本人一致 | 200，`{"id":1,"status":"pending"}`。待审时相同内容返回原编号，改名或已通过后再提交返回 409。驳回后重提生成新编号 |
| GET /admin/applications | 管理员，无请求体 | 200，`{"items":[{"id":1,"name":"演示甲","maskedNumber":"****0001"}]}`。每次只查本校当前待审申请 |
| POST /admin/applications/1/review | 本校管理员，将 1 换成申请编号。提交 `{"decision":"rejected","reason":"姓名需修正"}` 或 `{"decision":"approved"}` | 200，示例 `{"id":1,"status":"approved"}`。驳回须有理由。只允许审核一次，再次审核返回 409 |
| POST /logout | 已登录，无请求体 | 200，`{"ok":true}`。当前会话失效，再次请求返回 401 |

错误体示例为 `{"code":"invalid_credentials"}`。400 的 `invalid_input` 表示格式或字段不符合要求。401 的 `invalid_credentials` 表示登录失败，`invalid_session` 需要重新登录。403 的 `forbidden` 表示角色无权操作。404 的 `not_found` 统一处理缺失和跨校申请。409 的 `account_exists` 表示账号重复，`state_conflict` 需要刷新状态。500 的 `internal_error` 不返回数据库细节。

### 人工演示

可用虚构名册“demo 校，尾号 0001，演示甲”。先注册登录，故意用“演示乙”提交。管理员人工核对待办后驳回，学生通过 `/me` 查看原因，再以“演示甲”重提。管理员审核新编号后，学生无需重新登录即可查到 `approved`。退出后再次查询应返回 401。该流程未接入学校真实名册。

## 验证

在 `go/` 下另配一个数据库名以 `_test` 结尾的专用测试库。使用键值式连接串，测试账号需有建 schema 权限。每个集成测试单独建 schema 并在结束时清理。未配置测试库时只运行单元测试，不能据此判定接口验收通过。

```powershell
$env:CAMPUSHUB_TEST_DSN = 'host=127.0.0.1 port=5432 user=campushub dbname=campushub_test sslmode=disable'
go test -count=1 -v ./...
go vet ./...
go build ./...
```

2026-12-17 在 Windows amd64、Go 1.27.4、PostgreSQL 18.7 的隔离空库验证。测试代码在 `internal/identity/identity_test.go`。

| 范围 | 实测结果 |
| --- | --- |
| T01 身份部分 | 同校重复注册被拒，异校同号可注册。已验证驳回、修正重提、通过、重新登录和会话失效。仅已认证学生通过参与资格判断，尚无跑腿发单接口可联测 |
| N01、N02 身份部分 | 未登录、学生审核和跨校审核分别返回 401、403、404。审核列表隐藏完整学号 |
| 并发与事务 | 10 次相同并发申请仅产生 1 条待办。并发通过和驳回只生效一次。写入结论后注入错误，回滚后仍可审核 |
| 启动检查 | 从空库执行初始化和创建管理员，实际启动 HTTP 服务，管理员登录、查询空待办、退出成功 |

本轮没有验证学生端、管理端页面、账号限制和跑腿发单。当前环境未启用 CGO，未运行 Go 竞态检测器。

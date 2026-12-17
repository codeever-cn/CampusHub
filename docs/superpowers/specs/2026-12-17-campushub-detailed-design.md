# 同窗集（CampusHub）软件详细设计说明书

**V1.0 评审稿 · 2026-12-17**　依据 [软件需求规格说明书 V0.4](2026-12-17-campushub-requirements-design.md)

适用于学生端、校级管理端、后端和验收人员。本文定义目标实现。除第 1 节标注的工程现状外，表名、路由、状态码及算法均为设计方案。第 10 节集中列出需要业务评审的选择。

[工程边界](#architecture) · [身份](#identity) · [两端交互](#ui) · [数据模型](#data) · [履约](#orders) · [账务](#money) · [接口](#api) · [协作与治理](#governance) · [迁移与验收](#test) · [评审](#review)

<a id="architecture"></a>
## 1. 工程边界与调用关系

现有 `go/main.go` 连接 PostgreSQL，默认监听 `127.0.0.1:8080`，挂载 `identity.Router`。`go/internal/identity/` 已有注册、登录、人工认证和审核，共八个路由。`app/pages.json` 只注册模板首页，`admin/` 为空。现有 `migrate` 只初始化空库，不能用于升级。三项核验、订单及钱包尚待实现。

V0.4 已明确付费技能取代互换，跑腿报酬、技能费、闲置售款及配送费均可在结算且未冻结后模拟提现。旧版仅跑腿可提现的约束不再用于本设计。全程无真实资金收付。

```mermaid
flowchart LR
  S[uni-app x 学生端] --> H[Gin 路由与 DTO]
  A[Vue 3 校级管理端] --> H
  H --> I[身份与权限]
  H --> O[订单与交易服务]
  H --> C[内容与运营]
  O --> W[模拟钱包]
  O --> P[优惠券]
  O --> M[会话与信用]
  I & O & W & P & M & C --> R[各模块 Repository]
  R --> D[(PostgreSQL)]
  J[到期与对账任务] --> O
```

保留单进程部署。组合入口统一注册路由，业务包按职责拆分。Handler 解析参数、提取会话、输出专用 DTO。Service 接收 `context.Context`、可信主体和命令，校验资格并控制 GORM 事务。Repository 接收同一事务句柄，按学校过滤。禁止模块自行提交内层事务或直接更新其他模块的表。

| 目标模块 | 写入职责 | 对外协作入口 |
| --- | --- | --- |
| identity、campus | 名册、账号、会话、校区、楼栋、限制 | RequireActor、CheckEligibility、ResolveCampus |
| errand、skill、market | 跑腿详情、服务与排期、帖子与库存 | ReserveItem、BookSlot、CreateDelivery |
| order | 通用状态、参与方、金额快照、变更历史 | Place、Accept、Submit、Confirm、Resolve |
| promotion、wallet | 券与补贴、资金来源及不可覆盖的流水 | Quote、Redeem、Reverse、Freeze、Release、Settle |
| message、credit | 会话成员、通知、评价和分值变化 | OpenConversation、Notify、ApplyEvent |
| admin | 操作授权、核查、裁定记录 | 通过订单服务执行裁定，通过钱包只读接口核查 |

<a id="identity"></a>
## 2. 名册、注册和授权（U01–U03、A01、N01、N02）

1. **导入**。Vue 3 提供模板下载、预检、确认、批次结果。建议首版用 UTF-8 CSV，姓名、学号、身份证号均按文本解析。去除外围空格，保留学号大小写和前导零，证件末位 x 转 X。拒绝缺项、非法格式及批内冲突。学校来自管理员会话。建议整批通过才写入，重复批次返回原结果，冲突显示行号与原因。
2. **存储**。建议保留校内学号及带密钥的三项组合摘要。以长度前缀编码学校、学号、姓名、证件号，计算 HMAC-SHA-256，保存密钥版本。核验密钥独立于数据库保管，轮换需保留旧版验证能力或重新导入。原始文件和证件号不写入日志、缓存、导出与错误详情。
3. **注册**。学校由部署上下文解析。锁定名册行，比较组合摘要并校验未绑定。初始密码为 `Wtc@` 拼接本次输入的规范化证件号末六位，沿用 bcrypt 存储哈希。同事务创建学生账号、绑定名册、设置 `must_change_password=true`。返回注册结果，不返回密码。核验失败统一反馈，按来源及账号限制重复尝试。
4. **登录**。学生以学号登录，管理员走独立入口。沿用 Bearer 会话与令牌哈希，现有有效期为 24 小时。首登受限会话仅可改密、退出。改密验证当前密码，建议沿用至少 8 字符且不超过 72 个 UTF-8 字节，必须含大写、小写和数字，拒绝初始密码。成功时更新哈希、清除标志并注销该账号全部会话，重新登录。旧会话不可继续访问。
5. **边界**。名册匹配不能独立证明操作者本人。推算式初始密码限虚构演示。真实部署前需另行评审激活、找回及资料保留方案。个人资料只允许更新昵称、头像、简介、技能标签和常用区域。

| 主体 | 允许 | 服务端拒绝 |
| --- | --- | --- |
| 匿名 | 注册、登录、帮助 | 校内内容和业务数据 |
| 正常学生 | 同校公开摘要、本人订单与账单、参与会话 | 自接、自购、代确认、跨校访问 |
| 受限学生 | 已成交履约、沟通、申诉、本人资金处理 | 发布、新成交、改约。到期任务照常关闭 |
| 校级管理员 | 按授权导入、内容治理、配置运营 | 跨校管理、任意读取私聊、改账改分 |
| 裁定人、核查员 | 前者裁定授权案件，后者只读核查指定业务账目 | 两种权限互不隐含，均不得覆盖历史 |

每次请求重新校验账号状态及资源关系。公开 DTO 去掉学号、证件号、精确坐标和交接点。详情按参与角色投影，配送员只获得取送所需信息。

<a id="ui"></a>
## 3. 两端页面及交互（H01、H02、L01、U04、F01–F03、A02–A07）

| 页面 | 数据与操作 | 异常及返回行为 |
| --- | --- | --- |
| 首页 | 校区选择 → 券与活动轮播 → 接单大厅。按类型、金额区间筛选，支持类型、金额、附近排序。跑腿显示“接单”，技能显示“预约” | 主动授权后匹配校区，拒绝、撤销或无法匹配时手选。切换清空游标并丢弃旧请求结果 |
| 圈子 | 吐槽与闲置分栏，发布、撤下、查看详情。闲置展示成色、价格、校区与交付选项 | 吐槽无购买按钮。已锁定商品禁止再次购买，下架后订单仍可查 |
| 消息 | 会话、未读通知、订单跳转、文本重发 | 离线保留发送状态，恢复后按消息编号去重。权限变化后停止拉取 |
| 我的 | 资料、收藏、按类型和角色筛选订单、钱包、设置与退出 | 失效收藏可移除。退出清理会话及账号缓存 |
| 订单确认与详情 | 显示交易角色、原价、优惠、运费、实付、冻结后余额、时间线和关联单 | 金额变化重新确认，余额不足显示缺口。超时先查原请求，返回详情刷新可用动作 |
| 钱包与账单 | 余额构成、冻结、模拟充值、提现、原充值退回、流水详情 | 钱包、发单与支付确认页、账单固定显示“模拟金额，仅供演示” |
| Vue 3 管理端 | 名册批次、账号限制、内容检索、校区楼栋、标签和过滤词、轮播与券、申诉、钱包核查、操作日志 | 菜单按授权展示，后端再次校验。处置前显示业务状态与影响，要求理由，冲突后重新读取 |

学生端沿用现有 `.uvue` 页面及 `main.ts` 入口，四项底部导航通过 `pages.json` 注册。列表统一处理加载、空结果、失败重试和末页。提交中锁定按钮，非敏感草稿可恢复。详情按钮取自服务端 `allowedActions`，实际提交仍检查版本与权限。

<a id="data"></a>
## 4. PostgreSQL 数据模型

下表为逻辑字典。除现有表外，默认主键为 bigint，时间用 timestamptz，金额为非负 bigint 模拟分，变动量允许正负。学校字段沿用 `schools.code`，跨表业务关系用 `(school,id)` 复合外键约束。客户端用字符串传递大整数编号。

```mermaid
erDiagram
  ROSTER ||--o| ACCOUNTS : binds
  ACCOUNTS ||--o{ ORDERS : pays
  ORDERS ||--o| DELIVERY_LINKS : sale
  ORDERS ||--o| DELIVERY_LINKS : delivery
  ORDERS ||--o{ HOLDS : freezes
  FUNDS ||--o{ HOLDS : supplies
  ORDERS ||--o{ PAYOUTS : allocates
  ORDERS ||--o{ REDEMPTIONS : records
  ORDERS ||--o{ CASES : disputes
  ORDERS ||--o{ ORDER_EVENTS : changes
```

| 表或表组 | 关键字段 | 约束与查询 |
| --- | --- | --- |
| schools、accounts、sessions、applications | 现有学校、账号、会话和申请。账号增 verified_at、must_change_password、restricted_until | 保留 school + role + number 唯一性，旧申请只读 |
| import_batches、roster、profiles、grants | batch_id、number、digest、key_version、account_id、nickname、permission | 校内学号唯一，绑定账号唯一。管理员授权按学校生效 |
| campuses、areas、buildings、tags、favorites | parent_id、enabled、owner_id、target_type、target_id | 层级归属校验，停用保留历史，收藏按人和目标唯一 |
| orders、order_events | kind、payer_id、provider_id、state、resume_state、version、deadline、gross、discount、net、snapshot | gross = net + discount。版本条件更新，事件按订单与版本唯一。待接单按到期时间建部分索引 |
| errands、skills、bookings | order_id、category、pickup、destination、price、start_at、end_at、revision | 跑腿详情与订单一对一。预约起点早于终点，签约保留版本 |
| posts、items、delivery_links | author_id、kind、condition、status、sale_id、delivery_id | 每件物品至多一个有效购买锁，两个关联单号各自唯一且不同 |
| banners、activities、coupon_rules、user_coupons、redemptions | scope、threshold、value、quota、valid_from、valid_to、owner_id、order_id、status | 券实例最多一条有效核销，撤销保留历史，领取计数加锁 |
| wallets、funds、holds | owner_id、source_type、source_id、available、frozen、order_id、amount、status | 每人一个钱包，来源与订单组合唯一。可用和冻结均不可为负 |
| payouts、ledger、reconciliations | order_id、payee_id、purpose、event_id、bucket、delta、balance_after、difference | 分账按单与用途唯一，流水按事件和分录序号唯一。按用户、时间和编号倒序查询 |
| requests、outbox | actor_id、action、request_id、payload_hash、result、event_key、sent_at | 主体、动作和请求号唯一，通知事件键唯一，不保存敏感请求体 |
| conversations、members、messages、notifications | order_id、participant_id、sender_id、client_msg_id、read_id | 发送人和客户端消息号唯一，会话内按消息序号分页 |
| cases、evidence、reviews、credit_events、audit_log | root_order_id、status、decision、reviewer_id、score、reason、operator_id | 同一交易组最多一件未结案申诉，每单每人一次评价，信用事件按来源和对象去重 |

大厅将符合条件的跑腿与技能摘要用 UNION ALL 合并，先限制学校、校区、可见状态，再应用价格和类型条件。按校区、状态、金额与主键建组合索引。排序字段采用允许列表，游标含排序值、类型和主键，避免同价跨表漏项。动态值统一绑定参数。

<a id="orders"></a>
## 5. 订单状态与并发控制（R01–R05、S01–S04、F02、F03）

### 5.1 跑腿状态机

| 原状态 | 命令与前置条件 | 新状态 | 同事务副作用 |
| --- | --- | --- | --- |
| 草稿 | 发布者填写类型、标题、取送区域与楼栋、交接说明、未来截止时间及正数报酬 | open 待接单 | 核销、冻结实付后公开 |
| open | 合格同校学生在截止前接单，排除发布者和关联卖家 | active 进行中 | 写入唯一接单人、会话和通知，不扣款 |
| open | 发布者取消、违规下架或到期无人接单 | cancelled 或 expired | 关闭公开入口，释放原资金与券占用 |
| active | 接单人提交交付说明 | submitted 待确认 | 写入时间线并提醒发布者 |
| submitted | 发布者确认 | completed | 结算、生成互评资格 |
| active、submitted | 参与人申请取消 | cancelling | 保存原阶段和申请人，保持冻结 |
| cancelling | 对方同意，或对方拒绝、申请人撤回 | cancelled 或原阶段 | 同意才释放冻结 |
| active、submitted、cancelling | 当事人申诉或授权管理员核查 | disputed | 关闭未决取消，保存履约阶段，暂停结算与解冻 |
| disputed | 授权裁定人决定继续、取消或跑腿已履约 | 原阶段、cancelled 或 completed | 只执行对应的一种资金动作，通知参与人 |

接单、取消、过期共用状态与版本条件，按数据库实际时间判断截止点。以下为普通跑腿在资格检查及加锁后的条件更新示意，影响零行时重新读取并区分过期、已接和版本冲突。

```sql
UPDATE orders
SET provider_id = $1, state = 'active', version = version + 1
WHERE school = $2 AND id = $3 AND version = $4
  AND kind = 'errand' AND state = 'open' AND provider_id IS NULL
  AND payer_id <> $1 AND deadline > clock_timestamp()
RETURNING id, version
```

到期任务按截止时间分批取候选编号，逐单走相同服务，重启后补扫。已接单超时仅提醒。终态不可再次结算。受限期间暂停未成交业务，到期时间不延长，解除限制不复活已关闭记录。

### 5.2 技能预约

提供方发布带价格、区域、标签和可用时段的技能卡。购买方选择时段并确认冻结，生成待接受预约。仅卡片提供方可以接受或拒绝。撤回、拒绝或到期释放冻结。接受时按账号编号顺序锁定双方排期，冲突条件为 `旧开始 < 新结束 且 新开始 < 旧结束`。例如 14 至 15 时与 15 至 16 时可相接。

改约新增版本，双方同意前保留旧时段，生效前再次检查冲突。旧版本返回冲突。已接单后下架不改成交快照。提供方提交服务结果，买家确认，按原价结算。争议期间暂停改约及结算。

### 5.3 闲置交易和配送

```mermaid
sequenceDiagram
  participant B as 买家
  participant O as 订单服务
  participant W as 钱包服务
  participant S as 卖家
  participant R as 配送员
  B->>O: 确认报价和配送方式
  O->>O: 锁库存、重算优惠、创建交易组
  O->>W: 冻结实付一次
  O-->>S: 提交成功后通知备货
  alt 见面或自提
    S->>O: 提交交付
  else 跑腿配送
    R->>O: 接关联单并取货
    R->>O: 提交送达
  end
  B->>O: 确认收货
  O->>W: 按货款和运费分别结算
  O-->>B: 返回已完成状态与账单
```

商品用 `available → reserved → sold` 条件更新，同一商品抢购失败者不核销、不冻结。见面与自提只创建货款订单。配送以闲置单为根，跑腿子单记录运费和履约进度，资金归根单统一管理。子单禁止独立支付、用券、确认或退款。买家查两单，卖家查看备货与取货信息，配送员仅见配送所需内容。

无人接单到期建议联动取消、还原库存，已撤下的商品保持隐藏。取货后发生异常则锁定交易组进入申诉，不自动退货或分配运费。取货、送达、确认须依次推进，任一步失败均不提前结算。

<a id="money"></a>
## 6. 模拟钱包与优惠（W01–W08、P01、P02、N03、N06）

### 6.1 资金来源和记账

所有金额接口使用整数模拟分。输入框以十进制文本解析，拒绝三位小数、负值和溢出，展示两位小数。充值、提现、退回必须大于零。账单记录事件编号、交易组、来源、用途、前后金额和时间。

| 动作 | 资金变化 | 防重与限制 |
| --- | --- | --- |
| 模拟充值 | 新增独立充值来源，增加可用充值款 | 同一请求仅生成一笔，不增加可提现额 |
| 冻结 | 建议按充值时间和编号先用充值，再用收入。逐来源可用减、冻结增 | 一次锁定足额来源，不足整笔回滚 |
| 解冻 | 原来源冻结减、可用增 | 只处理仍有效的占用，取消不改变资金性质 |
| 结算 | 付款人冻结减，平台补贴记支出，收款人按原价新建收入来源 | 一次性消费占用，分账后校验总额，平台不抽成 |
| 模拟提现 | 仅扣已结算且未冻结收入 | 不采集任何收款资料，超过上限拒绝 |
| 模拟退回 | 扣原充值来源可用款 | 上限为原充值减已消费、冻结、已退回，可提现额不变 |

每笔充值满足 `原额 = 可用 + 冻结 + 已消费 + 已退回`。收入来源对应等式将已退回替换为已提现。钱包总额为各来源可用与冻结之和。核查任务按流水重算余额，比较有效占用与未结算实付，按交易组汇总补贴和收款，差异登记工单，不自动改账。

### 6.2 领券、核销与分账

领取时锁定规则，检查校区、活动状态、有效期、总量和个人限额。预览只计算，不占券。建议适用金额达到门槛时取 `min(面额,适用金额)`，按抵扣额降序、到期时间升序、券编号升序选一张。订单提交重新核验券归属和价格，变更则返回新报价，用户重新确认。核销记录与冻结同事务。取消保留冲销记录，建议恢复仍有效的券。零实付仍生成订单和核销记录，不创建零额资金占用。

**教材配送算例，单位为模拟分。** 货款 3000，运费 500，优惠 400。买家实付 3100，平台补贴 400。假设买家有充值 2000、收入 1500。

| 阶段 | 买家可用充值 | 买家可用收入 | 冻结 | 卖家新增收入 | 配送员新增收入 | 平台已支出 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| 初始 | 2000 | 1500 | 0 | 0 | 0 | 0 |
| 下单 | 0 | 400 | 3100 | 0 | 0 | 0 |
| 分支一，完成 | 0 | 400 | 0 | 3000 | 500 | 400 |
| 分支二，未接单取消 | 2000 | 1500 | 0 | 0 | 0 | 0 |

两个分支均从下单行出发。完成时 `3100 + 400 = 3000 + 500`，取消时不能把 400 补贴退入买家钱包。

### 6.3 事务和幂等

1. 校验会话和格式。以主体、动作、请求号定位请求，摘要覆盖目标编号、金额、版本和交付方式。相同请求返回原结果，编号相同但参数不同返回 409。重放先核对访问资格，再读取原结果，避免被新状态误判。
2. 在事务中抢占唯一请求记录。并发相同请求等待首笔提交。按固定次序锁定涉及的账号、根单、子单、商品或排期、券、钱包、资金来源，同类按编号升序。重新校验状态与限制。
3. 调用各模块事务接口，写业务记录、占用、核销、分账、流水、信用事件与待通知事件。核对金额守恒后保存结果并提交。失败全部回滚；余额不足等未成功请求不占成功编号，补足后可重试。
4. 提交后投递通知，以事件键去重。断网使用原编号重试，禁止另起编号重复付款。即使换编号，订单终态、商品锁和唯一分账约束仍限制重复履约。

<a id="api"></a>
## 7. HTTP 接口设计（N07）

现有 `/api/v1` 人工审核接口样例见 [README](../../../README.md)。建议目标契约使用 `/api/v2`，避免旧注册语义混用。下表均省略该前缀。除注册和登录外需 `Authorization: Bearer <token>`。修改订单及资金请求必须带 `Idempotency-Key`，更新已有业务携带 `version`。本人、学校、结论权限和最终金额由服务端确定。

| 方法与相对路径 | 调用方与输入 | 成功响应要点 |
| --- | --- | --- |
| POST /register、/login、/admin/login | 注册传 name、number、idNumber，登录传 number、password | 注册返回账号状态，登录返回 token、expiresAt、role、mustChangePassword |
| POST /password/change、/logout | 当前会话，改密传 currentPassword、newPassword | 204，会话失效 |
| GET /me、PATCH /me | 本人，更新仅允许个人资料字段 | 个人资料、限制状态 |
| GET /campuses、/banners、/hall | 学生，campusId、type、minFen、maxFen、buildingId、sort、cursor | items、nextCursor，公开摘要 |
| POST /errands、/skills、/bookings | 学生，跑腿详情与报酬、技能与定价、技能编号与时段 | 业务编号、状态与版本 |
| GET /posts、POST /posts、POST /sales | 学生，帖子类别、内容或商品编号与交付方式 | 帖子摘要或订单与配送编号 |
| POST /coupons/{id}/claim、/quotes | 学生，券规则编号或交易对象及配送方式 | 券实例或报价、有效期、优惠明细 |
| GET /orders、/orders/{id} | 参与人，角色、类型、状态或编号 | 订单摘要、时间线、允许动作 |
| POST /orders/{id}/actions | 参与人，action、version、说明或证据引用 | 新状态、版本和可见金额 |
| GET /wallet、/wallet/entries | 本人，按类型和游标筛选 | 可用、可提、冻结、来源或流水 |
| POST /wallet/topups、/wallet/withdrawals、/wallet/refunds | 本人，amountFen，退回另传 topupId | 流水编号与操作后余额 |
| GET /conversations、/notifications，POST /conversations/{id}/messages | 会话成员，发送传 clientMsgId、text | 会话摘要、未读数或消息编号 |
| POST /orders/{id}/reviews、/orders/{id}/cases | 当事人，星级与评价或理由、经过和证据编号 | 评价或申诉编号 |
| POST /admin/roster/imports、/admin/restrictions | 授权管理员，名册文件或目标、理由、时限 | 批次结果或限制记录 |
| POST /admin/moderations、/admin/banners、/admin/coupon-rules | 内容或运营权限，目标与理由、轮播配置或券规则 | 操作编号与生效状态 |
| POST /admin/cases/{id}/resolve、GET /admin/reconciliations | 裁定人提交结论、理由与版本，核查员按业务号查询 | 结果与审计编号或脱敏差异 |

**示例一，学生确认配送报价。** `POST /sales`，请求号 `demo-sale-001`。报价绑定用户、商品、费用和券版本。以下编号均为虚构值。

```json
{"itemId":"101","deliveryMode":"errand","quoteId":"q101","version":3}
```

成功返回 HTTP 201，同编号重试返回原结果。

```json
{"orderId":"501","deliveryOrderId":"502","state":"reserved","goodsFen":3000,"deliveryFen":500,"discountFen":400,"frozenFen":3100,"version":1}
```

**示例二，买家确认收货。** 送达后重新读取根单，假设当前版本为 4。`POST /orders/501/actions`，请求号 `demo-confirm-001`。

```json
{"action":"confirm","version":4}
```

```json
{"orderId":"501","state":"completed","deliveryState":"completed","version":5,"remainingHoldFen":0}
```

错误沿用 `code` 字段。例如余额不足返回 `{"code":"insufficient_balance","shortfallFen":100}`。客户端按错误码展示中文，不直接显示数据库异常。

| HTTP | 业务码 | 调用端处理 |
| --- | --- | --- |
| 400 | invalid_input、identity_mismatch | 修正输入，身份不匹配不提示具体字段 |
| 401、403 | session_expired、password_change_required、forbidden | 重新登录、转改密页或停止操作 |
| 404 | not_found | 不存在及不可见资源统一提示 |
| 409 | stale_version、already_taken、quote_changed、idempotency_conflict | 刷新状态或报价，编号冲突不得自动换号重发 |
| 422 | insufficient_balance、refund_limit、slot_conflict | 展示缺口、可退上限或重新选时 |
| 500、503 | internal_error、unavailable | 保留原请求号，恢复后查询或重试 |

<a id="governance"></a>
## 8. 消息、信用与治理（M01、M02、C01、A03–A06）

- **通信**。接单、预约或购买后建双人会话。配送场景分离买卖双方与跑腿双方会话。每次读取与发送校验成员，过滤空文本和禁用词。建议首版前台增量轮询，使用最后消息编号续传，已读位置只能前移。通知点击后重新鉴权。
- **信用**。按建议初始 80 分，完成双方各加 1 分，7 天内可评一次。收到 4–5 星加 1，3 星不变，1–2 星减 1。违规取消经裁定责任人减 5，普通取消不扣分。每次限制在 0–100，按 90、70、60 分界。保存生效事件、前后值和理由。关联单按独立履约角色评价，避免重复奖励的口径见第 10 节。
- **治理**。下架待接任务调用取消服务，已接未结算订单转核查，历史订单保留。停用楼栋只影响新增选择。证据只能引用当事人可见且与案件相关的消息，管理员只读提交的证据。裁定写入操作者、理由、责任人、前后状态和时间，与账务同事务。
- **统计（P1）**。按学校当地日期取左闭右开区间，分别按核验时间、完成时间和期末未结案状态计算。按业务编号去重，取消不计完成。配送子单单列，避免混入独立跑腿数。

<a id="test"></a>
## 9. 迁移、恢复与验收

### 9.1 从现有身份库升级

1. 在隔离 PostgreSQL 中备份并验证恢复。盘点学校、账号、有效会话、申请各状态数量和重复学号。记录当前应用版本与数据库版本，禁止在存量库重复执行空库脚本。
2. 建议新增版本化迁移，先添加可空绑定与状态字段，再建名册、订单、钱包等表和索引。保留原账号 ID、密码哈希、审核历史。旧账号不能仅据学号自动绑定，待核验名单单列，管理员与学生分开迁移。
3. 先用虚构名册验证新注册、已有账号冲突、管理员登录和首次改密。完成绑定后再启用相应约束。切换时停止旧版注册、审核写入口并注销旧会话，防止绕过新资格校验。
4. 切换前失败可回滚迁移事务或恢复备份。已产生新订单后先暂停写入、保全新增流水与事件、按交易组对账，再决定前向修复或恢复并重放。禁止直接覆盖新账本。上述迁移及恢复脚本尚待实现。

### 9.2 验收追踪与证据

以下为待执行检查。现有 `go/internal/identity/identity_test.go` 的四个测试仅覆盖旧流程相关行为，数据库测试需配置隔离的 `CAMPUSHUB_TEST_DSN`。开发时在 `go/` 执行格式化、测试、静态检查和构建，支持时加跑竞态检测。记录环境、步骤、实际结果、脱敏证据与复测结论。

| 用例 | 设计位置 | 验证重点 |
| --- | --- | --- |
| T01、T25 | §2、§9.1 | 三项核验、并发注册、改密前直调、重复导入及越权 |
| T02、T11、T26 | §3、§4 | 资料与收藏、拒绝定位、四入口、校区切换和排序 |
| T03、T04、T05、T23 | §5.1、§6.3 | 余额不足、20 人并发接单唯一、接单与取消竞争、重复确认 |
| T06、T07、T13 | §5.1、§8 | 混合来源恢复、申诉暂停、下架和账号限制到期 |
| T08、T09、T22 | §5.2 | 自购拒绝、改约版本、时段重叠、结算和解冻 |
| T10、T12、T19 | §2、§8 | 消息重发、跨校隔离、信用 80 → 82 → 77 |
| T14、T15、T16、T17、T18 | §6 | 充值重试 10 次、混合冻结、可提可退上限、异常账目定位 |
| T20 | §3、§7、§9 | 空库部署、设备兼容、弱网恢复和列表性能 |
| T21 | §6.1 | 甲充值 20 元、发单 8 元、乙提现 3 元、甲退回 2 元，甲余 10 元、乙余 5 元、冻结清零 |
| T24 | §8 | P1 统计样本应得跑腿完成 2、技能完成 1、未结案 1 |
| T27、T28 | §5.3、§6.2 | 吐槽无订单、抢购唯一、自提无运费、关联两单同成同退 |
| T29、T30 | §6、§7 | 并发用券唯一、平台补差、技能 12 元与闲置 30 元合计可提 42 元 |

**故障注入**。分别在占用库存后、券核销后、余额变动后、第一笔分账后中断事务。检查订单、库存、券、余额、流水及通知全部恢复。另模拟提交成功但响应丢失，重试应读取原结果。

**N04、N05**。固定环境准备 1 万条任务、20 个并发用户，采集至少 200 次列表请求，目标 95% 在 2 秒内返回。至少覆盖两种 Android 版本、两种屏幕尺寸，区分模拟器和真机。管理端用 Chrome 和 Edge 验证名册、权限及申诉。以上为验收目标，尚无实测结论。

<a id="review"></a>
## 10. 待评审决策

| 问题 | 暂拟方案 | 受影响范围 |
| --- | --- | --- |
| 旧账号如何激活 | 保留历史，核验后绑定，禁止直接覆盖 | 账号迁移、登录与找回 |
| 配送费与异常退货 | 买家承担配送费，取货后争议暂停两单，暂不自动拆分赔付 | 货款、运费、退货和裁定权限 |
| 优惠券适用细则 | 单张最优、不抵运费、整单取消恢复有效券 | 报价、核销、补贴和退款 |
| 资金使用次序 | 先充值后收入，允许部分退回未占用充值 | 来源分摊、可提与可退上限 |
| 技能及闲置争议 | 明确校方能否裁定完成前，仅允许继续或取消 | 申诉按钮、结算授权 |
| 关联订单信用 | 买家同一交易组完成奖励一次，卖家、配送员按各自履约计分 | 评价资格、事件唯一键和统计 |

以上建议用于设计评审和构造测试样例。未确认的金额归属、身份迁移和裁定权限须在对应功能开发前定稿。

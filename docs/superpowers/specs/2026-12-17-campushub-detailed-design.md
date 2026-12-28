# 同窗集（CampusHub）软件详细设计说明书

**V1.0 评审稿 · 2026-12-17**　依据 [软件需求规格说明书 V0.4](2026-12-17-campushub-requirements-design.md)

适用于学生端、校级管理端、后端和验收人员。本文定义目标实现。除第 1 节标注的工程现状外，表名、路由、状态码及算法均为设计方案。第 10 节集中列出需要业务评审的选择。

[工程边界](#architecture) · [身份](#identity) · [两端交互](#ui) · [数据模型](#data) · [履约](#orders) · [账务](#money) · [接口](#api) · [协作与治理](#governance) · [迁移与验收](#test) · [评审](#review)

<a id="architecture"></a>
## 1. 工程边界与调用关系

Go 单体连接 PostgreSQL，开发时仅提供接口，默认监听 127.0.0.1:8080。发布构建通过 bundle 标签内置学生 H5 与 Vue 管理端。随包脚本使用 127.0.0.1:18080，同源提供 `/`、`/admin/`、`/api/v2/`，非回环监听须配置 TLS。存活与就绪探针、配置优先级、日志、连接池、停机和备份见[部署说明](../../../deploy/README.md)。数据库迁移按顺序执行，当前为 030。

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

1. **导入**。Vue 3 提供模板下载、预检、确认、批次结果。管理端提供 .xlsx 和 .xls 两种模板。首个工作表的首行依次为入学年份、学号、姓名、性别、身份证号、电话号码、院系、班级。浏览器以 SheetJS CE 解析 Excel，每批最多 10,000 人，文件不超过 5 MB。两种模板均为 10,000 人预设文本格式。忽略空行但保留原行号，禁止公式、换行和额外数据列。学号优先按文本读取，安全范围内的整数兼容数字补零格式。身份证号只接受文本。去除外围空格，保留学号大小写和前导零，证件末位 x 转 X。拒绝缺项、非法格式及批内冲突。学校来自管理员会话。整批通过才写入，重复批次返回原结果，冲突显示行号与原因。
2. **存储**。024 迁移给名册增加稳定编号、版本、姓名、入学年份、性别、院系、班级和电话密文。保留同校学号、证件摘要唯一约束。电话使用从名册密钥按学校和用途派生的 AES-256-GCM 密钥加密，使用随机 nonce，关联证件摘要。025 起证件号单独派生密钥，以相同加密方式保存，身份核验仍采用 HMAC-SHA-256，新身份摘要由带用途和学校前缀的姓名、学号及证件摘要计算。密钥与数据库分开保管。原始文件和身份证号不进入日志、导入回执或修改回执。完整号码仅可通过单条查阅接口返回。
3. **学生注册**　注册时锁定本校名册并校验姓名、学号、身份证号及绑定状态。旧账号重核还要校验原密码。在同一事务中保存 bcrypt 密码哈希、建立或复用账号、绑定名册、设置 verified_at 并清除强制改密标志。失败整体回滚。按来源和学号限制尝试。
4. **登录**。学生以学号登录，管理员走独立入口。沿用 Bearer 会话与令牌哈希，现有有效期为 24 小时。管理员临时密码首登受限会话仅可改密、退出。改密验证当前密码，要求至少 8 字符且不超过 72 个 UTF-8 字节，必须含大写、小写和数字，拒绝初始密码。成功时更新哈希、清除标志并注销该账号全部会话，重新登录。旧会话不可继续访问。
5. **迁移边界**　028 的 student_activations 仅保留历史审计。升级时只注销仍在初始密码状态的学生会话、清空核验与绑定、停用原口令。学生重新核验后复用账号、原昵称和业务历史。已改密学生和管理员不受影响。名册资料更新或删除恢复会递增版本。

| 主体 | 允许 | 服务端拒绝 |
| --- | --- | --- |
| 匿名 | 注册、登录、帮助 | 校内内容和业务数据 |
| 正常学生 | 同校公开摘要、本人订单与账单、参与会话 | 自接、自购、代确认、跨校访问 |
| 受限学生 | 已成交履约、沟通、申诉、本人资金处理 | 发布、新成交、改约。到期任务照常关闭 |
| 校级管理员 | 每校唯一，管理本校普通管理员及全部业务模块 | 跨校管理、任意读取私聊、改账改分 |
| 普通管理员 | 按模块授权，在校内操作 | 管理管理员、提权、越权查看或修改业务资料 |
| 裁定人、核查员 | 前者裁定授权案件，后者只读核查指定业务账目 | 两种权限互不隐含，均不得覆盖历史 |

每次请求重新校验账号状态及资源关系。公开 DTO 去掉学号、证件号、精确坐标和交接点。详情按参与角色投影，配送员只获得取送所需信息。

<a id="ui"></a>
## 3. 两端页面及交互（H01、H02、L01、U04、F01–F03、A02–A07）

| 页面 | 数据与操作 | 异常及返回行为 |
| --- | --- | --- |
| 首页 | 校区选择 → 券与活动轮播 → 接单大厅。按类型、金额区间筛选，支持截止时间、金额、类型排序。跑腿显示“接单”，技能显示“预约” | 点击右上角直接下拉选校区，不使用定位。切换清空游标并丢弃旧请求结果 |
| 圈子 | 吐槽与闲置分栏，发布、撤下、查看详情。闲置展示成色、价格、校区与交付选项 | 吐槽无购买按钮。已锁定商品禁止再次购买，下架后订单仍可查 |
| 消息 | 会话、未读通知、订单跳转、文本重发 | 离线保留发送状态，恢复后按消息编号去重。权限变化后停止拉取 |
| 我的 | 资料、收藏、按类型和角色筛选订单、钱包、设置与退出 | 失效收藏可移除。退出清理会话及账号缓存 |
| 订单确认与详情 | 显示交易角色、原价、优惠、运费、实付、冻结后余额、时间线和关联单 | 金额变化重新确认，余额不足显示缺口。超时先查原请求，返回详情刷新可用动作 |
| 钱包与账单 | 余额构成、冻结、模拟充值、提现、原充值退回、流水详情 | 钱包、发单与支付确认页、账单固定显示“模拟金额，仅供演示” |
| Vue 3 管理端 | 名册批次、学生资料、账号限制、内容检索、校区楼栋、标签和过滤词、轮播与券、申诉、钱包核查、操作日志 | 菜单按授权展示，后端再次校验。处置前显示业务状态与影响，要求理由，冲突后重新读取 |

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
| campaigns、campaign_events、coupons、subsidies | scope、threshold、value、quota、valid_from、valid_to、owner_id、order_id、status | 券实例最多一条有效核销，撤销保留历史，领取计数加锁 |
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

到期任务按截止时间分批取候选编号，逐单走相同服务，重启后补扫。终态不可再次结算。受限期间暂停未成交业务，到期时间不延长，解除限制不复活已关闭记录。

每 30 秒扫描一次。履约中和待确认的订单暂以当前版本事件满 24 小时为提醒条件，技能履约按最新生效的结束时间。每批锁定至多 100 笔，跳过正在处理的订单，按学校、收件人、订单和版本去重。配送进行中从配送单提醒，提交后买家只从主单收到待确认提醒。申诉和协商取消期间暂停。提醒不改订单、账务与信用。时间线以订单版本为游标，仅面向本单参与人。用本人收到的订单通知补充取货、改约等动作，不返回操作账号或私聊内容。

### 5.2 技能预约

提供方发布带价格、区域、标签和可用时段的技能卡。购买方选择时段并确认冻结，生成待接受预约。仅卡片提供方可以接受或拒绝。撤回、拒绝或到期释放冻结。当前以预约开始时间作为待接截止时间。技能卡下架事务先锁定卡片，按购买方和订单编号锁定待接预约，取消并按原来源解冻。任何一笔失败则整次下架回滚。已接单以原快照履约。区分自行下架与校方违规下架，后者在同一事务设置上架限制并记录操作者、理由、版本和时间。校方解限只清除限制，提供方另行提交新版才会恢复公开。接受时按账号编号顺序锁定双方排期，冲突条件为 `旧开始 < 新结束 且 新开始 < 旧结束`。例如 14 至 15 时与 15 至 16 时可相接。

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

商品用 `available → reserved → sold` 条件更新，同一商品抢购失败者不核销、不冻结。见面与自提只创建货款订单。下单后取消均需双方协商或申诉。公开状态与库存独立保存，作者撤下不影响履约。校方下架未结案商品时，先锁关联订单再锁商品，复核交易编号后将下架、核查、状态事件、通知和操作记录放入同一事务。已有申诉追加核查理由，无重复案件。保留原冻结直到恢复履约或裁定取消。配送以闲置单为根，跑腿子单记录运费和履约进度，资金归根单统一管理。子单禁止独立支付、用券、确认或退款。买家查两单，卖家查看备货与取货信息，配送员仅见配送所需内容。

卖家选择可取货楼栋，买家指定同校区收货楼栋、交接说明、正数运费与未来截止时间。018 的 deliveries 以主键和唯一约束保证一对一。每次操作按闲置单、配送单顺序加锁，双方版本与事件一起递增。配送员取货写入 picked_at，送达后两单都进入 submitted。买家确认前不结算，确认时按账号顺序锁钱包，扣一笔冻结并分两笔记入收入，任一步失败全部回滚。

无人接单到期联动取消、还原库存，已撤下的商品保持隐藏。取货前买卖双方协商取消并通知已接单配送员。取货后限申诉，校方下架与学生申诉共用根单案件，两单一起暂停，引用证据须来自申请人参与的对应会话。继续则还原两个履约状态。取货后取消须核实已退货并明确运费归属。选择全退时按来源恢复全部实付，选择支付运费时按充值优先、同类先进先出从冻结中消费运费，原路解冻余款。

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

每笔充值满足 `原额 = 可用 + 冻结 + 已消费 + 已退回`。收入来源对应等式将已退回替换为已提现。钱包总额为各来源可用与冻结之和。核查任务按流水重算余额，比较有效占用与未结算实付，按交易组汇总补贴和收款，差异登记工单，不自动改账。核查员输入本校业务号，配送单定位回闲置根单。按一致快照重算关联来源的可用、冻结、有效占用和本单分摊，再按履约状态核对收款、补贴及冲销。查询和结论保留经办账号、订单编号、版本和时间，只展示本单流水与关联来源汇总。

### 6.2 领券、核销与分账

领取时锁定规则，检查校区、活动状态、有效期、总量和个人限额。预览只计算，不占券。适用金额剔除运费，达到门槛且高于 1 分时取 `min(面额,适用金额−1分)`，按抵扣额降序、到期时间升序、券编号升序选一张。订单提交重新核验券归属和价格，变更则返回 409 quote_changed，客户端重新请求报价并由用户确认。核销记录与冻结同事务。整单取消或退货追加冲销记录并恢复仍有效的券，过期券失效。至少保留 1 分实付。取货后如裁定支付运费，先扣运费再退剩余实付。

019 以 campaigns 统一存储校区活动或券规则。运营人员单独授权，发行后可调整排序和上下架并记录理由。下架仅停止展示和新增领取，已领取的券按发行时的期限使用。coupons 记录持有人与当前核销订单，subsidies 以订单和是否冲销为唯一键，保留每笔核销和冲销。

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
| POST /register、/login、/admin/login | 注册传 name、number、idNumber、newPassword，旧账号重核另传 previousPassword，登录传 number、password | 注册返回账号状态，登录返回 token、expiresAt、role、mustChangePassword |
| POST /password/change、/logout | 当前会话，改密传 currentPassword、newPassword | 204，会话失效 |
| GET /me、PATCH /me | 本人，更新仅允许个人资料字段 | 个人资料、限制状态 |
| GET /campuses、/banners、/hall | 学生，campusId、type、minFen、maxFen、buildingId、sort、cursor | items、nextCursor，公开摘要 |
| GET /credit、/skill-tags、/skills | 当前学生，信用仅本人，技能按学校过滤 | 分值与事件、本校可用标签或技能卡及未来时段 |
| POST /errands、/skills、/bookings | 学生，跑腿详情与报酬、技能与定价、技能编号与时段 | 业务编号、状态与版本 |
| POST /posts/{id}/hide、GET 或 POST /admin/posts | 作者按版本撤下，校方须有 content.moderate，处置时提供理由 | 返回帖子版本和可见性或本校记录列表 |
| GET /posts、POST /posts、POST /sales | 学生，帖子类别、内容或商品编号与交付方式 | 帖子摘要或订单与配送编号 |
| POST /coupons/{id}/claim、/quotes | 学生，券规则编号或交易对象及配送方式 | 券实例或报价、有效期、优惠明细 |
| GET /orders | 参与人，按 id 定位或按 before 翻页 | 本人订单摘要与交付信息 |
| GET /orders/{id}/timeline | 参与人，before 为可选的版本上界，不含该版本 | 最新 50 条以内，含版本、状态、动作、是否本人操作及事件时间 |
| POST /orders/{id}/actions | 参与人，action、version、说明或证据引用 | 新状态、版本和可见金额 |
| GET /wallet、/wallet/entries | 本人，按类型和游标筛选 | 可用、可提、冻结、来源或流水 |
| POST /wallet/topups、/wallet/withdrawals、/wallet/refunds | 本人，amountFen，退回另传 topupId | 流水编号与操作后余额 |
| GET /conversations、/notifications，POST /conversations/{id}/messages | 会话成员，发送传 clientMsgId、text | 会话摘要、未读数或消息编号 |
| POST /orders/{id}/reviews | 当事人，完成后 7 天内提交星级与可选评价 | 评价编号 |
| POST /orders/{id}/actions | 跑腿双方，appeal 发起或 supplement 补充，附版本、说明和可选消息编号 | 订单编号、状态与新版本，个人订单可查最近案件 |
| GET、POST /admin/catalog | 本校 catalog.manage 授权，写入时提供原因、请求号和已有条目的版本 | 读取校区、楼栋、标签、过滤词及最近操作记录。校区允许新增、更名、停用和恢复，返回条目和版本 |
| POST /admin/catalog/delete | 本校 catalog.manage，Idempotency-Key，kind、target、version、reason | 仅允许 word、tag、building，成功返回 kind、target、deleted。使用独立校区接口删除校区 |
| GET /admin/cases | 本校 case.resolve 授权，技能禁止直接裁定完成 | 待裁定案件、双方提交的材料和订单版本 |
| GET /admin/statistics | 本校 statistics.read 授权，date 可选，格式 YYYY-MM-DD | 本校当日新增认证、独立跑腿、技能及配送完成量、未办结申诉数 |
| POST /admin/roster/imports | 授权管理员，八列文本和 preview | 批次结果 |
| GET、POST /admin/restrictions | 本校 account.restrict 权限，按学生内部编号查询，写入需版本、理由与未来截止时间或明确解除 | 学生状态与限制版本 |
| GET、POST /admin/skills | 本校 content.moderate 权限，按编号、状态和标签检索，写入需版本与原因 | 技能卡版本、公开状态与上架限制 |
| GET、POST /admin/moderations | 本校 content.moderate 权限，按编号、类型、状态检索跑腿，下架需订单版本与理由 | 待接单取消解冻，已接单转校方核查，返回订单状态与版本 |
| POST /admin/banners、/admin/banners/{id} | promotion.manage 运营权限，目标与理由、轮播配置或券规则 | 操作编号与生效状态 |
| POST /admin/cases/{id}/resolve、GET /admin/reconciliations | 裁定人提交结论、责任、理由与版本，核查员按业务号查询，POST /admin/reconciliations 追加结论 | 裁定返回订单编号、状态与新版本，核查返回脱敏差异 |

**示例一，学生确认配送报价。** `POST /sales`，请求号 `demo-sale-001`。报价绑定用户、商品、费用和券版本。以下编号均为虚构值。

```json
{"itemId":"101","deliveryMode":"errand","destination":"east-canteen","instructions":"食堂门口见","deliveryFen":500,"deadline":"2030-01-01T12:00:00+08:00","quoteId":"替换为本次报价返回值","version":3}
```

成功返回 HTTP 201，同编号重试返回原结果。

```json
{"orderId":"501","deliveryId":"502","state":"active","goodsFen":3000,"deliveryFen":500,"discountFen":400,"frozenFen":3100,"version":1}
```

**示例二，买家确认收货。** 送达后重新读取根单，假设当前版本为 4。`POST /orders/501/actions`，请求号 `demo-confirm-001`。

```json
{"action":"confirm","version":4}
```

```json
{"id":"501","state":"completed","version":5}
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
- **信用**。初始 80 分，完成双方各加 1 分，7 天内可评一次。收到 4–5 星加 1，3 星不变，1–2 星减 1。违规取消经裁定责任人减 5，普通取消不扣分。每次限制在 0–100，按 90、70、60 分界。保存生效事件、前后值和理由。关联单按独立履约角色评价，避免重复奖励的口径见第 10 节。
- **治理**。下架待接任务调用取消服务，已接未结算订单转核查，历史订单保留。停用楼栋只影响新增选择。证据只能引用当事人可见且与案件相关的消息，管理员只读提交的证据。裁定写入操作者、理由、责任人、前后状态和时间，与账务同事务。
- **统计（P1）**　演示学校使用北京时间自然日，含当天零点，不含次日零点。一个查询快照内按学生核验时间、订单完成事件和期末未结案状态统计全校区数据。按订单编号去重，取消不计完成。配送子单单列。此前已受理且当日结束前尚未结案的申诉计入积压，次日零点结案仍计入前一日。查询今天时统计至当前。统计只读，权限由校方单独授予。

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
| T02、T11、T26 | §3、§4 | 资料与收藏、四入口、校区管理及下拉切换和排序 |
| T03、T04、T05、T23 | §5.1、§6.3 | 余额不足、20 人并发接单唯一、接单与取消竞争、重复确认 |
| T06、T07、T13 | §5.1、§8 | 混合来源恢复、申诉暂停、下架和账号限制到期 |
| T08、T09、T22 | §5.2 | 自购拒绝、改约版本、时段重叠、结算和解冻 |
| T10、T12、T19 | §2、§8 | 消息重发、跨校隔离、信用 80 → 82 → 77 |
| T14、T15、T16、T17、T18 | §6 | 充值重试 10 次、混合冻结、可提可退上限、异常账目定位 |
| T20 | §3、§7、§9 | 空库部署、设备兼容、弱网恢复和列表性能 |
| T21 | §6.1 | 甲充值 20 元、发单 8 元、乙提现 3 元、甲退回 2 元，甲余 10 元、乙余 5 元、冻结清零 |
| T24 | §8 | P1 统计样本应得跑腿完成 2、技能完成 1、配送完成 1、未结案 1。检查跨日、跨校隔离及撤权 |
| T27、T28 | §5.3、§6.2 | 吐槽无订单、抢购唯一、自提无运费、关联两单同成同退 |
| T29、T30 | §6、§7 | 并发用券唯一、平台补差、技能 12 元与闲置 30 元合计可提 42 元 |

**故障注入**。分别在占用库存后、券核销后、余额变动后、第一笔分账后中断事务。检查订单、库存、券、余额、流水及通知全部恢复。另模拟提交成功但响应丢失，重试应读取原结果。

**N04、N05**。固定环境准备 1 万条任务、20 个并发用户，采集至少 200 次列表请求，目标 95% 在 2 秒内返回。至少覆盖两种 Android 版本、两种屏幕尺寸，区分模拟器和真机。管理端用 Chrome 和 Edge 验证名册、权限及申诉。以上为验收目标，尚无实测结论。

<a id="admin-console"></a>
### 9.3 校级管理端与学生端配置联动

管理端由 Vue 3 渲染工作台、大屏、业务列表和抽屉。页面入口按登录响应中的授权标记展示，令牌仅保留在内存。操作时 Go 根据当前会话重新校验角色、学校、限制状态与权限。普通管理员的登录字段示例为 `{"adminId":"7","schoolAdmin":false,"canManageAdmins":false,"canReadOrders":true,"canReadLogs":false}`。统计、订单查询、申诉、核账和日志互不替代。

下表路径均以 `/api/v2` 为前缀。除登录外使用 `Authorization: Bearer <token>`。读取请求可重试，列表与详情示例省略部分字段。编号采用十进制字符串。界面金额为模拟元，接口金额为整数模拟分。

| 请求示例 | 权限 | 响应与范围 |
| --- | --- | --- |
| `GET /admin/dashboard?date=2026-12-18` | statistics.read | `{"date":"2026-12-18","created":2,"completed":1,"verified":3,"incomeFen":500,"openCases":0}`。另含七个自然日的 trend、订单类别 kinds、公共区域 areas 和原日报 finished。分布项如 `{"name":"教学区","total":2}` |
| `GET /admin/orders?kind=sale&state=completed&q=教材&before=80` | orders.read | `{"items":[{"id":"71","kind":"sale","title":"教材","grossFen":3500,"feeFen":500,"discountFen":400,"linkedId":"72"}]}`。编号或标题查询，每次最多 50 条，按编号倒序，下一次用末条编号作 before |
| `GET /admin/orders/71` | orders.read | 单条摘要加 `"events":[{"state":"completed","createdAt":"2026-12-18T05:00:00Z"}]`，按版本倒序最多 100 条。不含具体交接说明、私聊或支付凭证 |
| `GET /admin/restrictions?status=normal&q=东校区` | account.restrict | `{"items":[{"id":"8","masked":"****25","verified":true,"score":80}],"counts":{"total":1,"verified":1,"restricted":0}}`。可按内部编号、昵称、学号末两位、校区及 normal、restricted、pending 筛选。counts 为全校账号汇总，兼有 roster.import 才附带名册人数 roster 和未绑定人数 pending。双权限另可查姓名、院系、班级、入学年份及导入批次，详见[学生资料维护](#学生资料维护) |
| `GET /admin/roster/imports` | roster.import | `{"items":[{"id":"5","operatorId":"7","rowCount":20,"createdAt":"2026-12-18T05:00:00Z"}]}`，最多 50 个批次 |
| `GET /admin/logs` | logs.read | `{"items":[{"actorId":"7","module":"发布页","target":"errand","result":"已发布 V1","createdAt":"2026-12-18T05:00:00Z"}]}`，汇总最近 200 条已记录操作，仅含元数据。名册、申诉证据、操作理由及流水详情不随摘要导出 |
| `GET /admin/publish` | catalog.manage | `{"items":[{"kind":"errand","version":1,"hint":"请标明物品大小","labels":{"title":"填写标题"},"reason":"方便接单"}]}`，每类最新 20 个版本，含发布时间 |
| `GET /publish` | 已核验并改密的本校学生 | 每类最新一版，省略内部理由和发布时间。未配置的字段使用安装包文案 |

按北京时间计算自然日，空日期默认今天，拒绝未来日期。工作台与大屏在可见且未指定历史日期时每分钟刷新。订单数中闲置主单与配送单各计一笔，分类完成量沿用 T24，收入按当日实际 income 流水汇总。销售主单原价含运费，下单实付为原价减优惠。配送单费用随主单核对，不能再加一次。下单时的实付与补贴展示历史约定，取消、退货、冲销以钱包核查结果为准。地图为校园示意图，标记位置不代表学生定位。账号、订单、日志只在拥有相应权限时加载。

### 校区管理与首页切换

- 029 迁移给 buildings、skill_tags 和 filter_words 添加 deleted_at，默认空。数据库约束要求已删除条目停用。catalog_log 支持四类删除事件，保留操作者、原因、目标、原状态和版本。升级不改变已有资料、启停状态或会话。校级管理员和持有 catalog.manage 的普通管理员均可删除基础数据，校区本身沿用原删除权限。
- 030 撤销遗留未用码，保留历史审计，注册不再查询签发记录。新增 admin_removals 和 admin_trash 视图，删除时在同一事务内依据对应模块授权锁定本校目标，验证终态及可变内容版本，写入删除人、理由和时间。部分唯一索引限制同一目标只有一个生效的删除事件。恢复指定删除事件并保存恢复人、理由和时间。管理查询在分页前排除已回收记录，学生订单、统计和原始流水不受影响。
- 批次删除与单条资料维护共用学校行锁。仅处理本批未绑定、未删除且没有对应登录账号的名册。student_record_events.removal_id 标识批次变更，恢复仅处理当前版本仍匹配的行。活动删除同时停止展示和领取。技能、帖子复用原下架逻辑，业务变更与回收记录一起提交。发布页删除以空文案追加版本，学生端只读取最新非空配置，最新版本为空时回退默认，不回溯旧文案。操作细则、迁移恢复和接口分别见[部署说明](../../../deploy/README.md)与[接口说明](../../../README.md)。
- 删除事务先锁学校再锁条目，核对版本，停用并标记删除。已有引用保留原名称与主键，未被个人资料、跑腿、技能或闲置商品引用的楼栋释放编码。新增时使用更高版本，已关联楼栋不得用同编码变更位置或名称。删除失败时日志和幂等记录一并回滚。请求示例、错误码和回退流程见[校内数据维护](../../../README.md)。
- 026 迁移为 campuses 增加 version，初始值为 1。catalog_log 接受 campus 类型。升级前备份，在副本上验证重复执行和数据一致性，恢复时用原备份、原密钥和匹配的旧服务。
- 校级管理员和持有 catalog.manage 的普通管理员使用 `GET /api/v2/admin/catalog` 查看本校所有校区、启用状态及楼栋。`POST /api/v2/admin/catalog` 新增或更新，示例见 [校内配置接口](../../../README.md)。学校取自会话，按学校串行检查同名并锁定目标版本，变更与操作记录同时提交。校区编码创建后不可改，停用不级联删除楼栋或订单。
- `POST /api/v2/admin/campuses/north/delete` 仅允许本校校级管理员。传 `{"version":1,"reason":"误建校区"}` 及 Idempotency-Key，成功返回 200 和 `{"code":"north","deleted":true}`。锁定学校及校区，按预期版本删除。楼栋、闲置商品和活动的外键防止并发新增关联被遗漏，存在任一引用时整笔回滚，返回 409 campus_in_use。删除与 catalog_log 记录同事务，历史条目带 `deleted:true`。重用编码时从历史最大版本递增，拒绝旧页面提交。
- 学生首页显示及展开下拉菜单时请求 `GET /api/v2/campuses`，仅显示启用校区名称，保留当前有效编码。首次进入或原校区已停用时选取返回列表第一项。无启用校区时清空大厅和轮播，显示提示和重试按钮。切换时重新请求 `GET /api/v2/banners` 与 `GET /api/v2/hall`，只按校区传递位置条件，忽略过期响应。发布跑腿时仍按该校区筛选取件和送达楼栋。

**配置写入与错误处理**

- `POST /admin/publish` 需要 catalog.manage 与请求头 `Idempotency-Key`，编号为 1 至 32 位字母、数字、下划线或短横线。请求示例为 `{"kind":"errand","version":0,"hint":"请标明物品大小","labels":{"title":"填写标题"},"reason":"方便接单"}`，成功返回 200 和 `{"version":1}`。version 为当前版本，首次为 0。写入按学校、类型、版本追加，历史文案载入后按当前版本重新提交。相同请求号与参数复用原结果，同号换参或旧版本写入返回 409，失败不保留新版本。
- 跑腿 errand 可设置 take、buy、other、title、pickup、destination、details、minutes、price，技能 skill 可设置 title、content、price、start、end，闲置 item 可设置 title、condition、price、body，校园墙 talk 仅 body。分类最多 5 字，跑腿短标签最多 9 字，输入提示最多 40 字，发布提示最多 80 字，理由最多 200 字。禁止改交易类型、定价逻辑、可见性或必填规则。
- 轮播新增与调整沿用原接口和请求编号规则。调整示例为 `POST /admin/banners/8`，正文 `{"version":1,"position":2,"enabled":true,"cover":"hall","reason":"更新封面"}`。返回编号和新版本。封面仅可选 lake、hall、clock、garden、delivery，留空保留原封面。学生端 `GET /banners?campus=east` 读取 cover。管理员列表另外按活动返回有效核销数 used 和对应补贴 subsidyFen，零值可省略。
- 名册导入沿用 POST /api/v2/admin/roster/imports。浏览器只将首个工作表的八列数据编码为 csv 字段发送，预检和确认使用同一份内容，服务端独立校验。后端保留首个错误的 code、line，增加 issues 数组，如 `{"code":"invalid_row","line":3,"issues":[{"code":"invalid_row","line":3},{"code":"duplicate_row","line":4}]}`。先检查文件格式及行内重复，再检查存量冲突。名册导入的 JSON 请求体上限为 5 MiB。无法继续解析或读到第 10,001 条学生记录时停止读取，人数超限返回 400 too_many_rows 并保留原始行号。表头和空行不计入人数。服务端按已有学号和证件摘要查重，确认时在同一事务内每 200 人分组写入。错误清单以 XLSX 导出行号和原因，任何错误均不写入。已导入的同一批次仍返回原批次编号。
- 无效输入或日期返回 400，会话失效返回 401，缺少权限返回 403，订单不存在或跨校不可见返回 404。版本、同号换参或名册冲突返回 409。页面对失败提供重试或更正入口，重新提交前检查数据版本。
- 022 在 campaigns 增加 cover 字段，新增 publish_versions 和统计索引。原活动默认展示 lake，原账号和授权保持不变。部署与回退采用 README 的备份、独立恢复试迁移和版本切换流程。

### 管理员本人资料

校级管理员和普通管理员均可使用头像菜单，无需额外的业务模块授权。右上角的等级取自 `schoolAdmin`。首次未设昵称时使用管理账号名，默认头像为 `leaf`。工作台和角色页同步展示昵称，后台仍以账号 ID 执行鉴权和审计。

- `POST /api/v2/admin/login` 在无需强制改密时增加 `"adminProfile":{"nickname":"wtc","avatar":"leaf"}`。该字段不向学生返回。
- `POST /api/v2/admin/profile` 使用本校管理员 Bearer 会话和 JSON 请求体，提交 `{"nickname":"校园服务台"}` 或 `{"avatar":"book"}`。只接受其中一项，不接收账号、学校、等级或权限参数。成功返回 200 和完整的本人展示资料，如 `{"nickname":"校园服务台","avatar":"book"}`。
- 昵称去除首尾空白后为 1 至 24 个字符，不允许控制字符。头像可选 `leaf`、`book`、`sun`、`lake`、`hall`、`square` 或使用 `data:image/jpeg;base64,` 开头的图片。管理端将不超过 5 MB 的 JPG、PNG 或 WebP 图片居中裁剪为 192 像素方图。此接口请求上限 96 KiB，服务端只接受解码后最多 64 KiB、边长不超过 192 像素的正方形 JPEG，检查尺寸并重新编码后存储。
- 本人资料复用 `profiles`。事务内锁定当前学校的本人账号，合并单个字段，失败回滚。重复设置同一值无需幂等键，不产生额外记录。无效字段或图片返回 400，失效会话返回 401，学生、跨校和待改密账号返回 403，存储失败返回 500。
- 菜单中的改密复用 `POST /api/v2/password/change`，提交 `{"currentPassword":"<当前密码>","newPassword":"<新密码>"}`。新密码不符合要求返回 400，原密码错误返回 401，成功返回 204 并注销本人所有会话。旧会话再次请求返回 401。

### 管理员账号与授权

023 在 accounts 增加 school_admin、admin_disabled、admin_version。部分唯一索引保证每校至多一名校级管理员。升级时保留普通管理员原密码与业务授权，注销旧管理员会话，不改动学生会话。通过本机命令单独初始化校级管理员，本机开发校使用 wtc。没有按账号字符串自动授权的逻辑。切换、备份和恢复见 README。

接口使用 `/api/v2` 前缀。登录后按 `schoolAdmin` 展示身份，按 `canManageAdmins` 开放管理员账号页面。新建和重置的临时密码必须先经 `POST /password/change` 修改，成功返回 204 并注销全部本人会话。校级账号受同样约束。全部管理请求都需要本校管理员 Bearer 会话。

| 请求 | 示例与行为 |
| --- | --- |
| GET /admin/managers | 仅校级管理员。200 示例 `{"items":[{"id":"8","number":"office","schoolAdmin":false,"disabled":false,"mustChangePassword":false,"version":1,"createdAt":"2026-12-19T01:00:00Z","permissions":["orders.read"]}]}` |
| POST /admin/managers | 创建示例 `{"action":"create","number":"office","password":"<临时密码>","permissions":["orders.read"],"reason":"负责订单查询"}`。返回 200 和 `{"id":"8","version":1}`。权限可为空数组。临时密码规则与学生改密相同 |
| POST /admin/managers | 替换授权示例 `{"action":"permissions","id":"8","version":1,"permissions":["roster.import"],"reason":"调整岗位"}`。仅允许十项业务授权，禁止授予 admin.manage |
| POST /admin/managers | 停用示例 `{"action":"disable","id":"8","version":2,"reason":"岗位交接"}`。启用使用 enable，重置使用 reset 并另传 password。成功均返回新版本号，重置不会自动启用停用账号 |
| GET /admin/managers?deleted=true | 仅返回本校普通管理员回收站，字段同列表，增加 deletedAt 时间。默认列表排除已删除账号 |
| POST /admin/managers | 校级管理员传 `{"id":"8","action":"delete","version":3,"reason":"岗位撤销"}`，返回 `{"id":"8","version":4}`。恢复使用 restore、版本 4 和原因，返回版本 5。回收站保留原账号名、密码、权限、启停和首登状态，期间禁止登录和其他管理操作，旧会话在恢复后仍然无效 |

写请求要求 Idempotency-Key，1 至 32 位字母、数字、下划线或短横线。同号同参数返回原回执，换参返回 409。密码仅以带密钥的校验值参与幂等比对。事务内锁定目标，校验学校、角色、版本并更新状态，同步注销目标会话、写入 manager_events 和幂等回执。任何步骤失败整体回滚。400 表示参数或权限项无效，401 表示会话失效或凭据错误，403 表示首登未改密、越权或操作校级账号，404 表示非本校普通管理员目标或不存在，409 包括账号重复、版本或状态冲突。操作日志不展示密码、操作原因或会话。

### 学生初始昵称

三项名册信息匹配成功后，在账号绑定事务内以核验姓名初始化 profiles.nickname。已有资料的账号跳过初始化。注册页告知姓名将作为公开昵称，学生登录后可在“我的”中修改。核验姓名最长 64 个字符，自定义昵称最长 24 个字符，较长的默认姓名不影响其他资料编辑。已有昵称与名册姓名独立，校方修改姓名不覆盖学生昵称。

### 学生资料维护

校级管理员或同时具有 `account.restrict` 和 `roster.import` 权限的本校普通管理员可以查看和修改。所有接口使用 `Bearer` 会话，学校和操作人由后端确定。只有账号管理权限时沿用登录账号列表和限制功能，只有名册导入权限时可导入和查批次汇总。未核验的名册行不自动创建登录密码或会话。

- `POST /api/v2/admin/roster` 采用同一双权限及 Idempotency-Key。虚构示例为 `{"enrollmentYear":"2026","number":"0001","name":"演示甲","gender":"男","phone":"13800000001","department":"计算机学院","className":"软件一班","idNumber":"00000020000101001X","reason":"补录新生"}`，成功返回 200 和 `{"rosterId":"11","batchId":"2","version":1}`。复用八项校验、加密及查重，单人批次、名册、新增日志和回执同时提交。
- `POST /api/v2/admin/roster/11/status` 仅限校级管理员。使用列表的 rosterVersion，传 `{"version":1,"action":"delete","reason":"录入有误"}`，成功返回 200 和 `{"rosterId":"11","version":2}`。恢复传 restore、版本 2 和原因。与名册修改按校串行，按行锁等待正在进行的核验，拒绝绑定或同校同学号已有登录账号的记录，防止删除待重核学生。回收站保留原学号和证件号，排除在日常列表、名册人数及待核验数之外，禁止注册、详情、编辑及证件查阅。
- `GET /api/v2/admin/restrictions?status=deleted` 仅校级管理员可用，沿用正常分页和脱敏列表，多返回 deletedAt 时间。删除不改写原始导入批次的历史人数。所有删除和恢复操作均要求管理员 Bearer 会话、原因及 Idempotency-Key。同号同参数返回原回执，同号换参、已绑定、版本或状态冲突返回 409。非法输入、登录失效、权限不足和目标不可见分别返回 400、401、403、404。

- `GET /api/v2/admin/restrictions?batch=2&status=pending` 返回的列表节选为 `{"items":[{"cursor":"-11","rosterId":"11","rosterVersion":1","masked":"****01","name":"演示甲","verified":false,"department":"计算机学院","className":"软件一班"}],"counts":{"total":0,"verified":0,"restricted":0,"roster":3,"pending":3}}`。汇总为全校数据。登录账号和名册按同校学号合并，已有账号在前。没有登录账号时不返回 id，不能限制。每页 50 条，下一页原样传末行 cursor 至 before。账号限制使用列表 version。
- `GET /api/v2/admin/roster/11` 返回 `{"enrollmentYear":"2026","number":"0001","name":"演示甲","gender":"男","phone":"13800000001","department":"计算机学院","className":"软件一班","maskedIdNumber":"000000********001X","version":1,"verified":false}`。仅单条详情提供完整学号和电话，禁止缓存。身份证号默认显示前六位和后四位。旧记录无密文时返回空字符串，需核对原始资料补录。
- 主动点击“查看完整号码”时请求 `POST /api/v2/admin/roster/11/document`，请求体 `{"version":1}`，成功返回 `{"idNumber":"00000020000101001X"}`（虚构示例）。每次从 Bearer 会话复核学校与双权限，锁定该校名册并核对版本。在同一事务中读取号码、核对摘要、写入 student_document_views。日志仅含操作人、目标名册编号、版本、学校及时间。查阅操作不改变名册版本，每次成功请求均独立留痕。失败不返回号码。参数错误 400，会话无效 401，权限不足 403，跨校、缺失或未补录 404，版本过期 409，解密或审计失败 500。
- 详情与查阅响应均标记 `Cache-Control: no-store`。管理端将已查看的号码和更换证件的输入框分开，查看不会写入编辑表单。30 秒、窗口失焦、切换到编辑、关闭页面或点击隐藏均清除显示，迟到的响应不得重新显示号码。
- `POST /api/v2/admin/roster/11` 使用详情的名册版本和请求头 `Idempotency-Key: record-01`。请求示例为 `{"version":1,"reason":"调整分班","enrollmentYear":"2026","number":"0001","name":"演示甲","gender":"男","idNumber":"","phone":"13800000001","department":"计算机学院","className":"软件二班"}`。成功返回 `{"version":2,"reverify":false}`。修改理由必填，最多 200 字，禁止填写身份号码或电话。相同请求重试返回原回执，同号换参返回 409 idempotency_conflict。
- 入学年份四位，性别为男或女。学号 1–32 位，可用英文字母、数字、短横线和下划线。姓名、院系和班级各 1–64 字。电话为 11 位手机号或带区号的座机。身份证号按原注册格式校验，编辑留空保留原摘要。三列历史名册继续使用原组合摘要，首次编辑需补全八项。
- 编辑事务先锁本校，再锁名册，检查版本。身份三项实际变更时同步已有学生的登录学号、清除核验和绑定、注销全部会话。再次修改待重核的身份时继续同步原账号。重核须使用新三项和原密码并自设新密码，沿用原账号、历史和昵称。其他五项变更不注销。注册绑定与编辑都会递增名册版本。修改事件记录学校、操作人、目标编号、版本、身份是否变更、原因及时间。
- 参数错误返回 400，登录失效 401，缺少权限 403，跨校或缺失 404。旧版本返回 409 state_conflict，学号或证件冲突返回 409 roster_conflict，失败时事务回滚。导入批次按八项规范化内容及顺序去重，重传原文件不会覆盖后续修改。

027 迁移在 roster 和 accounts 分别增加 deleted_at、admin_deleted_at，初值均为空。学生资料操作增加 action，既有事件为 edit。扩展管理员动作允许值及校区日志删除标记，原有数据和会话不变。先备份并在独立副本验证重复升级，再停写升级目标库。恢复时保留升级后的备份，使用旧版服务、原密钥及升级前备份先在独立库核对。

<a id="review"></a>
## 10. 待评审决策

| 问题 | 暂拟方案 | 受影响范围 |
| --- | --- | --- |
| 旧账号如何重核 | 保留历史，核验后绑定，禁止直接覆盖 | 账号迁移、登录与找回 |
| 资金使用次序 | 先充值后收入，允许部分退回未占用充值 | 来源分摊、可提与可退上限 |
| 技能及闲置争议 | 明确校方能否裁定完成前，仅允许继续或取消 | 申诉按钮、结算授权 |
| 关联订单信用 | 买家同一交易组完成奖励一次，卖家、配送员按各自履约计分 | 评价资格、事件唯一键和统计 |

以上建议用于设计评审和构造测试样例。未确认的金额归属、身份迁移和裁定权限须在对应功能开发前定稿。

<script setup>
import RecycleBin from '../RecycleBin.vue'
import { ref, onMounted,computed } from 'vue'
import SummaryCards from '../SummaryCards.vue'
import Drawer from '../Drawer.vue'
import StudentRecord from './StudentRecord.vue'
import { at } from '../console.js'
import { post } from '../roster.js'

const bin=ref(null)
const props = defineProps({ session:Object, batch:String, token: {type:String,required:true}, section:{type:String,required:true} })
const emit = defineEmits(['expired'])
const accounts = props.section === 'users'
const tab=ref('moderations')
const binKind=computed(()=>({moderations:'errand',posts:'post',skills:'skill'})[tab.value])
const posts=computed(()=>tab.value==='posts')
const skills=computed(()=>tab.value==='skills')
const local=ref(''),filter=ref(''),info=ref(null)
const record=ref(null)
const canManage=accounts && props.session.canImport && props.session.canRestrict
const recycled=ref(false)
const newBatch=ref('')
function switchRecycle(){
  if(busy.value)return
  recycled.value=!recycled.value
  local.value=search.value=filter.value=''
  load()
}
async function recordSaved(result){
  const {creating,action}=record.value
  record.value=null
  if(creating)search.value=local.value=filter.value=''
  await load()
  if(creating)newBatch.value=result.batchId
  notice.value=creating?'已新增学生，等待本人核验。':action==='delete'?'名册已移入回收站。':action==='restore'?'学生名册已恢复，等待本人核验。':result.reverify?'资料已更新，原登录已失效。学生需凭新资料和原密码重新核验。':'学生资料已更新'
}
function recordDenied(e){
  record.value=null
  failed(e)
}
const avatars=import.meta.glob('../assets/*.jpg',{eager:true,import:'default'})
const counts=ref(null)
const metrics=computed(()=>{
 const c=counts.value
 return [
  c.roster==null?['学生账号',c.total,'users']:['名册人数',c.roster,'users'],
  ['已认证',c.verified,'roles'],
  c.pending==null?['待核验账号',c.total-c.verified,'time']:['名册待核验',c.pending,'time'],
  ['受限账号',c.restricted,'cases']
 ]
})
function switchTab(k){
 tab.value=k
 search.value=category.value=state.value=''
 load()
}
const states = { open:'待接单', active:'进行中', submitted:'待确认', cancelling:'协商取消中',
  disputed:'申诉中', cancelled:'已取消', expired:'已过期', completed:'已完成' }
const categories = { pickup:'代取', buy:'代买', other:'其他代办' }
const rows = ref([])
const busy = ref(false)
const more = ref(false)
const error = ref('')
const notice = ref('')
const search = ref('')
const category = ref('')
const state = ref('')
const selected = ref(null)
const reason = ref('')
const until = ref('')
let query = ''
let requestKey = ''
let previous = ''

function action(row) {
  if (posts.value) return row.visible ? (row.stock==='reserved' ? '下架并核查' : '下架内容') : ''
  if (skills.value) return row.locked ? '解除上架限制' : row.active ? '下架技能卡' : ''
  if (accounts) return row.restricted ? '解除限制' : '限制账号'
  if (row.state === 'open') return '下架并解冻'
  if (['active','submitted','cancelling'].includes(row.state)) return '下架并发起核查'
  return ''
}
function edit(row) {
  selected.value = row
  reason.value = until.value = notice.value = error.value = ''
}
function failed(e) {
  if (e.status === 401) emit('expired')
  if ([403,404,409].includes(e.status)) {
    counts.value=null
    rows.value = []
    more.value = false
    selected.value = null
  }
  error.value = ({400:'请核对编号、截止时间与操作理由',403:'没有此项管理权限',
    404:'目标不存在或不可见',409:'记录已变更，请重新查询当前状态'})[e.status] || e.message
}
async function fetchRows(append) {
  const params = new URLSearchParams(query)
  if (append) params.set('before',rows.value.at(-1).cursor ?? rows.value.at(-1).id)
  const {items,counts:summary} = await post("admin/"+(accounts?"restrictions":tab.value) + '?' + params.toString(),null,props.token)
  counts.value=summary
  rows.value = append ? rows.value.concat(items) : items
  more.value = items.length === 50
}
async function load(append = false) {
  if (busy.value) return
  busy.value = true
  notice.value = error.value = ''
  if (!append) {
    newBatch.value=''
    const params = new URLSearchParams()
    if (accounts && props.batch && !recycled.value) params.set('batch',props.batch)
    if (search.value.trim()) params.set('id',search.value.trim())
    if (accounts && local.value) params.set('q',local.value)
    if (recycled.value) params.set('status','deleted')
    else if (accounts && filter.value) params.set('status',filter.value)
    if (category.value) params.set(posts.value ? 'kind' : skills.value ? 'tag' : 'category',category.value)
    if (state.value) params.set('state',state.value)
    query = params.toString()
    rows.value = []
    more.value = false
  }
  try { await fetchRows(append) }
  catch (e) { failed(e) }
  finally { busy.value = false }
}
async function save() {
  const row = selected.value
  if (busy.value || !row || !reason.value.trim()) return
  const payload = { id:row.id, version:row.version, reason:reason.value.trim() }
  if (skills.value && row.locked) payload.release = true
  if (accounts && row.restricted) payload.lift = true
  if (accounts && !row.restricted) {
    if (!(Date.parse(until.value) > Date.now())) { error.value = '请选择未来的截止时间'; return }
    payload.until = new Date(until.value).toISOString()
  }
  if (!window.confirm('确认对 #' + row.id + ' 执行“' + action(row) + '”？')) return
  busy.value = true
  error.value = ''
  try {
    const fingerprint = JSON.stringify(payload)
    if (previous !== fingerprint) {
      requestKey = crypto.randomUUID().replaceAll('-','')
      previous = fingerprint
    }
    await post("admin/"+(accounts?"restrictions":tab.value),payload,props.token,requestKey)
    selected.value = null
    notice.value = '#' + row.id + ' 已执行' + action(row)
    rows.value = []
    more.value = false
    await fetchRows(false)
  } catch (e) { failed(e) }
  finally { busy.value = false }
}
onMounted(() => load())
</script>

<template>
  <div class="row page-title"><h1>{{recycled?'学生名册回收站':accounts?'账号管理':'发布内容审核'}}</h1>
    <div v-if="canManage" class="flex">
      <button v-if="session.canManageAdmins" class="btn" :disabled="busy" @click="switchRecycle">{{recycled?'返回列表':'回收站'}}</button>
      <template v-if="!recycled">
        <a class="btn" href="#import"><Icon name="import"/>新生账号导入</a>
        <button class="btn primary" :disabled="busy" @click="record={creating:true}"><Icon name="plus"/>新增学生</button>
      </template>
    </div>
    <RecycleBin v-else-if="!accounts" ref="bin" :key="binKind" :kind="binKind" :token="token" :disabled="busy||!!selected" @expired="emit('expired')" @changed="load()"/>
    <span v-else class="muted">{{accounts?'限制期间保留已有履约、申诉和本人资金处理通道。':'模拟金额，仅供演示。下架保留历史交易。'}}</span>
  </div>
  <SummaryCards v-if="accounts&&counts&&!recycled" :items="metrics"/>
  <section class="card module">
   <div v-if="!accounts" class="tabs"><button v-for="(name,k) in {moderations:'跑腿管理',skills:'技能管理',posts:'校园墙管理'}" :key="k" :class="{on:tab===k}" :disabled="busy||!!selected" @click="switchTab(k)">{{name}}</button></div>
    <div v-if="accounts&&batch&&!recycled" class="row section"><h3>导入批次 #{{batch}}</h3><a class="link" href="#users">查看全部学生</a></div>
    <form v-if="!selected" class="filters" @submit.prevent="load()">
      <input v-if="!recycled" v-model="search" :placeholder="posts ? '帖子编号' : accounts ? '学生内部编号' : skills ? '技能卡编号' : '订单编号'" aria-label="查询编号" pattern="[1-9][0-9]{0,18}" />
      <template v-if="accounts"><input v-model.trim="local" aria-label="账号搜索" maxlength="40" :placeholder="canManage?'姓名、班级、院系或学号末两位':'昵称、学号末两位或校区'" :style="canManage?{width:'255px'}:{}"><select v-if="!recycled" v-model="filter" aria-label="账号状态"><option value="">全部状态</option><option value="normal">正常</option><option value="restricted">受限</option><option value="pending">待核验</option></select></template>
      <template v-if="posts">
        <select v-model="category" aria-label="帖子类型"><option value="">全部类型</option><option value="talk">吐槽</option><option value="item">闲置</option></select>
        <select v-model="state" aria-label="帖子状态"><option value="">全部状态</option><option value="visible">公开</option><option value="hidden">已撤下</option><option value="available">在售</option><option value="reserved">已锁定</option><option value="sold">已售</option></select>
      </template>
      <template v-else-if="skills">
        <input v-model="category" aria-label="技能标签" placeholder="技能标签" />
        <select v-model="state" aria-label="技能状态"><option value="">全部状态</option><option value="active">已上架</option><option value="hidden">已下架</option></select>
      </template>
      <template v-else-if="!accounts">
        <select v-model="category" aria-label="跑腿类型"><option value="">全部类型</option><option v-for="(label,k) in categories" :key="k" :value="k">{{ label }}</option></select>
        <select v-model="state" aria-label="订单状态"><option value="">全部状态</option><option v-for="(label,k) in states" :key="k" :value="k">{{ label }}</option></select>
      </template>
      <button :disabled="busy">查询</button>
      <button v-if="accounts" type="button" class="btn" :disabled="busy" @click="search=local=filter=''; load()">重置</button>
    </form>
    <p v-if="error&&!selected" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }} <a v-if="newBatch" class="link" :href="'#users?batch='+newBatch">查看新增学生</a></p>
    <p v-if="busy">处理中…</p>
    <Drawer v-if="selected" :busy="busy" :title="action(selected)" @close="edit(null)"><p v-if="error" role="alert">{{error}}</p><form class="drop" @submit.prevent="save">
      <h2>{{ action(selected) }} · #{{ selected.id }} {{ accounts ? selected.nickname : selected.title }}</h2>
      <template v-if="accounts">
        <label v-if="!selected.restricted">限制截止时间（本地时间）<input type="datetime-local" v-model="until" required /></label>
        <p>{{ selected.restricted ? '解除后可重新发单和接单，过期订单保持关闭。' : '暂停新增业务，已发布的待接订单保留冻结和原截止时间。' }}</p>
      </template>
      <p v-else-if="posts">{{ selected.body }}</p>
      <p v-else-if="skills">{{ selected.locked ? '解除后仍保持下架，提供方需自行重新发布。' : '待接预约将取消并原路解冻，已接订单继续按原约定履约。提供方须等校方解除限制才能重新发布。' }}</p>
      <p v-else>{{ states[selected.state] }} · {{ (selected.amountFen/100).toFixed(2) }} 元 · {{ selected.state==='open' ? '订单取消，冻结款按原来源退回。' : '暂停履约与结算，保留冻结并交授权裁定人核查。未决取消申请同时关闭。' }}</p>
      <p v-if="posts && selected.stock==='reserved'">该物品已被购买。下架将暂停履约，保留冻结并转交校方核查。</p>
      <label>操作理由<input v-model="reason" required maxlength="500" /></label>
      <button :disabled="busy || !reason.trim()">确认执行</button>
      <button type="button" class="secondary" :disabled="busy" @click="edit(null)">返回</button>
    </form></Drawer>
    <template v-else-if="accounts">
     <small v-if="!session.canManageAdmins">{{canManage?'导入后即显示为待核验。学生核验成功后，同一条记录会显示登录账号编号。':'仅显示已创建的学生账号。查看名册资料还需名册导入权限。'}}</small>
     <StudentRecord v-if="record" v-bind="record" :token="token" @close="record=null" @saved="recordSaved" @denied="recordDenied"/>
     <p v-if="canManage&&session.canManageAdmins" class="muted">{{recycled?'已删除的名册不能用于注册。恢复后可重新核验。':'仅未绑定账号的名册可删除。已注册或待重核的学生可使用账号限制。'}}</p>
     <div class="tablebox"><table><thead><tr><th>学生 / 学号</th><th v-if="canManage">入学年份 / 性别</th><th>{{canManage?'院系 / 班级':'常用校区'}}</th><th v-if="recycled">删除时间</th><template v-else><th>身份核验</th><th>信用分</th><th>账号状态</th><th v-if="!canManage">最近限制操作</th></template><th>操作</th></tr></thead>
      <tbody><tr v-for="item in rows" :key="item.rosterId?'r'+item.rosterId:'a'+item.id">
       <td><div class="flex"><img class="avatar" :src="avatars['../assets/'+(item.avatar||'leaf')+'.jpg']" alt=""><div class="cell"><strong>{{item.id?'#'+item.id+' · ':''}}{{item.name||item.nickname||'未补录'}}</strong><small>{{item.masked}}</small></div></div></td>
       <template v-if="canManage"><td>{{item.enrollmentYear||'—'}} · {{item.gender||'—'}}</td><td><div class="cell">{{item.department||'—'}}<small>{{item.className||'—'}}</small></div></td></template>
       <td v-else>{{item.campus||'—'}}</td>
       <template v-if="recycled">
        <td>{{at(item.deletedAt)}}</td>
        <td><button class="link" :disabled="busy" @click="record={row:item,action:'restore'}">恢复</button></td>
       </template>
       <template v-else>
       <td><span class="badge" :class="item.verified?'green':'amber'">{{item.verified?'已认证':'待核验'}}</span></td>
       <td>{{item.verified?item.score:'—'}}</td><td><span v-if="item.id" class="badge" :class="item.restricted?'red':item.verified?'green':'amber'">{{item.restricted?'受限':item.verified?'正常':'待重核'}}</span><span v-else class="muted">未注册</span></td>
       <td v-if="!canManage">{{at(item.changedAt)}}</td>
       <td><div class="actions">
        <button class="link" :disabled="busy" @click="item.rosterId ? record={row:item} : info=item">详情</button>
        <button v-if="canManage&&item.rosterId" class="link" :disabled="busy" @click="record={row:item,editing:true}">编辑</button>
        <button v-if="item.id" class="link" :disabled="busy" @click="edit(item)">{{action(item)}}</button>
        <button v-else-if="session.canManageAdmins&&item.rosterId" class="link remove" :disabled="busy" @click="record={row:item,action:'delete'}">删除</button>
       </div></td></template></tr></tbody></table></div>
     <p v-if="!rows.length&&!busy&&!error" class="empty">暂无匹配记录</p>
     <button v-if="more" :disabled="busy" @click="load(true)">加载更多</button>
     <Drawer v-if="info" title="账号详情" @close="info=null"><h3>#{{info.id}} · {{info.nickname||'未设昵称'}}</h3><div class="pairs"><div class="row"><span>学号</span>{{info.masked}}</div><div class="row"><span>限制至</span>{{info.restricted?at(info.until):'未限制'}}</div><div class="row"><span>上次操作理由</span>{{info.reason||'—'}}</div></div></Drawer>
    </template>
    <template v-else>
      <p v-if="!busy && !error && !rows.length">暂无匹配记录</p>
      <article v-for="item in rows" :key="item.id" class="row">
        <div>
          <strong>#{{ item.id }} · {{ accounts ? item.nickname || '未设昵称' : item.title }}</strong>
          <div v-if="accounts">{{ item.restricted ? '限制至 ' + new Date(item.until).toLocaleString() : '未限制' }}</div>
          <div v-else-if="posts">
            {{ item.kind==='talk' ? '吐槽' : '闲置' }} · {{ item.visible?'公开':'已撤下' }} · {{ item.nickname || '同校同学' }}
            <p v-if="item.kind==='item'">{{ item.campusName }} · {{ item.condition }} · {{ (item.priceFen/100).toFixed(2) }} 元 · {{ item.stock==='reserved'?'已锁定':item.stock==='sold'?'已售':'可售库存' }}</p>
            <p>{{ item.body }}</p>
          </div>
          <div v-else-if="skills">{{ item.tag }} · {{ item.locked?'已下架 · 限制上架':item.active?'已上架':'已下架' }} · {{ (item.priceFen/100).toFixed(2) }} 元 · 提供方 #{{ item.providerId }}<p>{{ item.content }}</p></div>
          <div v-else>{{ categories[item.category] }} · {{ states[item.state] }} · {{ (item.amountFen/100).toFixed(2) }} 元
            <small>发布者 #{{ item.payerId }} <span v-if="item.providerId">接单人 #{{ item.providerId }}</span></small>
          </div>
          <small v-if="item.changedAt && (!posts || item.reason)">上次操作 · 管理员 #{{ item.actorId }} · {{ new Date(item.changedAt).toLocaleString() }} · {{ item.reason }}</small>
        </div>
        <div class="flex"><button v-if="action(item)" class="secondary" :disabled="busy" @click="edit(item)">{{ action(item) }}</button>
         <button class="link trash-link" type="button" :disabled="busy" @click="bin.remove(item)" v-if="!selected && (posts ? item.stock!=='reserved' : skills || ['completed','cancelled','expired'].includes(item.state))">删除</button>
        </div>
      </article>
      <button v-if="more" :disabled="busy" @click="load(true)">加载更多</button>
    </template>
  </section>
</template>
<style scoped>
.remove{color:#b23d32}
.filters { display:flex; gap:10px; align-items:center; flex-wrap:wrap; margin-bottom:16px }
.filters input { flex:1; min-width:130px }
select { padding:10px; border-radius:8px; border:1px solid #bdcbd9; font:inherit }
article { border-top:1px solid #dae2eb; padding:16px 0; overflow-wrap:anywhere }
button { white-space:nowrap; margin:4px }
</style>

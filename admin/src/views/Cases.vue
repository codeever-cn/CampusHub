<script setup>
import RecycleBin from '../RecycleBin.vue'
import SummaryCards from '../SummaryCards.vue'
import Drawer from '../Drawer.vue'
import {kinds,price,at} from '../console.js'
import { computed, onMounted, ref } from 'vue'
import { post } from '../roster.js'

const bin=ref(null)
const props = defineProps({ token: { type:String, required:true } })
const emit = defineEmits(['expired'])
const closed=ref(false),historyRows=ref([]),more=ref(false)
async function history(append=false){
 if(busy.value)return
 busy.value=true
 error.value=notice.value=''
 if(!append){historyRows.value=[];more.value=false}
 try{
  const data=await post('admin/closed-cases'+(append?'?before='+historyRows.value.at(-1).id:''),null,props.token)
  historyRows.value.push(...data.items)
  more.value=data.items.length===50
 }catch(e){
  if(e.status===401)emit('expired')
  if(e.status===403)historyRows.value=[]
  error.value=e.status===403?'没有申诉处理权限':'已结案记录加载失败，请重试'
 }finally{busy.value=false}
}
function switchView(){
 closed.value=!closed.value
 if(closed.value)history()
 else update()
}
const rows = ref([])
const item = ref(null)
const kind = ref('')
const query = ref('')
const filtered = computed(()=>rows.value.filter(row=>(!kind.value||kind.value===row.kind) &&
  (!query.value||row.title.includes(query.value)||row.orderId===query.value||row.id===query.value)))
const busy = ref(false)
const error = ref('')
const notice = ref('')
const responsibility = {none:'无责任方',payer:'发布者或买家',provider:'接单人或卖家',both:'双方'}
const choices = { continue:'继续履约，保留冻结', cancel:'取消订单，原路解冻', complete:'确认完成，全额结算给接单人' }

function needsReturn(row) {
  return row?.picked && row.choice === 'cancel'
}
function incomplete(row) {
  return !row.reasonText.trim() || !row.choice || !row.liable ||
    (needsReturn(row) && (!row.returned || !row.freight))
}
function decisionText(row, key) {
  if (key !== 'cancel' || !row.picked) return choices[key]
  if (!row.freight) return '确认退货并裁定运费'
  return row.freight === 'pay' ? '退还货款，运费全付配送员' : '货款和运费全退买家'
}
async function update(row) {
  if (busy.value) return
  if (row && (incomplete(row) ||
    !window.confirm('订单 #' + row.orderId + ' · ' + decisionText(row, row.choice) + '？'))) return
  busy.value = true
  error.value = notice.value = ''
  try {
    if (row) {
      await post('admin/cases/' + row.id + '/resolve', {
        ...(needsReturn(row) ? {returned:true,freight:row.freight} : {}),
        version:row.version, decision:row.choice, responsibility:row.liable, reason:row.reasonText.trim()
      }, props.token, 'resolve-' + row.id + '-' + row.version)
      item.value = null
      notice.value = '申诉 #' + row.id + ' 已裁定'
      rows.value = rows.value.filter(item => item.id !== row.id)
    }
    const body = await post('admin/cases', null, props.token)
    rows.value = body.items.map(item => ({...item, choice:'', liable:'', reasonText:'', returned:false, freight:''}))
  } catch (e) {
    if (e.status === 401) emit('expired')
    if (e.status === 403) { rows.value = [];item.value=null }
    error.value = ({403:'没有申诉裁定权限',409:'案件已变更，请刷新核对',400:'请检查裁定选项和依据'})[e.status] || e.message
  } finally { busy.value = false }
}
onMounted(() => update())
</script>

<template>
  <div class="row page-title"><h1>申诉处理</h1><div class="flex"><button class="btn" :disabled="busy" @click="switchView">{{closed?'返回待裁定':'已结案'}}</button><RecycleBin ref="bin" kind="case" :token="token" :disabled="busy" @expired="emit('expired')" @changed="history()" v-if="closed"/><button class="btn" :disabled="busy" @click="closed?history():update()"><Icon name="refresh"/>刷新案件</button></div></div>
  <section v-if="closed" class="card module">
   <h3>已结案申诉</h3>
   <p v-if="error" role="alert">{{error}}</p>
   <div class="tablebox"><table><thead><tr><th>申诉编号</th><th>订单信息</th><th>裁定</th><th>结案时间</th><th>操作</th></tr></thead>
   <tbody><tr v-for="row in historyRows" :key="row.id"><td>#{{row.id}}</td><td>{{row.title}} · #{{row.orderId}}</td>
   <td>{{({continue:'继续履约',cancel:'取消订单',complete:'确认完成'})[row.decision]}}</td><td>{{at(row.resolvedAt)}}</td>
   <td><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove(row)" >删除</button></td></tr></tbody></table></div>
   <p v-if="!error&&!historyRows.length" class="empty">{{busy?'加载中…':'暂无已结案申诉'}}</p>
   <button v-if="more" class="link" :disabled="busy" @click="history(true)">加载更多</button>
  </section>
  <template v-else>
  <SummaryCards v-if="!busy&&!error" :items="[['本页待裁定',rows.length,'cases'],['跑腿申诉',rows.filter(r=>r.kind==='errand').length,'orders'],['技能申诉',rows.filter(r=>r.kind==='skill').length,'time'],['闲置申诉',rows.filter(r=>r.kind==='sale').length,'box']]"/>
  <section class="card module">
    <div class="tabs"><button v-for="(name,key) in {'':'全部申诉',errand:'校园跑腿',skill:'付费技能',sale:'闲置交易'}" :key="key" :class="{on:kind===key}" @click="kind=key">{{name}}</button></div>
    <div class="filters"><input v-model.trim="query" aria-label="筛选案件" placeholder="申诉编号、订单编号或标题"><button class="btn" @click="kind=query=''">重置</button></div>
    <p role="alert" v-if="error&&!item">{{error}}</p>
    <p role="status" v-if="notice">{{notice}}</p>
    <div class="tablebox"><table><thead><tr><th>申诉编号</th><th>订单信息</th><th>业务类型</th><th>冻结金额（元）</th><th>来源</th><th>状态</th><th>操作</th></tr></thead>
     <tbody><tr v-for="row in filtered" :key="row.id">
      <td>#{{row.id}}</td><td class="wrap"><div class="cell"><strong>{{row.title}}</strong><small>#{{row.orderId}}</small></div></td>
      <td>{{kinds[row.kind]}}</td><td>{{price(row.amountFen)}}</td><td>{{row.courier?'配送员':row.schoolReview?'校方核查':row.payer?'发起人':'服务方'}}</td>
      <td><span class="badge amber">待裁定</span></td><td><button class="link" :disabled="busy" @click="item=row">处理申诉</button></td>
     </tr></tbody>
    </table></div>
    <p class="empty" v-if="!filtered.length&&!error">{{busy?'加载中…':rows.length?'未找到匹配的申诉':'暂无待裁定申诉'}}</p>
    <div class="row listfoot"><span>按申请时间显示最早的 100 件</span><span>模拟金额，仅供演示</span></div>
  </section>
  <Drawer v-if="item" title="申诉裁定" :busy="busy" @close="item=null">
    <p v-if="error" role="alert">{{error}}</p>
    <form class="module" @submit.prevent="update(item)">
      <small>{{ item.kind === 'sale' ? '闲置' : item.kind === 'skill' ? '技能' : '跑腿' }}申诉 #{{ item.id }} · 订单 #{{ item.orderId }} · 冻结 {{ (item.amountFen/100).toFixed(2) }} 元</small>
      <h2>{{ item.title }}</h2>
      <p v-if="item.deliveryId">配送单 #{{ item.deliveryId }} · 运费 {{ (item.deliveryFen/100).toFixed(2) }} 元 · {{ item.picked?'已取货':item.hasCourier?'已接单，未取货':'待接单' }}</p>
      <p>{{ item.courier ? '配送员申请理由' : item.schoolReview ? '校方核查理由' : item.kind==='sale' ? (item.payer?'买家申请理由':'卖家申请理由') : item.payer ? '发布者申请理由' : '接单人申请理由' }}　{{ item.reason }}</p>
      <blockquote v-if="item.evidence">指定聊天证据　{{ item.evidence }}</blockquote>
      <div v-for="(statement,index) in item.statements" :key="index">
        <p>{{ statement.courier ? '配送员' : statement.schoolReview ? '校方' : item.kind==='sale' ? (statement.payer?'买家':'卖家') : statement.payer ? '发布者' : '接单人' }}补充　{{ statement.note }}</p>
        <blockquote v-if="statement.evidence">指定聊天证据　{{ statement.evidence }}</blockquote>
      </div>
      <label>责任认定
        <select v-model="item.liable" required :disabled="busy">
          <option disabled value="">请选择</option>
          <option v-for="(label,key) in responsibility" :key="key" :value="key">{{ item.deliveryId && key==='both'?'买卖双方':label }}</option>
          <option v-if="item.hasCourier" value="courier">配送员</option>
        </select>
      </label>
      <label>处理方式
        <select v-model="item.choice" required :disabled="busy">
          <option disabled value="">请选择</option>
          <option v-for="(label, key) in choices" :key="key" :value="key" :disabled="item.kind!=='errand' && key==='complete'">{{ decisionText(item,key) }}</option>
        </select>
      </label>
      <div v-if="needsReturn(item)">
        <label><input v-model="item.returned" type="checkbox" required :disabled="busy">已核实商品退还卖家</label>
        <label>运费归属
          <select v-model="item.freight" required :disabled="busy || !item.returned">
            <option disabled value="">请选择</option>
            <option value="refund">运费全退买家</option>
            <option value="pay">运费全付配送员</option>
          </select>
        </label>
      </div>
      <label>裁定依据（参与方可见）<input v-model="item.reasonText" maxlength="500" required :disabled="busy" /></label>
      <button class="btn primary" :disabled="busy || incomplete(item)">提交裁定</button>
    </form>
  </Drawer>
  </template>
</template>
<style scoped>
form {display:grid;gap:16px;overflow-wrap:anywhere}
select { font: inherit; padding: 6px; border: 1px solid #bdcbd9; border-radius: 8px; max-width:100% }
blockquote { margin: 0; background:#f3faf8; padding:12px; border-left:3px solid #086455 }
</style>

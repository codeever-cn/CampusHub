<script setup>
import RecycleBin from '../RecycleBin.vue'
import { onMounted, ref } from 'vue'
import { post } from '../roster.js'

const bin=ref(null),findingsBin=ref(null)
const props=defineProps({token:{type:String,required:true}})
const emit=defineEmits(['expired'])
const id=ref('')
const report=ref(null)
const cases=ref([])
const note=ref('')
const busy=ref(false)
const error=ref('')
const notice=ref('')
const roles={provider:'收款方',payer:'付款方',courier:'配送员'}
const kinds={freeze:'冻结',release:'解冻',settlement:'消费',income:'收入'}
const money=fen=>(fen/100).toFixed(2)
const path='admin/reconciliations'
let previous=''
let key=''
async function inspect(mode='list') {
  if (busy.value) return
  if (mode==='lookup' && !/^[1-9]\d{0,18}$/.test(id.value)) {
    error.value='请输入有效订单编号'
    return
  }
  busy.value=true
  notice.value=error.value=''
  try {
    if (mode==='save') {
      const {orderId,version}=report.value
      const data={orderId,version,conclusion:note.value.trim()}
      const payload=JSON.stringify(data)
      if (previous!==payload) {previous=payload;key=crypto.randomUUID()}
      await post(path,data,props.token,key)
      previous=note.value=''
      notice.value='已登记结论，未改动余额'
      id.value=orderId
    }
    if (mode!=='list') {
      report.value=null
      report.value=await post(path+'?orderId='+id.value,null,props.token)
      note.value=''
    }
    cases.value=(await post(path,null,props.token)).items
  } catch(e) {
    if (e.status===401) emit('expired')
    if (e.status===403) {report.value=null;cases.value=[]}
    error.value=({400:'请检查订单编号与结论',403:'没有钱包核查权限',404:'未找到本校订单',409:'订单有变化，请重新核对'})[e.status]||e.message
  } finally {busy.value=false}
}
function lookup(order) {
  id.value=order
  inspect('lookup')
}
function refreshAfterChange(){
  if(report.value)lookup(report.value.orderId)
  else inspect()
}
onMounted(()=>inspect())
</script>
<template>
  <div class="row page-title"><h1>钱包核查</h1><div class="flex"><RecycleBin ref="bin" kind="audit" :token="token" :disabled="busy" @expired="emit('expired')" @changed="refreshAfterChange" label="结论回收站"/><RecycleBin ref="findingsBin" kind="finding" :token="token" :disabled="busy" @expired="emit('expired')" @changed="refreshAfterChange" label="差异回收站"/></div></div><div class="split moneygrid"><section class="card module">
    <h3>按业务编号核查</h3>
    <p>模拟金额，仅供演示。输入本校订单或配送单编号，按来源重算相关账目。查询和结论会留档。</p>
    <form class="row" @submit.prevent="inspect('lookup')">
      <label>业务编号<input v-model.trim="id" maxlength="19" inputmode="numeric" required :disabled="busy"></label>
      <button :disabled="busy">核对账目</button>
    </form>
    <p v-if="error" role="alert">{{error}}</p>
    <p v-if="notice" role="status">{{notice}}</p>
    <p v-if="busy">核对中…</p>
    <div v-if="report">
      <h2 :class="{warn:!report.consistent}">订单 #{{report.orderId}} · {{report.consistent?'账目一致':'发现差异，已登记'}}</h2>
      <p v-if="report.deliveryId">关联配送 #{{report.deliveryId}} · 运费 {{money(report.deliveryFen)}} 元</p>
      <p>原价 {{money(report.grossFen)}} 元 · 补贴 {{money(report.discountFen)}} 元 · 冲销 {{money(report.reversedFen)}} 元</p>
      <p>尚在冻结 {{money(report.frozenFen)}} 元 · 已消费 {{money(report.paidFen)}} 元 · 已入账 {{money(report.incomeFen)}} 元</p>
      <h2>资金来源</h2>
      <small>按每笔来源的全部流水重算。有效冻结包括该来源在其他未结订单中的占用。</small>
      <article v-for="f in report.sources" :key="f.fundId">
        <strong :class="{warn:!f.consistent}">#{{f.fundId}} · {{f.source==='topup'?'模拟充值':'已结算收入'}} · {{f.consistent?'一致':'存在差异'}}</strong>
        <p>本单冻结分摊 {{money(f.partFen)}} 元 · 冻结流水 {{money(f.chargedFen)}} 元</p>
        <p>可用 {{money(f.availableFen)}} 元 · 重算 {{money(f.computedFen)}} 元</p>
        <p>冻结 {{money(f.frozenFen)}} 元 · 重算 {{money(f.computedFrozenFen)}} 元 · 有效占用 {{money(f.heldFen)}} 元</p>
      </article>
      <h2>本单流水</h2>
      <article v-for="line in report.lines" :key="line.id">
        #{{line.id}} · {{roles[line.role] || '待核查'}} · 来源 #{{line.fundId}} · {{kinds[line.kind] || line.kind}}
        <p>可用变动 {{money(line.deltaFen)}} 元 · 冻结变动 {{money(line.frozenDeltaFen)}} 元 · {{new Date(line.createdAt).toLocaleString()}}</p>
      </article>
      <form @submit.prevent="inspect('save')">
        <label>核查结论<textarea v-model.trim="note" maxlength="500" required placeholder="记录差异与处理结果，请勿填写个人身份信息"></textarea></label>
        <button :disabled="busy || !note">登记结论</button>
      </form>
      <article v-for="n in report.notes" :key="n.id">
        <small>版本 {{n.version}} · {{new Date(n.createdAt).toLocaleString()}}</small><p>{{n.conclusion}}</p><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove({id:n.id,title:'订单 #'+report.orderId})" v-if="['completed','cancelled','expired'].includes(report.state)">删除</button>
      </article>
    </div>
    </section><section class="card module"><h2>历史差异</h2><div class="hint">订单结束、登记核查结论后可删除差异记录。删除不会调整余额或原始流水。</div>
    <button class="secondary" :disabled="busy" @click="inspect()">刷新差异列表</button>
    <p v-if="!busy && !cases.length">暂无已登记的差异</p>
    <article v-for="c in cases" :key="c.orderId">
      <button class="secondary" :disabled="busy" @click="lookup(c.orderId)">核对 #{{c.orderId}}</button> {{new Date(c.detectedAt).toLocaleString()}}<button v-if="c.canDelete" class="link trash-link" type="button" :disabled="busy" @click="findingsBin.remove({id:c.orderId})">删除</button><small v-else> · 待处理</small>
    </article>
  </section></div>
</template>
<style scoped>
h2 { font-size:18px; margin-top:22px }
.warn { color:#a42d18 }
.row { flex-wrap:wrap; gap:12px; align-items:end }
article {border-top:1px solid #dae2eb; padding:12px 0;overflow-wrap:anywhere}
article p {margin:6px 0}
textarea {font:inherit; min-height:80px; padding:12px; border:1px solid #bdcbd9; border-radius:8px}
</style>

<script setup>
import { computed, onMounted, ref } from 'vue'
import { post } from '../roster.js'

const props = defineProps({token:{type:String,required:true}})
const emit = defineEmits(['expired'])
const data = ref(null)
const date = ref('')
const today = ref('')
const busy = ref(false)
const error = ref('')
const categories = [
  {key:'errands', label:'跑腿完成量', description:'独立跑腿订单'},
  {key:'skills', label:'技能完成量', description:'已完成的付费预约'},
  {key:'deliveries', label:'配送完成量', description:'关联闲置的跑腿配送'}
]
const maximum = computed(()=>Math.max(1,...categories.map(c=>data.value?.[c.key] ?? 0)))
async function load(day) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  data.value = null
  try {
    const result = await post('admin/statistics'+(day?'?date='+encodeURIComponent(day):''), null, props.token)
    if (!day) today.value = result.date
    date.value = result.date
    data.value = result
  } catch(e) {
    if (e.status===401) emit('expired')
    error.value=({400:'请选择今天或更早的日期',403:'没有本校统计查看权限'})[e.status] || e.message
  } finally { busy.value=false }
}
onMounted(()=>load(''))
</script>
<template>
  <section class="card module">
    <small>校级管理 · 北京时间</small>
    <h1>运营统计</h1>
    <form class="row" @submit.prevent="load(date)">
      <label>统计日期<input v-model="date" type="date" :max="today" required :disabled="busy"></label>
      <button :disabled="busy">查询统计</button>
      <button type="button" class="secondary" :disabled="busy" @click="load('')">今天</button>
    </form>
    <p role="alert" v-if="error">{{error}}</p>
    <p role="status" v-if="busy">正在汇总本校记录…</p>
    <div v-else-if="data" aria-live="polite">
      <p>{{data.date}} · {{data.date===today?'今日截至当前':'当日结束时'}} · 全校区</p>
      <div class="summary">
        <article><span>新增认证</span><strong>{{data.verified}}</strong> 人</article>
        <article><span>未办结申诉</span><strong>{{data.openCases}}</strong> 件</article>
      </div>
      <h2>当天完成订单</h2>
      <p v-if="categories.every(c=>data[c.key]===0)">当天暂无已完成订单</p>
      <article v-for="c in categories" :key="c.key" class="metric">
        <div class="row"><b>{{c.label}}</b><strong>{{data[c.key]}} 单</strong></div>
        <div class="track" aria-hidden="true"><div :style="{width:(100*data[c.key]/maximum)+'%'}"></div></div>
        <small>{{c.description}}</small>
      </article>
      <p class="foot">按完成时间和订单编号去重。闲置配送单独统计。未办结申诉含此前受理、截至统计日末仍未结案的订单。</p>
    </div>
  </section>
</template>
<style scoped>
form.row {justify-content:flex-start;align-items:flex-end;flex-wrap:wrap}
label,input {margin:0}
input {margin-top:4px}
.summary {display:grid;grid-template-columns:repeat(auto-fit,minmax(166px,1fr));gap:14px;margin:16px 0 28px}
.summary article {background:#edf7f4;border-radius:14px;padding:16px 22px;color:#086455}
.summary article+article {background:#f2f5fb;color:#345579}
.summary span {display:block}
.summary strong {font-size:32px;font-variant-numeric:tabular-nums}
.metric {margin:18px 0}
.track {height:9px;background:#edf2f6;border-radius:6px;margin:8px 0 4px;overflow:hidden}
.track div {height:100%;background:#19856e;border-radius:6px}
.foot {border-top:1px solid #dae2eb;padding-top:18px;font-size:14px}
</style>

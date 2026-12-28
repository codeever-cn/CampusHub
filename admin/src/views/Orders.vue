<script setup>
import RecycleBin from '../RecycleBin.vue'
import {ref,onMounted} from 'vue'
import {useRequest} from '../query.js'
import {price,states,kinds,tone,at,download} from '../console.js'
import SummaryCards from '../SummaryCards.vue'
import Drawer from '../Drawer.vue'
const bin=ref(null)
const props=defineProps({token:String,session:Object,section:String})
const emit=defineEmits(['expired'])
const {get,run,busy,error}=useRequest(props,emit)
const kind=ref(''),state=ref(''),q=ref(''),rows=ref([]),item=ref(null),more=ref(false)
const summary=ref(null),summaryError=ref('')
async function metrics(){
 if(!props.session.canReadStatistics)return
 summaryError.value=''
 try{
  const d=await get('dashboard')
  summary.value=[['今日新增',d.created,'orders'],['今日完成',d.completed,'content'],['今日新增配送',d.kinds.find(k=>k.name==='delivery')?.total||0,'box'],['未办结申诉',d.openCases,'cases']]
 }catch(e){
  if(e.status===401)emit('expired')
  summary.value=null
  summaryError.value=e.status===403?'已无统计权限':'统计暂时不可用'
 }
}
let query
const heading=['订单编号','标题','类型','发起人','服务方 / 卖家','原价（元）','优惠（元）','下单实付（元）','状态','创建时间']
const paid=r=>r.kind==='delivery'?'随主单结算':price(r.grossFen-r.discountFen)
const stateText=r=>r.kind==='delivery'&&r.state==='active'?(r.picked?'已取货':'已接单'):states[r.state]
function load(append=false){
 return run(async()=>{
  if(!append){
   query={kind:kind.value,state:state.value,q:q.value}
   rows.value=[];more.value=false
  }
  const params=new URLSearchParams(query)
  if(append)params.set('before',rows.value.at(-1).id)
  const result=await get('orders?'+params)
  rows.value.push(...result.items)
  more.value=result.items.length===50
 })
}
function details(id){
 return run(async()=>{item.value=null;item.value=await get('orders/'+id)})
}
function save(){
 download('同窗集-当前订单',[heading,...rows.value.map(r=>[r.id,r.title,kinds[r.kind],r.payerId,r.providerId,price(r.grossFen),price(r.discountFen),paid(r),stateText(r),at(r.createdAt)])])
}
onMounted(()=>{load();metrics()})
</script>
<template>
 <div class="row page-title"><h1>订单管理</h1><div class="flex"><span class="sim">模拟金额，仅供演示</span><RecycleBin ref="bin" kind="order" :token="token" :disabled="busy" @expired="emit('expired')" @changed="load()" /><button class="btn" :disabled="busy||!rows.length" @click="save"><Icon name="download"/>导出当前列表</button></div></div>
 <SummaryCards v-if="summary" :items="summary"/>
 <p v-if="summaryError" role="alert">{{summaryError}} <button class="link" @click="metrics">重新加载</button></p>
 <section class="card listing">
  <div class="tabs"><button v-for="(name,k) in {'':'全部订单',...kinds}" :key="k" :class="{on:kind===k}" :disabled="busy" @click="kind=k;load()">{{name}}</button></div>
  <div class="filter row">
   <form class="flex" @submit.prevent="load()">
    <div class="search"><Icon name="search"/><input v-model.trim="q" maxlength="60" aria-label="订单搜索" placeholder="输入订单编号或标题"></div>
    <select v-model="state" aria-label="订单状态"><option value="">全部状态</option><option v-for="(name,k) in states" :key="k" :value="k">{{name}}</option></select>
    <button class="btn primary" :disabled="busy">查询</button><button type="button" class="btn" @click="kind=state=q='';load()" :disabled="busy">重置</button>
   </form>
   <a class="link" href="#cases" v-if="session.canResolve">申诉处理 ›</a>
  </div>
  <p role="alert" v-if="error">{{error}}　<button class="link" @click="load()">重新查询</button></p>
  <div class="tablebox">
   <table><thead><tr><th>订单 / 编号</th><th v-for="name in heading.slice(2)" :key="name">{{name}}</th><th>操作</th></tr></thead>
   <tbody><tr v-for="r in rows" :key="r.id">
    <td class="wrap"><div class="cell"><strong>{{r.title}}</strong><small>#{{r.id}}</small></div></td>
    <td><span class="badge" :class="({skill:'aqua',sale:'amber',delivery:'blue'})[r.kind]||'green'">{{kinds[r.kind]}}</span></td>
    <td>#{{r.payerId}}</td><td>{{r.providerId?'#'+r.providerId:'—'}}</td><td>{{price(r.grossFen)}}</td><td>{{r.discountFen?price(r.discountFen):'—'}}</td><td><b>{{paid(r)}}</b></td>
    <td><span class="badge" :class="tone(r.state)">{{stateText(r)}}</span></td><td>{{at(r.createdAt)}}</td>
    <td><button class="link" :disabled="busy" @click="details(r.id)">查看详情</button><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove(r)" v-if="['completed','cancelled','expired'].includes(r.state)">删除</button></td>
   </tr></tbody></table>
  </div>
  <div v-if="busy" class="loading">正在读取订单…</div><div class="empty" v-else-if="!rows.length&&!error">暂无匹配订单</div>
  <div class="row listfoot"><span>共显示 {{rows.length}} 条，配送费已计入主单</span><button class="link" v-if="more" :disabled="busy" @click="load(true)">加载更多</button></div>
 </section>
 <Drawer v-if="item" title="订单详情" @close="item=null">
  <div class="row infohead"><span class="chip green"><Icon name="orders"/></span><div class="cell"><strong>{{item.title}}</strong><small>{{at(item.createdAt)}}</small></div><span class="badge" :class="tone(item.state)">{{stateText(item)}}</span></div>
  <div class="pairs"><div class="row"><span>订单编号</span>#{{item.id}}</div><div class="row"><span>业务类型</span>{{kinds[item.kind]}}</div><div class="row"><span>发起人</span>#{{item.payerId}}</div><div class="row"><span>服务方 / 卖家</span>{{item.providerId?'#'+item.providerId:'待接单'}}</div></div>
  <div class="row related" v-if="item.linkedId"><Icon name="layers"/>关联{{item.kind==='delivery'?'闲置主单':'配送单'}}<button class="link" @click="details(item.linkedId)">#{{item.linkedId}} ›</button></div>
  <div class="row section"><h3>费用明细</h3><span>模拟金额，仅供演示</span></div>
  <div class="pairs"><div class="row"><span>{{item.kind==='sale'?'商品金额':'服务金额'}}</span>¥{{price(item.grossFen-item.feeFen)}}</div><div class="row" v-if="item.feeFen"><span>配送费</span>¥{{price(item.feeFen)}}</div><div class="row"><span>下单优惠</span>− ¥{{price(item.discountFen)}}</div><div class="row"><span>下单实付</span><b class="price">{{paid(item)}}</b></div></div>
  <div class="hint" v-if="item.discountFen">优惠由平台补贴，取消后按实际冲销记录核对。</div>
  <h3>订单进度</h3><div class="flow"><div v-for="(step,i) in item.events" :key="i"><strong>{{states[step.state]}}</strong><span>{{at(step.createdAt)}}</span></div></div>
  <template #footer><a class="btn" href="#cases" v-if="item.state==='disputed'&&session.canResolve">申诉处理</a><button class="btn primary" @click="item=null">返回订单列表</button></template>
 </Drawer>
</template>

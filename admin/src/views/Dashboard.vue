<script setup>
import Statistics from './Statistics.vue'
import {ref,computed,onMounted,onUnmounted} from 'vue'
import {menuFor,price,states,kinds,tone,at} from '../console.js'
import {useRequest} from '../query.js'
const props=defineProps({token:String,session:Object,section:String})
const emit=defineEmits(['expired'])
const board=props.section==='screen'
const legacy=!props.session.adminId
const displayDate=computed(()=>date.value||data.value?.date||'')
const {run,busy,error,get}=useRequest(props,emit)
const data=ref(null),recent=ref([]),date=ref(''),stamp=ref(''),selected=ref(0),tasks=ref([])
const links=menuFor(props.session).filter(m=>m.grant)
const colors=['#007153','#4cb7aa','#efb15d','#859ce5']
const coords=[[78,67],[21,51],[76,23],[51,42],[18,23]]
const metrics=[
 ['users','新增认证','verified','人','green'],['orders','新增订单','created','单','blue'],
 ['content','完成订单','completed','单','aqua'],['wallet','模拟结算金额','incomeFen','元','amber'],['cases','未办结申诉','openCases','件','red']
]
const finish={errands:'跑腿完成量',skills:'技能完成量',deliveries:'配送完成量'}
const lines=['created','completed']
const peak=computed(()=>Math.max(1,...data.value.trend.flatMap(v=>[v.created,v.completed])))
const pie=computed(()=>{
 let last=0
 return data.value.created?'conic-gradient('+data.value.kinds.map(({total},i)=>{
  const from=last
  last+=total/data.value.created*100
  return colors[i]+' '+from+'% '+last+'%'
 }).join(',')+')':'#edf3ef'
})
function spark(key,limit=0){
 const arr=data.value.trend.map(x=>x[key])
 const max=limit||Math.max(...arr,1)
 return arr.map((x,i)=>(i*100)+','+(160-x*150/max)).join(' ')
}
function delta(k){
 const now=data.value[k],before=data.value.trend[5][k]
 if(!before)return now?'—':'持平'
 return now===before?'持平':(now>before?'↑ ':'↓ ')+(Math.abs(now-before)*100/before).toFixed(1)+'%'
}
async function refresh(){
 await run(async()=>{
  const [summary,orders,cases,audits]=await Promise.all([
   props.session.canReadStatistics&&!legacy?get('dashboard'+(date.value?'?date='+date.value:'')):null,
   props.session.canReadOrders&&(!board||!date.value)?get('orders'):null,
   !board&&props.session.canResolve?get('cases'):null,
   !board&&props.session.canAudit?get('reconciliations'):null
  ])
  data.value=summary
  recent.value=orders?.items.slice(0,5)||[]
  tasks.value=[]
  if(cases)tasks.value.push(['cases','待处理申诉',cases.items.length,'red'])
  if(audits)tasks.value.push(['wallet','历史差异',audits.items.length,'amber'])
  selected.value=0
  stamp.value=at(new Date())
 })
 if(error.value){data.value=null;recent.value=[];tasks.value=[]}
}
function full(){
 const toggle=document.fullscreenElement?document.exitFullscreen():document.documentElement.requestFullscreen()
 toggle.catch(()=>error.value='无法自动全屏，请按 F11')
}
let timer
onMounted(()=>{refresh();timer=setInterval(()=>{if(!document.hidden&&!date.value)refresh()},60000)})
onUnmounted(()=>clearInterval(timer))
</script>
<template>
 <div :class="board?'board':'stack'">
  <div v-if="board" class="row bighead">
   <div class="flex"><div class="brand"><img src="../assets/mark.png" alt="">同窗集</div><b class="sep"></b><h1>校园运营数据大屏</h1></div>
   <div class="flex"><span class="school"><Icon name="cap"/>武汉职业技术大学</span>
    <input v-if="!legacy" type="date" aria-label="统计日期" :value="displayDate" @change="date=$event.target.value;refresh()" :disabled="busy">
    <button v-if="!legacy" class="btn" :disabled="busy" @click="date='';refresh()">今天</button>
    <button class="btn" @click="full"><Icon name="full"/>全屏</button>
    <a href="#home" class="btn primary"><Icon name="back"/>返回工作台</a>
   </div>
  </div>
  <section class="greeting" v-else>
   <div><h1>{{session.adminProfile?.nickname||session.loginName}}，欢迎回来</h1><p>{{new Date().toLocaleDateString('zh-CN',{dateStyle:'full'})}}　·　全校区</p></div>
   <a v-if="session.canReadStatistics" href="#screen" class="btn primary"><Icon name="screen"/>打开数据大屏</a>
   <img src="../assets/square.jpg" alt="">
  </section>
  <Statistics v-if="board&&legacy" :token="token" @expired="emit('expired')"/>
  <div v-if="error" role="alert">{{error}}　<button class="link" @click="refresh">重新加载</button></div>
  <div v-if="busy&&!stamp" class="loading">正在汇总校内数据…</div>
  <div v-if="!links.length" class="card">当前账号没有名册导入权限或其他管理权限，请联系学校管理员。</div>
  <div :class="board&&data?'dash':'stack'">
   <div v-if="data" class="stats" :class="{big:board}">
    <div v-for="[icon,name,key,unit,color] in metrics" :key="key" class="metric" :class="color">
     <div class="flex"><span class="chip" :class="color"><Icon :name="icon"/></span>{{name}}</div>
     <div class="value">{{key==='incomeFen'?price(data[key]):data[key].toLocaleString()}}<small>{{unit}}</small></div>
     <div class="row"><span class="delta">较前日 <strong>{{delta(key)}}</strong></span>
      <svg width="84" height="34" viewBox="0 0 600 165" preserveAspectRatio="none"><polyline :points="spark(key)" fill="none" stroke="currentColor" stroke-width="1.8" vector-effect="non-scaling-stroke"/></svg>
     </div>
    </div>
   </div>
   <div v-if="board&&data" class="boardmid">
    <section class="card piecard"><div class="row section"><h3>订单构成</h3><span>{{data.date}}</span></div>
     <div class="pie" :style="{background:pie}"><div><b>{{data.created}}</b><span>新增订单</span></div></div>
     <div class="legend"><div class="row" v-for="(k,i) in data.kinds" :key="k.name"><i :style="{background:colors[i]}"></i>{{kinds[k.name]}}<strong>{{k.total}} 单</strong><span>{{(100*k.total/data.created).toFixed(1)}}%</span></div></div>
     <div v-if="!data.created" class="empty">当日暂无新增订单</div>
    </section>
    <section class="card map"><div class="row section"><h3>校园订单分布</h3><span>全校区</span></div>
     <div class="art"><img src="../assets/campus.png" alt="校园示意图">
      <button v-for="(a,i) in data.areas.slice(0,5)" :key="a.name" class="marker" :class="{hot:i===selected}" :style="{left:coords[i][0]+'%',top:coords[i][1]+'%'}" @click="selected=i"><Icon name="pin" :size="15"/>{{a.name}}<b>{{a.total}}</b></button>
     </div>
     <div class="mapnote">按公共区域汇总　·　标记位置仅作示意</div>
    </section>
    <section class="card rank"><div class="row section"><h3>区域订单排行</h3><span>前五名 / 单</span></div>
     <button v-for="(a,i) in data.areas.slice(0,5)" :key="a.name" class="zone" @click="selected=i">
      <b>0{{i+1}}</b><div><div class="row">{{a.name}}<strong>{{a.total}}</strong></div><div class="meter"><i :style="{width:100*a.total/data.areas[0].total+'%'}"></i></div></div>
     </button>
     <p v-if="!data.areas.length" class="empty">暂无区域数据</p>
    </section>
   </div>
   <div :class="board?'boardfoot':'split homeparts'" v-if="links.length&&(!board||data)">
    <section class="card trend" v-if="data">
     <div class="row section"><h3>近七日订单趋势</h3><div class="keys"><i></i>新增订单<i></i>完成订单</div></div>
     <div class="chart"><div class="y-axis"><span>{{peak}}</span><span>0</span></div>
      <svg viewBox="0 0 600 160" preserveAspectRatio="none">
       <path v-for="y in [10,60,110,160]" :key="y" :d="'M0 '+y+'h600'" stroke="#dbe5df" stroke-dasharray="4,5"/>
       <g v-for="(k,i) in lines" :key="k" :style="{color:i?'#e6a443':'#00805a'}">
        <polygon :points="'0,160 '+spark(k,peak)+' 600,160'" fill="currentColor" opacity=".09"/>
        <polyline :points="spark(k,peak)" fill="none" stroke="currentColor" stroke-width="2.4" vector-effect="non-scaling-stroke"/>
       </g>
      </svg>
      <div class="x-axis"><span v-for="p in data.trend" :key="p.date" :title="'新增 '+p.created+'，完成 '+p.completed">{{p.date.slice(5)}}</span></div>
     </div>
    </section>
    <section class="card jobs" v-if="!board">
     <div class="row section"><h3>待办与核查</h3><button class="link" :disabled="busy" @click="refresh">刷新</button></div>
     <a v-for="[key,name,n,c] in tasks" :key="key" class="row" :href="'#'+key"><span class="chip" :class="c"><Icon :name="key"/></span>{{name}}<strong>{{n}}</strong><Icon name="right"/></a>
     <a v-if="session.canModerate" class="row" href="#content"><span class="chip green"><Icon name="content"/></span>发布内容审核<Icon name="right"/></a>
     <p v-if="!tasks.length&&!session.canModerate" class="empty">当前角色暂无待办</p>
    </section>
    <section class="card feed" v-if="session.canReadOrders&&(!board||!date)">
     <div class="row section"><h3>最新订单</h3><a href="#orders" class="link">全部订单 ›</a></div>
     <a v-for="r in recent" class="row" :key="r.id" href="#orders"><span class="badge green">{{kinds[r.kind]}}</span><strong>{{r.title}}</strong><span class="ink" :class="tone(r.state)">{{states[r.state]}}</span><time>{{at(r.createdAt).split(' ').at(-1)}}</time></a>
     <p class="empty" v-if="!recent.length">暂无订单</p>
    </section>
    <section v-else-if="data" class="card jobs">
     <div class="row section"><h3>分类完成量</h3><span>{{data.date}}</span></div>
     <div class="row" v-for="(name,key) in finish" :key="key">{{name}}<b>{{data.finished[key]}} 单</b></div>
    </section>
    <section v-if="!board" class="card"><h3>快捷入口</h3><div class="quick"><a v-for="m in links.filter(m=>m.key!=='screen').slice(0,6)" :key="m.key" :href="'#'+m.key"><span class="chip green"><Icon :name="m.key"/></span>{{m.name}}</a></div></section>
   </div>
  </div>
  <div v-if="data && board && session.canReadOrders && !date" class="flex completions"><span v-for="(name,key) in finish" :key="key">{{name}} <b>{{data.finished[key]}} 单</b></span></div>
  <footer class="muted center">模拟金额，仅供演示　·　北京时间 {{stamp}} 更新　·　配送订单单列</footer>
 </div>
</template>
<style scoped>
.greeting>div{min-width:0;max-width:100%;z-index:1}
.greeting h1{max-width:16em;white-space:nowrap;overflow:hidden;text-overflow:ellipsis}
.stack{display:grid;grid-template-columns:minmax(0,1fr);gap:18px}
.jobs>div.row:not(.section){flex:1;border-bottom:1px solid var(--line)}
.legend strong{margin-left:auto}.legend .row{gap:7px}
.feed strong,.marker,.zone .row{overflow:hidden;white-space:nowrap;text-overflow:ellipsis;max-width:100%}
.marker{max-width:30%}.feed strong{min-width:0}.zone{min-width:0}
.zone>div{min-width:0}.boardmid .empty{padding:18px}
.completions{justify-content:center;gap:32px;flex-wrap:wrap;font-size:13px}.work footer{font-size:12px}
</style>

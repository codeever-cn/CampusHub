<script setup>
import RecycleBin from '../RecycleBin.vue'
import { computed,onMounted,ref } from 'vue'
import SummaryCards from '../SummaryCards.vue'
import Drawer from '../Drawer.vue'
import { at } from '../console.js'
import { post } from '../roster.js'
const bin=ref(null)
const props = defineProps({ section:String,token: {type:String, required:true} })
const emit = defineEmits(['expired'])
const scopes = {activity:'校园活动', all:'平台通用券', errand:'跑腿券', skill:'付费技能券', sale:'闲置交易券'}
const campuses = ref([])
const banners = ref([])
const records = ref([])
const order = ref('')
const busy = ref(false)
const error = ref('')
const notice = ref('')
const coupon=props.section==='coupon'
const covers={lake:'图书馆',hall:'教学楼',clock:'钟楼',delivery:'校园单车',garden:'湖畔花园'}
const images=import.meta.glob('../assets/*.jpg',{eager:true,import:'default'})
const asset=key=>images['../assets/'+(key||'lake')+'.jpg']
const active=ref(0),creating=ref(false),editing=ref(null)
const tiles=computed(()=>banners.value.filter(b=>!coupon||b.scope!=='activity'))
const current=computed(()=>tiles.value[active.value])
function display(b){
 if(!b.enabled)return '已下架'
 if(Date.parse(b.end)<=Date.now())return '已结束'
 if(Date.parse(b.start)>Date.now())return '待投放'
 return '已上架'
}
const totals=computed(()=>{
 const sum=key=>tiles.value.reduce((n,b)=>n+(b[key]||0),0)
 return [['当前投放',tiles.value.filter(b=>display(b)==='已上架').length,'coupon'],
  ['已领取',sum('claimed'),'download'],['已核销',sum('used'),'content'],['模拟补贴（元）',yuan(sum('subsidyFen')),'wallet']]
})
const initial = () => ({cover:'lake',title:'',body:'',reason:'',campus:'',scope:coupon?'errand':'activity',position:0,start:'',end:'',threshold:'0',value:'',quota:100,perUser:1})
const draft = ref(initial())
let previous = ''
let key = ''
const yuan = n => (n / 100).toFixed(2)
function fen(text) {
  if (!/^\d{1,12}(\.\d{1,2})?$/.test(text)) throw new Error('金额请填写非负数，最多两位小数')
  return Math.round(Number(text)*100)
}
function payload() {
  const {threshold,value, ...d} = draft.value
  if (!d.title.trim() || !d.body.trim() || !d.reason.trim()) throw new Error('请填写标题、详情和发布理由')
  if (new Date(d.start) >= new Date(d.end) || new Date(d.end) <= new Date()) throw new Error('请检查活动起止时间')
  d.start = new Date(d.start).toISOString()
  d.end = new Date(d.end).toISOString()
  if (d.scope === 'activity') return {...d,quota:0,perUser:0}
  if (d.perUser>d.quota || !fen(value)) throw new Error('面额必须大于零，每人限领数不能超过发放量')
  return {...d,valueFen:fen(value),thresholdFen:fen(threshold)}
}
function send(path,data) {
  const fingerprint = path+JSON.stringify(data)
  if (previous!==fingerprint) { key=crypto.randomUUID(); previous=fingerprint }
  return post(path,data,props.token,key)
}
async function reload(action='', item=null) {
  if (busy.value) return
  busy.value=true
  notice.value=error.value=''
  try {
    if (action==='publish') {
      const body=payload()
      if (!window.confirm('发布“'+body.title+'”？发行后的金额、范围和期限将保留。')) return
      await send('admin/banners',body)
      draft.value=initial()
      creating.value=false;notice.value='已发布'
      previous=''
    }
    if (item) {
      if (!item.reason.trim()) throw new Error('请填写变更理由')
      const enabled=action==='toggle'?!item.enabled:item.enabled
      await send('admin/banners/'+item.id,{cover:item.cover,version:item.version,position:item.position,enabled,reason:item.reason.trim()})
      editing.value=null;notice.value='轮播已更新'
      previous=''
    }
    if (action!=='history') {
      active.value=0
      const result=await post('admin/banners',null,props.token)
      campuses.value=result.campuses
      banners.value=result.items.map(b=>({...b,reason:''}))
      if (!draft.value.campus) draft.value.campus=campuses.value[0]?.code || ''
    }
    if (order.value && !/^[1-9]\d{0,18}$/.test(order.value)) throw new Error('请输入闲置、跑腿或技能订单编号')
    records.value=(await post('admin/subsidies'+(order.value?'?orderId='+order.value:''),null,props.token)).items
  } catch (e) {
    if (e.status===401) emit('expired')
    if (e.status===403) {banners.value=[];records.value=[]}
    error.value=({400:'请核对校区、时间、金额和限额',403:'没有活动运营权限',409:'记录有变化，请刷新后重试'})[e.status] || e.message
  } finally { busy.value=false }
}
onMounted(()=>reload())
</script>
<template>
  <div class="row page-title"><h1>{{coupon?'优惠券管理':'轮播图管理'}}</h1><div class="flex">
  <RecycleBin ref="bin" kind="campaign" :token="token" :disabled="busy" @expired="emit('expired')" @changed="reload()" />
  <button class="btn" :disabled="busy" @click="reload()"><Icon name="refresh"/>刷新活动</button>
  <button class="btn primary" :disabled="busy" @click="creating=true"><Icon name="plus"/>{{coupon?'新建优惠券':'新增轮播图'}}</button>
 </div></div>
 <p role="alert" v-if="error&&!creating&&!editing">{{error}}</p>
 <p role="status" v-if="notice">{{notice}}</p>
 <SummaryCards v-if="coupon&&!error" :items="totals"/>
 <div class="split editgrid" v-if="!coupon">
  <section class="card adlist">
   <div class="row section"><h3>首页轮播位</h3><span>按展示顺序排列 · {{tiles.length}} 张</span></div>
   <div class="adrow adhead"><span></span><span>图片预览</span><span>标题 / 类型</span><span>校区</span><span>状态</span><span>操作</span></div>
   <article v-for="(b,i) in tiles" :key="b.id" class="adrow" :class="{picked:active===i}">
    <span>{{b.position}}</span><button class="thumb" @click="active=i"><div class="creative mini"><img :src="asset(b.cover)" alt=""><div><b>{{b.title}}</b><p>{{scopes[b.scope]}}</p></div></div></button>
    <button class="cell" @click="active=i"><strong>{{b.title}}</strong><small>{{scopes[b.scope]}}</small></button>
    <div class="cell"><strong>{{campuses.find(c=>c.code===b.campus)?.name||b.campus}}</strong><small>{{at(b.end).split(' ')[0]}} 截止</small></div>
    <span class="badge" :class="display(b)==='已上架'?'green':'gray'">{{display(b)}}</span>
    <div><button class="link" @click="active=i;editing={...b,cover:b.cover||'lake',reason:''}">编辑</button><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove(b)" >删除</button></div>
   </article>
   <p class="empty" v-if="!tiles.length">{{busy?'加载中…':'暂无轮播，点击新增轮播图开始配置。'}}</p>
   <div class="adfoot"><Icon name="pin"/>仅在对应校区和有效期内展示。序号越小越靠前。</div>
  </section>
  <section class="card preview"><div class="row section"><h3>学生端预览</h3><span class="badge green">首页</span></div>
   <div class="phone">
    <div class="row os"><b>10:26</b><span>●●●　▰</span></div><div class="row phone-brand"><div class="brand"><img src="../assets/mark.png" alt="">同窗集</div><span><Icon name="pin" :size="14"/>{{campuses.find(c=>c.code===current?.campus)?.name||'选择校区'}}</span></div>
    <div class="msearch"><Icon name="search" :size="14"/> 搜索跑腿、技能服务</div>
    <div class="creative"><img :src="asset(current?.cover)" alt=""><div><b>{{current?.title||'校园活动'}}</b><p>{{!current?'暂无活动或优惠券':current.scope==='activity'?current.body:'满 '+yuan(current.thresholdFen)+' 减 '+yuan(current.valueFen)+' 元'}}</p><strong v-if="current">{{current.scope==='activity'?'查看活动':'领券'}} ↗</strong></div></div>
    <div class="dots"><button v-for="(b,i) in tiles" :key="b.id" :aria-label="b.title" :class="{active:i===active}" @click="active=i"></button></div>
    <div class="row mtitle">接单大厅 <b>＋ 发布</b></div><div class="mnav">全部　　 跑腿　　 技能　　　 筛选</div>
    <div class="row mfoot"><span>首页</span><span>圈子</span><span>消息</span><span>我的</span></div>
   </div>
   <div class="row previewfoot" v-if="tiles.length"><button class="btn" @click="active=(active+tiles.length-1)%tiles.length">上一张</button>{{active+1}} / {{tiles.length}}<button class="btn" @click="active=(active+1)%tiles.length">下一张</button></div>
  </section>
 </div>
 <section v-else class="card">
  <div class="hint">统计本次加载的 {{tiles.length}} 种优惠券，活动列表最多返回 100 条。模拟金额，仅供演示。每单自动抵扣一张最优惠的券，配送费不参与。下架停止展示和新领取，已领券保留至到期。</div>
  <div class="tablebox"><table><thead><tr><th>优惠券 / 门槛</th><th>适用范围</th><th>截止时间</th><th>已领 / 总量</th><th>已核销</th><th>平台补贴</th><th>状态</th><th>操作</th></tr></thead>
   <tbody><tr v-for="b in tiles" :key="b.id"><td class="wrap"><div class="cell"><strong>{{b.title}}</strong><small>满 {{yuan(b.thresholdFen)}} 减 {{yuan(b.valueFen)}} 元</small></div></td><td>{{scopes[b.scope]}}</td><td>{{at(b.end)}}</td><td>{{b.claimed}} / {{b.quota}}</td><td>{{b.used||0}}</td><td>¥{{yuan(b.subsidyFen||0)}}</td><td><span class="badge" :class="display(b)==='已上架'?'green':'gray'">{{display(b)}}</span></td><td><button class="link" @click="editing={...b,cover:b.cover||'lake',reason:''}">详情与管理</button><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove(b)" >删除</button></td></tr></tbody>
  </table></div>
  <p v-if="!tiles.length" class="empty">{{busy?'加载中…':'暂无优惠券'}}</p>
 </section>
 <Drawer v-if="creating" :busy="busy" :title="coupon?'新建优惠券':'新增轮播图'" @close="creating=false">
  <section class="module"><p role="alert" v-if="error">{{error}}</p>
  <div class="creative"><img :src="asset(draft.cover)" alt=""><div><b>{{draft.title||'轮播标题'}}</b><p>{{draft.scope==='activity'?draft.body:'满 '+draft.threshold+' 减 '+(draft.value||'0')+' 元'}}</p></div></div>
    <form @submit.prevent="reload('publish')">
      <fieldset :disabled="busy">
        <legend>活动信息 · 模拟金额，仅供演示</legend>
        <label>轮播封面<select v-model="draft.cover"><option v-for="(n,k) in covers" :value="k" :key="k">{{n}}</option></select></label>
        <label>轮播校区<select v-model="draft.campus" required><option v-for="c in campuses" :key="c.code" :value="c.code">{{c.name}}</option></select></label>
        <label>活动类型<select v-model="draft.scope"><option v-for="(v,k) in scopes" :disabled="coupon&&k==='activity'" :key="k" :value="k">{{v}}</option></select></label>
        <label>轮播标题<input v-model.trim="draft.title" maxlength="60" required></label>
        <label>展示顺序<input type="number" v-model.number="draft.position" min="0" max="9999" required></label>
        <label>开始时间<input v-model="draft.start" type="datetime-local" required></label>
        <label>结束时间<input v-model="draft.end" type="datetime-local" required></label>
        <template v-if="draft.scope!=='activity'">
          <label>面额（元）<input v-model.trim="draft.value" inputmode="decimal" required></label>
          <label>门槛（元）<input v-model.trim="draft.threshold" inputmode="decimal" required></label>
          <label>发放量<input v-model.number="draft.quota" type="number" min="1" required></label>
          <label>每人限领<input v-model.number="draft.perUser" type="number" min="1" required></label>
        </template>
        <label class="wide">活动详情<textarea v-model.trim="draft.body" maxlength="1000" required></textarea></label>
        <label>发布理由<input v-model.trim="draft.reason" maxlength="500" required></label>
        <button :disabled="!draft.campus">发布轮播</button>
      </fieldset>
    </form>
  </section>
 </Drawer>
 <Drawer v-if="editing" title="编辑轮播图" :busy="busy" @close="editing=null">
  <section class="module">
   <p v-if="error" role="alert">{{error}}</p>
   <div class="creative"><img :src="asset(editing.cover)" alt=""><div><b>{{editing.title}}</b><p>{{scopes[editing.scope]}}</p></div></div>
   <h3>{{editing.title}} · {{display(editing)}}</h3>
   <p>{{editing.body}}</p><p>{{at(editing.start)}} 至 {{at(editing.end)}}</p>
   <p v-if="editing.scope!=='activity'">满 {{yuan(editing.thresholdFen)}} 减 {{yuan(editing.valueFen)}} 元，每人限 {{editing.perUser}} 张。模拟金额，仅供演示。</p>
   <label>轮播封面<select v-model="editing.cover"><option v-for="(n,k) in covers" :value="k" :key="k">{{n}}</option></select></label>
   <label>顺序<input type="number" min="0" max="9999" v-model.number="editing.position"></label>
   <label>变更理由<input v-model.trim="editing.reason" maxlength="500"></label>
   <div class="hint">可更换封面、调整顺序和上下架。已发行的优惠条款保持不变。</div>
  </section>
  <template #footer>
   <button class="btn" :disabled="busy||!editing.reason" @click="reload('toggle',editing)">{{editing.enabled?'下架轮播':'上架轮播'}}</button>
   <button class="btn primary" :disabled="busy||!editing.reason" @click="reload('sort',editing)">保存更改</button>
  </template>
 </Drawer>
 <section class="card module">
    <h2>领券与补贴记录</h2>
    <form class="row" @submit.prevent="reload('history')">
      <label>订单编号<input v-model.trim="order" placeholder="留空查看最近 100 条"></label>
      <button :disabled="busy">查询记录</button>
    </form>
    <p v-if="!busy && !records.length">暂无记录</p>
    <article v-for="r in records" :key="r.couponId+'-'+r.orderId+'-'+r.reversal">
      活动 #{{r.campaignId}} · 券 #{{r.couponId}} · 领取于 {{new Date(r.claimedAt).toLocaleString()}}
      <p v-if="r.orderId">订单 #{{r.orderId}} · {{r.reversal?'撤销补贴':'核销并补贴'}} {{yuan(r.amountFen)}} 元 · {{new Date(r.createdAt).toLocaleString()}}</p>
    </article>
  </section>
</template>
<style scoped>
fieldset{border:0;padding:0;display:grid;gap:15px;grid-template-columns:1fr 1fr;min-width:0}
fieldset>*{min-width:0}
.wide,legend{grid-column:1/-1}
.creative{max-width:390px;margin:auto}
.creative div{max-width:75%}
.creative b,.creative p,.adrow strong,.adrow small{max-width:100%;white-space:nowrap;display:block;text-overflow:ellipsis;overflow:hidden}
.adrow{grid-template-columns:24px 22% minmax(0,1.2fr) 1fr 72px 80px}
.adrow .cell{min-width:0;max-width:100%}
.adrow .cell small{font-size:12px}
.row form{flex-wrap:wrap}
</style>

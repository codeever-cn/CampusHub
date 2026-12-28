<script setup>
import {ref,onMounted,computed} from 'vue'
import {useRequest} from '../query.js'
import {at} from '../console.js'
import Drawer from '../Drawer.vue'
const props=defineProps({token:String,section:String,session:Object})
const emit=defineEmits(['expired'])
const {busy,get,send,error,notice,run}=useRequest(props,emit)
const types={errand:'跑腿任务',skill:'技能服务',item:'闲置物品',talk:'校园墙'}
const defaults={
 errand:{take:'代取',buy:'代买',other:'其他',title:'填写跑腿标题',pickup:'取件位置',destination:'送达位置',details:'交接说明',minutes:'接单有效期',price:'跑腿报酬'},
 skill:{title:'服务名称',content:'服务内容、交付标准与范围',price:'每次价格（元）',start:'开始 YYYY-MM-DD HH:mm',end:'结束 YYYY-MM-DD HH:mm'},
 item:{title:'例如 高等数学教材',condition:'例如 九成新，有少量笔记',price:'0.00',body:'说明物品情况、瑕疵和配件'},
 talk:{body:'分享校园生活中的一件事…'}
}
const hints={errand:'请注明物品大小，便于接单同学安排时间',skill:'请明确服务范围、交付标准与时段',item:'请如实描述物品成色和瑕疵',talk:'请尊重他人隐私，文明交流'}
const names={take:'代取分类',buy:'代买分类',other:'其他分类',title:'标题',pickup:'取件位置',destination:'送达位置',details:'交接说明',minutes:'接单有效期',price:'金额',condition:'商品成色',content:'服务内容',start:'起始时间',end:'截止时间',body:'正文'}
const kind=ref('errand'),versions=ref([]),form=ref(null),history=ref(false),confirming=ref(false)
const current=computed(()=>versions.value.filter(v=>v.kind===kind.value))
const isLabel=k=>kind.value==='errand'&&k!=='title'
const limit=k=>isLabel(k)?(k in {take:1,buy:1,other:1}?5:9):40
function restore(copy=current.value[0]){
 form.value={kind:kind.value,version:current.value[0]?.version||0,hint:copy?.hint||hints[kind.value],labels:{...defaults[kind.value],...copy?.labels},reason:''}
 history.value=false
}
function select(k){
 kind.value=k
 restore()
 const raw=sessionStorage.getItem('publish-'+props.session.adminId+'-'+k)
 if(raw){
  const draft=JSON.parse(raw)
  if(draft.version===form.value.version)form.value=draft
 }
}
function stash(){
 sessionStorage.setItem('publish-'+props.session.adminId+'-'+kind.value,JSON.stringify(form.value))
 notice.value='草稿已保存在当前标签页'
}
async function fetchAll(){
 const {items}=await get('publish')
 versions.value=items
 select(kind.value)
}
function load(){run(fetchAll)}
const removing=ref(false),reason=ref('')
function clearDraft(){
 sessionStorage.removeItem('publish-'+props.session.adminId+'-'+kind.value)
 restore()
 notice.value='已清除当前页面草稿'
}
function clearPublished(){
 if(!reason.value.trim()||busy.value)return
 run(async()=>{
  await send('publish/reset',{kind:kind.value,version:form.value.version,reason:reason.value.trim()})
  removing.value=false
  sessionStorage.removeItem('publish-'+props.session.adminId+'-'+kind.value)
  notice.value='已恢复默认配置。历史版本仍可载入编辑。'
  await fetchAll()
 })
}
function publish(){
 if(!form.value.reason.trim())return
 run(async()=>{
  await send('publish',form.value)
  confirming.value=false
  sessionStorage.removeItem('publish-'+props.session.adminId+'-'+kind.value)
  notice.value='已发布。学生下次打开发布页时读取新版本。'
  await fetchAll()
 })
}
onMounted(load)
</script>
<template>
 <div class="row page-title"><h1>发布页配置</h1><div class="flex">
  <button class="btn danger" v-if="current[0]?.hint" :disabled="!form||busy" @click="reason=error='';removing=true">删除配置</button>
  <button class="btn" @click="history=true" :disabled="!form||busy"><Icon name="logs"/>版本记录</button>
  <button class="btn" @click="stash" :disabled="!form||busy">保存草稿</button>
  <button class="btn primary" form="publishCopy" :disabled="!form||busy"><Icon name="upload"/>预览发布</button>
 </div></div>
 <p role="alert" v-if="error&&!confirming&&!removing">{{error}}　<button class="link" @click="load">重新加载</button></p>
 <p role="status" v-if="notice">{{notice}}</p>
 <div v-if="!form&&busy" class="loading">读取页面配置…</div>
 <div class="split editgrid" v-if="form">
  <form class="card pub" id="publishCopy" @submit.prevent="confirming=true">
   <div class="tabs"><button type="button" v-for="(n,k) in types" :key="k" :class="{on:k===kind}" @click="select(k)">{{n}}</button></div>
   <div class="row section"><h3>表单字段</h3><span>当前版本 V{{form.version}}　·　切换前请保存草稿</span><button class="link trash-link" type="button" :disabled="busy" @click="clearDraft">清除草稿</button></div>
   <table class="dense"><thead><tr><th>顺序</th><th>发布字段</th><th>展示方式</th><th>名称或提示</th></tr></thead>
    <tbody><tr v-for="(v,k,i) in form.labels" :key="k"><td>0{{i+1}}</td><td>{{names[k]}}</td><td>{{isLabel(k)?'标签':'输入提示'}}</td>
     <td><input :aria-label="names[k]" v-model.trim="form.labels[k]" required :maxlength="limit(k)"></td></tr></tbody></table>
   <label class="labeltext" for="publishHint"><strong>发布提示</strong><small>同步预览</small></label>
   <input id="publishHint" class="helptext" maxlength="80" required v-model.trim="form.hint">
   <div class="pubfoot"><Icon name="roles"/>调整文字不会改变业务分类、必填规则、价格校验与隐私限制。</div>
  </form>
  <section class="card preview"><div class="row section"><h3>实时预览</h3><span class="badge green">学生端</span></div>
   <div class="phone">
    <div class="row os"><b>10:26</b><span>●●●　▰</span></div>
    <div class="mtitle navtitle"><Icon name="left"/>发布{{types[kind]}}</div>
    <div class="mnav categories" v-if="kind==='errand'"><span v-for="k in ['take','buy','other']" :key="k">{{form.labels[k]}}</span></div>
    <h3 class="demo-title">{{form.labels.title||'分享动态'}}</h3>
    <p id="mobileHelp">{{form.hint}}</p>
    <div v-for="k in Object.keys(form.labels).filter(k=>!['take','buy','other','title','price'].includes(k))" :key="k" class="row mobilefield">
     <strong>{{isLabel(k)?form.labels[k]:names[k]}}</strong><span>{{isLabel(k)?({details:'仅双方可见',minutes:'60 分钟'})[k]||'选择楼栋':form.labels[k]}} ›</span>
    </div>
    <div class="reward" v-if="form.labels.price">{{isLabel('price')?form.labels.price:'模拟金额（元）'}}<strong>¥ 0.00</strong><span class="sim">模拟金额，仅供演示</span></div>
    <div class="mobilebtn">{{kind==='errand'?'下一步，确认订单':'发布'}}</div><div class="bar"></div>
   </div>
   <p class="muted center">预览 · {{types[kind]}}</p>
  </section>
 </div>
 <Drawer v-if="removing" title="删除发布页配置" :busy="busy" @close="removing=false">
  <h3>{{types[kind]}} · V{{form.version}}</h3>
  <p class="hint">删除后，学生下次打开该页面时使用默认文案。当前草稿一并清除，历史版本保留。</p>
  <label class="field">删除理由<textarea maxlength="200" v-model.trim="reason" :disabled="busy"></textarea></label>
  <p role="alert" v-if="error">{{error}}</p>
  <template #footer><button class="btn" :disabled="busy" @click="removing=false">取消</button><button class="btn danger" :disabled="busy||!reason.trim()" @click="clearPublished">确认删除</button></template>
 </Drawer>
 <Drawer v-if="history" title="版本记录" @close="history=false">
  <div class="empty" v-if="!current.length">尚未发布自定义版本</div>
  <div class="pairs" v-for="v in current" :key="v.version"><div class="row">V{{v.version}} {{v.hint?'':'默认配置'}} · {{at(v.createdAt)}}<button class="link" @click="restore(v)">载入编辑</button></div><p>{{v.reason}}</p></div>
 </Drawer>
 <Drawer v-if="confirming" title="发布确认" :busy="busy" @close="confirming=false">
  <div class="hint">当前页面 · {{types[kind]}}　 / 　V{{form.version+1}}</div>
  <div class="pairs"><div class="row" v-for="(value,k) in form.labels" :key="k">{{names[k]}}<strong>{{value}}</strong></div></div>
  <p class="wrap">{{form.hint}}</p><br>
  <label class="field">发布理由<textarea v-model="form.reason" maxlength="200"></textarea></label>
  <p v-if="error" role="alert">{{error}}</p>
  <template #footer><button class="btn primary" :disabled="busy||!form.reason.trim()" @click="publish">确认发布</button></template>
 </Drawer>
</template>
<style scoped>
td input{width:100%}.phone .demo-title{overflow-wrap:anywhere;max-height:45px;overflow:hidden}
.phone .categories{justify-content:space-around;gap:6px;font-size:13px}
</style>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import Drawer from '../Drawer.vue'
import { post } from '../roster.js'
import { at } from '../console.js'

const props = defineProps({ token:String, row:Object, editing:Boolean, creating:Boolean, action:String })
const emit = defineEmits(['saved','close','denied'])
const path = props.creating?'admin/roster':'admin/roster/' + props.row.rosterId + (props.action?'/status':'')
const editing = ref(props.editing||props.creating)
const title=computed(()=>props.creating?'新增学生':props.action==='delete'?'删除学生名册':props.action==='restore'?'恢复学生名册':editing.value?'编辑学生资料':'账号详情')
const current = ref(null)
const form = ref({})
const busy = ref(false)
const error = ref('')
const stale = ref(false)
const revealed = ref('')
const reading = ref(false)
const readError = ref('')
let readSequence = 0
let hideTimer
function hideDocument(){
  readSequence++
  clearTimeout(hideTimer)
  revealed.value=''
  reading.value=false
  readError.value=''
}
async function revealDocument(){
  if(reading.value||busy.value||stale.value||!current.value?.maskedIdNumber)return
  const seq=++readSequence
  reading.value=true
  readError.value=''
  try{
    const data=await post(path+'/document',{version:current.value.version},props.token)
    if(seq!==readSequence||document.hidden)return
    revealed.value=data.idNumber
    hideTimer=setTimeout(hideDocument,30000)
  }catch(e){
    if(seq!==readSequence)return
    if([401,403,404].includes(e.status))emit('denied',e)
    else if(e.status===409){
      stale.value=true
      error.value='资料已更新，请重新加载后再查看。'
    }else readError.value='读取失败，请重试。'
  }finally{
    if(seq===readSequence)reading.value=false
  }
}
const fields = [
  ['enrollmentYear','入学年份',4,'[1-9][0-9]{3}','四位年份'],
  ['number','学号',32,'[a-zA-Z0-9_\\-]{1,32}','字母、数字、下划线或短横线'],
  ['name','姓名',64],
  ['gender','性别'],
  ['idNumber','身份证号',18,'[0-9]{17}[0-9Xx]','留空保留原证件号'],
  ['phone','电话号码',13,'1[3-9][0-9]{9}|0[0-9]{2,3}-?[0-9]{7,8}','手机或含区号的座机'],
  ['department','院系',64],
  ['className','班级',64]
]
const identityChanged = computed(() => current.value?.verified && (
  form.value.name!==current.value.name || form.value.number!==current.value.number || !!form.value.idNumber
))
const detailFields=fields.filter(([key])=>key!=='idNumber')
watch(editing,hideDocument)
watch(()=>form.value.idNumber,hideDocument)
let requestKey = ''
watch(form, () => { requestKey='' }, {deep:true,flush:'sync'})
async function load(){
  if(busy.value)return
  if(props.action){
    form.value={action:props.action,version:props.row.rosterVersion,reason:''}
    return
  }
  if(props.creating){
    current.value={}
    form.value={gender:'',reason:''}
    return
  }
  hideDocument()
  busy.value=true
  error.value=''
  stale.value=false
  current.value=null
  form.value={}
  try{
    const {verified,maskedIdNumber,...record}=await post(path,null,props.token)
    current.value={...record,verified,maskedIdNumber}
    form.value={...record,idNumber:'',reason:''}
  }catch(e){
    if([401,403,404].includes(e.status))emit('denied',e)
    else error.value=e.message
  }finally{busy.value=false}
}
async function save(){
  if(busy.value||stale.value||!form.value.reason.trim())return
  hideDocument()
  if(identityChanged.value && !window.confirm('姓名、学号或身份证号变更后，学生将退出登录，需用新资料和原密码重新核验。确认保存？'))return
  busy.value=true
  error.value=''
  try{
    requestKey ||= crypto.randomUUID().replaceAll('-','')
    const result=await post(path,form.value,props.token,requestKey)
    emit('saved',result)
  }catch(e){
    if([401,403,404].includes(e.status))emit('denied',e)
    else if(e.code==='roster_conflict')error.value='学号或证件号已被使用。请核对现有名册，已删除的记录可由校级管理员恢复。'
    else if(e.status===409){
      stale.value=true
      error.value=props.action?'记录已更新或已绑定账号，请关闭后刷新列表。':'资料已更新，请重新加载后再修改。'
    }else error.value=e.status===400?'请检查八项资料的格式和修改理由。':e.message
  }finally{busy.value=false}
}
onMounted(()=>{
  window.addEventListener('blur',hideDocument)
  document.addEventListener('visibilitychange',hideDocument)
  load()
})
onBeforeUnmount(()=>{
  hideDocument()
  window.removeEventListener('blur',hideDocument)
  document.removeEventListener('visibilitychange',hideDocument)
})
</script>

<template>
  <Drawer :title="title" :busy="busy" @close="emit('close')">
    <p v-if="error" role="alert">{{error}}</p>
    <form v-if="action" id="student-record" @submit.prevent="save">
      <h3>{{row.name||'待补录'}} · {{row.masked}}</h3>
      <p class="note" :class="{warn:action==='delete'}">{{action==='delete'?'移入回收站后，学生无法注册。原学号和证件号保留，可通过恢复重新开放核验。':'恢复后学生可以使用原名册资料注册核验。'}}</p>
      <label class="field">操作原因<textarea v-model.trim="form.reason" :disabled="busy||stale" required maxlength="200" rows="3" placeholder="请说明原因，勿填写个人敏感信息"></textarea></label>
    </form>
    <p v-else-if="!current&&busy">正在读取学生资料…</p>
    <button v-if="!action&&(!current||stale)&&!busy" class="btn" @click="load">重新加载</button>
    <template v-if="current&&!action">
      <div class="row heading">
        <h3>{{row?.id?'学生账号 #'+row.id:'新生名册'}}</h3>
        <span class="badge" :class="current.verified?'green':'amber'">{{current.verified?'已认证':'待核验'}}</span>
      </div>
      <div v-if="!creating" class="document">
        <div class="row">
          <span>{{editing?'当前身份证号':'身份证号'}}</span>
          <button v-if="current.maskedIdNumber" type="button" class="link" :disabled="busy||reading||stale"
            @click="revealed?hideDocument():revealDocument()">
            {{reading?'读取中…':revealed?'隐藏号码':'查看完整号码'}}
          </button>
        </div>
        <strong>{{revealed||current.maskedIdNumber||'尚未补录'}}</strong>
        <small v-if="readError" role="alert">{{readError}}</small>
        <small v-else-if="current.maskedIdNumber">{{revealed?'30 秒后或离开窗口时自动隐藏':'查看完整号码会记入操作日志'}}</small>
        <small v-else>旧名册未保存可查看的号码，请在编辑时补录。</small>
      </div>
      <form v-if="editing" id="student-record" autocomplete="off" @submit.prevent="save">
        <fieldset class="fields" :disabled="busy||stale">
          <label v-for="[key,title,max,pattern,hint] in fields" :key="key">
            {{key==='idNumber'&&!creating?'新身份证号':title}}
            <select v-if="key==='gender'" v-model="form.gender" required>
              <option disabled value="">请选择</option><option>男</option><option>女</option>
            </select>
            <input v-else v-model.trim="form[key]" :aria-label="title" :type="key==='idNumber'?'password':'text'"
              :autocomplete="key==='idNumber'?'new-password':'off'" :maxlength="max" :pattern="pattern"
              :placeholder="key==='idNumber'&&!current.name?'请输入 18 位身份证号':hint"
              :required="key!=='idNumber'||!current.name" :title="key==='idNumber'&&!current.name?'18 位身份证号，末位可为 X':hint"/>
          </label>
          <label class="wide">{{creating?'新增理由':'修改理由'}}
            <textarea v-model.trim="form.reason" rows="2" maxlength="200" required placeholder="请说明原因，勿填写学号、证件号或电话"></textarea>
          </label>
        </fieldset>
        <p class="note" :class="{warn:identityChanged}">{{current.verified?'更改姓名、学号或身份证号会注销当前登录。学生需使用新资料和原密码完成旧账号核验。':'学生须使用更新后的资料核验。'}}{{current.name?'不更换证件时请留空新身份证号。':''}}</p>
      </form>
      <div v-else class="pairs">
        <div v-for="[key,title] in detailFields" :key="key" class="row">
          <span>{{title}}</span><strong>{{current[key]||'待补录'}}</strong>
        </div>
        <template v-if="row.id">
          <h3 class="section">账号信息</h3>
          <div class="row"><span>昵称</span>{{row.nickname||'—'}}</div>
          <div class="row"><span>常用校区</span>{{row.campus||'—'}}</div>
          <div class="row"><span>限制至</span>{{row.restricted?at(row.until):'未限制'}}</div>
          <div class="row"><span>最近限制操作</span>{{at(row.changedAt)}}</div>
          <div class="row"><span>上次操作理由</span>{{row.reason||'—'}}</div>
        </template>
      </div>
    </template>
    <template #footer>
      <button type="button" class="btn" :disabled="busy" @click="emit('close')">返回</button>
      <button v-if="action" form="student-record" class="btn" :class="action==='delete'?'danger':'primary'" :disabled="busy||stale||!form.reason">{{busy?'处理中…':action==='delete'?'确认删除':'确认恢复'}}</button>
      <button v-else-if="editing&&current" form="student-record" class="btn primary" :disabled="busy||stale||!form.reason">{{busy?'保存中…':creating?'确认新增':'保存修改'}}</button>
      <button v-else-if="current" class="btn primary" @click="editing=true">编辑资料</button>
    </template>
  </Drawer>
</template>

<style scoped>
.heading{margin-bottom:20px}
.document{display:grid;gap:8px;background:#f5faf7;border:1px solid #d9ebe2;border-radius:10px;margin-bottom:20px;padding:14px 16px}
.document strong{letter-spacing:1px;font-size:18px;font-variant-numeric:tabular-nums;overflow-wrap:anywhere}
.document small:not([role]){color:#587167}
.fields{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:18px 14px;border:none;margin:0;padding:0}
.fields label{display:grid;gap:7px;min-width:0}
.fields :is(input,select,textarea){width:100%;min-width:0}
.wide{grid-column:1/-1}
.note{margin-top:16px;padding:13px 16px;border-radius:8px;background:var(--mint);line-height:1.8;color:var(--deep)}
.warn{background:#fff5e2;color:#91550d}
.pairs strong{overflow-wrap:anywhere;max-width:72%}
@media(max-width:500px){.fields{grid-template-columns:1fr}}
</style>

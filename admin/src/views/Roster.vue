<script setup>
import RecycleBin from '../RecycleBin.vue'
import {at} from '../console.js'
import { ref,onMounted } from 'vue'
import { errorText, post, readRoster } from '../roster.js'
import { maxStudents, maxRosterMB, rosterHeader } from '../rosterLimits.js'
const bin=ref(null)
const props = defineProps({ token: String, canRestrict: Boolean })
const emit = defineEmits(['expired'])
const input = ref(null)
const checked = ref(null)
const batch = ref('')
const message = ref('')
const error = ref('')
const busy = ref(false)
const downloading = ref(false)
const downloadError = ref('')
const selected = ref(false)
const step=ref(0),batches=ref([]),historyError=ref(''),issues=ref([])
async function history(){
 historyError.value=''
 try{batches.value=(await post('admin/roster/imports',null,props.token)).items}
 catch(e){if(e.status===401)emit('expired');batches.value=[];historyError.value='批次记录加载失败'}
}
function afterRecycle(){
  batch.value=message.value=''
  if(step.value===3)step.value=0
  history()
}
onMounted(history)
async function saveExcel(type, report=false) {
  if (downloading.value || busy.value) return
  downloading.value=true
  downloadError.value=''
  try {
    const {downloadExcel}=await import('../rosterExcel.js')
    downloadExcel(type, report ? issues.value : null)
  } catch {
    downloadError.value='Excel 文件生成失败，请重试'
  } finally { downloading.value=false }
}
let csv = ''
function reset() {
  checked.value = null
  message.value = error.value = downloadError.value = csv = ''
  selected.value = !!input.value.files.length
  issues.value=[]
  step.value=selected.value?1:0
}
async function submit(preview) {
  if (busy.value || (!preview && !checked.value)) return
  busy.value = true
  error.value = message.value = ''
  issues.value=[]
  try {
    if (preview) csv = await readRoster(input.value.files[0])
    const result = await post('admin/roster/imports', {csv, preview}, props.token)
    if (preview && !result.batchId) {
      checked.value = result.count
      step.value=2
    } else {
      input.value.value = ''
      reset()
      step.value=3
      batch.value=result.batchId
      await history()
      message.value = '批次 #' + result.batchId + ' 已入库，共 ' + result.count + ' 人。重复提交不会新增记录。'
    }
  } catch (e) {
    checked.value = null
    csv = ''
    step.value=1
    issues.value=(e.issues || (e.line?[e]:[])).map(r=>[r.line,errorText({code:r.code})])
    error.value = e.status===409&&!e.issues?.length?'该批次可能已删除，请先检查批次回收站。':e.message
    if (e.status === 401) emit('expired')
  } finally { busy.value = false }
}
</script>

<template>
 <div class="row page-title">
  <h1>新生账号导入</h1>
  <div class="flex">
   <button class="btn" v-for="type in ['xlsx','xls']" :key="type" :disabled="downloading||busy" @click="saveExcel(type)">
    <Icon name="download"/>下载 {{type.toUpperCase()}} 模板
   </button>
  </div>
 </div>
 <p v-if="downloadError" role="alert">{{downloadError}}</p>
 <section class="card roster">
  <div class="steps"><template v-for="(n,i) in ['上传名册','预检数据','确认导入','导入结果']" :key="n">
   <i v-if="i"></i><span :class="{done:step>=i}"><b><Icon v-if="step>i" name="check" :size="16"/><template v-else>{{i+1}}</template></b>{{n}}</span>
  </template></div>
  <div class="file row"><span class="chip green"><Icon name="import"/></span>
   <label class="cell"><strong>选择 Excel 名册</strong><input ref="input" type="file" accept=".xlsx,.xls" :disabled="busy||downloading" @change="reset"></label>
   <span class="muted">.xlsx 或 .xls　·　不超过 {{maxRosterMB}} MB</span>
  </div>
  <div class="row verify"><h3>预检结果</h3><span v-if="checked">通过 <b>{{checked}}</b> 人</span></div>
  <p v-if="error" role="alert">{{error}}</p><p v-else-if="message" role="status">{{message}}</p>
  <p role="status" v-else-if="checked">预检通过，共 {{checked}} 人。确认后写入本校名册。</p>
  <p v-else class="muted">{{selected?'名册已选择，请预检后再导入。':'请上传校方名册，学生注册时仍需核验本人身份。'}}</p>
  <a v-if="step===3&&canRestrict" class="btn" :href="'#users?batch='+batch">查看导入账号</a>
  <div v-if="issues.length" class="tablebox issues">
   <table class="dense"><thead><tr><th>文件行号</th><th>待修正问题（{{issues.length}} 条）</th><th>处理方式</th></tr></thead>
    <tbody><tr v-for="[line,info] in issues" :key="line"><td>{{line}}</td><td>{{info}}</td><td>更正后重新上传</td></tr></tbody>
   </table>
  </div>
  <div class="row foot"><span class="flex"><Icon name="lock"/>仅授权管理员可导入，已绑定的账号不会被覆盖。</span>
   <div class="flex"><button v-if="issues.length" class="btn" :disabled="busy||downloading" @click="saveExcel('xlsx',true)">下载错误清单</button>
   <button class="btn primary" :disabled="busy||downloading||!selected" @click="submit(!checked)">{{busy?'处理中…':checked?'确认导入':'预检文件'}}</button></div>
  </div>
 </section>
 <div class="split rosterbottom">
  <section class="card"><div class="row section"><h3>近期导入记录</h3><RecycleBin ref="bin" kind="batch" :token="token" :disabled="busy" @expired="emit('expired')" @changed="afterRecycle" label="批次回收站"/><button class="link" :disabled="busy" @click="history">刷新</button></div>
   <div class="tablebox"><table class="dense"><thead><tr><th>批次编号</th><th>记录数</th><th>操作人</th><th>导入时间</th><th>状态</th><th>操作</th></tr></thead>
    <tbody><tr v-for="row in batches" :key="row.id"><td><a v-if="canRestrict" class="link" :href="'#users?batch='+row.id">#{{row.id}} 查看</a><span v-else>#{{row.id}}</span></td><td>{{row.rowCount}} 人</td><td>管理员 #{{row.operatorId}}</td><td>{{at(row.createdAt)}}</td><td><span class="badge green">已导入</span></td><td><button class="link trash-link" type="button" :disabled="busy" @click="bin.remove({id:row.id,title:row.rowCount+' 人'})" >删除</button></td></tr></tbody></table></div>
   <p v-if="!batches.length" class="empty">{{historyError||'暂无导入记录'}}</p>
  </section>
  <section class="card"><h3>名册填写要求</h3><div class="notes"><p>仅读取首个工作表，第一行依次为{{rosterHeader.join('、')}}。</p><p>学号、身份证号及电话号码请按文本粘贴，保留前导零和完整的 18 位证件号。</p><p>入学年份填四位数字，性别填男或女。每批最多 {{maxStudents.toLocaleString('zh-CN')}} 人，演示时请使用虚构信息。</p><p>导入后，学生可使用姓名、学号和身份证号核验并设置登录密码。</p></div></section>
 </div>
</template>
<style scoped>
.issues{max-height:260px;margin-top:12px}.issues thead{position:sticky;top:0;background:white}
</style>

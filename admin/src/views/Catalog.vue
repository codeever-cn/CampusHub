<script setup>
import { computed, onMounted, ref } from 'vue'
import { post } from '../roster.js'
import Drawer from '../Drawer.vue'
import { at } from '../console.js'

const props = defineProps({ token: { type:String, required:true },manageCampuses:Boolean,canDelete:Boolean })
const emit = defineEmits(['expired'])
const data = ref({ items:[], campuses:[], history:[] })
const kind = ref(props.manageCampuses?'campus':'word')
const query = ref('')
const draft = ref(null)
const busy = ref(false)
const error = ref('')
const notice = ref('')
const labels = { word:'聊天过滤词', building:'楼栋', tag:'技能标签' }
const actionName=ref('')
const deleting=computed(()=>draft.value!=null&&actionName.value==='删除')
const deleteHelp={
  word:'删除后，这条规则将停止拦截新消息。已发送的消息不会改变。',
  building:'删除后，学生不能再选择该楼栋。已关联的订单、技能卡、闲置商品和个人资料会保留原楼栋名称。',
  tag:'删除后，学生不能再选择该标签。已关联的技能卡、预约记录和个人资料会保留原标签。'
}
const campuses=computed(()=>data.value.items.filter(i=>i.kind==='campus'))
const counts=computed(()=>{
  const byCode=new Map()
  for(const item of data.value.items){
    if(item.kind==='building'&&item.enabled)byCode.set(item.campus,(byCode.get(item.campus)||0)+1)
  }
  return byCode
})
function editCampus(item,action){
  if(busy.value)return
  edit(item,action)
  if(action==='编辑')draft.value.enabled=item.enabled
}
function closeDraft(){
  draft.value=null
  error.value=''
}
const shown = computed(() => data.value.items.filter(i =>
  i.kind === kind.value && [i.name,i.area,i.code,i.campus].some(v => v.includes(query.value.trim()))))

function edit(item,action='') {
  if(busy.value)return
  actionName.value=action
  error.value = notice.value = ''
  draft.value = item ? { ...item, enabled: !item.enabled, reason:'' } :
    { kind:kind.value, version:0, enabled:true, name:'', code:'', campus:'', area:'', reason:'' }
}

let previous = ''
let key = ''
async function load(save = false) {
  if (busy.value) return
  busy.value = true
  notice.value = error.value = ''
  try {
    if (save) {
      const d = draft.value
      const payload = {kind:d.kind, version:d.version, enabled:d.enabled, reason:d.reason.trim()}
      if (d.kind === 'building'||d.kind==='campus') payload.code = d.code
      if (!d.version || d.kind !== 'building') payload.name = d.name.trim()
      if (!d.version && d.kind === 'building') Object.assign(payload,{campus:d.campus, area:d.area.trim()})
      let path='admin/catalog', body=payload
      if(deleting.value){
        path=props.manageCampuses?'admin/campuses/'+encodeURIComponent(d.code)+'/delete':'admin/catalog/delete'
        body={version:d.version,reason:payload.reason}
        if(!props.manageCampuses)Object.assign(body,{kind:d.kind,target:d.kind==='building'?d.code:d.name})
      }
      const fingerprint = path+JSON.stringify(body)
      if (previous !== fingerprint) {
        previous = fingerprint
        key = crypto.randomUUID().replaceAll('-','')
      }
      await post(path,body,props.token,key)
      previous = ''
      if(deleting.value){
        notice.value=(props.manageCampuses?'校区':labels[d.kind])+'已删除'
        data.value.items=data.value.items.filter(item=>item.kind!==d.kind||(item.code||item.name)!==(d.code||d.name))
      }else notice.value='变更已保存'
      draft.value = null
      query.value = ''
    }
    data.value = await post('admin/catalog',null,props.token)
  } catch (e) {
    if (e.status === 401) emit('expired')
    if (e.status === 403) {
      data.value = {items:[],campuses:[],history:[]}
      draft.value = null
    }
    error.value = e.code==='campus_in_use'?'校区仍关联楼栋、闲置商品或活动，无法删除。需要暂停使用时请选择停用。':
      ({400:'请检查输入内容和校区是否有效',403:'没有此项操作权限',404:props.manageCampuses?'校区已不存在，请刷新列表。':'条目已不存在，请刷新列表。',409:props.manageCampuses?'校区名称或编码重复，或资料已更新，请刷新核对。':kind.value==='building'&&!draft.value?.version?'楼栋编码已使用或关联历史记录，请使用其他编码。':'条目重复或版本已变更，请刷新核对。'})[e.status] || e.message
  } finally { busy.value = false }
}
onMounted(() => load())
</script>
<template>
  <template v-if="manageCampuses">
    <div class="row page-title">
      <h1>校区管理</h1>
      <button class="btn primary" :disabled="busy" @click="editCampus(null,'新增')"><Icon name="plus"/>新增校区</button>
    </div>
    <section class="card module campus-table">
      <div class="row">
        <h3>校区列表 <small class="muted">已启用 {{data.campuses.length}} / {{campuses.length}}</small></h3>
        <div class="flex">
          <input type="search" v-model.trim="query" placeholder="搜索校区名称或编码" aria-label="搜索校区">
          <button class="btn" :disabled="busy" @click="load()">刷新</button>
        </div>
      </div>
      <p class="muted">学生首页仅显示已启用的校区。新增校区后，可在<a class="inline" href="#campus">基础数据</a>中添加楼栋。</p>
      <p v-if="error&&!draft" role="alert">{{error}}</p>
      <p v-if="notice" role="status">{{notice}}</p>
      <p v-if="busy&&!draft">正在加载校区…</p>
      <div class="tablebox">
        <table>
          <thead><tr><th>校区名称</th><th>校区编码</th><th>已启用楼栋</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            <tr v-for="item in shown" :key="item.code">
              <td><div class="flex"><span class="chip green"><Icon name="campuses"/></span><strong class="campus-label">{{item.name}}</strong></div></td>
              <td>{{item.code}}</td><td>{{counts.get(item.code)||0}}</td>
              <td><span class="badge" :class="item.enabled?'green':'gray'">{{item.enabled?'已启用':'已停用'}}</span></td>
              <td><div class="actions">
                <button class="link" :disabled="busy" @click="editCampus(item,'编辑')">编辑</button>
                <button class="link" :disabled="busy" @click="editCampus(item,item.enabled?'停用':'恢复')">{{item.enabled?'停用':'恢复'}}</button>
                <button v-if="canDelete" class="link remove" :disabled="busy" @click="editCampus(item,'删除')">删除</button>
              </div></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!busy&&!error&&!shown.length" class="empty">{{query?'没有匹配的校区':'暂无校区，请先新增校区'}}</p>
    </section>
    <section class="card">
      <div class="row section"><h3>近期校区变更</h3><span class="muted">来自最近 50 条基础数据记录</span></div>
      <div class="tablebox">
        <table class="dense">
          <thead><tr><th>校区</th><th>操作</th><th>操作人</th><th>变更理由</th><th>时间</th></tr></thead>
          <tbody><tr v-for="(event,i) in data.history.filter(e=>e.kind==='campus')" :key="i">
            <td>{{event.name}}</td><td>{{event.deleted?'删除':event.previous==null?'新增':event.previous===event.enabled?'编辑':event.enabled?'恢复':'停用'}}</td>
            <td>管理员 #{{event.actorId}}</td><td class="campus-label">{{event.reason}}</td><td>{{at(event.createdAt)}}</td>
          </tr></tbody>
        </table>
      </div>
      <p v-if="!busy&&!error&&!data.history.some(e=>e.kind==='campus')" class="empty">暂无校区变更</p>
    </section>
    <Drawer v-if="draft" :title="actionName+'校区'" :busy="busy" @close="closeDraft">
      <p v-if="error" role="alert">{{error}}</p>
      <form id="campus-form" class="campus-form" @submit.prevent="load(true)">
        <label class="field">校区编码<input v-model.trim="draft.code" :disabled="busy||draft.version>0" required maxlength="32" pattern="[A-Za-z0-9_\-]{1,32}" placeholder="例如 east，保存后不可修改"></label>
        <label class="field">校区名称<input v-model.trim="draft.name" :disabled="busy||deleting||['停用','恢复'].includes(actionName)" required maxlength="64" placeholder="请输入首页显示的名称"></label>
        <label class="field">变更理由<textarea v-model.trim="draft.reason" :disabled="busy" rows="3" required maxlength="500" placeholder="请说明本次操作原因"></textarea></label>
        <p v-if="deleting" class="remove">只能删除无关联校区。楼栋、闲置商品和活动即使已停用或下架也会阻止删除。删除后无法撤销，操作日志会保留。</p>
        <p v-else class="muted">{{actionName==='停用'?'停用后，学生将无法选择该校区及其楼栋。已有订单和楼栋资料会保留。':'校区编码用于关联楼栋、活动和订单，改名不会更改编码。'}}</p>
      </form>
      <template #footer>
        <button class="btn" :disabled="busy" @click="closeDraft">取消</button>
        <button class="btn" :class="deleting?'danger':'primary'" form="campus-form" :disabled="busy||!draft.name||!draft.code||!draft.reason||(actionName==='编辑'&&campuses.some(c=>c.code===draft.code&&c.name===draft.name))">{{busy?'保存中…':deleting?'确认删除':'确认保存'}}</button>
      </template>
    </Drawer>
  </template>
  <template v-else>
  <section class="card campusintro"><h3>武汉职业技术大学</h3><p>{{data.campuses.map(c=>c.name).join('　 /　 ')}}</p><span>停用后禁止新选，历史记录保留原名称。</span><img src="../assets/hall.jpg" alt=""></section>
  <section class="card module">
    <div class="row"><h1>基础数据</h1><a class="link" href="#campuses">校区管理</a><button class="secondary" :disabled="busy" @click="draft=null; load()">刷新数据</button></div>
    <div class="toolbar"><button v-for="(label,k) in labels" :key="k" :class="{secondary:kind!==k}" :disabled="busy || !!draft" @click="kind=k; query=''; notice=error=''">{{ label }}</button></div>
    <p>{{ kind==='tag' ? '标签最多 12 字。停用后禁止新选，历史标签保留。' : kind==='word' ? '启用后拦截包含该词的新消息，忽略英文大小写。' : '停用后不再允许新选，历史订单保留楼栋名称。' }}</p>
    <p v-if="error&&!deleting" role="alert">{{ error }}</p>
    <p v-if="notice" role="status">{{ notice }}</p>
    <p v-if="busy">处理中…</p>
    <form v-if="draft&&!deleting" @submit.prevent="load(true)" class="drop">
      <h2>{{ !draft.version ? '新增' : draft.enabled ? '恢复' : '停用' }}{{ labels[kind] }}</h2>
      <template v-if="!draft.version">
        <template v-if="kind==='building'">
          <label>校区<select required v-model="draft.campus"><option value="" disabled>请选择</option><option v-for="c in data.campuses" :key="c.code" :value="c.code">{{ c.name }}</option></select></label>
          <label>区域<input v-model="draft.area" required maxlength="64" /></label>
          <label>楼栋编码<input v-model="draft.code" required pattern="[a-zA-Z0-9_\-]{1,32}" placeholder="字母、数字、下划线或短横线" /></label>
        </template>
        <label>{{ kind==='word' ? '词条' : kind==='tag' ? '标签名称' : '楼栋名称' }}<input v-model="draft.name" required :maxlength="kind==='tag' ? 12 : 64" /></label>
      </template>
      <p v-else>{{ draft.code }} {{ draft.name }}</p>
      <label>变更理由<input v-model="draft.reason" required maxlength="500" /></label>
      <button :disabled="busy || !draft.reason.trim() || !draft.name.trim()">确认保存</button>
      <button class="secondary" type="button" :disabled="busy" @click="draft=null">取消</button>
    </form>
    <template v-else>
      <div class="row"><input v-model="query" aria-label="搜索条目" placeholder="搜索名称、区域或编码" /><button :disabled="busy" @click="edit(null)">新增{{ labels[kind] }}</button></div>
      <p v-if="!busy && !error && !shown.length">暂无匹配条目</p>
      <article class="row" v-for="item in shown" :key="item.code || item.name">
        <div><strong>{{ item.name }}</strong> <small>{{ item.campus }} {{ item.area }} {{ item.code }} · {{ item.enabled ? '已启用' : '已停用' }}</small></div>
        <div class="actions">
          <button class="link" :disabled="busy" @click="edit(item)">{{ item.enabled ? '停用' : '恢复' }}</button>
          <button v-if="canDelete" class="link remove" :disabled="busy" @click="edit(item,'删除')">删除</button>
        </div>
      </article>
    </template>
    <details><summary>最近 50 条变更记录</summary>
      <article v-for="(event,i) in data.history.filter(e=>e.kind!=='campus')" :key="i">
        <small>{{ new Date(event.createdAt).toLocaleString() }} · 管理员 #{{ event.actorId }}</small>
        <div>{{ labels[event.kind] }} {{ event.name }} {{ event.kind==='building' ? event.target : '' }} · {{ event.previous===null ? '新增' : event.previous ? '启用' : '停用' }} → {{ event.deleted ? '删除' : event.enabled ? '启用' : '停用' }} · {{ event.reason }}</div>
      </article>
    </details>
  </section>
  <Drawer v-if="deleting" :title="'删除'+labels[kind]" :busy="busy" @close="closeDraft">
    <p v-if="error" role="alert">{{error}}</p>
    <form class="campus-form" id="catalog-delete" @submit.prevent="load(true)">
      <div class="target">
        <strong>{{draft.name}}</strong>
        <small v-if="kind==='building'">{{campuses.find(c=>c.code===draft.campus)?.name || draft.campus}} · {{draft.area}} · {{draft.code}}</small>
      </div>
      <p>{{deleteHelp[kind]}}</p>
      <label class="field">删除理由<textarea v-model.trim="draft.reason" :disabled="busy" required maxlength="500" rows="3" placeholder="请填写删除原因，操作将记入日志"></textarea></label>
    </form>
    <template #footer>
      <button class="btn" :disabled="busy" @click="closeDraft">取消</button>
      <button class="btn danger" form="catalog-delete" :disabled="busy||!draft.reason">{{busy?'删除中…':'确认删除'}}</button>
    </template>
  </Drawer>
  </template>
</template>
<style scoped>
.remove{color:#b23d32}
.target{display:grid;gap:8px;overflow-wrap:anywhere}
.target strong{font-size:18px}
article .actions{flex-shrink:0;gap:12px}
article .actions button{margin:0}
.campus-table h3 small{margin-left:12px;font-weight:400}
.campus-table .flex{max-width:100%}
.campus-table .actions button{margin:0}
.campus-table .chip{width:34px;height:34px;justify-content:center}
.inline{color:var(--g);font-weight:600;margin:0 4px}
.campus-label{max-width:260px;white-space:normal;overflow-wrap:anywhere}
.campus-form{display:grid;gap:20px;margin-top:10px}
.campus-form p{line-height:1.8;background:var(--mint);border-radius:8px;padding:14px}
button { white-space: nowrap; margin: 4px }
select { margin-left: 10px; padding: 8px; font: inherit }
details { margin-top: 22px }
summary { color: #076858; cursor: pointer }
article { border-top: 1px solid #dae2eb; padding: 10px 0; overflow-wrap: anywhere }
</style>

<script setup>
import {computed,ref,onMounted,watch} from 'vue'
import {at,modules} from '../console.js'
import {post} from '../roster.js'
import {useRequest} from '../query.js'
import Drawer from '../Drawer.vue'
import SummaryCards from '../SummaryCards.vue'

const props=defineProps({token:String,session:Object,section:String})
const emit=defineEmits(['expired'])
const {get,busy,error,notice,run}=useRequest(props,emit)
const accounts=ref([]),search=ref(''),state=ref(''),form=ref(null),target=ref(null)
const recycled=ref(false)
const titles={create:'新增管理员',permissions:'分配权限',disable:'停用管理员',enable:'启用管理员',reset:'重置密码',delete:'删除管理员',restore:'恢复管理员'}
const status=a=>a.disabled?'已停用':a.mustChangePassword?'待改密':'正常'
const rows=computed(()=>accounts.value.filter(a=>(!state.value||status(a)===state.value)&&
  [a.number,a.id].some(s=>s.toLowerCase().includes(search.value.toLowerCase()))))
const counts=computed(()=>[
 ['管理员总数',accounts.value.length,'managers'],
 ['普通管理员',accounts.value.filter(a=>!a.schoolAdmin).length,'users'],
 ['待改密',accounts.value.filter(a=>status(a)==='待改密').length,'lock'],
 ['已停用',accounts.value.filter(a=>a.disabled).length,'cases']
])
const names=a=>modules.filter(m=>a.permissions.includes(m.key)).map(m=>m.label)
async function reload(){
 accounts.value=[]
 accounts.value=(await get(recycled.value?'managers?deleted=true':'managers')).items
}
function refresh(){return run(reload)}
function toggleRecycle(){
 if(busy.value)return
 recycled.value=!recycled.value
 search.value=state.value=''
 refresh()
}
function open(action,row){
 error.value=notice.value=''
 target.value=row
 const data={action,reason:''}
 if(row)Object.assign(data,{id:row.id,version:row.version})
 else data.number=''
 if(action==='create'||action==='reset')data.password=''
 if(action==='create'||action==='permissions')data.permissions=[...(row?.permissions||[])]
 form.value=data
}
function close(){form.value=null;target.value=null;error.value=''}
let requestKey=''
watch(form,()=>{requestKey=''}, {deep:true,flush:'sync'})
async function save(){
 if(busy.value||!form.value)return
 const body=form.value
 if(!body.reason.trim()){error.value='请填写操作原因';return}
 if('password' in body && (!/[A-Z]/.test(body.password)||!/[a-z]/.test(body.password)||!/[0-9]/.test(body.password)||new TextEncoder().encode(body.password).length>72)){
  error.value='临时密码需含大小写英文字母和数字，且不超过 72 字节'
  return
 }
 if(!requestKey)requestKey=crypto.randomUUID().replaceAll('-','')
 await run(async()=>{
  try{await post('admin/managers',body,props.token,requestKey)}
  catch(e){
   if(e.code==='account_exists'){error.value='该管理账号已存在，请更换账号';return}
   if(e.status===409){error.value='账号已变化，请关闭窗口并刷新列表后再操作';return}
   if(e.status===400&&body.action==='reset'){error.value='请检查密码格式，临时密码不能与旧密码相同';return}
   throw e
  }
  close()
  notice.value=titles[body.action]+'成功。'+(body.action==='delete'?'已注销全部会话，可从回收站恢复。':body.password?'请妥善转交临时密码，首次登录须修改。':'该账号需重新登录。')
  await reload()
 })
}
onMounted(refresh)
</script>
<template>
 <div class="page-title row"><h1>{{recycled?'管理员回收站':'管理员账号'}}</h1>
  <div class="flex">
   <button class="btn" :disabled="busy" @click="toggleRecycle">{{recycled?'返回列表':'回收站'}}</button>
   <button v-if="!recycled" class="btn primary" :disabled="busy" @click="open('create')"><Icon name="plus"/>新增管理员</button>
  </div>
 </div>
 <SummaryCards v-if="!recycled" :items="counts"/>
 <p v-else class="hint">回收站中的账号不能登录。恢复后沿用原密码、权限和删除前的启停状态。</p>
 <p role="status" v-if="notice">{{notice}}</p>
 <section class="card listing">
  <div class="row filter">
   <div class="flex"><div class="search"><Icon name="search"/><input type="search" v-model.trim="search" placeholder="搜索管理账号或编号"></div>
    <select v-if="!recycled" v-model="state" aria-label="账号状态"><option value="">全部状态</option><option v-for="s in ['正常','待改密','已停用']" :key="s">{{s}}</option></select>
    <button class="btn" :disabled="busy" @click="refresh"><Icon name="refresh"/>刷新</button>
   </div>
   <a class="link" href="#logs"><Icon name="logs"/>查看操作日志</a>
  </div>
  <p role="alert" v-if="!form&&error">{{error}} <button class="link" @click="refresh">重新加载</button></p>
  <div class="tablebox"><table>
   <thead><tr><th>管理账号</th><th>角色</th><th>业务权限</th><th>{{recycled?'删除前状态':'状态'}}</th><th>{{recycled?'删除时间':'创建时间'}}</th><th>操作</th></tr></thead>
   <tbody><tr v-for="a in rows" :key="a.id">
    <td><div class="flex"><span class="chip" :class="a.schoolAdmin?'green':'blue'"><Icon :name="a.schoolAdmin?'roles':'user'"/></span>
      <div><strong>{{a.number}}</strong><small class="muted">#{{a.id}}</small></div></div></td>
    <td>{{a.schoolAdmin?'校级管理员':'普通管理员'}}</td>
    <td><div class="scope-tags">
     <span v-if="a.schoolAdmin" class="badge green">全部业务权限</span>
     <span v-else-if="!a.permissions.length" class="muted">尚未授权</span>
     <template v-else><span class="badge gray" v-for="n in names(a).slice(0,2)" :key="n">{{n}}</span>
      <button v-if="a.permissions.length>2&&!recycled" class="link" @click="open('permissions',a)">+{{a.permissions.length-2}}</button>
      <template v-if="recycled"><span class="badge gray" v-for="n in names(a).slice(2)" :key="n">{{n}}</span></template>
     </template>
    </div></td>
    <td><span class="badge" :class="a.disabled?'red':a.mustChangePassword?'amber':'green'">{{status(a)}}</span></td>
    <td><time>{{at(a.deletedAt||a.createdAt)}}</time></td>
    <td><span class="muted flex" v-if="a.schoolAdmin"><Icon name="lock" :size="15"/>当前账号</span>
     <button class="link" v-else-if="recycled" :disabled="busy" @click="open('restore',a)">恢复</button>
     <div class="flex actions" v-else>
      <button class="link" @click="open('permissions',a)">分配权限</button>
      <button class="link" @click="open('reset',a)">重置密码</button>
      <button class="link" :class="{stop:!a.disabled}" @click="open(a.disabled?'enable':'disable',a)">{{a.disabled?'启用':'停用'}}</button>
      <button class="link stop" :disabled="busy" @click="open('delete',a)">删除</button>
     </div></td>
   </tr></tbody>
  </table></div>
  <div class="empty" v-if="busy||(!error&&!rows.length)">{{busy?'正在加载…':'没有匹配的管理账号'}}</div>
  <div class="row foot"><span class="muted">共 {{rows.length}} 个账号</span><span class="muted">仅校级管理员可管理本校管理员账号</span></div>
 </section>
 <Drawer v-if="form" :title="titles[form.action]" :busy="busy" @close="close">
  <form id="manager" @submit.prevent="save">
   <fieldset :disabled="busy">
    <div v-if="target" class="identity flex"><span class="chip green"><Icon name="user"/></span><strong>{{target.number}}</strong><span class="muted">普通管理员 · #{{target.id}}</span></div>
    <label v-else class="field">管理账号<input v-model.trim="form.number" autocomplete="off" required maxlength="32" pattern="[A-Za-z0-9_\-]{1,32}" placeholder="1 至 32 位英文字母、数字、下划线或短横线"></label>
    <label v-if="'password' in form" class="field">临时密码<input v-model="form.password" type="password" required minlength="8" maxlength="72" autocomplete="new-password" placeholder="至少 8 位，含大小写英文字母和数字"></label>
    <template v-if="form.permissions">
     <div class="row section"><h3>业务权限</h3><span>已选 {{form.permissions.length}} / {{modules.length}}</span></div>
     <div class="grants">
      <label v-for="m in modules" :key="m.key" :class="{chosen:form.permissions.includes(m.key)}">
       <input type="checkbox" v-model="form.permissions" :value="m.key" :aria-label="m.label">
       <span>{{m.label}}<small class="muted">{{m.description}}</small></span>
      </label>
     </div>
    </template>
    <label class="field">操作原因<textarea v-model.trim="form.reason" rows="2" required maxlength="200" placeholder="简述岗位或权限调整原因，请勿填写密码"></textarea></label>
    <p class="hint">{{({create:'将创建普通管理员。首次登录须改密，未勾选的业务不可访问。',reset:'此操作将注销该账号的全部会话。下次登录须修改临时密码。',permissions:'保存后原授权会被替换，该管理员须重新登录。',disable:'停用后立即注销全部会话，保留原有授权与操作记录。',enable:'启用后该管理员可重新登录，原有授权继续生效。',delete:'移入回收站后立即注销全部会话并禁止登录。保留权限和操作记录。',restore:target?.disabled?'恢复后仍为停用状态，需另行启用。':'恢复后该管理员可以使用原密码重新登录，原有授权继续生效。'})[form.action]}}</p>
    <p v-if="error" role="alert">{{error}}</p>
   </fieldset>
  </form>
  <template #footer><button class="btn" :disabled="busy" @click="close">取消</button><button class="btn" :class="['disable','delete'].includes(form.action)?'danger':'primary'" form="manager" :disabled="busy">{{busy?'保存中…':form.action==='delete'?'确认删除':form.action==='restore'?'确认恢复':'确认保存'}}</button></template>
 </Drawer>
</template>
<style scoped>
fieldset{margin:0;border:0;padding:0;min-width:0}
small{display:block;margin-top:4px;font-weight:400}
.scope-tags{display:flex;align-items:center;gap:6px;flex-wrap:wrap}
.actions{gap:15px}.stop{color:#be4839}
.foot{padding:18px 0}
.identity{margin-bottom:24px}.identity strong{overflow-wrap:anywhere}
.grants{display:grid;grid-template-columns:1fr 1fr;gap:9px;margin:12px 0 22px}
.grants label{display:flex;align-items:flex-start;gap:9px;border:1px solid var(--line);padding:11px;border-radius:8px;cursor:pointer}
.grants .chosen{border-color:#81bca7;background:#f1faf5;color:var(--g)}
.grants input{width:16px;height:16px;margin:2px 0 0}
.hint{line-height:1.7}
@media(max-width:500px){.grants{grid-template-columns:1fr}}
</style>

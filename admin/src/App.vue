<script setup>
import { computed,ref,onUnmounted } from 'vue'
import { post } from './roster.js'
import { groups,menuFor } from './console.js'
import AdminMenu from './AdminMenu.vue'
import Governance from './views/Governance.vue'
import Dashboard from './views/Dashboard.vue'
import Orders from './views/Orders.vue'
import Records from './views/Records.vue'
import Publish from './views/Publish.vue'
import Reconciliation from './views/Reconciliation.vue'
import Promotions from './views/Promotions.vue'
import Catalog from './views/Catalog.vue'
import Cases from './views/Cases.vue'
import Roster from './views/Roster.vue'
import Managers from './views/Managers.vue'

const views={home:Dashboard,screen:Dashboard,orders:Orders,import:Roster,users:Governance,content:Governance,
 cases:Cases,banner:Promotions,coupon:Promotions,wallet:Reconciliation,campuses:Catalog,campus:Catalog,publish:Publish,managers:Managers,roles:Records,logs:Records}
const session=ref(null),number=ref(''),password=ref(''),busy=ref(false),notice=ref(''),compact=ref(false)
const route=ref(location.hash.slice(1))
const batch=computed(()=>/^users\?batch=([1-9]\d{0,18})$/.exec(route.value)?.[1])
const current=computed(()=>batch.value?'users':route.value)
const changing=ref(false),nextPassword=ref(''),confirmation=ref('')
const links=computed(()=>menuFor(session.value||{}))
const page=computed(()=>links.value.find(m=>m.key===current.value)||links.value[0])
const viewProps=computed(()=>{
 const section=page.value.key
 if(section==='campuses')return {manageCampuses:true,canDelete:session.value.canManageAdmins}
 if(section==='users')return {section,session:session.value,batch:batch.value}
 if(section==='roles')return {section,session:session.value,onChangePassword:()=>{changing.value=true}}
 if(section==='import')return {canRestrict:session.value.canRestrict}
 if(section==='campus')return {canDelete:session.value.canManageCatalog}
 if(['wallet','cases'].includes(section))return {}
 if(['content','coupon','banner'].includes(section))return {section}
 return {session:session.value,section}
})
const allowed=computed(()=>!current.value||page.value.key===current.value)
function change(){
 route.value=location.hash.slice(1)
 if(window.matchMedia('(max-width:720px)').matches)compact.value=false
 window.scrollTo(0,0)
}
window.addEventListener('hashchange',change)
onUnmounted(()=>window.removeEventListener('hashchange',change))
function expired(message='登录已过期，请重新登录'){
 changing.value=false
 nextPassword.value=confirmation.value=''
 session.value=null
 notice.value=message
 password.value=''
 history.replaceState(null,'',location.pathname+location.search)
 change()
}
async function login(){
 if(busy.value)return
 busy.value=true;notice.value=''
 try{
  const data=await post('admin/login',{number:number.value.trim(),password:password.value})
  if(data.role!=='admin')throw Error('请使用管理账号')
  session.value={...data,loginName:number.value.trim()}
  number.value=''
 }catch(e){notice.value=e.message}
 finally{password.value='';busy.value=false}
}
function cancelChange(){
 changing.value=false
 notice.value=password.value=nextPassword.value=confirmation.value=''
}
async function changePassword(){
 if(busy.value)return
 if(nextPassword.value!==confirmation.value){notice.value='两次输入的新密码不一致';return}
 if(nextPassword.value===password.value){notice.value='新密码不能与当前密码相同';return}
 busy.value=true
 notice.value=''
 try{
  await post('password/change',{currentPassword:password.value,newPassword:nextPassword.value},session.value.token)
  expired('密码已修改，请使用新密码登录')
 }catch(e){
  if(e.code==='invalid_session')expired()
  else notice.value=e.code==='invalid_credentials'?'当前密码错误':e.status===400?'请检查新密码长度及大小写、数字要求':e.message
 }finally{password.value=nextPassword.value=confirmation.value='';busy.value=false}
}
async function logout(){
 if(busy.value)return
 busy.value=true
 try{await post('logout',{},session.value.token);expired('')}
 catch{expired('本机已退出，未确认服务器会话是否注销')}
 finally{busy.value=false}
}
</script>

<template>
 <div v-if="!session||session.mustChangePassword||changing" class="login">
  <div class="loginart"><div class="brand"><img src="./assets/mark.png" alt="">同窗集</div>
   <div><h1>同窗集 · 校级管理系统</h1><p>武汉职业技术大学</p></div>
   <img src="./assets/campus.png" alt="校园建筑示意图">
  </div>
  <div class="loginform"><div>
   <form v-if="session" @submit.prevent="changePassword">
    <h1>{{session.mustChangePassword?'首次登录，请修改密码':'修改登录密码'}}</h1>
    <p class="muted">至少 8 位，包含大写字母、小写字母和数字。修改后需重新登录。</p>
    <label class="field">当前密码<input type="password" required autocomplete="current-password" v-model="password"></label>
    <label class="field">新密码<input type="password" required minlength="8" maxlength="72" autocomplete="new-password" v-model="nextPassword"></label>
    <label class="field">确认新密码<input type="password" required autocomplete="new-password" v-model="confirmation"></label>
    <p role="alert" v-if="notice">{{notice}}</p>
    <button class="btn primary" :disabled="busy">修改并重新登录</button>
    <button v-if="!session.mustChangePassword" class="link" type="button" :disabled="busy" @click="cancelChange">取消修改</button>
    <button v-else class="link" type="button" :disabled="busy" @click="logout">退出登录</button>
   </form>
   <form v-else @submit.prevent="login">
    <h1>管理员登录</h1><p class="muted">请使用学校分配的管理账号</p>
    <label class="field">管理账号<div class="search"><Icon name="user"/><input required v-model.trim="number" maxlength="32" autocomplete="username" placeholder="请输入管理账号"></div></label>
    <label class="field">登录密码<div class="search"><Icon name="lock"/><input required v-model="password" type="password" autocomplete="current-password" placeholder="请输入密码"></div></label>
    <p role="alert" v-if="notice">{{notice}}</p>
    <button class="btn primary" :disabled="busy">{{busy?'登录中…':'登录管理端'}}</button>
    <span class="muted">遇到登录问题，请联系校级管理员。</span>
   </form>
  </div></div>
 </div>
 <div v-else :class="page.key==='screen'?'':['shell',{compact}]">
  <aside v-if="page.key!=='screen'">
   <a href="#home" class="sidebar-logo"><div class="brand"><img src="./assets/mark.png" alt="">同窗集</div><span>管理端</span></a>
   <nav><template v-for="(group,i) in groups" :key="group">
    <div class="group" v-if="links.some(m=>m.group===i)">{{group}}</div>
    <a v-for="m in links.filter(l=>l.group===i)" :key="m.key" :href="'#'+m.key" :title="m.name" :aria-label="m.name" :aria-current="page.key===m.key?'page':undefined" class="navitem" :class="{active:page.key===m.key}">
     <Icon :name="m.key" :size="19"/><span>{{m.name}}</span><Icon name="full" :size="13" v-if="m.key==='screen'"/>
    </a>
   </template></nav>
   <div class="asidefoot"><img src="./assets/square.jpg" alt="">同窗集 · 校级管理系统</div>
  </aside>
  <main :class="{fullscreen:page.key==='screen'}">
   <header class="row top" v-if="page.key!=='screen'">
    <div class="flex"><button class="bare" aria-label="收起或展开导航" @click="compact=!compact"><Icon name="menu"/></button><i class="sep"></i>{{groups[page.group]}}<Icon name="right" :size="14"/><strong>{{page.name}}</strong></div>
    <div class="flex tools"><span class="flex"><Icon name="cap"/>武汉职业技术大学</span>
     <a v-if="session.canReadStatistics" href="#screen" class="bare" title="打开数据大屏"><Icon name="screen"/></a>
     <a v-if="session.canResolve" href="#cases" class="bare" title="待处理申诉"><Icon name="bell"/></a>
     <i class="sep"></i>
     <AdminMenu :session="session" :busy="busy" :key="route" @change-password="changing=true" @saved="session.adminProfile=$event" @expired="expired()" @logout="logout"/>
    </div>
   </header>
   <div :class="{work:page.key!=='screen'}">
    <p role="alert" v-if="session.schoolAdmin===undefined">当前服务仍为旧版。请完成第 23 版数据库迁移并重启新版服务。</p>
    <p role="alert" v-if="!allowed">页面不存在或当前管理员未获授权。<a href="#home">返回工作台</a></p>
    <component v-else :is="views[page.key]" :key="route" :token="session.token" v-bind="viewProps" @expired="expired()"/>
   </div>
  </main>
 </div>
</template>

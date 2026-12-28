<script setup>
import {ref,onMounted,computed} from 'vue'
import {useRequest} from '../query.js'
import {menu,at,download} from '../console.js'
const props=defineProps({token:String,session:Object,section:String})
const emit=defineEmits(['expired','change-password'])
const {busy,get,error,run}=useRequest(props,emit)
const logs=ref([]),search=ref(''),filter=ref('')
const rows=computed(()=>logs.value.filter(l=>(!filter.value||l.module===filter.value)&&[l.actorId,l.module,l.target,l.result].some(x=>x.includes(search.value))))
const columns=['操作时间','操作人','模块','对象','结果']
function save(){download('同窗集-操作日志',[columns,...rows.value.map(l=>[at(l.createdAt),l.actorId,l.module,l.target,l.result])])}
function load(){run(async()=>{logs.value=[];logs.value=(await get('logs')).items})}
const grants=menu.filter(m=>m.grant)
onMounted(()=>{if(props.section==='logs')load()})
</script>
<template>
 <template v-if="section==='logs'">
  <div class="row page-title"><h1>操作日志</h1><button :disabled="!rows.length" class="btn" @click="save"><Icon name="download"/>导出当前列表</button></div>
  <section class="card listing">
   <div class="row filter"><div class="flex"><div class="search"><Icon name="search"/><input placeholder="查询操作人编号或对象" v-model.trim="search"></div><select v-model="filter" aria-label="所属模块"><option value="">全部模块</option><option v-for="m in new Set(logs.map(l=>l.module))" :key="m">{{m}}</option></select><button class="btn primary" :disabled="busy" @click="load">刷新</button></div><span class="badge green">只读 · 最近 200 条</span></div>
   <p role="alert" v-if="error">{{error}}</p>
   <div class="tablebox"><table><thead><tr><th v-for="c in columns" :key="c">{{c}}</th></tr></thead><tbody><tr v-for="(r,i) in rows" :key="i"><td>{{at(r.createdAt)}}</td><td>管理员 #{{r.actorId}}</td><td>{{r.module}}</td><td class="wrap">{{r.target}}</td><td><span class="badge green">{{r.result}}</span></td></tr></tbody></table></div>
   <div class="empty" v-if="busy||(!rows.length&&!error)">{{busy?'正在加载…':'暂无匹配记录'}}</div>
  </section>
 </template>
 <template v-else>
  <div class="row page-title"><h1>角色与权限</h1><button class="btn" @click="emit('change-password')"><Icon name="lock"/>修改登录密码</button></div>
  <div class="split rolegrid">
   <section class="card"><h3>当前角色</h3><div class="row roleitem selected"><Icon name="roles"/>{{session.schoolAdmin?'校级管理员':'普通管理员'}}<span class="wrap">{{session.adminProfile?.nickname||session.loginName}}</span></div></section>
   <section class="card">
    <div class="row section"><h3>本校业务权限</h3><span>登录时的授权范围</span></div>
    <div class="hint"><Icon name="roles"/><a v-if="session.canManageAdmins" href="#managers" class="link">进入管理员账号，分配本校业务权限 ›</a><span v-else>请联系校级管理员调整权限。授权变更后需重新登录。</span></div>
    <table class="permissions"><thead><tr><th>功能</th><th>授权项</th><th>状态</th></tr></thead><tbody><tr v-for="m in grants" :key="m.key"><td>{{m.name}}</td><td>{{({canReadStatistics:'运营统计',canImport:'名册导入',canRestrict:'账号限制',canReadOrders:'订单查看与回收',canResolve:'申诉裁定',canPromote:'活动运营',canManageCatalog:'校内数据',canModerate:'内容审核',canAudit:'钱包核查',canReadLogs:'日志只读',canManageAdmins:'校级专属'})[m.grant]}}</td><td><span class="badge" :class="session[m.grant]?'green':'gray'">{{session[m.grant]?'已授权':'未授权'}}</span></td></tr></tbody></table>
   </section>
  </div>
 </template>
</template>

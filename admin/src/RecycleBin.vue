<script setup>
import {ref,computed} from 'vue'
import {at} from './console.js'
import {useRequest} from './query.js'
import Drawer from './Drawer.vue'

const props=defineProps({kind:{type:String,required:true},token:String,label:String,disabled:Boolean})
const emit=defineEmits(['expired','changed'])
const {busy,error,run,get,send}=useRequest(props,emit)
const names={batch:'导入批次',order:'订单',case:'已结案申诉',audit:'核查结论',finding:'历史差异',campaign:'活动与优惠券',post:'校园墙内容',skill:'技能卡',errand:'跑腿发布记录'}
const hints={
 batch:'只删除此批次中未绑定的学生名册。已绑定、待重核和此前单独删除的记录保持不变。',
 order:'仅从订单管理中移除这条记录。学生订单、关联订单、历史统计与资金流水保持不变。',
 case:'仅从已结案列表移除。裁定、证据与订单状态保持不变。',
 audit:'从核查详情移除此条结论，原始流水和核查日志保持不变。',
 finding:'仅已结束且已登记核查结论的差异可删除。原始流水和核查结论保留。',
 campaign:'轮播图和优惠券共用同一活动。删除后停止展示和新领取，已领取的券保留至到期。',
 post:'公开内容将下架。已有交易保留，正在交易的闲置商品需先完成处理。',
 skill:'已上架的技能卡将下架并限制重新发布。待接预约按原规则取消并解冻，已接预约继续履约。',
 errand:'仅移除已结束的跑腿发布记录，订单与结算历史保留。'
}
const name=computed(()=>names[props.kind])
const opened=ref(false),selected=ref(null),reason=ref(''),rows=ref([]),more=ref(false),result=ref('')
const restoring=computed(()=>!!selected.value?.removalId)
const action=computed(()=>restoring.value?'恢复':'删除')
const title=computed(()=>selected.value?action.value+name.value:name.value+'回收站')
const restoreHint=computed(()=>props.kind==='batch'?'仅恢复本次删除后未再变动的名册，不自动绑定账号。':
 ['campaign','skill','post'].includes(props.kind)?'恢复管理记录。不会自动上架、公开内容、重启预约或解除上架限制。':'恢复到原管理列表，不会改变原业务状态。')

async function fetchRows(append=false){
 const path='recycle?kind='+props.kind+(append?'&before='+rows.value.at(-1).removalId:'')
 const data=await get(path)
 rows.value=append?rows.value.concat(data.items):data.items
 more.value=data.items.length===50
}
function browse(){
 if(busy.value||props.disabled)return
 opened.value=true
 rows.value=[]
 more.value=false
 result.value=''
 run(fetchRows)
}
function choose(row){
 selected.value=row
 error.value=reason.value=result.value=''
}
function remove(row){
 if(props.disabled||busy.value)return
 choose({targetId:row.id,title:row.title,version:['campaign','post','skill','errand'].includes(props.kind)?row.version:undefined})
 opened.value=true
}
function close(){
 if(busy.value)return
 opened.value=false
 choose(null)
}
function confirm(){
 const target=selected.value
 if(!target||!reason.value.trim()||busy.value)return
 const restoringRecord=restoring.value
 run(async()=>{
  const body={kind:props.kind,targetId:target.targetId,action:restoringRecord?'restore':'delete',
   removalId:target.removalId,version:target.version,reason:reason.value.trim()}
  const response=await send('recycle',body)
  const count=props.kind==='batch'?'，涉及 '+response.affected+' 名学生':''
  choose(null)
  result.value=restoringRecord?'已恢复'+count:'已移入回收站'+count
  emit('changed')
  if(restoringRecord){
   rows.value=[]
   more.value=false
   await fetchRows()
  }else opened.value=false
 })
}
defineExpose({remove})
</script>
<template>
 <button class="btn" type="button" :disabled="disabled||busy" @click="browse">{{label||'回收站'}}</button>
 <small v-if="!opened&&result" class="outcome">{{result}}</small>
 <Drawer v-if="opened" :title="title" :busy="busy" @close="close">
  <template v-if="selected">
   <h3 class="wrap">{{name}} #{{selected.targetId}} {{selected.title}}</h3>
   <p class="hint">{{restoring?restoreHint:hints[kind]}}</p>
   <label class="field">{{action}}理由<textarea v-model.trim="reason" maxlength="200" :disabled="busy" placeholder="填写操作原因，请勿输入个人敏感信息"></textarea></label>
  </template>
  <template v-else>
   <p class="hint">{{restoreHint}}</p>
   <p v-if="result" role="status">{{result}}</p>
   <div v-for="row in rows" :key="row.removalId" class="entry">
    <div class="row"><strong>{{name}} #{{row.targetId}}</strong><button type="button" class="link" :disabled="busy" @click="choose(row)">恢复</button></div>
    <small>{{at(row.deletedAt)}} · 管理员 #{{row.actorId}}<span v-if="kind==='batch'"> · {{row.affected}} 人</span></small>
    <p>{{row.reason}}</p>
   </div>
   <p class="empty" v-if="!rows.length&&!busy&&!error">暂无已删除记录</p>
   <button type="button" class="link" v-if="more&&!error" :disabled="busy" @click="run(()=>fetchRows(true))">加载更多</button>
   <button type="button" class="link" v-if="error" :disabled="busy" @click="browse">重新加载</button>
  </template>
  <p v-if="busy" class="loading">{{selected?'正在提交…':'正在加载…'}}</p>
  <p v-if="error" role="alert">{{error}}</p>
  <template #footer v-if="selected">
   <button type="button" class="btn" :disabled="busy" @click="restoring?choose(null):close()">取消</button>
   <button type="button" class="btn" :class="restoring?'primary':'danger'" :disabled="busy||!reason.trim()" @click="confirm">确认{{action}}</button>
  </template>
 </Drawer>
</template>
<style scoped>
.entry{padding:16px 0;border-bottom:1px solid #e3eae6;overflow-wrap:anywhere}
.entry small{display:block;margin:6px 0;color:var(--muted)}
.entry p{margin:4px 0}
.outcome{color:#19754b}
.field{display:grid;gap:8px;margin-top:18px}
textarea{padding:12px;min-height:104px;resize:vertical;border:1px solid #d2dcd6;border-radius:8px;font:inherit}
</style>

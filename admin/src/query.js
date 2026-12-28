import {ref} from 'vue'
import {post} from './roster.js'

// 仅在组件内保存请求结果。重试同一写入时复用请求编号。
export function useRequest(props,emit){
 const busy=ref(false),error=ref(''),notice=ref('')
 let key='',signature=''
 async function run(fn){
  if(busy.value)return
  busy.value=true
  notice.value=error.value=''
  try{return await fn()}
  catch(e){
   if(e.status===401)emit('expired')
   error.value=({400:'请检查输入内容和查询条件',403:'当前账号未获授权，请重新登录或联系学校管理员',404:'记录不存在或已不可见',409:'记录已变化，请刷新后重试'})[e.status]||e.message
  }finally{busy.value=false}
 }
 function get(path){return post('admin/'+path,null,props.token)}
 async function send(path,body){
  const sig=path+JSON.stringify(body)
  if(sig!==signature){key=crypto.randomUUID().replaceAll('-','');signature=sig}
  const out=await post('admin/'+path,body,props.token,key)
  signature=''
  return out
 }
 return {busy,error,notice,get,run,send}
}

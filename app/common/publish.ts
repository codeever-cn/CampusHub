import { authRequest } from './auth'

export type PublishCopy = {kind:string, hint:string, labels:UTSJSONObject}
export function loadPublishCopy(kind:string,done:(copy:PublishCopy)=>void) {
  // 文案服务不可用时保留安装包内的提示，既有价格与隐私约束不变。
  authRequest('/publish',{},(body)=>{
    const rows=body['items'] as PublishCopy[]
    for(let i=0;i<rows.length;i++){
      if(rows[i].kind==kind){done(rows[i]);return}
    }
  },(_msg)=>{})
}

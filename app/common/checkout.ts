import {authRequest} from './auth'
import {newKey} from './skills'

type Attempt = {signature:string, key:string, payload:UTSJSONObject}
export function newAttempt():Attempt {return {signature:'',key:'',payload:{}}}
export function yuan(fen:number):string {return (fen/100).toFixed(2)}
export function checkout(last:Attempt, path:string, subject:UTSJSONObject, payload:UTSJSONObject, label:string, duration:number,
  done:(body:UTSJSONObject)=>void, failed:(msg:string)=>void, cancel:()=>void,
  preview:((q:UTSJSONObject,left:number,approve:()=>void)=>void)|null=null) {
  const signature=JSON.stringify(payload)+'-'+duration.toString()
  function send(){
    authRequest(path,last.payload,(body)=>{last.signature='';done(body)},failed,false,last.key,()=>{last.signature=''})
  }
  if(last.signature==signature){
    uni.showModal({title:'核对上次提交',content:'按原请求重试，已成功的订单不会重复冻结。',success:(res)=>{
      if(res.confirm)send()
      else cancel()
    },fail:()=>failed('无法打开确认框')})
    return
  }
  authRequest('/quotes',subject,(q)=>{
    const gross=q['grossFen'] as number
    const fee=q['deliveryFen'] as number
    const discount=q['discountFen'] as number
    const payable=q['payableFen'] as number
    const amount=fee>0?'货款 '+yuan(gross-fee)+' 元，配送费 '+yuan(fee)+' 元':'原价 '+yuan(gross)+' 元'
    authRequest('/wallet',{},(wallet)=>{
      const left=(wallet['availableFen'] as number)-payable
      if(left<0){failed('实付 '+yuan(payable)+' 元，余额还差 '+yuan(-left)+' 元');return}
      function approve(){
        payload['quoteId']=q['quoteId']
        if(duration>0)payload['deadline']=new Date(Date.now()+duration*60000).toISOString()
        last.signature=signature
        last.key=newKey()
        last.payload=payload
        send()
      }
      if(preview!=null){preview(q,left,approve);return}
      uni.showModal({title:'确认冻结 · 模拟金额，仅供演示',
        content:label+'\n'+amount+'\n优惠 '+yuan(discount)+' 元，实付 '+yuan(payable)+' 元\n冻结后可用 '+yuan(left)+' 元',
        success:(res)=>{
          if(!res.confirm){cancel();return}
          approve()
        },fail:()=>failed('请重新确认')})
    },failed)
  },failed)
}

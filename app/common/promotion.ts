export type Campaign={
  id:string, cover?:string, title:string, campus:string, scope:string, start:string, end:string, body:string,
  valueFen:number, thresholdFen:number, quota:number, claimed:number, mine:number, perUser:number, state?:string
}
export function scopeLabel(scope:string):string{
  if(scope=='errand')return '跑腿'
  if(scope=='skill')return '付费技能'
  if(scope=='sale')return '闲置交易'
  if(scope=='all')return '平台通用'
  return '校园活动'
}
export function offerText(item:Campaign):string{
  return scopeLabel(item.scope)+' · 满 '+(item.thresholdFen/100).toFixed(2)+' 元减 '+(item.valueFen/100).toFixed(2)+' 元'
}

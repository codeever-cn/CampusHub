export type Post = {
  id:string, version:number, mine:boolean, visible:boolean, nickname:string, createdAt:string,
  kind:string, body:string, title:string, condition:string, priceFen:number, campusName:string,
  campus:string, origin?:string, meet:boolean, pickup:boolean, stock:string
}
export function availability(item:Post):string {
  if(!item.visible) return '已撤下'
  if(item.stock=='sold') return '已售'
  return item.stock=='reserved'?'已锁定':'在售'
}
export function modes(item:Post):string {
  const names:string[]=[]
  if(item.meet)names.push('线下见面')
  if(item.pickup)names.push('自提')
  if(item.origin)names.push('平台配送')
  return names.join(' / ')
}

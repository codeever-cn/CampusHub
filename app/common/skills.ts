export type Slot={start:string,end:string}
export type SkillCard={
  id:string,version:number,title:string,content:string,tag:string,priceFen:number,
  building:string,campus:string,area:string,place:string,credit:number,nickname:string,
  saved:boolean,mine:boolean,active:boolean,locked:boolean,slots:Slot[]
}
export function localTime(input:string):string{
  const match=/^(\d{4})-(\d\d)-(\d\d) (\d\d):(\d\d)$/.exec(input.trim())
  if(match==null)return ''
  const date=new Date(Number(match[1]),Number(match[2])-1,Number(match[3]),Number(match[4]),Number(match[5]))
  if(date.getTime()<=Date.now() || date.getMonth()+1!=Number(match[2]) || date.getDate()!=Number(match[3]) || date.getHours()!=Number(match[4]) || date.getMinutes()!=Number(match[5]))return ''
  return date.toISOString()
}
export function period(start:string,end:string):string{
  return new Date(start).toLocaleString()+' 至 '+new Date(end).toLocaleString()
}
export function newKey():string{
  return Date.now().toString()+'-'+Math.floor(Math.random()*1000000000).toString()
}

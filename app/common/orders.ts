export type Order = {
  id: string, title: string, category: string, pickup: string, destination: string,
  deadline: string, amountFen: number, version: number, state: string,
  mine: boolean, requested: boolean, details?: string, note?: string, deliveryMode?:string, hasChat: boolean, canReview:boolean, reviewed:boolean,
  start?:string, end?:string, proposedStart?:string, proposedEnd?:string, proposedByMe:boolean,
  payableFen?:number, discountFen?:number, origin?:string, deliveryId?:string, saleId?:string, deliveryState?:string, picked?:boolean,
  goodsFen?:number, deliveryFen?:number, freight?:string,
  responsibility?:string, caseId?:string, decision?:string, explanation?:string
}
export const types = ['pickup', 'buy', 'other']
export const typeNames = ['代取', '代买', '其他代办']
export function fen(text: string): number {
  if (!/^[0-9]{1,12}(\.[0-9]{1,2})?$/.test(text)) return -1
  const parts = text.split('.')
  return parseInt(parts[0], 10) * 100 + (parts.length == 2 ? parseInt((parts[1] + '0').substring(0, 2), 10) : 0)
}
export function stateName(state: string): string {
  const keys = ['open','active','submitted','cancelling','cancelled','completed','expired','disputed']
  const names = ['待接单','进行中','待确认','协商取消中','已取消','已完成','已过期','申诉中']
  return names[keys.indexOf(state)]
}

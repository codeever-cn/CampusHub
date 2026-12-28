export const groups=['工作空间','学生与交易','内容与运营','平台管理']
export const menu=[
 ['home','工作台',0],['screen','数据大屏',0,'canReadStatistics'],
 ['import','新生账号导入',1,'canImport'],['users','账号管理',1,'canRestrict'],
 ['orders','订单管理',1,'canReadOrders'],['cases','申诉处理',1,'canResolve'],
 ['banner','轮播图管理',2,'canPromote'],['publish','发布页配置',2,'canManageCatalog'],
 ['content','发布内容审核',2,'canModerate'],['coupon','优惠券管理',2,'canPromote'],
 ['wallet','钱包核查',3,'canAudit'],['campuses','校区管理',3,'canManageCatalog'],['campus','基础数据',3,'canManageCatalog'],
 ['managers','管理员账号',3,'canManageAdmins'],['roles','角色与权限',3],['logs','操作日志',3,'canReadLogs']
].map(([key,name,group,grant])=>({key,name,group,grant}))
export const modules=[
 ['statistics.read','数据大屏','工作台指标与统计'],
 ['roster.import','新生账号导入','预检、导入、删除及恢复批次'],
 ['account.restrict','账号管理','查询与限制学生账号'],
 ['orders.read','订单管理','查看订单、回收和恢复已结束订单'],
 ['case.resolve','申诉处理','裁定争议及管理已结案记录'],
 ['content.moderate','发布内容审核','跑腿、技能和圈子治理'],
 ['promotion.manage','活动运营','轮播图与优惠券管理'],
 ['catalog.manage','校内配置','校区、基础数据与发布页'],
 ['wallet.audit','钱包核查','核对账目、登记与回收核查记录'],
 ['logs.read','操作日志','查询与导出操作记录']
].map(([key,label,description])=>({key,label,description}))
export const menuFor=session=>menu.filter(m=>!m.grant||session[m.grant]===true)
export const price=fen=>(fen/100).toFixed(2)
export const at=value=>value?new Date(value).toLocaleString('zh-CN',{timeZone:'Asia/Shanghai',hour12:false}):'—'
export const kinds={errand:'校园跑腿',skill:'付费技能',sale:'闲置交易',delivery:'关联配送'}
export const states={open:'待接单',active:'进行中',submitted:'待确认',cancelling:'协商取消',disputed:'申诉中',completed:'已完成',cancelled:'已取消',expired:'已过期'}
export const tone=s=>({open:'amber',active:'blue',disputed:'red',expired:'gray',cancelled:'gray',cancelling:'amber',submitted:'aqua'}[s]||'green')
export function csv(rows){
  return '\uFEFF'+rows.map(row=>row.map(v=>{
    const text=String(v??'')
    return '"'+(/^\s*[=+\-@]/.test(text)?"'":'')+text.replaceAll('"','""')+'"'
  }).join(',')).join('\r\n')
}
export function download(name,rows){
  const a=document.createElement('a')
  a.href=URL.createObjectURL(new Blob([csv(rows)],{type:'text/csv;charset=utf-8'}))
  a.download=name+'.csv'
  a.click()
  setTimeout(()=>URL.revokeObjectURL(a.href),500)
}

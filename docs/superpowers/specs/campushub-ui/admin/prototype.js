'use strict'
// 同窗集校级管理原型。所有记录均为本地示例，刷新后重置。
const root = document.querySelector('#app')
const overlay = document.querySelector('#overlay')
const campus = '../../../../../app/static/campus/'
const logo = '../../../../../app/static/icons/mark.png'
const paths = {
  screen:'M3 3.5h18v13H3z M8 21h8M12 17v4 M6 13l4-4 3 2 5-5',
  home:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
  users:'M15 21v-2a5 5 0 0 0-5-5H7a5 5 0 0 0-5 5v2M12.5 7.5a4 4 0 1 1-8 0 4 4 0 0 1 8 0M16 4a4 4 0 0 1 0 7.5M17.5 14.5A5 5 0 0 1 22 20',
  user:'M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M4 21v-1a6 6 0 0 1 6-6h4a6 6 0 0 1 6 6v1',
  import:'M14 3H5v18h14v-4M13 3v6h6l-6-6 M8 14h13m-3-3 3 3-3 3',
  orders:'M8 5H4v16h16V5h-4M8 3h8v4H8z M8 12h8M8 16h6',
  cases:'M12 2l9 4v5q0 7-9 11-9-4-9-11V6z M12 7v5m0 4h.01',
  banner:'M3 4h18v16H3zM3 17l6-6 5 5 3-3 4 4M17 8a1.5 1.5 0 1 1-3 0 1.5 1.5 0 0 1 3 0',
  publish:'M12 4H4v16h16v-8M10 14v-3L19 2l3 3-9 9zM17 4l3 3',
  content:'M20 13v8H4V3h11M8 8h4M8 12h3M8 16h6 M14 9l2 2 5-6',
  coupon:'M3 5h18v4a3 3 0 0 0 0 6v4H3v-4a3 3 0 0 0 0-6zM15 5v3m0 3v2m0 3v3',
  wallet:'M20 8H5a2 2 0 0 1 0-4h13v4M3 6v12q0 2 2 2h16V8h-1M21 12h-5a2 2 0 0 0 0 4h5M16 14h.1',
  campus:'M2 21h20M4 21V8h9v13M13 11h7v10M7 5V3h3v2M8 12h1M8 16h1M16 15h1',
  roles:'M12 2l9 4v5q0 7-9 11-9-4-9-11V6z M8 12l3 3 5-6',
  logs:'M3 11a9 9 0 1 1 2 7M3 5v6h6m3-4v5l4 2',
  bell:'M4 17h16l-2-4V9a6 6 0 0 0-12 0v4zM10 21h4M12 3V2',
  menu:'M3 6h18M3 12h18M3 18h18',down:'M6 9l6 6 6-6',right:'M9 6l6 6-6 6',left:'M15 6l-6 6 6 6',
  arrow:'M4 12h16m-6-6 6 6-6 6',back:'M20 12H4m6-6-6 6 6 6',
  full:'M3 9V3h6M15 3h6v6M21 15v6h-6M9 21H3v-6',
  plus:'M5 12h14M12 5v14',x:'M6 6l12 12M18 6 6 18',check:'M4 12l5 5L20 6',
  date:'M3 5h18v16H3zM3 10h18M7 3v4M17 3v4M7 15h2m3 0h2',
  search:'M18 10.5a7.5 7.5 0 1 1-15 0 7.5 7.5 0 1 1 15 0M16 16l5 5',
  refresh:'M21 11a9 9 0 1 0-1.5 6M21 4v7h-7',time:'M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0M12 6v6l4 2',
  download:'M12 3v12m-5-5 5 5 5-5M3 15v5h18v-5',upload:'M12 16V3m-5 5 5-5 5 5M3 15v5h18v-5',
  pin:'M19 10q0 5-7 12-7-7-7-12a7 7 0 1 1 14 0M14.5 10a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0',
  book:'M12 6Q7 3 2 5v14q5-2 10 1 5-3 10-1V5q-5-2-10 1v14',
  bars:'M4 20V10h3v10zM11 20V4h3v16zM18 20V8h3v12z',
  cap:'M2 9l10-5 10 5-10 5zM6 12v5q6 5 12 0v-5M22 10v6',
  box:'M3 7l9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5M12 12v10M7 5l9 5',
  lock:'M4 11h16v10H4zM7 11V8a5 5 0 0 1 10 0v3M12 15v2',
  edit:'M4 20l1-5L17 3l4 4L9 19zM14 6l4 4',list:'M8 6h13M8 12h13M8 18h13M3 6h.1M3 12h.1M3 18h.1',
  layers:'M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5',
  clock:'M3 21h18M8 21V7l4-5 4 5v14M8 8h8M14 12a2 2 0 1 1-4 0 2 2 0 1 1 4 0',
  notice:'M3 9v6h4l12 5V4L7 9H3M7 9v6M6 15l2 6h3l-2-5M22 9v6',
  more:'M5 12h.2M12 12h.2M19 12h.2'
}
const icon=(name,size=18)=>`<svg aria-hidden="true" width="${size}" height="${size}" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="${name==='more'?3.4:1.75}" stroke-linecap="round" stroke-linejoin="round"><path d="${paths[name]}"/></svg>`
const groups = [
  ['工作空间','home','screen'],['学生与交易','import','users','orders','cases'],
  ['内容与运营','banner','publish','content','coupon'],['平台管理','wallet','campus','roles','logs']
]
const pages = {
  home:'工作台', screen:'数据大屏', import:'新生账号导入', users:'账号管理', orders:'订单管理', cases:'申诉处理',
  banner:'轮播图管理', publish:'发布页配置', content:'发布内容审核', coupon:'优惠券管理',
  wallet:'钱包核查', campus:'校区与基础数据', roles:'角色与权限', logs:'操作日志', login:'管理员登录'
}
const routes=Object.keys(pages)
const brand=()=>`<div class="brand"><img src="${logo}" alt="">同窗集</div>`
const action=(label,act,ico='',cls='')=>`<button class="btn ${cls}" data-act="${act}">${ico?icon(ico,16):''}${label}</button>`
const link=(label,act)=>action(label,act,'','link')
const go=(label,route)=>`<a href="#${route}" class="link">${label}${icon('right',14)}</a>`
const badge=(name,tone='green')=>`<span class="badge ${tone}">${name}</span>`
const chip=(key,tone='green',size=20)=>`<span class="chip ${tone}">${icon(key,size)}</span>`
const label=(title,more='')=>`<div class="row section"><h3>${title}</h3>${more}</div>`
const img=(key,cls='')=>`<img src="${campus+key}.jpg" class="${cls}" alt="">`
const pic=(i=0)=>img(['leaf','sun','bike','lamp','textbook','audio','parcel','book'][i%8],'avatar')
const titles=['跑腿','技能','闲置','配送']
const colors=['#007153','#4CB7AA','#efb15d','#859ce5']
const tones=['green','aqua','amber','blue']
const sim='<span class="sim">模拟金额，仅供演示</span>'
const d='2026-12-19'
const tabs=(items,active=0,act='tab')=>`<div class="tabs">${items.map((x,i)=>`<button data-act="${act}:${i}" class="${i===active?'on':''}">${x}</button>`).join('')}</div>`
const options=(arr,selected=0,attr='')=>`<div class="select"><select ${attr}>${arr.map((x,i)=>`<option ${i===selected?'selected':''}>${x}</option>`).join('')}</select>${icon('down',14)}</div>`
const title=(name,buttons='',small='')=>`<div class="row page-title"><div class="flex"><h1>${name}</h1>${small}</div><div class="flex">${buttons}</div></div>`
let route, tab=0, batch=1, ad=0, collapsed=false, period=0
function shell(body){
  const nav = groups.map(([name,...keys])=>`<div class="group">${name}</div>${keys.map(key=>`<a title="${pages[key]}" class="navitem ${route===key?'active':''}" href="#${key}">${icon(key,19)}<span>${pages[key]}</span>${key==='cases'?'<b>8</b>':key==='screen'?icon('full',13):''}</a>`).join('')}`).join('')
  return `<div class="shell ${collapsed?'compact':''}">
    <aside><a href="#home" class="sidebar-logo">${brand()}<span>管理端</span></a><nav>${nav}</nav>
    <div class="asidefoot">${img('square')}<div>同窗集 · 校级管理系统</div></div></aside>
    <main>
      <header class="row top"><div class="flex"><button class="bare" data-act="menu">${icon('menu',19)}</button><b class="sep"></b><span>${groups.find(group=>group.includes(route))[0]}</span>${icon('right',14)}<strong>${pages[route]}</strong></div>
      <div class="flex tools"><small class="demo">原型演示</small><span class="flex">${icon('cap',20)}武汉职业技术大学</span><a class="bare" href="#screen" title="数据大屏">${icon('screen',21)}</a><a class="bare dot" href="#cases" title="待处理申诉">${icon('bell',20)}</a><b class="sep"></b>
      <button class="bare" data-act="profile">${img('leaf','avatar')}<span>林老师</span>${icon('down',14)}</button></div></header>
      <div class="work">${body}</div>
    </main></div>`
}
const metrics=[
  ['users','今日新增认证','126','人','12.5','green',[5,6,4,7,8,6,10,8,9,12,11,14]],
  ['orders','今日新增订单','1,286','单','8.3','blue',[4,3,6,4,7,4,5,6,10,8,11,13]],
  ['content','今日完成订单','1,052','单','6.5','aqua',[2,4,3,5,5,3,6,7,6,10,8,11]],
  ['wallet','今日结算金额','16,842.50','元','9.2','amber',[3,4,3,6,7,5,4,7,6,9,10,11]],
  ['cases','未办结申诉','8','件','-20.0','red',[10,9,11,10,7,9,8,5,7,6,3,5]]
]
function smooth(a,w,h,max,pad=0){
 const points=a.map((v,i)=>[pad+(w-pad*2)*i/(a.length-1),h-(h-4)*v/max])
 return points.reduce((s,[x,y],i)=>{
   if(!i)return `M${x} ${y}`
   const [px,py]=points[i-1],c=(px+x)/2
   return `${s}C${c} ${py},${c} ${y},${x} ${y}`
 },'')
}
function graphLine(id,arr,w,h,max,color,fill=true,stroke=2){
 const line=smooth(arr,w,h,max)
 return `<defs><linearGradient id="area${id}" x1="0" x2="0" y1="0" y2="1"><stop stop-color="${color}" stop-opacity=".21"/><stop offset="1" stop-color="${color}" stop-opacity=".005"/></linearGradient></defs>
 ${fill?`<path d="${line} L${w} ${h} L0 ${h}Z" fill="url(#area${id})"/>`:''}<path d="${line}" fill="none" stroke="${color}" stroke-width="${stroke}" stroke-linecap="round" vector-effect="non-scaling-stroke"/>`
}
function stats(board=false) {
 return `<div class="stats${board?' big':''}">${metrics.map(([key,name,num,unit,rate,tone,data],i)=>`<a class="metric ${tone}" href="#${[ 'users','orders','orders','wallet','cases'][i]}">
   <div class="flex">${chip(key,tone,19)}${name}</div>
   <div class="value">${num}<small>${unit}</small></div>
   <div class="row"><span class="delta">较昨日 <strong>${rate<0?'↓':'↑'} ${rate.replace('-','')}%</strong></span><svg width="84" height="34" viewBox="0 0 84 34">${graphLine('k'+i,data,84,34,14,'currentColor',true,1.7)}</svg></div>
 </a>`).join('')}</div>`
}
const pieData=[586,304,248,148]
function donut(){
 return `<div class="pie"><div><b>1,286</b><span>新增订单</span></div></div>
 <div class="legend">${['校园跑腿','付费技能','闲置交易','关联配送'].map((n,i)=>`<a href="#orders" class="row"><i style="background:${colors[i]}"></i>${n}<strong>${pieData[i]} 单</strong><span>${(pieData[i]/1286*100).toFixed(1)}%</span></a>`).join('')}</div>`
}
function trend(){
 const arr=period?[[916,1056,988,1390,1128,1187,1286],[795,846,832,1182,975,988,1052]]:[[8,4,2,9,52,102,178,106,142,204,164,183,132],[2,1,4,7,29,78,124,95,112,154,147,167,132]]
 const keys=period?['12/13','12/14','12/15','12/16','12/17','12/18','12/19']:['00:00','02:00','04:00','06:00','08:00','10:00','12:00','14:00','16:00','18:00','20:00','22:00','24:00']
 const max=period?1600:240
 return `<section class="card trend">${label('订单趋势',`<div class="flex"><div class="keys"><i></i>新增订单<i></i>完成订单</div>${tabs(['今日','近 7 天'],period,'trend')}</div>`)}
 <div class="chart"><div class="y-axis">${[4,3,2,1,0].map(x=>`<span>${x*max/4}</span>`).join('')}</div>
 <svg viewBox="0 0 800 180" preserveAspectRatio="none">
 ${[0,45,90,135,180].map(y=>`<path d="M0 ${y}h800" stroke="#dce5e1" stroke-dasharray="4,5"/>`).join('')}
 ${arr.map((a,i)=>graphLine('t'+i,a,800,180,max,['#00855d','#e9a441'][i],true,2.6)).join('')}
 </svg><div class="x-axis">${keys.map(x=>`<span>${x}</span>`).join('')}</div></div></section>`
}
const activity=[
 ['跑腿','图书馆取书','已完成','23:56','green'],['闲置','高等数学教材','配送中','23:54','blue'],['技能','毕业照拍摄','已预约','23:49','aqua'],['配送','宿舍台灯配送','已接单','23:48','blue'],['跑腿','代取快递','待接单','23:45','amber']
]
function feed(){return `<section class="card feed">${label('最新订单',go('全部订单','orders'))}${activity.map(([t,name,state,time,c])=>`<a class="row" href="#orders">${badge(t,tones[titles.indexOf(t)])}<strong>${name}</strong><span class="${c} ink">${state}</span><time>${time}</time></a>`).join('')}</section>`}
const zones=[['宿舍区',428,78,67,'campus'],['图书馆',316,21,51,'book'],['教学区',268,76,23,'cap'],['钟楼广场',165,51,42,'clock'],['运动场',109,18,23,'pin']]
function board(){
 return `<div class="board"><div class="row bighead">
   <div class="flex">${brand()}<b class="sep"></b><h1>校园运营数据大屏</h1></div>
   <div class="flex"><span class="school">${icon('cap',20)}武汉职业技术大学</span><b class="sep"></b><span class="stamp">2026.12.19　星期六　23:59</span>${action('全屏','full','full')}${action('返回工作台','home','back','primary')}</div></div>
   <div class="dash">${stats(true)}
   <div class="boardmid">
    <section class="card piecard">${label('订单构成',`<span>今日新增</span>`)}${donut()}</section>
    <section class="card map">${label('校园订单分布',`<span class="scope">${icon('pin',15)} 全校区</span>`)}<div class="art"><img src="campus.png" alt="校园示意图">${zones.map(([n,v,x,y,k],i)=>`<button class="marker ${i===0?'hot':''}" data-act="zone:${i}" style="left:${x}%;top:${y}%">${icon(k,17)}${n}<b>${v}</b></button>`).join('')}</div>
    <div class="mapnote">按订单起点区域汇总　·　校园示意图</div></section>
    <section class="card rank">${label('区域订单排行','<span>单位 / 单</span>')}${zones.map(([n,v],i)=>`<button data-act="zone:${i}" class="zone"><b>0${i+1}</b><div><div class="row">${n}<strong>${v}</strong></div><div class="meter"><i style="width:${v/428*100}%"></i></div></div></button>`).join('')}</section>
   </div>
   <div class="boardfoot">${trend()}${feed()}</div>
   </div><footer>同窗集　 /　 校级管理原型　 ·　 演示数据，模拟金额仅供演示</footer></div>`
}
function overview(){
 const jobs=[['cases','未办结申诉','8','red'],['content','待审核内容','16','amber'],['import','待修正名册','1','blue'],['wallet','待核查工单','3','green']]
 return `<section class="greeting"><div><h1>林老师，欢迎回来</h1><p>2026 年 12 月 19 日　星期六　·　全校区</p></div><a href="#screen" class="btn primary">${icon('screen')} 打开数据大屏</a>${img('square')}</section>
 ${stats()}<div class="split homeparts">${trend()}<section class="card jobs">${label('待办事项',badge('共 28 项','amber'))}${jobs.map(([k,name,count,c])=>`<a href="#${k}" class="row">${chip(k,c)}${name}<strong>${count}</strong>${icon('right',16)}</a>`).join('')}</section></div>
 <div class="split homeparts">${feed()}<section class="card">${label('快捷入口') }<div class="quick">${['import','users','orders','banner','publish','coupon'].map((k,i)=>`<a href="#${k}">${chip(k,tones[i%4])}${pages[k]}</a>`).join('')}</div></section></div>`
}
const people=['夏小满','林小川','橙子','阿禾','鹿鹿','阿辰','南风','许秋','晴天','小树']
const school=['东校区','西校区']
const names=['计算机技术学院','电子信息学院','艺术设计学院','商学院','机电工程学院','外语学院']
const kinds=['校园跑腿','付费技能','闲置交易','关联配送']
const orderList=[
 ['图书馆取书',0,'已完成',8,0,0,'23:35',0,1],['高等数学教材',2,'配送中',30,4,5,'23:32',0,2],['毕业照拍摄',1,'已预约',12,2,0,'23:29',7,4],
 ['宿舍台灯配送',3,'已接单',5,0,0,'23:28',4,6],['代取快递',0,'待接单',6,1,0,'23:27',6,-1],['头戴式耳机',2,'申诉中',65,0,0,'22:58',7,1],
 ['英语口语陪练',1,'待确认',25,0,0,'22:41',2,8],['打印资料送达',0,'已取消',9,0,0,'22:25',5,-1],['教材跑腿配送',3,'配送中',5,0,0,'23:32',0,1]
]
const orderNo=i=>['PT','JN','XZ','PS'][orderList[i][1]]+'2612190'+(1286-i)
const money=n=>'¥'+n.toFixed(2)
const status=t=>badge(t,(['待接单','待确认','未核验','待审核','待处理','待复核','待修正','待投放'].includes(t)?'amber':['已取消','已停用','已下架','已结束','草稿'].includes(t)?'gray':['受限','申诉中','核查中','预检失败','已驳回'].includes(t)?'red':['配送中','已接单','已预约','补充材料','待核验'].includes(t)?'blue':'green'))
const detail=(i,txt='详情')=>link(txt,'detail:'+i)
const cell=(a,b='')=>`<div class="cell"><strong>${a}</strong>${b?`<small>${b}</small>`:''}</div>`
const table=(cols,rows,extra='')=>`<div class="tablebox"><table class="${extra}"><thead><tr>${cols.map(c=>`<th>${c}</th>`).join('')}</tr></thead><tbody>${rows.map(row=>`<tr>${row.map(c=>`<td>${c}</td>`).join('')}</tr>`).join('')}</tbody></table><div class="empty" hidden>没有符合条件的示例记录，试试其他筛选条件。</div></div>`
const counts=arr=>`<div class="counts card">${arr.map(([label,n,k,c],i)=>`<div class="count">${chip(k,c||tones[i%4],22)}<div>${label}<b>${n}</b></div></div>`).join('')}</div>`
function listing(cols,rows,placeholder,filters=[],cats=[],note='',sub=''){
 return `<section class="card listing">${cats.length?tabs(cats,tab):''}
 <div class="filter row"><form id="filter" class="flex"><div class="search">${icon('search',17)}<input aria-label="检索" placeholder="${placeholder}" /></div>
 ${filters.map(f=>options(f)).join('')}${action('查询','find','','primary')}${action('重置','reset')}</form>${note}</div>
 ${sub}${table(cols,rows)}
 <div class="row listfoot"><span>展示 <b id="visible">${rows.length}</b> 条示例记录</span><div class="flex"><button class="pager" disabled>${icon('left',14)}</button><b class="pager current">1</b><button disabled class="pager">${icon('right',14)}</button></div></div></section>`
}
const hint=(text,style='')=>`<div class="hint ${style}">${icon(style==='warn'?'cases':'roles',17)}${text}</div>`
const uploadFile='2026级新生名册_第03批.xlsx'
function roster(){
 const bad=batch===1,done=batch===3
 const button=['xlsx','xls'].map(type=>`<a class="btn" download href="学生名册模板.${type}">${icon('download',16)}下载 ${type.toUpperCase()} 模板</a>`).join('')
 const progress=['上传名册','预检数据','确认导入','导入结果'].map((n,i)=>`<span class="${batch>=i?'done':''}"><b>${batch>i?icon('check',16):i+1}</b>${n}</span>`).join('<i></i>')
 const invalid=[['第 18 行','学号','批次内重复','与第 7 行重复，请核对并保留一条'],['第 127 行','身份证号','格式不正确','请按文本格式填写 18 位证件号'],['第 206 行','姓名','必填项为空','请按校方名册补充姓名']]
 const batchlog=[['DR26121902','2026 级新生名册 · 第二批','800 人','林老师','12-19 14:20',status('已导入')],['DR26121801','2026 级新生名册 · 第一批','960 人','周老师','12-18 09:35',status('已导入')]]
 if(done)batchlog.unshift(['DR26121903','2026 级新生名册 · 第三批','628 人','林老师','12-19 23:55',status('已导入')])
 return title(pages.import,button)+`<section class="card roster">
 <div class="steps">${progress}</div>
 ${batch===0?`<button class="upload" data-act="batch:1">${chip('upload')}<strong>选择示例名册，预览上传与校验</strong><span>.xlsx 或 .xls　·　每批最多 10,000 人　·　文件不超过 5 MB</span></button>`:
 done?`<div class="success">${chip('check')}<h3>628 条示例记录已导入名册</h3><p>学生完成身份核验后可激活账号。</p>${action('再导入一批','batch:0')}</div>`:
 `<div class="row file">${chip('import')} ${cell(uploadFile,'XLSX　·　48 KB　·　共 628 条记录')}${link('重新上传','batch:0')}</div>
 <div class="row verify"><h3>预检结果</h3><div class="flex"><span>通过 <b>${bad?'625':'628'}</b></span><b class="sep"></b><span>异常 <b class="${bad?'bad':''}">${bad?3:0}</b></span></div></div>
 ${bad?table(['文件行号','异常字段','问题类型','修正建议'],invalid.map(row=>[row[0],row[1],badge(row[2],'red'),row[3]]),'dense'):hint('校验通过，可将 628 条记录写入本校名册。重复提交不会新增账号。')}
 <div class="row foot"><span class="flex">${icon('lock',16)}${bad?'请修正全部异常后再导入。当前批次尚未写入名册。':'仅导入核验名册，学生仍需自行完成三项核验。'}</span><div class="flex">${bad?action('下载错误清单','errcsv','download'):action('上一步','batch:1')}${action(bad?'预检修正后的示例':'确认导入',bad?'batch:2':'batch:3','','primary')}</div></div>`}
 </section>
 <div class="split rosterbottom"><section class="card">${label('近期导入记录')}${table(['批次编号','名册名称','记录数','操作人','导入时间','状态'],batchlog,'dense')}</section>
 <section class="card">${label('名册填写要求')}<div class="notes"><p>依次填写入学年份、学号、姓名、性别、身份证号、电话号码、院系、班级。</p><p>学号、证件号和电话使用文本格式，保留前导零。</p><p>已绑定账号不会被覆盖。演示仅使用虚构资料。</p></div></section></div>`
}
let limits=[5]
const userStatus=i=>i===3||i===8?'待核验':limits.includes(i)?'受限':'正常'
const studentID=i=>'202'+(6-i%3)+'****'+(65+i)
function users(){
 const rows=people.slice(0,8).map((name,i)=>[`<div class="flex">${pic(i)}${cell(name,studentID(i))}</div>`,names[i%6],school[i%2],userStatus(i)==='待核验'?status('未核验'):status('已认证'),userStatus(i)==='待核验'?'—':[86,93,88,80,94,78,83,90][i],status(userStatus(i)),userStatus(i)==='待核验'?'—':'12-19 '+['23:56','23:51','22:43','','20:34','19:54','18:19','17:36'][i],`<div class="actions">${detail(i)}${userStatus(i)==='待核验'?'':link(limits.includes(i)?'解除限制':'限制账号','limit:'+i)}</div>`])
 return title(pages.users,action('新生账号导入','import','import','primary'))+counts([['名册人数','19,528','users'],['已认证','18,642','roles'],['待核验','886','time'],['受限账号',String(11+limits.length),'cases','red']])+listing(['学生 / 学号','所属院系','校区','身份核验','信用分','账号状态','最近登录','操作'],rows,'搜索昵称或学号后两位',[['全部校区',...school],['全部院系',...names],['账号状态','正常','待核验','受限']],[],go('操作日志','logs'))
}
function orders(){
 const rows=orderList.map(([n,k,state,a,disc,fee,time,from,to],i)=>[cell(n,orderNo(i)),badge(kinds[k],tones[k]),people[from],to<0?'—':people[to],money(a+fee),disc?'−'+money(disc):'—',k===3?'随主单结算':`<b class="amount">${money(a+fee-disc)}</b>`,status(state),'12-19 '+time,detail(i,'查看详情')]).filter((_,i)=>!tab||orderList[i][1]===tab-1)
 return title(pages.orders,sim+action('导出当前列表','export','download'))+counts([['今日新增','1,286','orders'],['今日完成','1,052','content'],['今日新增配送','148','box'],['未办结申诉','8','cases','red']])+
 listing(['订单 / 编号','业务类型','发起人','服务方 / 卖家','应付','优惠','实付','订单状态','创建时间','操作'],rows,'输入订单编号或标题',[['订单状态','待接单','已接单','已预约','配送中','待确认','已完成','申诉中','已取消']],['全部订单',...kinds],go('申诉处理','cases'))
}
const complaints=[
 ['SP26121908','头戴式耳机','闲置交易','交付与描述不符','许秋','待处理','23:16'],['SP26121907','教材配送','关联配送','商品破损退回','南风','核查中','22:48'],['SP26121906','证件照拍摄','付费技能','未按约交付','夏小满','补充材料','22:12'],['SP26121905','代取资料','校园跑腿','取件位置有误','鹿鹿','待处理','21:40'],['SP26121904','旧书转卖','闲置交易','校方下架核查','校方','核查中','20:26'],['SP26121903','单车维修','付费技能','服务质量争议','小树','待处理','19:52'],['SP26121902','代送资料','校园跑腿','未收到物品','橙子','补充材料','19:23'],['SP26121901','耳机配送','关联配送','交接争议','阿辰','待处理','18:20']
]
function cases(){
 const rows=complaints.map(([num,n,k,r,u,s,t],i)=>[cell(n,num),k,r,u,'12-19 '+t,status(s),detail(i,'查看案情')])
 return title(pages.cases,go('订单管理','orders'))+counts([['未办结','8','cases'],['待处理','4','time','amber'],['核查中','2','search','blue'],['待补充材料','2','content','aqua']])+listing(['关联业务 / 案号','业务类型','申诉原因','发起方','提交时间','处理进度','操作'],rows,'搜索案号或业务名称',[['业务类型',...kinds],['处理进度','待处理','核查中','补充材料']],[],'<span class="muted">申诉中暂停履约与结算</span>')
}
const ads=[
 ['书香校园','教材满 30 减 4 元','lake','领券','教材优惠券','东校区','投放中','12.01','12.31'],
 ['冬日光影','校园摄影体验周','hall','查看活动','摄影体验周','全校区','投放中','12.12','12.25'],
 ['校园跑腿','满 5 元立减 1 元','delivery','领券','校园跑腿券','西校区','投放中','12.15','12.28'],
 ['迎新计划','新年校园打卡活动','clock','查看活动','新年打卡','全校区','待投放','01.01','01.15'],
 ['秋日校园','秋季摄影作品征集','garden','查看活动','秋日征集','全校区','已结束','10.01','11.30']
]
function creative(i,mini=false){
 const [name,desc,file,cta]=ads[i]
 return `<div class="creative ad${i} ${mini?'mini':''}">${img(file)}<div><b>${name}</b><p>${desc}</p><strong>${cta} ↗</strong></div></div>`
}
function phone(body){return `<div class="phone"><div class="row os"><b>10:26</b><span>●●●　▰</span></div>${body}<div class="bar"></div></div>`}
function banners(){
 const cards=ads.map(([n,s,f,cta,to,school,state,start,end],i)=>`<div class="adrow ${ad===i?'picked':''}">
 <button class="grip" data-act="sort:${i}" title="调整展示顺序">⠿</button><button class="thumb" data-act="ad:${i}">${creative(i,true)}</button>
 <button class="adtitle" data-act="ad:${i}">${cell(n,`${cta==='领券'?'优惠券':'活动'}  ·  ${to}`)}</button>
 ${cell(school,`${start} – ${end}`)}${status(state)}<div class="actions">${link('编辑','adedit:'+i)}${link(state==='投放中'?'下架':'设置',(state==='投放中'?'takeoff:':'adedit:')+i)}</div></div>`).join('')
 return title(pages.banner,action('调整顺序','sort','layers')+action('新增轮播图','adnew','plus','primary'))+
 `<div class="split editgrid">
 <section class="card adlist">${label('首页轮播位',`<span>投放中 ${ads.filter(a=>a[6]==='投放中').length} 张　 /　 共 ${ads.length} 张</span>`)}
 <div class="adrow adhead"><span></span><span>轮播图预览</span><span>标题 / 跳转内容</span><span>校区 / 有效期</span><span>状态</span><span>操作</span></div>
 ${cards}<div class="adfoot">${icon('pin',16)} 同一校区按列表顺序展示有效期内已开启的轮播图。</div></section>
 <section class="card preview">${label('学生端预览',badge(ads[ad][5]))}
 ${phone(`<div class="row phone-brand">${brand()}<span>${icon('pin',13)} ${ads[ad][5]==='全校区'?'东校区':ads[ad][5]} ﹀</span></div>
 <div class="msearch">${icon('search',15)} 搜索跑腿、技能服务</div>${creative(ad)}
 <div class="dots">${ads.map((a,i)=>`<button aria-label="${a[0]}" data-act="ad:${i}" class="${i===ad?'active':''}"></button>`).join('')}</div>
 <div class="row mtitle">接单大厅 <b>＋ 发布</b></div><div class="mnav">全部　　 跑腿　　 技能　　　 筛选</div>
 <div class="mrow">${badge('跑腿')}图书馆取书 <b>¥8.00</b></div><div class="mrow">${badge('技能')}校园写真 <b>¥12.00</b></div>
 <div class="row mfoot">${['首页','圈子','消息','我的'].map((n,i)=>`<span>${icon(['home','users','bell','user'][i],16)}${n}</span>`).join('')}</div>`)}
 <div class="row previewfoot">${action('上一张','adprev','left')}<span>${ad+1} / ${ads.length}</span>${action('下一张','adnext','right')}</div></section>
 </div>`
}
const forms=[
 ['跑腿任务','发布跑腿',['代取','代买','其他'],['跑腿标题','取件位置','送达位置','交接说明','接单有效期','跑腿报酬'],['填写跑腿标题','选择楼栋','选择楼栋','仅双方可见','60 分钟','¥ 0.00'],'标题公开，请勿填写详细地址或身份信息','下一步，确认订单'],
 ['技能服务','发布技能',['摄影','设计','编程'],['技能名称','服务分类','服务区域','服务介绍','可预约时段','服务价格'],['填写技能名称','选择标签','选择区域','描述服务内容','添加时段','¥ 0.00'],'请明确服务范围、交付内容和预约时段','发布技能卡'],
 ['闲置物品','发布闲置',['教材','数码','生活用品'],['商品名称','商品分类','商品成色','商品描述','交付方式','出售价格'],['填写商品名称','选择分类','选择成色','描述使用情况','见面或自提','¥ 0.00'],'请如实说明成色与瑕疵，勿发布个人联系方式','发布闲置'],
 ['校园墙','发布动态',['分享','吐槽','求助'],['动态标题','话题','正文','可见范围'],['填写动态标题','选择话题','分享校园生活','本校可见'],'仅发布校园相关内容，请尊重他人隐私','确认发布']
]
const esc=s=>String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;')
function publish(){
 const [type,name,tags,fields,samples,help,btn]=forms[tab]
 return title(pages.publish,action('版本记录','versions','logs')+action('保存草稿','save')+action('预览发布','preview','upload','primary'))+
 `<div class="split editgrid"><section class="card pub">
 ${tabs(forms.map(f=>f[0]),tab)}
 ${label('发布分类',link('编辑分类','categories'))}<div class="tags">${tags.map(t=>badge(esc(t))).join('')}</div>
 ${label('表单字段','<span>点击编辑可调整字段名称和提示</span>')}
 ${table(['排序','字段名称','输入方式','提示 / 默认值','填写规则','操作'],fields.map((f,i)=>[
 '0'+(i+1),esc(f),i===0?'单行文本':i===3&&tab!==3?'多行文本':i===5?'金额':i===4&&tab===0?'时长':'选择器',esc(samples[i]),i===3&&tab===0?'选填':badge('必填','gray'),link('编辑','field:'+i)]),'dense')}
 <div class="labeltext"><strong>发布提示</strong><small>同步预览</small></div>
 <input class="helptext" aria-label="发布提示" maxlength="40" value="${esc(help)}">
 <div class="pubfoot">${icon('roles',16)} 价格校验、隐私范围与身份限制由平台统一执行。</div></section>
 <section class="card preview">${label('实时预览',badge('学生端'))}${phone(`<div class="mtitle navtitle">${icon('left',16)}${name}</div><div class="mnav categories">${tags.map(x=>`<span>${esc(x)}</span>`).join('')}</div>
 <h3 class="demo-title">${esc(samples[0])}</h3><p id="mobileHelp">${esc(help)}</p>${fields.slice(1,tab===3?4:5).map((f,i)=>`<div class="row mobilefield"><strong>${esc(f)}</strong><span>${esc(samples[i+1])} ${icon('right',12)}</span></div>`).join('')}
 ${tab!==3?`<div class="reward">${esc(fields[5])}<strong>${esc(samples[5])}</strong>${sim}</div>`:''}
 <div class="mobilebtn">${btn}</div>`)}
 <p class="muted center">当前预览 · ${type}</p></section></div>`
}
const posts=[
 ['高等数学教材','闲置物品','textbook','疑似重复发布','待审核'],['校园写真 · 毕业季','技能服务','leaf','用户举报','待审核'],['图书馆取书','跑腿任务','book','交接信息核查','核查中'],['晚霞里的校园','校园墙','sun','无异常','展示中'],['头戴式耳机','闲置物品','audio','描述与实物不符','已下架'],['校园单车','闲置物品','bike','价格异常','待审核'],['快递代取','跑腿任务','parcel','用户举报','核查中']
]
const coupons=[
 ['教材优惠券','闲置交易',4,30,'东校区',500,326,184,'投放中'],['摄影体验券','付费技能',2,12,'全校区',300,218,132,'投放中'],['校园跑腿券','校园跑腿',1,5,'西校区',1000,856,604,'投放中'],['期末助力券','校园跑腿',2,8,'全校区',400,0,0,'待投放'],['新生体验券','付费技能',3,15,'全校区',500,483,421,'已结束']
]
function content(){
 const rows=posts.map(([t,k,imgKey,why,s],i)=>[`<div class="flex">${img(imgKey,'thumbpost')}${cell(t,'FB2612190'+(18-i))}</div>`,k,people[i],school[i%2],why,status(s),detail(i,'查看内容')]).filter(r=>!tab||r[1]===forms[tab-1][0])
 return title(pages.content,action('发布页配置','publish','publish'))+counts([['待审核','16','content','amber'],['校方核查中','5','search'],['今日下架','12','cases','red'],['今日已处理','86','roles','green']])+listing(['发布内容 / 编号','类型','发布人','校区','关注原因','当前状态','操作'],rows,'搜索内容标题或编号',[['审核状态','待审核','核查中','展示中','已下架'],['全部校区',...school]],['全部内容',...forms.map(f=>f[0])])
}
function coupon(){
 const rows=coupons.map(([n,k,x,min,school,t,r,u,state],i)=>[`<div class="flex"><span class="ticket">¥${x}</span>${cell(n,`满 ${min} 元可用`)}</div>`,k,school,`${r} / ${t}`,`<div class="couponmeter">${u} <small>(${r?(u*100/r).toFixed(1):0}%)</small><div class="meter"><i style="width:${r?u*100/r:0}%"></i></div></div>`,money(x*u),status(state),detail(i,'查看规则')])
 return title(pages.coupon,sim+action('新建优惠券','newcoupon','plus','primary'))+counts([['当前投放','3 种','coupon'],['累计领取','1,883 张','download'],['累计核销','1,341 张','content'],['平台补贴','¥2,867.00','wallet']])+listing(['优惠券 / 门槛','适用范围','适用校区','已领 / 总量','核销数 / 核销率','模拟补贴','状态','操作'],rows,'搜索优惠券名称',[['全部校区',...school],['全部状态','投放中','待投放','已结束']],[],go('轮播图管理','banner'),hint('每单自动抵扣一张最优惠的券。配送费不参与门槛和抵扣，平台补足差额。'))
}
const flow=(rows)=>`<div class="flow">${rows.map(([a,b])=>`<div><strong>${a}</strong><span>${b}</span></div>`).join('')}</div>`
const pairs=rows=>`<div class="pairs">${rows.map(([a,b])=>`<div class="row"><span>${a}</span><strong>${b}</strong></div>`).join('')}</div>`
const field=(k,v='',max=40)=>`<label class="field">${k}<input value="${esc(v)}" maxlength="${max}"></label>`
const choices=(k,arr,i=0)=>`<label class="field">${k}${options(arr,i)}</label>`
const reason=(k='操作理由')=>`<label class="field">${k}<textarea rows="3" placeholder="填写具体情况与处理依据"></textarea></label>`
function wallet(){
 return title(pages.wallet,sim+action('登记差异','report','plus','primary'))+`<div class="split moneygrid">
 <section class="card">
 ${label('按业务编号核查',badge('只读'))}
 <div class="flex keylookup"><div class="search">${icon('search',16)}<input value="${orderNo(1)}" readonly></div>${action('核查示例','lookup','','primary')}</div>
 <div class="row infohead">${img('textbook','thumbpost')}${cell('高等数学教材','闲置交易　·　跑腿配送')}${status('配送中')}</div>
 ${pairs([['商品原价','¥30.00'],['关联配送费','¥5.00'],['教材优惠券','− ¥4.00'],['买家已冻结','¥31.00'],['平台待补贴','¥4.00']])}
 ${hint('确认收货后，卖家收取 30 元，配送员收取 5 元。')}
 ${label('关联记录')}${table(['业务编号','业务类型','模拟金额','状态'],[[orderNo(1),'闲置货款','¥26.00',badge('已冻结','blue')],[orderNo(8),'配送费','¥5.00',badge('已冻结','blue')],['YH261204','平台补贴','¥4.00',badge('待结算','amber')]],'dense')}</section>
 <section class="card">${label('核查结果')}${hint('冻结金额与订单明细一致')}${pairs([['应冻结','¥31.00'],['实际冻结','¥31.00'],['差异金额','¥0.00']])}
 ${label('资金进度')}${flow([['配送员已取货','12-19 23:54　等待买家确认收货'],['锁定平台补贴','12-19 23:32　教材优惠券'],['买家付款冻结','12-19 23:32　模拟余额']])}
 ${hint('仅查看本笔业务关联记录。管理员无权直接修改余额。','warn')}${action('待核查工单（3）','tickets','list')}</section></div>`
}
const campusData=[
 ['图书馆','东校区','教学区','楼栋'],['第一食堂','东校区','生活区','楼栋'],['钟楼广场','东校区','公共区','公共场所'],['教学楼 A 栋','西校区','教学区','楼栋'],['运动场','西校区','运动区','公共场所'],['学生公寓','东校区','宿舍区','楼栋']
]
const tagsList=[['摄影','艺术创作'],['设计','艺术创作'],['编程','计算机'],['英语口语','语言学习'],['自行车维修','生活技能']]
const filterWords=[['代考','学术违规'],['代写作业','学术违规'],['刷单返利','交易风险'],['违规代办','校园安全']]
function catalog(){
 const lists=[campusData,tagsList,filterWords]
 const heads=[['名称','所属校区','区域','场所类型'],['技能标签','所属分类'],['过滤词','适用情形']]
 const kind=['地点','标签','过滤词'][tab]
 return title(pages.campus,action('新增'+kind,'newitem','plus','primary'))+`<section class="card campusintro"><h3>武汉职业技术大学</h3><p>东校区　 /　 西校区</p><span>停用${kind}后，历史记录保留原名称。</span>${img('hall')}</section>`+
 listing([...heads[tab],'状态','更新时间','操作'],lists[tab].map((r,i)=>[...r,status('启用中'),'2026-12-'+(19-i),link('编辑','detail:'+i)]),'搜索'+kind,tab?[]:[['全部校区',...school]],['校区与楼栋','技能标签','过滤词'])
}
const rolesList=['校级管理员','名册管理员','内容审核员','申诉裁定员','钱包核查员','运营专员']
const roleSet=[[0,1,2,3,4,5,6,7,8,9],[0,1],[2,3],[4,5],[6],[7,8,9]]
const permissionList=[['学生管理','导入名册','预检文件、提交名册并查看批次'],['学生管理','账号限制','限制新增业务或恢复权限'],['内容管理','公开内容审核','管理跑腿、技能、闲置和校园墙'],['内容管理','发布页配置','维护分类、表单字段及提示'],['订单管理','查看订单','查询本校业务摘要'],['订单管理','处理申诉','查看关联证据、记录裁定结果'],['钱包核查','按单核查','查看相关流水，登记差异'],['平台运营','活动与优惠券','编辑轮播图及优惠券规则'],['平台运营','校内基础数据','维护区域、楼栋和基础字典'],['平台运营','数据大屏','查看本校汇总指标']]
function roles(){
 return title(pages.roles,action('新建角色','newrole','plus','primary'))+
 `<div class="split rolegrid"><section class="card">${label('校级角色','<span>6 个角色</span>')}${rolesList.map((name,i)=>`<button class="row roleitem ${tab===i?'selected':''}" data-act="tab:${i}">${icon('roles',18)}<span>${name}</span><small>${[2,4,5,3,2,4][i]} 人</small></button>`).join('')}</section>
 <section class="card">${label(rolesList[tab]+' · 业务权限',action('预览变更','rolesave','roles','primary'))}
 ${hint('权限只在本校生效。私聊、个人完整账单、直接修改余额及信用分均不在授权范围内。')}
 ${table(['模块','权限','范围','授权'],permissionList.map((r,i)=>[...r,`<input type="checkbox" aria-label="${r[1]}" ${roleSet[tab].includes(i)?'checked':''}>`]),'permissions')}</section></div>`
}
const audits=[
 ['23:42','林老师','名册导入','预检新生名册','第 03 批','预检失败','共 628 行，3 条异常，未写入名册'],
 ['23:25','吴老师','内容审核','下架闲置商品','FB261219014','已处理','描述与实物不符，关联订单已转入核查'],
 ['22:54','张老师','活动运营','调整轮播顺序','书香校园','已处理','序号 2 调整为 1'],
 ['21:32','李老师','申诉处理','请求补充材料','SP26121906','已处理','待核查技能交付情况'],
 ['19:55','周老师','账号管理','限制新增业务','2024****70','已处理','限制期限 7 天，保留履约和申诉渠道'],
 ['18:20','吴老师','基础数据','更新楼栋信息','图书馆','已处理','更新公共地点名称'],
 ['16:43','张老师','活动运营','发布优惠券','教材优惠券','已处理','教材满 30 减 4 元，每人限领 1 张'],
 ['14:20','林老师','名册导入','导入新生名册','DR26121902','已处理','导入 800 条记录']
]
function logs(){
 const rows=audits.map(([t,u,m,a,n,s],i)=>[d+'　'+t,u,m,a,n,status(s),detail(i)])
 return title(pages.logs,action('导出当前列表','export','download'))+listing(['操作时间','操作人','模块','操作','对象','结果','记录'],rows,'搜索操作人、编号或对象',[['全部模块',...new Set(audits.map(a=>a[2]))],['全部结果','预检失败','已处理']],[],badge('只读'))
}
function login(){
 return `<div class="login"><div class="loginart">${brand()}<div><h1>同窗集 · 校级管理系统</h1><p>武汉职业技术大学</p></div><img src="campus.png" alt="校园示意图"></div><div class="loginform"><div>
 <h1>管理员登录</h1><p class="muted">请使用学校分配的管理账号</p><label class="field">管理账号<div class="search">${icon('user')}<input readonly value="演示管理员"></div></label>
 <label class="field">登录密码<div class="search">${icon('lock')}<input readonly value="••••••••••"></div></label>${action('进入演示工作台','home','','primary')}
 <div class="row"><span class="muted">原型演示 · 无需输入密码</span>${go('数据大屏','screen')}</div>
 </div></div></div>`
}
function render(){
 const html=({home:overview,screen:board,import:roster,users,orders,cases,banner:banners,publish,content,coupon,wallet,campus:catalog,roles,logs,login})[route]()
 root.innerHTML=(route==='screen'||route==='login')?html:shell(html)
 document.title=pages[route]+' · 同窗集管理端原型'
}
function navigate(){
 const path=location.hash.slice(1)
 route=routes.includes(path)?path:'screen'
 tab=0
 closeLayer()
 render()
 window.scrollTo(0,0)
}
function closeLayer(){overlay.innerHTML='';document.body.classList.remove('locked')}
function layer(name,html,buttons='',drawer=false){
 overlay.innerHTML=`<div class="shade ${drawer?'draw':''}"><section class="panel" role="dialog" aria-label="${name}"><div class="row panelhead"><h2>${name}</h2><button aria-label="关闭" data-act="close">${icon('x',23)}</button></div><div class="panelbody">${html}</div><div class="panelbuttons">${action(buttons?'取消':'关闭','close')}${buttons}</div></section></div>`
 document.body.classList.add('locked')
}
let hide
function toast(s='原型操作完成，仅用于本次演示'){
 clearTimeout(hide)
 const el=document.querySelector('#toast')
 el.textContent=s
 el.className='show'
 hide=setTimeout(()=>el.className='',2400)
}
function showDetail(i){
 if(route==='orders'){
   const [n,k,s,a,disc,fee,time,from,to]=orderList[i]
   const item=i===1||i===8, lead=i===1, elapsed=i===0||item
   const info=[['订单编号',orderNo(i)],['业务类型',kinds[k]],['发起人',people[from]],[['接单人','服务方','卖家','配送员'][k],people[to]||'等待接单']]
   if(lead)info.push(['配送员',people[1]])
   const bill=[[['跑腿报酬','服务价格','商品金额','配送费'][k],money(a)]]
   if(fee)bill.push(['配送费',money(fee)])
   if(disc)bill.push(['优惠券抵扣',`− ${money(disc)}`])
   bill.push([k===3?'随闲置主单冻结':s==='已完成'?'实付':s==='已取消'?'已解冻':'已冻结',`<b class="price">${money(a+fee-disc)}</b>`])
   const steps=elapsed?(item?[['配送员已取货','23:54'],['配送员已接单','23:41']]:[['发布者确认完成','23:56'],['接单人提交交付','23:51'],['接单人已接单','23:40']]):(s==='待接单'?[]:[[s,'当前状态']])
   layer('订单详情',`<div class="row infohead">${item?img('textbook','thumbpost'):chip('orders')}${cell(n,'2026-12-19 '+time)}${status(s)}</div>${pairs(info)}
   ${item?`<div class="row related">${icon('layers',18)}${lead?'关联配送单':'关联闲置主单'}${detail(lead?8:1,orderNo(lead?8:1)+'　›')}</div>`:''}
   ${label('费用明细',sim)}${pairs(bill)}
   ${lead?hint('平台补贴 4 元。确认收货后，卖家收取 30 元，配送员收取 5 元。'):k===3?hint('配送费随闲置主单结算，不重复扣款。'):''}
   ${label('订单进度')}${flow([...steps,['提交订单',time]])}`,s==='申诉中'?action('进入申诉处理','cases','','primary'):action('查看订单列表','close','','primary'),true)
 }else if(route==='users'){
   layer('账号详情',`<div class="row infohead">${pic(i)}${cell(people[i],studentID(i))}${status(userStatus(i))}</div>`+pairs([['所属院系',names[i%6]],['所在校区',school[i%2]],['身份核验',userStatus(i)==='待核验'?'未核验':'已认证'],['账号状态',userStatus(i)]])+hint('限制期间保留原有履约、申诉和本人资金处理通道。'),userStatus(i)==='待核验'?'':action(limits.includes(i)?'解除限制':'限制账号','limit:'+i,'','danger'),true)
 }else if(route==='cases'){
   const [id,n,k,r,u,s,t]=complaints[i]
   const opts=k==='关联配送'?['继续履约','确认退货，运费全退','确认退货，运费全付配送员']:['继续履约','确认履约','取消并解冻']
   layer('申诉处理',`<div class="row infohead">${chip('cases','amber')}${cell(n,id)}${status(s)}</div>`+pairs([['业务类型',k],['发起方',u],['提交时间',d+' '+t],['申诉原因',r]])+label('本案相关证据')+hint('仅限当事人提交的关联材料，不开放完整私聊。')+flow([[u+' 提交情况说明',r],['订单记录','暂停履约并保留冻结']])+choices('拟处理结果',opts)+reason('处理依据与责任说明'),action('请求补充材料','simulate')+action('复核处理意见','review','','primary'),true)
 }else if(route==='content'){
   const [n,k,f,r,s]=posts[i]
   layer('发布内容审核',`<div class="row infohead">${img(f,'thumbpost')}${cell(n,k)}${status(s)}</div>`+pairs([['发布人',people[i]],['发布校区',school[i%2]],['关注原因',r]])+hint('下架保留原有订单。已售闲置暂停履约并进入核查，待接技能预约将取消并原路解冻。','warn')+reason('处理理由'),action('下架复核','review','','danger')+action('记录审核意见','review','','primary'),true)
 }else if(route==='coupon'){
   const [n,k,x,min,zone,t,r,u,s]=coupons[i]
   layer('优惠券详情',`<div class="row infohead">${chip('coupon')}${cell(n,`满 ${min} 元减 ${x} 元`)}${status(s)}</div>`+pairs([['适用范围',k],['适用校区',zone],['发行总量',t],['每人限领','1 张'],['已领取',r],['已核销',u],['累计模拟补贴',money(x*u)]])+hint('每单最多使用一张，至少保留 0.01 元实付。取消后补贴撤销，未过期的券退回。'))
 }else if(route==='logs'){
   const [t,u,m,a,n,s,r]=audits[i]
   layer('操作记录',pairs([['操作时间',d+'　'+t],['操作人',u],['操作模块',m],['操作类型',a],['对象',n],['结果',status(s)]])+hint(r))
 }else if(route==='campus') editCatalog(i)
}
const accept=(text='确定',act='simulate')=>action(text,act,'','primary')
function editCatalog(i){
 const row=[campusData,tagsList,filterWords][tab][i]||[]
 layer((row.length?'编辑':'新增')+['校内地点','技能标签','过滤词'][tab],field('名称',row[0])+field(['校区','所属分类','适用情形'][tab],row[1])+(tab?'':field('区域',row[2]))+choices('状态',['启用','停用'])+reason(),accept('预览保存'))
}
function editBanner(i){
 const a=ads[i]||['新学期活动','校园活动预告','hall','查看活动','校园活动','全校区','草稿','01.01','01.15']
 layer(ads[i]?'编辑轮播图':'新增轮播图',`${ads[i]?creative(i):hint('可选择校园插画和跳转内容。')}${field('轮播标题',a[0],6)}${field('副标题',a[1],12)}${choices('封面插画',['图书馆','教学楼','单车','钟楼','绿地'],['lake','hall','delivery','clock','garden'].indexOf(a[2]))}
 <div class="split">${choices('投放校区',['全校区',...school],['全校区',...school].indexOf(a[5]))}${choices('状态',['草稿','待投放','投放中','已下架','已结束'],['草稿','待投放','投放中','已下架','已结束'].indexOf(a[6]))}</div>
 ${field('跳转活动或优惠券',a[4])}<div class="split">${field('开始日期',a[7])}${field('结束日期',a[8])}</div>`,accept('保存示例','adconfirm:'+i),true)
}
function filter(){
 const f=document.querySelector('#filter')
 if(!f)return
 const terms=[f.querySelector('input').value.trim(),...[...f.querySelectorAll('select')].map(s=>s.selectedIndex?s.value:'')].filter(Boolean)
 const records=[...document.querySelectorAll('.listing tbody tr')]
 const found=records.filter(tr=>{tr.hidden=!terms.every(t=>tr.textContent.toLowerCase().includes(t.toLowerCase()));return !tr.hidden}).length
 document.querySelector('.listing .empty').hidden=found>0
 document.querySelector('#visible').textContent=found
}
function download(key){
 const content=[...document.querySelectorAll('tr:not([hidden])')].map(tr=>[...tr.children].slice(0,key==='export'?-1:undefined).map(c=>c.innerText.replaceAll('\n',' ').replaceAll(',',' ')).join(',')).join('\r\n')
 const a=document.createElement('a')
 a.href=URL.createObjectURL(new Blob(['\uFEFF',content],{type:'text/csv;charset=utf-8'}))
 a.download=key==='errcsv'?'预检错误示例.csv':pages[route]+'示例.csv'
 a.click()
 setTimeout(()=>URL.revokeObjectURL(a.href),500)
}
function handle(act){
 const [key,arg]=act.split(':')
 const i=Number(arg)
 const vals=[...overlay.querySelectorAll('input, select')].map(input=>input.value.trim())
 const form=forms[tab]
 if(routes.includes(key)){
   closeLayer()
   if(route===key)navigate()
   else location.hash=key
   return
 }
 switch(key){
  case 'menu': collapsed=!collapsed;return render()
  case 'tab': tab=i;return render()
  case 'trend': period=i;return render()
  case 'ad': ad=i;return render()
  case 'adprev': case 'adnext': ad=(ad+ads.length+(key==='adprev'?-1:1))%ads.length;return render()
  case 'batch': batch=i;return render()
  case 'find': return filter()
  case 'reset': document.querySelector('#filter').reset();return filter()
  case 'errcsv': case 'export':return download(key)
  case 'full': return (document.fullscreenElement?document.exitFullscreen():document.documentElement.requestFullscreen()).catch(()=>toast('请按 F11 切换全屏'))
  case 'close':return closeLayer()
  case 'profile':return layer('林老师 · 校级管理员',pairs([['所属学校','武汉职业技术大学'],['使用环境','本地原型 · 虚构数据']]),action('角色与权限','roles')+action('查看登录页','login','','primary'))
  case 'zone':return layer(zones[i][0]+' · 订单分布',pairs([['今日新增',zones[i][1]+' 单'],['校内占比',(zones[i][1]*100/1286).toFixed(1)+'%'],['区域排名','第 '+(i+1)+' 名']])+hint('按区域汇总，不显示个人定位及交接详情。'),accept('打开订单管理','orders'))
  case 'detail':return showDetail(i)
  case 'limit':return layer(limits.includes(i)?'解除账号限制':'限制新增业务',pairs([['学生',people[i]],['学号',studentID(i)]])+(limits.includes(i)?'':choices('限制时长',['1 天','3 天','7 天','30 天']))+reason()+hint('学生仍可处理已有订单、提起申诉和使用本人资金。','warn'),accept('确认演示','applylimit:'+i))
  case 'applylimit':
   if(!overlay.querySelector('textarea').value.trim())return toast('请填写操作理由')
   limits=limits.includes(i)?limits.filter(n=>n!==i):[...limits,i]
   closeLayer();render();return toast()
  case 'takeoff':return layer('下架轮播图',hint('下架后，示例轮播图「'+ads[i][0]+'」将停止展示。已领取的优惠券按原规则使用。','warn')+reason(),accept('确认下架','unpublish:'+i))
  case 'unpublish':
   if(!overlay.querySelector('textarea').value.trim())return toast('请填写操作理由')
   ads[i][6]='已下架';closeLayer();render();return toast('示例轮播已下架')
  case 'adnew':return editBanner(ads.length)
  case 'adedit':ad=i;render();return editBanner(i)
  case 'adconfirm':
   if(vals.some(v=>!v))return toast('请填写完整的轮播信息')
   ads[i]=[vals[0],vals[1],['lake','hall','delivery','clock','garden'][['图书馆','教学楼','单车','钟楼','绿地'].indexOf(vals[2])],vals[5].includes('券')?'领券':'查看活动',vals[5],vals[3],vals[4],vals[6],vals[7]].map(esc)
   ad=i;closeLayer();render();return toast('轮播预览已更新，仅本次演示可见')
  case 'sort':return layer('调整展示顺序',ads.map(([n],j)=>`<div class="row sort">${j+1}　${n}${j?link('上移','move:'+j):badge('首位')}</div>`).join(''))
  case 'move':[ads[i-1],ads[i]]=[ads[i],ads[i-1]];ad=i-1;render();return handle('sort')
  case 'field':return layer('编辑表单字段',field('字段名称',form[3][i],8)+field('提示 / 默认值',form[4][i],12)+hint('仅调整页面展示，必填规则及隐私设置保持不变。'),accept('应用到预览','setfield:'+i))
  case 'categories':return layer('编辑发布分类',form[2].map((t,j)=>field('分类 '+(j+1),t,5)).join(''),accept('应用到预览','settags'))
  case 'settags':case 'setfield':
   if(vals.some(v=>!v))return toast('请填写完整信息')
   if(key==='settags')form[2]=vals
   else {form[3][i]=vals[0];form[4][i]=vals[1]}
   closeLayer();render();return toast('预览已更新')
  case 'versions':return layer('发布页版本记录',flow([['V1.3　当前版本','2026-12-18　调整隐私提示'],['V1.2','2026-12-08　新增闲置分类'],['V1.1','2026-11-30　更新跑腿任务名称']]))
  case 'save':return toast('草稿已保留在当前预览中，刷新后重置')
  case 'preview':return layer('预览发布',pairs([['发布页面',form[0]],['字段数量',form[3].length],['分类',form[2].map(esc).join('、')]])+hint('演示仅影响本地预览，不会发布到学生端。'),accept('确认演示'))
  case 'newcoupon':return layer('新建优惠券',field('优惠券名称','迎新跑腿券')+choices('适用范围',kinds.slice(0,3))+choices('投放校区',['全校区',...school])+`<div class="split">${field('满减门槛（元）','5.00')}${field('优惠金额（元）','1.00')}${field('发行总量','500')}${field('每人可领','1')}</div>`+field('有效期','2027.01.01 – 2027.01.31')+hint('模拟金额，仅供演示。配送费不参与门槛和抵扣。'),accept('预览发放'),true)
  case 'newitem':return editCatalog(-1)
  case 'newrole':return layer('新建角色',field('角色名称')+choices('初始权限模板',rolesList)+reason(),accept('预览保存'))
  case 'rolesave':return layer('权限变更预览',pairs([['角色',rolesList[tab]],['勾选权限',document.querySelectorAll('.permissions input:checked').length+' 项']])+hint('原型只预览配置，不会修改任何管理员的实际权限。'),accept('完成'))
  case 'lookup':return toast('该示例订单的冻结金额一致，差异为 0.00 元')
  case 'report':return layer('登记核查差异',field('业务编号',orderNo(1))+reason('差异说明')+hint('登记后生成核查工单，不会修改钱包余额。'),accept('预览工单'))
  case 'tickets':return layer('待核查工单',flow([['HC26003　退券记录复核','今天 19:28'],['HC26002　配送费解冻核查','今天 16:07'],['HC26001　确认收货后补贴核对','昨天 22:07']]))
  case 'review':
   if(!overlay.querySelector('textarea').value.trim())return toast('请填写处理依据')
   return layer('操作复核',hint('这是本地操作预览，不会变更订单、内容状态或资金。')+pairs([['提交人','林老师'],['操作类型',pages[route]]]),accept('完成演示'))
  case 'simulate':closeLayer();return toast('演示已完成，未向服务器提交数据')
 }
}
document.addEventListener('click',e=>{
 const btn=e.target.closest('[data-act]')
 if(btn){e.preventDefault();handle(btn.dataset.act)}
 else if(e.target.classList.contains('shade'))closeLayer()
})
document.addEventListener('input',e=>{
 if(e.target.matches('.helptext')){
  forms[tab][5]=e.target.value
  document.getElementById('mobileHelp').textContent=e.target.value
 }
 if(e.target.closest('#filter'))filter()
})
document.addEventListener('submit',e=>{e.preventDefault();filter()})
document.addEventListener('keydown',e=>{if(e.key==='Escape')closeLayer()})
window.addEventListener('hashchange',navigate)
navigate()

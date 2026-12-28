export function statusInset(): number {
  return uni.getWindowInfo().statusBarHeight ?? 0
}

function pad(n: number): string {
  return (n < 10 ? '0' : '') + n.toString()
}

export function shortDate(value: string): string {
  const d = new Date(value)
  return d.getFullYear().toString() + '.' + pad(d.getMonth() + 1) + '.' + pad(d.getDate())
}

export function stamp(value: string): string {
  const d = new Date(value)
  const prefix = shortDate(value) == shortDate(new Date().toISOString()) ? '' : pad(d.getMonth() + 1) + '-' + pad(d.getDate()) + ' '
  return prefix + pad(d.getHours()) + ':' + pad(d.getMinutes())
}

export function avatar(code: string): string {
  return '/static/campus/' + (code == 'book' || code == 'sun' ? code : 'leaf') + '.jpg'
}

// 当前商品没有卖家照片，按标题选择分类示意图。
export function thumbnail(title: string): string {
  let key = 'parcel'
  if (/教材|课本|书|试卷|笔记/.test(title)) key = 'textbook'
  else if (/耳机|耳麦/.test(title)) key = 'audio'
  else if (/自行车|单车/.test(title)) key = 'bike'
  else if (/台灯|阅读灯/.test(title)) key = 'lamp'
  return '/static/campus/' + key + '.jpg'
}

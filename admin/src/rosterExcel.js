import { read, utils, write } from 'xlsx'
import { maxStudents, rosterHeader as header } from './rosterLimits.js'

const signatures = {
  xlsx: [0x50, 0x4b, 0x03, 0x04],
  xls: [0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1]
}

async function firstSheet(file) {
  const type = file.name.split('.').pop().toLowerCase()
  try {
    const bytes = new Uint8Array(await file.arrayBuffer())
    // 解析器也接受纯文本，先核对容器，避免将改名的 CSV 当作 Excel。
    if (signatures[type]?.every((value, i) => bytes[i] === value)) {
      const book = read(bytes, { sheets:0, cellDates:true, cellHTML:false, cellFormula:true })
      const sheet = book.Sheets[book.SheetNames[0]]
      if (sheet && (type === 'xls' || book.bookType === 'xlsx')) return sheet
    }
  } catch {
    // 不向页面或日志转发可能包含名册内容的解析异常。
  }
  throw new Error('无法读取 Excel 工作簿，请检查格式、文件完整性及是否已加密')
}

function cellValue(cell, column) {
  if (cell.f != null || cell.F != null) return {code:'formula_cell'}
  if (cell.t === 'n' && column === 4) return {code:'numeric_document'}
  if (cell.t === 'n' && [0,1,5,7].includes(column)) {
    // 保留 Excel 补零格式。超过 15 位的数值无法可靠还原。
    if (!Number.isSafeInteger(cell.v) || cell.v < 0 || cell.v >= 1e15)
      return {code:column===1?'numeric_student':'invalid_cell'}
    return {text:/^\d+$/.test(cell.w) ? cell.w : String(cell.v)}
  }
  if (typeof cell.v !== 'string' || cell.t === 'e') return {code:'invalid_cell'}
  if (/[\x00-\x1f]/.test(cell.v)) return {code:'multiline_cell'}
  return {text:cell.v.trim()}
}

function quote(value) {
  return /[",]/.test(value) ? '"' + value.replaceAll('"','""') + '"' : value
}

export async function parseRoster(file) {
  const sheet = await firstSheet(file)
  // 只遍历有内容的单元格，忽略模板中预设文本格式的空白区域。
  const rows = new Map()
  for (const [address, cell] of Object.entries(sheet)) {
    if (address.startsWith('!')) continue
    if (cell.f == null && cell.F == null && String(cell.v ?? '').trim() === '') continue
    const {r,c} = utils.decode_cell(address)
    if (!rows.has(r)) rows.set(r, {fields:header.map(()=>'')})
    const row = rows.get(r)
    if (c >= header.length) {
      row.code = 'extra_column'
      continue
    }
    const {text,code} = cellValue(cell,c)
    if (code) row.code ??= code
    else row.fields[c] = text
  }
  const first = rows.get(0)
  if (!first || first.code || header.some((name,i) => name !== first.fields[i]))
    return {issues:[{line:1,code:'invalid_header'}]}
  if (rows.size === 1) throw new Error('名册中没有学生，请在表头下方填写数据')

  const lines = [], issues = []
  let count = 0
  for (const [r,row] of [...rows].sort(([a],[b]) => a-b)) {
    if (r > 0 && ++count > maxStudents) {
      issues.push({line:r+1,code:'too_many_rows'})
      break
    }
    if (row.code) issues.push({line:r+1,code:row.code})
    // 空行保留其位置，服务端预检与确认返回的文件行号和 Excel 一致。
    lines[r] = row.fields.map(quote).join(',')
  }
  return {csv:lines.join('\n'),issues}
}

function workbook(sheet, title, type) {
  const book = utils.book_new()
  utils.book_append_sheet(book,sheet,title)
  return write(book,{type:'array',bookType:type,compression:true})
}

export function rosterTemplate(type) {
  const rows = Array.from({length:maxStudents}, () =>
    header.map(() => ({t:'s',v:'',z:'@'})))
  const sheet = utils.aoa_to_sheet([header,...rows])
  sheet['!cols'] = [14,20,16,10,25,19,26,24].map(wch=>({wch}))
  return workbook(sheet,'学生名册',type)
}

export function downloadExcel(type, issues = null) {
  let data, name
  if (issues) {
    const sheet = utils.aoa_to_sheet([['文件行号','异常原因'],...issues])
    sheet['!cols'] = [{wch:14},{wch:68}]
    name = '名册预检错误'
    data = workbook(sheet,name,type)
  } else {
    name = '学生名册模板'
    data = rosterTemplate(type)
  }
  saveFile(data,name,type)
}

function saveFile(data,name,type) {
  const mime = type === 'xls' ? 'application/vnd.ms-excel' :
    'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
  const url = URL.createObjectURL(new Blob([data],{type:mime}))
  const link = document.createElement('a')
  link.href = url
  link.download = name + '.' + type
  link.click()
  setTimeout(() => URL.revokeObjectURL(url),1000)
}

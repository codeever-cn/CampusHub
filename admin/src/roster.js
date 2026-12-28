import { maxStudents, maxRosterMB, maxRosterBytes, rosterHeader } from './rosterLimits.js'

const hints = {
  invalid_credentials: '账号或密码错误',
  invalid_session: '登录已过期，请重新登录',
  forbidden: '没有名册导入权限，请联系学校管理员',
  invalid_input: '请检查文件大小、格式及数据行',
  invalid_header: '表头请按模板顺序填写'+rosterHeader.join('、'),
  invalid_row: '请检查列数、姓名、学号和证件号格式',
  invalid_year: '入学年份请填写四位年份',
  invalid_gender: '性别请填写男或女',
  invalid_phone: '请检查电话号码格式',
  invalid_department: '院系不能为空，最多 64 个字',
  invalid_class: '班级不能为空，最多 64 个字',
  extra_column: '名册仅支持模板中的八列，请删除多余内容',
  numeric_document: '身份证号请设为文本，并从原始资料重新录入全部 18 位',
  numeric_student: '学号可能已丢失精度，请设为文本并重新录入原学号',
  formula_cell: '请移除公式并填写原始文本',
  multiline_cell: '单元格不能包含换行或控制字符',
  invalid_cell: '请使用文本填写，检查日期、布尔值或错误单元格',
  too_many_rows: `每批最多 ${maxStudents.toLocaleString('zh-CN')} 人，请分批导入`,
  duplicate_row: '学号或证件号重复',
  roster_conflict: '与已有名册冲突，未写入任何记录',
  rate_limited: '请求过于频繁，请稍后再试'
}

export function errorText({ code, line }) {
  return (Number.isInteger(line) ? '第 ' + line + ' 行：' : '') +
    (Object.hasOwn(hints, code) ? hints[code] : '操作失败，请稍后重试')
}

export async function readRoster(file) {
  if (!file?.size || file.size > maxRosterBytes || !/\.xlsx?$/i.test(file.name))
    throw new Error(`请选择不超过 ${maxRosterMB} MB 的非空 Excel 文件（.xlsx 或 .xls）`)
  const { parseRoster } = await import('./rosterExcel.js')
  const { csv, issues } = await parseRoster(file)
  if (issues.length) {
    throw Object.assign(new Error(errorText(issues[0])), {issues})
  }
  if (new TextEncoder().encode(JSON.stringify({csv,preview:false})).length > maxRosterBytes)
    throw new Error(`名册转换后的内容超过 ${maxRosterMB} MB，请移除多余空行或分批导入`)
  return csv
}

export async function post(path, data, token, key) {
  const headers = { 'Content-Type': 'application/json' }
  if (key) headers['Idempotency-Key'] = key
  if (token) headers.Authorization = 'Bearer ' + token
  try {
    const response = await fetch('/api/v2/' + path, {
      method: data == null ? 'GET' : 'POST', headers, body: data == null ? undefined : JSON.stringify(data), signal: AbortSignal.timeout(15000)
    })
    if (response.status === 204) return {}
    const body = await response.json()
    if (!response.ok) throw Object.assign(new Error(errorText(body)), { status:response.status, line:body.line, code:body.code, issues:body.issues })
    return body
  } catch (error) {
    if (error.status) throw error
    throw new Error('服务暂不可用，请检查连接后重试')
  }
}

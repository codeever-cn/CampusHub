import test from 'node:test'
import assert from 'node:assert/strict'
import { menuFor, csv, price } from '../src/console.js'

test('无权限不显示业务入口，统计和名册权限独立', () => {
  assert.deepEqual(menuFor({}).map(m=>m.key), ['home','roles'])
  const visible = menuFor({canReadStatistics:true}).map(m=>m.key)
  assert.ok(visible.includes('screen'))
  assert.ok(!visible.includes('orders') && !visible.includes('import'))
  assert.ok(menuFor({canImport:true}).some(m=>m.key==='import'))
})
test('管理员账号入口需要独立权限，业务授权不能获得管理员管理权',()=>{
  assert.ok(!menuFor({canRestrict:true,canImport:true,canReadLogs:true}).some(m=>m.key==='managers'))
  assert.ok(menuFor({schoolAdmin:true,canManageAdmins:true}).some(m=>m.key==='managers'))
})
test('导出保护表格公式并保留引号与逗号',()=>{
  assert.equal(csv([['标题','实付'],[' =x,"测试"',price(3100)]]), '\uFEFF"标题","实付"\r\n"\' =x,""测试""","31.00"')
})

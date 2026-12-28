import test from 'node:test'
import assert from 'node:assert/strict'
import { read, utils, write } from 'xlsx'
import { readRoster, errorText } from '../src/roster.js'

const header = ['入学年份','学号','姓名','性别','身份证号','电话号码','院系','班级']
const record = ['2026','0001','演示甲','男','00000020000101001X','13800000001','计算机学院','软件一班']
function workbook(rows, type = 'xlsx') {
  const book = utils.book_new()
  utils.book_append_sheet(book, utils.aoa_to_sheet(rows), '名册')
  const data = write(book, {bookType:type, type:'array', compression:true})
  return new File([data], '名册.'+type.toUpperCase())
}

for (const type of ['xlsx','xls']) {
  test(type+' 保留前导零、文本证件号和空白行号，正确转义逗号和引号', async () => {
    const student = [2026,{t:'n',v:2,z:'0000'},'演示,"乙"','女','000000200001010023',13800000002,'计算机学院',2601]
    const csv = await readRoster(workbook([header,record,[],student],type))
    assert.equal(csv, header.join(',')+'\n'+record.join(',')+'\n\n2026,0002,"演示,""乙""",女,000000200001010023,13800000002,计算机学院,2601')
  })
  test(type+' 拒绝不可靠的数字证件号和超出 15 位的数字学号，不回显身份信息', async () => {
    const rows = [header,[],[2026,1002,'演示乙','男',123456789012345678],[2026,1234567890123456,'演示丙','女',record[4]]]
    await assert.rejects(readRoster(workbook(rows,type)),err=>{
      assert.match(err.message,/第 3 行.*身份证号.*文本/)
      assert.deepEqual(err.issues.map(i=>i.line),[3,4])
      assert.doesNotMatch(err.message,/演示|123456/)
      return true
    })
  })
  test(type+' 模板预设文本格式，无示例学生，录入后可导入',async()=>{
    const { rosterTemplate }=await import('../src/rosterExcel.js')
    const data=rosterTemplate(type)
    const book=read(data,{cellNF:true})
    const sheet=book.Sheets[book.SheetNames[0]]
    assert.deepEqual(utils.sheet_to_json(sheet,{header:1,range:'A1:H1'})[0],header)
    assert.equal(sheet.B2.z,'@')
    assert.equal(sheet.B10001.z,'@')
    assert.equal(sheet.E10001.z,'@')
    assert.equal(sheet.F10001.z,'@')
    assert.equal(sheet.H10001.z,'@')
    await assert.rejects(readRoster(new File([data],'blank.'+type)),/没有学生/)
    utils.sheet_add_aoa(sheet,[record],{origin:'A2'})
    const filled=write(book,{bookType:type,type:'array',compression:true})
    assert.equal(await readRoster(new File([filled],'filled.'+type)),[header,record].join('\n'))
  })
}

test('拒绝空文件、CSV 改名、格式不符与损坏的 Excel', async()=>{
  for(const file of [new File([], 'empty.xls'),new File([record.join(',')],'demo.csv'),
    new File([record.join(',')],'demo.xls'),new File([new Uint8Array([80,75,3,4])],'bad.xlsx'),
    new File([workbook([header,record])],'wrong.xls')]) {
    await assert.rejects(readRoster(file),/Excel|\.xlsx|工作簿/)
  }
})
test('校验表头、非空多余列、公式与跨行单元格',async()=>{
  await assert.rejects(readRoster(workbook([['姓名','身份证号','学号'],record])),/表头/)
  await assert.rejects(readRoster(workbook([header,[...record,'其他']])),/第 2 行.*八列/)
  await assert.rejects(readRoster(workbook([header,[...record.slice(0,7),{t:'n',v:2,f:'1+1'}]])),/第 2 行.*公式/)
  await assert.rejects(readRoster(workbook([header,[...record.slice(0,7),'演示\n甲']])),/第 2 行.*换行/)
})
test('整年级可一次导入，保留空行，超出一万人时报告实际行号',async()=>{
  const rows=Array.from({length:10000},(_,i)=>['2026',String(i).padStart(20,'0'),'年级测试学生','男','0000002007'+String(i).padStart(8,'0'),'13800000001','计算机学院','软件一班'])
  for (const type of ['xlsx','xls']) {
    const csv=await readRoster(workbook([header,[],...rows],type))
    assert.equal(csv.split('\n').length,10002)
    assert.equal(csv.split('\n').at(-1),rows.at(-1).join(','))
  }
  await assert.rejects(readRoster(workbook([header,[],...rows,record])),/第 10003 行.*10,?000/)
})
test('超过 5 MB 的 Excel 在解析前被拒绝',async()=>{
  const file=new File([new Uint8Array(5*1024*1024+1)],'名册.xlsx')
  await assert.rejects(readRoster(file),/5 MB/)
})
test('只提交第一张工作表的名册，不带入其他表中的数据',async()=>{
  for(const type of ['xlsx','xls']){
    const book=utils.book_new()
    utils.book_append_sheet(book,utils.aoa_to_sheet([header,record]),'名册')
    utils.book_append_sheet(book,utils.aoa_to_sheet([header,['其他同学','9988','000000200001010023']]),'其他表')
    const bytes=write(book,{bookType:type,type:'array'})
    assert.equal(await readRoster(new File([bytes],'多表.'+type)),[header,record].join('\n'))
  }
})
test('显示失败行号，不回显原始错误字段', () => {
  assert.equal(errorText({code:'duplicate_row',line:3}), '第 3 行：学号或证件号重复')
  assert.equal(errorText({code:'unknown',detail:'原始数据'}), '操作失败，请稍后重试')
})

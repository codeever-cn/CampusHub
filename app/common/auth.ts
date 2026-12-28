// 网页使用同源接口，开发时由 Vite 转发。
let api = '/api/v2'
// #ifndef WEB
// Android 开发时使用 adb reverse tcp:8080 tcp:8080 转发到本机。
api = 'http://127.0.0.1:8080/api/v2'
// #endif
let sessionToken = ''

export function clearSession() {
  sessionToken = ''
}

export function authRequest(path: string, data: UTSJSONObject, done: (body: UTSJSONObject) => void, fail: (text: string) => void, patch: boolean = false, key: string = '', rejected: (() => void) | null = null) {
  const originalToken = sessionToken
  const headers: UTSJSONObject = { 'Content-Type': 'application/json', 'Authorization': 'Bearer ' + sessionToken }
  if (key != '') headers['Idempotency-Key'] = key
  const inbox = path == '/notifications' || path == '/conversations' || (path.endsWith('/messages') && data['clientMsgId'] == null)
  const read = path=='/publish' || path.endsWith('/timeline') || path=='/banners' || path=='/coupons' || (path == '/posts' && key == '') || path == '/credit' || path == '/skill-tags' || (path == '/skills' && key == '') || inbox || path == '/hall' || path == '/orders' || path == '/me' || path == '/campuses' || path == '/wallet' || path == '/wallet/entries' || (path == '/favorites' && data['skillId'] == null)
  uni.request<UTSJSONObject>({
    url: api + path,
    method: patch ? 'PATCH' : (read ? 'GET' : 'POST'),
    data: data,
    timeout: 12000,
    header: headers,
    success: (res) => {
      if (originalToken != sessionToken) return
      if (res.statusCode == 401 && path != '/login' && path != '/password/change' && path != '/logout') {
        backToLogin()
        return
      }
      if (res.statusCode == 204) {
        clearSession()
        done({})
        return
      }
      const body = res.data
      if (body != null && (res.statusCode == 200 || res.statusCode == 201)) {
        if (path == '/login') sessionToken = body['token'] as string
        done(body)
        return
      }
      if ((res.statusCode == 400 || res.statusCode == 409 || res.statusCode == 404 || res.statusCode == 422) && rejected != null) rejected()
      if (res.statusCode == 429) fail('操作过于频繁，请稍后再试')
      else if(body!=null && body['code']=='quote_changed')fail('报价或优惠已变更，请刷新后重新确认')
      else if(body!=null && body['code']=='claim_limit')fail('已达到个人领取上限')
      else if(body!=null && body['code']=='coupon_exhausted')fail('本批优惠券已领完')
      else if(body!=null && body['code']=='campaign_unavailable')fail('活动已结束或已下架')
      else if (res.statusCode == 400 && body != null && body['code'] == 'filtered_message') fail('消息包含禁用词，请修改后发送')
      else if (res.statusCode == 400 && path.startsWith('/conversations/')) fail('请发送 1 至 500 字的有效文本')
      else if (res.statusCode == 409 && path.startsWith('/conversations/')) fail('消息编号冲突，请刷新后重新发送')
      else if (res.statusCode == 422 && body != null && body['shortfallFen'] != null) fail('余额不足，还差 ' + ((body['shortfallFen'] as number) / 100).toFixed(2) + ' 元')
      else if (res.statusCode == 409 && (path == '/sales' || path.startsWith('/posts'))) fail('内容已变更或物品已被购买，请刷新')
      else if (res.statusCode == 403 && (path == '/sales' || path.startsWith('/posts'))) fail('当前账号无法执行此操作')
      else if (res.statusCode == 400 && (path == '/sales' || path.startsWith('/posts'))) fail('请核对发布内容、价格和交付方式')
      else if (res.statusCode == 409 && (path == '/bookings' || path == '/skills')) fail('服务内容或时段已变更，请刷新后重试')
      else if (res.statusCode == 400 && (path == '/skills' || path == '/bookings')) fail('请核对技能标签、价格、地点及可约时段')
      else if (res.statusCode == 403 && (path == '/skills' || path == '/bookings' || path.startsWith('/orders/'))) fail('当前身份或账号状态不允许该操作')
      else if (res.statusCode == 409 && path.endsWith('/reviews')) fail('已经评价或超过 7 天评价期')
      else if (res.statusCode == 404 && path.endsWith('/timeline')) fail('订单不存在或当前账号无权查看')
      else if (res.statusCode == 409 && path.startsWith('/orders/')) fail('订单状态已变化或预约时段冲突，请刷新后重试')
      else if (res.statusCode == 400 && (data['action'] == 'appeal' || data['action'] == 'supplement')) fail('请检查说明和本单聊天消息编号')
      else if (res.statusCode == 400 && (path == '/hall' || path == '/errands' || path.startsWith('/orders'))) fail('请检查金额、时间及订单信息')
      else if (res.statusCode == 422) fail('金额超过当前可用上限，请刷新账单')
      else if (res.statusCode == 404) fail('记录不存在或已不可用')
      else if (res.statusCode == 409) fail('请求编号冲突，请核对账单')
      else if (res.statusCode == 400 && path.startsWith('/wallet')) fail('请核对模拟金额和请求参数')
      else if (res.statusCode == 401 && path == '/login') fail('请检查学号、密码或先完成名册核验')
      else if (res.statusCode == 401) fail('密码错误或登录已失效，请重新登录')
      else if (res.statusCode == 400 && path == '/register') fail('请核对名册信息和密码，旧账号重核还需原密码。密码须含大小写字母和数字，勿使用旧初始密码格式。已核验请直接登录。')
      else if (res.statusCode == 400 && path == '/password/change') fail('请核对当前密码，新密码须符合要求且不能使用旧初始密码格式')
      else if (res.statusCode == 400 && patch) fail('请检查资料长度、标签及楼栋是否有效')
      else if (res.statusCode == 400) fail('新密码须与原密码不同，且符合密码规则')
      else if (res.statusCode == 403) fail('没有访问权限，请重新登录')
      else fail('服务异常，请稍后重试')
    },
    fail: () => fail('连接失败，请检查网络后重试')
  })
}

export function backToLogin() {
  clearSession()
  uni.reLaunch({ url: '/pages/auth/login' })
}

let loggingOut = false
export function exitSession() {
  if (loggingOut) return
  loggingOut = true
  authRequest('/logout', {}, (_) => {
    loggingOut = false
    backToLogin()
  }, (_) => {
    loggingOut = false
    clearSession()
    uni.showModal({title:'已退出本机', content:'未确认服务器会话是否注销', showCancel:false, success: () => backToLogin()})
  })
}

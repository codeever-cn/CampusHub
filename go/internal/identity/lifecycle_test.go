package identity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func lifecyclePost(t *testing.T, r http.Handler, token, path, key, body string, want int) map[string]any {
	t.Helper()
	w := businessPost(r, token, "admin/"+path, key, body)
	var out map[string]any
	if w.Code != want || json.Unmarshal(w.Body.Bytes(), &out) != nil || strings.Contains(w.Body.String(), "0000002000") {
		t.Fatalf("%s %s 状态 %d，预期 %d 或响应泄漏证件", path, key, w.Code, want)
	}
	return out
}

const manualStudent = `{"enrollmentYear":"2026","name":"演示新生","number":"0099","gender":"女","idNumber":"00000020000101099X","phone":"13800000099","department":"信息学院","className":"软件一班","reason":"补录新生"}`
const manualSignup = `{"newPassword":"InitialTest1","name":"演示新生","number":"0099","idNumber":"00000020000101099X"}`

func TestCreateStudentRecord(t *testing.T) {
	db, r, staff := campusFixture(t)
	post := func(key, body string, want int) map[string]any {
		t.Helper()
		return lifecyclePost(t, r, staff, "roster", key, body, want)
	}
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'roster.import')")
	post("one", manualStudent, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'account.restrict'),('demo',1,'logs.read')")
	post("", manualStudent, 400)
	post("bad", strings.Replace(manualStudent, "13800000099", "123", 1), 400)
	post("missing", strings.Replace(manualStudent, "00000020000101099X", "", 1), 400)
	post("fake", strings.Replace(manualStudent, "{", `{"school":"second",`, 1), 400)
	added := post("add", manualStudent, 200)
	id := added["rosterId"].(string)
	if added["version"] != float64(1) || post("add", manualStudent, 200)["rosterId"] != id {
		t.Fatal("重复请求新增多行")
	}
	post("add", strings.Replace(manualStudent, "软件一班", "软件二班", 1), 409)
	post("duplicate", manualStudent, 409)
	post("other", strings.Replace(manualStudent, "0099\",\"gender", "0098\",\"gender", 1), 409)
	rows := requestV2(t, r, "/admin/restrictions?status=pending", staff, "", 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["rosterId"] != id || rows[0].(map[string]any)["id"] != nil {
		t.Fatal("未显示单条待核验名册")
	}
	detail := requestV2(t, r, "/admin/roster/"+id, staff, "", 200)
	if detail["phone"] != "13800000099" || detail["number"] != "0099" || detail["idNumber"] != nil || detail["maskedIdNumber"] != "000000********099X" {
		t.Fatal("八项录入后资料不一致")
	}
	logs := fmt.Sprint(requestV2(t, r, "/admin/logs", staff, "", 200))
	if strings.Count(logs, "新增学生") != 1 || strings.Contains(logs, "演示新生") {
		t.Fatal("新增审计异常")
	}
	requestV2(t, r, "/register", "", manualSignup, 201)
}

func TestRosterRemoval(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import'),('demo',1,'account.restrict')")
	id := lifecyclePost(t, r, token, "roster", "create", manualStudent, 200)["rosterId"].(string)
	path := "roster/" + id
	const list = "/admin/restrictions"
	const remove = `{"action":"delete","version":1,"reason":"录入错误"}`
	const restore = `{"action":"restore","version":2,"reason":"确认有效"}`
	change := func(key, body string, want int) {
		t.Helper()
		lifecyclePost(t, r, token, path+"/status", key, body, want)
	}
	change("deny", remove, 403)
	requestV2(t, r, list+"?status=deleted", token, "", 403)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	change("bad", strings.Replace(remove, "录入错误", "", 1), 400)
	mustExec(t, db, "ALTER TABLE student_record_events ADD CHECK(reason<>'回滚')")
	change("fail", strings.Replace(remove, "录入错误", "回滚", 1), 500)
	requestV2(t, r, "/admin/"+path, token, "", 200)
	change("del", remove, 200)
	change("del", remove, 200)
	change("del", restore, 409)
	change("stale", remove, 409)
	page := requestV2(t, r, list, token, "", 200)
	if len(page["items"].([]any)) != 0 || page["counts"].(map[string]any)["roster"] != float64(0) {
		t.Fatal("已删除新生仍在账号列表")
	}
	deleted := requestV2(t, r, list+"?status=deleted", token, "", 200)["items"].([]any)
	if len(deleted) != 1 || deleted[0].(map[string]any)["rosterVersion"] != float64(2) {
		t.Fatal("未进入回收站")
	}
	requestV2(t, r, "/register", "", manualSignup, 400)
	requestV2(t, r, "/admin/"+path, token, "", 404)
	requestV2(t, r, "/admin/"+path+"/document", token, `{"version":2}`, 404)
	lifecyclePost(t, r, token, path, "edit", strings.Replace(manualStudent, "{", `{"version":2,`, 1), 404)
	change("back", restore, 200)
	requestV2(t, r, "/register", "", manualSignup, 201)
	change("bound", strings.Replace(remove, "1", "4", 1), 409)
	lifecyclePost(t, r, token, path, "change-id", strings.NewReplacer("{", `{"version":4,`, "演示新生", "演示重核").Replace(manualStudent), 200)
	change("pending", strings.Replace(remove, "1", "5", 1), 409)
	if logs := fmt.Sprint(requestV2(t, r, "/admin/logs", token, "", 200)); !strings.Contains(logs, "删除学生名册") || !strings.Contains(logs, "恢复学生名册") {
		t.Fatal("学生删除或恢复未记入日志")
	}
}

func TestRosterRemovalDuringRegistration(t *testing.T) {
	db, r, owner := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	id := lifecyclePost(t, r, owner, "roster", "new", manualStudent, 200)["rosterId"].(string)
	// 注册时先锁定名册，再插入登录账号，后者通过外键读取学校主键。
	// 在这一窗口内启动删除，删除应等候核验结果，不能反向阻塞账号写入。
	tx := db.Begin()
	defer tx.Rollback()
	var registering int
	if err := tx.Raw("SELECT pg_backend_pid()").Scan(&registering).Error; err != nil {
		t.Fatal(err)
	}
	mustExec(t, tx, "SELECT roster_id FROM roster WHERE school='demo' AND roster_id=? FOR UPDATE", id)
	result := make(chan int, 1)
	go func() {
		result <- businessPost(r, owner, "admin/roster/"+id+"/status", "remove", `{"version":1,"action":"delete","reason":"并发录入"}`).Code
	}()
	deadline := time.Now().Add(3 * time.Second)
	for {
		var waiting bool
		if err := db.Raw("SELECT EXISTS(SELECT FROM pg_stat_activity WHERE datname=current_database() AND ?=ANY(pg_blocking_pids(pid)))", registering).Scan(&waiting).Error; err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("未等到删除请求锁定名册")
		}
		time.Sleep(10 * time.Millisecond)
	}
	mustExec(t, tx, "SET LOCAL lock_timeout='600ms'")
	mustExec(t, tx, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','0099','dummy',now())")
	mustExec(t, tx, "UPDATE roster SET account_id=(SELECT id FROM accounts WHERE school='demo' AND number='0099'),version=version+1 WHERE roster_id=?", id)
	if err := tx.Commit().Error; err != nil {
		t.Fatal(err)
	}
	if status := <-result; status != 409 {
		t.Fatalf("注册后删除返回 %d", status)
	}
}

func TestEmptyCampusRemoval(t *testing.T) {
	db, r, token := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	mustExec(t, db, "INSERT INTO campuses(school,code,name) VALUES ('demo','new','新校区'),('demo','items','闲置校区'),('demo','events','活动校区'),('second','other','他校')")
	mustExec(t, db, `INSERT INTO posts(school,author_id,kind,body,title,condition,campus,price_fen,meet,visible) VALUES ('demo',1,'item','书籍','教材','九成新','items',500,true,false)`)
	mustExec(t, db, `INSERT INTO campaigns(school,campus,title,body,scope,position,starts_at,ends_at,threshold_fen,value_fen,quota,per_user,enabled) VALUES ('demo','events','已结束','活动','activity',1,now()-interval '2 days',now()-interval '1 day',0,0,0,0,false)`)
	const remove = `{"version":1,"reason":"校区误建"}`
	del := func(code, key, body string, want int) map[string]any {
		t.Helper()
		return lifecyclePost(t, r, token, "campuses/"+code+"/delete", key, body, want)
	}
	del("new", "no", remove, 403)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	mustExec(t, db, "UPDATE buildings SET enabled=false WHERE campus_code='east'")
	for _, code := range []string{"east", "items", "events"} {
		if del(code, code, remove, 409)["code"] != "campus_in_use" {
			t.Fatal("有业务关联时应提示只能停用")
		}
	}
	del("other", "foreign", remove, 404)
	del("new", "bad", strings.Replace(remove, "1", "0", 1), 400)
	del("new", "stale", strings.Replace(remove, "1", "2", 1), 409)
	mustExec(t, db, "ALTER TABLE catalog_log ADD CHECK(reason<>'回滚')")
	del("new", "fail", strings.Replace(remove, "校区误建", "回滚", 1), 500)
	del("new", "empty", remove, 200)
	del("new", "empty", remove, 200)
	del("west", "empty", remove, 409)
	data := requestV2(t, r, "/admin/catalog", token, "", 200)
	if strings.Contains(fmt.Sprint(data["items"]), "新校区") || len(data["history"].([]any)) != 1 || data["history"].([]any)[0].(map[string]any)["deleted"] != true {
		t.Fatal("删除或日志错误")
	}
	next := lifecyclePost(t, r, token, "catalog", "recreate", `{"kind":"campus","code":"new","name":"重建校区","enabled":true,"version":0,"reason":"重新开放"}`, 200)
	if next["version"].(float64) <= 1 {
		t.Fatal("同编码重建后旧版本不能复用")
	}
	del("new", "obsolete", remove, 409)
}

func TestManagerRecycle(t *testing.T) {
	db, r, owner := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	mustExec(t, db, "INSERT INTO accounts(school,number,role,password_hash) SELECT school,'staff',role,password_hash FROM accounts WHERE id=1")
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',2,'orders.read')")
	const login = `{"number":"staff","password":"DemoTest123"}`
	staff := requestV2(t, r, "/admin/login", "", login, 200)["token"].(string)
	const del = `{"action":"delete","id":"2","version":1,"reason":"岗位变动"}`
	const restore = `{"action":"restore","id":"2","version":2,"reason":"返岗"}`
	post := func(key, body string, want int) { t.Helper(); lifecyclePost(t, r, owner, "managers", key, body, want) }
	lifecyclePost(t, r, staff, "managers", "deny", del, 403)
	post("owner", strings.Replace(del, `"2"`, `"1"`, 1), 403)
	mustExec(t, db, "ALTER TABLE manager_events ADD CHECK(reason<>'回滚')")
	post("fail", strings.Replace(del, "岗位变动", "回滚", 1), 500)
	requestV2(t, r, "/admin/orders", staff, "", 200)
	post("del", del, 200)
	post("del", del, 200)
	requestV2(t, r, "/admin/orders", staff, "", 401)
	requestV2(t, r, "/admin/login", "", login, 401)
	if len(requestV2(t, r, "/admin/managers", owner, "", 200)["items"].([]any)) != 1 || !strings.Contains(fmt.Sprint(requestV2(t, r, "/admin/managers?deleted=true", owner, "", 200)), "staff") {
		t.Fatal("管理账号未移入回收站")
	}
	post("denied", strings.Replace(restore, "restore", "enable", 1), 409)
	post("back", restore, 200)
	post("back", restore, 200)
	requestV2(t, r, "/admin/orders", staff, "", 401)
	if requestV2(t, r, "/admin/login", "", login, 200)["canReadOrders"] != true {
		t.Fatal("恢复后授权丢失")
	}
	if logs := fmt.Sprint(requestV2(t, r, "/admin/logs", owner, "", 200)); !strings.Contains(logs, "恢复管理员") || !strings.Contains(logs, "删除管理员") {
		t.Fatal("管理员操作日志缺失")
	}
}

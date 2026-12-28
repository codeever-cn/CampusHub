package identity

import (
	"fmt"
	"strings"
	"testing"
)

func TestCampusManagement(t *testing.T) {
	db, r, admin := campusFixture(t)
	const path = "admin/catalog"
	const create = `{"kind":"campus","code":"north","name":"北校区","enabled":true,"version":0,"reason":"新校区开放"}`
	post := func(key, body string, code int) {
		t.Helper()
		res := businessPost(r, admin, path, key, body)
		if res.Code != code {
			t.Fatalf("%s HTTP %d, want %d", key, res.Code, code)
		}
	}
	post("deny", create, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'catalog.manage')")
	mustExec(t, db, "INSERT INTO campuses(school,code,name) VALUES('second','north','外校北校区')")
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES('demo','student','demo-test','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES(?,2,now()+interval '1 hour')", digest("student"))
	student := func() string { return fmt.Sprint(requestV2(t, r, "/campuses", "student", "", 200)["items"]) }
	post("bad-code", strings.Replace(create, "north", "!abc", 1), 400)
	post("forged", strings.Replace(create, "{", `{"school":"second",`, 1), 400)
	post("new", create, 200)
	post("new", create, 200)
	post("new", strings.Replace(create, "北校区", "南校区", 1), 409)
	post("duplicate", strings.Replace(create, "north", "north2", 1), 409)
	post("duplicate-code", strings.Replace(create, "北校区", "南校区", 1), 409)
	if list := student(); !strings.Contains(list, "北校区") || strings.Contains(list, "外校") {
		t.Fatal("校区范围错误")
	}
	const rename = `{"kind":"campus","code":"north","name":"北湖校区","enabled":true,"version":1,"reason":"校区更名"}`
	post("edit", rename, 200)
	post("stale", rename, 409)
	if !strings.Contains(student(), "北湖校区") {
		t.Fatal("更名未同步")
	}
	const disable = `{"kind":"campus","code":"north","name":"北湖校区","enabled":false,"version":2,"reason":"维护"}`
	post("disable", disable, 200)
	if strings.Contains(student(), "北湖校区") {
		t.Fatal("停用校区仍可选")
	}
	const building = `{"kind":"building","code":"north-1","campus":"north","area":"生活区","name":"宿舍","enabled":true,"reason":"新楼"}`
	post("blocked", building, 400)
	post("enable", strings.Replace(strings.Replace(disable, "false", "true", 1), "2", "3", 1), 200)
	post("building", building, 200)
	if !strings.Contains(student(), "宿舍") {
		t.Fatal("恢复校区后楼栋不可选")
	}
	mustExec(t, db, "ALTER TABLE catalog_log ADD CHECK(reason<>'故障')")
	post("rollback", strings.NewReplacer("north", "south", "北校区", "南校区", "新校区开放", "故障").Replace(create), 500)
	all := requestV2(t, r, "/"+path, admin, "", 200)
	if len(all["history"].([]any)) != 5 || strings.Contains(fmt.Sprint(all), "外校") || strings.Contains(student(), "南校区") {
		t.Fatal("校区日志、回滚或隔离错误")
	}
}

func TestSchoolCatalog(t *testing.T) {
	db, r, admin := campusFixture(t)
	const path = "admin/catalog"
	const create = `{"kind":"word","name":"DemoWord","enabled":true,"reason":"演示过滤"}`
	post := func(key, body string, status int) {
		t.Helper()
		w := businessPost(r, admin, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %d want %d", key, w.Code, status)
		}
	}
	post("deny", create, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	mustExec(t, db, "INSERT INTO filter_words(school,word) VALUES ('second','他校词')")
	for range 2 {
		post("new", create, 200)
	}
	post("duplicate", strings.Replace(create, "DemoWord", "demoword", 1), 409)
	post("no-reason", strings.Replace(create, "演示过滤", " ", 1), 400)
	post("forged", strings.Replace(create, "{", `{"school":"second",`, 1), 400)
	const disable = `{"kind":"word","name":"DemoWord","enabled":false,"version":1,"reason":"解除过滤"}`
	post("disable", disable, 200)
	post("stale", disable, 409)
	post("restore", strings.Replace(strings.Replace(disable, "false", "true", 1), "1", "2", 1), 200)
	const building = `{"kind":"building","code":"east-lab","campus":"east","area":"教学区","name":"实验楼","enabled":true,"reason":"新楼开放"}`
	post("missing", strings.Replace(building, "east\"", "other\"", 1), 400)
	post("building", building, 200)
	post("close", `{"kind":"building","code":"east-lab","enabled":false,"version":1,"reason":"维修"}`, 200)
	rows := requestV2(t, r, "/"+path, admin, "", 200)
	if strings.Contains(fmt.Sprint(rows), "他校词") || len(rows["history"].([]any)) != 5 {
		t.Fatal(rows)
	}
	var count int64
	if err := db.Raw("SELECT count(*) FROM buildings WHERE school='demo' AND code='east-lab' AND name='实验楼' AND NOT enabled").Scan(&count).Error; err != nil || count != 1 {
		t.Fatal(count, err)
	}
	mustExec(t, db, "ALTER TABLE catalog_log ADD CHECK(reason<>'故障')")
	post("rollback", `{"kind":"word","name":"回滚","enabled":true,"reason":"故障"}`, 500)
	if err := db.Raw("SELECT count(*) FROM filter_words WHERE word='回滚'").Scan(&count).Error; err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

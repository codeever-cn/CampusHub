package identity

import (
	"net/http"
	"strings"
	"testing"
)

func TestLongInitialNickname(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	name := strings.Repeat("长", 64)
	requestV2(t, r, "/admin/roster/imports", admin, importBody(strings.Replace(rosterCSV, "演示甲", name, 1), false), 200)
	requestV2(t, r, "/register", "", strings.Replace(signup, "演示甲", name, 1), 201)
	first := requestV2(t, r, "/login", "", initialLogin, 200)["token"].(string)
	requestV2(t, r, "/password/change", first, `{"currentPassword":"InitialTest1","newPassword":"FreshDemo1"}`, 204)
	token := requestV2(t, r, "/login", "", `{"number":"0001","password":"FreshDemo1"}`, 200)["token"].(string)
	if got := requestV2(t, r, "/me", token, "", 200)["profile"].(map[string]any)["nickname"]; got != name {
		t.Fatal("默认昵称不能截断名册姓名")
	}
	requestMethod(t, r, http.MethodPatch, "/me", token, `{"nickname":"`+name+`","bio":"爱摄影"}`, 200)
	requestMethod(t, r, http.MethodPatch, "/me", token, `{"nickname":"`+strings.Repeat("甲", 25)+`"}`, 400)
}

func TestCampusScope(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'roster.import')")
	requestV2(t, r, "/admin/roster/imports", admin, importBody(rosterCSV, false), 200)
	requestV2(t, r, "/register", "", signup, 201)
	first := requestV2(t, r, "/login", "", initialLogin, 200)["token"].(string)
	requestV2(t, r, "/campuses", first, "", 200)
	requestV2(t, r, "/password/change", first, `{"currentPassword":"InitialTest1","newPassword":"FreshDemo1"}`, 204)
	login := func() string {
		return requestV2(t, r, "/login", "", `{"number":"0001","password":"FreshDemo1"}`, 200)["token"].(string)
	}
	token := login()
	if got := requestV2(t, r, "/me", token, "", 200)["profile"].(map[string]any)["nickname"]; got != "演示甲" {
		t.Fatal("注册后应使用核验通过的姓名作为初始昵称")
	}
	mustExec(t, db, "INSERT INTO campuses(school,code,name) VALUES ('second','other','异校')")
	mustExec(t, db, "INSERT INTO buildings(school,campus_code,code,area,name) VALUES ('second','other','foreign','南区','外校楼')")
	items := requestV2(t, r, "/campuses", token, "", 200)["items"].([]any)
	if len(items) != 2 {
		t.Fatal("校区隔离失败", len(items))
	}
	requestV2(t, r, "/campuses", admin, "", 403)
	patch := func(body string, code int) { requestMethod(t, r, http.MethodPatch, "/me", token, body, code) }
	patch(`{"nickname":"甲","role":"admin"}`, 400)
	patch(`{"nickname":"甲","buildingCode":"foreign"}`, 400)
	patch(`{"nickname":"小甲","avatar":"leaf","bio":"爱摄影","tags":["摄影"],"buildingCode":"east-library"}`, 200)
	mustExec(t, db, "UPDATE buildings SET enabled=false WHERE code='east-library'")
	token = login()
	profile := requestV2(t, r, "/me", token, "", 200)["profile"].(map[string]any)
	if profile["nickname"] != "小甲" || profile["buildingName"] != "图书馆" || profile["buildingEnabled"] != false {
		t.Fatal("资料或历史楼栋未保留")
	}
	mustExec(t, db, "UPDATE skill_tags SET enabled=false WHERE school='demo' AND name='摄影'")
	patch(`{"nickname":"新昵称","tags":["摄影"]}`, 200)
	patch(`{"tags":[]}`, 200)
	patch(`{"tags":["摄影"]}`, 400)
	patch(`{"tags":["未开放"]}`, 400)
	patch(`{"buildingCode":""}`, 200)
	patch(`{"buildingCode":"east-library"}`, 400)
}

func TestFavoriteLifecycle(t *testing.T) {
	db, r, _ := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','a','test',now()),('demo','student','b','test',now()),('second','student','c','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("owner"), digest("author"))
	requestV2(t, r, "/favorites", "owner", `{"skillId":"99","saved":true}`, 404)
	mustExec(t, db, "INSERT INTO skills(school,provider_id,title,price_fen) VALUES ('demo',3,'摄影',1200),('second',4,'外校',2000)")
	for range 2 {
		requestV2(t, r, "/favorites", "owner", `{"skillId":"1","saved":true}`, 200)
	}
	requestV2(t, r, "/favorites", "owner", `{"skillId":"2","saved":true}`, 404)
	list := func(tok string) []any { return requestV2(t, r, "/favorites", tok, "", 200)["items"].([]any) }
	if len(list("author")) != 0 || len(list("owner")) != 1 {
		t.Fatal("收藏重复或串号")
	}
	mustExec(t, db, "UPDATE skills SET active=false WHERE id=1")
	item := list("owner")[0].(map[string]any)
	if item["available"] != false || item["title"] == "摄影" {
		t.Fatal("已下架仍可见")
	}
	for range 2 {
		requestV2(t, r, "/favorites", "owner", `{"skillId":"1","saved":false}`, 200)
	}
	if len(list("owner")) != 0 {
		t.Fatal("取消收藏失败")
	}
}

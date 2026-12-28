package identity

import (
	"fmt"
	"strings"
	"testing"
)

func TestCatalogDeletePermissionsAndRetry(t *testing.T) {
	db, r, token := campusFixture(t)
	const word = `{"kind":"word","target":"临时词","version":1,"reason":"清理测试"}`
	del := func(key, body string, want int) map[string]any {
		t.Helper()
		return lifecyclePost(t, r, token, "catalog/delete", key, body, want)
	}
	del("deny", word, 403)
	mustExec(t, db, "INSERT INTO account_grants VALUES('demo',1,'catalog.manage'),('demo',1,'logs.read')")
	mustExec(t, db, "INSERT INTO filter_words(school,word) VALUES('second','他校'),('second','临时词'),('demo','临时词')")
	del("", word, 400)
	del("bad", strings.Replace(word, "清理测试", " ", 1), 400)
	del("extra", strings.Replace(word, "{", `{"school":"second",`, 1), 400)
	del("unknown", strings.Replace(word, "word", "campus", 1), 400)
	del("foreign", strings.Replace(word, "临时词", "他校", 1), 404)
	del("stale", strings.Replace(word, "1", "2", 1), 409)
	mustExec(t, db, "ALTER TABLE catalog_log ADD CHECK (reason<>'故障')")
	del("fail", strings.Replace(word, "清理测试", "故障", 1), 500)
	for range 2 {
		result := del("remove", word, 200)
		if result["deleted"] != true || result["target"] != "临时词" || result["kind"] != "word" {
			t.Fatal("未返回删除回执")
		}
	}
	del("remove", strings.Replace(word, "清理测试", "不同原因", 1), 409)
	del("gone", word, 404)
	var active int64
	if err := db.Table("filter_words").Where("enabled").Count(&active).Error; err != nil || active != 2 {
		t.Fatal("本校仍在过滤或误删外校词")
	}
	view := requestV2(t, r, "/admin/catalog", token, "", 200)
	history := view["history"].([]any)
	if len(history) != 1 || history[0].(map[string]any)["deleted"] != true || strings.Contains(fmt.Sprint(view["items"]), "临时词") {
		t.Fatal("删除日志或列表错误")
	}
	logs := fmt.Sprint(requestV2(t, r, "/admin/logs", token, "", 200))
	if !strings.Contains(logs, "删除聊天过滤词") || strings.Contains(logs, "清理测试") {
		t.Fatal("操作摘要不正确")
	}
	const recreate = `{"kind":"word","name":"临时词","enabled":true,"reason":"重新使用"}`
	if lifecyclePost(t, r, token, "catalog", "new", recreate, 200)["version"].(float64) <= 1 {
		t.Fatal("重建不应重用原版本")
	}
	del("old", word, 409)
	del("remove", word, 200)
	if !strings.Contains(fmt.Sprint(requestV2(t, r, "/admin/catalog", token, "", 200)["items"]), "临时词") {
		t.Fatal("重试误删重建条目")
	}
	mustExec(t, db, "DELETE FROM account_grants WHERE permission='catalog.manage'")
	del("remove", word, 403)
}

func TestCatalogDeletePreservesReferences(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES('demo','student','a','test',now()),('demo','student','b','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES(?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("a"), digest("b"))
	mustExec(t, db, `INSERT INTO profiles(school,account_id,nickname,avatar,bio,tags,building_code) VALUES('demo',2,'同学','leaf','','["摄影"]','east-library')`)
	mustExec(t, db, `INSERT INTO skills(school,provider_id,title,price_fen,building,tag) VALUES('demo',2,'写真',300,'east-library','摄影')`)
	mustExec(t, db, "INSERT INTO orders(school,payer_id,amount_fen,deadline) VALUES('demo',2,500,now()+interval '1 hour')")
	mustExec(t, db, "INSERT INTO errands(school,id,title,category,pickup,destination,details) VALUES('demo',1,'取书','pickup','east-library','east-canteen','')")
	const building = `{"kind":"building","target":"east-library","version":1,"reason":"拆除"}`
	const tag = `{"kind":"tag","target":"摄影","version":2,"reason":"合并"}`
	lifecyclePost(t, r, "a", "catalog/delete", "forged", building, 403)
	lifecyclePost(t, r, admin, "catalog", "pause", `{"kind":"tag","name":"摄影","version":1,"enabled":false,"reason":"维护"}`, 200)
	lifecyclePost(t, r, admin, "catalog/delete", "tag", tag, 200)
	lifecyclePost(t, r, admin, "catalog/delete", "building", building, 200)
	lifecyclePost(t, r, admin, "catalog", "old-enable", `{"kind":"tag","name":"摄影","version":3,"enabled":true,"reason":"过期请求"}`, 409)
	list := fmt.Sprint(requestV2(t, r, "/admin/catalog", admin, "", 200)["items"])
	if strings.Contains(list, "east-library") || strings.Contains(list, "摄影") {
		t.Fatal("已删除条目仍在管理列表")
	}
	if strings.Contains(fmt.Sprint(requestV2(t, r, "/campuses", "b", "", 200)), "east-library") || strings.Contains(fmt.Sprint(requestV2(t, r, "/skill-tags", "b", "", 200)), "摄影") {
		t.Fatal("已删除条目可供学生选择")
	}
	requestMethod(t, r, "PATCH", "/me", "b", `{"tags":["摄影"]}`, 400)
	requestMethod(t, r, "PATCH", "/me", "b", `{"buildingCode":"east-library"}`, 400)
	profile := requestV2(t, r, "/me", "a", "", 200)["profile"].(map[string]any)
	if profile["buildingName"] != "图书馆" || profile["buildingEnabled"] != false || fmt.Sprint(profile["tags"]) != "[摄影]" {
		t.Fatal("个人资料关联丢失")
	}
	var rows int64
	if err := db.Raw(`SELECT count(*) FROM errands e JOIN buildings b ON e.school=b.school AND e.pickup=b.code
 JOIN skills s ON b.school=s.school AND b.code=s.building JOIN skill_tags t ON s.school=t.school AND t.name=s.tag
 WHERE e.school='demo' AND b.name='图书馆' AND t.name='摄影'`).Scan(&rows).Error; err != nil || rows != 1 {
		t.Fatal("已有订单或技能卡关联丢失")
	}
	lifecyclePost(t, r, admin, "catalog", "rename", `{"kind":"building","code":"east-library","campus":"east","area":"教学区","name":"新校舍","enabled":true,"reason":"换楼"}`, 409)
	lifecyclePost(t, r, admin, "catalog", "restore-building", `{"kind":"building","code":"east-library","campus":"east","area":"教学区","name":"图书馆","enabled":true,"reason":"重开"}`, 200)
	lifecyclePost(t, r, admin, "catalog/delete", "stale", building, 409)
	lifecyclePost(t, r, admin, "catalog", "restore-tag", `{"kind":"tag","name":"摄影","enabled":true,"reason":"重新使用"}`, 200)
	lifecyclePost(t, r, admin, "catalog/delete", "old-tag", tag, 409)
}

func TestDeleteUnusedBuildingReleasesCampus(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	mustExec(t, db, "INSERT INTO campuses(school,code,name) VALUES('demo','new','临时校区')")
	mustExec(t, db, "INSERT INTO buildings(school,code,campus_code,area,name) VALUES('demo','new-hall','new','生活区','临时楼')")
	const body = `{"kind":"building","target":"new-hall","version":1,"reason":"录入有误"}`
	lifecyclePost(t, r, admin, "catalog/delete", "remove", body, 200)
	lifecyclePost(t, r, admin, "campuses/new/delete", "campus", `{"version":1,"reason":"移除空校区"}`, 200)
	next := lifecyclePost(t, r, admin, "catalog", "another", `{"kind":"building","code":"new-hall","campus":"west","area":"教学区","name":"新楼","enabled":true,"reason":"更正"}`, 200)
	if next["version"].(float64) <= 1 {
		t.Fatal("重用已删除编码不能复用版本")
	}
	lifecyclePost(t, r, admin, "catalog/delete", "obsolete", body, 409)
}

func TestCatalogDeleteConcurrentRetry(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	const del = `{"kind":"tag","target":"设计","version":1,"reason":"合并分类"}`
	results := make(chan int, 8)
	for range 8 {
		go func() { results <- businessPost(r, admin, "admin/catalog/delete", "same-removal", del).Code }()
	}
	for range 8 {
		if status := <-results; status != 200 {
			t.Fatalf("并发重试状态 %d", status)
		}
	}
	history := requestV2(t, r, "/admin/catalog", admin, "", 200)["history"].([]any)
	if len(history) != 1 || history[0].(map[string]any)["deleted"] != true {
		t.Fatal("并发删除应仅记录一次")
	}
}

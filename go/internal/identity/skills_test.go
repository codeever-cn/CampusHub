package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestSkillCards(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','a','test',now()),('demo','student','b','test',now()),('second','student','c','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("buyer"), digest("seller"))
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	post := func(actor, path, key, body string, status int) {
		t.Helper()
		w := businessPost(r, actor, path, key, body)
		if w.Code != status {
			t.Fatalf("%s %s got %d want %d", path, key, w.Code, status)
		}
	}
	const tag = `{"kind":"tag","name":"人像摄影","enabled":true,"reason":"新增"}`
	post(admin, "admin/catalog", "tag", tag, 200)
	start := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second)
	body := fmt.Sprintf(`{"title":"校园写真","tag":"人像摄影","content":"拍摄精修","priceFen":1200,"building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339))
	post("seller", "skills", "wrong", strings.Replace(body, "人像摄影", "未知标签", 1), 400)
	post("seller", "skills", "bad", strings.Replace(body, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339), 1), 400)
	for range 2 {
		post("seller", "skills", "new", body, 201)
	}
	post("seller", "skills", "new", strings.Replace(body, "1200", "100", 1), 409)
	rows := func(query string) []any { return requestV2(t, r, "/skills"+query, "buyer", "", 200)["items"].([]any) }
	list := rows("?tag=人像摄影&minFen=1200&maxFen=1200&campus=east")
	if len(list) != 1 || len(rows("?campus=west")) != 0 || len(rows("?maxFen=1199")) != 0 || len(rows("?tag=体育")) != 0 {
		t.Fatal(list)
	}
	hall := requestV2(t, r, "/hall?campus=east&category=skill&sort=asc&maxFen=1200", "buyer", "", 200)["items"].([]any)
	if len(hall) != 1 || hall[0].(map[string]any)["title"] != "校园写真" {
		t.Fatal(hall)
	}
	id := list[0].(map[string]any)["id"].(string)
	edit := strings.Replace(body, "{", `{"id":"`+id+`","version":1,`, 1)
	post("buyer", "skills", "forged", edit, 404)
	post("seller", "skills", "edit", edit, 200)
	post("seller", "skills", "stale", edit, 409)
	requestV2(t, r, "/favorites", "buyer", `{"skillId":"`+id+`","saved":true}`, 200)
	post(admin, "admin/catalog", "off", `{"kind":"tag","name":"人像摄影","version":1,"enabled":false,"reason":"停用"}`, 200)
	post("seller", "skills", "disabled", body, 400)
	post("seller", "skills", "hide", `{"id":"`+id+`","version":2,"hide":true}`, 200)
	if len(rows("")) != 0 || requestV2(t, r, "/favorites", "buyer", "", 200)["items"].([]any)[0].(map[string]any)["available"] != false {
		t.Fatal("下架后仍可见")
	}
}

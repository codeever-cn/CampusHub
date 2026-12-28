package identity

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestMessageRetry(t *testing.T) {
	db, r, admin := campusFixture(t)
	for i := 0; i < 3; i++ {
		token := fmt.Sprintf("student%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student',?,'dummy',now())", token)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,2+?::int,now()+interval '1 hour')", digest(token), i)
	}
	const a, b, c = "student0", "student1", "student2"
	post := func(actor, path, key, body string) {
		t.Helper()
		if w := businessPost(r, actor, path, key, body); w.Code >= 300 {
			t.Fatal(path, w.Code)
		}
	}
	post(a, "wallet/topups", "money", `{"amountFen":500}`)
	post(a, "errands", "order", fmt.Sprintf(`{"title":"代取","category":"pickup","pickup":"east-library","destination":"east-canteen","details":"仅双方可见","deadline":"%s","amountFen":500}`, time.Now().Add(time.Hour).Format(time.RFC3339)))
	for range 2 {
		post(b, "orders/1/actions", "accept", `{"action":"accept","version":1}`)
	}
	const path = "/conversations/1/messages"
	const body = `{"clientMsgId":"m1","text":"到图书馆了"}`
	requestV2(t, r, path, c, "", 404)
	requestV2(t, r, path, admin, "", 403)
	requestV2(t, r, path, c, body, 404)
	requestV2(t, r, path, a, `{"clientMsgId":"bad","text":" "}`, 400)
	mustExec(t, db, "INSERT INTO account_grants VALUES ('demo',1,'catalog.manage')")
	post(admin, "admin/catalog", "enable", `{"kind":"word","name":"测试过滤词","enabled":true,"reason":"测试"}`)
	requestV2(t, r, path, a, `{"clientMsgId":"bad","text":"包含测试过滤词"}`, 400)
	post(admin, "admin/catalog", "disable", `{"kind":"word","name":"测试过滤词","enabled":false,"reason":"测试","version":1}`)
	for range 2 {
		requestV2(t, r, path, b, body, 201)
	}
	requestV2(t, r, path, b, strings.Replace(body, "到", "离开", 1), 409)
	requestV2(t, r, path, b, `{"clientMsgId":"m2","text":"请确认"}`, 201)
	unread := func(want int) {
		t.Helper()
		rows := requestV2(t, r, "/conversations", a, "", 200)["items"].([]any)
		if len(rows) != 1 || rows[0].(map[string]any)["unread"] != float64(want) {
			t.Fatal(rows)
		}
	}
	mustExec(t, db, "INSERT INTO profiles(school,account_id,nickname,avatar,bio) VALUES ('demo',3,'小林','sun','')")
	chat := requestV2(t, r, "/conversations", a, "", 200)["items"].([]any)[0].(map[string]any)
	if chat["nickname"] != "小林" || chat["avatar"] != "sun" || chat["updatedAt"] == nil {
		t.Fatal(chat)
	}
	if len(requestV2(t, r, "/conversations", c, "", 200)["items"].([]any)) != 0 {
		t.Fatal("非参与者不应看到会话")
	}
	unread(2)
	rows := requestV2(t, r, path+"?after=1", a, "", 200)["items"].([]any)
	if len(rows) != 1 || rows[0].(map[string]any)["text"] != "请确认" {
		t.Fatal(rows)
	}
	for _, id := range []string{"2", "1"} {
		requestV2(t, r, "/conversations/1/read", a, `{"messageId":"`+id+`"}`, 200)
	}
	unread(0)
	requestV2(t, r, "/conversations/1/read", a, `{"messageId":"999"}`, 404)
	requestV2(t, r, path, a, `{"clientMsgId":"m1","text":"收到"}`, 201)
	requestV2(t, r, path, a, `{"clientMsgId":"bad","text":"包含测试过滤词"}`, 201)
	notes := requestV2(t, r, "/notifications", a, "", 200)
	var target string
	for _, raw := range notes["items"].([]any) {
		n := raw.(map[string]any)
		if n["kind"] == "active" {
			if target != "" {
				t.Fatal("重复接单通知")
			}
			target = n["id"].(string)
		}
	}
	if target == "" {
		t.Fatal(notes)
	}
	url := "/notifications/" + target + "/read"
	requestV2(t, r, url, c, "{}", 404)
	for range 2 {
		requestV2(t, r, url, a, "{}", 200)
	}
	if requestV2(t, r, "/notifications", a, "", 200)["unread"].(float64) != notes["unread"].(float64)-1 {
		t.Fatal("通知未读数不正确")
	}
}

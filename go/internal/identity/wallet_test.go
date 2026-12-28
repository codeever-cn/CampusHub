package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func walletRequest(r http.Handler, token, path, key, body string) *httptest.ResponseRecorder {
	return businessPost(r, token, "wallet/"+path, key, body)
}
func businessPost(r http.Handler, token, path, key, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/v2/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestTopupReplay(t *testing.T) {
	db, r, admin := campusFixture(t)
	mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES ('demo','student','a','test',now()),('demo','student','b','test',now())")
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour'),(?,3,now()+interval '1 hour')", digest("student-a"), digest("student-b"))
	requestV2(t, r, "/wallet", admin, "", 403)
	requestV2(t, r, "/wallet", "", "", 401)
	scope := requestV2(t, r, "/wallet", "student-a", "", 200)["retryScope"]
	if scope == nil || scope == requestV2(t, r, "/wallet", "student-b", "", 200)["retryScope"] {
		t.Fatal("本地重试范围未按账号隔离")
	}
	mustExec(t, db, "INSERT INTO sessions VALUES (?,2,now()+interval '1 hour')", digest("student-a-new"))
	if scope != requestV2(t, r, "/wallet", "student-a-new", "", 200)["retryScope"] {
		t.Fatal("会话轮换后无法恢复请求")
	}
	post := func(key, body string) *httptest.ResponseRecorder {
		return walletRequest(r, "student-a", "topups", key, body)
	}
	const body = `{"amountFen":2000}`
	for _, bad := range []string{`{"amountFen":0}`, `{"amountFen":-1}`, `{"amountFen":1.01}`, `{"amountFen":1,"ownerId":3}`} {
		if post("bad", bad).Code != 400 {
			t.Fatal("非法金额或身份")
		}
	}
	if post("", body).Code != 400 {
		t.Fatal("缺少请求号")
	}
	ch := make(chan *httptest.ResponseRecorder, 10)
	for range 10 {
		go func() { ch <- post("topup-1", body) }()
	}
	original := ""
	for range 10 {
		w := <-ch
		if w.Code != 201 {
			t.Fatal(w.Code)
		}
		if original == "" {
			original = w.Body.String()
		}
		if original != w.Body.String() {
			t.Fatal("重试结果不同")
		}
	}
	if post("topup-1", `{"amountFen":3000}`).Code != 409 {
		t.Fatal("请求号冲突")
	}
	if post("topup-2", body).Code != 201 || post("topup-1", body).Body.String() != original {
		t.Fatal("重放未返回原结果")
	}
	mustExec(t, db, "ALTER TABLE ledger ADD CONSTRAINT fail_probe CHECK (delta_fen<>123)")
	if post("rollback", `{"amountFen":123}`).Code != 500 {
		t.Fatal("未触发写入故障")
	}
	a := requestV2(t, r, "/wallet", "student-a", "", 200)
	if a["availableFen"] != float64(4000) || a["withdrawableFen"] != float64(0) || a["frozenFen"] != float64(0) {
		t.Fatal("余额错误", a)
	}
	if requestV2(t, r, "/wallet", "student-b", "", 200)["availableFen"] != float64(0) {
		t.Fatal("串账")
	}
	if len(requestV2(t, r, "/wallet/entries?kind=topup", "student-a", "", 200)["items"].([]any)) != 2 {
		t.Fatal("流水错误")
	}
	mustExec(t, db, "ALTER TABLE ledger DROP CONSTRAINT fail_probe")
	var result map[string]any
	w := post("rollback", `{"amountFen":123}`)
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result["availableFen"] != float64(4123) {
		t.Fatal("失败后重试错误", w.Code)
	}
}

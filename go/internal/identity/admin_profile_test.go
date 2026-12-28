package identity

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/jpeg"
	"strings"
	"testing"
)

func TestAdminProfileSelfService(t *testing.T) {
	db, r, token := campusFixture(t)
	const path = "/admin/profile"
	const credentials = `{"number":"reviewer","password":"DemoTest123"}`
	login := func() map[string]any { return requestV2(t, r, "/admin/login", "", credentials, 200) }
	check := func(data any, name, avatar string) {
		t.Helper()
		profile, ok := data.(map[string]any)
		if !ok || len(profile) != 2 || profile["nickname"] != name || profile["avatar"] != avatar {
			t.Fatal("管理员头像或昵称不符合预期")
		}
	}
	check(login()["adminProfile"], "reviewer", "leaf")
	requestV2(t, r, path, "", `{"nickname":"跨账号"}`, 401)
	mustExec(t, db, `INSERT INTO accounts(school,role,number,password_hash) VALUES ('demo','student','stu','dummy'),('second','admin','another','dummy'),('demo','admin','staff','dummy')`)
	for i, who := range []string{"student", "other", "staff"} {
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?,now()+interval '1 hour')", digest(who), i+2)
	}
	for _, who := range []string{"student", "other"} {
		requestV2(t, r, path, who, `{"nickname":"跨账号"}`, 403)
	}
	for _, in := range []string{`{}`, `{"nickname":" "}`, `{"nickname":"A\nB"}`, `{"nickname":"` + strings.Repeat("长", 25) + `"}`, `{"avatar":"https://invalid.example/1"}`, `{"avatar":"data:image/jpeg;base64,QUJD"}`, `{"avatar":"sun","nickname":"两项"}`, `{"nickname":"其他","schoolAdmin":true}`, `{"adminId":"4","nickname":"其他"}`, `{"school":"second","avatar":"sun"}`} {
		requestV2(t, r, path, token, in, 400)
	}
	requestV2(t, r, path+"?adminId=4", token, `{"avatar":"book"}`, 400)
	for range 2 {
		check(requestV2(t, r, path, token, `{"nickname":"  校园服务台  "}`, 200), "校园服务台", "leaf")
	}
	check(requestV2(t, r, path, "staff", `{"avatar":"book"}`, 200), "staff", "book")
	check(requestV2(t, r, path, token, `{"avatar":"sun"}`, 200), "校园服务台", "sun")
	check(login()["adminProfile"], "校园服务台", "sun")
	requestV2(t, r, "/admin/managers", token, "", 403)
	mustExec(t, db, "UPDATE accounts SET school_admin=true WHERE id=1")
	check(requestV2(t, r, path, token, `{"nickname":"校务中心"}`, 200), "校务中心", "sun")
	if login()["schoolAdmin"] != true {
		t.Fatal("不应修改管理等级")
	}
	mustExec(t, db, "UPDATE accounts SET must_change_password=true WHERE id=1")
	requestV2(t, r, path, token, `{"avatar":"leaf"}`, 403)
	mustExec(t, db, "UPDATE accounts SET must_change_password=false WHERE id=1")
	mustExec(t, db, "ALTER TABLE profiles ADD CONSTRAINT fail_profile CHECK(nickname<>'失败')")
	requestV2(t, r, path, token, `{"nickname":"失败"}`, 500)
	check(login()["adminProfile"], "校务中心", "sun")
	requestV2(t, r, "/password/change", token, `{"currentPassword":"DemoTest123","newPassword":"NewDemo123"}`, 204)
	requestV2(t, r, path, token, `{"avatar":"book"}`, 401)
	check(requestV2(t, r, "/admin/login", "", strings.Replace(credentials, "DemoTest123", "NewDemo123", 1), 200)["adminProfile"], "校务中心", "sun")
}

func TestAdminAvatarUpload(t *testing.T) {
	_, r, token := campusFixture(t)
	upload := func(width, height int, extra string, want int) map[string]any {
		t.Helper()
		var b bytes.Buffer
		if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, height)), nil); err != nil {
			t.Fatal(err)
		}
		b.WriteString(extra)
		payload, _ := json.Marshal(map[string]string{"avatar": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b.Bytes())})
		return requestV2(t, r, "/admin/profile", token, string(payload), want)
	}
	upload(2000, 2000, "", 400)
	upload(64, 80, "", 400)
	upload(96, 96, strings.Repeat("x", 100000), 400)
	out := upload(192, 192, strings.Repeat("private-metadata", 600), 200)
	avatar, ok := out["avatar"].(string)
	if !ok || !strings.HasPrefix(avatar, "data:image/jpeg;base64,") {
		t.Fatal("缺少头像")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(avatar, "data:image/jpeg;base64,"))
	if err != nil || bytes.Contains(raw, []byte("private-metadata")) {
		t.Fatal("头像未规范化")
	}
	if _, err = jpeg.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	profile := requestV2(t, r, "/admin/profile", token, `{"nickname":"校务"}`, 200)
	if profile["avatar"] != avatar {
		t.Fatal("修改昵称不能重置头像")
	}
}

package identity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// N04 使用隔离库与本进程的回环 HTTP 服务，只构造列表所需的虚构订单。
func TestHallLoad(t *testing.T) {
	db, handler, _ := campusFixture(t)
	const users, rounds = 20, 10
	for i := 0; i <= users; i++ {
		name := fmt.Sprintf("demo-list-%d", i)
		mustExec(t, db, "INSERT INTO accounts(school,role,number,password_hash,verified_at) VALUES('demo','student',?,'dummy',now())", name)
		mustExec(t, db, "INSERT INTO sessions VALUES (?,?,now()+interval '1 hour')", digest(name), i+2)
	}
	mustExec(t, db, `WITH tasks AS (
 INSERT INTO orders(school,payer_id,amount_fen,deadline) SELECT 'demo',2,100+i%5000,now()+interval '2 hours' FROM generate_series(1,10000) i RETURNING id
 ) INSERT INTO errands(id,school,title,category,pickup,destination,details)
 SELECT id,'demo','模拟取件','pickup','east-library','east-canteen','内部测试说明' FROM tasks`)
	mustExec(t, db, "ANALYZE orders")
	mustExec(t, db, "ANALYZE errands")
	server := httptest.NewServer(handler)
	defer server.Close()
	client := server.Client()
	client.Timeout = 10 * time.Second
	type sample struct {
		duration time.Duration
		ok       bool
		status   int
	}
	results := make(chan sample, users*rounds)
	start := make(chan struct{})
	for i := 1; i <= users; i++ {
		go func() {
			token := fmt.Sprintf("demo-list-%d", i)
			<-start
			for range rounds {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/v2/hall?campus=east", nil)
				if err != nil {
					results <- sample{}
					continue
				}
				req.Header.Set("Authorization", "Bearer "+token)
				begin := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					results <- sample{duration: time.Since(begin)}
					continue
				}
				var page struct {
					Items []struct {
						ID      string `json:"id"`
						Details string `json:"details"`
					} `json:"items"`
				}
				err = json.NewDecoder(resp.Body).Decode(&page)
				resp.Body.Close()
				ok := err == nil && resp.StatusCode == 200 && len(page.Items) == 50
				for _, row := range page.Items {
					ok = ok && row.ID != "" && row.Details == ""
				}
				results <- sample{time.Since(begin), ok, resp.StatusCode}
			}
		}()
	}
	close(start)
	times := make([]time.Duration, 0, users*rounds)
	for range users * rounds {
		s := <-results
		if !s.ok {
			t.Errorf("列表响应异常 HTTP %d，耗时 %s", s.status, s.duration)
		}
		times = append(times, s.duration)
	}
	slices.Sort(times)
	p95 := times[(95*len(times)+99)/100-1]
	t.Logf("10000 条任务，%d 并发，%d 次请求，P95=%s，最大=%s", users, len(times), p95, times[len(times)-1])
	if p95 > 2*time.Second {
		t.Fatal("P95 超过 2 秒")
	}
}

func TestHallMerge(t *testing.T) {
	f := promotionFixture(t)
	start := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	f.post("seller", "skills", "photo", fmt.Sprintf(`{"title":"摄影","tag":"摄影","priceFen":1200,"content":"精修","building":"east-library","slots":[{"start":"%s","end":"%s"}]}`, start.Format(time.RFC3339), start.Add(time.Hour).Format(time.RFC3339)), 201)
	mustExec(t, f.db, `WITH tasks AS (
 INSERT INTO orders(school,payer_id,amount_fen,deadline) SELECT 'demo',3,500+i,?::timestamptz+interval '1 minute' FROM generate_series(1,60) i RETURNING id
 ) INSERT INTO errands(id,school,title,category,pickup,destination,details)
 SELECT id,'demo','代取','pickup','east-library','east-canteen','内部说明' FROM tasks`, start)
	rows := f.rows("runner", "/hall?campus=east&building=east-library&minFen=505")
	if len(rows) != 50 || rows[0].(map[string]any)["category"] != "skill" || rows[1].(map[string]any)["id"] != "60" || rows[49].(map[string]any)["id"] != "12" {
		t.Fatal("列表合并顺序")
	}
	rows = f.rows("runner", "/hall?campus=east&category=pickup&sort=asc&minFen=511&maxFen=513")
	if len(rows) != 3 || rows[0].(map[string]any)["id"] != "11" {
		t.Fatal(rows)
	}
	mustExec(t, f.db, "UPDATE accounts SET restricted_until=now()+interval '1 hour' WHERE id=2")
	if len(f.rows("runner", "/hall?campus=east&category=skill")) != 0 || len(f.rows("runner", "/hall?campus=west")) != 0 {
		t.Fatal("账号限制或校区过滤失效")
	}
}

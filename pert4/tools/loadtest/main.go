// Alat uji beban Modul 9 — BUKAN bagian aplikasi, tidak ikut di-deploy.
//
//	go run ./tools/loadtest -mode crowd|credits|swap|supervisor
//
// Server harus sedang berjalan. Alat ini mereset data uji sendiri di awal.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/config"
	"latihan-fiber/pert4/database"
	"latihan-fiber/pert4/helper"
)

var (
	baseURL string
	pool    *pgxpool.Pool
	jwtMgr  *helper.JWTManager
	httpc   = &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{
		MaxIdleConnsPerHost: 200, MaxConnsPerHost: 200}}
)

// fire menjalankan n pekerjaan serentak. Semua goroutine menunggu di depan
// "gerbang" start yang dibuka setelah SEMUA siap. Parameter out bertipe
// chan<- string (hanya-kirim): goroutine memang hanya mengirim hasil.
func fire(n int, job func(i int) string) map[string]int {
	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan string, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int, out chan<- string) {
			defer wg.Done()
			<-start
			out <- job(i)
		}(i, results)
	}
	close(start)
	wg.Wait()
	close(results)

	tally := map[string]int{}
	for r := range results {
		tally[r]++
	}
	return tally
}

type student struct {
	ID    int
	Token string
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "FATAL:", err)
		os.Exit(1)
	}
}

func token(id int, username, role string) string {
	t, err := jwtMgr.GenerateAccess(model.User{ID: id, Username: username, Role: role})
	must(err)
	return t
}

func loadStudents(ctx context.Context, n int) []student {
	rows, err := pool.Query(ctx,
		"SELECT id, username FROM users WHERE username LIKE 'mhs%' ORDER BY username LIMIT $1", n)
	must(err)
	defer rows.Close()
	var out []student
	for rows.Next() {
		var s student
		var u string
		must(rows.Scan(&s.ID, &u))
		s.Token = token(s.ID, u, "user")
		out = append(out, s)
	}
	if len(out) < n {
		must(fmt.Errorf("hanya %d akun mhs*, butuh %d — jalankan migration 007", len(out), n))
	}
	return out
}

func courseID(ctx context.Context, code string) int {
	var id int
	must(pool.QueryRow(ctx, "SELECT id FROM courses WHERE code=$1", code).Scan(&id))
	return id
}

func reset(ctx context.Context) {
	for _, q := range []string{
		`DELETE FROM enrollments WHERE user_id IN (SELECT id FROM users WHERE username LIKE 'mhs%')`,
		`UPDATE courses c SET enrolled_count=(SELECT COUNT(*) FROM enrollments e WHERE e.course_id=c.id)`,
		`DELETE FROM supervisions WHERE student_id IN (SELECT id FROM students WHERE nim LIKE 'LT%')`,
		`UPDATE supervisors s SET supervised_count=(SELECT COUNT(*) FROM supervisions v WHERE v.supervisor_id=s.id)`,
	} {
		_, err := pool.Exec(ctx, q)
		must(err)
	}
}

func deadlocks(ctx context.Context) int {
	var n int
	must(pool.QueryRow(ctx,
		"SELECT deadlocks FROM pg_stat_database WHERE datname=current_database()").Scan(&n))
	return n
}

// call mengirim satu request dan mengembalikan label hasil: "201 OK" atau "409 CODE".
func call(method, path, tok string, body any) string {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, baseURL+path, rdr)
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpc.Do(req)
	if err != nil {
		return "ERR " + err.Error()
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 300 {
		return fmt.Sprintf("%d OK", resp.StatusCode)
	}
	var e struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(raw, &e)
	return fmt.Sprintf("%d %s", resp.StatusCode, e.Code)
}

func report(res map[string]int, took time.Duration) {
	fmt.Println("hasil request:")
	keys := make([]string, 0, len(res))
	for k := range res {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  %-32s %d\n", k, res[k])
	}
	fmt.Printf("waktu total : %dms\n", took.Milliseconds())
}

func courseConsistency(ctx context.Context, code string) {
	var quota, cnt, rows int
	must(pool.QueryRow(ctx, `SELECT c.quota, c.enrolled_count,
		(SELECT COUNT(*) FROM enrollments e WHERE e.course_id=c.id) FROM courses c WHERE c.code=$1`, code).
		Scan(&quota, &cnt, &rows))
	verdict := "KONSISTEN"
	if cnt != rows || cnt > quota {
		verdict = "TIDAK KONSISTEN"
	}
	fmt.Printf("%s  kuota=%d  enrolled_count=%d  baris enrollments=%d  -> %s\n", code, quota, cnt, rows, verdict)
}

func main() {
	mode := flag.String("mode", "crowd", "crowd | credits | swap | supervisor")
	flag.StringVar(&baseURL, "url", "http://localhost:3000/api/v1", "base URL API")
	flag.Parse()

	config.LoadEnv()
	jwtMgr = helper.NewJWTManager(config.GetEnv("JWT_SECRET", ""),
		config.GetEnv("JWT_ISSUER", "praktikum-backend"), 15*time.Minute)
	pool = database.NewPostgresPool()
	defer pool.Close()
	ctx := context.Background()
	reset(ctx)

	switch *mode {
	case "crowd":
		id := courseID(ctx, "IF399")
		sts := loadStudents(ctx, 60)
		fmt.Println("60 mahasiswa berebut kelas IF399 (kuota 5) secara serentak...")
		t0 := time.Now()
		res := fire(60, func(i int) string {
			return call("POST", fmt.Sprintf("/courses/%d/enroll", id), sts[i].Token, nil)
		})
		report(res, time.Since(t0))
		courseConsistency(ctx, "IF399")

	case "credits":
		sts := loadStudents(ctx, 10)
		codes := []string{"IF101", "IF102", "IF301", "IF302", "IF303", "IF304",
			"IF305", "IF306", "IF307", "IF308", "IF309", "IF310"}
		ids := make([]int, len(codes))
		for i, c := range codes {
			ids[i] = courseID(ctx, c)
		}
		fmt.Println("10 mahasiswa x 12 kelas 3 SKS secara serentak (batas 24 SKS)...")
		t0 := time.Now()
		res := fire(10*12, func(i int) string {
			return call("POST", fmt.Sprintf("/courses/%d/enroll", ids[i%12]), sts[i/12].Token, nil)
		})
		report(res, time.Since(t0))
		var worst int
		must(pool.QueryRow(ctx, `SELECT COALESCE(MAX(t),0) FROM (SELECT SUM(c.credits) t FROM enrollments e
			JOIN courses c ON c.id=e.course_id JOIN users u ON u.id=e.user_id
			WHERE u.username LIKE 'mhs%' GROUP BY e.user_id) x`).Scan(&worst))
		v := "KONSISTEN"
		if worst > 24 {
			v = "TIDAK KONSISTEN"
		}
		fmt.Printf("SKS tertinggi seorang mahasiswa = %d -> %s\n", worst, v)

	case "swap":
		sts := loadStudents(ctx, 40)
		a, b := courseID(ctx, "IF101"), courseID(ctx, "IF102")
		for i, s := range sts { // 20 mhs di IF101, 20 mhs di IF102
			cid := a
			if i >= 20 {
				cid = b
			}
			_, err := pool.Exec(ctx, "INSERT INTO enrollments (course_id,user_id) VALUES ($1,$2)", cid, s.ID)
			must(err)
		}
		_, err := pool.Exec(ctx, `UPDATE courses c SET enrolled_count=(SELECT COUNT(*) FROM enrollments e WHERE e.course_id=c.id)`)
		must(err)
		before := deadlocks(ctx)
		fmt.Println("20 pasang mahasiswa pindah kelas berlawanan arah secara serentak...")
		t0 := time.Now()
		res := fire(40, func(i int) string {
			from, to := a, b
			if i >= 20 {
				from, to = b, a
			}
			return call("POST", "/enrollments/swap", sts[i].Token,
				map[string]int{"from_course_id": from, "to_course_id": to})
		})
		report(res, time.Since(t0))
		fmt.Printf("deadlock terdeteksi PostgreSQL selama uji: %d\n", deadlocks(ctx)-before)
		courseConsistency(ctx, "IF101")
		courseConsistency(ctx, "IF102")

	case "supervisor": // D.3: 30 penetapan serentak ke pembimbing berkuota 3
		var owner int
		must(pool.QueryRow(ctx, "SELECT id FROM users WHERE username='mhs001'").Scan(&owner))
		for i := 1; i <= 30; i++ {
			_, err := pool.Exec(ctx, `INSERT INTO students (nim,name,grade,owner_id)
				VALUES ($1,$2,3.00,$3) ON CONFLICT DO NOTHING`,
				fmt.Sprintf("LT%03d", i), fmt.Sprintf("Uji Beban %03d", i), owner)
			must(err)
		}
		rows, err := pool.Query(ctx, "SELECT id FROM students WHERE nim LIKE 'LT%' ORDER BY nim")
		must(err)
		var sids []int
		for rows.Next() {
			var id int
			must(rows.Scan(&id))
			sids = append(sids, id)
		}
		rows.Close()
		var sup, quota int
		must(pool.QueryRow(ctx, "SELECT id, quota FROM supervisors ORDER BY id LIMIT 1").Scan(&sup, &quota))
		adm := token(owner, "mhs001", "admin")
		fmt.Printf("30 penetapan serentak ke pembimbing id=%d (kuota %d)...\n", sup, quota)
		t0 := time.Now()
		res := fire(30, func(i int) string {
			return call("POST", fmt.Sprintf("/supervisors/%d/assign", sup), adm,
				map[string]int{"student_id": sids[i]})
		})
		report(res, time.Since(t0))
		var cnt, rws int
		must(pool.QueryRow(ctx, `SELECT s.supervised_count,
			(SELECT COUNT(*) FROM supervisions v WHERE v.supervisor_id=s.id) FROM supervisors s WHERE s.id=$1`, sup).Scan(&cnt, &rws))
		v := "KONSISTEN"
		if cnt != rws || cnt > quota {
			v = "TIDAK KONSISTEN"
		}
		fmt.Printf("pembimbing %d kuota=%d supervised_count=%d baris=%d -> %s\n", sup, quota, cnt, rws, v)

	default:
		must(fmt.Errorf("mode tidak dikenal: %s", *mode))
	}
}

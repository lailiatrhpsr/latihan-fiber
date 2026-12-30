package service_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/service"
	"latihan-fiber/pert4/config"
	"latihan-fiber/pert4/helper"
	"latihan-fiber/pert4/route"
)

// Test di file ini memakai package service_test (black-box): ia hanya dapat
// memakai apa yang di-export oleh package service, persis seperti kode lain
// di luar package. Yang diuji adalah perilaku yang terlihat dari luar —
// status code dan isi response — bukan detail di dalam service.

const (
	studentOfA = 1 // data mahasiswa milik akun userA
	studentOfB = 2 // data mahasiswa milik akun userB
	userA      = 7
	userB      = 8
	userAdmin  = 9
)

type testEnv struct {
	app *fiber.App
	jwt *helper.JWTManager
}

// newTestEnv menyusun aplikasi lengkap — middleware, route, dan error
// handler yang SAMA dengan production — tetapi repository-nya diganti fake.
// Setiap test memanggil fungsi ini sendiri sehingga mendapat fake yang BARU:
// tidak ada data yang terbawa dari test lain.
func newTestEnv(t *testing.T) testEnv {
	t.Helper()

	portfolios := newFakePortfolioRepo()
	students := &fakeStudentRepo{
		students: map[int]model.Student{
			studentOfA: {ID: studentOfA, NIM: "081211233001", Name: "Mahasiswa A", OwnerID: userA},
			studentOfB: {ID: studentOfB, NIM: "081211233002", Name: "Mahasiswa B", OwnerID: userB},
		},
	}

	jwtManager := helper.NewJWTManager("secret-khusus-test-minimal-32-karakter", "test", time.Minute)
	perms := helper.NewPermissionSet(map[string][]string{
		"admin": {"student:read:any", "student:update:any"},
	})

	app := config.NewApp(slog.New(slog.NewTextHandler(io.Discard, nil)), route.Dependencies{
		JWT:              jwtManager,
		Permissions:      perms,
		PortfolioService: service.NewPortfolioService(portfolios, students, perms),
	})

	return testEnv{app: app, jwt: jwtManager}
}

// do mengirim request atas nama userID dengan role "user" TANPA membuka port
// jaringan. app.Test menjalankan seluruh rantai middleware dan handler secara
// langsung. Body response yang kosong (mis. 204) menghasilkan map nil.
func (e testEnv) do(t *testing.T, userID int, method, path, body string) (int, map[string]any) {
	t.Helper()
	return e.doAs(t, userID, "user", method, path, body)
}

func (e testEnv) doAs(t *testing.T, userID int, role, method, path, body string) (int, map[string]any) {
	t.Helper()

	token, err := e.jwt.GenerateAccess(model.User{ID: userID, Username: "mhs" + strconv.Itoa(userID), Role: role})
	if err != nil {
		t.Fatalf("membuat token: %v", err)
	}

	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.app.Test(req, -1) // -1: tanpa batas waktu
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s: membaca body: %v", method, path, err)
	}
	if len(raw) == 0 {
		return resp.StatusCode, nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("%s %s: response bukan JSON: %v (body: %s)", method, path, err, raw)
	}
	return resp.StatusCode, parsed
}

// Teknologi sengaja ditulis berantakan: "Go", " go ", "MongoDB".
const validPortfolio = `{"headline": "Backend developer pemula", "bio": "Suka Go dan MongoDB.",
 "projects": [{"title": "API Kampus", "technologies": ["Go", " go ", "MongoDB"], "year": 2026}]}`

const portfolioPath = "/api/v1/students/1/portfolio"

func TestGetPortfolio_NotCreatedYet(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.do(t, userA, http.MethodGet, portfolioPath, "")
	if status != http.StatusNotFound || body["code"] != "NOT_FOUND" {
		t.Errorf("dapat %d %v, seharusnya 404 NOT_FOUND", status, body["code"])
	}
}

func TestPutPortfolio_CreateThenRead(t *testing.T) {
	env := newTestEnv(t)

	status, body := env.do(t, userA, http.MethodPut, portfolioPath, validPortfolio)
	if status != http.StatusCreated {
		t.Fatalf("status = %d, seharusnya 201 (body: %v)", status, body)
	}
	data := body["data"].(map[string]any)
	projects := data["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("jumlah proyek = %d, seharusnya 1", len(projects))
	}
	techs := projects[0].(map[string]any)["technologies"].([]any)
	if len(techs) != 2 || techs[0] != "go" || techs[1] != "mongodb" {
		t.Errorf("technologies = %v, seharusnya [go mongodb] setelah dinormalisasi", techs)
	}

	status, read := env.do(t, userA, http.MethodGet, portfolioPath, "")
	if status != http.StatusOK {
		t.Fatalf("GET setelah PUT: status = %d, seharusnya 200", status)
	}
	if h := read["data"].(map[string]any)["headline"]; h != "Backend developer pemula" {
		t.Errorf("headline = %v, seharusnya yang baru disimpan", h)
	}
}

func TestPutPortfolio_Rejected(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		body       string
		wantStatus int
		wantCode   string
	}{
		{"bukan pemilik data", "/api/v1/students/2/portfolio", validPortfolio, http.StatusForbidden, "FORBIDDEN"},
		{"mahasiswa tidak ada", "/api/v1/students/99/portfolio", validPortfolio, http.StatusNotFound, "NOT_FOUND"},
		{"id bukan angka", "/api/v1/students/abc/portfolio", validPortfolio, http.StatusBadRequest, "BAD_REQUEST"},
		{"headline terlalu pendek", portfolioPath, `{"headline": "abc"}`, http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
		{"URL proyek bukan http/https", portfolioPath,
			`{"headline": "Backend developer pemula", "projects": [{"title": "API Kampus", "technologies": ["go"], "url": "javascript:alert(1)", "year": 2026}]}`,
			http.StatusUnprocessableEntity, "VALIDATION_ERROR"},
		{"body bukan JSON", portfolioPath, `{headline:`, http.StatusBadRequest, "BAD_REQUEST"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := newTestEnv(t)
			status, body := env.do(t, userA, http.MethodPut, tt.path, tt.body)
			if status != tt.wantStatus || body["code"] != tt.wantCode {
				t.Errorf("dapat %d %v, seharusnya %d %s", status, body["code"], tt.wantStatus, tt.wantCode)
			}
		})
	}
}

// PUT kedua bukan kesalahan: ia MENGGANTI isi portofolio (semantik PUT),
// ditandai 200 dan bukan 201.
func TestPutPortfolio_Twice(t *testing.T) {
	env := newTestEnv(t)

	if status, _ := env.do(t, userB, http.MethodPut, "/api/v1/students/2/portfolio", validPortfolio); status != http.StatusCreated {
		t.Fatalf("PUT pertama: status = %d, seharusnya 201", status)
	}
	status, body := env.do(t, userB, http.MethodPut, "/api/v1/students/2/portfolio",
		`{"headline": "Headline yang sudah diganti"}`)
	if status != http.StatusOK {
		t.Fatalf("PUT kedua: status = %d, seharusnya 200 (body: %v)", status, body)
	}
	data := body["data"].(map[string]any)
	if n := len(data["projects"].([]any)); n != 0 {
		t.Errorf("jumlah proyek setelah diganti = %d, seharusnya 0", n)
	}
}

func TestAdmin_CanReadOthersPortfolio(t *testing.T) {
	env := newTestEnv(t)

	if status, _ := env.do(t, userB, http.MethodPut, "/api/v1/students/2/portfolio", validPortfolio); status != http.StatusCreated {
		t.Fatalf("menyiapkan portofolio B: status = %d", status)
	}

	// userA bukan pemilik dan bukan admin.
	if status, _ := env.do(t, userA, http.MethodGet, "/api/v1/students/2/portfolio", ""); status != http.StatusForbidden {
		t.Errorf("userA membaca portofolio B: status = %d, seharusnya 403", status)
	}
	// admin memegang student:read:any.
	if status, _ := env.doAs(t, userAdmin, "admin", http.MethodGet, "/api/v1/students/2/portfolio", ""); status != http.StatusOK {
		t.Errorf("admin membaca portofolio B: status = %d, seharusnya 200", status)
	}
}

func TestAddAndRemoveProject(t *testing.T) {
	env := newTestEnv(t)
	env.do(t, userA, http.MethodPut, portfolioPath, `{"headline": "Backend developer pemula"}`)

	status, body := env.do(t, userA, http.MethodPost, portfolioPath+"/projects",
		`{"title": "Toko Online", "technologies": ["Go", "Redis"], "year": 2026}`)
	if status != http.StatusCreated {
		t.Fatalf("tambah proyek: status = %d, seharusnya 201 (body: %v)", status, body)
	}
	projects := body["data"].(map[string]any)["projects"].([]any)
	if len(projects) != 1 {
		t.Fatalf("jumlah proyek = %d, seharusnya 1", len(projects))
	}
	id := projects[0].(map[string]any)["id"].(string)

	if status, _ := env.do(t, userA, http.MethodDelete, portfolioPath+"/projects/"+id, ""); status != http.StatusNoContent {
		t.Errorf("hapus proyek: status = %d, seharusnya 204", status)
	}
	status, body = env.do(t, userA, http.MethodDelete, portfolioPath+"/projects/"+id, "")
	if status != http.StatusNotFound || body["code"] != "NOT_FOUND" {
		t.Errorf("hapus proyek yang sudah tidak ada: dapat %d %v, seharusnya 404 NOT_FOUND", status, body["code"])
	}
}

func TestAddProject_LimitReached(t *testing.T) {
	env := newTestEnv(t)
	env.do(t, userA, http.MethodPut, portfolioPath, `{"headline": "Backend developer pemula"}`)

	const project = `{"title": "Proyek Latihan", "technologies": ["go"], "year": 2026}`
	for i := 1; i <= 20; i++ {
		if status, _ := env.do(t, userA, http.MethodPost, portfolioPath+"/projects", project); status != http.StatusCreated {
			t.Fatalf("proyek ke-%d: status = %d, seharusnya 201", i, status)
		}
	}
	status, body := env.do(t, userA, http.MethodPost, portfolioPath+"/projects", project)
	if status != http.StatusConflict || body["code"] != "PROJECT_LIMIT" {
		t.Errorf("proyek ke-21: dapat %d %v, seharusnya 409 PROJECT_LIMIT", status, body["code"])
	}
}

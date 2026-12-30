//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"testing"

	"latihan-fiber/pert4/app/model"
)

// D.2 butir 1 — POST /enrollments/swap ke kelas yang sudah penuh.
//
// Swap menjalankan beberapa langkah dalam SATU transaction: keluar dari kelas
// asal, lalu masuk ke kelas tujuan. Bila kelas tujuan penuh, langkah pertama
// yang sudah terlanjur dikerjakan harus ikut dibatalkan.
func TestSwapEndpoint_TargetCourseFull(t *testing.T) {
	a := newAPI(t)
	student := seedStudent(t)
	rival := seedStudent(t)
	from := seedCourse(t, 3, 40)
	to := seedCourse(t, 3, 1) // hanya satu kursi

	if status, _ := a.enroll(t, student, from.ID); status != http.StatusCreated {
		t.Fatalf("mahasiswa mendaftar ke kelas asal: status = %d, seharusnya 201", status)
	}
	if status, _ := a.enroll(t, rival, to.ID); status != http.StatusCreated {
		t.Fatalf("lawan mengisi satu-satunya kursi kelas tujuan: status = %d, seharusnya 201", status)
	}

	body := fmt.Sprintf(`{"from_course_id": %d, "to_course_id": %d}`, from.ID, to.ID)
	status, code := a.call(t, student, http.MethodPost, "/api/v1/enrollments/swap", body)
	if status != http.StatusConflict || code != "COURSE_FULL" {
		t.Fatalf("swap ke kelas penuh: dapat %d %s, seharusnya 409 COURSE_FULL", status, code)
	}

	// Mahasiswa TETAP terdaftar di kelas asal, dan tidak masuk kelas tujuan.
	if n := countRows(t, `SELECT COUNT(*) FROM enrollments WHERE user_id = $1 AND course_id = $2`, student.ID, from.ID); n != 1 {
		t.Errorf("pendaftaran di kelas asal = %d, seharusnya 1 (tetap terdaftar)", n)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM enrollments WHERE user_id = $1 AND course_id = $2`, student.ID, to.ID); n != 0 {
		t.Errorf("pendaftaran di kelas tujuan = %d, seharusnya 0", n)
	}

	// enrolled_count kedua kelas tidak berubah.
	if n := countRows(t, `SELECT enrolled_count FROM courses WHERE id = $1`, from.ID); n != 1 {
		t.Errorf("enrolled_count kelas asal = %d, seharusnya 1", n)
	}
	if n := countRows(t, `SELECT enrolled_count FROM courses WHERE id = $1`, to.ID); n != 1 {
		t.Errorf("enrolled_count kelas tujuan = %d, seharusnya 1", n)
	}

	// Swap yang gagal tidak boleh meninggalkan event di outbox.
	if n := countRows(t,
		`SELECT COUNT(*) FROM outbox WHERE (payload->>'user_id')::INT = $1 AND event_type = $2`,
		student.ID, model.EventEnrollmentSwapped); n != 0 {
		t.Errorf("event enrollment.swapped = %d, seharusnya 0", n)
	}
}

// D.2 butir 2 — DELETE /courses/:id/enroll.
func TestDropEndpoint_Success(t *testing.T) {
	a := newAPI(t)
	student := seedStudent(t)
	course := seedCourse(t, 3, 40)

	if status, _ := a.enroll(t, student, course.ID); status != http.StatusCreated {
		t.Fatalf("mendaftar: status = %d, seharusnya 201", status)
	}
	if n := countRows(t, `SELECT enrolled_count FROM courses WHERE id = $1`, course.ID); n != 1 {
		t.Fatalf("enrolled_count setelah mendaftar = %d, seharusnya 1", n)
	}

	status, _ := a.call(t, student, http.MethodDelete, fmt.Sprintf("/api/v1/courses/%d/enroll", course.ID), "")
	if status != http.StatusNoContent {
		t.Fatalf("keluar dari kelas: status = %d, seharusnya 204", status)
	}

	if n := countRows(t, `SELECT COUNT(*) FROM enrollments WHERE user_id = $1 AND course_id = $2`, student.ID, course.ID); n != 0 {
		t.Errorf("baris enrollment = %d, seharusnya 0", n)
	}
	if n := countRows(t, `SELECT enrolled_count FROM courses WHERE id = $1`, course.ID); n != 0 {
		t.Errorf("enrolled_count = %d, seharusnya 0 (berkurang satu)", n)
	}
	if n := countRows(t,
		`SELECT COUNT(*) FROM outbox WHERE (payload->>'user_id')::INT = $1 AND event_type = $2`,
		student.ID, model.EventEnrollmentDropped); n != 1 {
		t.Errorf("event enrollment.dropped = %d, seharusnya tepat 1", n)
	}
}

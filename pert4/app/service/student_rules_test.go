package service

import (
	"testing"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/helper"
)

// Perhatikan: pengujian di file ini tidak menyalakan server, tidak
// menyentuh database, dan tidak membuat fiber.Ctx sama sekali.

func TestValidateCreateStudent(t *testing.T) {
	cases := []struct {
		name    string
		req     model.CreateStudentRequest
		wantErr bool
	}{
		{"data lengkap dan valid", model.CreateStudentRequest{NIM: "2023100123", Name: "Budi Santoso", Grade: 80}, false},
		{"nim kosong", model.CreateStudentRequest{NIM: "", Name: "Budi Santoso", Grade: 80}, true},
		{"nim bukan 10 digit", model.CreateStudentRequest{NIM: "12345", Name: "Budi Santoso", Grade: 80}, true},
		{"nim tahun angkatan tidak masuk akal", model.CreateStudentRequest{NIM: "1899100123", Name: "Budi Santoso", Grade: 80}, true},
		{"name kosong", model.CreateStudentRequest{NIM: "2023100123", Name: "", Grade: 80}, true},
		{"grade di atas 100", model.CreateStudentRequest{NIM: "2023100123", Name: "Budi Santoso", Grade: 150}, true},
		{"grade negatif", model.CreateStudentRequest{NIM: "2023100123", Name: "Budi Santoso", Grade: -1}, true},
	}
	for _, tc := range cases {
		errs := helper.ValidateStruct(tc.req)
		if tc.wantErr && errs == nil {
			t.Errorf("%s: harap ada error, tidak dapat satu pun", tc.name)
		}
		if !tc.wantErr && errs != nil {
			t.Errorf("%s: tidak harap error, tetapi dapat %v", tc.name, errs)
		}
	}
}

func TestValidateReplaceStudent(t *testing.T) {
	cases := []struct {
		name    string
		req     model.ReplaceStudentRequest
		wantErr bool
	}{
		{"data lengkap dan valid", model.ReplaceStudentRequest{NIM: "2023100123", Name: "Sari Dewi", Grade: 90}, false},
		{"nim kosong pada PUT", model.ReplaceStudentRequest{NIM: "", Name: "Sari Dewi", Grade: 90}, true},
	}
	for _, tc := range cases {
		errs := helper.ValidateStruct(tc.req)
		if tc.wantErr && errs == nil {
			t.Errorf("%s: harap ada error, tidak dapat satu pun", tc.name)
		}
		if !tc.wantErr && errs != nil {
			t.Errorf("%s: tidak harap error, tetapi dapat %v", tc.name, errs)
		}
	}
}

func TestApplyPatch(t *testing.T) {
	initial := model.Student{ID: 1, NIM: "2020100111", Name: "Sari", Grade: 70, IsActive: true}
	newGrade := 95.0

	result := ApplyPatch(initial, model.PatchStudentRequest{Grade: &newGrade})
	if result.Grade != 95.0 {
		t.Error("grade seharusnya berubah menjadi 95")
	}
	if result.Name != "Sari" {
		t.Error("field yang tidak dikirim seharusnya tidak berubah")
	}
}

func TestIsEmptyPatch(t *testing.T) {
	if !IsEmptyPatch(model.PatchStudentRequest{}) {
		t.Error("body tanpa field apa pun seharusnya dianggap kosong")
	}
	name := "Sari"
	if IsEmptyPatch(model.PatchStudentRequest{Name: &name}) {
		t.Error("body dengan satu field terisi seharusnya TIDAK dianggap kosong")
	}
}

func TestValidatePatchStudentGradeDiLuarBatas(t *testing.T) {
	badGrade := 200.0
	errs := helper.ValidateStruct(model.PatchStudentRequest{Grade: &badGrade})
	if errs == nil {
		t.Error("grade di luar 0-100 seharusnya menghasilkan error validasi")
	}
}
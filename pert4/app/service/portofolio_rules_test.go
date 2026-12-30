package service

import (
	"slices"
	"testing"
	"time"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/helper"
)

func TestNormalizeTechnologies(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{name: "huruf besar dan spasi di tepi", in: []string{" Go ", "MONGODB"}, want: []string{"go", "mongodb"}},
		{name: "duplikat setelah normalisasi", in: []string{"Fiber", "fiber", " FIBER"}, want: []string{"fiber"}},
		{name: "string kosong dibuang", in: []string{"", "   ", "redis"}, want: []string{"redis"}},
		{name: "urutan kemunculan pertama dipertahankan", in: []string{"b", "a", "B"}, want: []string{"b", "a"}},
		{name: "input kosong", in: []string{}, want: []string{}},
		{name: "input nil", in: nil, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NormalizeTechnologies(tt.in)
			// slices.Equal membandingkan isi dan urutan. Operator == tidak
			// dapat dipakai untuk slice di Go.
			if !slices.Equal(got, tt.want) {
				t.Errorf("NormalizeTechnologies(%q) = %q, seharusnya %q", tt.in, got, tt.want)
			}
			// Hasil tidak boleh nil: response JSON harus berisi [] bukan null.
			if got == nil {
				t.Errorf("NormalizeTechnologies(%q) mengembalikan nil", tt.in)
			}
		})
	}
}

func TestValidWebURL(t *testing.T) {
	cases := map[string]bool{
		"":                          true,
		"https://github.com/andi/x": true,
		"http://localhost:3000":     true,
		"javascript:alert(1)":       false,
		"ftp://example.com/file":    false,
		"github.com/andi/x":         false,
		"https://":                  false,
	}
	for raw, want := range cases {
		if got := ValidWebURL(raw); got != want {
			t.Errorf("ValidWebURL(%q) = %v, diharapkan %v", raw, got, want)
		}
	}
}

func TestPrepareProjectYear(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	in := model.ProjectInput{Title: "API Kampus", Technologies: []string{"Go"}, Year: 2027}
	if _, errs := PrepareProject(in, "", now); errs != nil {
		t.Errorf("tahun depan seharusnya diterima, dapat %v", errs)
	}
	in.Year = 2028
	if _, errs := PrepareProject(in, "projects[0].", now); errs["projects[0].year"] == "" {
		t.Errorf("tahun 2028 seharusnya ditolak, dapat %v", errs)
	}
}

func TestPrepareCertificate(t *testing.T) {
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	ok := model.CertificateInput{Name: "Belajar Go", Issuer: "Dicoding", IssuedAt: "2026-05-01"}
	if _, errs := PrepareCertificate(ok, "", now); errs != nil {
		t.Errorf("sertifikat valid ditolak: %v", errs)
	}
	future := ok
	future.IssuedAt = "2027-01-01"
	if _, errs := PrepareCertificate(future, "", now); errs == nil {
		t.Error("tanggal masa depan seharusnya ditolak")
	}
}

func TestValidatePutPortfolio(t *testing.T) {
	valid := model.PutPortfolioRequest{
		Headline: "Backend developer pemula",
		Projects: []model.ProjectInput{{Title: "API Kampus", Technologies: []string{"go"}, Year: 2026}},
	}
	if errs := helper.ValidateStruct(valid); errs != nil {
		t.Errorf("request valid ditolak: %v", errs)
	}

	bad := valid
	bad.Headline = "abc"
	bad.Projects = []model.ProjectInput{{Title: "x", Technologies: []string{}, Year: 1999}}
	errs := helper.ValidateStruct(bad)
	for _, key := range []string{"headline", "projects[0].title", "projects[0].technologies", "projects[0].year"} {
		if errs[key] == "" {
			t.Errorf("seharusnya ada error untuk %q, dapat %v", key, errs)
		}
	}

	tooMany := valid
	tooMany.Projects = make([]model.ProjectInput, 21)
	for i := range tooMany.Projects {
		tooMany.Projects[i] = valid.Projects[0]
	}
	if errs := helper.ValidateStruct(tooMany); errs["projects"] == "" {
		t.Errorf("21 proyek seharusnya ditolak, dapat %v", errs)
	}
}

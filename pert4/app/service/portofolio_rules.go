package service

import (
	"net/url"
	"strings"
	"time"

	"latihan-fiber/pert4/app/model"
)

// NormalizeTechnologies merapikan daftar teknologi sebelum disimpan: huruf
// kecil, tanpa spasi di tepi, tanpa duplikat, urutan pertama dipertahankan.
//
// Tanpa normalisasi, "Go", "go", dan " GO " tercatat sebagai tiga teknologi
// berbeda, dan statistik teknologi terpopuler menjadi tidak bermakna.
func NormalizeTechnologies(techs []string) []string {
	result := make([]string, 0, len(techs))
	seen := make(map[string]struct{}, len(techs))
	for _, t := range techs {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		result = append(result, t)
	}
	return result
}

// ValidWebURL menerima URL kosong (tautan bersifat opsional) atau URL
// http/https yang memiliki host. Tag validator "url" saja menerima skema
// seperti "javascript:alert(1)" atau "ftp://", yang tidak kita inginkan pada
// tautan yang akan ditampilkan sebagai link.
func ValidWebURL(raw string) bool {
	if raw == "" {
		return true
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	return u.Scheme == "http" || u.Scheme == "https"
}

// MaxProjectYear: tahun proyek tidak boleh lebih dari satu tahun ke depan
// (proyek yang sedang dikerjakan boleh menyebut tahun berikutnya).
func maxProjectYear(now time.Time) int { return now.Year() + 1 }

// PrepareProject membersihkan satu ProjectInput dan memeriksa aturan yang
// tidak dapat dinyatakan sebagai tag. Mengembalikan peta pelanggaran (nil bila
// semuanya benar); prefix dipakai agar kuncinya sesuai posisi pada array,
// misalnya "projects[2]".
func PrepareProject(in model.ProjectInput, prefix string, now time.Time) (model.Project, map[string]string) {
	var errs map[string]string
	add := func(field, msg string) {
		if errs == nil {
			errs = map[string]string{}
		}
		errs[prefix+field] = msg
	}

	if !ValidWebURL(strings.TrimSpace(in.URL)) {
		add("url", "harus berupa URL http atau https yang lengkap")
	}
	if in.Year > maxProjectYear(now) {
		add("year", "tahun tidak boleh lebih dari tahun depan")
	}

	return model.Project{
		Title:        strings.TrimSpace(in.Title),
		Technologies: NormalizeTechnologies(in.Technologies),
		URL:          strings.TrimSpace(in.URL),
		Year:         in.Year,
	}, errs
}

// PrepareCertificate mengubah tanggal teks menjadi time.Time dan menolak
// tanggal di masa depan (sertifikat yang belum terbit tidak mungkin dimiliki).
func PrepareCertificate(in model.CertificateInput, prefix string, now time.Time) (model.Certificate, map[string]string) {
	issued, err := time.Parse("2006-01-02", in.IssuedAt)
	if err != nil {
		// Sudah dijaga tag datetime; ini jaring pengaman.
		return model.Certificate{}, map[string]string{prefix + "issued_at": "format tanggal harus YYYY-MM-DD"}
	}
	if issued.After(now) {
		return model.Certificate{}, map[string]string{prefix + "issued_at": "tanggal tidak boleh di masa depan"}
	}
	return model.Certificate{
		Name:     strings.TrimSpace(in.Name),
		Issuer:   strings.TrimSpace(in.Issuer),
		IssuedAt: issued,
	}, nil
}

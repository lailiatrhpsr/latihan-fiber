package model

import "time"

// Portfolio adalah bentuk portofolio yang dikenal seluruh aplikasi.
//
// Tidak ada tipe dari driver MongoDB di sini (ID berupa string, bukan
// bson.ObjectID). Package model tetap bebas dari dependensi apa pun; urusan
// menerjemahkan ke BSON adalah tugas repository.
type Portfolio struct {
	ID           string        `json:"id"`
	StudentID    int           `json:"student_id"`
	Headline     string        `json:"headline"`
	Bio          string        `json:"bio"`
	Projects     []Project     `json:"projects"`
	Certificates []Certificate `json:"certificates"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
}

// Project disarangkan (embedded) di dalam Portfolio.
type Project struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Technologies []string `json:"technologies"`
	URL          string   `json:"url"`
	Year         int      `json:"year"`
}

type Certificate struct {
	Name     string    `json:"name"`
	Issuer   string    `json:"issuer"`
	IssuedAt time.Time `json:"issued_at"`
}

// ProjectInput dipakai untuk PUT portofolio dan untuk
// POST /portfolio/projects (sebagai body).
type ProjectInput struct {
	Title        string   `json:"title"        validate:"required,min=3,max=100"`
	Technologies []string `json:"technologies" validate:"required,min=1,max=10,dive,min=1,max=30"`
	URL          string   `json:"url"          validate:"omitempty,url,max=300"`
	Year         int      `json:"year"         validate:"required,min=2000,max=2100"`
}

// CertificateInput menerima tanggal sebagai teks YYYY-MM-DD; service yang
// mengubahnya menjadi time.Time.
type CertificateInput struct {
	Name     string `json:"name"      validate:"required,min=3,max=150"`
	Issuer   string `json:"issuer"    validate:"required,min=2,max=100"`
	IssuedAt string `json:"issued_at" validate:"required,datetime=2006-01-02"`
}

// PutPortfolioRequest menggantikan SELURUH isi portofolio (semantik PUT).
type PutPortfolioRequest struct {
	Headline     string             `json:"headline"     validate:"required,min=5,max=120"`
	Bio          string             `json:"bio"          validate:"max=1000"`
	Projects     []ProjectInput     `json:"projects"     validate:"max=20,dive"`
	Certificates []CertificateInput `json:"certificates" validate:"max=50,dive"`
}

// TechnologyStat adalah satu baris hasil aggregation teknologi terpopuler.
type TechnologyStat struct {
	Technology   string `json:"technology"`
	ProjectCount int    `json:"project_count"` // jumlah proyek yang memakainya
	StudentCount int    `json:"student_count"` // jumlah mahasiswa berbeda yang memakainya
}

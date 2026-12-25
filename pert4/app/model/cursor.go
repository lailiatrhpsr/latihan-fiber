package model

import "time"

// Cursor adalah penanda posisi keyset pagination: (created_at, id).
//
// id ikut disertakan sebagai pemecah seri (tie-breaker) karena created_at
// TIDAK dijamin unik — dua baris bisa dibuat pada mikrodetik yang sama.
type Cursor struct {
	CreatedAt time.Time
	ID        int
}

// CursorQuery adalah parameter permintaan daftar mahasiswa berbasis cursor.
type CursorQuery struct {
	Limit    int
	Search   string
	IsActive *bool
	After    *Cursor // nil = halaman pertama
}

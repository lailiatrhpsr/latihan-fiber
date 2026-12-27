package service

// MaxCreditsPerSemester adalah batas SKS dalam satu KRS.
const MaxCreditsPerSemester = 24

// WithinCreditLimit: aturan murni. Ia hanya benar bila "taken" masih berlaku
// saat keputusan disimpan — itu dijamin oleh LockStudent, bukan fungsi ini.
func WithinCreditLimit(taken, adding int) bool {
	return taken+adding <= MaxCreditsPerSemester
}

// CreditsAfterSwap menghitung SKS setelah pindah kelas.
func CreditsAfterSwap(taken, leaving, joining int) int {
	return taken - leaving + joining
}

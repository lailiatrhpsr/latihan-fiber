package helper

import (
	"fmt"

	"github.com/gofiber/fiber/v2"
)

// Kode error yang stabil dan dapat dibaca mesin.
//
// Message boleh berubah kapan saja — ia ditulis untuk manusia.
// Code TIDAK boleh berubah — ia bagian dari kontrak API, karena client
// menuliskan percabangan berdasarkan nilainya.
const (
	CodeValidation        = "VALIDATION_ERROR"
	CodeBadRequest        = "BAD_REQUEST"
	CodeUnauthorized      = "UNAUTHORIZED"
	CodeForbidden         = "FORBIDDEN"
	CodeNotFound          = "NOT_FOUND"
	CodeConflict          = "CONFLICT"
	CodeUnsupportedMedia  = "UNSUPPORTED_MEDIA_TYPE"
	CodeNotAcceptable     = "NOT_ACCEPTABLE"
	CodeTooManyRequests   = "TOO_MANY_REQUESTS"
	CodePayloadTooLarge   = "PAYLOAD_TOO_LARGE"
	CodeServiceUnavailable = "SERVICE_UNAVAILABLE"
	CodeInternal          = "INTERNAL_ERROR"
)

// AppError adalah satu-satunya bentuk kegagalan yang dikenal aplikasi ini.
//
// Perhatikan bahwa ia TIDAK menyentuh fiber.Ctx. Sebuah error hanya
// menggambarkan apa yang salah; urusan menuliskannya sebagai response
// diserahkan sepenuhnya kepada ErrorHandler terpusat.
type AppError struct {
	Status  int               // status HTTP yang akan dikirim
	Code    string            // kode stabil untuk client
	Message string            // penjelasan untuk manusia
	Fields  map[string]string // detail per-field, khusus kegagalan validasi
	cause   error             // error asli, untuk log — tidak pernah dikirim ke client
}

func (e *AppError) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap membuat errors.Is dan errors.As tetap dapat menembus AppError
// untuk menemukan error asli di bawahnya.
func (e *AppError) Unwrap() error { return e.cause }

// Cause mengembalikan error asli untuk keperluan LOG SAJA.
//
// Ini adalah perbaikan dari Bagian B modul: di sana ErrorHandler membaca
// appErr.cause langsung dari package config — padahal field itu diawali
// huruf kecil sehingga TIDAK BISA diakses dari luar package helper. Itu
// kesalahan yang ditolak compiler. Method exported inilah jalan resminya:
// package lain memanggil Cause(), bukan menyentuh field-nya langsung.
// cause boleh nil (mis. pada NotFound, Validation, dst) — pemanggil wajib
// menangani itu, jangan langsung memanggil .Error() padanya.
func (e *AppError) Cause() error { return e.cause }

func BadRequest(message string) *AppError {
	return &AppError{Status: fiber.StatusBadRequest, Code: CodeBadRequest, Message: message}
}

func Unauthorized(message string) *AppError {
	return &AppError{Status: fiber.StatusUnauthorized, Code: CodeUnauthorized, Message: message}
}

func Forbidden(message string) *AppError {
	return &AppError{Status: fiber.StatusForbidden, Code: CodeForbidden, Message: message}
}

func NotFound(message string) *AppError {
	return &AppError{Status: fiber.StatusNotFound, Code: CodeNotFound, Message: message}
}

func Conflict(message string) *AppError {
	return &AppError{Status: fiber.StatusConflict, Code: CodeConflict, Message: message}
}

// Validation mengirim 422 Unprocessable Content — BUKAN 400.
//
// Bagian B modul menulis Status: fiber.StatusBadRequest (400) di sini,
// padahal Bagian C (9.3 dan C.8 butir 2) secara eksplisit menuntut 422.
// 400 berarti "permintaan tidak dapat dipahami sama sekali"; 422 berarti
// "permintaan dipahami dengan baik, tetapi isinya melanggar aturan" — dan
// itulah persis situasi validasi gagal.
func Validation(fields map[string]string) *AppError {
	return &AppError{
		Status: fiber.StatusUnprocessableEntity, Code: CodeValidation,
		Message: "validasi gagal", Fields: fields,
	}
}

func NotAcceptable(message string) *AppError {
	return &AppError{
		Status: fiber.StatusNotAcceptable, Code: CodeNotAcceptable, Message: message,
	}
}

func UnsupportedMediaType(message string) *AppError {
	return &AppError{
		Status: fiber.StatusUnsupportedMediaType, Code: CodeUnsupportedMedia, Message: message,
	}
}

func TooManyRequests(message string) *AppError {
	return &AppError{
		Status: fiber.StatusTooManyRequests, Code: CodeTooManyRequests, Message: message,
	}
}

func ServiceUnavailable(message string) *AppError {
	return &AppError{
		Status: fiber.StatusServiceUnavailable, Code: CodeServiceUnavailable, Message: message,
	}
}

// Internal sengaja memakai pesan yang seragam dan tidak informatif.
// Detail teknisnya disimpan pada cause dan hanya muncul di log, karena
// pesan error database sering membocorkan nama tabel dan struktur query.
func Internal(cause error) *AppError {
	return &AppError{
		Status: fiber.StatusInternalServerError, Code: CodeInternal,
		Message: "terjadi kesalahan pada server", cause: cause,
	}
}


// NewError dipakai bila sebuah kegagalan butuh kode yang lebih spesifik
// daripada kode umum — misalnya COURSE_FULL alih-alih CONFLICT.
func NewError(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}
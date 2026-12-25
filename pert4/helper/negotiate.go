package helper

import (
	"encoding/csv"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"latihan-fiber/pert4/app/model"
)

const (
	FormatJSON = fiber.MIMEApplicationJSON
	FormatCSV  = "text/csv"
)

// Negotiate memilih format response berdasarkan header Accept.
//
// Perbedaan yang wajib jelas:
//   - Content-Type menjelaskan format yang SEDANG DIKIRIM pengirim.
//   - Accept      menjelaskan format yang DIINGINKAN penerima sebagai balasan.
func Negotiate(c *fiber.Ctx, offered ...string) (string, error) {
	accept := strings.TrimSpace(c.Get(fiber.HeaderAccept))
	// Tidak menyebut Accept sama sekali, atau Accept: */*, berarti
	// "terserah server" — dijawab dengan format bawaan (offered[0]),
	// bukan dengan 406.
	if accept == "" || accept == "*/*" {
		return offered[0], nil
	}
	chosen := c.Accepts(offered...)
	if chosen == "" {
		return "", NotAcceptable(
			"format yang diminta tidak tersedia, pilih salah satu dari: " +
				strings.Join(offered, ", "))
	}
	return chosen, nil
}

// WriteStudentsCSV menuliskan daftar mahasiswa sebagai CSV.
//
// Header Content-Disposition membuat browser menawarkan unduhan alih-alih
// menampilkan isinya sebagai teks mentah. encoding/csv dipakai (bukan
// strings.Join manual) karena ia menangani escaping koma/kutip/baris-baru
// sesuai RFC 4180 — kasus yang sangat mudah salah bila ditulis sendiri.
func WriteStudentsCSV(c *fiber.Ctx, students []model.Student) error {
	c.Set(fiber.HeaderContentType, FormatCSV+"; charset=utf-8")
	c.Set(fiber.HeaderContentDisposition, `attachment; filename="students.csv"`)

	var buffer strings.Builder
	writer := csv.NewWriter(&buffer)

	header := []string{"id", "nim", "name", "grade", "is_active", "owner_id", "created_at"}
	if err := writer.Write(header); err != nil {
		return Internal(err)
	}

	for _, s := range students {
		row := []string{
			strconv.Itoa(s.ID), s.NIM, s.Name,
			strconv.FormatFloat(s.Grade, 'f', 2, 64),
			strconv.FormatBool(s.IsActive),
			strconv.Itoa(s.OwnerID),
			s.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		}
		if err := writer.Write(row); err != nil {
			return Internal(err)
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return Internal(err)
	}
	return c.SendString(buffer.String())
}
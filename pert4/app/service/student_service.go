package service

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
	"latihan-fiber/pert4/helper"
)

// StudentService memegang dua tanggung jawab sekaligus pada struktur baku
// mata kuliah ini: menerima *fiber.Ctx (peran controller) dan menjalankan
// business rules (peran use case). Pemisahan murninya ada di student_rules.go.
type StudentService struct {
	repo  repository.StudentRepository
	db    *pgxpool.Pool
	perms *helper.PermissionSet
}

// NewStudentService menerima INTERFACE repository, bukan struct konkret.
func NewStudentService(
	repo repository.StudentRepository, db *pgxpool.Pool, perms *helper.PermissionSet,
) *StudentService {
	return &StudentService{repo: repo, db: db, perms: perms}
}

// HealthCheck memeriksa ketersediaan server dan koneksi PostgreSQL.
func (s *StudentService) HealthCheck(c *fiber.Ctx) error {
	if err := s.db.Ping(c.Context()); err != nil {
		return helper.ServiceUnavailable("layanan basis data tidak tersedia")
	}
	return helper.Success(c, fiber.StatusOK, "server dan basis data berjalan", fiber.Map{
		"database": "connected",
	})
}

// GET /api/v1/students
//
// List godoc
//
// @Summary      Daftar mahasiswa (offset pagination)
// @Description  Membutuhkan permission student:list.
// @Tags         students
// @Produce      json
// @Param        page       query     int     false  "Nomor halaman"  default(1)
// @Param        limit      query     int     false  "Jumlah per halaman"  default(10)
// @Param        search     query     string  false  "Cari pada nama"
// @Param        sort       query     string  false  "Kolom urut"  Enums(id, name, grade)  default(id)
// @Param        order      query     string  false  "Arah urut"  Enums(asc, desc)  default(asc)
// @Param        is_active  query     bool    false  "Saring status aktif"
// @Success      200  {object}  model.WebResponse{data=[]model.Student}
// @Failure      401  {object}  model.ErrorResponse
// @Failure      403  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /students [get]
func (s *StudentService) List(c *fiber.Ctx) error {
	q := helper.ParseListQuery(c)

	students, meta, err := s.repo.FindAll(c.Context(), q)
	if err != nil {
		return helper.Internal(err)
	}

	return helper.SuccessList(c, "daftar mahasiswa berhasil diambil", students, meta)
}

func (s *StudentService) listByOffset(c *fiber.Ctx, format string) error {
	q := helper.ParseListQuery(c)

	students, meta, err := s.repo.FindAll(c.Context(), q)
	if err != nil {
		return helper.Internal(err)
	}

	if format == helper.FormatCSV {
		return helper.WriteStudentsCSV(c, students)
	}
	return helper.SuccessList(c, "daftar mahasiswa berhasil diambil", students, meta)
}

func (s *StudentService) listByCursor(c *fiber.Ctx, format string) error {
	q, err := helper.ParseCursorQuery(c)
	if err != nil {
		return err
	}

	rows, err := s.repo.FindAfterCursor(c.Context(), q)
	if err != nil {
		return helper.Internal(err)
	}

	// Baris tambahan hasil limit+1 (lihat FindAfterCursor) dipotong di
	// sini. Ia hanya penanda bahwa masih ada halaman berikutnya, bukan
	// bagian dari halaman ini.
	hasMore := len(rows) > q.Limit
	if hasMore {
		rows = rows[:q.Limit]
	}

	meta := model.CursorMeta{Limit: q.Limit, HasMore: hasMore}
	if hasMore && len(rows) > 0 {
		last := rows[len(rows)-1]
		meta.NextCursor = helper.EncodeCursor(last.CreatedAt, last.ID)
	}

	if format == helper.FormatCSV {
		return helper.WriteStudentsCSV(c, rows)
	}
	return helper.SuccessCursor(c, "daftar mahasiswa berhasil diambil", rows, meta)
}

// GET /api/v1/students/:id
//
// Get godoc
//
// @Summary   Detail satu mahasiswa
// @Description  Pemilik data atau pemegang permission student:read:any.
// @Tags      students
// @Produce   json
// @Param     id   path      int  true  "ID mahasiswa"
// @Success   200  {object}  model.WebResponse{data=model.Student}
// @Failure   400  {object}  model.ErrorResponse
// @Failure   403  {object}  model.ErrorResponse
// @Failure   404  {object}  model.ErrorResponse
// @Security  BearerAuth
// @Router    /students/{id} [get]
func (s *StudentService) Get(c *fiber.Ctx) error {
	current, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	id, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka")
	}

	student, err := s.repo.FindByID(c.Context(), id)
	if err != nil {
		return translateStudentError(err)
	}

	if !CanAccessStudent(current, student.OwnerID, s.perms, "student:read:any") {
		return helper.Forbidden("tidak berhak mengakses data mahasiswa ini")
	}

	return helper.Success(c, fiber.StatusOK, "mahasiswa ditemukan", student)
}

// POST /api/v1/students
// Dijaga middleware dengan permission student:create (lihat route/route.go).
//
// Create godoc
//
// @Summary      Membuat data mahasiswa
// @Description  Membutuhkan permission student:create.
// @Tags         students
// @Accept       json
// @Produce      json
// @Param        body  body      model.CreateStudentRequest  true  "Data mahasiswa baru"
// @Success      201   {object}  model.WebResponse{data=model.Student}
// @Header       201   {string}  Location  "URL mahasiswa baru"
// @Failure      403   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse  "NIM sudah dipakai"
// @Failure      422   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /students [post]
func (s *StudentService) Create(c *fiber.Ctx) error {
	current, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	var req model.CreateStudentRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body tidak valid")
	}

	// Business rules-nya dipanggil, bukan ditulis ulang di sini.
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}

	newStudent := model.Student{
		NIM:      req.NIM,
		Name:     req.Name,
		Grade:    req.Grade,
		IsActive: req.IsActive,
		OwnerID:  current.UserID,
	}

	createdStudent, err := s.repo.Create(c.Context(), newStudent)
	if err != nil {
		return translateStudentError(err)
	}

	return helper.Created(c, "mahasiswa berhasil dibuat", createdStudent,
		"/api/v1/students/"+strconv.Itoa(createdStudent.ID))
}

// PUT /api/v1/students/:id (Replace seluruh field)
//
// Replace godoc
//
// @Summary      Mengganti seluruh data mahasiswa (PUT)
// @Tags         students
// @Accept       json
// @Produce      json
// @Param        id    path      int                         true  "ID mahasiswa"
// @Param        body  body      model.ReplaceStudentRequest  true  "Data pengganti"
// @Success      200   {object}  model.WebResponse{data=model.Student}
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse
// @Failure      422   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /students/{id} [put]
func (s *StudentService) Replace(c *fiber.Ctx) error {
	current, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	id, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka")
	}

	var req model.ReplaceStudentRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body tidak valid")
	}

	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}

	existing, err := s.repo.FindByID(c.Context(), id)
	if err != nil {
		return translateStudentError(err)
	}

	if !CanAccessStudent(current, existing.OwnerID, s.perms, "student:update:any") {
		return helper.Forbidden("tidak berhak mengubah data mahasiswa ini")
	}

	studentToUpdate := model.Student{
		ID:       id,
		NIM:      req.NIM,
		Name:     req.Name,
		Grade:    req.Grade,
		IsActive: req.IsActive,
	}

	updatedStudent, err := s.repo.Update(c.Context(), studentToUpdate)
	if err != nil {
		return translateStudentError(err)
	}

	return helper.Success(c, fiber.StatusOK, "mahasiswa berhasil diperbarui (replace)", updatedStudent)
}

// PATCH /api/v1/students/:id (Partial Update)
//
// Patch godoc
//
// @Summary      Mengubah sebagian data mahasiswa (PATCH)
// @Tags         students
// @Accept       json
// @Produce      json
// @Param        id    path      int                        true  "ID mahasiswa"
// @Param        body  body      model.PatchStudentRequest  true  "Field yang diubah"
// @Success      200   {object}  model.WebResponse{data=model.Student}
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse
// @Failure      422   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /students/{id} [patch]
func (s *StudentService) Patch(c *fiber.Ctx) error {
	current, ok := helper.CurrentUser(c)
	if !ok {
		return helper.Unauthorized("belum terautentikasi")
	}

	id, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka")
	}

	var req model.PatchStudentRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body tidak valid")
	}

	existing, err := s.repo.FindByID(c.Context(), id)
	if err != nil {
		return translateStudentError(err)
	}

	if !CanAccessStudent(current, existing.OwnerID, s.perms, "student:update:any") {
		return helper.Forbidden("tidak berhak mengubah data mahasiswa ini")
	}

	updated := ApplyPatch(existing, req)

	result, err := s.repo.Update(c.Context(), updated)
	if err != nil {
		return translateStudentError(err)
	}

	return helper.Success(c, fiber.StatusOK, "mahasiswa berhasil diperbarui (patch)", result)
}

// DELETE /api/v1/students/:id
//
// Delete godoc
//
// @Summary      Menghapus data mahasiswa
// @Description  Membutuhkan permission student:delete.
// @Tags         students
// @Param        id   path  int  true  "ID mahasiswa"
// @Success      204  "Berhasil dihapus; tanpa body"
// @Failure      403  {object}  model.ErrorResponse
// @Failure      404  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /students/{id} [delete]
func (s *StudentService) Delete(c *fiber.Ctx) error {
	id, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka")
	}

	if err := s.repo.Delete(c.Context(), id); err != nil {
		return translateStudentError(err)
	}

	return helper.NoContent(c)
}

func translateStudentError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.NotFound("mahasiswa tidak ditemukan")
	case errors.Is(err, repository.ErrDuplicate):
		return helper.Conflict("nim sudah dipakai mahasiswa lain")
	default:
		return helper.Internal(err)
	}
}

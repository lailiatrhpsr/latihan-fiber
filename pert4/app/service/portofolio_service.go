package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
	"latihan-fiber/pert4/helper"
)

// PortfolioService memakai DUA database: data mahasiswa dibaca dari
// PostgreSQL, portofolionya disimpan di MongoDB. Service-lah satu-satunya
// tempat yang mengenal keduanya.
type PortfolioService struct {
	portfolios repository.PortfolioRepository
	students   repository.StudentRepository
	perms      *helper.PermissionSet
}

func NewPortfolioService(
	portfolios repository.PortfolioRepository,
	students repository.StudentRepository,
	perms *helper.PermissionSet,
) *PortfolioService {
	return &PortfolioService{portfolios: portfolios, students: students, perms: perms}
}

// authorize memastikan mahasiswanya ada di PostgreSQL, lalu memeriksa hak
// akses pemanggil. Tidak ada FOREIGN KEY lintas database, jadi pemeriksaan
// "mahasiswanya ada" harus dilakukan sendiri oleh service.
//
// Urutannya sama dengan StudentService.Get: 404 lebih dulu, baru 403.
func (s *PortfolioService) authorize(c *fiber.Ctx, anyPermission string) (int, error) {
	current, ok := helper.CurrentUser(c)
	if !ok {
		return 0, helper.Unauthorized("belum terautentikasi")
	}
	studentID, valid := helper.ParamID(c)
	if !valid {
		return 0, helper.BadRequest("id mahasiswa harus berupa angka")
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()
	student, err := s.students.FindByID(ctx, studentID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return 0, helper.NotFound("mahasiswa tidak ditemukan")
		}
		return 0, helper.Internal(err)
	}
	if !CanAccessStudent(current, student.OwnerID, s.perms, anyPermission) {
		return 0, helper.Forbidden("tidak berhak mengakses portofolio mahasiswa ini")
	}
	return studentID, nil
}

// ---------- GET /students/:id/portfolio ----------

func (s *PortfolioService) Get(c *fiber.Ctx) error {
	studentID, err := s.authorize(c, "student:read:any")
	if err != nil {
		return err
	}
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	p, err := s.portfolios.FindByStudent(ctx, studentID)
	if err != nil {
		return translatePortfolioError(err)
	}
	return helper.Success(c, fiber.StatusOK, "portofolio ditemukan", p)
}

// ---------- PUT /students/:id/portfolio ----------

func (s *PortfolioService) Put(c *fiber.Ctx) error {
	studentID, err := s.authorize(c, "student:update:any")
	if err != nil {
		return err
	}

	// Body didekode ke struct bertipe tetap, BUKAN map[string]any. Itulah
	// pertahanan NoSQL injection: {"headline": {"$ne": ""}} gagal didekode
	// karena operator tidak dapat menjadi string.
	var req model.PutPortfolioRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body harus berupa JSON yang valid")
	}
	req.Headline = strings.TrimSpace(req.Headline)
	req.Bio = strings.TrimSpace(req.Bio)
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}

	now := time.Now()
	allErrs := map[string]string{}
	projects := make([]model.Project, 0, len(req.Projects))
	for i, in := range req.Projects {
		p, errs := PrepareProject(in, fmt.Sprintf("projects[%d].", i), now)
		for k, v := range errs {
			allErrs[k] = v
		}
		projects = append(projects, p)
	}
	certs := make([]model.Certificate, 0, len(req.Certificates))
	for i, in := range req.Certificates {
		cert, errs := PrepareCertificate(in, fmt.Sprintf("certificates[%d].", i), now)
		for k, v := range errs {
			allErrs[k] = v
		}
		certs = append(certs, cert)
	}
	if len(allErrs) > 0 {
		return helper.Validation(allErrs)
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()
	saved, created, err := s.portfolios.Replace(ctx, model.Portfolio{
		StudentID: studentID, Headline: req.Headline, Bio: req.Bio,
		Projects: projects, Certificates: certs,
	})
	if err != nil {
		return translatePortfolioError(err)
	}

	if created {
		return helper.Created(c, "portofolio berhasil dibuat", saved,
			fmt.Sprintf("/api/v1/students/%d/portfolio", studentID))
	}
	return helper.Success(c, fiber.StatusOK, "portofolio berhasil diganti", saved)
}

// ---------- POST /students/:id/portfolio/projects ----------

func (s *PortfolioService) AddProject(c *fiber.Ctx) error {
	studentID, err := s.authorize(c, "student:update:any")
	if err != nil {
		return err
	}

	var req model.ProjectInput
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body harus berupa JSON yang valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	project, errs := PrepareProject(req, "", time.Now())
	if errs != nil {
		return helper.Validation(errs)
	}

	ctx, cancel := helper.RequestContext(c)
	defer cancel()
	updated, err := s.portfolios.AddProject(ctx, studentID, project)
	if err != nil {
		return translatePortfolioError(err)
	}
	return helper.Success(c, fiber.StatusCreated, "proyek berhasil ditambahkan", updated)
}

// ---------- DELETE /students/:id/portfolio/projects/:projectId ----------

func (s *PortfolioService) RemoveProject(c *fiber.Ctx) error {
	studentID, err := s.authorize(c, "student:update:any")
	if err != nil {
		return err
	}
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	if err := s.portfolios.RemoveProject(ctx, studentID, c.Params("projectId")); err != nil {
		return translatePortfolioError(err)
	}
	return helper.NoContent(c)
}

// ---------- GET /portfolios/stats/technologies ----------

func (s *PortfolioService) TopTechnologies(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	stats, err := s.portfolios.TopTechnologies(ctx, 10)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "10 teknologi terpopuler berhasil dihitung", stats)
}

func translatePortfolioError(err error) error {
	switch {
	case errors.Is(err, repository.ErrInvalidID):
		return helper.BadRequest("id proyek tidak valid")
	case errors.Is(err, repository.ErrNotFound):
		return helper.NotFound("portofolio belum dibuat; buat dulu dengan PUT /students/:id/portfolio")
	case errors.Is(err, repository.ErrProjectNotFound):
		return helper.NotFound("proyek tidak ditemukan")
	case errors.Is(err, repository.ErrProjectLimit):
		return helper.NewError(fiber.StatusConflict, "PROJECT_LIMIT",
			fmt.Sprintf("jumlah proyek sudah mencapai batas (%d)", repository.MaxProjectsPerPortfolio))
	default:
		return helper.Internal(err)
	}
}

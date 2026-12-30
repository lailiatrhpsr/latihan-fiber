package service

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"latihan-fiber/pert4/app/model"
	"latihan-fiber/pert4/app/repository"
	"latihan-fiber/pert4/helper"
)

type SupervisorService struct {
	supervisors repository.SupervisorRepository
	tx          *repository.TxManager
}

func NewSupervisorService(s repository.SupervisorRepository, tx *repository.TxManager) *SupervisorService {
	return &SupervisorService{supervisors: s, tx: tx}
}

// POST /supervisors/:id/assign  {"student_id": n}
// Assign godoc
//
// @Summary      Menetapkan pembimbing untuk seorang mahasiswa
// @Description  Membutuhkan permission supervision:manage. Kuota diambil atomik.
// @Tags         supervision
// @Accept       json
// @Produce      json
// @Param        id    path      int                  true  "ID pembimbing"
// @Param        body  body      model.AssignRequest  true  "Mahasiswa yang dibimbing"
// @Success      200   {object}  model.WebResponse{data=model.Supervisor}
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse  "Kuota penuh atau mahasiswa sudah punya pembimbing"
// @Failure      422   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /supervisors/{id}/assign [post]
func (s *SupervisorService) Assign(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	supID, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka positif")
	}
	var req model.AssignRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body harus berupa JSON yang valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}

	var result model.Supervisor
	err := s.tx.WithTx(ctx, func(tx repository.DBTX) error {
		repo := s.supervisors.WithTx(tx)

		// Kunci row students: dua penetapan serentak untuk mahasiswa yang
		// sama harus antre; yang kedua kelak gagal di UNIQUE(student_id).
		if err := repo.LockStudent(ctx, req.StudentID); err != nil {
			return err
		}
		var err error
		result, err = repo.IncrementSupervised(ctx, supID) // UPDATE bersyarat atomik
		if err != nil {
			return err
		}
		// Bila sudah punya pembimbing: error ini membatalkan penambahan di atas.
		return repo.InsertSupervision(ctx, req.StudentID, supID)
	})
	if err != nil {
		return translateSupervisorError(err)
	}
	return helper.Success(c, fiber.StatusOK, "pembimbing berhasil ditetapkan", result)
}

// POST /supervisions/switch  {"student_id": n, "to_supervisor_id": m}
// Switch godoc
//
// @Summary      Memindahkan mahasiswa ke pembimbing lain
// @Description  Membutuhkan permission supervision:manage.
// @Tags         supervision
// @Accept       json
// @Produce      json
// @Param        body  body      model.SwitchSupervisorRequest  true  "Mahasiswa dan pembimbing tujuan"
// @Success      200   {object}  model.WebResponse{data=model.Supervisor}
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse
// @Failure      422   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /supervisions/switch [post]
func (s *SupervisorService) Switch(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	var req model.SwitchSupervisorRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body harus berupa JSON yang valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}

	var result model.Supervisor
	err := s.tx.WithTx(ctx, func(tx repository.DBTX) error {
		repo := s.supervisors.WithTx(tx)

		// 1. Kunci mahasiswa dulu agar pembimbing lamanya stabil selama transaction.
		if err := repo.LockStudent(ctx, req.StudentID); err != nil {
			return err
		}
		fromID, err := repo.CurrentSupervisorID(ctx, req.StudentID)
		if err != nil {
			return err
		}
		if fromID == req.ToSupervisorID {
			return repository.ErrSameSupervisor
		}
		// 2. Kunci kedua pembimbing dalam urutan id menaik (bebas deadlock).
		if err := repo.LockSupervisors(ctx, fromID, req.ToSupervisorID); err != nil {
			return err
		}
		// 3. Ambil kursi baru; bila penuh, rollback -> tetap di pembimbing lama.
		result, err = repo.IncrementSupervised(ctx, req.ToSupervisorID)
		if err != nil {
			return err
		}
		if err := repo.DecrementSupervised(ctx, fromID); err != nil {
			return err
		}
		return repo.MoveSupervision(ctx, req.StudentID, req.ToSupervisorID)
	})
	if err != nil {
		return translateSupervisorError(err)
	}
	return helper.Success(c, fiber.StatusOK, "pembimbing berhasil diganti", result)
}

// PATCH /supervisors/:id — optimistic locking, satu UPDATE tanpa WithTx.
//
// UpdateQuota godoc
//
// @Summary      Mengubah kuota pembimbing
// @Description  Optimistic locking dengan version. Membutuhkan permission supervision:manage.
// @Tags         supervision
// @Accept       json
// @Produce      json
// @Param        id    path      int                              true  "ID pembimbing"
// @Param        body  body      model.UpdateSupervisorQuotaRequest  true  "Kuota baru dan version"
// @Success      200   {object}  model.WebResponse{data=model.Supervisor}
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      409   {object}  model.ErrorResponse  "VERSION_CONFLICT atau kuota di bawah jumlah bimbingan"
// @Security     BearerAuth
// @Router       /supervisors/{id} [patch]
func (s *SupervisorService) UpdateQuota(c *fiber.Ctx) error {
	ctx, cancel := helper.RequestContext(c)
	defer cancel()

	id, valid := helper.ParamID(c)
	if !valid {
		return helper.BadRequest("id harus berupa angka positif")
	}
	var req model.UpdateSupervisorQuotaRequest
	if err := c.BodyParser(&req); err != nil {
		return helper.BadRequest("body harus berupa JSON yang valid")
	}
	if errs := helper.ValidateStruct(req); errs != nil {
		return helper.Validation(errs)
	}
	updated, err := s.supervisors.UpdateQuota(ctx, id, req.Quota, req.Version)
	if err != nil {
		return translateSupervisorError(err)
	}
	return helper.Success(c, fiber.StatusOK, "kuota pembimbing berhasil diubah", updated)
}

func translateSupervisorError(err error) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return helper.NotFound("pembimbing tidak ditemukan")
	case errors.Is(err, repository.ErrStudentNotFound):
		return helper.NotFound("mahasiswa tidak ditemukan")
	case errors.Is(err, repository.ErrSupervisorFull):
		return helper.NewError(fiber.StatusConflict, "SUPERVISOR_FULL", "kuota pembimbing sudah penuh")
	case errors.Is(err, repository.ErrAlreadySupervised):
		return helper.NewError(fiber.StatusConflict, "ALREADY_SUPERVISED", "mahasiswa sudah memiliki pembimbing")
	case errors.Is(err, repository.ErrNotAssigned):
		return helper.NewError(fiber.StatusConflict, "NOT_ASSIGNED", "mahasiswa belum memiliki pembimbing")
	case errors.Is(err, repository.ErrSameSupervisor):
		return helper.Validation(map[string]string{"to_supervisor_id": "sama dengan pembimbing saat ini"})
	case errors.Is(err, repository.ErrVersionConflict):
		return helper.NewError(fiber.StatusConflict, "VERSION_CONFLICT",
			"data pembimbing sudah diubah pihak lain, muat ulang lalu coba lagi")
	case errors.Is(err, repository.ErrQuotaBelowFilled):
		return helper.NewError(fiber.StatusConflict, "QUOTA_BELOW_SUPERVISED",
			"kuota tidak boleh lebih kecil dari jumlah mahasiswa bimbingan")
	default:
		return helper.Internal(err)
	}
}

package service

import (
	"errors"
	"fmt"
	"testing"

	"latihan-fiber/pert4/app/repository"
	"latihan-fiber/pert4/helper"
)

// White-box test: file ini memakai package service (BUKAN service_test)
// karena translatePortfolioError tidak di-export. Fungsi kecil ini
// menentukan status code setiap kegagalan, termasuk error yang sudah
// dibungkus dengan fmt.Errorf("...: %w", err).
func TestTranslatePortfolioError(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{repository.ErrInvalidID, 400, helper.CodeBadRequest},
		{repository.ErrNotFound, 404, helper.CodeNotFound},
		{repository.ErrProjectNotFound, 404, helper.CodeNotFound},
		{repository.ErrProjectLimit, 409, "PROJECT_LIMIT"},
		{fmt.Errorf("lapisan luar: %w", repository.ErrProjectLimit), 409, "PROJECT_LIMIT"},
		{errors.New("koneksi MongoDB putus"), 500, helper.CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			var appErr *helper.AppError
			if !errors.As(translatePortfolioError(tt.err), &appErr) {
				t.Fatalf("hasil bukan *helper.AppError")
			}
			if appErr.Status != tt.wantStatus || appErr.Code != tt.wantCode {
				t.Errorf("dapat %d %s, seharusnya %d %s", appErr.Status, appErr.Code, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

// Pemetaan yang sama untuk modul KRS: setiap kegagalan aturan bisnis adalah
// 409 dengan kode berbeda, dan yang tidak dikenal menjadi 500.
func TestTranslateCourseError(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{repository.ErrNotFound, 404, helper.CodeNotFound},
		{repository.ErrCourseFull, 409, "COURSE_FULL"},
		{repository.ErrDuplicate, 409, "ALREADY_ENROLLED"},
		{repository.ErrNotEnrolled, 409, "NOT_ENROLLED"},
		{errCreditLimit, 409, "CREDIT_LIMIT_EXCEEDED"},
		{repository.ErrVersionConflict, 409, "VERSION_CONFLICT"},
		{repository.ErrQuotaBelowFilled, 409, "QUOTA_BELOW_ENROLLED"},
		{fmt.Errorf("lapisan luar: %w", repository.ErrCourseFull), 409, "COURSE_FULL"},
		{errors.New("koneksi PostgreSQL putus"), 500, helper.CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.err.Error(), func(t *testing.T) {
			var appErr *helper.AppError
			if !errors.As(translateCourseError(tt.err), &appErr) {
				t.Fatalf("hasil bukan *helper.AppError")
			}
			if appErr.Status != tt.wantStatus || appErr.Code != tt.wantCode {
				t.Errorf("dapat %d %s, seharusnya %d %s", appErr.Status, appErr.Code, tt.wantStatus, tt.wantCode)
			}
		})
	}
}

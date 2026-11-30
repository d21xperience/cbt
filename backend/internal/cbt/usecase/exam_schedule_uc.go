package usecase

import (
	"cbt-engine-service/internal/cbt/domain"
	cbtRepo "cbt-engine-service/internal/cbt/repository/sqlite"
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
)

type ExamScheduleUseCase struct {
	repo *cbtRepo.ExamScheduleDB
}

func NewExamScheduleUseCase(repo *cbtRepo.ExamScheduleDB) *ExamScheduleUseCase {
	return &ExamScheduleUseCase{repo: repo}
}

// List mengambil daftar jadwal ujian.
func (uc *ExamScheduleUseCase) List(ctx context.Context, periodID string, examMode string) ([]domain.ExamSchedule, error) {
	return uc.repo.ListByPeriodID(ctx, periodID, examMode)
}

// GetByID mengambil detail jadwal.
// func (uc *ExamScheduleUseCase) GetByID(ctx context.Context, id string) (*domain.ExamSchedule, error) {
// 	return uc.repo.GetByID(ctx, id)
// }

// Create menyimpan jadwal ujian baru.
func (uc *ExamScheduleUseCase) Create(ctx context.Context, req domain.ExamSchedule) (*domain.ExamSchedule, error) {
	// Validasi menggunakan field yang baru: SubjectID dan Tingkat
	if req.SubjectID == "" || req.Tingkat == "" || req.JenisUjianID == "" || req.Tanggal == "" || req.JamMulai == "" {
		return nil, domain.ErrExamScheduleInvalid
	}
	req.ID = uuid.NewString()
	if req.Status == "" {
		req.Status = "DRAFT"
	}

	// Dapatkan periode aktif jika tidak dikirim
	if req.AcademicPeriodID == "" {
		req.AcademicPeriodID = uc.repo.GetActivePeriodID(ctx)
	}

	if err := uc.repo.CreateWithSync(ctx, &req); err != nil {
		return nil, err
	}
	return &req, nil
}

// Update memperbarui jadwal ujian.
func (uc *ExamScheduleUseCase) Update(ctx context.Context, id string, req domain.ExamSchedule) (*domain.ExamSchedule, error) {
	req.ID = id
	if err := uc.repo.UpdateWithSync(ctx, &req); err != nil {
		return nil, err
	}
	return &req, nil
}

// Delete menghapus jadwal ujian.
func (uc *ExamScheduleUseCase) Delete(ctx context.Context, id string) error {
	return uc.repo.Delete(ctx, id)
}

// Publish — Fitur baru untuk mengubah status jadwal menjadi PUBLISHED
func (uc *ExamScheduleUseCase) Publish(ctx context.Context, ids []string) error {
	if len(ids) == 0 {
		return errors.New("tidak ada jadwal yang dipilih")
	}
	return uc.repo.PublishSchedules(ctx, ids)
}

// EnsureParticipantSession — (Opsional) pastikan peserta punya sesi jika jadwal sudah published
func (uc *ExamScheduleUseCase) EnsureParticipantSession(ctx context.Context, participantID, examID string) error {
	return fmt.Errorf("not_implemented")
}

// SyncMissingSubjects mencari jenis ujian berdasarkan kode mode (UTS/UAS) lalu memanggil repo
func (uc *ExamScheduleUseCase) SyncMissingSubjects(ctx context.Context, periodID string, examMode string) (int, error) {
	var jenisUjianID string
	err := uc.repo.DB.QueryRowContext(ctx, `SELECT id FROM exam_types WHERE kode = ? LIMIT 1`, examMode).Scan(&jenisUjianID)
	if err != nil {
		return 0, fmt.Errorf("jenis ujian untuk mode %s tidak ditemukan: %w", examMode, err)
	}
	return uc.repo.SyncMissingSubjects(ctx, periodID, jenisUjianID)
}

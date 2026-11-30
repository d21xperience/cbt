package domain

import (
	"errors"
)

var (
	ErrSiswaNotFound       = errors.New("siswa tidak ditemukan")
	ErrSiswaInvalidInput   = errors.New("input siswa tidak valid")
	ErrSiswaNISDuplicated  = errors.New("nis sudah terdaftar")
	ErrSiswaNISNDuplicated = errors.New("nisn sudah terdaftar")
)

type Siswa struct {
	ID           string  `json:"id"`
	NIS          string  `json:"nis"`
	NISN         string  `json:"nisn,omitempty"`
	Nama         string  `json:"nama"`
	JenisKelamin string  `json:"jenis_kelamin"`
	TanggalLahir string  `json:"tanggal_lahir,omitempty"`
	PhotoURL     *string `json:"photo_url"`
	KelasID      string  `json:"kelas_id"`
	KelasNama    string  `json:"kelas_nama"`
	Tingkat      int     `json:"tingkat"`

	// Field berikut di-inject saat read, tidak dari tabel siswa:
	ExamPassword string `json:"exam_password,omitempty"` // decrypt dari participant_credentials
	TenantSlug   string `json:"tenant_slug,omitempty"`   // dari context
	Source       string `json:"source,omitempty"`        // selalu "SISWA"
}

// SiswaFilter — query params untuk list.
type SiswaFilter struct {
	Search           string
	KelasID          string
	Status           string
	Tingkat          string
	AcademicYear     string
	Semester         string
	AcademicPeriodID string
	ExamMode         string // UTS, UAS, UH, SIM
}

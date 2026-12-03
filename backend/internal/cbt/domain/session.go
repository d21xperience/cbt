package domain

import "time"

type SessionType string

const (
	SessionReguler SessionType = "REGULER"
	SessionSusulan SessionType = "SUSULAN"
)

// ExamSession — source of truth sesi ujian.
// FASE 3: kunci sesi = (SubjectID, Tingkat, JurusanID, SemesterID, JenisUjianID).
// ExamID dipertahankan (kosong utk sesi mapel baru) demi kompatibilitas legacy.
type ExamSession struct {
	ID              string      `json:"id"`
	ExamID          string      `json:"exam_id"`
	SubjectID       string      `json:"subject_id"`
	Tingkat         int         `json:"tingkat"`
	JurusanID       string      `json:"jurusan_id"` // kosong utk mapel umum
	SemesterID      string      `json:"semester_id"`
	JenisUjianID    string      `json:"jenis_ujian_id"`
	SessionType     SessionType `json:"session_type"`
	StartTime       time.Time   `json:"start_time"`
	EndTime         time.Time   `json:"end_time"`
	Status          string      `json:"status"`
	ExtendedMinutes int         `json:"extended_minutes"`
	CreatedAt       time.Time   `json:"created_at"`
}

// ExamStatus — status ujian dari sudut pandang peserta (server-derived)
type ExamStatus string

const (
	ExamNotStarted ExamStatus = "NOT_STARTED"
	ExamActive     ExamStatus = "ACTIVE"
	ExamExpired    ExamStatus = "EXPIRED"
	ExamSubmitted  ExamStatus = "SUBMITTED"
)

// DeriveStatus — hitung status ujian berdasar waktu server + submission state
func (s *ExamSession) DeriveStatus(now time.Time, alreadySubmitted bool) ExamStatus {
	if alreadySubmitted {
		return ExamSubmitted
	}
	if s.Status == "ACTIVE" {
		return ExamActive
	}
	if s.Status == "CLOSED" {
		return ExamExpired
	}
	if now.Before(s.StartTime) {
		return ExamNotStarted
	}
	if now.After(s.EndTime) {
		return ExamExpired
	}
	return ExamActive
}

func (s *ExamSession) RemainingSeconds(now time.Time) int64 {
	if now.After(s.EndTime) {
		return 0
	}
	return int64(s.EndTime.Sub(now).Seconds())
}

// AnswerBatchItem — satu jawaban dalam batch
type AnswerBatchItem struct {
	QuestionID string `json:"question_id"`
	Answer     string `json:"answer"`
	ClientSeq  int64  `json:"client_seq,omitempty"`
}

// AnswerBatchRequest — payload endpoint /exam/answers/batch
type AnswerBatchRequest struct {
	IdempotencyKey string            `json:"idempotency_key"`
	Answers        []AnswerBatchItem `json:"answers"`
}

// TimerResponse — payload endpoint /exam/timer
type TimerResponse struct {
	Status           ExamStatus `json:"status"`
	RemainingSeconds int64      `json:"remaining_seconds"`
	ServerTime       int64      `json:"server_time"`
	SessionID        string     `json:"session_id,omitempty"`
}

// SessionListItem — DTO untuk monitoring admin & proctor panel.
// FASE 3: ClassNama berisi GROUP_CONCAT seluruh rombel anggota sesi-mapel.
type SessionListItem struct {
	ID               string `json:"id"`
	ExamID           string `json:"exam_id"`
	SubjectID        string `json:"subject_id"`
	Tingkat          int    `json:"tingkat"`
	JurusanID        string `json:"jurusan_id"`
	SubjectNama      string `json:"subject_nama"`
	ClassNama        string `json:"class_nama"`
	RuangNama        string `json:"ruang_nama"`
	Tanggal          string `json:"tanggal"`
	JamMulai         string `json:"jam_mulai"`
	DurasiMenit      int    `json:"durasi_menit"`
	Status           string `json:"status"`
	Token            string `json:"token"`
	ParticipantCount int    `json:"participant_count"`
	CompletedCount   int    `json:"completed_count"`
	ExtendedMinutes  int    `json:"extended_minutes"`
}

// SessionParticipant — DTO untuk monitoring peserta per sesi (Fase 1).
type SessionParticipant struct {
	StudentID   string   `json:"student_id"`
	NISN        string   `json:"nisn"`
	Name        string   `json:"name"`
	RombelName  string   `json:"rombel_name"`
	Status      string   `json:"status"` // BELUM_MULAI, AKTIF, SELESAI, TERBLOKIR
	FinalScore  *float64 `json:"final_score"`
	SubmittedAt *string  `json:"submitted_at"`
}

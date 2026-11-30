package main

import (
	"cbt-engine-service/internal/crypto"
	"database/sql"
	"fmt"
	"log"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	dbPath := "./data/tenants/33f45f0c-5c0b-4297-beb8-7ecb7d675fe5/cbt.db"
	tenantID := "33f45f0c-5c0b-4297-beb8-7ecb7d675fe5"
	periodID := "20261"

	hexKey := "92553e20787696a025b33be4af2e3c6a9581972eee917ef4ce3c3dfdc07734f5"

	classID := "11111111-1111-1111-1111-111111111111"
	siswaID := "22222222-2222-2222-2222-222222222222"
	cmID := "33333333-3333-3333-3333-333333333333"
	subjectID := "44444444-4444-4444-4444-444444444444"
	examID := "55555555-5555-5555-5555-555555555555"
	sessionID := "66666666-6666-6666-6666-666666666666"

	// 🛑 PASTIKAN participant_id MENGGUNAKAN UUID SISWA
	participantID := siswaID

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		log.Fatalf("Gagal buka DB: %v", err)
	}
	defer db.Close()

	cipher, err := crypto.NewCipherFromHex(hexKey)
	if err != nil {
		log.Fatalf("Gagal init crypto: %v", err)
	}

	// 1. Kelas & Siswa
	db.Exec(`INSERT OR REPLACE INTO classes (id, nama, tingkat, academic_period_id) VALUES (?, ?, ?, ?)`, classID, "KELAS UJI COBA", 10, periodID)
	db.Exec(`INSERT OR REPLACE INTO siswa (id, nis, nisn, nama, jenis_kelamin) VALUES (?, ?, ?, ?, ?)`, siswaID, "999999", "999999", "SISWA UJI COBA", "L")
	db.Exec(`INSERT OR REPLACE INTO class_members (id, siswa_id, class_id, academic_period_id, is_active) VALUES (?, ?, ?, ?, 1)`, cmID, siswaID, classID, periodID)

	// 2. Kredensial
	passEnc, passIV, _ := cipher.Encrypt("TEST123")
	db.Exec(`INSERT OR REPLACE INTO participant_credentials (nisn, username, password_enc, password_iv, is_active, tenant_id) VALUES (?, ?, ?, ?, 1, ?)`, "999999", "999999", passEnc, passIV, tenantID)

	// 3. Mapel & Ujian
	db.Exec(`INSERT OR REPLACE INTO subjects (id, kode, nama, nama_singkat, kelompok, tingkat) VALUES (?, ?, ?, ?, ?, ?)`, subjectID, "SIM-01", "SIMULASI MULTIMEDIA", "SIMULASI", "UMUM", "10")
	now := time.Now()
	startTime := now.Add(-1 * time.Hour).Format("2006-01-02 15:04:05") // Mulai 1 jam lalu
	endTime := now.Add(2 * time.Hour).Format("2006-01-02 15:04:05")
	db.Exec(`INSERT OR REPLACE INTO exams (id, title, duration_minutes, start_time, end_time, subject_id, class_id, academic_period_id, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, examID, "UJI COBA BERBAGAI TIPE SOAL", 120, startTime, endTime, subjectID, classID, periodID, tenantID)

	// 4. Sesi Ujian
	db.Exec(`INSERT OR REPLACE INTO exam_sessions (id, exam_id, session_type, start_time, end_time, status, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?)`, sessionID, examID, "MAIN", startTime, endTime, "ACTIVE", tenantID)

	// 5. Relasi (Eligible & Participant Session)
	db.Exec(`INSERT OR REPLACE INTO eligible_participants (participant_id, nisn, name, rombel_name, subject_name, pembelajaran_id, semester_id, exam_id, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, participantID, "999999", "SISWA UJI COBA", "KELAS UJI COBA", "SIMULASI MULTIMEDIA", "SIM-01", periodID, examID, tenantID)
	db.Exec(`INSERT OR REPLACE INTO participant_sessions (participant_id, session_id, status, attendance_status, is_makeup, tenant_id) VALUES (?, ?, ?, ?, ?, ?)`, participantID, sessionID, "ELIGIBLE", "PENDING", 0, tenantID)

	// 6. Soal
	db.Exec(`DELETE FROM questions WHERE exam_id = ?`, examID)
	soals := []map[string]interface{}{
		{"t": "PG", "q": "Soal PG: 2+2?", "o": `[{"text":"4","is_correct":true}]`, "c": "4"},
	}
	for i, s := range soals {
		qID := fmt.Sprintf("77777777-7777-7777-7777-77777777777%d", i+1)
		db.Exec(`INSERT INTO questions (id, exam_id, question_text, options, correct_option, question_type, score, tenant_id) VALUES (?, ?, ?, ?, ?, ?, 10, ?)`, qID, examID, s["q"], s["o"], s["c"], s["t"], tenantID)
	}

	fmt.Println("✅ SEEDER BERHASIL (1 User)!")
}

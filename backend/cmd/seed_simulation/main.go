package main

import (
	"cbt-engine-service/internal/crypto"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"time"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	dbPath := "./data/tenants/33f45f0c-5c0b-4297-beb8-7ecb7d675fe5/cbt.db"
	tenantID := "33f45f0c-5c0b-4297-beb8-7ecb7d675fe5"
	periodID := "20261" // 2026/2027 GANJIL

	// ✅ KUNCI ASLI DARI .ENV
	hexKey := "92553e20787696a025b33be4af2e3c6a9581972eee917ef4ce3c3dfdc07734f5"

	// ✅ UUID STATIS (Agar tidak duplikat jika dijalankan ulang)
	classID := "11111111-1111-1111-1111-111111111111"
	siswaID := "22222222-2222-2222-2222-222222222222"
	cmID := "33333333-3333-3333-3333-333333333333"
	subjectID := "44444444-4444-4444-4444-444444444444"
	examID := "55555555-5555-5555-5555-555555555555"
	sessionID := "66666666-6666-6666-6666-666666666666"

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		log.Fatalf("Gagal buka DB: %v", err)
	}
	defer db.Close()

	cipher, err := crypto.NewCipherFromHex(hexKey)
	if err != nil {
		log.Fatalf("Gagal init crypto: %v", err)
	}

	// 1. Kelas Uji Coba (REPLACE)
	_, err = db.Exec(`INSERT OR REPLACE INTO classes (id, nama, tingkat, academic_period_id, created_at, updated_at) VALUES (?, ?, ?, ?, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		classID, "KELAS UJI COBA", 10, periodID)
	if err != nil {
		log.Printf("Info Kelas: %v", err)
	}

	// 2. Siswa Uji Coba (REPLACE)
	_, err = db.Exec(`INSERT OR REPLACE INTO siswa (id, nis, nisn, nama, jenis_kelamin) VALUES (?, ?, ?, ?, ?)`,
		siswaID, "999999", "999999", "SISWA UJI COBA", "L")
	if err != nil {
		log.Printf("Info Siswa: %v", err)
	}

	// 3. Class Member (REPLACE)
	_, err = db.Exec(`INSERT OR REPLACE INTO class_members (id, siswa_id, class_id, academic_period_id, is_active, created_at, updated_at) VALUES (?, ?, ?, ?, 1, CURRENT_TIMESTAMP, CURRENT_TIMESTAMP)`,
		cmID, siswaID, classID, periodID)
	if err != nil {
		log.Printf("Info ClassMember: %v", err)
	}

	// 4. Kredensial (REPLACE - Timpa password lama)
	passEnc, passIV, err := cipher.Encrypt("TEST123")
	if err != nil {
		log.Fatalf("Gagal enkripsi password: %v", err)
	}

	_, err = db.Exec(`INSERT OR REPLACE INTO participant_credentials (nisn, username, password_enc, password_iv, is_active, tenant_id) VALUES (?, ?, ?, ?, 1, ?)`,
		"999999", "999999", passEnc, passIV, tenantID)
	if err != nil {
		log.Printf("Info Credential: %v", err)
	}

	// 5. Mapel (REPLACE)
	_, err = db.Exec(`INSERT OR REPLACE INTO subjects (id, kode, nama, nama_singkat, kelompok, tingkat) VALUES (?, ?, ?, ?, ?, ?)`,
		subjectID, "SIM-01", "SIMULASI MULTIMEDIA", "SIMULASI", "UMUM", "10")
	if err != nil {
		log.Printf("Info Subject: %v", err)
	}

	// 6. Ujian (REPLACE)
	now := time.Now()
	startTime := now.Format("2006-01-02 15:04:05")
	endTime := now.Add(2 * time.Hour).Format("2006-01-02 15:04:05")

	_, err = db.Exec(`INSERT OR REPLACE INTO exams (id, title, duration_minutes, start_time, end_time, subject_id, class_id, academic_period_id, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		examID, "UJI COBA BERBAGAI TIPE SOAL", 120, startTime, endTime, subjectID, classID, periodID, tenantID)
	if err != nil {
		log.Fatalf("Gagal buat exam: %v", err)
	}

	// 7. Jadwal / Session (REPLACE)
	_, err = db.Exec(`INSERT OR REPLACE INTO exam_sessions (id, exam_id, session_type, start_time, end_time, status, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		sessionID, examID, "MAIN", startTime, endTime, "ACTIVE", tenantID)
	if err != nil {
		log.Fatalf("Gagal buat session: %v", err)
	}

	// 8. Soal-Soal (Hapus soal lama untuk examID ini, lalu insert baru)
	_, _ = db.Exec(`DELETE FROM questions WHERE exam_id = ?`, examID)

	type Soal struct {
		Type    string
		Text    string
		Opts    interface{}
		Correct string
		Rubric  string
	}

	soals := []Soal{
		{"PG", "Soal PG Biasa: Berapakah hasil dari 2 + 2?", `[{"text":"3","is_correct":false},{"text":"4","is_correct":true},{"text":"5","is_correct":false}]`, "4", ""},
		{"PG_COMPLEX", "Soal PG Kompleks: Pilih bilangan genap di bawah ini!", `[{"text":"2","is_correct":true},{"text":"3","is_correct":false},{"text":"4","is_correct":true},{"text":"5","is_correct":false}]`, "2,4", ""},
		{"TRUE_FALSE", "Soal Benar/Salah: Ibu kota Indonesia adalah Jakarta.", `[{"text":"Benar","is_correct":true},{"text":"Salah","is_correct":false}]`, "Benar", ""},
		{"SHORT_ANSWER", "Soal Jawaban Singkat: Siapa presiden pertama Indonesia?", `[]`, "Soekarno", ""},
		{"MATCHING", "Soal Menjodohkan: Jodohkan hewan dengan makanannya.", `{"left":["Kucing","Sapi"],"right":["Ikan","Rumput"],"correct":{"Kucing":"Ikan","Sapi":"Rumput"}}`, "", ""},
		{"ESSAY", "Soal Esai: Jelaskan secara singkat apa itu fotosintesis!", `null`, "", "Menyebutkan proses tumbuhan membuat makanan dengan bantuan cahaya matahari"},
		{"CODING", "Soal Koding: Tuliskan fungsi dalam JavaScript untuk mengembalikan string 'Hello World'!", `null`, "", "function hello() { return 'Hello World'; }"},
	}

	for i, s := range soals {
		optJSON, _ := json.Marshal(s.Opts)
		// Gunakan ID statis untuk soal agar tidak menumpuk
		qID := fmt.Sprintf("77777777-7777-7777-7777-77777777777%d", i+1)
		_, err = db.Exec(`INSERT OR REPLACE INTO questions (id, exam_id, question_text, options, correct_option, question_type, score, rubric, tenant_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			qID, examID, s.Text, string(optJSON), s.Correct, s.Type, 10, s.Rubric, tenantID)
		if err != nil {
			log.Printf("Gagal insert soal %d: %v", i+1, err)
		}
	}

	fmt.Println("✅ SEEDER BERHASIL DIPERBARUI!")
	fmt.Println("Username: 999999")
	fmt.Println("Password: TEST123")
}

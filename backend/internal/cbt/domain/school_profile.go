package domain

import "fmt"

var (
	ErrSchoolProfileLogoInvalid  = fmt.Errorf("logo sekolah tidak valid (harus data URL)")
	ErrSchoolProfileLogoTooLarge = fmt.Errorf("logo sekolah terlalu besar")
)

type JurusanDetail struct {
	ProgramKeahlianID   string `json:"program_keahlian_id"`
	KodeProgramKeahlian string `json:"kode_program_keahlian"`
	NamaProgramKeahlian string `json:"nama_program_keahlian"`
	BidangKeahlianID    string `json:"bidang_keahlian_id"`
	NamaBidangKeahlian  string `json:"nama_bidang_keahlian"`
}

type SchoolProfile struct {
	NSS               string          `json:"nss"`
	KodeSekolah       string          `json:"kode_sekolah"`
	AlamatJalan       string          `json:"alamat_jalan"`
	AlamatDesa        string          `json:"alamat_desa"`
	AlamatKecamatan   string          `json:"alamat_kecamatan"`
	AlamatKabupaten   string          `json:"alamat_kabupaten"`
	AlamatProvinsi    string          `json:"alamat_provinsi"`
	AlamatKodePos     string          `json:"alamat_kode_pos"`
	Telp              string          `json:"telp"`
	Email             string          `json:"email"`
	Website           string          `json:"website"`
	KepalaSekolahNama string          `json:"kepala_sekolah_nama"`
	KepalaSekolahNIP  string          `json:"kepala_sekolah_nip"`
	LogoURL           string          `json:"logo_url"`
	JurusanLengkap    []JurusanDetail `json:"jurusan_lengkap"`
	UpdatedAt         string          `json:"updated_at,omitempty"`
	Jurusan           []string        `json:"jurusan"`
}

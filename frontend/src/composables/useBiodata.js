export function useBiodata() {
  const genderOptions = [
    { label: 'Laki-laki', value: 'L' },
    { label: 'Perempuan', value: 'P' },
  ]

  const statusOptions = [
    { label: 'Aktif', value: 'AKTIF' },
    { label: 'Lulus / Pindah', value: 'NONAKTIF' },
  ]

  // Aturan validasi (Rules) siap pakai untuk QInput
  const biodataRules = {
    nama: [(v) => !!v?.trim() || 'Nama wajib diisi'],
    nisn: [
      (v) => !!v || 'NISN wajib diisi',
      (v) => /^\d{10}$/.test(v) || 'NISN harus 10 digit angka',
    ],
    nip: [
      (v) => !v || /^\d{18}$/.test(v) || 'NIP harus 18 digit angka',
    ],
    requiredSelect: (label) => [(v) => !!v || `${label} wajib dipilih`],
  }

  return {
    genderOptions,
    statusOptions,
    biodataRules,
  }
}

// src/utils/pdf/cardTemplatePdf.js
import pdfMake from 'pdfmake/build/pdfmake'
import * as pdfFonts from 'pdfmake/build/vfs_fonts'

if (pdfFonts?.pdfMake?.vfs) pdfMake.vfs = pdfFonts.pdfMake.vfs
else if (pdfFonts?.vfs) pdfMake.vfs = pdfFonts.vfs

const COLS = 2
const ROWS = 5
const PER_PAGE = COLS * ROWS
const H_GAP = 8
const V_GAP = 4

const CARD_HEIGHT_PT = 153.01

// [REVISI] Tinggi halaman (pt) untuk menghitung jarak antar baris secara otomatis
const PAGE_HEIGHTS = {
  A3: 1190.55,
  A4: 841.89,
  A5: 595.28,
  LETTER: 792,
  LEGAL: 1008,
  FOLIO: 936,
}
const getPageHeight = (size, orientation) => {
  let w = 595.28
  let h = 841.89
  if (size && typeof size === 'object') {
    w = size.width || w
    h = size.height || h
  } else if (PAGE_HEIGHTS[String(size).toUpperCase()]) {
    h = PAGE_HEIGHTS[String(size).toUpperCase()]
  }
  return orientation === 'landscape' ? w : h
}

// [REVISI] Garis tepi luar dibuat putus-putus agar berfungsi sebagai garis potong.
// Garis pemisah header (i === 1) tetap solid.
const DASH = { dash: { length: 3, space: 2 } }
const CARD_TABLE_LAYOUT = {
  hLineWidth: (i, node) => {
    if (i === 0) return 0.8
    if (i === 1) return 0.6
    if (i === node.table.body.length) return 0.8
    return 0
  },
  vLineWidth: (i, node) => (i === 0 || i === node.table.widths.length ? 0.8 : 0),
  hLineStyle: (i) => (i === 1 ? null : DASH),
  vLineStyle: () => DASH,
  hLineColor: () => '#222',
  vLineColor: () => '#222',
  paddingLeft: () => 0,
  paddingRight: () => 0,
  paddingTop: () => 0,
  paddingBottom: () => 0,
}

const INNER_TABLE_LAYOUT = {
  hLineWidth: () => 0.3,
  vLineWidth: () => 0.3,
  hLineColor: () => '#999',
  vLineColor: () => '#999',
  paddingLeft: () => 3,
  paddingRight: () => 3,
  paddingTop: () => 2,
  paddingBottom: () => 2,
}

const fmtTanggal = (dateStr) => {
  if (!dateStr) return '-'
  const d = new Date(dateStr)
  return d.toLocaleDateString('id-ID', { day: '2-digit', month: 'short', year: 'numeric' })
}

const fmtHari = (dateStr) => {
  if (!dateStr) return '-'
  const d = new Date(dateStr)
  return d.toLocaleDateString('id-ID', { weekday: 'long' })
}

const fmtJam = (mulai, selesai) => {
  if (!mulai) return '-'
  return selesai ? `${mulai}–${selesai}` : mulai
}

// [REVISI] Nomor kartu UUID dipersingkat: "CRD-b01cfcb7-6dda-..." -> "CRD-b01cfcb7"
// (data lengkap tetap dipakai di QR verifikasi, hanya tampilan yang diringkas)
const shortCardNumber = (cardNumber) => {
  const s = String(cardNumber || '')
  return s.split('-').slice(0, 2).join('-') || '-'
}

export const buildQrUrl = (tenant, qrToken) => {
  const origin =
    typeof window !== 'undefined' && window.location?.origin
      ? window.location.origin
      : `https://${tenant}.ujian.pw`

  return `${origin}/#/auth/qr/${qrToken}`
}

export const buildSignatureQrUrl = (tenant, cardNumber, sigToken) => {
  const origin =
    typeof window !== 'undefined' && window.location?.origin
      ? window.location.origin
      : `https://${tenant}.ujian.pw`
  return `${origin}/verify/card/${cardNumber}?h=${sigToken.slice(0, 8)}`
}

const isUsableImageUrl = (url) => {
  if (typeof url !== 'string') return false
  const trimmed = url.trim()
  if (trimmed.length === 0) return false
  return (
    trimmed.startsWith('data:image/') ||
    trimmed.startsWith('http://') ||
    trimmed.startsWith('https://') ||
    trimmed.startsWith('/')
  )
}

// Merubah dimensi logo - HEADER
const buildLogoCell = (school) => {
  const url = (school.logo_url || '').trim()
  if (isUsableImageUrl(url)) {
    return { width: 30, image: url, fit: [30, 30], alignment: 'center' }
  }
  return {
    width: 26,
    canvas: [
      {
        type: 'rect',
        x: 1,
        y: 0,
        w: 24,
        h: 24,
        r: 2,
        color: '#f0f0f0',
        lineWidth: 0.3,
        lineColor: '#bbb',
      },
    ],
  }
}

const buildHeaderRow = (card, school, examModeLabel, settings) => {
  const tahunAjaran = settings.tahun_ajaran || school.tahun_ajaran || ''
  const labelUjian = tahunAjaran
    ? `${examModeLabel || 'Ujian'} ${tahunAjaran}`
    : examModeLabel || 'Ujian'

  return {
    columns: [
      buildLogoCell(school),
      {
        width: '*',
        stack: [
          { text: 'KARTU LOGIN', fontSize: 7, bold: true, alignment: 'center' },
          { text: labelUjian, fontSize: 7.5, bold: true, alignment: 'center', color: '#333' },
          {
            text: school.jenjang + ' ' + school.nama.toUpperCase() || 'SEKOLAH',
            fontSize: 8,
            bold: true,
            alignment: 'center',
          },
          {
            text: school.alamat_jalan || school.alamat_kabupaten || '',
            fontSize: 5,
            alignment: 'center',
            color: '#555',
          },
        ],
        margin: [3, 0, 3, 0],
      },
      {
        width: 62,
        stack: [
          {
            text: `No. Kartu: ${shortCardNumber(card.card_number)}`,
            fontSize: 5.5,
            color: '#555',
            alignment: 'right',
          },
        ],
      },
    ],
    columnGap: 3,
    margin: [3, 3, 3, 3],
  }
}

const buildBodyRow = (card) => ({
  stack: [
    { text: `Nama Peserta : ${card.student_name}`, fontSize: 7, bold: true },
    {
      columns: [
        {
          width: '*',
          stack: [
            {
              text: `NISN / NIS : ${card.student_nisn || '-'} / ${card.student_nis || '-'}`,
              fontSize: 5.5,
            },
            { text: `Kelas : ${card.class_nama || '-'}`, fontSize: 5.5, margin: [0, 2, 0, 0] },
          ],
        },
        {
          width: 'auto',
          table: {
            body: [
              [
                {
                  stack: [
                    { text: `Username : ${card.username || '-'}`, fontSize: 7, bold: true },
                    {
                      text: `Password : ${card.password || '-'}`,
                      fontSize: 7,
                      bold: true,
                      margin: [0, 1, 0, 0],
                    },
                  ],
                  fillColor: '#f2f2f2',
                },
              ],
            ],
          },
          layout: {
            hLineWidth: () => 0.4,
            vLineWidth: () => 0.4,
            hLineColor: () => '#888',
            vLineColor: () => '#888',
            paddingLeft: () => 3,
            paddingRight: () => 3,
            paddingTop: () => 2,
            paddingBottom: () => 2,
          },
        },
      ],
      columnGap: 4,
      margin: [0, 2, 0, 0],
    },
    {
      text: 'Jaga kerahasiaan password. Jangan diberikan kepada siapa pun.',
      fontSize: 4.5,
      italics: true,
      color: '#666',
      margin: [0, 2, 0, 0],
    },
  ],
  margin: [3, 3, 3, 3],
})

const buildFooterRow = (card, school, settings) => {
  const hasPhoto = !!card.student_photo_url && settings.show_photo !== false
  const fotoWidth = hasPhoto ? 34 : 3

  const fotoCell = hasPhoto
    ? {
        width: fotoWidth,
        stack: [{ image: card.student_photo_url, fit: [30, 40] }],
        verticalAlign: 'bottom',
        alignment: 'center',
      }
    : { width: fotoWidth, text: '' }

  const namaKepsek =
    (school.kepala_sekolah_nama || '').trim() || '(...............................)'
  const nipKepsek = (school.kepala_sekolah_nip || '').trim() || '.........................'

  const tanggalTtd = settings.signature_date
    ? fmtTanggal(settings.signature_date)
    : fmtTanggal(new Date().toISOString())
  const kota = school.alamat_kabupaten ? `${school.alamat_kabupaten}, ` : 'Pada '

  const ttdCell = {
    width: '*',
    stack: [
      { text: `${kota}${tanggalTtd}`, fontSize: 5, margin: [0, 0, 0, 1] },
      { text: 'Kepala Sekolah,', fontSize: 5, margin: [0, 0, 0, 2] },
      {
        columns: [
          card.signatureQrDataUrl
            ? {
                width: 26,
                stack: [
                  { image: card.signatureQrDataUrl, width: 22, height: 22, alignment: 'center' },
                  {
                    text: 'Verifikasi TTD',
                    fontSize: 3.5,
                    color: '#666',
                    alignment: 'center',
                  },
                ],
              }
            : { text: '', width: 6 },
          {
            width: '*',
            stack: [
              {
                text: namaKepsek,
                fontSize: 5.5,
                bold: true,
                margin: [3, 6, 0, 0],
              },
              {
                text: `NIP. ${nipKepsek}`,
                fontSize: 5,
                margin: [3, 0, 0, 0],
              },
            ],
          },
        ],
      },
    ],
    verticalAlign: 'bottom',
  }

  const qrCell = {
    width: 56,
    stack: [
      card.qrDataUrl
        ? { image: card.qrDataUrl, fit: [50, 50], alignment: 'center' }
        : { text: 'QR', fontSize: 6, alignment: 'center' },
      {
        text: 'Scan untuk login',
        fontSize: 4.5,
        alignment: 'center',
        color: '#666',
        margin: [0, 1, 0, 0],
      },
    ],
    verticalAlign: 'bottom',
    alignment: 'center',
  }

  return {
    table: { widths: [fotoWidth, '*', 56], body: [[fotoCell, ttdCell, qrCell]] },
    layout: {
      hLineWidth: () => 0,
      vLineWidth: () => 0,
      paddingLeft: () => 3,
      paddingRight: () => 3,
      paddingTop: () => 6,
      paddingBottom: () => 0,
    },
  }
}

const buildFrontCell = (card, school, examModeLabel, settings) => ({
  table: {
    widths: ['*'],
    heights: [40, 48, CARD_HEIGHT_PT - 88], // Header, Body, Footer -> total pas CARD_HEIGHT_PT
    body: [
      [buildHeaderRow(card, school, examModeLabel, settings)],
      [buildBodyRow(card)],
      [buildFooterRow(card, school, settings)],
    ],
  },
  layout: CARD_TABLE_LAYOUT,
  height: CARD_HEIGHT_PT,
})

const normalizeTingkat = (str) => {
  if (!str) return ''
  const s = String(str).toUpperCase().trim()
  if (s === '10') return 'X'
  if (s === '11') return 'XI'
  if (s === '12') return 'XII'
  return s
}

const buildBackCell = (card, exams = [], examModeLabel = 'Ujian') => {
  const rawClass = (card.class_nama || '').trim()
  const firstWord = rawClass.split(' ')[0] || ''
  const studentTingkat = normalizeTingkat(firstWord)

  const myExams = (Array.isArray(exams) ? exams : []).filter((e) => {
    if (e.class_id && card.class_id) return e.class_id === card.class_id
    const examTingkat = normalizeTingkat(e.tingkat || '')
    if (examTingkat && studentTingkat) return examTingkat === studentTingkat
    return true
  })

  const headerRow = ['Kode', 'Mapel', 'Hari', 'Tanggal', 'Jam'].map((t) => ({
    text: t,
    fontSize: 5,
    bold: true,
    alignment: 'center',
    fillColor: '#e8e8e8',
    margin: [0, 1, 0, 1],
  }))

  const rows = myExams.length
    ? myExams.map((e) => [
        { text: e.subject_kode || '-', fontSize: 5, alignment: 'center' },
        { text: e.subject_nama || '-', fontSize: 5 },
        { text: fmtHari(e.tanggal), fontSize: 5, alignment: 'center' },
        { text: fmtTanggal(e.tanggal), fontSize: 5, alignment: 'center' },
        { text: fmtJam(e.jam_mulai, e.jam_selesai), fontSize: 5, alignment: 'center' },
      ])
    : [
        [
          { text: 'Belum ada jadwal', fontSize: 5, colSpan: 5, alignment: 'center', color: '#888' },
          '',
          '',
          '',
          '',
        ],
      ]

  const jadwalTable = {
    table: {
      headerRows: 1,
      widths: [24, '*', 40, 42, 40],
      body: [headerRow, ...rows],
    },
    layout: INNER_TABLE_LAYOUT,
  }

  return {
    table: {
      widths: ['*'],
      heights: [CARD_HEIGHT_PT],
      body: [
        [
          {
            stack: [
              {
                text: `JADWAL ${String(examModeLabel).toUpperCase()}`,
                fontSize: 6.5,
                bold: true,
                alignment: 'center',
              },
              {
                text: `${card.student_name} • ${card.class_nama}`,
                fontSize: 5.5,
                alignment: 'center',
                color: '#555',
                margin: [0, 1, 0, 3],
              },
              jadwalTable,
              {
                text: `Hadir 15 menit sebelum ${String(examModeLabel).toLowerCase()} dimulai. Bawa kartu ini.`,
                fontSize: 4.5,
                alignment: 'center',
                color: '#777',
                margin: [0, 3, 0, 0],
              },
            ],
            margin: [3, 3, 3, 3],
          },
        ],
      ],
    },
    layout: CARD_TABLE_LAYOUT,
    height: CARD_HEIGHT_PT,
  }
}

export const buildCardPdfDefinition = ({
  cards = [],
  school = {},
  tenant = '',
  exams = [],
  examMode = 'ulangan',
  settings = {},
}) => {
  const mm2pt = (mm) => (mm || 0) * 2.83465
  const cardW = mm2pt(settings.card_width) || 242.6
  const centerCards = settings.center_cards !== false

  const paperSize = settings.paper_size || 'A4'
  const orientation = settings.orientation || 'portrait'
  const margins = [
    settings.margin_left ?? 20,
    settings.margin_top ?? 20,
    settings.margin_right ?? 20,
    settings.margin_bottom ?? 40,
  ]

  const pages = []
  for (let i = 0; i < cards.length; i += PER_PAGE) {
    pages.push(cards.slice(i, i + PER_PAGE))
  }

  const pageH = getPageHeight(paperSize, orientation)
  const availH = pageH - margins[1] - margins[3]
  const vGap = Math.max(
    0,
    Math.min(settings.v_gap ?? V_GAP, ((availH - 4) / ROWS - CARD_HEIGHT_PT) / 2),
  )

  const buildRows = (pageCards, makeCell, swap) => {
    const rows = []
    for (let r = 0; r < ROWS; r++) {
      const a = pageCards[r * COLS]
      const b = pageCards[r * COLS + 1]
      if (!a && !b) break // jangan buat baris kosong
      const left = swap ? b : a
      const right = swap ? a : b
      rows.push({
        columns: [
          { width: cardW, ...(left ? makeCell(left) : { text: '' }) },
          { width: H_GAP, text: '' },
          { width: cardW, ...(right ? makeCell(right) : { text: '' }) },
        ],
        columnGap: 0,
        margin: [0, vGap, 0, vGap],
      })
    }
    return rows
  }

  const wrapRows = (rows, breakBefore) => {
    const node = centerCards
      ? {
          columns: [
            { width: '*', text: '' },
            { width: 'auto', stack: rows },
            { width: '*', text: '' },
          ],
        }
      : { stack: rows }
    if (breakBefore) node.pageBreak = 'before'
    return node
  }

  // [REVISI URUTAN CETAK] Pisahkan halaman depan & belakang
  // Agar saat dicetak bolak-balik: Cetak Ganjil (Depan semua), lalu Genap (Belakang semua).
  const frontContent = []
  const backContent = []

  pages.forEach((pageCards, pageIdx) => {
    frontContent.push(
      wrapRows(
        buildRows(pageCards, (c) => buildFrontCell(c, school, examMode, settings), false),
        pageIdx > 0,
      ),
    )
    // Sisi belakang: kolom kiri-kanan ditukar agar pas saat dicetak bolak-balik
    backContent.push(
      wrapRows(
        buildRows(pageCards, (c) => buildBackCell(c, exams, examMode), true),
        true,
      ),
    )
  })

  const content = [...frontContent, ...backContent]

  return {
    pageSize: paperSize,
    pageOrientation: orientation,
    pageMargins: margins,
    defaultStyle: { fontSize: 6 },
    footer:
      settings.show_footer === false
        ? undefined
        : (currentPage, pageCount) => ({
            columns: [
              {
                text: tenant ? `ujian.pw — ${tenant}` : 'ujian.pw',
                fontSize: 6,
                color: '#aaa',
                margin: [20, 0, 0, 0],
              },
              {
                text: `Hal ${currentPage}/${pageCount}`,
                fontSize: 6,
                color: '#aaa',
                alignment: 'right',
                margin: [0, 0, 20, 0],
              },
            ],
            margin: [0, 8, 0, 0],
          }),
    content,
  }
}

export const downloadCardPdf = (definition, filename = 'kartu-ulangan.pdf') => {
  pdfMake.createPdf(definition).download(filename)
}

export const openCardPdf = (definition) => {
  pdfMake.createPdf(definition).open()
}

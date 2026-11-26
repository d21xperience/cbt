// src/composables/admin/useExamCardPrint.js
import { ref } from 'vue'
import QRCode from 'qrcode'
import { ExamCardService } from '@/services/admin/ExamCardService'
import {
  buildCardPdfDefinition,
  buildQrUrl,
  buildSignatureQrUrl,
  downloadCardPdf,
} from '@/utils/pdf/cardTemplatePdf'
import pdfMake from 'pdfmake/build/pdfmake'

export function useExamCardPrint() {
  const generating = ref(false)

  const generateQrDataUrl = async (text, size = 220) => {
    return await QRCode.toDataURL(text, {
      width: size,
      margin: 1,
      errorCorrectionLevel: 'M',
    })
  }

  const prepareCardsWithQr = async (cards, tenant) => {
    const out = []
    for (const c of cards) {
      const loginUrl = buildQrUrl(tenant, c.qr_token)
      const sigUrl = buildSignatureQrUrl(tenant, c.card_number, c.signature_qr_token || '')
      const [qrDataUrl, signatureQrDataUrl] = await Promise.all([
        generateQrDataUrl(loginUrl, 220),
        generateQrDataUrl(sigUrl, 120),
      ])
      out.push({ ...c, qrDataUrl, signatureQrDataUrl, qrUrl: loginUrl, sigUrl })
    }
    return out
  }

  const printCards = async ({
    cards,
    school,
    tenant,
    exams = [],
    examMode = 'UJIAN',
    settings = {},
    mode = 'open',
  }) => {
    if (!cards || cards.length === 0) return
    
    // 🛑 GUARD: Cegah browser crash (OOM) jika mencetak terlalu banyak sekaligus
    if (cards.length > 100) {
      throw new Error(`Terlalu banyak data (${cards.length} kartu). Maksimal cetak sekaligus adalah 100 kartu. Silakan gunakan filter Kelas atau pilih maksimal 100 siswa.`)
    }

    generating.value = true
    
    // 🛠️ FIX POPUP BLOCKER: Buka tab kosong secara sinkron sebelum proses async
    let printWindow = null
    if (mode === 'open') {
      printWindow = window.open('', '_blank')
      if (printWindow) {
        printWindow.document.write('<html><body style="display:flex;justify-content:center;align-items:center;height:100vh;font-family:sans-serif;color:#555;"><h2>Menyiapkan PDF... Mohon tunggu.</h2></body></html>')
        printWindow.document.close()
      }
    }

    try {
      const enriched = await prepareCardsWithQr(cards, tenant)
      const def = buildCardPdfDefinition({
        cards: enriched,
        school,
        tenant,
        exams,
        examMode,
        settings,
      })
      
      if (mode === 'download') {
        downloadCardPdf(def, `kartu-ujian-${tenant}-${Date.now()}.pdf`)
      } else {
        if (printWindow) {
          // Generate Blob dan arahkan window yang sudah terbuka ke URL Blob
          pdfMake.createPdf(def).getBlob((blob) => {
            const url = URL.createObjectURL(blob)
            printWindow.location.href = url
          })
        }
      }
      
      Promise.allSettled(cards.map((c) => ExamCardService.markPrinted(c.id)))
    } catch (err) {
      if (printWindow) {
        printWindow.close()
      }
      throw err
    } finally {
      generating.value = false
    }
  }

  return { generating, printCards, prepareCardsWithQr, generateQrDataUrl }
}

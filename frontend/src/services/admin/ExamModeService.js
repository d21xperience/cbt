import { api } from '@/boot/axios'

export const ExamModeService = {
  getExamMode() {
    return api.get('/exam-mode')
  },
  toggleExamMode(mode, periodId, reset = false) {
    return api.post('/admin/exam-mode', { mode, reset }, { params: { period_id: periodId } })
  },
}

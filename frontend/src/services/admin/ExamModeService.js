import { api } from '@/boot/axios'

export const ExamModeService = {
  toggleExamMode(mode, periodId) {
    return api.post('/admin/exam-mode', { mode }, { params: { period_id: periodId } })
  },
}

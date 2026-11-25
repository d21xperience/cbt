import { api } from '@/boot/axios'

export const ExamScheduleService = {
  list(params = {}) {
    return api.get('/admin/exam-schedules', { params })
  },
  create(payload) {
    return api.post('/admin/exam-schedules', payload)
  },
  update(id, payload) {
    if (!id) throw new Error('ID jadwal tidak ditemukan')
    return api.put(`/admin/exam-schedules/${id}`, payload)
  },
  remove(id) {
    return api.delete(`/admin/exam-schedules/${id}`)
  },
  publish(id) {
    return api.put(`/admin/exam-schedules/${id}/publish`)
  },
  // ✅ FITUR BARU: Sync Mapel
  sync(periodId, mode) {
    return api.post('/admin/exam-schedules/sync', { mode }, { params: { period_id: periodId } })
  },
}

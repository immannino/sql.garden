// A view's menu asks for an export from wherever it is; the app carries it out,
// showing the view first so that its charts are drawn.
import { ref } from 'vue'

export type ViewExportFormat = 'html' | 'markdown' | 'pdf'

export const viewExportRequest = ref<{ id: string; format: ViewExportFormat } | null>(null)

export function exportView(id: string, format: ViewExportFormat) {
  viewExportRequest.value = { id, format }
}

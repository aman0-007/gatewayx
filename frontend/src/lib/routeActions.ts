import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api, type Route } from '../api/client'
import { useToast } from '../components/ui'

/** Pause/resume and delete, shared by the routes list and the route detail page. */
export function useRouteActions(onDeleted?: (r: Route) => void) {
  const qc = useQueryClient()
  const toast = useToast()
  const toggle = useMutation({
    mutationFn: (r: Route) => api.updateRoute(r.id, { is_active: !r.is_active }),
    onSuccess: (_d, r) => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast(r.is_active ? `Paused ${r.path_prefix}. It now answers 404.` : `Resumed ${r.path_prefix}`)
    },
    onError: (e) => toast(e.message, 'error'),
  })
  const del = useMutation({
    mutationFn: (r: Route) => api.deleteRoute(r.id),
    onSuccess: (_d, r) => {
      qc.invalidateQueries({ queryKey: ['routes'] })
      qc.invalidateQueries({ queryKey: ['overview'] })
      toast(`Deleted ${r.path_prefix}`)
      onDeleted?.(r)
    },
  })
  return { toggle, del }
}

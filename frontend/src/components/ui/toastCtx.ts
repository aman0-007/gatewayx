import { createContext, useContext } from 'react'

export type ToastItem = { id: number; kind: 'success' | 'error' | 'info'; text: string }
export const Ctx = createContext<{ toast: (text: string, kind?: ToastItem['kind']) => void }>({ toast: () => {} })
export const useToast = () => useContext(Ctx).toast

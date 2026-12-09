import { createContext, useContext, type ReactNode } from 'react'
import { useCall } from '../hooks/useCall'

type CallContextValue = ReturnType<typeof useCall>

const CallContext = createContext<CallContextValue | null>(null)

export function CallProvider({ children }: { children: ReactNode }) {
  const value = useCall()
  return <CallContext.Provider value={value}>{children}</CallContext.Provider>
}

export function useCallContext(): CallContextValue {
  const ctx = useContext(CallContext)
  if (!ctx) throw new Error('useCallContext must be used inside <CallProvider>')
  return ctx
}
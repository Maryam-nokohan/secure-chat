import { useEffect, useState } from 'react'
import { Avatar } from '@/shared/ui/Avatar'
import { useCallContext } from '../../state/CallProvider'

function fmt(ms: number): string {
  const s = Math.max(0, Math.floor(ms / 1000))
  return `${Math.floor(s / 60)}:${(s % 60).toString().padStart(2, '0')}`
}

export function CallOverlay() {
  const { call, remoteAudioRef, acceptCall, declineCall, hangUp, toggleMute, dismissNotice } = useCallContext()
  const [now, setNow] = useState(() => Date.now())

  useEffect(() => {
    if (call.status !== 'active') return
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [call.status])

  useEffect(() => {
    if (!call.notice) return
    const id = window.setTimeout(dismissNotice, 4000)
    return () => window.clearTimeout(id)
  }, [call.notice, dismissNotice])

  const subtitle =
    call.status === 'calling'
      ? 'Calling…'
      : call.status === 'ringing'
        ? 'Incoming voice call'
        : call.status === 'connecting'
          ? 'Connecting…'
          : call.connectedAt
            ? fmt(now - call.connectedAt)
            : 'Connected'

  return (
    <>
      {/* Always mounted so the remote stream has somewhere to play. */}
      <audio ref={remoteAudioRef} autoPlay className="hidden" />

      {call.status === 'idle' && call.notice && (
        <div
          role="status"
          className="fixed bottom-4 right-4 z-[70] rounded-xl px-4 py-2.5 text-sm animate-fade-in"
          style={{
            background: 'var(--surface-elevated)',
            color: 'var(--text-primary)',
            border: '1px solid var(--surface-border)',
            boxShadow: 'var(--shadow, 0 12px 30px rgba(0,0,0,0.3))',
          }}
        >
          {call.notice}
        </div>
      )}

      {call.status !== 'idle' && (
        <div
          role="dialog"
          aria-label="Voice call"
          className="fixed bottom-4 right-4 z-[70] w-72 rounded-2xl p-4 animate-modal-in"
          style={{
            background: 'var(--surface-elevated)',
            border: '1px solid var(--surface-border)',
            boxShadow: 'var(--shadow, 0 20px 60px rgba(0,0,0,0.4))',
          }}
        >
          <div className="flex items-center gap-3">
            <Avatar username={call.peerName} size={44} />
            <div className="min-w-0 flex-1">
              <p className="truncate font-display text-[15px] font-medium" style={{ color: 'var(--text-primary)' }}>
                {call.peerName}
              </p>
              <p className="text-xs tabular-nums" style={{ color: 'var(--text-tertiary)' }}>
                {subtitle}
              </p>
            </div>
          </div>

          <div className="mt-4 flex items-center justify-center gap-3">
            {call.status === 'ringing' ? (
              <>
                <RoundButton label="Decline" color="#f43f5e" onClick={declineCall}>
                  <PhoneDownIcon />
                </RoundButton>
                <RoundButton label="Accept" color="#10b981" onClick={() => void acceptCall()}>
                  <PhoneIcon />
                </RoundButton>
              </>
            ) : (
              <>
                {(call.status === 'connecting' || call.status === 'active') && (
                  <RoundButton
                    label={call.muted ? 'Unmute' : 'Mute'}
                    color={call.muted ? 'var(--theme-accent)' : 'var(--surface-hover)'}
                    textColor={call.muted ? 'var(--theme-on-accent)' : 'var(--text-primary)'}
                    onClick={toggleMute}
                  >
                    <MicIcon off={call.muted} />
                  </RoundButton>
                )}
                <RoundButton label={call.status === 'calling' ? 'Cancel' : 'Hang up'} color="#f43f5e" onClick={hangUp}>
                  <PhoneDownIcon />
                </RoundButton>
              </>
            )}
          </div>
        </div>
      )}
    </>
  )
}

function RoundButton({
  label,
  color,
  textColor = '#fff',
  onClick,
  children,
}: {
  label: string
  color: string
  textColor?: string
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      title={label}
      className="flex h-12 w-12 items-center justify-center rounded-full"
      style={{ background: color, color: textColor }}
    >
      {children}
    </button>
  )
}

export function PhoneIcon() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M22 16.92v3a2 2 0 0 1-2.18 2 19.79 19.79 0 0 1-8.63-3.07 19.5 19.5 0 0 1-6-6 19.79 19.79 0 0 1-3.07-8.67A2 2 0 0 1 4.11 2h3a2 2 0 0 1 2 1.72c.13.96.36 1.9.7 2.81a2 2 0 0 1-.45 2.11L8.09 9.91a16 16 0 0 0 6 6l1.27-1.27a2 2 0 0 1 2.11-.45c.91.34 1.85.57 2.81.7A2 2 0 0 1 22 16.92z" />
    </svg>
  )
}

function PhoneDownIcon() {
  return (
    <span style={{ display: 'inline-flex', transform: 'rotate(135deg)' }}>
      <PhoneIcon />
    </span>
  )
}

function MicIcon({ off }: { off: boolean }) {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
      <path d="M12 1a3 3 0 0 0-3 3v8a3 3 0 0 0 6 0V4a3 3 0 0 0-3-3z" />
      <path d="M19 10v2a7 7 0 0 1-14 0v-2M12 19v4M8 23h8" />
      {off && <path d="M2 2l20 20" />}
    </svg>
  )
}
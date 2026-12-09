import { useCallback, useEffect, useRef, useState } from 'react'
import { apiGet } from '@/shared/api/http'
import { onCallMessage, sendCallMessage, type CallIncoming, type CallType } from '../api/wsClient'

export type CallStatus = 'idle' | 'calling' | 'ringing' | 'connecting' | 'active'

export interface CallState {
  status: CallStatus
  callId: string | null
  roomId: string | null
  peerId: string | null
  peerName: string
  muted: boolean
  connectedAt: number | null
  notice: string | null
}

const IDLE: CallState = {
  status: 'idle',
  callId: null,
  roomId: null,
  peerId: null,
  peerName: '',
  muted: false,
  connectedAt: null,
  notice: null,
}

const RING_TIMEOUT_MS = 45_000

export function useCall() {
  const [call, setCall] = useState<CallState>(IDLE)
  const callRef = useRef<CallState>(IDLE)
  const pcRef = useRef<RTCPeerConnection | null>(null)
  const localRef = useRef<MediaStream | null>(null)
  const pendingIce = useRef<RTCIceCandidateInit[]>([])
  const ringTimer = useRef<number | null>(null)
  const remoteAudioRef = useRef<HTMLAudioElement | null>(null)

  const setState = useCallback((next: CallState) => {
    callRef.current = next
    setCall(next)
  }, [])

  const patch = useCallback(
    (p: Partial<CallState>) => setState({ ...callRef.current, ...p }),
    [setState],
  )

  const clearRing = useCallback(() => {
    if (ringTimer.current !== null) {
      window.clearTimeout(ringTimer.current)
      ringTimer.current = null
    }
  }, [])

  const cleanup = useCallback(
    (notice: string | null = null) => {
      clearRing()
      pcRef.current?.close()
      pcRef.current = null
      localRef.current?.getTracks().forEach((t) => t.stop())
      localRef.current = null
      pendingIce.current = []
      if (remoteAudioRef.current) remoteAudioRef.current.srcObject = null
      setState({ ...IDLE, notice })
    },
    [clearRing, setState],
  )

  const send = useCallback((type: CallType, extra: { media?: 'audio'; data?: unknown } = {}) => {
    const c = callRef.current
    if (!c.callId || !c.roomId || !c.peerId) return false
    return sendCallMessage({ type, call_id: c.callId, room_id: c.roomId, to: c.peerId, ...extra })
  }, [])

  const createPeer = useCallback(async () => {
    const { ice_servers } = await apiGet<{ ice_servers: RTCIceServer[] }>('/calls/ice')
    const pc = new RTCPeerConnection({ iceServers: ice_servers })
    const local = localRef.current
    local?.getTracks().forEach((t) => pc.addTrack(t, local))

    pc.onicecandidate = (e) => {
      if (e.candidate) send('call_signal', { data: { candidate: e.candidate.toJSON() } })
    }
    pc.ontrack = (e) => {
      const el = remoteAudioRef.current
      if (!el) return
      el.srcObject = e.streams[0] ?? new MediaStream([e.track])
      void el.play().catch(() => undefined)
    }
    pc.onconnectionstatechange = () => {
      if (pcRef.current !== pc) return
      if (pc.connectionState === 'connected') {
        patch({ status: 'active', connectedAt: callRef.current.connectedAt ?? Date.now() })
      } else if (pc.connectionState === 'failed') {
        send('call_end')
        cleanup('Connection lost.')
      }
    }
    pcRef.current = pc
    return pc
  }, [send, patch, cleanup])

  const handleSignal = useCallback(
    async (data: CallIncoming['data']) => {
      const pc = pcRef.current
      if (!pc || !data) return
      if (data.description) {
        await pc.setRemoteDescription(data.description)
        for (const c of pendingIce.current) await pc.addIceCandidate(c)
        pendingIce.current = []
        if (data.description.type === 'offer') {
          await pc.setLocalDescription(await pc.createAnswer())
          send('call_signal', { data: { description: pc.localDescription?.toJSON() } })
        }
      } else if (data.candidate) {
        if (pc.remoteDescription) await pc.addIceCandidate(data.candidate)
        else pendingIce.current.push(data.candidate)
      }
    },
    [send],
  )

  useEffect(() => {
    return onCallMessage(async (msg) => {
      const c = callRef.current
      try {
        if (msg.type === 'call_invite') {
          if (c.status !== 'idle' || !msg.from || !msg.room_id) {
            if (msg.from && msg.room_id) {
              sendCallMessage({ type: 'call_decline', call_id: msg.call_id, room_id: msg.room_id, to: msg.from })
            }
            return
          }
          setState({
            ...IDLE,
            status: 'ringing',
            callId: msg.call_id,
            roomId: msg.room_id,
            peerId: msg.from,
            peerName: msg.username ?? 'Someone',
          })
          ringTimer.current = window.setTimeout(() => cleanup(), RING_TIMEOUT_MS + 10_000)
          return
        }

        if (msg.call_id !== c.callId) return

        switch (msg.type) {
          case 'call_accept': {
            clearRing()
            patch({ status: 'connecting' })
            const pc = await createPeer()
            await pc.setLocalDescription(await pc.createOffer())
            send('call_signal', { data: { description: pc.localDescription?.toJSON() } })
            break
          }
          case 'call_decline':
            cleanup('Call declined.')
            break
          case 'call_end':
            cleanup(c.status === 'ringing' ? 'Missed call.' : 'Call ended.')
            break
          case 'call_signal':
            await handleSignal(msg.data)
            break
          case 'call_error':
            cleanup(msg.reason ?? 'Call failed.')
            break
        }
      } catch (err) {
        console.error('call handling failed', err)
        send('call_end')
        cleanup('Call failed.')
      }
    })
  }, [setState, patch, cleanup, clearRing, createPeer, handleSignal, send])

  useEffect(() => {
    const bye = () => {
      if (callRef.current.status !== 'idle') send('call_end')
    }
    window.addEventListener('beforeunload', bye)
    return () => {
      window.removeEventListener('beforeunload', bye)
      bye()
      cleanup()
    }
  }, [send, cleanup])

  const startCall = useCallback(
    async (peerId: string, peerName: string, roomId: string) => {
      if (callRef.current.status !== 'idle') return
      try {
        localRef.current = await navigator.mediaDevices.getUserMedia({ audio: true })
      } catch {
        setState({ ...IDLE, notice: 'Microphone access was denied.' })
        return
      }
      setState({ ...IDLE, status: 'calling', callId: crypto.randomUUID(), roomId, peerId, peerName })
      if (!send('call_invite', { media: 'audio' })) {
        cleanup('You are offline.')
        return
      }
      ringTimer.current = window.setTimeout(() => {
        send('call_end')
        cleanup('No answer.')
      }, RING_TIMEOUT_MS)
    },
    [setState, send, cleanup],
  )

  const acceptCall = useCallback(async () => {
    if (callRef.current.status !== 'ringing') return
    clearRing()
    try {
      localRef.current = await navigator.mediaDevices.getUserMedia({ audio: true })
    } catch {
      send('call_decline')
      cleanup('Microphone access was denied.')
      return
    }
    patch({ status: 'connecting' })
    try {
      await createPeer() 
    } catch {
      send('call_end')
      cleanup('Could not start the call.')
      return
    }
    send('call_accept')
  }, [clearRing, send, cleanup, patch, createPeer])

  const declineCall = useCallback(() => {
    send('call_decline')
    cleanup()
  }, [send, cleanup])

  const hangUp = useCallback(() => {
    send('call_end')
    cleanup()
  }, [send, cleanup])

  const toggleMute = useCallback(() => {
    const muted = !callRef.current.muted
    localRef.current?.getAudioTracks().forEach((t) => {
      t.enabled = !muted
    })
    patch({ muted })
  }, [patch])

  const dismissNotice = useCallback(() => {
    if (callRef.current.status === 'idle') patch({ notice: null })
  }, [patch])

  return { call, remoteAudioRef, startCall, acceptCall, declineCall, hangUp, toggleMute, dismissNotice }
}
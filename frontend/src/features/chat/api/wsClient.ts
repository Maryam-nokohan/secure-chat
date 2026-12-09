export type WsIncoming =
  | { type: 'joined'; room_id: string }
  | { type: 'join_denied'; room_id: string }
  | { type: 'message'; id: string; room_id: string; sender_id: string; username: string; ciphertext: string; nonce: string; keys: Record<string, string>; time: string }
  | { type: 'edit'; message_id: string; room_id: string; sender_id: string; username: string; ciphertext: string; nonce: string; keys: Record<string, string>; time: string }
  | { type: 'delete'; message_id: string; room_id: string; sender_id: string; time: string }
  | { type: 'member_joined'; room_id: string; user_id: string; username: string }
  | { type: 'presence'; user_id: string; username: string; online: boolean }
  | { type: 'action_denied'; reason: string }

export type CallType = 'call_invite' | 'call_accept' | 'call_decline' | 'call_end' | 'call_signal'

export interface CallIncoming {
  type: CallType | 'call_ended' | 'call_error'
  call_id: string
  room_id?: string
  from?: string
  username?: string
  media?: string
  reason?: string
  data?: { description?: RTCSessionDescriptionInit; candidate?: RTCIceCandidateInit }
}

export interface CallOutgoing {
  type: CallType
  call_id: string
  room_id: string
  to: string
  media?: 'audio' | 'video'
  data?: unknown
}

export type WsOutgoing =
  | { type: 'join'; room_id: string }
  | { type: 'message'; room_id: string; ciphertext: string; nonce: string; keys: Record<string, string> }
  | { type: 'edit'; room_id: string; message_id: string; ciphertext: string; nonce: string; keys: Record<string, string> }
  | { type: 'delete'; room_id: string; message_id: string }
  | CallOutgoing

type Listener = (msg: WsIncoming) => void
type StatusListener = (status: 'connecting' | 'online' | 'offline') => void
type CallListener = (msg: CallIncoming) => void

const callListeners = new Set<CallListener>()
let activeSocket: ChatSocket | null = null

export function onCallMessage(fn: CallListener): () => void {
  callListeners.add(fn)
  return () => {
    callListeners.delete(fn)
  }
}

export function sendCallMessage(msg: CallOutgoing): boolean {
  return activeSocket?.send(msg) ?? false
}

export class ChatSocket {
  private ws: WebSocket | null = null
  private listeners = new Set<Listener>()
  private statusListeners = new Set<StatusListener>()
  private reconnectAttempts = 0
  private closedByUser = false
  private pendingJoin: string | null = null

  connect(): void {
    this.closedByUser = false
    activeSocket = this
    this.open()
  }

  private open(): void {
    this.emitStatus('connecting')
    const proto = location.protocol === 'https:' ? 'wss://' : 'ws://'
    this.ws = new WebSocket(`${proto}${location.host}/ws`)

    this.ws.onopen = () => {
      this.reconnectAttempts = 0
      this.emitStatus('online')
      if (this.pendingJoin) this.send({ type: 'join', room_id: this.pendingJoin })
    }
    this.ws.onclose = () => {
      this.emitStatus('offline')
      if (!this.closedByUser) this.scheduleReconnect()
    }
    this.ws.onerror = () => {
      this.ws?.close()
    }
    this.ws.onmessage = (event) => {
      try {
        const msg = JSON.parse(event.data) as WsIncoming | CallIncoming
        if (msg.type.startsWith('call_')) {
          callListeners.forEach((fn) => fn(msg as CallIncoming))
          return
        }
        this.listeners.forEach((fn) => fn(msg as WsIncoming))
      } catch {
      }
    }
  }

  private scheduleReconnect(): void {
    this.reconnectAttempts += 1
    const delay = Math.min(1000 * 2 ** this.reconnectAttempts, 15000)
    setTimeout(() => {
      if (!this.closedByUser) this.open()
    }, delay)
  }

  joinRoom(roomId: string): void {
    this.pendingJoin = roomId
    this.send({ type: 'join', room_id: roomId })
  }

  send(msg: WsOutgoing): boolean {
    if (this.ws?.readyState !== WebSocket.OPEN) return false
    this.ws.send(JSON.stringify(msg))
    return true
  }

  onMessage(fn: Listener): () => void {
    this.listeners.add(fn)
    return () => this.listeners.delete(fn)
  }

  onStatus(fn: StatusListener): () => void {
    this.statusListeners.add(fn)
    return () => this.statusListeners.delete(fn)
  }

  private emitStatus(status: 'connecting' | 'online' | 'offline') {
    this.statusListeners.forEach((fn) => fn(status))
  }

  close(): void {
    this.closedByUser = true
    if (activeSocket === this) activeSocket = null
    this.ws?.close()
  }
}
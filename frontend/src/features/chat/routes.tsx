import type { RouteObject } from 'react-router'
import { Outlet } from 'react-router'
import { ChatProvider } from './state/ChatProvider'
import { CallProvider } from './state/CallProvider'
import { CallOverlay } from './components/call/CallOverlay'
import { ChatPage } from './pages/ChatPage'
import { SettingsRoute } from './pages/SettingsRoute'

function ChatLayout() {
  return (
    <ChatProvider>
      <CallProvider>
        <Outlet />
        <CallOverlay />
      </CallProvider>
    </ChatProvider>
  )
}

export const chatRoutes: RouteObject[] = [
  {
    element: <ChatLayout />,
    children: [
      { path: '/chat', element: <ChatPage /> },
      { path: '/settings', element: <SettingsRoute /> },
    ],
  },
]
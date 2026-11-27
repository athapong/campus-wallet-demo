import '@fontsource/ibm-plex-sans-thai/400.css'
import '@fontsource/ibm-plex-sans-thai/600.css'
import './styles/tokens.css'
import './styles/app.css'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router'
import { AppShell } from './components/AppShell'
import { SessionProvider } from './lib/session'
import Bills from './screens/Bills'
import History from './screens/History'
import Home from './screens/Home'
import Scan from './screens/Scan'
import Settings from './screens/Settings'
import TopUp from './screens/TopUp'
import Transfer from './screens/Transfer'

export function AppRoutes() {
  return (
    <Routes>
      <Route element={<AppShell />}>
        <Route index element={<Home />} />
        <Route path="topup" element={<TopUp />} />
        <Route path="transfer" element={<Transfer />} />
        <Route path="scan" element={<Scan />} />
        <Route path="bills" element={<Bills />} />
        <Route path="history" element={<History />} />
        <Route path="settings" element={<Settings />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  )
}

export default function App() {
  return (
    <SessionProvider>
      <BrowserRouter>
        <AppRoutes />
      </BrowserRouter>
    </SessionProvider>
  )
}

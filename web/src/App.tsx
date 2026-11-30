import type { ReactElement } from 'react';
import { Navigate, Route, Routes } from 'react-router';
import { BottomNav, type Tab } from './components/BottomNav.tsx';
import { History } from './screens/History.tsx';
import { Home } from './screens/Home.tsx';
import { Scan } from './screens/Scan.tsx';
import { Settings } from './screens/Settings.tsx';
import { TopUp } from './screens/TopUp.tsx';
import { Transfer } from './screens/Transfer.tsx';

// Every route in the app. The ones with a tab label appear in the bottom navigation, in this order.
const routes: { path: string; element: ReactElement; tab?: string }[] = [
  { path: '/', element: <Home />, tab: 'หน้าหลัก' },
  { path: '/topup', element: <TopUp /> },
  { path: '/transfer', element: <Transfer /> },
  { path: '/scan', element: <Scan />, tab: 'สแกนจ่าย' },
  { path: '/history', element: <History />, tab: 'รายการ' },
  { path: '/settings', element: <Settings />, tab: 'ตั้งค่า' },
];

const tabs: Tab[] = routes.flatMap((r) => (r.tab ? [{ path: r.path, label: r.tab }] : []));

export function App() {
  return (
    <div className="app">
      <header className="app-header">
        <p className="brand">Campus Wallet</p>
        <p className="sandbox">เงินจำลอง ใช้สาธิตเท่านั้น</p>
      </header>
      <main className="screen">
        <Routes>
          {routes.map((r) => (
            <Route key={r.path} path={r.path} element={r.element} />
          ))}
          <Route path="*" element={<Navigate to="/" replace />} />
        </Routes>
      </main>
      <BottomNav tabs={tabs} />
    </div>
  );
}

import { useLocation, useNavigate } from 'react-router';

export type Tab = { path: string; label: string };

export function BottomNav({ tabs }: { tabs: readonly Tab[] }) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  return (
    <nav className="bottom-nav" aria-label="เมนูหลัก">
      {tabs.map((tab) => (
        <button
          key={tab.path}
          type="button"
          aria-current={pathname === tab.path ? 'page' : undefined}
          onClick={() => void navigate(tab.path)}
        >
          {tab.label}
        </button>
      ))}
    </nav>
  );
}

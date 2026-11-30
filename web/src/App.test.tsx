import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App.tsx';
import { renderWithProviders } from './test/render.tsx';

const screenHeading = (name: string) => screen.findByRole('heading', { level: 1, name });

describe('App', () => {
  it('bottom navigation reaches each screen', async () => {
    const user = userEvent.setup();
    renderWithProviders(<App />);
    const nav = screen.getByRole('navigation', { name: 'เมนูหลัก' });
    const tabs = within(nav).getAllByRole('button');
    expect(tabs.map((t) => t.textContent)).toEqual(['หน้าหลัก', 'สแกนจ่าย', 'รายการ', 'ตั้งค่า']);

    for (const name of ['สแกนจ่าย', 'รายการ', 'ตั้งค่า', 'หน้าหลัก']) {
      const tab = within(nav).getByRole('button', { name });
      await user.click(tab);
      expect(await screenHeading(name)).toBeInTheDocument();
      expect(tab).toHaveAttribute('aria-current', 'page');
    }
  });

  it('quick actions open their screens', async () => {
    const user = userEvent.setup();
    renderWithProviders(<App />);
    const nav = screen.getByRole('navigation', { name: 'เมนูหลัก' });

    for (const name of ['เติมเงิน', 'โอนเงิน', 'สแกนจ่าย', 'รายการ']) {
      await user.click(within(screen.getByRole('group', { name: 'ทางลัด' })).getByRole('button', { name }));
      expect(await screenHeading(name)).toBeInTheDocument();
      await user.click(within(nav).getByRole('button', { name: 'หน้าหลัก' }));
      expect(await screenHeading('หน้าหลัก')).toBeInTheDocument();
    }
  });

  it('shows the current user on Settings', async () => {
    window.history.replaceState(null, '', '/?as=stu-002');
    renderWithProviders(<App />, { path: '/settings' });

    expect(await screenHeading('ตั้งค่า')).toBeInTheDocument();
    expect(screen.getByText('stu-002')).toBeInTheDocument();
  });

  it('sends an unknown path to Home', async () => {
    renderWithProviders(<App />, { path: '/nowhere' });

    expect(await screenHeading('หน้าหลัก')).toBeInTheDocument();
  });
});

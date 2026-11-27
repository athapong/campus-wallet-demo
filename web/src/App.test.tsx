import { fireEvent, render, screen, within } from '@testing-library/react'
import { MemoryRouter } from 'react-router'
import { describe, expect, it } from 'vitest'
import { AppRoutes } from './App'
import { SessionProvider } from './lib/session'

function renderAt(path: string) {
  return render(
    <SessionProvider>
      <MemoryRouter initialEntries={[path]}>
        <AppRoutes />
      </MemoryRouter>
    </SessionProvider>,
  )
}

describe('App routes', () => {
  it.each([
    ['/', 'หน้าหลัก'],
    ['/topup', 'เติมเงิน'],
    ['/transfer', 'โอนเงิน'],
    ['/scan', 'สแกนจ่าย'],
    ['/bills', 'จ่ายบิล'],
    ['/history', 'รายการ'],
    ['/settings', 'ตั้งค่า'],
  ])('renders %s with the heading %s inside the shell', (path, title) => {
    renderAt(path)
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe(title)
    expect(screen.getByRole('navigation', { name: 'เมนูหลัก' })).toBeTruthy()
  })

  it('sends an unknown path to หน้าหลัก', () => {
    renderAt('/nope')
    expect(screen.getByRole('heading', { level: 1 }).textContent).toBe('หน้าหลัก')
  })

  it('shows the simulated-funds notice', () => {
    renderAt('/')
    expect(screen.getByText('เงินจำลองเท่านั้น')).toBeTruthy()
  })
})

describe('BottomNav', () => {
  it('lists the four tabs in order', () => {
    renderAt('/')
    const nav = screen.getByRole('navigation', { name: 'เมนูหลัก' })
    expect(within(nav).getAllByRole('link').map((a) => [a.textContent, a.getAttribute('href')])).toEqual([
      ['หน้าหลัก', '/'],
      ['สแกนจ่าย', '/scan'],
      ['รายการ', '/history'],
      ['ตั้งค่า', '/settings'],
    ])
  })

  it('moves between tabs and marks the current one', () => {
    renderAt('/')
    const nav = screen.getByRole('navigation', { name: 'เมนูหลัก' })
    const current = () => within(nav).getAllByRole('link').filter((a) => a.getAttribute('aria-current') === 'page')

    expect(current().map((a) => a.textContent)).toEqual(['หน้าหลัก'])

    for (const tab of ['สแกนจ่าย', 'รายการ', 'ตั้งค่า', 'หน้าหลัก']) {
      fireEvent.click(within(nav).getByRole('link', { name: tab }))
      expect(screen.getByRole('heading', { level: 1 }).textContent).toBe(tab)
      expect(current().map((a) => a.textContent)).toEqual([tab])
    }
  })

  it('marks no tab on a screen outside the bottom nav', () => {
    renderAt('/topup')
    const nav = screen.getByRole('navigation', { name: 'เมนูหลัก' })
    expect(within(nav).queryAllByRole('link').filter((a) => a.getAttribute('aria-current') === 'page')).toEqual([])
  })
})

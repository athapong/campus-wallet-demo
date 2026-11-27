import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import App from './App'

describe('App', () => {
  it('renders the placeholder page', () => {
    render(<App />)

    const heading = screen.getByRole('heading', { name: 'Campus Wallet' })
    expect(heading.tagName).toBe('H1')
    expect(screen.getByText('เงินจำลองเท่านั้น').tagName).toBe('P')
  })
})

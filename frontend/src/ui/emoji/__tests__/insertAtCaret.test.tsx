import { act, fireEvent, render, screen } from '@testing-library/react'
import { useRef, useState } from 'react'
import { describe, expect, it } from 'vitest'
import { insertAtCaret, useInsertAtCaret } from '../insertAtCaret'

describe('insertAtCaret', () => {
  it('inserts at the caret and puts the caret after the insertion', () => {
    expect(insertAtCaret('hello world', 5, 5, '!')).toEqual({ value: 'hello! world', caret: 6 })
  })

  it('replaces the selected text', () => {
    expect(insertAtCaret('hello world', 6, 11, '\u{1F44B}')).toEqual({
      value: 'hello \u{1F44B}',
      caret: 8,
    })
  })

  it('appends when the input has no selection information', () => {
    expect(insertAtCaret('hi', null, null, '\u{1F600}')).toEqual({
      value: 'hi\u{1F600}',
      caret: 4,
    })
  })

  it('clamps out-of-range positions', () => {
    expect(insertAtCaret('ab', 9, 12, 'c')).toEqual({ value: 'abc', caret: 3 })
  })

  it('refuses an insertion past maxLength', () => {
    expect(insertAtCaret('abcd', 4, 4, '\u{1F600}', 5)).toBeNull()
    expect(insertAtCaret('abc', 3, 3, '\u{1F600}', 5)).toEqual({
      value: 'abc\u{1F600}',
      caret: 5,
    })
  })
})

function Harness({ maxLength }: { maxLength?: number }) {
  const [value, setValue] = useState('hello world')
  const ref = useRef<HTMLInputElement>(null)
  const insert = useInsertAtCaret(ref, value, setValue, maxLength)
  return (
    <>
      <input
        ref={ref}
        aria-label='message'
        value={value}
        onChange={e => setValue(e.target.value)}
      />
      <button type='button' onClick={() => insert('\u{1F44B}')}>
        insert
      </button>
    </>
  )
}

describe('useInsertAtCaret', () => {
  it('inserts at the caret, then focuses the input with the caret after the emoji', () => {
    render(<Harness />)
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: 'message' })
    input.focus()
    input.setSelectionRange(5, 5)
    const button = screen.getByRole('button', { name: 'insert' })
    button.focus()
    act(() => {
      fireEvent.click(button)
    })
    expect(input.value).toBe('hello\u{1F44B} world')
    expect(input).toHaveFocus()
    expect(input.selectionStart).toBe(7)
    expect(input.selectionEnd).toBe(7)
  })

  it('leaves the value alone and refocuses the input when the emoji does not fit', () => {
    render(<Harness maxLength={12} />)
    const input = screen.getByRole<HTMLInputElement>('textbox', { name: 'message' })
    input.setSelectionRange(11, 11)
    act(() => {
      fireEvent.click(screen.getByRole('button', { name: 'insert' }))
    })
    expect(input.value).toBe('hello world')
    expect(input).toHaveFocus()
  })
})

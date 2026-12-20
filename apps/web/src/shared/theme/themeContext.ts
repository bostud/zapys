import { createContext, useContext } from 'react'
import type { ResolvedTheme, ThemeChoice } from './theme'

export type ThemeState = {
  /** What the user picked; «system» until they pick light or dark. */
  choice: ThemeChoice
  /** The theme shown now. */
  resolved: ResolvedTheme
  setChoice: (choice: ThemeChoice) => void
}

export const ThemeContext = createContext<ThemeState | null>(null)

export function useTheme(): ThemeState {
  const state = useContext(ThemeContext)
  if (!state) throw new Error('useTheme outside ThemeProvider')
  return state
}

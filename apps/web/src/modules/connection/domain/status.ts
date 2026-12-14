export type ConnectionStatus = 'checking' | 'online' | 'offline'

/**
 * What the indicator says (workspace spec: shown only without a connection).
 * A working or still-checking connection says nothing.
 */
export const statusLabel: Record<ConnectionStatus, string> = {
  checking: '',
  online: '',
  offline: "немає з'єднання",
}

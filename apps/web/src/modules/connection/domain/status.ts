export type ConnectionStatus = 'checking' | 'online' | 'offline'

export const statusLabel: Record<ConnectionStatus, string> = {
  checking: 'перевірка з’єднання…',
  online: "з'єднано",
  offline: "немає з'єднання",
}

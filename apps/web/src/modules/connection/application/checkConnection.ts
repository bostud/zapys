import type { ConnectionStatus } from '../domain/status'
import type { HealthApi } from './ports'

export async function checkConnection(api: HealthApi): Promise<ConnectionStatus> {
  return (await api.isAlive()) ? 'online' : 'offline'
}

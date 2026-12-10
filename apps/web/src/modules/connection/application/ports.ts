// Outbound port: how the connection module learns whether the API is alive.
export interface HealthApi {
  isAlive(): Promise<boolean>
}

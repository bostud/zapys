import type { User } from '../domain/user'

// Outbound port: the auth module's view of the API.
export interface AuthApi {
  /** The current user, or null without a valid session. Throws NetworkError offline. */
  me(): Promise<User | null>
  logout(): Promise<void>
}

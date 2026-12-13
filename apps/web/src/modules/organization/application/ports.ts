import type {
  CreateOrganizationInput,
  Organization,
  UpdateOrganizationInput,
} from '../domain/organization'

export interface OrganizationApi {
  /** The user's organization, or null if not created yet. */
  get(): Promise<Organization | null>
  create(input: CreateOrganizationInput): Promise<Organization>
  update(input: UpdateOrganizationInput): Promise<Organization>
}

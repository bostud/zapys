import type { Person, PersonCard, PersonInput, PersonRow } from '../domain/person'

export type PeopleQuery = { q?: string; archived?: boolean; cursor?: string | null }
export type PeoplePage = { items: PersonRow[]; nextCursor: string | null }

export interface PeopleApi {
  list(query: PeopleQuery): Promise<PeoplePage>
  get(id: string): Promise<PersonCard>
  create(input: PersonInput): Promise<Person>
  update(id: string, input: Partial<PersonInput>): Promise<Person>
  archive(id: string): Promise<Person>
  restore(id: string): Promise<Person>
}

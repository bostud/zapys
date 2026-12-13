import type { Sale, SaleInput, SalesList } from '../domain/sale'

export type SalesQuery = {
  /** Period kind and any date inside it (YYYY-MM-DD). */
  period?: string
  date?: string
  personId?: string
}

export interface SalesApi {
  list(query: SalesQuery): Promise<SalesList>
  get(id: string): Promise<Sale>
  create(input: SaleInput): Promise<Sale>
  cancel(id: string): Promise<Sale>
}

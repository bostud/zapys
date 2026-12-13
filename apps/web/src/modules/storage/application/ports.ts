import type {
  Item,
  ItemInput,
  ItemRow,
  Movement,
  ReceiptInput,
  StockFilter,
  Totals,
  WriteOffInput,
} from '../domain/item'

export type StorageQuery = {
  q?: string
  filter?: StockFilter
  /** Sales period: kind and any date inside it (YYYY-MM-DD). */
  period?: string
  date?: string
}

export type StoragePage = {
  items: ItemRow[]
  totals: Totals
  period: { period: string; from: string; to: string }
}

export interface StorageApi {
  list(query: StorageQuery): Promise<StoragePage>
  get(id: string): Promise<Item>
  create(input: ItemInput): Promise<Item>
  update(id: string, input: Partial<ItemInput>): Promise<Item>
  receive(id: string, input: ReceiptInput): Promise<Item>
  writeOff(id: string, input: WriteOffInput): Promise<Item>
  setArchived(id: string, archived: boolean): Promise<Item>
  movements(id: string): Promise<Movement[]>
}

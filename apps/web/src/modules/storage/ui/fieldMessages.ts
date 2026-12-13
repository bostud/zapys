/** User-facing messages for the API's storage field error codes. */
export function storageFieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  switch (field) {
    case 'name':
      return code === 'too_long' ? 'Назва довша за 100 символів' : 'Вкажіть назву'
    case 'unit':
      return 'Одиниця до 10 символів, наприклад шт, мл, г'
    case 'buyPrice':
    case 'sellPrice':
    case 'unitCost':
    case 'totalCost':
      return 'Вкажіть суму, наприклад 120 або 120,50'
    case 'quantity':
      return code === 'read_only'
        ? 'Кількість змінюється надходженням або списанням'
        : 'Вкажіть ціле число, більше за нуль'
    case 'reason':
      return 'Виберіть причину'
    case 'comment':
      return code === 'too_long' ? 'Коментар до 500 символів' : 'Опишіть причину'
  }
  return 'Некоректне значення'
}

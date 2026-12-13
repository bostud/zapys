/** User-facing messages for the API's organization field error codes. */
export const fieldMessages: Record<string, Record<string, string>> = {
  name: { required: 'Вкажіть назву', too_long: 'Назва довша за 100 символів' },
  currency: {
    unsupported: 'Оберіть валюту зі списку',
    immutable: 'Валюту не можна змінити',
  },
  timezone: { invalid: 'Оберіть часовий пояс зі списку' },
}

export function fieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  return fieldMessages[field]?.[code] ?? 'Некоректне значення'
}

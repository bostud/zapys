/** User-facing messages for the API's service field error codes. */
export function serviceFieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  if (field === 'name') {
    if (code === 'taken') return 'Послуга з такою назвою вже є'
    return code === 'too_long' ? 'Назва довша за 100 символів' : 'Вкажіть назву'
  }
  if (field === 'price') return 'Вкажіть суму, наприклад 600 або 600,50'
  if (field === 'durationMinutes') return 'Тривалість від 5 хв до 12 год, кратно 5 хв'
  return 'Некоректне значення'
}

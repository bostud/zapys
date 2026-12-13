/** User-facing messages for the calendar's field error codes. */
export function recordFieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  switch (field) {
    case 'personId':
      return code === 'required' ? 'Виберіть людину' : 'Людина в архіві або не існує'
    case 'serviceId':
      return code === 'required' ? 'Виберіть послугу' : 'Послуга неактивна або не існує'
    case 'startsAt':
      return 'Вкажіть дату й час'
    case 'durationMinutes':
      return 'Тривалість від 5 хв до 12 год, кратно 5 хв'
    case 'price':
      return 'Вкажіть суму, наприклад 600 або 600,50'
    case 'note':
      return 'Нотатка довша за 500 символів'
    default:
      return 'Некоректне значення'
  }
}

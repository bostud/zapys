/** User-facing messages for the API's people field error codes. */
export function personFieldMessage(field: string, code: string | undefined): string | undefined {
  if (!code) return undefined
  if (field === 'fullName')
    return code === 'too_long' ? "Ім'я довше за 200 символів" : "Вкажіть ім'я"
  if (field === 'phone') return 'Некоректний номер телефону'
  if (field === 'socialLinks') return 'Не більше 10 посилань'
  if (field.startsWith('socialLinks.'))
    return code === 'too_long'
      ? 'Задовге посилання'
      : 'Некоректне посилання (потрібен http:// або https://)'
  if (field === 'referredById')
    return code === 'self' ? 'Людина не може прийти від самої себе' : 'Такої людини немає'
  return 'Некоректне значення'
}

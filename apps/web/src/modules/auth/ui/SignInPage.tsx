import { signInUrl } from '../application/signInUrl'

const errorMessages: Record<string, string> = {
  cancelled: 'Вхід скасовано. Спробуйте ще раз, коли будете готові.',
  email_unverified:
    'Email цього Google-акаунта не підтверджено. Підтвердьте його в Google і спробуйте знову.',
  failed: 'Не вдалося увійти. Спробуйте ще раз.',
}

type Props = {
  /** Portal path to return to after sign-in. */
  returnTo: string
  /** Error code from the API's redirect (?error=…), if any. */
  error: string | null
}

export function SignInPage({ returnTo, error }: Props) {
  const message = error ? (errorMessages[error] ?? errorMessages.failed) : null
  return (
    <section className="sign-in">
      <h2>Вхід</h2>
      <p>Увійдіть, щоб працювати з порталом.</p>
      {message && (
        <p role="alert" className="sign-in__error">
          {message}
        </p>
      )}
      {/* A plain link: sign-in is a full-page redirect through the API. */}
      <a className="sign-in__google" href={signInUrl(returnTo)}>
        Увійти через Google
      </a>
    </section>
  )
}

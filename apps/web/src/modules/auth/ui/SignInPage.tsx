import { Link } from 'react-router'
import { servicePath } from '../../../shared/routes'
import { markLoginPending } from '../../analytics/ui/loginMarker'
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
  /** A session exists (or may exist): lead into the workspace instead of signing in. */
  signedIn?: boolean
}

const steps: [string, string][] = [
  [
    'Увійдіть через Google',
    'Окремої реєстрації немає: обліковий запис створюється під час першого входу.',
  ],
  [
    'Створіть організацію',
    'Потрібні лише назва, часовий пояс і валюта — їх можна змінити пізніше в налаштуваннях.',
  ],
  [
    'Додайте послуги',
    'Для кожної послуги — назва, ціна і тривалість; вони підставляються в записи.',
  ],
  [
    'Запишіть людей у календар',
    'Натисніть на вільний час, виберіть людину й послугу — і запис готовий.',
  ],
]

/**
 * The service page (service-landing spec): what Zapys is, the main button and
 * how to start, step by step. It is the portal root "/" for everyone and what a
 * guest sees on any workspace address.
 */
export function SignInPage({ returnTo, error, signedIn = false }: Props) {
  const message = error ? (errorMessages[error] ?? errorMessages.failed) : null
  return (
    <div className="landing">
      <section className="sign-in">
        <h2>Zapys</h2>
        <p className="sign-in__lead">
          Календар записів, клієнти, послуги, склад і продажі — в одному місці. Для майстрів і
          невеликих студій.
        </p>
        {message && (
          <p role="alert" className="sign-in__error">
            {message}
          </p>
        )}
        {signedIn ? (
          <Link className="sign-in__google" to={servicePath()}>
            Відкрити Zapys
          </Link>
        ) : (
          // A plain link: sign-in is a full-page redirect through the API.
          <a className="sign-in__google" href={signInUrl(returnTo)} onClick={markLoginPending}>
            Увійти через Google
          </a>
        )}
      </section>
      <section className="landing__start" aria-labelledby="landing-start">
        <h3 id="landing-start">Як почати</h3>
        <ol className="steps">
          {steps.map(([title, text]) => (
            <li key={title} className="steps__item">
              <h4>{title}</h4>
              <p>{text}</p>
            </li>
          ))}
        </ol>
      </section>
    </div>
  )
}

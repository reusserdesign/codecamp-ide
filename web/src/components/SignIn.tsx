import { useEffect, useState } from 'react'
import {
  authCheck,
  getOidcConfig,
  login,
  OIDC_LOGIN_URL,
  register,
  setPassword,
  setToken,
  type User,
} from '../lib/api'

type Step = 'email' | 'password' | 'setPassword' | 'register'

const EMAIL_KEY = 'cc.email'

/**
 * Email-first sign-in flow:
 *   email → known account w/ password  → password prompt
 *         → known account w/o password → create-a-password step
 *         → unknown email              → registration (username + password)
 */
export function SignIn({ onSignIn }: { onSignIn: (u: User) => void }) {
  const [step, setStep] = useState<Step>('email')
  const [email, setEmail] = useState(
    () => localStorage.getItem(EMAIL_KEY) || '',
  )
  const [knownUsername, setKnownUsername] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPasswordValue] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [oidc, setOidc] = useState(false)
  const [oidcName, setOidcName] = useState('SSO')
  const [forgot, setForgot] = useState(false)

  useEffect(() => {
    getOidcConfig().then((c) => {
      setOidc(c.enabled)
      if (c.providerName) setOidcName(c.providerName)
    })
  }, [])

  const run = async (fn: () => Promise<void>) => {
    setErr(null)
    setBusy(true)
    try {
      await fn()
    } catch (e) {
      console.error(e)
      setErr(e instanceof Error ? e.message : 'Something went wrong.')
    } finally {
      setBusy(false)
    }
  }

  const finish = (session: { user: User; token: string }) => {
    setToken(session.token)
    onSignIn(session.user)
  }

  const submitEmail = (e: React.FormEvent) => {
    e.preventDefault()
    run(async () => {
      const check = await authCheck(email.trim())
      if (!check.exists) {
        setStep('register')
      } else if (check.hasPassword) {
        setKnownUsername(check.username)
        setStep('password')
      } else {
        setKnownUsername(check.username)
        setStep('setPassword')
      }
      setPasswordValue('')
    })
  }

  const submitPassword = (e: React.FormEvent) => {
    e.preventDefault()
    run(async () => finish(await login(email.trim(), password)))
  }

  const submitSetPassword = (e: React.FormEvent) => {
    e.preventDefault()
    run(async () => finish(await setPassword(email.trim(), password)))
  }

  const submitRegister = (e: React.FormEvent) => {
    e.preventDefault()
    run(async () =>
      finish(await register(email.trim(), username.trim(), password)),
    )
  }

  const backToEmail = () => {
    setStep('email')
    setErr(null)
    setPasswordValue('')
    setForgot(false)
  }

  const input =
    'w-full bg-white border border-[#1f4063]/30 px-3 py-2 rounded outline-none focus:border-[#1f4063] text-[#1f4063] placeholder:text-[#1f4063]/40 text-sm'
  const button =
    'w-full bg-[#1f4063] disabled:bg-[#1f4063]/40 text-white font-medium px-3 py-2 rounded'

  return (
    <div className="h-full flex items-center justify-center bg-[#f5f5f5] text-[#1f4063]">
      <div className="w-80 flex flex-col items-center gap-4">
        <img
          src="/code-camp-logo.svg"
          alt="Code Camp"
          className="w-48 h-auto"
        />

        {step === 'email' && (
          <form onSubmit={submitEmail} className="w-full flex flex-col gap-4">
            <p className="text-sm text-[#1f4063]/70 text-center">
              Enter your email to sign in or create an account. Your email
              stays private and just keeps your work safe.
            </p>
            <label className="w-full flex flex-col gap-1 text-xs">
              <span className="text-[#1f4063]/70">Email (private)</span>
              <input
                type="email"
                required
                autoFocus
                placeholder="you@example.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                className={input}
              />
            </label>
            <button
              type="submit"
              disabled={busy || !email.includes('@')}
              className={button}
            >
              {busy ? 'Checking…' : 'Continue'}
            </button>
          </form>
        )}

        {oidc && step === 'email' && (
          <>
            <div className="w-full flex items-center gap-2 text-[11px] text-[#1f4063]/40">
              <span className="flex-1 h-px bg-[#1f4063]/20" />
              or
              <span className="flex-1 h-px bg-[#1f4063]/20" />
            </div>
            <a
              href={OIDC_LOGIN_URL}
              className={button + ' text-center no-underline'}
            >
              Sign in with {oidcName}
            </a>
          </>
        )}

        {step === 'password' && (
          <form
            onSubmit={submitPassword}
            className="w-full flex flex-col gap-4"
          >
            <p className="text-sm text-[#1f4063]/70 text-center">
              Welcome back{knownUsername ? `, ${knownUsername}` : ''}! Enter
              your password.
            </p>
            <label className="w-full flex flex-col gap-1 text-xs">
              <span className="text-[#1f4063]/70">Password</span>
              <input
                type="password"
                required
                autoFocus
                value={password}
                onChange={(e) => setPasswordValue(e.target.value)}
                className={input}
              />
            </label>
            <button
              type="submit"
              disabled={busy || password.length === 0}
              className={button}
            >
              {busy ? 'Signing in…' : 'Sign in'}
            </button>
            {forgot ? (
              <p className="text-xs text-[#1f4063]/70 text-center bg-[#1f4063]/5 rounded p-2">
                Ask your instructor to reset your password. Once they do, come
                back here and you&apos;ll get to pick a new one.
              </p>
            ) : (
              <button
                type="button"
                onClick={() => setForgot(true)}
                className="text-xs text-[#1f4063]/60 underline self-center"
              >
                Forgot your password?
              </button>
            )}
          </form>
        )}

        {step === 'setPassword' && (
          <form
            onSubmit={submitSetPassword}
            className="w-full flex flex-col gap-4"
          >
            <p className="text-sm text-[#1f4063]/70 text-center">
              {knownUsername ? `Hi ${knownUsername}! ` : ''}Create a password
              to protect your account.
            </p>
            <label className="w-full flex flex-col gap-1 text-xs">
              <span className="text-[#1f4063]/70">New password</span>
              <input
                type="password"
                required
                autoFocus
                minLength={4}
                value={password}
                onChange={(e) => setPasswordValue(e.target.value)}
                className={input}
              />
            </label>
            <button
              type="submit"
              disabled={busy || password.length < 4}
              className={button}
            >
              {busy ? 'Saving…' : 'Set password & sign in'}
            </button>
          </form>
        )}

        {step === 'register' && (
          <form
            onSubmit={submitRegister}
            className="w-full flex flex-col gap-4"
          >
            <p className="text-sm text-[#1f4063]/70 text-center">
              New here! Pick a username — that&apos;s what other campers will
              see — and a password.
            </p>
            <label className="w-full flex flex-col gap-1 text-xs">
              <span className="text-[#1f4063]/70">Username</span>
              <input
                type="text"
                required
                autoFocus
                maxLength={24}
                placeholder="space-cat42"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className={input}
              />
            </label>
            <label className="w-full flex flex-col gap-1 text-xs">
              <span className="text-[#1f4063]/70">Password</span>
              <input
                type="password"
                required
                minLength={4}
                value={password}
                onChange={(e) => setPasswordValue(e.target.value)}
                className={input}
              />
            </label>
            <button
              type="submit"
              disabled={
                busy || username.trim().length === 0 || password.length < 4
              }
              className={button}
            >
              {busy ? 'Creating account…' : 'Create account'}
            </button>
          </form>
        )}

        {step !== 'email' && (
          <button
            onClick={backToEmail}
            className="text-xs text-[#1f4063]/60 underline"
          >
            ← use a different email
          </button>
        )}
        {err && <p className="text-xs text-red-600">{err}</p>}
      </div>
    </div>
  )
}

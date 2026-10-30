import { Link } from 'react-router'
import { paths } from '@/shared/routes'
import { buttonClass } from '@/shared/ui'
import './landing.css'

const commands = [
  {
    name: 'seniorkit init',
    text: 'Detects your stack and writes a lean CLAUDE.md, AGENTS.md, and .claude/ setup, through a diff you approve.',
  },
  {
    name: 'seniorkit update',
    text: 'Keeps that setup in step with your project as it changes, without touching your own rules.',
  },
  {
    name: 'seniorkit audit',
    text: 'Scores security, AI setup, and quality, and tells you what to fix first.',
  },
]

export function LandingPage() {
  return (
    <main id="main" className="sk-landing">
      <title>SeniorKit: secure, senior-level code from your AI assistant</title>
      <section className="sk-landing__hero" aria-labelledby="hero-title">
        <h1 id="hero-title">Senior-level, secure code from your AI coding assistant</h1>
        <p className="sk-landing__lead">
          SeniorKit gives Claude Code and Codex rules that fit your stack, hooks that block secrets and failing tests, and an audit that
          shows where you stand.
        </p>
        <div className="sk-landing__cta">
          <Link className={buttonClass('primary')} to={paths.quickStart}>
            Get started
          </Link>
          <Link className={buttonClass('secondary')} to={paths.login}>
            Sign in to the dashboard
          </Link>
        </div>
      </section>
      <section aria-labelledby="commands-title">
        <h2 id="commands-title">Three commands</h2>
        <ul className="sk-landing__grid">
          {commands.map((c) => (
            <li key={c.name} className="sk-card">
              <h3>
                <code>{c.name}</code>
              </h3>
              <p>{c.text}</p>
            </li>
          ))}
        </ul>
      </section>
      <section aria-labelledby="privacy-title" className="sk-landing__privacy">
        <h2 id="privacy-title">Your code stays on your machine</h2>
        <p>
          SeniorKit runs locally. The dashboard is optional: <code>seniorkit audit --upload</code> sends scores, check IDs, file paths, and
          line numbers, never source code, and shows you the exact payload before anything leaves.
        </p>
      </section>
    </main>
  )
}

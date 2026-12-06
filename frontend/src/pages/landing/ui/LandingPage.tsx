import { useState } from 'react'
import { Link } from 'react-router'
import { paths, repo } from '@/shared/routes'
import { ArrowIcon, buttonClass, CopyButton } from '@/shared/ui'
import './landing.css'

const installs = {
  unix: {
    label: 'macOS / Linux',
    command: `curl -fsSL https://burhon97.github.io/seniorkit/install.sh | sh
seniorkit setup`,
  },
  windows: {
    label: 'Windows',
    command: `irm https://burhon97.github.io/seniorkit/install.ps1 | iex
seniorkit setup`,
  },
} as const

type System = keyof typeof installs

function detectSystem(): System {
  return typeof navigator !== 'undefined' && /Win/i.test(navigator.userAgent) ? 'windows' : 'unix'
}

const steps = [
  {
    title: 'Install the CLI',
    text: 'One command on macOS, Linux, or Windows, or go install anywhere. Free, open source, no account.',
  },
  {
    title: 'Add it to your AI',
    text: 'seniorkit setup adds SeniorKit to Claude Code and Codex, whichever you have.',
  },
  {
    title: 'Run init in your project',
    text: '/seniorkit:init in Claude Code, $seniorkit-init in Codex. You approve every change before it is written.',
  },
]

const commands = [
  { name: '/seniorkit:init', text: 'Detects your stack and writes rules, a senior agent team, and hooks that block secrets and failing checks.' },
  { name: '/seniorkit:plan', text: 'Turns what you want to build into phases and tasks.' },
  { name: '/seniorkit:build', text: 'Builds a task with the right agents, then reviews and tests it.' },
  { name: '/seniorkit:audit', text: 'Scores security, AI setup, and quality from 0 to 100, with what to fix first.' },
  { name: '/seniorkit:optimize', text: 'Makes the project faster and smaller, and measures each gain.' },
  { name: '/seniorkit:deploy', text: 'Puts the app online with separate preview and production.' },
]

export function LandingPage() {
  const [system, setSystem] = useState<System>(detectSystem)
  const install = installs[system].command
  return (
    <main id="main" className="sk-landing">
      <title>SeniorKit: senior-level, secure code from Claude Code and Codex</title>

      <section className="sk-hero" aria-labelledby="hero-title">
        <h1 id="hero-title">Senior-level, secure code from your AI assistant.</h1>
        <p className="sk-hero__lead">
          SeniorKit gives Claude Code and Codex rules for your stack, a team of senior agents, and hooks that block secrets and failing
          tests before they reach your repo.
        </p>
        <div className="sk-hero__systems" role="group" aria-label="Your system">
          {(Object.keys(installs) as System[]).map((key) => (
            <button
              key={key}
              type="button"
              className="sk-hero__system"
              aria-pressed={system === key}
              onClick={() => {
                setSystem(key)
              }}
            >
              {installs[key].label}
            </button>
          ))}
        </div>
        <div className="sk-hero__install">
          <pre tabIndex={0} aria-label={`Install commands for ${installs[system].label}`}>
            <code>{install}</code>
          </pre>
          <CopyButton text={install} label="Copy" />
        </div>
        <div className="sk-hero__actions">
          <Link className={buttonClass('primary')} to={paths.doc('quick-start')}>
            Get started
            <ArrowIcon className="sk-icon" />
          </Link>
          <a className={buttonClass('secondary')} href={repo.url} rel="noopener noreferrer" target="_blank">
            View on GitHub
          </a>
        </div>
      </section>

      <section className="sk-section" aria-labelledby="steps-title">
        <h2 id="steps-title">Set up in three steps</h2>
        <ol className="sk-steps">
          {steps.map((s) => (
            <li key={s.title}>
              <h3>{s.title}</h3>
              <p>{s.text}</p>
            </li>
          ))}
        </ol>
      </section>

      <section className="sk-section" aria-labelledby="commands-title">
        <div className="sk-section__head">
          <h2 id="commands-title">Ask for what you need</h2>
          <Link className="sk-more" to={paths.doc('ai-commands')}>
            All commands
            <ArrowIcon className="sk-icon" />
          </Link>
        </div>
        <dl className="sk-commands">
          {commands.map((c) => (
            <div key={c.name} className="sk-commands__row">
              <dt>
                <code>{c.name}</code>
              </dt>
              <dd>{c.text}</dd>
            </div>
          ))}
        </dl>
      </section>

      <section className="sk-section sk-local" aria-labelledby="local-title">
        <h2 id="local-title">Your code stays on your machine.</h2>
        <p>
          SeniorKit runs locally. No account, no server, no upload. It shows you every change as a diff and writes only what you approve.
        </p>
      </section>
    </main>
  )
}

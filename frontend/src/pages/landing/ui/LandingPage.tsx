import { Link } from 'react-router'
import { paths, repo } from '@/shared/routes'
import { buttonClass, CopyButton } from '@/shared/ui'
import './landing.css'

const install = `brew install burhon97/tap/seniorkit
seniorkit setup`

const steps = [
  {
    title: 'Install',
    text: 'Install the seniorkit CLI with Homebrew or go install. It is free and open source, and needs no account.',
  },
  {
    title: 'Add it to your AI',
    text: 'seniorkit setup adds SeniorKit to Claude Code and Codex, whichever you have installed.',
  },
  {
    title: 'Use it from the chat',
    text: 'Run /seniorkit:init in Claude Code or $seniorkit-init in Codex. SeniorKit shows every change and asks before writing.',
  },
]

const commands = [
  { name: '/seniorkit:init', text: 'Detects your stack and writes rules, a senior agent team, and hooks that block secrets and failing checks.' },
  { name: '/seniorkit:plan', text: 'Turns what you want to build into phases and tasks the agent team can pick up.' },
  { name: '/seniorkit:build', text: 'Builds a task with the right agents, then reviews, tests, and checks it.' },
  { name: '/seniorkit:audit', text: 'Scores security, AI setup, and quality from 0 to 100, and lists what to fix first.' },
  { name: '/seniorkit:optimize', text: 'Makes the project faster, smaller, and cheaper to run, and proves each gain.' },
  { name: '/seniorkit:deploy', text: 'Puts the app online with reproducible builds and separate preview and production.' },
]

export function LandingPage() {
  return (
    <main id="main" className="sk-landing">
      <title>SeniorKit: secure, senior-level code from your AI assistant</title>
      <section className="sk-landing__hero" aria-labelledby="hero-title">
        <h1 id="hero-title">Senior-level, secure code from your AI coding assistant</h1>
        <p className="sk-landing__lead">
          SeniorKit gives Claude Code and Codex rules that fit your stack, a team of senior agents, hooks that block secrets and failing
          tests, and an audit that shows where you stand. Free, open source, and no sign-up.
        </p>
        <div className="sk-landing__install">
          <pre tabIndex={0}>
            <code>{install}</code>
          </pre>
          <CopyButton text={install} label="Copy" />
        </div>
        <div className="sk-landing__cta">
          <Link className={buttonClass('primary')} to={paths.doc('quick-start')}>
            Read the quick start
          </Link>
          <a className={buttonClass('secondary')} href={repo.url} rel="noopener noreferrer" target="_blank">
            View on GitHub
          </a>
        </div>
      </section>

      <section aria-labelledby="steps-title">
        <h2 id="steps-title">Three steps</h2>
        <ol className="sk-landing__grid sk-landing__steps">
          {steps.map((s) => (
            <li key={s.title} className="sk-card">
              <h3>{s.title}</h3>
              <p>{s.text}</p>
            </li>
          ))}
        </ol>
      </section>

      <section aria-labelledby="commands-title">
        <h2 id="commands-title">What you can ask for</h2>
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
        <p>
          <Link to={paths.doc('ai-commands')}>See every command</Link>, or the <Link to={paths.doc('commands')}>CLI reference</Link>.
        </p>
      </section>

      <section aria-labelledby="privacy-title" className="sk-landing__privacy">
        <h2 id="privacy-title">Your code stays on your machine</h2>
        <p>
          SeniorKit runs locally. There is no account, no server, and no upload: your code and audit reports never leave your computer.
        </p>
      </section>
    </main>
  )
}

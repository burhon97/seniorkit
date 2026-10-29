import js from '@eslint/js'
import boundaries from 'eslint-plugin-boundaries'
import reactHooks from 'eslint-plugin-react-hooks'
import reactRefresh from 'eslint-plugin-react-refresh'
import globals from 'globals'
import tseslint from 'typescript-eslint'

// FSD layers from highest to lowest. A layer may import only from layers after it.
// Same-layer cross-slice imports and public-API sidesteps are checked by steiger.
const layers = ['app', 'pages', 'widgets', 'features', 'entities', 'shared']

export default tseslint.config(
  { ignores: ['dist', 'coverage', 'eslint-fixtures'] },
  {
    files: ['**/*.{ts,tsx}'],
    extends: [js.configs.recommended, ...tseslint.configs.strictTypeChecked],
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
    plugins: { 'react-hooks': reactHooks, 'react-refresh': reactRefresh },
    rules: {
      ...reactHooks.configs.recommended.rules,
      'react-refresh/only-export-components': ['warn', { allowConstantExport: true }],
    },
  },
  {
    // Tool config files: type-aware rules add noise (their plugin types pull in
    // transitive packages that pnpm does not hoist).
    files: ['*.config.{ts,js}'],
    extends: [tseslint.configs.disableTypeChecked],
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    plugins: { boundaries },
    settings: {
      'import/resolver': { typescript: { project: './tsconfig.app.json' } },
      'boundaries/elements': layers.map((layer) => ({
        type: layer,
        pattern: layer === 'app' || layer === 'shared' ? `src/${layer}` : `src/${layer}/*`,
      })),
    },
    rules: {
      'boundaries/dependencies': [
        'error',
        {
          default: 'disallow',
          policies: layers.map((layer, i) => ({
            from: { element: { type: layer } },
            allow: { to: { element: { types: { anyOf: layers.slice(i) } } } },
          })),
        },
      ],
    },
  },
)

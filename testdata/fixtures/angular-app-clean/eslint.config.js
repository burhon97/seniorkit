// @ts-check
import eslint from '@eslint/js'
import tseslint from 'typescript-eslint'
import angular from 'angular-eslint'

export default tseslint.config(
  { files: ['**/*.ts'], extends: [eslint.configs.recommended, ...tseslint.configs.strict, ...angular.configs.tsRecommended], processor: angular.processInlineTemplates },
  { files: ['**/*.html'], extends: [...angular.configs.templateRecommended, ...angular.configs.templateAccessibility] },
)

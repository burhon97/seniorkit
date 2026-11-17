import { Component, computed, inject, input } from '@angular/core'
import { DomSanitizer } from '@angular/platform-browser'

@Component({ selector: 'app-bio', template: `<div [innerHTML]="html()"></div>` })
export class Bio {
  private readonly sanitizer = inject(DomSanitizer)
  readonly bio = input.required<string>()
  readonly html = computed(() => this.sanitizer.bypassSecurityTrustHtml(this.bio()))
}

package generate

import (
	"testing"

	"github.com/burhon97/senior-kit/cli/internal/pack"
)

func TestStackLabelNamesDetectedFrameworks(t *testing.T) {
	packs, err := pack.LoadAll(pack.Embedded())
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		id     string
		facets map[string][]string
		want   string
	}{
		{"typescript", map[string][]string{"framework": {"react", "vite"}}, "TypeScript (React, Vite)"},
		{"typescript", map[string][]string{"framework": {"express"}}, "TypeScript (Express)"},
		{"typescript", map[string][]string{"framework": {"next", "react"}}, "TypeScript (Next.js, React)"},
		{"typescript", map[string][]string{"framework": {"nuxt", "vue"}}, "TypeScript (Nuxt, Vue)"},
		{"typescript", map[string][]string{"framework": {"angular"}}, "TypeScript (Angular)"},
		{"typescript", map[string][]string{"framework": {"svelte", "sveltekit", "vite"}}, "TypeScript (Svelte, SvelteKit, Vite)"},
		{"typescript", map[string][]string{"framework": {"nestjs"}}, "TypeScript (NestJS)"},
		{"typescript", nil, "TypeScript"},
		{"php", map[string][]string{"framework": {"laravel"}}, "PHP (Laravel)"},
		{"kotlin", map[string][]string{"framework": {"android", "kmp"}}, "Kotlin (Android, Kotlin Multiplatform)"},
		{"kotlin", map[string][]string{"framework": {"spring-boot"}}, "Kotlin (Spring Boot)"},
		{"swift", map[string][]string{"framework": {"apple-app", "vapor"}}, "Swift (Apple app, Vapor)"},
		{"dart", map[string][]string{"framework": {"flutter"}}, "Dart (Flutter)"},
		{"dart", map[string][]string{"framework": {"dart_frog"}}, "Dart (Dart Frog)"},
		{"php", map[string][]string{"framework": {"wordpress", "react"}}, "PHP (WordPress)"},
		// Another pack's frameworks in a monorepo's union never leak in.
		{"python", map[string][]string{"framework": {"react", "fastapi"}}, "Python (FastAPI)"},
		{"go", map[string][]string{"router": {"chi"}}, "Go (chi)"},
		{"go", nil, "Go"},
		{"java", map[string][]string{"framework": {"spring-boot", "fastapi"}}, "Java (Spring Boot)"},
		{"java", nil, "Java"},
		{"cpp", map[string][]string{"framework": {"qt"}}, "C++ (Qt)"},
		{"cpp", nil, "C++"},
		{"csharp", map[string][]string{"framework": {"aspnetcore", "blazor"}}, "C# (ASP.NET Core, Blazor)"},
		{"csharp", nil, "C#"},
		{"rust", map[string][]string{"framework": {"axum", "tauri"}}, "Rust (axum, Tauri)"},
		{"rust", nil, "Rust"},
	}
	for _, tt := range tests {
		if got := stackLabel(packs, tt.id, tt.facets); got != tt.want {
			t.Errorf("stackLabel(%s, %v) = %q, want %q", tt.id, tt.facets, got, tt.want)
		}
	}
}

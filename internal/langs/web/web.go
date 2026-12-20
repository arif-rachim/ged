// Package web is ged's support for the languages around a web project:
// JSON, CSS/SCSS, HTML, YAML and Markdown (their language servers and
// Prettier), and Tailwind CSS.
package web

import (
	"github.com/arif-rachim/ged/internal/lang"
	"github.com/arif-rachim/ged/internal/langs/kit"
	"github.com/arif-rachim/ged/internal/lsp"
)

// Support is the web languages' entry in internal/langs.
var Support = &kit.Support{
	Name:  "Web",
	Langs: []*lang.Language{lang.JSON, lang.JSONC, lang.CSS, lang.SCSS, lang.HTML, lang.YAML, lang.Markdown},
	Servers: []*lsp.Spec{
		{
			Name:            "json",
			Title:           "JSON",
			Short:           "JSON",
			Commands:        [][]string{{"vscode-json-language-server", "--stdio"}},
			RootMarkers:     []string{".git"},
			FileDirFallback: true,
			Install:         "npm i -g vscode-langservers-extracted",
			Packages:        lsp.Packages{Npm: []string{"vscode-langservers-extracted"}},
			InitOptions:     map[string]any{"provideFormatter": true},
			Settings:        map[string]any{"json": map[string]any{"validate": map[string]any{"enable": true}}},
		},
		{
			Name:            "css",
			Title:           "CSS",
			Short:           "CSS/SCSS",
			Commands:        [][]string{{"vscode-css-language-server", "--stdio"}},
			RootMarkers:     []string{".git"},
			FileDirFallback: true,
			Install:         "npm i -g vscode-langservers-extracted",
			Packages:        lsp.Packages{Npm: []string{"vscode-langservers-extracted"}},
			SharedDir:       "json",
			InitOptions:     map[string]any{"provideFormatter": true},
			Settings: map[string]any{
				"css":  map[string]any{"validate": true},
				"scss": map[string]any{"validate": true},
			},
		},
		{
			Name:            "html",
			Title:           "HTML",
			Short:           "HTML",
			Commands:        [][]string{{"vscode-html-language-server", "--stdio"}},
			RootMarkers:     []string{".git"},
			FileDirFallback: true,
			Install:         "npm i -g vscode-langservers-extracted",
			Packages:        lsp.Packages{Npm: []string{"vscode-langservers-extracted"}},
			SharedDir:       "json",
			InitOptions:     map[string]any{"provideFormatter": true, "embeddedLanguages": map[string]any{"css": true, "javascript": true}},
		},
		{
			Name:        "yaml",
			Title:       "YAML",
			Short:       "YAML",
			Commands:    [][]string{{"yaml-language-server", "--stdio"}},
			RootMarkers: []string{".git"},
			Install:     "npm i -g yaml-language-server",
			Packages:    lsp.Packages{Npm: []string{"yaml-language-server"}},
			Settings: map[string]any{"yaml": map[string]any{
				"schemaStore": map[string]any{"enable": true, "url": "https://www.schemastore.org/api/json/catalog.json"},
				"validate":    true, "hover": true, "completion": true,
			}},
		},
		{
			Name:        "markdown",
			Title:       "Markdown",
			Short:       "Markdown",
			Commands:    [][]string{{"marksman", "server"}},
			RootMarkers: []string{".marksman.toml", ".git"},
			Install:     "download marksman from https://github.com/artempyanykh/marksman/releases",
			VersionArgs: []string{"--version"},
		},
		{
			Name:      "tailwind",
			Title:     "Tailwind CSS",
			Short:     "Tailwind CSS",
			Commands:  [][]string{{"tailwindcss-language-server", "--stdio"}},
			Secondary: true,
			Also:      []string{"html", "javascriptreact", "typescriptreact", "javascript", "typescript", "css", "scss"},
			RootFor:   lsp.TailwindRoot,
			Install:   "npm i -g @tailwindcss/language-server",
			Packages:  lsp.Packages{Npm: []string{"@tailwindcss/language-server"}},
			Settings: map[string]any{"tailwindCSS": map[string]any{
				"validate": true, "hovers": true, "suggestions": true, "codeActions": true,
				"emmetCompletions": false, "classAttributes": []string{"class", "className", "ngClass", "class:list"},
				"lint": map[string]any{"cssConflict": "warning", "invalidApply": "error", "invalidScreen": "error",
					"invalidVariant": "error", "invalidConfigPath": "error", "invalidTailwindDirective": "error",
					"recommendedVariantOrder": "warning"},
				"experimental": map[string]any{}, "includeLanguages": map[string]any{},
			}},
			VersionArgs: []string{"--version"},
		},
	},
	Formatter: kit.Prettier,
}

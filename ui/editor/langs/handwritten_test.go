package langs

import "testing"

func TestHandwrittenFilenameAssociations(t *testing.T) {
	cases := map[string][]string{
		"json":        {"build.json", "package-lock.json", ".vscode/package-lock.json", "build.json.bak.json", "/repo/not.vscode/file.json", "/repo/.vscode/nested/file.json"},
		"jsonc":       {"build.jsonc", ".code-workspace", "project.code-workspace", ".babelrc", ".eslintrc", "tsconfig.json", "jsconfig.json", "tsconfig.build.json", "config.eslintrc.json", ".vscode/settings.json", "/repo/.vscode/tasks.json", `C:\repo\.VSCODE\launch.JSON`},
		"json5":       {"build.json5"},
		"toml":        {"build.toml", "Cargo.lock", "poetry.lock"},
		"diff":        {"changes.diff", "changes.patch"},
		"makefile":    {"Makefile", "GNUmakefile", "rules.mk"},
		"go-mod":      {"go.mod", "go.work"},
		"go-sum":      {"go.sum", "go.work.sum"},
		"ignore":      {".gitignore", ".dockerignore"},
		"groovy":      {"build.gradle", "settings.groovy"},
		"haskell":     {"Main.hs"},
		"zig":         {"main.zig"},
		"nix":         {"flake.nix"},
		"erlang":      {"main.erl", "main.hrl"},
		"elm":         {"Main.elm"},
		"nim":         {"main.nim"},
		"d":           {"main.d"},
		"asm":         {"entry.asm", "entry.nasm"},
		"glsl":        {"shader.glsl", "shader.vert", "shader.frag"},
		"latex":       {"paper.tex"},
		"vim":         {"syntax.vim", ".vimrc"},
		"cmake":       {"project.cmake", "CMakeLists.txt"},
		"csv":         {"data.csv"},
		"tsv":         {"data.tsv"},
		"log":         {"build.log"},
		"shell":       {"main.zsh", "main.fish", ".zshrc"},
		"ini":         {"main.properties", "nginx.conf", "main.cfg", "/repo/.env.production", ".env"},
		"xml":         {"Info.plist"},
		"objective-c": {"AppDelegate.mm"},
		"html":        {"App.svelte", "Page.astro"},
	}
	for id, names := range cases {
		for _, name := range names {
			got := ForFilename(name)
			if got == nil || got.ID != id {
				t.Errorf("ForFilename(%q) = %v, want %q", name, languageID(got), id)
			}
		}
	}
}

func languageID(l *Language) string {
	if l == nil {
		return ""
	}
	return l.ID
}

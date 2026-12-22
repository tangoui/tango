// Package doccheck checks the maintained documentation against the Go API.
package doccheck

import "strings"

// Block is a fenced Go block. Line is the one-based opening fence line.
// Mode is specified by a preceding HTML comment: snippet, legacy or no-compile.
type Block struct {
	Line int
	Code string
	Mode string
}

// ExtractGoBlocks returns the Go blocks in document order. Blank lines may
// separate the mode comment from the opening fence.
func ExtractGoBlocks(md []byte) []Block {
	var blocks []Block
	var mode, fence string
	var block Block
	var code strings.Builder
	isGo := false
	for i, line := range strings.Split(string(md), "\n") {
		trim := strings.TrimSpace(line)
		if fence != "" {
			if len(trim) >= len(fence) && strings.Trim(trim, fence[:1]) == "" {
				if isGo {
					block.Code = code.String()
					blocks = append(blocks, block)
					code.Reset()
				}
				fence = ""
			} else if isGo {
				code.WriteString(line + "\n")
			}
			continue
		}
		switch trim {
		case "<!-- snippet -->", "<!-- legacy -->", "<!-- no-compile -->":
			mode = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(trim, "<!--"), "-->"))
			continue
		case "":
			continue
		}
		if len(trim) >= 3 && (strings.HasPrefix(trim, "```") || strings.HasPrefix(trim, "~~~")) {
			fence = trim[:len(trim)-len(strings.TrimLeft(trim, trim[:1]))]
			lang := strings.Fields(trim[len(fence):])
			isGo = len(lang) > 0 && (lang[0] == "go" || lang[0] == "golang")
			block = Block{Line: i + 1, Mode: mode}
		}
		mode = ""
	}
	// Markdown treats an open fence as extending to the end of the file.
	if fence != "" && isGo {
		block.Code = code.String()
		blocks = append(blocks, block)
	}
	return blocks
}

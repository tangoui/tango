package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"log"
	"os/exec"
	"strings"
)

//go:embed arco_extract.cjs
var arcoExtractScript string

//go:embed arco_convert.cjs
var arcoConvertScript string

type arcoIcon struct {
	Name  string
	Slug  string
	Box   [4]float64
	Parts []struct {
		D       string
		EvenOdd bool
	}
}

func arco(dir string) *set {
	s := &set{pkg: "arco", prefix: "arco:", source: pkgVersion(dir), license: readLicense(dir)}
	if s.license == "" {
		log.Fatalf("icongen: Arco reference package has no license in %s", dir)
	}
	s.doc = func(d iconDef) string { return fmt.Sprintf("%s is the Arco Design %q icon.", d.goName, d.title) }

	extracted := runArcoNode("extract SVGs", nil, arcoExtractScript, dir)
	data := runArcoNode("outline SVG strokes", extracted, arcoConvertScript)
	var icons []arcoIcon
	if err := json.Unmarshal(data, &icons); err != nil {
		log.Fatalf("icongen: decode Arco icons: %v", err)
	}
	if len(icons) == 0 {
		log.Fatal("icongen: empty Arco catalog")
	}
	seen := make(map[string]bool, len(icons))
	for _, ic := range icons {
		goName := strings.TrimPrefix(ic.Name, "Icon")
		if goName == ic.Name || goName == "" || ic.Slug == "" || len(ic.Parts) == 0 || seen[ic.Slug] {
			log.Fatalf("icongen: invalid or duplicate Arco icon %q", ic.Name)
		}
		seen[ic.Slug] = true
		ps := make([]part, 0, len(ic.Parts))
		for _, piece := range ic.Parts {
			d := piece.D
			if piece.EvenOdd {
				d = evenOddToNonZero(ic.Name, d, ic.Box)
			}
			ps = append(ps, part{d: d})
		}
		// Keep each element separate so overlapping outlines are painted
		// independently of neighboring winding directions.
		checkParse(ic.Name, ps)
		s.icons = append(s.icons, iconDef{goName: goName, name: "arco:" + ic.Slug, title: ic.Slug, box: ic.Box, parts: ps, dir: directional(ic.Slug)})
	}
	return s
}

func runArcoNode(action string, input []byte, script string, args ...string) []byte {
	cmd := exec.Command("node", append([]string{"-e", script}, args...)...)
	cmd.Stdin = bytes.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	result, err := cmd.Output()
	if err != nil {
		log.Fatalf("icongen: %s: %v\n%s", action, err, stderr.String())
	}
	return result
}

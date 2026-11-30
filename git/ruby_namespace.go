package git

import (
	"regexp"
	"strings"
	"unicode"
)

// A Ruby constant is looked up in the namespaces it is written in, innermost
// first: Validators in class RecallExternalHostedMeeting is
// RecallExternalHostedMeeting::Validators before it is ::Validators. With
// dozens of modules of one name, that is what tells which one is meant.

var (
	rubyScopeLine  = regexp.MustCompile(`^(\s*)(?:class|module)\s+([A-Z][\w:]*)`)
	rubyQualifier  = regexp.MustCompile(`((?:[A-Z]\w*::)+)$`)
	rubyIndentLine = regexp.MustCompile(`^(\s*)\S`)
)

// RubyQualifiedNames returns the qualified names name may stand for where it
// is written, the innermost namespace first: before is its line up to it,
// above the lines of the file above that line, and line the line itself
func RubyQualifiedNames(name, before string, above []string, line string) []string {
	// What it is written after: Foo:: in Foo::Bar
	if m := rubyQualifier.FindStringSubmatch(before); m != nil {
		name = m[1] + name
	}

	// The classes and modules open at the line, by their indentation
	type scope struct {
		indent int
		name   string
	}
	var scopes []scope
	for _, l := range above {
		m := rubyScopeLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		for len(scopes) > 0 && scopes[len(scopes)-1].indent >= len(m[1]) {
			scopes = scopes[:len(scopes)-1]
		}
		scopes = append(scopes, scope{len(m[1]), m[2]})
	}
	if m := rubyIndentLine.FindStringSubmatch(line); m != nil {
		for len(scopes) > 0 && scopes[len(scopes)-1].indent >= len(m[1]) {
			scopes = scopes[:len(scopes)-1]
		}
	}
	var parts []string
	for _, s := range scopes {
		parts = append(parts, strings.Split(s.name, "::")...)
	}

	var names []string
	for i := len(parts); i > 0; i-- {
		names = append(names, strings.Join(parts[:i], "::")+"::"+name)
	}
	if strings.Contains(name, "::") {
		names = append(names, name)
	}
	return names
}

// PreferRubyQualified keeps the definitions of the first of the qualified
// names that has any, or all of them when none has
func PreferRubyQualified(defs []Location, qualified []string) []Location {
	for _, name := range qualified {
		var matched []Location
		for _, d := range defs {
			if definesRubyName(d, name) {
				matched = append(matched, d)
			}
		}
		if len(matched) > 0 {
			return matched
		}
	}
	return defs
}

// definesRubyName reports whether d defines the qualified name: written in
// full, as in module Foo::Bar, or in the file Rails loads it from,
// foo/bar.rb
func definesRubyName(d Location, name string) bool {
	if i := strings.Index(d.Text, name); i >= 0 {
		before, after := d.Text[:i], d.Text[i+len(name):]
		wordBefore := before != "" && (isRubyNameByte(before[len(before)-1]) || before[len(before)-1] == ':')
		wordAfter := after != "" && isRubyNameByte(after[0])
		if !wordBefore && !wordAfter {
			return true
		}
	}
	path := strings.TrimSuffix(d.Path, ".rb")
	want := rubyUnderscore(name)
	return path == want || strings.HasSuffix(path, "/"+want)
}

func isRubyNameByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

// rubyUnderscore is the path of the file of a qualified name, as Rails has
// it: Foo::BarBaz is foo/bar_baz
func rubyUnderscore(name string) string {
	var b strings.Builder
	runes := []rune(strings.ReplaceAll(name, "::", "/"))
	for i, r := range runes {
		if unicode.IsUpper(r) && i > 0 && runes[i-1] != '/' {
			prevLower := unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])
			nextLower := i+1 < len(runes) && unicode.IsLower(runes[i+1])
			if prevLower || (unicode.IsUpper(runes[i-1]) && nextLower) {
				b.WriteByte('_')
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}

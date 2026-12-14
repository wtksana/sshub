package desktop

import (
	"path"
	"strings"

	code "github.com/egoist/mygo/ui/editor"
)

var nginxLanguage = &code.Language{Name: "Nginx", LineComment: "#", Tokenizer: code.TokenizerFunc(nginxTokens)}

func textLanguage(name, text string) *code.Language {
	if path.Base(name) == "nginx.conf" || strings.Contains(name, "/nginx/sites-available/") || strings.Contains(name, "/nginx/") && path.Ext(name) == ".conf" {
		return nginxLanguage
	}
	if strings.EqualFold(path.Ext(name), ".conf") {
		return nil
	}
	return code.LanguageForText(name, text)
}

func (d *textDocument) setLanguage(lang *code.Language) {
	d.state.Buffer.SetLanguage(lang)
	d.lang = "纯文本"
	if lang != nil {
		d.lang = lang.Name
	}
}

// Low byte carries a quote across lines. Bit 8 marks a continued directive.
func nginxTokens(line string, state uint64, tokens []code.Token) ([]code.Token, uint64) {
	quote := byte(state)
	args := state&256 != 0
	for i := 0; i < len(line); {
		ch := line[i]
		kind := code.TokenText
		switch {
		case quote != 0 || ch == '"' || ch == '\'':
			if quote == 0 {
				quote = ch
				i++
			}
			kind = code.TokenString
			for i < len(line) {
				c := line[i]
				i++
				if c == '\\' && i < len(line) {
					i++
					continue
				}
				if c == quote {
					quote = 0
					break
				}
			}
			args = true
		case ch == '#':
			i = len(line)
			kind = code.TokenComment
		case ch == '{' || ch == '}' || ch == ';':
			args = false
			i++
		case ch == ' ' || ch == '\t':
			for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
				i++
			}
		case ch == '$':
			i++
			brace := i < len(line) && line[i] == '{'
			if brace {
				i++
			}
			for i < len(line) {
				b := line[i]
				if !(b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9') {
					break
				}
				i++
			}
			if brace && i < len(line) && line[i] == '}' {
				i++
			}
			kind = code.TokenVariable
		default:
			if !args {
				kind = code.TokenKeyword
			} else if ch >= '0' && ch <= '9' {
				kind = code.TokenNumber
			}
			args = true
			for i < len(line) && !strings.ContainsRune(" \t;{}#\"'$", rune(line[i])) {
				if line[i] == '\\' && i+1 < len(line) {
					i++
				}
				i++
			}
		}
		tokens = append(tokens, code.Token{End: i, Kind: kind})
	}
	state = uint64(quote)
	if args {
		state |= 256
	}
	return tokens, state
}

package services

import "errors"

// SplitCommand splits a human-typed command line into argv, honouring single
// quotes, double quotes and backslash escapes. It never touches the network or
// a shell, so quoted arguments keep their spaces as one element.
func SplitCommand(cmd string) ([]string, error) {
	var args []string
	var cur []rune
	hasToken := false
	inSingle := false
	inDouble := false
	escaped := false

	flush := func() {
		if hasToken {
			args = append(args, string(cur))
			cur = cur[:0]
			hasToken = false
		}
	}

	for _, r := range cmd {
		if escaped {
			cur = append(cur, r)
			hasToken = true
			escaped = false
			continue
		}
		switch {
		case r == '\\' && !inSingle:
			escaped = true
			hasToken = true
		case r == '\'' && !inDouble:
			inSingle = !inSingle
			hasToken = true
		case r == '"' && !inSingle:
			inDouble = !inDouble
			hasToken = true
		case (r == ' ' || r == '\t' || r == '\n' || r == '\r') && !inSingle && !inDouble:
			flush()
		default:
			cur = append(cur, r)
			hasToken = true
		}
	}
	if escaped {
		cur = append(cur, '\\')
	}
	if inSingle || inDouble {
		return nil, errors.New("unterminated quote in command")
	}
	flush()
	return args, nil
}

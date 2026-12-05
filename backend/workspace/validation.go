package workspace

import (
	"errors"
	"net/url"
	"strings"
	"unicode"
)

var (
	ErrInvalidPath  = errors.New("访问路径无效")
	ErrInvalidTitle = errors.New("访问标题无效")
)

func validateVisit(request RecordRequest) (string, string, error) {
	for _, character := range request.Path {
		if unicode.IsControl(character) {
			return "", "", ErrInvalidPath
		}
	}
	path := strings.TrimSpace(request.Path)
	title := strings.TrimSpace(request.Title)
	if len(path) == 0 || len(path) > 512 || path[0] != '/' || strings.HasPrefix(path, "//") || strings.ContainsAny(path, "?#") {
		return "", "", ErrInvalidPath
	}
	parsed, err := url.ParseRequestURI(path)
	if err != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Host != "" || parsed.Scheme != "" || strings.Contains(path, "\\") {
		return "", "", ErrInvalidPath
	}
	for _, character := range path {
		if unicode.IsControl(character) {
			return "", "", ErrInvalidPath
		}
	}
	if title == "" || len([]rune(title)) > 120 {
		return "", "", ErrInvalidTitle
	}
	return path, title, nil
}

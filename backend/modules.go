package backend

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var moduleAnchor = regexp.MustCompile("^#[a-zA-Z0-9_-]*$")
var moduleAttributeName = regexp.MustCompile("^[a-z][a-z0-9-]*$")
var cssComment = regexp.MustCompile("(?s)/\\*.*?\\*/")
var cssExternal = regexp.MustCompile("(?i)\\b(?:url|image|image-set|-webkit-image-set|src|expression)\\s*\\(|\\bbehavior\\s*:")
var cssAtRule = regexp.MustCompile("(?i)@[a-z-]+")

const moduleTags = "|main|aside|article|section|header|footer|nav|div|span|h1|h2|h3|h4|h5|h6|p|ul|ol|li|dl|dt|dd|blockquote|pre|code|small|strong|em|b|i|u|s|sub|sup|mark|time|address|figure|figcaption|a|button|form|label|input|textarea|select|option|optgroup|output|fieldset|legend|table|caption|thead|tbody|tfoot|tr|th|td|col|colgroup|details|summary|meter|progress|hr|br|wbr|"
const moduleVoidTags = "|input|col|hr|br|wbr|"
const moduleAttrs = "|class|id|name|role|for|placeholder|value|title|disabled|checked|selected|required|tabindex|min|max|step|rows|cols|colspan|rowspan|scope|open|autocomplete|inputmode|pattern|maxlength|minlength|multiple|readonly|hidden|datetime|size|list|span|"
const fieldTypes = "|text|email|tel|number|checkbox|radio|search|password|date|range|time|datetime-local|url|month|week|color|"

func allowedCode(list, name string) bool {
	return name != "" && strings.Contains(list, "|"+name+"|")
}

func validModuleAttribute(tag string, attr html.Attribute) bool {
	name, value := attr.Key, attr.Val
	if attr.Namespace != "" || !moduleAttributeName.MatchString(name) {
		return false
	}
	switch name {
	case "href":
		return tag == "a" && moduleAnchor.MatchString(value)
	case "type":
		return (tag == "input" && allowedCode(fieldTypes, value)) ||
			(tag == "button" && allowedCode("|button|submit|reset|", value))
	case "data-target", "data-ide8flow-layer", "data-spindle-layer":
		return false
	case "data-ide8flow-action", "data-spindle-action":
		return tag == "a" && value == "primary"
	default:
		return strings.HasPrefix(name, "aria-") || strings.HasPrefix(name, "data-") || allowedCode(moduleAttrs, name)
	}
}

func checkModuleMarkup(markup string) error {
	tokens := html.NewTokenizer(strings.NewReader(markup))
	var open []string
	for {
		switch kind := tokens.Next(); kind {
		case html.ErrorToken:
			if tokens.Err() != io.EOF {
				return tokens.Err()
			}
			if len(open) != 0 {
				return fmt.Errorf("Close the <%s> element.", open[len(open)-1])
			}
			return nil
		case html.TextToken:
			continue
		case html.CommentToken:
			if !strings.HasPrefix(string(tokens.Raw()), "<!--") || !strings.HasSuffix(string(tokens.Raw()), "-->") {
				return errors.New("Use an HTML fragment without declarations.")
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := tokens.Token()
			if !allowedCode(moduleTags, tag.Data) {
				return fmt.Errorf("The <%s> element cannot run inside an editable section.", tag.Data)
			}
			for _, attr := range tag.Attr {
				if !validModuleAttribute(tag.Data, attr) {
					return fmt.Errorf("The %s attribute is unavailable on <%s>.", attr.Key, tag.Data)
				}
			}
			if !allowedCode(moduleVoidTags, tag.Data) {
				if kind == html.SelfClosingTagToken {
					return fmt.Errorf("Close <%s> with an end tag.", tag.Data)
				}
				open = append(open, tag.Data)
			}
		case html.EndTagToken:
			tag := tokens.Token()
			if len(open) == 0 || open[len(open)-1] != tag.Data {
				return fmt.Errorf("Unexpected closing tag </%s>.", tag.Data)
			}
			open = open[:len(open)-1]
		default:
			return errors.New("Use an HTML fragment without document declarations.")
		}
	}
}

func checkModuleCSS(css string) error {
	if strings.Contains(strings.ToLower(css), "</style") {
		return errors.New("Use CSS rules without HTML tags.")
	}
	css = cssComment.ReplaceAllString(css, "")
	if strings.Contains(css, "\\") ||
		strings.Contains(css, "/*") || cssExternal.MatchString(css) {
		return errors.New("Use self-contained CSS without URLs or external assets.")
	}
	for _, at := range cssAtRule.FindAllString(strings.ToLower(css), -1) {
		if !allowedCode("|@media|@container|@supports|", at) {
			return fmt.Errorf("Use component rules and responsive queries in place of %s.", at)
		}
	}
	var delimiters []rune
	var quote rune
	for _, char := range css {
		switch {
		case quote != 0:
			if char == quote {
				quote = 0
			}
		case char == '"' || char == '\'':
			quote = char
		case char == '{':
			delimiters = append(delimiters, '}')
		case char == '(':
			delimiters = append(delimiters, ')')
		case char == '[':
			delimiters = append(delimiters, ']')
		case char == '}' || char == ')' || char == ']':
			if len(delimiters) == 0 || delimiters[len(delimiters)-1] != char {
				return errors.New("Balance braces, brackets and parentheses in the CSS.")
			}
			delimiters = delimiters[:len(delimiters)-1]
		}
	}
	if len(delimiters) != 0 || quote != 0 {
		return errors.New("Close CSS rules and quoted values.")
	}
	return nil
}

func checkHTMLModule(markup, css string) error {
	if err := checkModuleMarkup(markup); err != nil {
		return err
	}
	return checkModuleCSS(css)
}

func (a *app) validateModule(w http.ResponseWriter, r *http.Request) {
	if a.requireOwner(w, r) == "" {
		return
	}
	var input struct {
		HTML string
		CSS  string
	}
	if !decodeJSON(w, r.Body, &input) {
		return
	}
	owner, _ := a.owner(r)
	if err := a.reviewer(owner).check(r.Context(), reviewHTML(input.HTML)); err != nil {
		fail(w, err)
		return
	}
	if err := checkHTMLModule(input.HTML, input.CSS); err != nil {
		fail(w, apiError{http.StatusUnprocessableEntity, err.Error()})
		return
	}
	jsonResponse(w, http.StatusOK, struct{}{})
}

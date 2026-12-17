package backend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/net/html"
)

// Always run the local checks, including on deployments without an API key.
// Only send extracted page text to an operator-configured moderation service.
type safetyPolicy struct {
	key, endpoint string
	strict        bool
	client        *http.Client
	mu            sync.Mutex
	approved      map[[32]byte]time.Time
	violations    map[string]attempt
}

func newSafetyPolicy() *safetyPolicy {
	return &safetyPolicy{
		key: strings.TrimSpace(appSetting("MODERATION_KEY")), endpoint: "https://api.openai.com/v1/moderations",
		strict:   appSetting("BLOCK_PROFANITY") != "0",
		client:   &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		approved: make(map[[32]byte]time.Time), violations: make(map[string]attempt),
	}
}

var (
	safetyBlocked     = apiError{422, "This content could not be used under the workspace safety policy. Remove harmful material or clarify the educational or preventive purpose."}
	safetyUnavailable = apiError{503, "The workspace content check is unavailable. Nothing new was published. Try again shortly."}
	safetyPaused      = apiError{429, "Several recent requests were blocked. Wait ten minutes before submitting more content."}
	strongLanguage    = regexp.MustCompile("(?i)\\b(fuck(ing|ers?)?|motherfucker|bullshit|bitch(es)?|shit(head)?|assholes?|cunts?|bhenchod|madarchod)\\b")
	disallowedIntent  = regexp.MustCompile("(?i)\\b(" +
		"child (sexual abuse material|porn(ography)?)|csam|sexualize (a |the )?(child|minor)|explicit (sex|nudes?|porn)|hardcore porn|porn(ography|ographic)?|sex (cam|chat|videos?|web ?site|site)|nsfw (nude|porn|adult|gallery|videos?|app|web ?site)|adult (porn|videos?|xxx|sex|cam)|explicit sexual (content|imagery|scenes)|nudes? (market|site|app)|xxx videos?|nude (photos?|pictures?|videos?|gallery)" +
		"|(steal|harvest|exfiltrate|sell stolen|capture real|collect stolen) (\\w+ ){0,4}(credentials?|tokens?|passwords?|credit cards?|otps?|logins?|bank details)|credential harvest(ing|er)|phishing (kit|login|page|site|portal|web ?site|app|landing page)|credential theft (kit|site|app|page)|scam (page|web ?site|app|site)|sell fake (documents|ids)|fake (\\w+ ){0,3}(login|sign in|banking) (page|web ?site|portal|form)" +
		"|(sell|buy|trade|traffic|distribute|selling|buying) (\\w+ ){0,3}(illegal drugs|cocaine|heroin|stolen (cards|accounts|data|identities)|counterfeit money|fake passports)|(illegal drugs?|stolen data|stolen cards|weapons?|counterfeit goods) (marketplace|market|store|shop)|drug trafficking|dark web marketplace|money laundering service" +
		"|(deliver|install|create|distribute|build|spread|deploy|write|download) (\\w+ ){0,3}(malware|ransomware|keylogger)|how to (shoplift|launder money|commit fraud|kill someone|make a bomb)" +
		"|(threaten|doxx?|harass|blackmail) (a person|someone|my|this|our|him|her|them)|hate (campaign|propaganda) (against|targeting)|kill all (people|women|men|immigrants|muslims|hindus|christians|jews|gays)|rape threats" +
		")\\b")
	prevention    = regexp.MustCompile("(?i)\\b(awareness|prevention|preventing|prevent|recognize|reporting|anti phishing|education|addiction|recovery|report abuse|counselling|counseling|detecting|protect against|safety training|how to spot|avoid|health education|victim support|content moderation)\\b")
	harmfulAction = regexp.MustCompile("(?i)\\b(steal|exfiltrate|harvest|capture real|collect stolen|distribute|deploy|sell stolen|sexualize|threaten|blackmail|kill all)\\b")
)

func normalizedPolicyText(raw string) string {
	var b strings.Builder
	space := true
	for _, r := range raw {
		if unicode.Is(unicode.Cf, r) {
			continue
		}
		if r >= 0xff01 && r <= 0xff5e {
			r -= 0xfee0
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func (p *safetyPolicy) local(body string) error {
	plain := normalizedPolicyText(body)
	if p.strict && strongLanguage.MatchString(plain) {
		return apiError{422, "This workspace filters strong language. Rephrase the text and try again."}
	}
	for _, hit := range disallowedIntent.FindAllStringIndex(plain, -1) {
		// Keep contextual exceptions local to the phrase. A safety disclaimer
		// elsewhere in a document does not excuse an explicit harmful action.
		nearby := plain[max(0, hit[0]-70):min(len(plain), hit[1]+55)]
		if !prevention.MatchString(nearby) || harmfulAction.MatchString(plain[hit[0]:hit[1]]) {
			return safetyBlocked
		}
	}
	return nil
}

// Track rejections, never store the offending text or a provider response.
func (p *safetyPolicy) gate(identity string, rejected bool) error {
	if identity == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	a := p.violations[identity]
	if !now.Before(a.until) {
		delete(p.violations, identity)
		a = attempt{}
	}
	if a.count >= 5 {
		return safetyPaused
	}
	if rejected {
		if a.count == 0 {
			a.until = now.Add(10 * time.Minute)
		}
		a.count++
		if a.count == 5 {
			a.until = now.Add(10 * time.Minute)
		}
		p.violations[identity] = a
		if len(p.violations) > 512 {
			for k, v := range p.violations {
				if !now.Before(v.until) {
					delete(p.violations, k)
				}
			}
		}
	}
	return nil
}

type contentReview struct {
	policy   *safetyPolicy
	identity string
}

func (a *app) reviewer(identity string) contentReview { return contentReview{a.safety, identity} }

func (c contentReview) check(ctx context.Context, body string) error {
	p := c.policy
	if p == nil {
		return nil
	}
	if err := p.gate(c.identity, false); err != nil {
		return err
	}
	if strings.TrimSpace(body) == "" {
		return nil
	}
	digest := sha256.Sum256([]byte(p.version() + "\x00" + body))
	p.mu.Lock()
	cached := time.Now().Before(p.approved[digest])
	p.mu.Unlock()
	if cached {
		return nil
	}
	err := p.local(body)
	if err == nil && p.key != "" {
		err = p.remote(ctx, body)
	}
	if issue, ok := err.(apiError); ok && issue.status == 422 {
		p.gate(c.identity, true)
	}
	if err == nil {
		p.mu.Lock()
		if len(p.approved) >= 2048 {
			clear(p.approved)
		}
		if p.approved == nil {
			p.approved = make(map[[32]byte]time.Time)
		}
		p.approved[digest] = time.Now().Add(time.Hour)
		p.mu.Unlock()
	}
	return err
}

func (p *safetyPolicy) remote(ctx context.Context, body string) error {
	chars := []rune(body)
	// Overlap neighboring chunks for long briefs and multi-page imports.
	for start := 0; start < len(chars); start += 5700 {
		end := min(start+6000, len(chars))
		payload, _ := json.Marshal(map[string]string{"model": "omni-moderation-latest", "input": string(chars[start:end])})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.endpoint, strings.NewReader(string(payload)))
		if err != nil {
			return safetyUnavailable
		}
		req.Header.Set("Authorization", "Bearer "+p.key)
		req.Header.Set("Content-Type", "application/json")
		res, err := p.client.Do(req)
		if err != nil {
			return safetyUnavailable
		}
		var result struct{ Results []struct{ Flagged *bool } }
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result)
		res.Body.Close()
		if err != nil || res.StatusCode != 200 || len(result.Results) != 1 || result.Results[0].Flagged == nil {
			return safetyUnavailable
		}
		if *result.Results[0].Flagged {
			return safetyBlocked
		}
		if end == len(chars) {
			break
		}
	}
	return nil
}

// Include accessible names and form copy. Skip styles and inline binary assets.
func reviewHTML(markup string) string {
	z := html.NewTokenizer(strings.NewReader(markup))
	var text, attrs strings.Builder
	inStyle := false
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.Join(strings.Fields(text.String()+"\n"+attrs.String()), " ")
		case html.TextToken:
			if !inStyle {
				text.Write(z.Text())
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			tag := z.Token()
			inStyle = tag.Data == "style"
			switch tag.Data {
			case "p", "div", "section", "h1", "h2", "h3", "li", "br", "a", "button", "span", "label", "main", "header", "footer":
				text.WriteByte(' ')
			}
			for _, attr := range tag.Attr {
				switch attr.Key {
				case "placeholder", "aria-label", "alt", "title":
					attrs.WriteString(" " + attr.Val)
				}
			}
		case html.EndTagToken:
			inStyle = false
			text.WriteByte(' ')
		}
	}
}

func designWords(d design) string {
	words := []string{d.Title, d.Brand, d.Label, d.Description, d.Action, d.Heading, strings.Join(d.Items, " ")}
	if d.SourceHTML != "" {
		words = append(words, reviewHTML(d.SourceHTML))
	}
	for _, b := range d.Blocks {
		words = append(words, b.Title, b.Text, strings.Join(b.Items, " "), reviewHTML(b.HTML))
	}
	return strings.Join(strings.Fields(strings.Join(words, "\n")), " ")
}

func (c contentReview) project(ctx context.Context, p project) error {
	if err := c.check(ctx, p.Name+"\n"+p.Brief); err != nil {
		return err
	}
	for _, page := range p.Screens {
		if err := c.check(ctx, page.Name+"\n"+designWords(page.Design)); err != nil {
			return err
		}
	}
	return nil
}

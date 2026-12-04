package nginx

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// frontIncludeMarker tags the include line xs-ui adds to nginx.conf so Remove
// can take it back out and leave the hand-written configuration as it was.
const frontIncludeMarker = "# xs-ui: generated 443 front include (managed)"

var (
	frontCertDirective = regexp.MustCompile(`ssl_certificate\s+([^;]+);`)
	frontKeyDirective  = regexp.MustCompile(`ssl_certificate_key\s+([^;]+);`)
)

// nginxToken is one configuration word or structural character.
type nginxToken struct {
	word       string
	ch         byte
	start, end int
}

// span is a byte range in the configuration text.
type span struct {
	start, end int
}

func tokenize(config string) []nginxToken {
	tokens := make([]nginxToken, 0, len(config)/8)
	for i := 0; i < len(config); {
		c := config[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '#':
			for i < len(config) && config[i] != '\n' {
				i++
			}
		case c == '{' || c == '}' || c == ';':
			tokens = append(tokens, nginxToken{ch: c, start: i, end: i + 1})
			i++
		case c == '"' || c == '\'':
			start := i
			i++
			for i < len(config) {
				if config[i] == '\\' {
					i += 2
					continue
				}
				if config[i] == c {
					i++
					break
				}
				i++
			}
			tokens = append(tokens, nginxToken{word: config[start:i], start: start, end: i})
		default:
			start := i
			for i < len(config) && !strings.ContainsRune(" \t\r\n{};#\"'", rune(config[i])) {
				i++
			}
			tokens = append(tokens, nginxToken{word: config[start:i], start: start, end: i})
		}
	}
	return tokens
}

// httpOpen returns the byte offset just past the opening brace of the http block.
func httpOpen(config string) (int, bool) {
	tokens := tokenize(config)
	depth := 0
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].ch {
		case '{':
			depth++
		case '}':
			depth--
		}
		if tokens[i].word == "http" && depth == 0 && i+1 < len(tokens) && tokens[i+1].ch == '{' {
			return tokens[i+1].end, true
		}
	}
	return 0, false
}

// httpServerSpans locates every server block that is a direct child of http.
func httpServerSpans(config string) []span {
	tokens := tokenize(config)
	depth := 0
	inHTTP := false
	var spans []span
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].ch {
		case '{':
			depth++
			continue
		case '}':
			depth--
			if inHTTP && depth == 0 {
				inHTTP = false
			}
			continue
		}
		if tokens[i].word == "http" && depth == 0 && i+1 < len(tokens) && tokens[i+1].ch == '{' {
			inHTTP = true
			continue
		}
		if !inHTTP || depth != 1 || tokens[i].word != "server" {
			continue
		}
		if i+1 >= len(tokens) || tokens[i+1].ch != '{' {
			continue
		}
		closeIndex := matchingBrace(tokens, i+1)
		if closeIndex < 0 {
			break
		}
		start := tokens[i].start
		if line := lineStart(config, tokens[i].start); strings.TrimSpace(config[line:tokens[i].start]) == "" {
			start = line
		}
		spans = append(spans, span{start: start, end: tokens[closeIndex].end})
		i = closeIndex
	}
	return spans
}

func matchingBrace(tokens []nginxToken, openIndex int) int {
	depth := 0
	for i := openIndex; i < len(tokens); i++ {
		switch tokens[i].ch {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func lineStart(config string, pos int) int {
	for i := pos - 1; i >= 0; i-- {
		if config[i] == '\n' {
			return i + 1
		}
	}
	return 0
}

// FrontBlocks returns the http-level server blocks that listen on one of the
// given ports, verbatim, so a hand-written site can move into the panel.
func FrontBlocks(config string, ports ...int) []string {
	want := map[int]bool{}
	for _, port := range ports {
		if port > 0 {
			want[port] = true
		}
	}
	var blocks []string
	for _, location := range httpServerSpans(config) {
		block := strings.TrimRight(config[location.start:location.end], " \t\r\n")
		listen := listenPorts(block)
		if len(listen) == 0 {
			// A server without listen serves port 80.
			if len(want) == 0 || want[80] {
				blocks = append(blocks, block)
			}
			continue
		}
		for _, port := range listen {
			if len(want) == 0 || want[port] {
				blocks = append(blocks, block)
				break
			}
		}
	}
	return blocks
}

// listenPorts reports every port a server block listens on.
func listenPorts(block string) []int {
	tokens := tokenize(block)
	var ports []int
	depth := 0
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].ch {
		case '{':
			depth++
			continue
		case '}':
			depth--
			continue
		}
		if tokens[i].word != "listen" || depth != 1 {
			continue
		}
		for j := i + 1; j < len(tokens); j++ {
			if tokens[j].ch == ';' {
				break
			}
			if tokens[j].word == "" {
				continue
			}
			if port, ok := listenPort(tokens[j].word); ok {
				ports = append(ports, port)
			}
			break
		}
	}
	return ports
}

// listenPort parses the port of one listen address such as *:80, [::]:443 or 443.
func listenPort(address string) (int, bool) {
	if address == "" || strings.HasPrefix(address, "unix:") || strings.HasPrefix(address, "$") {
		return 0, false
	}
	if index := strings.LastIndex(address, ":"); index >= 0 {
		address = address[index+1:]
	}
	port, err := strconv.Atoi(address)
	if err != nil || port <= 0 || port > 65535 {
		return 0, false
	}
	return port, true
}

// BlockCertificate returns the first certificate/key pair written in the blocks.
func BlockCertificate(blocks []string) (string, string) {
	for _, block := range blocks {
		cert := directiveValue(frontCertDirective, block)
		key := directiveValue(frontKeyDirective, block)
		if cert != "" && key != "" {
			return cert, key
		}
	}
	return "", ""
}

func directiveValue(directive *regexp.Regexp, block string) string {
	match := directive.FindStringSubmatch(block)
	if len(match) < 2 {
		return ""
	}
	// A path may sit on its own line, indented under the directive.
	return strings.Join(strings.Fields(match[1]), " ")
}

// SiteHints are the front fields a hand-written custom config already states, so
// the form can show what is actually deployed instead of staying empty.
type SiteHints struct {
	FallbackUpstream string
	FallbackRoot     string
	CertFile         string
	KeyFile          string
}

// ParseSiteHints mirrors a custom server config into the front fields: the first
// "location /" decides the fallback, and the first certificate pair is used when
// the front does not carry one yet.
func ParseSiteHints(extra string) SiteHints {
	hints := SiteHints{
		CertFile: directiveValue(frontCertDirective, extra),
		KeyFile:  directiveValue(frontKeyDirective, extra),
	}
	tokens := tokenize(extra)
	depth := 0
	for i := 0; i < len(tokens); i++ {
		switch tokens[i].ch {
		case '{':
			depth++
			continue
		case '}':
			depth--
			continue
		}
		if depth != 0 || tokens[i].word != "server" {
			continue
		}
		if i+1 >= len(tokens) || tokens[i+1].ch != '{' {
			continue
		}
		closeIndex := matchingBrace(tokens, i+1)
		if closeIndex < 0 {
			break
		}
		if upstream, root := locationFallback(tokens, i+2, closeIndex); upstream != "" || root != "" {
			hints.FallbackUpstream, hints.FallbackRoot = upstream, root
			break
		}
		i = closeIndex
	}
	return hints
}

// locationFallback reports what the first "location /" block of one server serves.
func locationFallback(tokens []nginxToken, from, to int) (upstream, root string) {
	depth := 0
	for i := from; i < to; i++ {
		switch tokens[i].ch {
		case '{':
			depth++
			continue
		case '}':
			depth--
			continue
		}
		if depth != 0 || tokens[i].word != "location" {
			continue
		}
		j := i + 1
		if j < to && isLocationModifier(tokens[j].word) {
			j++
		}
		if j+1 >= to || tokens[j].word != "/" || tokens[j+1].ch != '{' {
			continue
		}
		end := matchingBrace(tokens, j+1)
		if end < 0 || end > to {
			continue
		}
		if upstream = firstDirective(tokens, j+2, end, "proxy_pass"); upstream != "" {
			return upstream, ""
		}
		if root = firstDirective(tokens, j+2, end, "root"); root != "" {
			return "", root
		}
	}
	return "", ""
}

func isLocationModifier(word string) bool {
	return word == "=" || word == "~" || word == "~*" || word == "^~"
}

// firstDirective returns the first argument of the named directive in a block body.
func firstDirective(tokens []nginxToken, from, to int, name string) string {
	depth := 0
	for i := from; i < to; i++ {
		switch tokens[i].ch {
		case '{':
			depth++
			continue
		case '}':
			depth--
			continue
		}
		if depth != 0 || tokens[i].word != name {
			continue
		}
		if i+1 < to {
			return tokens[i+1].word
		}
		return ""
	}
	return ""
}

// HasFrontInclude reports whether the configuration already loads the managed
// front file, directly or through the glob of its directory.
func HasFrontInclude(config, includePath string) bool {
	return includeLineOffset(config, includePath) >= 0 || includeLineOffset(config, includeGlob(includePath)) >= 0
}

func includeGlob(includePath string) string {
	return filepath.Join(filepath.Dir(includePath), "*.conf")
}

func includeLineOffset(config, target string) int {
	target = filepath.ToSlash(target)
	offset := 0
	for _, line := range strings.SplitAfter(config, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "include ") {
			value := strings.TrimSuffix(strings.TrimPrefix(trimmed, "include "), ";")
			if filepath.ToSlash(value) == target {
				return offset
			}
		}
		offset += len(line)
	}
	return -1
}

// EnsureFrontInclude makes nginx.conf load the managed front file. The include
// goes above every server block, so the generated copy wins over hand-written ones.
func EnsureFrontInclude(config, includePath string) (string, bool, error) {
	if HasFrontInclude(config, includePath) {
		return config, false, nil
	}
	open, ok := httpOpen(config)
	if !ok {
		return "", false, fmt.Errorf("no http block found in %s", filepath.Base(includePath))
	}
	insert := "\n    " + frontIncludeMarker + "\n    include " + includePath + ";"
	return config[:open] + insert + config[open:], true, nil
}

// mainContextDirectives only exist at the main nginx level; the custom server
// config is spliced into http, where nginx rejects them and the apply fails.
var mainContextDirectives = map[string]bool{
	"user": true, "worker_processes": true, "worker_cpu_affinity": true,
	"worker_rlimit_nofile": true, "worker_rlimit_core": true,
	"worker_shutdown_timeout": true, "worker_aio_requests": true,
	"pid": true, "daemon": true, "master_process": true, "load_module": true,
	"working_directory": true, "lock_file": true, "pcre_jit": true,
	"thread_pool": true, "timer_resolution": true, "ssl_engine": true,
	"env": true, "debug_points": true,
}

// mainContextBlocks are the top-level blocks a copied nginx.conf drags along;
// the custom config may only add http-level content.
var mainContextBlocks = map[string]bool{"events": true, "http": true, "stream": true, "mail": true}

// ValidateExtraSites rejects main-context directives in the custom server
// config, which the renderer writes verbatim into the http block.
func ValidateExtraSites(extra string) error {
	tokens := tokenize(extra)
	depth := 0
	atDirective := true
	for i, token := range tokens {
		switch token.ch {
		case '{':
			depth++
			atDirective = false
			continue
		case '}':
			depth--
			atDirective = true
			continue
		case ';':
			atDirective = true
			continue
		}
		if token.word == "" || depth != 0 {
			atDirective = false
			continue
		}
		if !atDirective {
			continue
		}
		atDirective = false
		opensBlock := i+1 < len(tokens) && tokens[i+1].ch == '{'
		if mainContextDirectives[token.word] || (mainContextBlocks[token.word] && opensBlock) {
			line := 1 + strings.Count(extra[:token.start], "\n")
			return fmt.Errorf("custom server config line %d: %q is a main-context directive and cannot go inside http; move it into nginx.conf", line, token.word)
		}
	}
	return nil
}

// RemoveFrontInclude takes the guarded include back out, leaving nginx.conf as it
// was before the takeover.
func RemoveFrontInclude(config string) (string, bool) {
	lines := strings.SplitAfter(config, "\n")
	out := make([]string, 0, len(lines))
	changed := false
	for i := 0; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) != frontIncludeMarker {
			out = append(out, lines[i])
			continue
		}
		changed = true
		if i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "include ") {
			i++
		}
	}
	return strings.Join(out, ""), changed
}

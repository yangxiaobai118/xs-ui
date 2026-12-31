package email

import (
	"strings"
	"testing"
	"time"

	"github.com/yangxiaobai118/xs-ui/v3/internal/eventbus"
)

func TestFormatMessageEscapesEventText(t *testing.T) {
	subscriber := &Subscriber{}
	_, body := subscriber.formatMessage(eventbus.Event{
		Type:      eventbus.EventNodeDown,
		Source:    `<img src=x onerror=alert(1)>`,
		Timestamp: time.Unix(0, 0),
		Data:      &eventbus.NodeHealthData{XrayError: `<script>alert("x")</script>`},
	})
	if strings.Contains(body, `<img`) || strings.Contains(body, `<script>`) {
		t.Fatalf("raw event text reached the mail body:\n%s", body)
	}
	if !strings.Contains(body, `&lt;img src=x onerror=alert(1)&gt;`) {
		t.Fatalf("node name is not escaped:\n%s", body)
	}
	if !strings.Contains(body, `&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;`) {
		t.Fatalf("node error is not escaped:\n%s", body)
	}
	if !strings.Contains(body, `<span style="color:red">`) {
		t.Fatalf("the panel's own status markup was escaped:\n%s", body)
	}
}

// The login handler escapes the username before publishing the event; escaping it again
// would show the operator "&amp;lt;..." instead of the literal name.
func TestFormatMessageKeepsPreEscapedLoginUsername(t *testing.T) {
	subscriber := &Subscriber{}
	_, body := subscriber.formatMessage(eventbus.Event{
		Type:      eventbus.EventLoginAttempt,
		Timestamp: time.Unix(0, 0),
		Data:      &eventbus.LoginEventData{Username: `&lt;b&gt;`, IP: "203.0.113.1", Status: "success"},
	})
	if !strings.Contains(body, `&lt;b&gt;`) {
		t.Fatalf("the escaped username is missing:\n%s", body)
	}
	if strings.Contains(body, `&amp;lt;`) {
		t.Fatalf("the username was escaped twice:\n%s", body)
	}
}

package notification

import (
	"bufio"
	"context"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

// TestTextsAreComplete checks that every language says every category.
func TestTextsAreComplete(t *testing.T) {
	all := append(append([]Category{}, StaffCategories...), CitizenCategories...)
	for _, lang := range Languages() {
		tx, ok := languages[lang]
		if !ok {
			t.Fatalf("language %s has no texts", lang)
		}
		for _, field := range []string{tx.greeting, tx.caseLabel, tx.linkLabel, tx.open, tx.footer} {
			if strings.TrimSpace(field) == "" {
				t.Errorf("%s: a common text is empty", lang)
			}
		}
		for _, c := range all {
			if tx.subjects[c] == "" || tx.sentences[c] == "" {
				t.Errorf("%s: category %s has no subject or sentence", lang, c)
			}
		}
	}
	if textsFor("xx").greeting != languages[DefaultLang].greeting {
		t.Error("an unknown language falls back to the default")
	}
}

// TestLinkIsStable checks that a link names the case by its reference, which
// survives a demo reset, and by its id only without one.
func TestLinkIsStable(t *testing.T) {
	id := uuid.New()
	cases := []struct {
		citizen bool
		ns, ref string
		want    string
	}{
		{false, "GOELAND", "2026-0042", "https://g.example/cases/ref/GOELAND/2026-0042"},
		{true, "GOELAND", "2026-0042", "https://g.example/portail/demandes/ref/GOELAND/2026-0042"},
		{false, "", "", "https://g.example/cases/" + id.String()},
		{true, "", "", "https://g.example/portail/demandes/" + id.String()},
		{false, "A B", "x/y", "https://g.example/cases/ref/A%20B/x%2Fy"},
		{false, "", "2026-0042", "https://g.example/cases/" + id.String()},
	}
	for _, c := range cases {
		if got := Link("https://g.example/", c.citizen, id, c.ns, c.ref); got != c.want {
			t.Errorf("Link(%v, %q, %q) = %q, want %q", c.citizen, c.ns, c.ref, got, c.want)
		}
	}
}

// TestRenderSaysOnlyTheNotice checks the mail: the case's reference and title
// and the link, HTML escaped, in the chosen language.
func TestRenderSaysOnlyTheNotice(t *testing.T) {
	facts := messageFacts{BusinessRef: "2026-0042", BusinessRefNamespace: "GOELAND", CaseTitle: "Permis <rue> & co",
		EmailTo: "anna@example.org", RecipientName: "Anna Test"}
	msg := render("de", CategoryTaskMine, facts, "https://g.example/cases/ref/GOELAND/2026-0042")
	if msg.To != "anna@example.org" || !strings.Contains(msg.Subject, "GOELAND 2026-0042 — Permis <rue> & co") ||
		!strings.HasPrefix(msg.Subject, languages["de"].subjects[CategoryTaskMine]) {
		t.Fatalf("subject or recipient: %+v", msg)
	}
	if !strings.Contains(msg.Text, "Guten Tag Anna Test,") || !strings.Contains(msg.Text, "https://g.example/cases/ref/GOELAND/2026-0042") {
		t.Fatalf("text: %s", msg.Text)
	}
	if strings.Contains(msg.HTML, "<rue>") || !strings.Contains(msg.HTML, "Permis &lt;rue&gt; &amp; co") {
		t.Fatalf("the HTML escapes the title: %s", msg.HTML)
	}
	noRef := render("fr", CategoryShare, messageFacts{CaseTitle: "Ma demande"}, "l")
	if !strings.HasSuffix(noRef.Subject, " — Ma demande") || !strings.Contains(noRef.Text, "Bonjour,") {
		t.Fatalf("without reference nor name: %+v", noRef)
	}
}

// TestBackoffGrows checks the retry delays.
func TestBackoffGrows(t *testing.T) {
	want := []time.Duration{time.Minute, 4 * time.Minute, 16 * time.Minute, 64 * time.Minute, 256 * time.Minute, 6 * time.Hour, 6 * time.Hour}
	for i, w := range want {
		if got := backoff(int32(i + 1)); got != w {
			t.Errorf("backoff(%d) = %v, want %v", i+1, got, w)
		}
	}
}

// fakeSMTP is a minimal SMTP server on the loopback interface, without
// STARTTLS: it records the last message it accepted.
type fakeSMTP struct {
	ln       net.Listener
	received chan string
}

// startFakeSMTP starts the server; it stops with the test.
func startFakeSMTP(t *testing.T) *fakeSMTP {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeSMTP{ln: ln, received: make(chan string, 4)}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

// serve speaks just enough SMTP for net/smtp.
func (f *fakeSMTP) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	r := bufio.NewReader(conn)
	reply := func(s string) { _, _ = io.WriteString(conn, s+"\r\n") }
	reply("220 fake ESMTP")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			reply("250-fake")
			reply("250 8BITMIME")
		case strings.HasPrefix(cmd, "DATA"):
			reply("354 go ahead")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			f.received <- b.String()
			reply("250 queued")
		case strings.HasPrefix(cmd, "QUIT"):
			reply("221 bye")
			return
		default:
			reply("250 ok")
		}
	}
}

// port is the server's port.
func (f *fakeSMTP) port() int {
	return f.ln.Addr().(*net.TCPAddr).Port
}

// TestSMTPMailerSendsTheMessage sends through the fake server and reads the
// message back: headers, and both alternatives decoded.
func TestSMTPMailerSendsTheMessage(t *testing.T) {
	f := startFakeSMTP(t)
	m, err := NewSMTPMailer(SMTPConfig{Host: "127.0.0.1", Port: f.port(), From: "Goéland <noreply@goeland.example>", Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	msg := render("fr", CategoryFiled, messageFacts{BusinessRef: "R-1", CaseTitle: "Demande d'abattage", EmailTo: "Jean Tutu <jean@example.org>"}, "https://g.example/x")
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	raw := <-f.received
	parsed, err := mail.ReadMessage(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(parsed.Header.Get("Subject"))
	if err != nil || subject != msg.Subject {
		t.Fatalf("subject %q (%v), want %q", subject, err, msg.Subject)
	}
	for _, h := range []string{"Message-Id", "Date", "From", "To"} {
		if parsed.Header.Get(h) == "" {
			t.Errorf("header %s missing", h)
		}
	}
	if parsed.Header.Get("Auto-Submitted") != "auto-generated" {
		t.Error("the mail says it is automatic")
	}
	_, params, err := mime.ParseMediaType(parsed.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	parts := multipart.NewReader(parsed.Body, params["boundary"])
	var bodies []string
	for {
		p, err := parts.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(p)
		bodies = append(bodies, strings.ReplaceAll(string(b), "\r\n", "\n"))
	}
	if len(bodies) != 2 || bodies[0] != msg.Text || bodies[1] != msg.HTML {
		t.Fatalf("the two alternatives come back as written: %q", bodies)
	}
}

// TestSMTPMailerRefusesClearText checks that a relay off the loopback
// interface must offer STARTTLS, and the configuration checks.
func TestSMTPMailerRefusesClearText(t *testing.T) {
	f := startFakeSMTP(t)
	m, err := NewSMTPMailer(SMTPConfig{Host: "127.0.0.1", Port: f.port(), From: "noreply@goeland.example"})
	if err != nil {
		t.Fatal(err)
	}
	err = m.Send(context.Background(), Message{To: "a@example.org", Subject: "s", Text: "t", HTML: "h"})
	if err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Fatalf("a relay without STARTTLS is refused: %v", err)
	}
	clearAuth := SMTPConfig{Host: "127.0.0.2", Port: 25, From: "a@b.c", Username: "u", Loopback: true}
	for _, bad := range []SMTPConfig{{Port: 25, From: "a@b.c"}, {Host: "h", Port: 0, From: "a@b.c"}, {Host: "h", Port: 25, From: "not an address"}, clearAuth} {
		if _, err := NewSMTPMailer(bad); err == nil {
			t.Errorf("config %+v is refused", bad)
		}
	}
	if _, err := NewSMTPMailer(SMTPConfig{Host: "h", Port: 70000, From: "a@b.c"}); err == nil || !strings.Contains(err.Error(), strconv.Itoa(70000)) {
		t.Errorf("an out-of-range port is named: %v", err)
	}
}

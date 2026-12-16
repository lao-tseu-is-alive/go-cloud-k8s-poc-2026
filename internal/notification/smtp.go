package notification

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Mailer sends one rendered notification mail.
type Mailer interface {
	// Send delivers msg to the relay; an error makes the sender retry later.
	Send(ctx context.Context, msg Message) error
}

// DefaultSMTPPort is the submission port, which requires STARTTLS.
const DefaultSMTPPort = 587

// SMTPVariables are the settings of the relay, which only the process that
// mails may hold (GLD-112).
var SMTPVariables = []string{"GOELAND_SMTP_HOST", "GOELAND_SMTP_PORT", "GOELAND_SMTP_USER", "GOELAND_SMTP_PASSWORD", "GOELAND_SMTP_FROM"}

// SMTPConfig configures the SMTP relay (GOELAND_SMTP_*).
type SMTPConfig struct {
	// Host is the relay's host name.
	Host string
	// Port is the relay's port: 465 speaks TLS from the start, any other
	// requires STARTTLS unless Loopback is set.
	Port int
	// Username and Password authenticate to the relay when Username is set.
	Username string
	// Password is the relay password; never logged.
	Password string
	// From is the sender, an address or "Name <address>".
	From string
	// Loopback reports whether Host is a loopback address (a local catcher
	// such as Mailpit), where the plain protocol is accepted.
	Loopback bool
}

// smtpTimeout bounds one conversation with the relay.
const smtpTimeout = 30 * time.Second

// SMTPMailer sends the mails through an SMTP relay.
type SMTPMailer struct {
	cfg  SMTPConfig
	from *mail.Address
}

// NewSMTPMailer validates the relay configuration.
func NewSMTPMailer(cfg SMTPConfig) (*SMTPMailer, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, errors.New("smtp: host is required")
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		return nil, fmt.Errorf("smtp: port %d is out of range", cfg.Port)
	}
	from, err := mail.ParseAddress(cfg.From)
	if err != nil {
		return nil, fmt.Errorf("smtp: sender %q: %w", cfg.From, err)
	}
	if cfg.Username != "" && cfg.Loopback && cfg.Port != 465 && !plainAuthHost(cfg.Host) {
		// net/smtp sends a password in clear only to these names: any other
		// loopback address would fail at every send.
		return nil, fmt.Errorf("smtp: credentials to a loopback relay without TLS need host localhost, 127.0.0.1 or ::1, not %q", cfg.Host)
	}
	return &SMTPMailer{cfg: cfg, from: from}, nil
}

// Send delivers msg: TLS (port 465 or STARTTLS) except to a loopback relay,
// authentication when configured, one recipient.
func (m *SMTPMailer) Send(ctx context.Context, msg Message) error {
	to, err := mail.ParseAddress(msg.To)
	if err != nil {
		return fmt.Errorf("smtp: recipient: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	c, err := m.dial(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := m.secure(c); err != nil {
		return err
	}
	if m.cfg.Username != "" {
		if err := c.Auth(smtp.PlainAuth("", m.cfg.Username, m.cfg.Password, m.cfg.Host)); err != nil {
			return fmt.Errorf("smtp: authenticate: %w", err)
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return fmt.Errorf("smtp: sender refused: %w", err)
	}
	if err := c.Rcpt(to.Address); err != nil {
		return fmt.Errorf("smtp: recipient refused: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp: data: %w", err)
	}
	if _, err := w.Write(m.compose(to, msg, time.Now())); err != nil {
		return fmt.Errorf("smtp: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp: message refused: %w", err)
	}
	return c.Quit()
}

// dial opens the connection, TLS from the start on port 465.
func (m *SMTPMailer) dial(ctx context.Context) (*smtp.Client, error) {
	addr := net.JoinHostPort(m.cfg.Host, strconv.Itoa(m.cfg.Port))
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("smtp: connect: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	if m.cfg.Port == 465 {
		conn = tls.Client(conn, m.tlsConfig())
	}
	c, err := smtp.NewClient(conn, m.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("smtp: greeting: %w", err)
	}
	if err := c.Hello(m.helloName()); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("smtp: hello: %w", err)
	}
	return c, nil
}

// secure upgrades to TLS with STARTTLS; only a loopback relay may go without.
func (m *SMTPMailer) secure(c *smtp.Client) error {
	if m.cfg.Port == 465 {
		return nil
	}
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(m.tlsConfig()); err != nil {
			return fmt.Errorf("smtp: starttls: %w", err)
		}
		return nil
	}
	if m.cfg.Loopback {
		return nil
	}
	return errors.New("smtp: the relay does not offer STARTTLS; refusing to send in clear")
}

// plainAuthHost reports whether net/smtp's PlainAuth accepts to send the
// password to host over an unencrypted connection.
func plainAuthHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// tlsConfig checks the relay's certificate against its host name.
func (m *SMTPMailer) tlsConfig() *tls.Config {
	return &tls.Config{ServerName: m.cfg.Host, MinVersion: tls.VersionTLS12}
}

// helloName is the sender's domain, which the relay sees in EHLO.
func (m *SMTPMailer) helloName() string {
	if _, domain, ok := strings.Cut(m.from.Address, "@"); ok && domain != "" {
		return domain
	}
	return "localhost"
}

// compose writes the message: headers (Message-ID, Date, Auto-Submitted) and
// a plain-text and an HTML alternative, both quoted-printable UTF-8.
func (m *SMTPMailer) compose(to *mail.Address, msg Message, now time.Time) []byte {
	boundary := "goeland-" + strings.ReplaceAll(uuid.NewString(), "-", "")
	var b bytes.Buffer
	header := func(name, value string) { b.WriteString(name + ": " + value + "\r\n") }
	header("From", m.from.String())
	header("To", to.String())
	header("Subject", mime.QEncoding.Encode("utf-8", msg.Subject))
	header("Date", now.Format(time.RFC1123Z))
	header("Message-ID", "<"+uuid.NewString()+"@"+m.helloName()+">")
	header("Auto-Submitted", "auto-generated")
	header("MIME-Version", "1.0")
	header("Content-Type", `multipart/alternative; boundary="`+boundary+`"`)
	b.WriteString("\r\n")
	part := func(contentType, body string) {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + contentType + "; charset=utf-8\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n")
		qp := quotedprintable.NewWriter(&b)
		_, _ = qp.Write([]byte(strings.ReplaceAll(body, "\n", "\r\n")))
		_ = qp.Close()
		b.WriteString("\r\n")
	}
	part("text/plain", msg.Text)
	part("text/html", msg.HTML)
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes()
}

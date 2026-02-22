package mail

import (
	"fmt"
	"net/smtp"
	"strings"
	"tibia-web/internal/utils"
)

type Mailer struct {
	host     string
	port     int
	user     string
	password string
	sender   string
}

func NewMailer(host string, port int, user, password, sender string) *Mailer {
	return &Mailer{
		host:     host,
		port:     port,
		user:     user,
		password: password,
		sender:   sender,
	}
}

func (m *Mailer) Send(to, subject, body string) error {
	auth := smtp.PlainAuth("", m.user, m.password, m.host)
	message := m.buildMessage(to, subject, body)
	return smtp.SendMail(utils.JoinHostPort(m.host, m.port), auth, m.sender, []string{to}, []byte(message))
}

func (m *Mailer) buildMessage(to, subject, body string) string {
	var msg strings.Builder
	msg.WriteString("MIME-Version: 1.0\r\n")
	msg.WriteString("Content-Type: text/html; charset=utf-8\r\n")
	fmt.Fprintf(&msg, "From: %v\r\n", m.sender)
	fmt.Fprintf(&msg, "To: %v\r\n", to)
	fmt.Fprintf(&msg, "Subject: %v\r\n", subject)
	fmt.Fprintf(&msg, "\r\n%v\r\n", body)
	return msg.String()
}

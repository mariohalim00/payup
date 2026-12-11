package auth

import (
	"fmt"
	"net/smtp"
	"os"
	"strings"
)

func SendMagicLink(to, link string) error {
	host := strings.TrimSpace(os.Getenv("SMTP_HOST"))
	port := strings.TrimSpace(os.Getenv("SMTP_PORT"))
	from := strings.TrimSpace(os.Getenv("SMTP_FROM"))
	if host == "" || from == "" {
		return fmt.Errorf("SMTP_HOST and SMTP_FROM must be configured")
	}
	if port == "" {
		port = "587"
	}
	username := os.Getenv("SMTP_USERNAME")
	password := os.Getenv("SMTP_PASSWORD")

	var auth smtp.Auth
	if username != "" || password != "" {
		if username == "" || password == "" {
			return fmt.Errorf("SMTP_USERNAME and SMTP_PASSWORD must both be configured")
		}
		auth = smtp.PlainAuth("", username, password, host)
	}

	message := []byte("To: " + to + "\r\n" +
		"From: " + from + "\r\n" +
		"Subject: Your PayUp sign-in link\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" +
		"Sign in to PayUp using this one-time link:\r\n\r\n" + link + "\r\n\r\n" +
		"This link expires in 15 minutes. If you did not request it, you can ignore this email.\r\n")
	return smtp.SendMail(host+":"+port, auth, from, []string{to}, message)
}

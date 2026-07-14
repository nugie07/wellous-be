package main

import (
	"crypto/tls"
	"fmt"
	"log"
	"net/smtp"
	"strings"

	"gorm.io/gorm"
)

const gmailSMTPHost = "smtp.gmail.com"
const gmailSMTPPort = "587"

// getGmailSettings returns fromEmail and appPassword from settings table. Empty if not configured.
func getGmailSettings(db *gorm.DB) (fromEmail, appPassword string) {
	var rows []Settings
	if err := db.Where("key IN ?", []string{"gmail_email", "gmail_token"}).Find(&rows).Error; err != nil {
		return "", ""
	}
	for _, r := range rows {
		v := strings.TrimSpace(r.Value)
		switch r.Key {
		case "gmail_email":
			fromEmail = v
		case "gmail_token":
			appPassword = v
		}
	}
	return fromEmail, appPassword
}

// SendEmailGmail sends an email via Gmail SMTP using settings (gmail_email, gmail_token = App Password).
// Returns nil if sent successfully, or an error. If Gmail is not configured, returns err without sending.
func SendEmailGmail(db *gorm.DB, to, subject, bodyPlain string) error {
	fromEmail, appPassword := getGmailSettings(db)
	if fromEmail == "" || appPassword == "" {
		return fmt.Errorf("gmail not configured: set gmail_email and gmail_token (App Password) in settings")
	}

	addr := gmailSMTPHost + ":" + gmailSMTPPort
	auth := smtp.PlainAuth("", fromEmail, appPassword, gmailSMTPHost)

	msg := []byte(
		"To: " + to + "\r\n" +
			"Subject: " + subject + "\r\n" +
			"Content-Type: text/plain; charset=UTF-8\r\n" +
			"\r\n" +
			bodyPlain + "\r\n")

	client, err := smtp.Dial(addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	defer client.Close()

	if err = client.StartTLS(&tls.Config{ServerName: gmailSMTPHost}); err != nil {
		return fmt.Errorf("smtp starttls: %w", err)
	}
	if err = client.Auth(auth); err != nil {
		return fmt.Errorf("smtp auth: %w", err)
	}
	if err = client.Mail(fromEmail); err != nil {
		return fmt.Errorf("smtp mail: %w", err)
	}
	if err = client.Rcpt(to); err != nil {
		return fmt.Errorf("smtp rcpt: %w", err)
	}
	w, err := client.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err = w.Write(msg); err != nil {
		return fmt.Errorf("smtp write: %w", err)
	}
	if err = w.Close(); err != nil {
		return fmt.Errorf("smtp close: %w", err)
	}
	if err = client.Quit(); err != nil {
		return fmt.Errorf("smtp quit: %w", err)
	}
	log.Printf("[email] sent to %s subject=%q", to, subject)
	return nil
}

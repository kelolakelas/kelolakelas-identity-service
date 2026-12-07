package email

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/kelolakelas/kelolakelas-identity-service/internal/config"
	"github.com/resend/resend-go/v2"
)

// resendRequestTimeout bounds every Resend API call, including connection
// establishment. Ten seconds is generous for a normal send while still
// guaranteeing the invitation request cannot hang on a stalled provider.
const resendRequestTimeout = 10 * time.Second

type ResendEmailService struct {
	client    *resend.Client
	fromEmail string
	appURL    string
}

func NewResendEmailService(apiKey, fromEmail, appURL string) EmailService {
	// Compatibility constructor retains the production endpoint.
	service, _ := NewResendEmailServiceWithEndpoint(apiKey, fromEmail, appURL, "")
	return service
}

func NewResendEmailServiceWithEndpoint(apiKey, fromEmail, appURL, endpoint string) (EmailService, error) {
	base, err := config.ResendBaseURL(endpoint)
	if err != nil {
		return nil, err
	}
	if apiKey == "" {
		apiKey = os.Getenv("RESEND_API_KEY")
	}
	if fromEmail == "" {
		fromEmail = os.Getenv("RESEND_FROM_EMAIL")
	}
	if appURL == "" {
		appURL = os.Getenv("APP_URL")
	}

	// resend.NewClient uses an http.Client without a timeout, which would let a
	// stalled Resend call hold the invitation request open indefinitely. The
	// custom client bounds every delivery attempt (KEL-36).
	client := resend.NewCustomClient(&http.Client{Timeout: resendRequestTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, apiKey)
	client.BaseURL, _ = url.Parse(base)
	return &ResendEmailService{
		client:    client,
		fromEmail: fromEmail,
		appURL:    strings.TrimRight(appURL, "/"),
	}, nil
}

func (s *ResendEmailService) SendPasswordResetEmail(toEmail, token string) error {
	resetURL := s.appURL + "/reset-password?token=" + url.QueryEscape(token)
	_, err := s.client.Emails.Send(&resend.SendEmailRequest{
		From: s.fromEmail, To: []string{toEmail}, Subject: "Atur ulang password KelolaKelas",
		Html: fmt.Sprintf(`<p>Jika Anda meminta reset password, gunakan tautan berikut:</p><p><a href="%s">Atur ulang password</a></p><p>Jika bukan Anda, abaikan email ini.</p>`, resetURL),
	})
	return err
}

func (s *ResendEmailService) SendInvitationEmail(toEmail string, token string, tenantName string) error {
	inviteURL := fmt.Sprintf("%s/invitations/verify?token=%s", s.appURL, url.QueryEscape(token))

	htmlBody := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
    <meta charset="utf-8">
    <title>Undangan Bergabung</title>
    <style>
        body { font-family: 'Helvetica Neue', Helvetica, Arial, sans-serif; background-color: #f4f6f8; margin: 0; padding: 40px 0; }
        .container { max-width: 600px; margin: 0 auto; background: #ffffff; border-radius: 8px; padding: 32px; box-shadow: 0 4px 12px rgba(0,0,0,0.05); }
        .header { font-size: 24px; font-weight: bold; color: #111827; margin-bottom: 16px; }
        .content { font-size: 16px; color: #374151; line-height: 1.6; margin-bottom: 24px; }
        .btn { display: inline-block; background-color: #2563eb; color: #ffffff !important; font-weight: 600; padding: 12px 24px; border-radius: 6px; text-decoration: none; font-size: 16px; }
        .footer { font-size: 12px; color: #9ca3af; margin-top: 32px; border-top: 1px solid #e5e7eb; padding-top: 16px; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">Undangan Bergabung dengan %s</div>
        <div class="content">
            Halo,<br><br>
            Anda telah diundang untuk bergabung dengan bimbel <strong>%s</strong> di platform KelolaKelas.<br>
            Silakan klik tombol di bawah ini untuk menerima undangan dan menyelesaikan pendaftaran akun Anda:
        </div>
        <div style="text-align: center; margin: 32px 0;">
            <a href="%s" class="btn">Terima Undangan</a>
        </div>
        <div class="content" style="font-size: 14px; color: #6b7280;">
            Jika tombol di atas tidak berfungsi, salin dan tempel tautan berikut ke peramban Anda:<br>
            <a href="%s" style="color: #2563eb;">%s</a>
        </div>
        <div class="footer">
            Tautan undangan ini berlaku selama 48 jam.<br>
            &copy; KelolaKelas Platform. All rights reserved.
        </div>
    </div>
</body>
</html>
`, tenantName, tenantName, inviteURL, inviteURL, inviteURL)

	params := &resend.SendEmailRequest{
		From:    s.fromEmail,
		To:      []string{toEmail},
		Subject: fmt.Sprintf("Undangan Bergabung dengan %s - KelolaKelas", tenantName),
		Html:    htmlBody,
	}

	_, err := s.client.Emails.Send(params)
	return err
}

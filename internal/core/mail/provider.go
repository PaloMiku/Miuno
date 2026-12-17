/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package mail

// The services that send the mails of the instance.
const (
	// ProviderSMTP sends the mails through an SMTP server.
	ProviderSMTP = "smtp"
	// ProviderResend sends the mails through the API of Resend.
	ProviderResend = "resend"
	// ProviderSendGrid sends the mails through the API of SendGrid.
	ProviderSendGrid = "sendgrid"
	// ProviderMailgun sends the mails through the API of Mailgun.
	ProviderMailgun = "mailgun"
	// ProviderSES sends the mails through the API of Amazon SES.
	ProviderSES = "ses"
)

// providerNames lists every service that may send the mails of the instance.
var providerNames = []string{
	ProviderSMTP,
	ProviderResend,
	ProviderSendGrid,
	ProviderMailgun,
	ProviderSES,
}

// ValidProvider reports whether name is a service that may send the mails of
// the instance.
func ValidProvider(name string) bool {
	for _, provider := range providerNames {
		if name == provider {
			return true
		}
	}
	return false
}

// ValidMailgunRegion reports whether region is a region of Mailgun.
func ValidMailgunRegion(region string) bool {
	return region == "us" || region == "eu"
}

// ValidSESRegion reports whether region is a name of an Amazon Web Services
// region.
func ValidSESRegion(region string) bool {
	if region == "" {
		return false
	}
	for _, char := range region {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			return false
		}
	}
	return true
}

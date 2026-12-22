/*
 * SPDX-FileCopyrightText: Miuno
 * SPDX-License-Identifier: AGPL-3.0-only
 */

package captcha

import "github.com/PaloMiku/miuno/internal/core/meta"

// SettingsOf returns the settings of the captcha of the instance.
//
// The rules are the ones of the upstream CaptchaService, which reads them out
// of the settings of the instance.
func SettingsOf(instance *meta.Meta) Settings {
	if instance == nil {
		return Settings{}
	}

	return Settings{
		EnableHcaptcha:      instance.EnableHcaptcha,
		HcaptchaSiteKey:     deref(instance.HcaptchaSiteKey),
		HcaptchaSecretKey:   deref(instance.HcaptchaSecretKey),
		EnableMcaptcha:      instance.EnableMcaptcha,
		McaptchaSiteKey:     deref(instance.McaptchaSiteKey),
		McaptchaSecretKey:   deref(instance.McaptchaSecretKey),
		McaptchaInstanceURL: deref(instance.McaptchaInstanceURL),
		EnableRecaptcha:     instance.EnableRecaptcha,
		RecaptchaSiteKey:    deref(instance.RecaptchaSiteKey),
		RecaptchaSecretKey:  deref(instance.RecaptchaSecretKey),
		EnableTurnstile:     instance.EnableTurnstile,
		TurnstileSiteKey:    deref(instance.TurnstileSiteKey),
		TurnstileSecretKey:  deref(instance.TurnstileSecretKey),
		EnableCap:           instance.EnableCap,
		CapSiteKey:          deref(instance.CapSiteKey),
		CapSecretKey:        deref(instance.CapSecretKey),
		CapInstanceURL:      deref(instance.CapInstanceURL),
		EnableGate:          instance.EnableCaptchaGate,
		GateTTLSeconds:      instance.CaptchaGateTTLSeconds,
	}
}

// SettingsOfAdmin returns the settings of the captcha out of the settings of
// the administration, which hold the columns of the meta table under their
// own names.
//
// A setting that the administration does not hold, or that holds a value of
// another kind, is a setting that is turned off or that names no key.
func SettingsOfAdmin(settings meta.AdminSettings) Settings {
	enabled := func(column string) bool {
		value, _ := settings[column].(bool)
		return value
	}
	text := func(column string) string {
		value, _ := settings[column].(string)
		return value
	}
	number := func(column string) *int {
		value, ok := settings[column].(float64)
		if !ok {
			return nil
		}
		n := int(value)
		return &n
	}

	return Settings{
		EnableHcaptcha:      enabled("enableHcaptcha"),
		HcaptchaSiteKey:     text("hcaptchaSiteKey"),
		HcaptchaSecretKey:   text("hcaptchaSecretKey"),
		EnableMcaptcha:      enabled("enableMcaptcha"),
		McaptchaSiteKey:     text("mcaptchaSitekey"),
		McaptchaSecretKey:   text("mcaptchaSecretKey"),
		McaptchaInstanceURL: text("mcaptchaInstanceUrl"),
		EnableRecaptcha:     enabled("enableRecaptcha"),
		RecaptchaSiteKey:    text("recaptchaSiteKey"),
		RecaptchaSecretKey:  text("recaptchaSecretKey"),
		EnableTurnstile:     enabled("enableTurnstile"),
		TurnstileSiteKey:    text("turnstileSiteKey"),
		TurnstileSecretKey:  text("turnstileSecretKey"),
		EnableCap:           enabled("enableCap"),
		CapSiteKey:          text("capSitekey"),
		CapSecretKey:        text("capSecretKey"),
		CapInstanceURL:      text("capInstanceUrl"),
		EnableGate:          enabled("enableCaptchaGate"),
		GateTTLSeconds:      number("captchaGateTtlSeconds"),
	}
}

// deref returns the text of a value of the settings.
func deref(value *string) string {
	if value == nil {
		return ""
	}

	return *value
}

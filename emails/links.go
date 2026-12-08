package emails

import "net/url"

func VerificationURL(serverURL string, email string, code string) string {
	values := url.Values{}
	values.Set("email", email)
	values.Set("code", code)

	return serverURL + "/verify?" + values.Encode()
}

func PasswordResetURL(serverURL string, token string) string {
	values := url.Values{}
	values.Set("token", token)

	return serverURL + "/reset-password?" + values.Encode()
}

func DeletionConfirmURL(serverURL string, token string) string {
	values := url.Values{}
	values.Set("token", token)

	return serverURL + "/delete-account?" + values.Encode()
}

func LoginURL(serverURL string) string {
	return serverURL + "/login"
}

func InviteURL(serverURL string, code string) string {
	return serverURL + "/invite/" + url.PathEscape(code)
}

func EmailSettingsURL(serverURL string) string {
	return serverURL + "/admin/settings/email"
}

func RecoveryURL(serverURL string) string {
	return serverURL + "/forgot-password"
}

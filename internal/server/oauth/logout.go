package oauth

import (
	"log/slog"
	"slices"

	"github.com/gofiber/fiber/v3"
	"github.com/tubblelive/star/internal/server/common"
	"github.com/tubblelive/star/internal/server/request"
	"github.com/tubblelive/star/internal/token"
)

func EndSession(ctx fiber.Ctx) error {
	star := common.GetState(ctx)

	if ctx.Query("error") != "" {
		return request.ShowFrontend(ctx)
	}

	if problem := singleValuedQuery(ctx); problem != "" {
		return errorPage(ctx, "/oauth/logout", problem)
	}

	idTokenHint := ctx.Query("id_token_hint")
	if idTokenHint == "" {
		return errorPage(ctx, "/oauth/logout", "Missing id_token_hint, the authorization server requires one to sign you out")
	}

	hint, err := token.VerifyIDTokenHint(star, idTokenHint)
	if err != nil {
		return errorPage(ctx, "/oauth/logout", "The id_token_hint is invalid or was not issued by this server")
	}

	clientID := ctx.Query("client_id")
	if clientID == "" {
		clientID = hint.ClientID()
	}

	if !slices.Contains(hint.Audience, clientID) {
		return errorPage(ctx, "/oauth/logout", "The client_id does not match the id_token_hint")
	}

	application := star.Database.GetApplicationByClientID(ctx, clientID)
	if application == nil {
		return errorPage(ctx, "/oauth/logout", "Invalid or unknown application, a client_id was specified but no matching application was found")
	}

	redirectURI := ctx.Query("post_logout_redirect_uri")
	if redirectURI != "" && !AllowedPostLogoutRedirectURI(application, redirectURI) {
		slog.Warn("invalid post_logout_redirect_uri specified for app", "uri", redirectURI)
		return errorPage(ctx, "/oauth/logout", "The post_logout_redirect_uri specified is not allowed for this application")
	}

	if len(ctx.Query("state")) > 4096 {
		return errorPage(ctx, "/oauth/logout", "The state parameter may not be longer than 4096 characters")
	}

	return request.ShowFrontend(ctx)
}
